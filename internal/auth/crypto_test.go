package auth

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("DraftKuy-Secret-2026")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	ok, err := VerifyPassword("DraftKuy-Secret-2026", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password match, ok=%v err=%v", ok, err)
	}
	bad, err := VerifyPassword("wrong-password", hash)
	if err != nil || bad {
		t.Fatalf("expected mismatch to return false, bad=%v err=%v", bad, err)
	}
}

func TestEncryptDecryptAESGCM(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	secret := []byte("oauth-refresh-token-xyz")
	ct, err := Encrypt(key, secret)
	if err != nil {
		t.Fatalf("Encrypt error: %v", err)
	}
	if bytes.Equal(ct, secret) {
		t.Fatalf("ciphertext must not equal plaintext")
	}
	pt, err := Decrypt(key, ct)
	if err != nil {
		t.Fatalf("Decrypt error: %v", err)
	}
	if !bytes.Equal(pt, secret) {
		t.Fatalf("expected %q, got %q", secret, pt)
	}
}

func TestGenerateOpaqueToken(t *testing.T) {
	raw1, hash1, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	raw2, hash2, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatal(err)
	}
	if raw1 == raw2 || bytes.Equal(hash1, hash2) {
		t.Fatalf("tokens must be random and unique")
	}
	if !bytes.Equal(HashToken(raw1), hash1) {
		t.Fatalf("HashToken must match generated hash")
	}
}
