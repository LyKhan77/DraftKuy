package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	MaxImageBytes int64 = 20 << 20
	MaxVideoBytes int64 = 500 << 20
	SignedURLTTL        = 2 * time.Hour
)

type VideoClientMeta struct {
	Width      *int
	Height     *int
	DurationMS *int
}

type MediaAsset struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspace_id"`
	UploadedBy       string    `json:"uploaded_by"`
	Purpose          string    `json:"purpose"`
	StorageDriver    string    `json:"storage_driver"`
	StorageKey       string    `json:"storage_key"`
	PublicURL        *string   `json:"public_url,omitempty"`
	PreviewURL       string    `json:"preview_url"`
	OriginalFilename string    `json:"original_filename"`
	MimeType         string    `json:"mime_type"`
	MediaKind        string    `json:"media_kind"`
	SizeBytes        int64     `json:"size_bytes"`
	Width            *int      `json:"width,omitempty"`
	Height           *int      `json:"height,omitempty"`
	DurationMS       *int      `json:"duration_ms,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type MediaListPage struct {
	Items      []MediaAsset `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type BlockingPost struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
}

type Service struct {
	pool  *pgxpool.Pool
	store storage.StorageProvider
}

func NewService(pool *pgxpool.Pool, store storage.StorageProvider) *Service {
	return &Service{pool: pool, store: store}
}

func newUUID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func sanitizeFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" {
		return "upload"
	}
	if len(base) > 160 {
		base = base[:160]
	}
	return base
}

func positiveIntPtr(v *int) *int {
	if v == nil || *v <= 0 {
		return nil
	}
	val := *v
	return &val
}

func nonNegIntPtr(v *int) *int {
	if v == nil || *v < 0 {
		return nil
	}
	val := *v
	return &val
}

func (s *Service) UploadStream(
	ctx context.Context,
	workspaceID, userID, originalFilename, purpose string,
	clientMeta VideoClientMeta,
	r io.Reader,
) (*MediaAsset, error) {
	if purpose == "" {
		purpose = "library"
	}
	if purpose != "library" && purpose != "cover" {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Invalid media purpose", nil)
	}

	head := make([]byte, 512)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	head = head[:n]
	if len(head) == 0 {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_MEDIA_REQUIRED", "Empty media upload", nil)
	}

	mimeType, kind, ext, ok := DetectMediaMIME(head)
	if !ok {
		hint := SniffSignatureHint(head)
		log.Printf("media upload rejected: file=%q hint=%s", sanitizeFilename(originalFilename), hint)
		return nil, auth.NewError(http.StatusUnsupportedMediaType, "MEDIA_UNSUPPORTED_MIME", "Unsupported media format; allowed JPG, PNG, WebP, MP4, MOV", map[string]any{"detected_format": hint})
	}
	if purpose == "cover" && kind != "image" {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Reels custom cover must be an image", nil)
	}

	maxBytes := MaxImageBytes
	if kind == "video" {
		maxBytes = MaxVideoBytes
	}

	fileID, err := newUUID()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	storageKey := fmt.Sprintf("%s/%04d/%02d/%s%s", workspaceID, now.Year(), int(now.Month()), fileID, ext)

	limited := io.LimitReader(io.MultiReader(bytes.NewReader(head), r), maxBytes+1)
	putRes, err := s.store.PutStream(ctx, storageKey, mimeType, limited, -1)
	if err != nil {
		return nil, fmt.Errorf("store media stream: %w", err)
	}
	if putRes.SizeBytes > maxBytes {
		_ = s.store.Delete(ctx, storageKey)
		return nil, auth.NewError(http.StatusRequestEntityTooLarge, "MEDIA_TOO_LARGE", "Media exceeds maximum allowed size", map[string]any{"max_bytes": maxBytes})
	}

	widthPtr := positiveIntPtr(clientMeta.Width)
	heightPtr := positiveIntPtr(clientMeta.Height)
	var durationPtr *int
	if kind == "image" {
		if rc, _, openErr := s.store.Open(ctx, putRes.StorageKey); openErr == nil {
			w, h := DecodeImageDimensions(rc)
			_ = rc.Close()
			if w > 0 && h > 0 {
				widthPtr = &w
				heightPtr = &h
			}
		}
	} else {
		durationPtr = nonNegIntPtr(clientMeta.DurationMS)
	}

	var pubURLPtr *string
	if putRes.PublicURL != "" {
		u := putRes.PublicURL
		pubURLPtr = &u
	}

	var asset MediaAsset
	err = s.pool.QueryRow(ctx,
		`INSERT INTO media_assets
		 (workspace_id, uploaded_by, purpose, storage_driver, storage_key, public_url, original_filename, mime_type, media_kind, size_bytes, width, height, duration_ms)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		 RETURNING id, workspace_id, uploaded_by, purpose, storage_driver, storage_key, public_url, original_filename, mime_type, media_kind, size_bytes, width, height, duration_ms, created_at`,
		workspaceID, userID, purpose, s.store.Driver(), putRes.StorageKey, pubURLPtr, sanitizeFilename(originalFilename), mimeType, kind, putRes.SizeBytes, widthPtr, heightPtr, durationPtr,
	).Scan(
		&asset.ID, &asset.WorkspaceID, &asset.UploadedBy, &asset.Purpose, &asset.StorageDriver, &asset.StorageKey,
		&asset.PublicURL, &asset.OriginalFilename, &asset.MimeType, &asset.MediaKind, &asset.SizeBytes,
		&asset.Width, &asset.Height, &asset.DurationMS, &asset.CreatedAt,
	)
	if err != nil {
		_ = s.store.Delete(ctx, putRes.StorageKey)
		return nil, err
	}

	preview, err := s.store.PublicOrSignedURL(ctx, asset.StorageKey, SignedURLTTL)
	if err != nil {
		return nil, err
	}
	asset.PreviewURL = preview
	return &asset, nil
}

func (s *Service) attachPreviewURL(ctx context.Context, a *MediaAsset) error {
	if a.PublicURL != nil && *a.PublicURL != "" {
		a.PreviewURL = *a.PublicURL
		return nil
	}
	u, err := s.store.PublicOrSignedURL(ctx, a.StorageKey, SignedURLTTL)
	if err != nil {
		return err
	}
	a.PreviewURL = u
	return nil
}

func encodeCursor(ts time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(ts.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodeCursor(raw string) (time.Time, string, bool) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, "", false
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 || parts[1] == "" {
		return time.Time{}, "", false
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", false
	}
	return ts, parts[1], true
}

func (s *Service) List(ctx context.Context, workspaceID, purpose, kind string, limit int, cursor string) (*MediaListPage, error) {
	if purpose == "" {
		purpose = "library"
	}
	if limit <= 0 || limit > 100 {
		limit = 40
	}

	args := []any{workspaceID, purpose}
	conds := []string{"workspace_id = $1", "purpose = $2"}
	if kind == "image" || kind == "video" {
		args = append(args, kind)
		conds = append(conds, fmt.Sprintf("media_kind = $%d", len(args)))
	}
	if cursor != "" {
		if ts, id, ok := decodeCursor(cursor); ok {
			args = append(args, ts, id)
			conds = append(conds, fmt.Sprintf("(created_at, id) < ($%d, $%d)", len(args)-1, len(args)))
		}
	}
	args = append(args, limit+1)
	query := fmt.Sprintf(
		`SELECT id, workspace_id, uploaded_by, purpose, storage_driver, storage_key, public_url, original_filename, mime_type, media_kind, size_bytes, width, height, duration_ms, created_at
		 FROM media_assets
		 WHERE %s
		 ORDER BY created_at DESC, id DESC
		 LIMIT $%d`,
		strings.Join(conds, " AND "), len(args),
	)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]MediaAsset, 0)
	for rows.Next() {
		var a MediaAsset
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.UploadedBy, &a.Purpose, &a.StorageDriver, &a.StorageKey,
			&a.PublicURL, &a.OriginalFilename, &a.MimeType, &a.MediaKind, &a.SizeBytes,
			&a.Width, &a.Height, &a.DurationMS, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		if err := s.attachPreviewURL(ctx, &a); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var nextCursor string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		nextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return &MediaListPage{Items: items, NextCursor: nextCursor}, nil
}

func (s *Service) GetByIDs(ctx context.Context, workspaceID string, ids []string) (map[string]MediaAsset, error) {
	out := make(map[string]MediaAsset)
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, uploaded_by, purpose, storage_driver, storage_key, public_url, original_filename, mime_type, media_kind, size_bytes, width, height, duration_ms, created_at
		 FROM media_assets
		 WHERE workspace_id = $1 AND id = ANY($2::uuid[])`,
		workspaceID, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var a MediaAsset
		if err := rows.Scan(
			&a.ID, &a.WorkspaceID, &a.UploadedBy, &a.Purpose, &a.StorageDriver, &a.StorageKey,
			&a.PublicURL, &a.OriginalFilename, &a.MimeType, &a.MediaKind, &a.SizeBytes,
			&a.Width, &a.Height, &a.DurationMS, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		if err := s.attachPreviewURL(ctx, &a); err != nil {
			return nil, err
		}
		out[a.ID] = a
	}
	return out, rows.Err()
}

func (s *Service) Delete(ctx context.Context, workspaceID, mediaID string) error {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT p.id, p.title, p.status, p.scheduled_at
		 FROM posts p
		 LEFT JOIN post_media pm ON pm.post_id = p.id
		 LEFT JOIN post_targets pt ON pt.post_id = p.id
		 WHERE p.workspace_id = $1
		   AND p.status IN ('scheduled', 'publishing')
		   AND (
		       pm.media_id = $2
		       OR pt.media_ids_override @> to_jsonb($2::text)
		       OR pt.platform_options->>'cover_media_id' = $2::text
		   )
		 ORDER BY p.scheduled_at ASC NULLS LAST`,
		workspaceID, mediaID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	blockers := make([]BlockingPost, 0)
	for rows.Next() {
		var bp BlockingPost
		if err := rows.Scan(&bp.ID, &bp.Title, &bp.Status, &bp.ScheduledAt); err != nil {
			return err
		}
		blockers = append(blockers, bp)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(blockers) > 0 {
		return auth.NewError(http.StatusConflict, "MEDIA_IN_USE", "Media asset is referenced by active scheduled or publishing posts", map[string]any{"posts": blockers})
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM post_media WHERE media_id = $1`, mediaID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE post_targets
		 SET media_ids_override = (
		     SELECT COALESCE(jsonb_agg(elem), '[]'::jsonb)
		     FROM jsonb_array_elements_text(media_ids_override) AS elem
		     WHERE elem <> $2
		 )
		 WHERE workspace_id = $1 AND media_ids_override @> to_jsonb($2::text)`,
		workspaceID, mediaID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE post_targets
		 SET platform_options = platform_options - 'cover_media_id'
		 WHERE workspace_id = $1 AND platform_options->>'cover_media_id' = $2`,
		workspaceID, mediaID,
	); err != nil {
		return err
	}

	var storageKey string
	err = tx.QueryRow(ctx,
		`DELETE FROM media_assets WHERE id = $1 AND workspace_id = $2 RETURNING storage_key`,
		mediaID, workspaceID,
	).Scan(&storageKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.NewError(http.StatusNotFound, "MEDIA_NOT_FOUND", "Media asset not found", nil)
		}
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return s.store.Delete(ctx, storageKey)
}
