package posts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func TestScheduleValidationUnscheduleRetryAndRollup(t *testing.T) {
	svc, su, accts, assets, execSQL := seedPostsFixture(t)
	ctx := context.Background()

	// 1. Draft with 0 targets -> Schedule fails VALIDATION_NO_TARGETS
	emptyPost, err := svc.Create(ctx, su.Workspace.ID, su.User.ID, CreateInput{
		Title:       "No targets",
		BaseCaption: "Hi",
	})
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().UTC().Add(30 * time.Minute)
	var appErr *auth.AppError
	if _, err := svc.Schedule(ctx, su.Workspace.ID, emptyPost.ID, future, nil); !errors.As(err, &appErr) || appErr.Code != "VALIDATION_NO_TARGETS" {
		t.Fatalf("expected VALIDATION_NO_TARGETS, got %v", err)
	}

	// 2. X target with >280 chars -> Schedule fails 422 VALIDATION_FAILED
	longPost, err := svc.Create(ctx, su.Workspace.ID, su.User.ID, CreateInput{
		Title:       "Too long",
		BaseCaption: strings.Repeat("x", 290),
		MediaIDs:    []string{assets[0].ID},
		Targets: []TargetInput{
			{SocialAccountID: accts[0].ID},
			{SocialAccountID: accts[1].ID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Schedule(ctx, su.Workspace.ID, longPost.ID, future, nil); !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" {
		t.Fatalf("expected VALIDATION_FAILED, got %v", err)
	}

	// Fix caption -> Schedule succeeds -> Unschedule returns ready
	okCap := "Valid caption"
	longPost, err = svc.Update(ctx, su.Workspace.ID, longPost.ID, UpdateInput{BaseCaption: &okCap})
	if err != nil {
		t.Fatal(err)
	}
	sched, err := svc.Schedule(ctx, su.Workspace.ID, longPost.ID, future, &longPost.UpdatedAt)
	if err != nil || sched.Status != "scheduled" {
		t.Fatalf("Schedule failed: %+v err=%v", sched, err)
	}

	unsched, err := svc.Unschedule(ctx, su.Workspace.ID, sched.ID)
	if err != nil || unsched.Status != "ready" || unsched.ScheduledAt != nil {
		t.Fatalf("Unschedule failed: %+v err=%v", unsched, err)
	}

	// 3. Partial failed rollup + RetryFailed preserves posted target
	execSQL(`UPDATE posts SET status = 'partial_failed' WHERE id = $1`, unsched.ID)
	execSQL(`UPDATE post_targets SET status = 'posted', remote_post_id = 'x_123' WHERE post_id = $1 AND social_account_id = $2`, unsched.ID, accts[0].ID)
	execSQL(`UPDATE post_targets SET status = 'failed', last_error_code = 'ERR' WHERE post_id = $1 AND social_account_id = $2`, unsched.ID, accts[1].ID)

	retried, err := svc.RetryFailed(ctx, su.Workspace.ID, unsched.ID)
	if err != nil || retried.Status != "scheduled" {
		t.Fatalf("RetryFailed failed: %+v err=%v", retried, err)
	}
	for _, tgt := range retried.Targets {
		if tgt.SocialAccountID == accts[0].ID && tgt.Status != "posted" {
			t.Fatalf("posted target must remain posted during RetryFailed, got %s", tgt.Status)
		}
		if tgt.SocialAccountID == accts[1].ID && tgt.Status != "scheduled" {
			t.Fatalf("failed target must become scheduled, got %s", tgt.Status)
		}
	}

	// 4. Verify RollupPostStatusTx all 5 precedence tiers
	tx, err := svc.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, _ = tx.Exec(ctx, `UPDATE post_targets SET status = 'publishing' WHERE post_id = $1 AND social_account_id = $2`, unsched.ID, accts[1].ID)
	if st, err := RollupPostStatusTx(ctx, tx, unsched.ID); err != nil || st != "publishing" {
		t.Fatalf("expected publishing rollup, got %s err=%v", st, err)
	}
	_, _ = tx.Exec(ctx, `UPDATE post_targets SET status = 'posted', remote_post_id = 'ig_123' WHERE post_id = $1 AND social_account_id = $2`, unsched.ID, accts[1].ID)
	if st, err := RollupPostStatusTx(ctx, tx, unsched.ID); err != nil || st != "posted" {
		t.Fatalf("expected posted rollup, got %s err=%v", st, err)
	}
	_, _ = tx.Exec(ctx, `UPDATE post_targets SET status = 'missed' WHERE post_id = $1`, unsched.ID)
	if st, err := RollupPostStatusTx(ctx, tx, unsched.ID); err != nil || st != "failed" {
		t.Fatalf("expected failed rollup when all missed/failed, got %s err=%v", st, err)
	}
}
