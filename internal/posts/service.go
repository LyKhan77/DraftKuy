package posts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxCalendarRange = 62 * 24 * time.Hour

type Service struct {
	pool          *pgxpool.Pool
	mediaSvc      *media.Service
	publisherMode string
}

func NewService(pool *pgxpool.Pool, mediaSvc *media.Service) *Service {
	return &Service{pool: pool, mediaSvc: mediaSvc, publisherMode: "mock"}
}

func (s *Service) SetPublisherMode(mode string) {
	if strings.TrimSpace(mode) != "" {
		s.publisherMode = strings.ToLower(strings.TrimSpace(mode))
	}
}

func isDraftStatus(st string) bool {
	return st == "idea" || st == "drafting" || st == "ready"
}

func normalizePlatformOptions(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if !json.Valid(raw) {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "platform_options must be valid JSON", nil)
	}
	return raw, nil
}

func (s *Service) validateWorkspaceAccounts(ctx context.Context, workspaceID string, targets []TargetInput) error {
	if len(targets) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(targets))
	ids := make([]string, 0, len(targets))
	for _, t := range targets {
		if t.SocialAccountID == "" || seen[t.SocialAccountID] {
			return auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Duplicate or empty social_account_id", nil)
		}
		seen[t.SocialAccountID] = true
		ids = append(ids, t.SocialAccountID)
	}
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM social_accounts WHERE workspace_id = $1 AND disconnected_at IS NULL AND id = ANY($2::uuid[])`,
		workspaceID, ids,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(ids) {
		return auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_ACCOUNT_DISCONNECTED", "One or more social accounts are invalid or disconnected", nil)
	}
	return nil
}

func (s *Service) validateWorkspaceMedia(ctx context.Context, workspaceID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	var count int
	if err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM media_assets WHERE workspace_id = $1 AND id = ANY($2::uuid[])`,
		workspaceID, uniq,
	).Scan(&count); err != nil {
		return err
	}
	if count != len(uniq) {
		return auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "One or more media_ids do not exist in workspace", nil)
	}
	return nil
}

func (s *Service) insertMediaTx(ctx context.Context, tx pgx.Tx, postID string, mediaIDs []string) error {
	seen := make(map[string]bool, len(mediaIDs))
	pos := 0
	for _, mid := range mediaIDs {
		if mid == "" || seen[mid] {
			continue
		}
		seen[mid] = true
		if _, err := tx.Exec(ctx,
			`INSERT INTO post_media (post_id, media_id, position) VALUES ($1, $2, $3)`,
			postID, mid, pos,
		); err != nil {
			return err
		}
		pos++
	}
	return nil
}

func (s *Service) insertTargetsTx(ctx context.Context, tx pgx.Tx, postID, workspaceID string, targets []TargetInput, targetStatus string, nextAttempt *time.Time) error {
	for _, t := range targets {
		opts, err := normalizePlatformOptions(t.PlatformOptions)
		if err != nil {
			return err
		}
		var ovrBytes []byte
		if t.MediaIDsOverride != nil {
			ovrBytes, err = json.Marshal(t.MediaIDsOverride)
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO post_targets (post_id, workspace_id, social_account_id, caption_override, media_ids_override, platform_options, status, next_attempt_at)
			 VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8)`,
			postID, workspaceID, t.SocialAccountID, t.CaptionOverride, nullJSON(ovrBytes), string(opts), targetStatus, nextAttempt,
		); err != nil {
			return err
		}
	}
	return nil
}

func nullJSON(b []byte) *string {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	return &s
}

func (s *Service) Create(ctx context.Context, workspaceID, authorID string, in CreateInput) (*Post, error) {
	st := strings.TrimSpace(in.Status)
	if st == "" {
		st = "drafting"
	}
	if !isDraftStatus(st) {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "POST_INVALID_STATUS_TRANSITION", "New posts must start as idea, drafting, or ready", nil)
	}
	if err := s.validateWorkspaceAccounts(ctx, workspaceID, in.Targets); err != nil {
		return nil, err
	}
	allMedia := append([]string{}, in.MediaIDs...)
	for _, t := range in.Targets {
		allMedia = append(allMedia, t.MediaIDsOverride...)
	}
	if err := s.validateWorkspaceMedia(ctx, workspaceID, allMedia); err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var postID string
	err = tx.QueryRow(ctx,
		`INSERT INTO posts (workspace_id, author_id, title, base_caption, status)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`,
		workspaceID, authorID, strings.TrimSpace(in.Title), in.BaseCaption, st,
	).Scan(&postID)
	if err != nil {
		return nil, err
	}
	if err := s.insertMediaTx(ctx, tx, postID, in.MediaIDs); err != nil {
		return nil, err
	}
	if err := s.insertTargetsTx(ctx, tx, postID, workspaceID, in.Targets, "pending", nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, workspaceID, postID)
}

func (s *Service) GetByID(ctx context.Context, workspaceID, postID string) (*Post, error) {
	var p Post
	err := s.pool.QueryRow(ctx,
		`SELECT id, workspace_id, author_id, title, base_caption, status, scheduled_at, published_at, board_order, created_at, updated_at
		 FROM posts WHERE id = $1 AND workspace_id = $2`,
		postID, workspaceID,
	).Scan(
		&p.ID, &p.WorkspaceID, &p.AuthorID, &p.Title, &p.BaseCaption, &p.Status,
		&p.ScheduledAt, &p.PublishedAt, &p.BoardOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.NewError(http.StatusNotFound, "POST_NOT_FOUND", "Post not found", nil)
		}
		return nil, err
	}
	items := []Post{p}
	if err := s.hydratePosts(ctx, workspaceID, items); err != nil {
		return nil, err
	}
	if err := s.hydratePublishLogs(ctx, &items[0]); err != nil {
		return nil, err
	}
	return &items[0], nil
}

func (s *Service) Update(ctx context.Context, workspaceID, postID string, in UpdateInput) (*Post, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var currentStatus string
	var currentUpdatedAt time.Time
	var currentSched *time.Time
	err = tx.QueryRow(ctx,
		`SELECT status, updated_at, scheduled_at FROM posts WHERE id = $1 AND workspace_id = $2 FOR UPDATE`,
		postID, workspaceID,
	).Scan(&currentStatus, &currentUpdatedAt, &currentSched)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.NewError(http.StatusNotFound, "POST_NOT_FOUND", "Post not found", nil)
		}
		return nil, err
	}

	if currentStatus == "publishing" {
		return nil, auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Post is currently publishing and locked", nil)
	}
	if currentStatus == "posted" {
		return nil, auth.NewError(http.StatusConflict, "POST_ALREADY_POSTED", "Posted archive entries are read-only", nil)
	}
	if in.ExpectedUpdatedAt != nil {
		if !currentUpdatedAt.UTC().Truncate(time.Microsecond).Equal(in.ExpectedUpdatedAt.UTC().Truncate(time.Microsecond)) {
			return nil, auth.NewError(http.StatusConflict, "POST_CONFLICT", "Post was updated by another session", map[string]any{
				"updated_at": currentUpdatedAt,
			})
		}
	}

	// Guard status transitions outside scheduler lifecycle
	nextStatus := currentStatus
	if in.Status != nil {
		want := strings.TrimSpace(*in.Status)
		switch {
		case isDraftStatus(currentStatus) && isDraftStatus(want):
			nextStatus = want
		case currentStatus == "scheduled" && want == "scheduled":
			nextStatus = want
		case want != currentStatus:
			return nil, auth.NewError(http.StatusConflict, "POST_INVALID_STATUS_TRANSITION", "Invalid direct status change", nil)
		}
	}

	if currentStatus == "partial_failed" || currentStatus == "failed" {
		if in.ReplaceTargets {
			return nil, auth.NewError(http.StatusConflict, "POST_ALREADY_POSTED", "Cannot replace targets on partially posted/failed posts; update failed targets via retry prep", nil)
		}
	}

	if in.ReplaceMedia {
		if err := s.validateWorkspaceMedia(ctx, workspaceID, in.MediaIDs); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM post_media WHERE post_id = $1`, postID); err != nil {
			return nil, err
		}
		if err := s.insertMediaTx(ctx, tx, postID, in.MediaIDs); err != nil {
			return nil, err
		}
	}

	if in.ReplaceTargets {
		if err := s.validateWorkspaceAccounts(ctx, workspaceID, in.Targets); err != nil {
			return nil, err
		}
		var ovrIDs []string
		for _, t := range in.Targets {
			ovrIDs = append(ovrIDs, t.MediaIDsOverride...)
		}
		if err := s.validateWorkspaceMedia(ctx, workspaceID, ovrIDs); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM post_targets WHERE post_id = $1`, postID); err != nil {
			return nil, err
		}
		tStatus := "pending"
		var nextAt *time.Time
		if nextStatus == "scheduled" {
			tStatus = "scheduled"
			nextAt = currentSched
			if in.ScheduledAt != nil {
				nextAt = in.ScheduledAt
			}
		}
		if err := s.insertTargetsTx(ctx, tx, postID, workspaceID, in.Targets, tStatus, nextAt); err != nil {
			return nil, err
		}
	} else if currentStatus == "scheduled" && in.ScheduledAt != nil {
		if _, err := tx.Exec(ctx,
			`UPDATE post_targets SET next_attempt_at = $2, updated_at = NOW() WHERE post_id = $1 AND status = 'scheduled'`,
			postID, *in.ScheduledAt,
		); err != nil {
			return nil, err
		}
	}

	// Targeted override updates for partial_failed/failed posts (only failed/missed targets).
	if (currentStatus == "partial_failed" || currentStatus == "failed") && len(in.Targets) > 0 {
		for _, t := range in.Targets {
			opts, err := normalizePlatformOptions(t.PlatformOptions)
			if err != nil {
				return nil, err
			}
			var ovrBytes []byte
			if t.MediaIDsOverride != nil {
				ovrBytes, _ = json.Marshal(t.MediaIDsOverride)
			}
			tag, err := tx.Exec(ctx,
				`UPDATE post_targets
				 SET caption_override = COALESCE($3, caption_override),
				     media_ids_override = COALESCE($4::jsonb, media_ids_override),
				     platform_options = COALESCE($5::jsonb, platform_options),
				     updated_at = NOW()
				 WHERE post_id = $1 AND social_account_id = $2 AND status IN ('failed', 'missed')`,
				postID, t.SocialAccountID, t.CaptionOverride, nullJSON(ovrBytes), string(opts),
			)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() == 0 {
				return nil, auth.NewError(http.StatusConflict, "POST_ALREADY_POSTED", "Only failed or missed targets can be modified", nil)
			}
		}
	}

	_, err = tx.Exec(ctx,
		`UPDATE posts
		 SET title = COALESCE($3, title),
		     base_caption = COALESCE($4, base_caption),
		     status = $5,
		     scheduled_at = COALESCE($6, scheduled_at),
		     board_order = COALESCE($7, board_order),
		     updated_at = NOW()
		 WHERE id = $1 AND workspace_id = $2`,
		postID, workspaceID, in.Title, in.BaseCaption, nextStatus, in.ScheduledAt, in.BoardOrder,
	)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, workspaceID, postID)
}

func (s *Service) Delete(ctx context.Context, workspaceID, postID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx,
		`SELECT status FROM posts WHERE id = $1 AND workspace_id = $2 FOR UPDATE`,
		postID, workspaceID,
	).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.NewError(http.StatusNotFound, "POST_NOT_FOUND", "Post not found", nil)
		}
		return err
	}
	if status == "publishing" {
		return auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Cannot delete post while publishing", nil)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM posts WHERE id = $1 AND workspace_id = $2`, postID, workspaceID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) Duplicate(ctx context.Context, workspaceID, authorID, postID string) (*Post, error) {
	orig, err := s.GetByID(ctx, workspaceID, postID)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(orig.Title)
	if title != "" {
		title += " (Copy)"
	}
	mIDs := make([]string, 0, len(orig.Media))
	for _, m := range orig.Media {
		mIDs = append(mIDs, m.MediaID)
	}
	targets := make([]TargetInput, 0, len(orig.Targets))
	for _, t := range orig.Targets {
		targets = append(targets, TargetInput{
			SocialAccountID:  t.SocialAccountID,
			CaptionOverride:  t.CaptionOverride,
			MediaIDsOverride: t.MediaIDsOverride,
			PlatformOptions:  t.PlatformOptions,
		})
	}
	return s.Create(ctx, workspaceID, authorID, CreateInput{
		Title:       title,
		BaseCaption: orig.BaseCaption,
		Status:      "drafting",
		MediaIDs:    mIDs,
		Targets:     targets,
	})
}

func encodePostCursor(ts time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(ts.UTC().Format(time.RFC3339Nano) + "|" + id))
}

func decodePostCursor(raw string) (time.Time, string, bool) {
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

func (s *Service) ListBoard(ctx context.Context, workspaceID string, f BoardFilter) (*PostListPage, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	args := []any{workspaceID}
	conds := []string{"p.workspace_id = $1"}

	if f.Status != "" {
		args = append(args, f.Status)
		conds = append(conds, fmt.Sprintf("p.status = $%d", len(args)))
	}
	if f.Platform != "" {
		args = append(args, f.Platform)
		conds = append(conds, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM post_targets pt JOIN social_accounts sa ON sa.id = pt.social_account_id WHERE pt.post_id = p.id AND sa.platform = $%d)",
			len(args),
		))
	}
	if f.AccountID != "" {
		args = append(args, f.AccountID)
		conds = append(conds, fmt.Sprintf(
			"EXISTS (SELECT 1 FROM post_targets pt WHERE pt.post_id = p.id AND pt.social_account_id = $%d)",
			len(args),
		))
	}
	if strings.TrimSpace(f.Query) != "" {
		args = append(args, "%"+strings.TrimSpace(f.Query)+"%")
		conds = append(conds, fmt.Sprintf("(p.title ILIKE $%d OR p.base_caption ILIKE $%d)", len(args), len(args)))
	}
	if f.Cursor != "" {
		if ts, id, ok := decodePostCursor(f.Cursor); ok {
			args = append(args, ts, id)
			conds = append(conds, fmt.Sprintf("(p.updated_at, p.id) < ($%d, $%d)", len(args)-1, len(args)))
		}
	}
	args = append(args, limit+1)
	q := fmt.Sprintf(
		`SELECT p.id, p.workspace_id, p.author_id, p.title, p.base_caption, p.status, p.scheduled_at, p.published_at, p.board_order, p.created_at, p.updated_at
		 FROM posts p
		 WHERE %s
		 ORDER BY p.updated_at DESC, p.id DESC
		 LIMIT $%d`,
		strings.Join(conds, " AND "), len(args),
	)

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Post, 0)
	for rows.Next() {
		var p Post
		if err := rows.Scan(
			&p.ID, &p.WorkspaceID, &p.AuthorID, &p.Title, &p.BaseCaption, &p.Status,
			&p.ScheduledAt, &p.PublishedAt, &p.BoardOrder, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var nextCursor string
	if len(items) > limit {
		items = items[:limit]
		last := items[len(items)-1]
		nextCursor = encodePostCursor(last.UpdatedAt, last.ID)
	}
	if err := s.hydratePosts(ctx, workspaceID, items); err != nil {
		return nil, err
	}
	return &PostListPage{Items: items, NextCursor: nextCursor}, nil
}

func (s *Service) ListCalendar(ctx context.Context, workspaceID string, from, to time.Time) ([]Post, error) {
	if !to.After(from) || to.Sub(from) > maxCalendarRange {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_OPTION", "Calendar range must be positive and at most 62 days", nil)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, workspace_id, author_id, title, base_caption, status, scheduled_at, published_at, board_order, created_at, updated_at
		 FROM posts
		 WHERE workspace_id = $1
		   AND (
		     (scheduled_at >= $2 AND scheduled_at <= $3)
		     OR (status = 'posted' AND published_at >= $2 AND published_at <= $3)
		   )
		 ORDER BY COALESCE(scheduled_at, published_at) ASC`,
		workspaceID, from.UTC(), to.UTC(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Post, 0)
	for rows.Next() {
		var p Post
		if err := rows.Scan(
			&p.ID, &p.WorkspaceID, &p.AuthorID, &p.Title, &p.BaseCaption, &p.Status,
			&p.ScheduledAt, &p.PublishedAt, &p.BoardOrder, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.hydratePosts(ctx, workspaceID, items); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) hydratePosts(ctx context.Context, workspaceID string, items []Post) error {
	if len(items) == 0 {
		return nil
	}
	postIDs := make([]string, len(items))
	byID := make(map[string]int, len(items))
	for i := range items {
		items[i].Media = make([]PostMediaItem, 0)
		items[i].Targets = make([]PostTarget, 0)
		postIDs[i] = items[i].ID
		byID[items[i].ID] = i
	}

	// Batch load post_media + asset metadata
	mRows, err := s.pool.Query(ctx,
		`SELECT pm.post_id, pm.media_id, pm.position, pm.alt_text
		 FROM post_media pm
		 WHERE pm.post_id = ANY($1::uuid[])
		 ORDER BY pm.position ASC`,
		postIDs,
	)
	if err != nil {
		return err
	}
	defer mRows.Close()

	type rawPM struct {
		item PostMediaItem
	}
	var pmList []rawPM
	var mediaIDs []string
	seenMedia := make(map[string]bool)
	for mRows.Next() {
		var pm PostMediaItem
		if err := mRows.Scan(&pm.PostID, &pm.MediaID, &pm.Position, &pm.AltText); err != nil {
			return err
		}
		pmList = append(pmList, rawPM{item: pm})
		if !seenMedia[pm.MediaID] {
			seenMedia[pm.MediaID] = true
			mediaIDs = append(mediaIDs, pm.MediaID)
		}
	}
	if err := mRows.Err(); err != nil {
		return err
	}

	assetMap, err := s.mediaSvc.GetByIDs(ctx, workspaceID, mediaIDs)
	if err != nil {
		return err
	}
	for _, entry := range pmList {
		pm := entry.item
		if asset, ok := assetMap[pm.MediaID]; ok {
			pm.Asset = asset
		}
		idx := byID[pm.PostID]
		items[idx].Media = append(items[idx].Media, pm)
	}

	// Batch load post_targets joined with social_accounts
	tRows, err := s.pool.Query(ctx,
		`SELECT pt.id, pt.post_id, pt.workspace_id, pt.social_account_id,
		        sa.platform, sa.username, sa.display_name,
		        pt.caption_override, pt.media_ids_override, pt.platform_options,
		        pt.status, pt.attempt_count, pt.next_attempt_at,
		        pt.remote_post_id, pt.remote_post_url, pt.last_error_code, pt.last_error_message,
		        pt.posted_at, pt.updated_at
		 FROM post_targets pt
		 JOIN social_accounts sa ON sa.id = pt.social_account_id
		 WHERE pt.post_id = ANY($1::uuid[])
		 ORDER BY sa.platform ASC, pt.id ASC`,
		postIDs,
	)
	if err != nil {
		return err
	}
	defer tRows.Close()

	for tRows.Next() {
		var pt PostTarget
		var ovrRaw []byte
		var optsRaw []byte
		if err := tRows.Scan(
			&pt.ID, &pt.PostID, &pt.WorkspaceID, &pt.SocialAccountID,
			&pt.Platform, &pt.AccountUsername, &pt.AccountName,
			&pt.CaptionOverride, &ovrRaw, &optsRaw,
			&pt.Status, &pt.AttemptCount, &pt.NextAttemptAt,
			&pt.RemotePostID, &pt.RemotePostURL, &pt.LastErrorCode, &pt.LastErrorMessage,
			&pt.PostedAt, &pt.UpdatedAt,
		); err != nil {
			return err
		}
		if len(ovrRaw) > 0 {
			_ = json.Unmarshal(ovrRaw, &pt.MediaIDsOverride)
		}
		if len(optsRaw) == 0 {
			pt.PlatformOptions = json.RawMessage(`{}`)
		} else {
			pt.PlatformOptions = json.RawMessage(optsRaw)
		}
		idx := byID[pt.PostID]
		items[idx].Targets = append(items[idx].Targets, pt)
	}
	return tRows.Err()
}
