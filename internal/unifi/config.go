// Package unifi is a read-only client for the UniFi Network Integration API
// (v1) served by a UniFi console under /proxy/network/integration.
//
// Every request goes through a transport that refuses any method other than
// GET and HEAD, and the console's self-signed certificate is pinned by its
// SHA-256 fingerprint.
package unifi

import (
	"context"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// Environment variable names read by ConfigFromEnv (see also keysource.go).
const (
	EnvHost       = "UFI_HOST"
	EnvAPIKey     = "UFI_API_KEY" //nolint:gosec // variable name, not a credential
	EnvCertSHA256 = "UFI_CERT_SHA256"
	// EnvCAFile names a PEM file of CA certificates to trust instead of the
	// system's, for a console with a certificate from a private CA.
	EnvCAFile = "UFI_CA_FILE"
)

// Configuration errors. They are wrapped with more detail, so compare with
// errors.Is.
var (
	ErrMissingHost        = errors.New(EnvHost + " is not set")
	ErrMissingKey         = errors.New("no API key source is set")
	ErrMissingFingerprint = errors.New(EnvCertSHA256 + " is not set")
	ErrBadHost            = errors.New(EnvHost + " is invalid")
	ErrBadFingerprint     = errors.New(EnvCertSHA256 + " is invalid")
	ErrBadCAFile          = errors.New(EnvCAFile + " is invalid")
	ErrTLSConflict        = errors.New(EnvCertSHA256 + " and " + EnvCAFile + " are both set")
)

// Config holds what is needed to reach a console.
type Config struct {
	// Host is the console's base URL, e.g. https://192.168.1.1.
	Host *url.URL
	// APIKey is sent in the X-API-Key header.
	APIKey string
	// CertSHA256, if set, pins the console's leaf certificate by the
	// SHA-256 digest of its DER encoding; nothing else is trusted.
	CertSHA256 []byte
	// RootCAs, if set and there is no pin, replaces the system's trusted
	// CAs. With neither, the certificate must verify against the system's.
	RootCAs *x509.CertPool
	// CAFile is where RootCAs came from, for display.
	CAFile string
}

// TLSMode describes how the console's certificate is checked.
func (c Config) TLSMode() string {
	switch {
	case c.CertSHA256 != nil:
		return "pinned " + ColonHex(c.CertSHA256)
	case c.RootCAs != nil:
		return "CAs from " + c.CAFile
	}
	return "system CAs"
}

// ColonHex formats b as lower-case hex pairs separated by colons.
func ColonHex(b []byte) string {
	h := hex.EncodeToString(b)
	var s strings.Builder
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			s.WriteByte(':')
		}
		s.WriteString(h[i : i+2])
	}
	return s.String()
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
	if err := TLSFrom(getenv, &cfg); err != nil {
		return cfg, KeySource{}, err
	}
	src, err := ResolveKeySource(getenv)
	return cfg, src, err
}

// TLSFrom reads how to check the console's certificate into cfg: a pin
// (UFI_CERT_SHA256), a CA file (UFI_CA_FILE), or neither, which means
// the system's CAs. Setting both is an error.
func TLSFrom(getenv func(string) string, cfg *Config) error {
	rawFP := strings.TrimSpace(getenv(EnvCertSHA256))
	caFile := strings.TrimSpace(getenv(EnvCAFile))
	switch {
	case rawFP != "" && caFile != "":
		return fmt.Errorf("%w; a pin trusts exactly one certificate and a CA file trusts what it signs: unset one", ErrTLSConflict)
	case rawFP != "":
		fp, err := ParseFingerprint(rawFP)
		if err != nil {
			return err
		}
		cfg.CertSHA256 = fp
	case caFile != "":
		pool, err := LoadCAFile(caFile)
		if err != nil {
			return err
		}
		cfg.RootCAs, cfg.CAFile = pool, caFile
	case cfg.Host != nil && net.ParseIP(cfg.Host.Hostname()) != nil:
		// Public CAs don't issue certificates for (private) IP addresses,
		// so system CAs can never verify an IP host. This is almost
		// always a forgotten pin: say so now, before any key prompt.
		return fmt.Errorf(`%w; a console reached by IP address needs its certificate pinned:

  %s

and set %s to the hex value (colons are fine). For a CA-signed
certificate, set %s to the name on the certificate instead, or %s for
a private CA%s`, ErrMissingFingerprint, FingerprintCommand(cfg.Host), EnvCertSHA256, EnvHost, EnvCAFile,
			legacyHint(getenv, EnvCertSHA256, EnvCAFile))
	}
	return nil
}

// LoadCAFile reads PEM CA certificates. The file must hold at least one.
func LoadCAFile(path string) (*x509.CertPool, error) {
	b, err := os.ReadFile(path) //nolint:gosec // path comes from the user's own environment
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadCAFile, err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(b) {
		return nil, fmt.Errorf("%w: no PEM certificates in %s", ErrBadCAFile, path)
	}
	return pool, nil
}

// legacyNames maps the names ufi read before it used the UFI_ prefix to
// the current ones. They are never read; they only explain a missing
// setting. (UNIFI_* is also used by other UniFi tools, so a set old name
// alone is not an error.)
var legacyNames = map[string]string{ //nolint:gosec // variable names, not credentials
	EnvHost:                 "UNIFI_HOST",
	EnvCertSHA256:           "UNIFI_CERT_SHA256",
	EnvCAFile:               "UNIFI_CA_FILE",
	EnvAPIKey:               "UNIFI_API_KEY",
	EnvAPIKeyFile:           "UNIFI_API_KEY_FILE",
	EnvAPIKeyCommand:        "UNIFI_API_KEY_COMMAND",
	EnvAPIKeyCommandTimeout: "UNIFI_API_KEY_COMMAND_TIMEOUT",
}

// legacyHint names old variables that are set for the missing settings
// names, or returns "".
func legacyHint(getenv func(string) string, names ...string) string {
	var renames []string
	for _, n := range names {
		if old := legacyNames[n]; getenv(n) == "" && strings.TrimSpace(getenv(old)) != "" {
			renames = append(renames, old+" to "+n)
		}
	}
	if len(renames) == 0 {
		return ""
	}
	return "\nufi now reads UFI_* variables; rename " + strings.Join(renames, ", ")
}

// HostFrom reads and validates UFI_HOST.
func HostFrom(getenv func(string) string) (*url.URL, error) {
	rawHost := strings.TrimSpace(getenv(EnvHost))
	if rawHost == "" {
		return nil, fmt.Errorf("%w (example: https://192.168.1.1)%s", ErrMissingHost, legacyHint(getenv, EnvHost))
	}
	return ParseHost(rawHost)
}

// ParseHost validates an https URL with no path beyond "/".
func ParseHost(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBadHost, err)
	}
	if u.Scheme != "https" || u.Host == "" {
		if !strings.Contains(raw, "://") && raw != "" {
			return nil, fmt.Errorf("%w: want https://<gateway>, got %q (did you mean https://%s?)", ErrBadHost, raw, strings.TrimRight(raw, "/"))
		}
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
