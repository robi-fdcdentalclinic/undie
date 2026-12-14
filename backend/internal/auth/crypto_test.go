package auth

import (
	"strings"
	"testing"
)

func TestEncryptDecryptSecret(t *testing.T) {
	key := "super-secret-auth-key"
	plain := "ghp_1234567890abcdef"
	enc, err := EncryptSecret(key, plain)
	if err != nil {
		t.Fatalf("encrypt err: %v", err)
	}
	if !strings.HasPrefix(enc, encPrefix) || enc == plain {
		t.Fatalf("expected encrypted payload, got %q", enc)
	}
	dec, err := DecryptSecret(key, enc)
	if err != nil {
		t.Fatalf("decrypt err: %v", err)
	}
	if dec != plain {
		t.Fatalf("expected %q, got %q", plain, dec)
	}
	legacy, err := DecryptSecret(key, "legacy_plain_token")
	if err != nil || legacy != "legacy_plain_token" {
		t.Fatalf("expected passthrough for legacy plaintext, got %q (%v)", legacy, err)
	}
}
