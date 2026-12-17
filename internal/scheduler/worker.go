package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/auth"
	"github.com/draftkuy/draftkuy/internal/media"
	"github.com/draftkuy/draftkuy/internal/notifier"
	"github.com/draftkuy/draftkuy/internal/posts"
	"github.com/draftkuy/draftkuy/internal/publisher"
	"github.com/draftkuy/draftkuy/internal/storage"
	"github.com/draftkuy/draftkuy/internal/validator"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxConcurrent      = 3
	targetTimeout      = 5 * time.Minute
	staleLockAge       = 10 * time.Minute
	graceWindow        = 2 * time.Hour
	pollInterval       = 30 * time.Second
	staleSweepInterval = 5 * time.Minute
)

var backoffSchedule = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
}

type Worker struct {
	pool     *pgxpool.Pool
	store    storage.StorageProvider
	mediaSvc *media.Service
	notifSvc *notifier.Service
	encKey   []byte
	adapters map[string]publisher.PublisherAdapter
	wakeCh   chan struct{}
	sem      chan struct{}
	activeWG sync.WaitGroup
}

func NewWorker(
	pool *pgxpool.Pool,
	store storage.StorageProvider,
	mediaSvc *media.Service,
	notifSvc *notifier.Service,
	encKey []byte,
	adapters map[string]publisher.PublisherAdapter,
) *Worker {
	copied := make(map[string]publisher.PublisherAdapter, len(adapters))
	for k, v := range adapters {
		copied[k] = v
	}
	return &Worker{
		pool:     pool,
		store:    store,
		mediaSvc: mediaSvc,
		notifSvc: notifSvc,
		encKey:   append([]byte(nil), encKey...),
		adapters: copied,
		wakeCh:   make(chan struct{}, 1),
		sem:      make(chan struct{}, maxConcurrent),
	}
}

func (w *Worker) Wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}

func (w *Worker) Start(ctx context.Context) {
	if err := w.RecoverStaleLocks(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("scheduler initial stale lock sweep error: %v", err)
	}
	if err := w.CheckTokenHealth(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("scheduler initial token health error: %v", err)
	}
	if err := w.RunOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("scheduler initial run error: %v", err)
	}

	pollTicker := time.NewTicker(pollInterval)
	staleTicker := time.NewTicker(staleSweepInterval)
	healthTicker := time.NewTicker(tokenHealthInterval)
	defer pollTicker.Stop()
	defer staleTicker.Stop()
	defer healthTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			w.activeWG.Wait()
			return
		case <-pollTicker.C:
			if err := w.RunOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("scheduler poll error: %v", err)
			}
		case <-w.wakeCh:
			if err := w.RunOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("scheduler wake run error: %v", err)
			}
		case <-staleTicker.C:
			if err := w.RecoverStaleLocks(ctx); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("scheduler stale lock sweep error: %v", err)
			}
		case <-healthTicker.C:
			if err := w.CheckTokenHealth(ctx); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("scheduler token health sweep error: %v", err)
			}
		}
	}
}

type targetJob struct {
	targetID        string
	postID          string
	workspaceID     string
	socialAccountID string
	platform        string
	username        string
	postTitle       string
	baseCaption     string
	captionOverride *string
	mediaOverride   json.RawMessage
	platformOptions json.RawMessage
	attemptCount    int
	accessTokenEnc  []byte
	account         accounts.SocialAccount
}

func (w *Worker) RecoverStaleLocks(ctx context.Context) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT pt.id, pt.post_id, pt.workspace_id, pt.attempt_count, p.title, sa.platform, sa.username
		 FROM post_targets pt
		 JOIN posts p ON p.id = pt.post_id
		 JOIN social_accounts sa ON sa.id = pt.social_account_id
		 WHERE pt.status = 'publishing' AND pt.locked_at IS NOT NULL AND pt.locked_at < NOW() - INTERVAL '10 minutes'
		 FOR UPDATE OF pt SKIP LOCKED`,
	)
	if err != nil {
		return err
	}

	type staleRow struct {
		targetID, postID, workspaceID, title, platform, username string
		attemptCount                                             int
	}
	var stale []staleRow
	postIDs := make(map[string]struct{})
	for rows.Next() {
		var r staleRow
		if err := rows.Scan(&r.targetID, &r.postID, &r.workspaceID, &r.attemptCount, &r.title, &r.platform, &r.username); err != nil {
			rows.Close()
			return err
		}
		stale = append(stale, r)
		postIDs[r.postID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if len(stale) == 0 {
		return nil
	}

	const errCode = "STALE_PUBLISH_LOCK"
	const errMsg = "Publishing lock timed out; verify remotely before retrying"
	for _, r := range stale {
		if _, err := tx.Exec(ctx,
			`UPDATE post_targets
			 SET status = 'failed', locked_at = NULL, last_error_code = $2, last_error_message = $3, updated_at = NOW()
			 WHERE id = $1`,
			r.targetID, errCode, errMsg,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO publish_logs (workspace_id, post_target_id, attempt_number, outcome, error_code, detail)
			 VALUES ($1, $2, $3, 'stale_recovered', $4, $5)`,
			r.workspaceID, r.targetID, r.attemptCount, errCode, errMsg,
		); err != nil {
			return err
		}
	}

	for _, pid := range sortedKeys(postIDs) {
		if _, err := posts.RollupPostStatusTx(ctx, tx, pid); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if w.notifSvc != nil {
		for _, r := range stale {
			_ = w.notifSvc.Notify(ctx, r.workspaceID, notifier.Event{
				Kind:         "publish_failed",
				TitleKey:     "notifPublishFailed",
				PostID:       r.postID,
				PostTitle:    r.title,
				Platform:     r.platform,
				Username:     r.username,
				ErrorCode:    errCode,
				ErrorMessage: errMsg,
			})
		}
	}
	return nil
}

func (w *Worker) RunOnce(ctx context.Context) error {
	if err := w.sweepMissedGrace(ctx); err != nil {
		return err
	}

	acquired := 0
	for acquired < maxConcurrent {
		select {
		case w.sem <- struct{}{}:
			acquired++
		default:
			goto claimedLoop
		}
	}
claimedLoop:
	if acquired == 0 {
		return nil
	}

	jobs, err := w.claimDueTargets(ctx, acquired)
	if err != nil {
		for i := 0; i < acquired; i++ {
			<-w.sem
		}
		return err
	}

	unused := acquired - len(jobs)
	for i := 0; i < unused; i++ {
		<-w.sem
	}
	if len(jobs) == 0 {
		return nil
	}

	var runWG sync.WaitGroup
	for _, job := range jobs {
		j := job
		runWG.Add(1)
		w.activeWG.Add(1)
		go func() {
			defer runWG.Done()
			defer w.activeWG.Done()
			defer func() { <-w.sem }()

			tctx, cancel := context.WithTimeout(ctx, targetTimeout)
			defer cancel()
			w.executeTarget(tctx, j)
		}()
	}
	runWG.Wait()
	return nil
}

func (w *Worker) sweepMissedGrace(ctx context.Context) error {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	cutoff := time.Now().UTC().Add(-graceWindow)
	rows, err := tx.Query(ctx,
		`SELECT pt.id, pt.post_id, pt.workspace_id, p.title, sa.platform, sa.username
		 FROM post_targets pt
		 JOIN posts p ON p.id = pt.post_id
		 JOIN social_accounts sa ON sa.id = pt.social_account_id
		 WHERE pt.status = 'scheduled' AND pt.attempt_count = 0 AND pt.next_attempt_at <= $1
		 FOR UPDATE OF pt SKIP LOCKED`,
		cutoff,
	)
	if err != nil {
		return err
	}

	type missedRow struct {
		targetID, postID, workspaceID, title, platform, username string
	}
	var missed []missedRow
	postIDs := make(map[string]struct{})
	for rows.Next() {
		var r missedRow
		if err := rows.Scan(&r.targetID, &r.postID, &r.workspaceID, &r.title, &r.platform, &r.username); err != nil {
			rows.Close()
			return err
		}
		missed = append(missed, r)
		postIDs[r.postID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	if len(missed) == 0 {
		return nil
	}

	const errCode = "MISSED_GRACE_WINDOW"
	const errMsg = "Missed scheduled time beyond 2-hour grace window"
	for _, r := range missed {
		if _, err := tx.Exec(ctx,
			`UPDATE post_targets
			 SET status = 'missed', last_error_code = $2, last_error_message = $3, updated_at = NOW()
			 WHERE id = $1`,
			r.targetID, errCode, errMsg,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO publish_logs (workspace_id, post_target_id, attempt_number, outcome, error_code, detail)
			 VALUES ($1, $2, 0, 'missed', $3, $4)`,
			r.workspaceID, r.targetID, errCode, errMsg,
		); err != nil {
			return err
		}
	}

	for _, pid := range sortedKeys(postIDs) {
		if _, err := posts.RollupPostStatusTx(ctx, tx, pid); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if w.notifSvc != nil {
		for _, r := range missed {
			_ = w.notifSvc.Notify(ctx, r.workspaceID, notifier.Event{
				Kind:         "missed_schedule",
				TitleKey:     "notifMissedSchedule",
				PostID:       r.postID,
				PostTitle:    r.title,
				Platform:     r.platform,
				Username:     r.username,
				ErrorCode:    errCode,
				ErrorMessage: errMsg,
			})
		}
	}
	return nil
}

func (w *Worker) claimDueTargets(ctx context.Context, limit int) ([]targetJob, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	now := time.Now().UTC()
	rows, err := tx.Query(ctx,
		`SELECT pt.id, pt.post_id, pt.workspace_id, pt.social_account_id,
		        pt.caption_override, pt.media_ids_override, pt.platform_options, pt.attempt_count,
		        p.title, p.base_caption,
		        sa.platform, sa.external_account_id, sa.username, sa.display_name, sa.avatar_url,
		        sa.token_expires_at, sa.health_status, sa.last_error, sa.is_mock, sa.disconnected_at,
		        sa.created_at, sa.updated_at, sa.access_token_enc
		 FROM post_targets pt
		 JOIN posts p ON p.id = pt.post_id
		 JOIN social_accounts sa ON sa.id = pt.social_account_id
		 WHERE pt.status = 'scheduled' AND pt.next_attempt_at <= GREATEST(NOW(), $2) AND pt.remote_post_id IS NULL
		 ORDER BY pt.next_attempt_at ASC
		 FOR UPDATE OF pt SKIP LOCKED
		 LIMIT $1`,
		limit, now,
	)
	if err != nil {
		return nil, err
	}

	var jobs []targetJob
	postIDs := make(map[string]struct{})
	for rows.Next() {
		var j targetJob
		var ovrBytes, optsBytes []byte
		if err := rows.Scan(
			&j.targetID, &j.postID, &j.workspaceID, &j.socialAccountID,
			&j.captionOverride, &ovrBytes, &optsBytes, &j.attemptCount,
			&j.postTitle, &j.baseCaption,
			&j.account.Platform, &j.account.ExternalAccountID, &j.account.Username, &j.account.DisplayName, &j.account.AvatarURL,
			&j.account.TokenExpiresAt, &j.account.HealthStatus, &j.account.LastError, &j.account.IsMock, &j.account.DisconnectedAt,
			&j.account.CreatedAt, &j.account.UpdatedAt, &j.accessTokenEnc,
		); err != nil {
			rows.Close()
			return nil, err
		}
		j.account.ID = j.socialAccountID
		j.account.WorkspaceID = j.workspaceID
		j.platform = j.account.Platform
		j.username = j.account.Username
		if len(ovrBytes) > 0 {
			j.mediaOverride = json.RawMessage(ovrBytes)
		}
		if len(optsBytes) > 0 {
			j.platformOptions = json.RawMessage(optsBytes)
		}
		jobs = append(jobs, j)
		postIDs[j.postID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if len(jobs) == 0 {
		return nil, nil
	}

	for _, j := range jobs {
		if _, err := tx.Exec(ctx,
			`UPDATE post_targets SET status = 'publishing', locked_at = NOW(), updated_at = NOW() WHERE id = $1`,
			j.targetID,
		); err != nil {
			return nil, err
		}
	}
	for _, pid := range sortedKeys(postIDs) {
		if _, err := posts.RollupPostStatusTx(ctx, tx, pid); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (w *Worker) executeTarget(ctx context.Context, j targetJob) {
	adapter, ok := w.adapters[j.platform]
	if !ok {
		w.recordFailure(ctx, j, &publisher.PermanentError{
			Code:    "ADAPTER_NOT_CONFIGURED",
			Message: fmt.Sprintf("No publisher adapter registered for platform %s", j.platform),
		})
		return
	}

	var accessToken string
	if len(j.accessTokenEnc) > 0 && len(w.encKey) == 32 {
		dec, err := auth.Decrypt(w.encKey, j.accessTokenEnc)
		if err != nil {
			w.recordFailure(ctx, j, &publisher.PermanentError{
				Code:    "TOKEN_DECRYPT_FAILED",
				Message: "Failed to decrypt social account token; please reconnect account",
			})
			return
		}
		accessToken = string(dec)
	}

	mediaInputs, coverInput, err := w.hydrateTargetMedia(ctx, j)
	if err != nil {
		w.recordFailure(ctx, j, &publisher.TransientError{
			Code:    "MEDIA_HYDRATE_ERROR",
			Message: err.Error(),
		})
		return
	}

	caption := j.baseCaption
	if j.captionOverride != nil {
		caption = *j.captionOverride
	}

	res, err := adapter.Publish(ctx, accessToken, j.account, publisher.PublishRequest{
		PostID:          j.postID,
		TargetID:        j.targetID,
		PostTitle:       j.postTitle,
		Caption:         caption,
		Media:           mediaInputs,
		PlatformOptions: j.platformOptions,
		CustomCover:     coverInput,
	})
	if err != nil {
		w.recordFailure(ctx, j, err)
		return
	}

	w.recordSuccess(ctx, j, res)
}

func (w *Worker) hydrateTargetMedia(ctx context.Context, j targetJob) ([]validator.MediaInput, *validator.MediaInput, error) {
	var mediaIDs []string
	if len(j.mediaOverride) > 0 && string(j.mediaOverride) != "null" {
		_ = json.Unmarshal(j.mediaOverride, &mediaIDs)
	} else {
		rows, err := w.pool.Query(ctx, `SELECT media_id FROM post_media WHERE post_id = $1 ORDER BY position ASC`, j.postID)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var mid string
			if err := rows.Scan(&mid); err != nil {
				rows.Close()
				return nil, nil, err
			}
			mediaIDs = append(mediaIDs, mid)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rows.Close()
	}

	var coverID string
	if len(j.platformOptions) > 0 {
		var opts struct {
			CoverMediaID *string `json:"cover_media_id"`
		}
		if json.Unmarshal(j.platformOptions, &opts) == nil && opts.CoverMediaID != nil {
			coverID = *opts.CoverMediaID
		}
	}

	allIDs := append([]string(nil), mediaIDs...)
	if coverID != "" {
		allIDs = append(allIDs, coverID)
	}
	if len(allIDs) == 0 || w.mediaSvc == nil {
		return nil, nil, nil
	}

	assets, err := w.mediaSvc.GetByIDs(ctx, j.workspaceID, allIDs)
	if err != nil {
		return nil, nil, err
	}

	toInput := func(a media.MediaAsset) validator.MediaInput {
		return validator.MediaInput{
			ID:         a.ID,
			MediaKind:  a.MediaKind,
			MimeType:   a.MimeType,
			SizeBytes:  a.SizeBytes,
			DurationMS: a.DurationMS,
			PreviewURL: a.PreviewURL,
			StorageKey: a.StorageKey,
		}
	}

	out := make([]validator.MediaInput, 0, len(mediaIDs))
	for _, id := range mediaIDs {
		if a, ok := assets[id]; ok {
			out = append(out, toInput(a))
		}
	}
	var cover *validator.MediaInput
	if coverID != "" {
		if a, ok := assets[coverID]; ok {
			ci := toInput(a)
			cover = &ci
		}
	}
	return out, cover, nil
}

func (w *Worker) recordSuccess(ctx context.Context, j targetJob, res publisher.PublishResult) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		log.Printf("scheduler recordSuccess begin error: %v", err)
		return
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT 1 FROM posts WHERE id = $1 FOR UPDATE`, j.postID); err != nil {
		log.Printf("scheduler recordSuccess lock post error: %v", err)
		return
	}

	attemptNum := j.attemptCount + 1
	if _, err := tx.Exec(ctx,
		`UPDATE post_targets
		 SET status = 'posted', remote_post_id = $2, remote_post_url = $3, posted_at = NOW(),
		     locked_at = NULL, last_error_code = NULL, last_error_message = NULL, updated_at = NOW()
		 WHERE id = $1`,
		j.targetID, res.RemotePostID, res.RemotePostURL,
	); err != nil {
		log.Printf("scheduler recordSuccess update error: %v", err)
		return
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO publish_logs (workspace_id, post_target_id, attempt_number, outcome, http_status, detail)
		 VALUES ($1, $2, $3, 'success', 200, $4)`,
		j.workspaceID, j.targetID, attemptNum, res.RemotePostURL,
	); err != nil {
		log.Printf("scheduler recordSuccess log insert error: %v", err)
		return
	}

	if _, err := posts.RollupPostStatusTx(ctx, tx, j.postID); err != nil {
		log.Printf("scheduler recordSuccess rollup error: %v", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("scheduler recordSuccess commit error: %v", err)
	}
}

func extractPublishError(err error) (*int, string, string) {
	var tErr *publisher.TransientError
	if errors.As(err, &tErr) {
		var status *int
		if tErr.HTTPStatus > 0 {
			s := tErr.HTTPStatus
			status = &s
		}
		code := tErr.Code
		if code == "" {
			code = "TRANSIENT_ERROR"
		}
		return status, code, tErr.Message
	}
	var pErr *publisher.PermanentError
	if errors.As(err, &pErr) {
		var status *int
		if pErr.HTTPStatus > 0 {
			s := pErr.HTTPStatus
			status = &s
		}
		code := pErr.Code
		if code == "" {
			code = "PERMANENT_ERROR"
		}
		return status, code, pErr.Message
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, "PUBLISH_TIMEOUT", err.Error()
	}
	return nil, "PUBLISH_ERROR", err.Error()
}

func (w *Worker) recordFailure(ctx context.Context, j targetJob, err error) {
	httpStatus, errCode, errMsg := extractPublishError(err)
	attemptNum := j.attemptCount + 1
	retryable := publisher.IsTransient(err) && attemptNum < len(backoffSchedule)

	tx, txErr := w.pool.Begin(ctx)
	if txErr != nil {
		log.Printf("scheduler recordFailure begin error: %v", txErr)
		return
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT 1 FROM posts WHERE id = $1 FOR UPDATE`, j.postID); err != nil {
		log.Printf("scheduler recordFailure lock post error: %v", err)
		return
	}

	outcome := "permanent_error"
	if retryable {
		outcome = "transient_error"
		nextAt := time.Now().UTC().Add(backoffSchedule[attemptNum-1])
		if _, err := tx.Exec(ctx,
			`UPDATE post_targets
			 SET status = 'scheduled', attempt_count = $2, next_attempt_at = $3, locked_at = NULL,
			     last_error_code = $4, last_error_message = $5, updated_at = NOW()
			 WHERE id = $1`,
			j.targetID, attemptNum, nextAt, errCode, errMsg,
		); err != nil {
			log.Printf("scheduler recordFailure retry update error: %v", err)
			return
		}
	} else {
		if _, err := tx.Exec(ctx,
			`UPDATE post_targets
			 SET status = 'failed', attempt_count = $2, locked_at = NULL,
			     last_error_code = $3, last_error_message = $4, updated_at = NOW()
			 WHERE id = $1`,
			j.targetID, attemptNum, errCode, errMsg,
		); err != nil {
			log.Printf("scheduler recordFailure terminal update error: %v", err)
			return
		}
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO publish_logs (workspace_id, post_target_id, attempt_number, outcome, http_status, error_code, detail)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		j.workspaceID, j.targetID, attemptNum, outcome, httpStatus, errCode, errMsg,
	); err != nil {
		log.Printf("scheduler recordFailure log insert error: %v", err)
		return
	}

	if _, err := posts.RollupPostStatusTx(ctx, tx, j.postID); err != nil {
		log.Printf("scheduler recordFailure rollup error: %v", err)
		return
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("scheduler recordFailure commit error: %v", err)
		return
	}

	if !retryable && w.notifSvc != nil {
		_ = w.notifSvc.Notify(ctx, j.workspaceID, notifier.Event{
			Kind:         "publish_failed",
			TitleKey:     "notifPublishFailed",
			PostID:       j.postID,
			PostTitle:    j.postTitle,
			Platform:     j.platform,
			Username:     j.username,
			AccountID:    j.socialAccountID,
			ErrorCode:    errCode,
			ErrorMessage: errMsg,
		})
	}
}

func sortedKeys(m map[string]struct{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
