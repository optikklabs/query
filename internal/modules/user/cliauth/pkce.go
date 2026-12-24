package cliauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
)

const (
	CallbackPath       = "/callback"
	codeChallengeLen   = 43
	minCodeVerifierLen = 43
	maxCodeVerifierLen = 128
	codeChallengeS256  = "S256"
)

// ValidateLoopbackRedirectURI accepts only http://127.0.0.1:<port>/callback or
// http://[::1]:<port>/callback with no userinfo, query, or fragment.
func ValidateLoopbackRedirectURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("redirectUri is not a valid URL")
	}
	if u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("redirectUri must be an http loopback callback URL")
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "::1" {
		return errors.New("redirectUri host must be 127.0.0.1 or ::1")
	}
	portStr := u.Port()
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("redirectUri must include a valid explicit port")
	}
	if u.Path != CallbackPath {
		return errors.New("redirectUri path must be /callback")
	}
	return nil
}

func ValidateCodeChallenge(challenge, method string) error {
	if method != codeChallengeS256 {
		return errors.New("codeChallengeMethod must be S256")
	}
	if len(challenge) != codeChallengeLen {
		return errors.New("codeChallenge must be a 43-character base64url SHA-256 digest")
	}
	if _, err := base64.RawURLEncoding.DecodeString(challenge); err != nil {
		return errors.New("codeChallenge must be valid base64url")
	}
	return nil
}

func VerifyPKCE(codeVerifier, expectedChallenge string) bool {
	if len(codeVerifier) < minCodeVerifierLen || len(codeVerifier) > maxCodeVerifierLen {
		return false
	}
	sum := sha256.Sum256([]byte(codeVerifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(expectedChallenge)) == 1
}
