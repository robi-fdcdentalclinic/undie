package api

import (
	"testing"
)

func TestOAuthClaimExtraction(t *testing.T) {
	profile := map[string]any{
		"sub": "12345",
		"user": map[string]any{
			"username": "alice",
			"email":    "alice@corp.local",
		},
		"groups": []any{"developers", "platform-admins"},
	}

	if got := extractClaimString(profile, "user.username", "sub"); got != "alice" {
		t.Fatalf("expected alice, got %q", got)
	}
	if got := extractClaimString(profile, "user.email"); got != "alice@corp.local" {
		t.Fatalf("expected email, got %q", got)
	}
	if !hasClaimValue(profile, "groups", "platform-admins") {
		t.Fatal("expected platform-admins group match")
	}
	if hasClaimValue(profile, "groups", "unknown") {
		t.Fatal("unexpected group match")
	}
}
