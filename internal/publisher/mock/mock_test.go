package mock

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/accounts"
	"github.com/draftkuy/draftkuy/internal/publisher"
)

func TestMockAdapterBehaviorAndValidation(t *testing.T) {
	a := New("x")
	if a.Platform() != "x" {
		t.Fatalf("expected platform x, got %s", a.Platform())
	}
	acc := accounts.SocialAccount{ID: "a1", Platform: "x", Username: "@demo", HealthStatus: "active", IsMock: true}

	// Default success
	res, err := a.Publish(context.Background(), "", acc, publisher.PublishRequest{
		TargetID: "tgt-1",
		Caption:  "Hello world",
	})
	if err != nil || !strings.HasPrefix(res.RemotePostID, "mock_x_") {
		t.Fatalf("unexpected default publish result: %+v err=%v", res, err)
	}

	// Transient marker
	_, err = a.Publish(context.Background(), "", acc, publisher.PublishRequest{
		TargetID: "tgt-2",
		Caption:  "Test [MOCK_TRANSIENT]",
	})
	if !publisher.IsTransient(err) {
		t.Fatalf("expected TransientError, got %v", err)
	}

	// Permanent marker
	_, err = a.Publish(context.Background(), "", acc, publisher.PublishRequest{
		TargetID: "tgt-3",
		Caption:  "Test [MOCK_PERMANENT]",
	})
	if err == nil || publisher.IsTransient(err) {
		t.Fatalf("expected PermanentError, got %v", err)
	}

	// Delay marker respects context cancellation
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = a.Publish(ctx, "", acc, publisher.PublishRequest{
		TargetID: "tgt-4",
		Caption:  "[MOCK_DELAY_3S]",
	})
	if err == nil {
		t.Fatalf("expected context timeout error for delayed publish")
	}

	// Real validator enforced (>280 chars on X)
	issues := a.ValidateDraft(context.Background(), acc, strings.Repeat("x", 285), nil, nil, nil)
	if len(issues) == 0 || issues[0].Code != "VALIDATION_CAPTION_TOO_LONG" {
		t.Fatalf("expected real validator issue, got %+v", issues)
	}
}
