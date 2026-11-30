// Package unifi is a read-only client for the UniFi Network Integration API
// (v1) served by a UniFi console under /proxy/network/integration.
//
// Every request goes through a transport that refuses any method other than
// GET and HEAD, and the console's self-signed certificate is pinned by its
// SHA-256 fingerprint.
package unifi

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Environment variable names read by ConfigFromEnv (see also keysource.go).
const (
	EnvHost       = "UNIFI_HOST"
	EnvAPIKey     = "UNIFI_API_KEY" //nolint:gosec // variable name, not a credential
	EnvCertSHA256 = "UNIFI_CERT_SHA256"
)

// Configuration errors. They are wrapped with more detail, so compare with
// errors.Is.
var (
	ErrMissingHost        = errors.New(EnvHost + " is not set")
	ErrMissingKey         = errors.New("no API key source is set")
	ErrMissingFingerprint = errors.New(EnvCertSHA256 + " is not set")
	ErrBadHost            = errors.New(EnvHost + " is invalid")
	ErrBadFingerprint     = errors.New(EnvCertSHA256 + " is invalid")
)

// Config holds what is needed to reach a console.
type Config struct {
	// Host is the console's base URL, e.g. https://192.168.1.1.
	Host *url.URL
	// APIKey is sent in the X-API-Key header.
	APIKey string
	// CertSHA256 is the SHA-256 digest of the console's leaf certificate (DER).
	CertSHA256 []byte
}

// ConfigFromEnv reads the configuration from the process environment.
func ConfigFromEnv(ctx context.Context) (Config, error) {
	return ConfigFrom(ctx, os.Getenv)
}

// ConfigFrom builds a Config using getenv to look up variables. The API key
// comes from the source ResolveKeySource picks, and it is read last, so a
// missing host or fingerprint never triggers a secrets prompt.
func ConfigFrom(ctx context.Context, getenv func(string) string) (Config, error) {
	cfg, src, err := Settings(getenv)
	if err != nil {
		return cfg, err
	}
	cfg.APIKey, err = src.Key(ctx)
	return cfg, err
}

// Settings reads the host, the fingerprint and the key source, without
// reading the key.
func Settings(getenv func(string) string) (Config, KeySource, error) {
	var cfg Config
	host, err := HostFrom(getenv)
	if err != nil {
		return cfg, KeySource{}, err
	}
	cfg.Host = host
	if cfg.CertSHA256, err = FingerprintFrom(getenv, host); err != nil {
		return cfg, KeySource{}, err
	}
	src, err := ResolveKeySource(getenv)
	return cfg, src, err
}

// HostFrom reads and validates UNIFI_HOST.
func HostFrom(getenv func(string) string) (*url.URL, error) {
	rawHost := strings.TrimSpace(getenv(EnvHost))
	if rawHost == "" {
		return nil, fmt.Errorf("%w (example: https://192.168.1.1)", ErrMissingHost)
	}
	return ParseHost(rawHost)
}

// FingerprintFrom reads and validates UNIFI_CERT_SHA256. host, if known,
// makes the hint for a missing value a ready-to-run command.
func FingerprintFrom(getenv func(string) string, host *url.URL) ([]byte, error) {
	rawFP := strings.TrimSpace(getenv(EnvCertSHA256))
	if rawFP == "" {
		return nil, fmt.Errorf("%w; get the gateway's certificate fingerprint with:\n\n  %s\n\nand set %s to the hex value (colons are fine)",
			ErrMissingFingerprint, FingerprintCommand(host), EnvCertSHA256)
	}
	return ParseFingerprint(rawFP)
}

// ParseHost validates an https URL with no path beyond "/".
func ParseHost(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadHost, err)
	}
	if u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("%w: want https://<gateway>, got %q", ErrBadHost, raw)
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, fmt.Errorf("%w: want only scheme and host, got %q", ErrBadHost, raw)
	}
	return u, nil
}

// ParseFingerprint accepts a SHA-256 hex digest with optional ':' separators,
// an optional "sha256 Fingerprint=" prefix as printed by openssl, in any case.
func ParseFingerprint(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if i := strings.LastIndex(s, "="); i >= 0 {
		s = s[i+1:]
	}
	s = strings.NewReplacer(":", "", " ", "").Replace(s)
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return nil, fmt.Errorf("%w: want 32 hex bytes (64 hex digits), got %q", ErrBadFingerprint, raw)
	}
	return b, nil
}

// FingerprintCommand returns the openssl command that prints host's
// certificate fingerprint.
func FingerprintCommand(host *url.URL) string {
	h := "<gateway-ip>"
	port := "443"
	if host != nil {
		h = host.Hostname()
		if p := host.Port(); p != "" {
			port = p
		}
	}
	return fmt.Sprintf("openssl s_client -connect %s:%s </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256", h, port)
}
