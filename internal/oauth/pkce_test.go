package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

func TestPKCEAndSignedStateRoundtrip(t *testing.T) {
	state, verifier, challenge, err := GeneratePKCE()
	if err != nil {
		t.Fatal(err)
	}
	if len(state) < 32 || len(verifier) < 32 || challenge == "" {
		t.Fatalf("expected non-empty PKCE values, got state=%q verifier=%q challenge=%q", state, verifier, challenge)
	}
	sum := sha256.Sum256([]byte(verifier))
	wantChallenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if challenge != wantChallenge {
		t.Fatalf("challenge mismatch: got %s want %s", challenge, wantChallenge)
	}

	encKey := []byte("0123456789abcdef0123456789abcdef")
	in := StatePayload{
		State:        state,
		CodeVerifier: verifier,
		WorkspaceID:  "ws-1",
		UserID:       "user-1",
		Platform:     "x",
		ExpiresAt:    time.Now().UTC().Add(10 * time.Minute),
	}
	sealed, err := SealState(encKey, in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := OpenState(encKey, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != in.State || got.CodeVerifier != in.CodeVerifier || got.WorkspaceID != in.WorkspaceID || got.Platform != "x" {
		t.Fatalf("roundtrip mismatch: %+v", got)
	}

	// Tampered payload rejected
	var appErr *auth.AppError
	if _, err := OpenState(encKey, sealed+"x"); !errors.As(err, &appErr) || appErr.Code != "OAUTH_STATE_INVALID" {
		t.Fatalf("expected OAUTH_STATE_INVALID on tampered state, got %v", err)
	}

	// Expired payload rejected
	in.ExpiresAt = time.Now().UTC().Add(-1 * time.Minute)
	expired, _ := SealState(encKey, in)
	if _, err := OpenState(encKey, expired); !errors.As(err, &appErr) || appErr.Code != "OAUTH_STATE_INVALID" {
		t.Fatalf("expected OAUTH_STATE_INVALID on expired state, got %v", err)
	}
}
