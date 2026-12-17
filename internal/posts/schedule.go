package posts

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/validator"
	"github.com/jackc/pgx/v5"
)

// RollupPostStatusTx recomputes posts.status deterministically inside a DB transaction.
func RollupPostStatusTx(ctx context.Context, tx pgx.Tx, postID string) (string, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM posts WHERE id = $1 FOR UPDATE`, postID); err != nil {
		return "", err
	}
	rows, err := tx.Query(ctx, `SELECT status FROM post_targets WHERE post_id = $1`, postID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var total, publishing, scheduled, posted, failedOrMissed int
	for rows.Next() {
		var st string
		if err := rows.Scan(&st); err != nil {
			return "", err
		}
		total++
		switch st {
		case "publishing":
			publishing++
		case "scheduled":
			scheduled++
		case "posted":
			posted++
		case "failed", "missed":
			failedOrMissed++
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	rows.Close()

	var next string
	switch {
	case total == 0:
		return "", nil
	case publishing > 0:
		next = "publishing"
	case scheduled > 0:
		next = "scheduled"
	case posted == total:
		next = "posted"
	case posted > 0 && failedOrMissed > 0:
		next = "partial_failed"
	case failedOrMissed > 0:
		next = "failed"
	default:
		return "", nil
	}

	if next == "posted" {
		_, err = tx.Exec(ctx,
			`UPDATE posts SET status = 'posted', published_at = COALESCE(published_at, NOW()), updated_at = NOW() WHERE id = $1`,
			postID,
		)
	} else {
		_, err = tx.Exec(ctx, `UPDATE posts SET status = $2, updated_at = NOW() WHERE id = $1`, postID, next)
	}
	return next, err
}

func (s *Service) hydratePublishLogs(ctx context.Context, p *Post) error {
	rows, err := s.pool.Query(ctx,
		`SELECT pl.id, pl.post_target_id, pl.attempt_number, pl.outcome, pl.http_status, pl.error_code, pl.detail, pl.created_at
		 FROM publish_logs pl
		 JOIN post_targets pt ON pt.id = pl.post_target_id
		 WHERE pt.post_id = $1 AND pl.workspace_id = $2
		 ORDER BY pl.created_at DESC`,
		p.ID, p.WorkspaceID,
	)
	if err != nil {
		return err
	}
	defer rows.Close()

	logs := make([]PublishLog, 0)
	for rows.Next() {
		var l PublishLog
		if err := rows.Scan(&l.ID, &l.PostTargetID, &l.AttemptNumber, &l.Outcome, &l.HTTPStatus, &l.ErrorCode, &l.Detail, &l.CreatedAt); err != nil {
			return err
		}
		logs = append(logs, l)
	}
	p.PublishLogs = logs
	return rows.Err()
}

func (s *Service) validatePostTargets(ctx context.Context, workspaceID string, p *Post, onlyStatuses map[string]bool) error {
	var checkTargets []PostTarget
	for _, tgt := range p.Targets {
		if onlyStatuses == nil || onlyStatuses[tgt.Status] {
			checkTargets = append(checkTargets, tgt)
		}
	}
	if len(checkTargets) == 0 {
		return auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_NO_TARGETS", "At least one target account is required", nil)
	}

	acctIDs := make([]string, len(checkTargets))
	mediaIDSet := make(map[string]bool)
	for _, pm := range p.Media {
		mediaIDSet[pm.MediaID] = true
	}
	for i, tgt := range checkTargets {
		acctIDs[i] = tgt.SocialAccountID
		for _, mid := range tgt.MediaIDsOverride {
			mediaIDSet[mid] = true
		}
		var igOpts struct {
			CoverMediaID *string `json:"cover_media_id"`
		}
		if len(tgt.PlatformOptions) > 0 && json.Unmarshal(tgt.PlatformOptions, &igOpts) == nil && igOpts.CoverMediaID != nil && *igOpts.CoverMediaID != "" {
			mediaIDSet[*igOpts.CoverMediaID] = true
		}
	}

	allMediaIDs := make([]string, 0, len(mediaIDSet))
	for id := range mediaIDSet {
		allMediaIDs = append(allMediaIDs, id)
	}
	assetMap, err := s.mediaSvc.GetByIDs(ctx, workspaceID, allMediaIDs)
	if err != nil {
		return err
	}

	type acctState struct {
		disconnected bool
		health       string
	}
	acctStates := make(map[string]acctState, len(acctIDs))
	aRows, err := s.pool.Query(ctx,
		`SELECT id, disconnected_at IS NOT NULL, health_status FROM social_accounts WHERE workspace_id = $1 AND id = ANY($2::uuid[])`,
		workspaceID, acctIDs,
	)
	if err != nil {
		return err
	}
	defer aRows.Close()
	for aRows.Next() {
		var id string
		var disconn bool
		var health string
		if err := aRows.Scan(&id, &disconn, &health); err != nil {
			return err
		}
		acctStates[id] = acctState{disconnected: disconn, health: health}
	}
	if err := aRows.Err(); err != nil {
		return err
	}

	var issues []validator.ValidationIssue
	for _, tgt := range checkTargets {
		capStr := p.BaseCaption
		if tgt.CaptionOverride != nil {
			capStr = *tgt.CaptionOverride
		}
		var chosenMedia []validator.MediaInput
		if tgt.MediaIDsOverride != nil {
			for _, mid := range tgt.MediaIDsOverride {
				if a, ok := assetMap[mid]; ok {
					chosenMedia = append(chosenMedia, validator.MediaInput{
						ID: a.ID, MediaKind: a.MediaKind, MimeType: a.MimeType,
						SizeBytes: a.SizeBytes, DurationMS: a.DurationMS, PreviewURL: a.PreviewURL,
					})
				}
			}
		} else {
			for _, pm := range p.Media {
				chosenMedia = append(chosenMedia, validator.MediaInput{
					ID: pm.Asset.ID, MediaKind: pm.Asset.MediaKind, MimeType: pm.Asset.MimeType,
					SizeBytes: pm.Asset.SizeBytes, DurationMS: pm.Asset.DurationMS, PreviewURL: pm.Asset.PreviewURL,
				})
			}
		}

		var customCover *validator.MediaInput
		var igOpts struct {
			CoverMediaID *string `json:"cover_media_id"`
		}
		if len(tgt.PlatformOptions) > 0 && json.Unmarshal(tgt.PlatformOptions, &igOpts) == nil && igOpts.CoverMediaID != nil && *igOpts.CoverMediaID != "" {
			if cov, ok := assetMap[*igOpts.CoverMediaID]; ok {
				mi := validator.MediaInput{
					ID: cov.ID, MediaKind: cov.MediaKind, MimeType: cov.MimeType,
					SizeBytes: cov.SizeBytes, DurationMS: cov.DurationMS, PreviewURL: cov.PreviewURL,
				}
				customCover = &mi
			}
		}

		st := acctStates[tgt.SocialAccountID]
		tgtIssues := validator.ValidateTarget(s.publisherMode, validator.TargetInput{
			TargetID:        tgt.ID,
			SocialAccountID: tgt.SocialAccountID,
			Platform:        tgt.Platform,
			Disconnected:    st.disconnected,
			HealthStatus:    st.health,
			Caption:         capStr,
			Media:           chosenMedia,
			PlatformOptions: tgt.PlatformOptions,
			CustomCover:     customCover,
		})
		issues = append(issues, tgtIssues...)
	}

	if len(issues) > 0 {
		appErr := auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_FAILED", "One or more targets failed platform validation", nil)
		appErr.Issues = issues
		return appErr
	}
	return nil
}

func (s *Service) Schedule(ctx context.Context, workspaceID, postID string, scheduledAt time.Time, expectedUpdatedAt *time.Time) (*Post, error) {
	if scheduledAt.IsZero() {
		return nil, auth.NewError(http.StatusUnprocessableEntity, "VALIDATION_INVALID_SCHEDULE_TIME", "scheduled_at is required", nil)
	}
	p, err := s.GetByID(ctx, workspaceID, postID)
	if err != nil {
		return nil, err
	}
	if p.Status == "publishing" {
		return nil, auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Post is currently publishing", nil)
	}
	if p.Status == "posted" {
		return nil, auth.NewError(http.StatusConflict, "POST_ALREADY_POSTED", "Posted archive entries cannot be rescheduled", nil)
	}
	if expectedUpdatedAt != nil && !p.UpdatedAt.UTC().Truncate(time.Microsecond).Equal(expectedUpdatedAt.UTC().Truncate(time.Microsecond)) {
		return nil, auth.NewError(http.StatusConflict, "POST_CONFLICT", "Post was updated by another session", map[string]any{"updated_at": p.UpdatedAt})
	}
	if err := s.validatePostTargets(ctx, workspaceID, p, nil); err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var lockedStatus string
	var lockedUpdatedAt time.Time
	err = tx.QueryRow(ctx, `SELECT status, updated_at FROM posts WHERE id = $1 AND workspace_id = $2 FOR UPDATE`, postID, workspaceID).Scan(&lockedStatus, &lockedUpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.NewError(http.StatusNotFound, "POST_NOT_FOUND", "Post not found", nil)
		}
		return nil, err
	}
	if lockedStatus == "publishing" {
		return nil, auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Post is currently publishing", nil)
	}
	if expectedUpdatedAt != nil && !lockedUpdatedAt.UTC().Truncate(time.Microsecond).Equal(expectedUpdatedAt.UTC().Truncate(time.Microsecond)) {
		return nil, auth.NewError(http.StatusConflict, "POST_CONFLICT", "Post was updated by another session", map[string]any{"updated_at": lockedUpdatedAt})
	}

	schedUTC := scheduledAt.UTC()
	if _, err := tx.Exec(ctx,
		`UPDATE posts SET status = 'scheduled', scheduled_at = $3, updated_at = NOW() WHERE id = $1 AND workspace_id = $2`,
		postID, workspaceID, schedUTC,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE post_targets
		 SET status = 'scheduled', attempt_count = 0, next_attempt_at = $2, locked_at = NULL,
		     last_error_code = NULL, last_error_message = NULL, updated_at = NOW()
		 WHERE post_id = $1 AND status <> 'posted'`,
		postID, schedUTC,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, workspaceID, postID)
}

func (s *Service) PublishNow(ctx context.Context, workspaceID, postID string, expectedUpdatedAt *time.Time) (*Post, error) {
	return s.Schedule(ctx, workspaceID, postID, time.Now().UTC(), expectedUpdatedAt)
}

func (s *Service) Unschedule(ctx context.Context, workspaceID, postID string) (*Post, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM posts WHERE id = $1 AND workspace_id = $2 FOR UPDATE`, postID, workspaceID).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, auth.NewError(http.StatusNotFound, "POST_NOT_FOUND", "Post not found", nil)
		}
		return nil, err
	}
	if status == "publishing" {
		return nil, auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Post is currently publishing", nil)
	}
	if status != "scheduled" {
		return nil, auth.NewError(http.StatusConflict, "POST_NOT_SCHEDULED", "Only scheduled posts can be unscheduled", nil)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE posts SET status = 'ready', scheduled_at = NULL, updated_at = NOW() WHERE id = $1 AND workspace_id = $2`,
		postID, workspaceID,
	); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE post_targets
		 SET status = 'pending', next_attempt_at = NULL, locked_at = NULL, updated_at = NOW()
		 WHERE post_id = $1 AND status <> 'posted'`,
		postID,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, workspaceID, postID)
}

func (s *Service) RetryFailed(ctx context.Context, workspaceID, postID string) (*Post, error) {
	p, err := s.GetByID(ctx, workspaceID, postID)
	if err != nil {
		return nil, err
	}
	if p.Status == "publishing" {
		return nil, auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Post is currently publishing", nil)
	}
	if p.Status != "partial_failed" && p.Status != "failed" {
		return nil, auth.NewError(http.StatusConflict, "POST_NO_FAILED_TARGETS", "Post has no failed or missed targets to retry", nil)
	}
	retrySet := map[string]bool{"failed": true, "missed": true}
	if err := s.validatePostTargets(ctx, workspaceID, p, retrySet); err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var st string
	if err := tx.QueryRow(ctx, `SELECT status FROM posts WHERE id = $1 AND workspace_id = $2 FOR UPDATE`, postID, workspaceID).Scan(&st); err != nil {
		return nil, err
	}
	if st == "publishing" {
		return nil, auth.NewError(http.StatusConflict, "POST_PUBLISHING_LOCKED", "Post is currently publishing", nil)
	}

	tag, err := tx.Exec(ctx,
		`UPDATE post_targets
		 SET status = 'scheduled', attempt_count = 0, next_attempt_at = NOW(), locked_at = NULL,
		     last_error_code = NULL, last_error_message = NULL, updated_at = NOW()
		 WHERE post_id = $1 AND status IN ('failed', 'missed') AND remote_post_id IS NULL`,
		postID,
	)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, auth.NewError(http.StatusConflict, "POST_NO_FAILED_TARGETS", "No eligible failed or missed targets", nil)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE posts SET scheduled_at = COALESCE(scheduled_at, NOW()), updated_at = NOW() WHERE id = $1`,
		postID,
	); err != nil {
		return nil, err
	}
	if _, err := RollupPostStatusTx(ctx, tx, postID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, workspaceID, postID)
}
