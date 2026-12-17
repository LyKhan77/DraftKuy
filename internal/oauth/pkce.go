package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"github.com/draftkuy/draftkuy/internal/auth"
)

const StateCookieName = "draftkuy_oauth_state"

type StatePayload struct {
	State        string    `json:"state"`
	CodeVerifier string    `json:"code_verifier"`
	WorkspaceID  string    `json:"workspace_id"`
	UserID       string    `json:"user_id"`
	Platform     string    `json:"platform"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func randomURLSafe(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func GeneratePKCE() (state, verifier, challenge string, err error) {
	state, err = randomURLSafe(24)
	if err != nil {
		return "", "", "", err
	}
	verifier, err = randomURLSafe(32)
	if err != nil {
		return "", "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return state, verifier, challenge, nil
}

func SealState(encKey []byte, p StatePayload) (string, error) {
	if len(encKey) != 32 {
		return "", auth.NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Encryption key unavailable", nil)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	ct, err := auth.Encrypt(encKey, raw)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(ct), nil
}

func OpenState(encKey []byte, sealed string) (StatePayload, error) {
	var empty StatePayload
	if len(encKey) != 32 || sealed == "" {
		return empty, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "Invalid or missing OAuth state", nil)
	}
	ct, err := base64.RawURLEncoding.DecodeString(sealed)
	if err != nil {
		return empty, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "Malformed OAuth state", nil)
	}
	raw, err := auth.Decrypt(encKey, ct)
	if err != nil {
		return empty, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "Tampered OAuth state", nil)
	}
	var out StatePayload
	if err := json.Unmarshal(raw, &out); err != nil {
		return empty, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "Invalid OAuth state payload", nil)
	}
	if out.ExpiresAt.IsZero() || time.Now().UTC().After(out.ExpiresAt) {
		return empty, auth.NewError(http.StatusBadRequest, "OAUTH_STATE_INVALID", "OAuth state expired; please try connecting again", nil)
	}
	return out, nil
}
