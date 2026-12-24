package cliauth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestValidateLoopbackRedirectURI(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:54321/callback",
		"http://[::1]:8080/callback",
	}
	for _, raw := range valid {
		if err := ValidateLoopbackRedirectURI(raw); err != nil {
			t.Errorf("expected %q to be valid, got %v", raw, err)
		}
	}

	invalid := []string{
		"https://127.0.0.1:54321/callback",
		"http://localhost:54321/callback",
		"http://0.0.0.0:54321/callback",
		"http://evil.example:54321/callback",
		"http://127.0.0.1/callback",
		"http://127.0.0.1:0/callback",
		"http://127.0.0.1:54321/other",
		"http://127.0.0.1:54321/callback?a=1",
		"http://127.0.0.1:54321/callback#frag",
		"http://user@127.0.0.1:54321/callback",
	}
	for _, raw := range invalid {
		if err := ValidateLoopbackRedirectURI(raw); err == nil {
			t.Errorf("expected %q to be rejected", raw)
		}
	}
}

func TestVerifyPKCE(t *testing.T) {
	verifier := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	if err := ValidateCodeChallenge(challenge, "S256"); err != nil {
		t.Fatalf("ValidateCodeChallenge: %v", err)
	}
	if err := ValidateCodeChallenge(challenge, "plain"); err == nil {
		t.Fatal("expected plain method to be rejected")
	}
	if !VerifyPKCE(verifier, challenge) {
		t.Fatal("expected matching verifier to succeed")
	}
	if VerifyPKCE(verifier+"x", challenge) {
		t.Fatal("expected wrong verifier to fail")
	}
	if VerifyPKCE("too-short", challenge) {
		t.Fatal("expected short verifier to fail")
	}
}
