package unifi_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
)

const fpHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestConfigFrom(t *testing.T) {
	t.Parallel()
	good := map[string]string{
		unifi.EnvHost:       "https://10.0.0.1",
		unifi.EnvAPIKey:     "k",
		unifi.EnvCertSHA256: fpHex,
	}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for kk, vv := range good {
			m[kk] = vv
		}
		m[k] = v
		return m
	}
	tests := []struct {
		name    string
		env     map[string]string
		wantErr error
		wantMsg string
	}{
		{"ok", good, nil, ""},
		{"host trailing slash", with(unifi.EnvHost, "https://10.0.0.1/"), nil, ""},
		{"host with port", with(unifi.EnvHost, "https://10.0.0.1:8443"), nil, ""},
		{"missing host", with(unifi.EnvHost, ""), unifi.ErrMissingHost, ""},
		{"http host", with(unifi.EnvHost, "http://10.0.0.1"), unifi.ErrBadHost, ""},
		{"bare ip", with(unifi.EnvHost, "10.0.0.1"), unifi.ErrBadHost, ""},
		{"host with path", with(unifi.EnvHost, "https://10.0.0.1/proxy"), unifi.ErrBadHost, ""},
		{"missing key", with(unifi.EnvAPIKey, " "), unifi.ErrMissingKey, "UNIFI_API_KEY_COMMAND"},
		{"two key sources", with(unifi.EnvAPIKeyFile, "/k"), unifi.ErrKeyConflict, "UNIFI_API_KEY and UNIFI_API_KEY_FILE"},
		{"IP host needs a pin or CA file", with(unifi.EnvCertSHA256, ""), unifi.ErrMissingFingerprint, "openssl s_client -connect 10.0.0.1:443"},
		{"named host without pin: system CAs", map[string]string{unifi.EnvHost: "https://unifi.example.com", unifi.EnvAPIKey: "k"}, nil, ""},
		{"fingerprint and CA file", with(unifi.EnvCAFile, "/ca.pem"), unifi.ErrTLSConflict, "unset one"},
		{"bad fingerprint", with(unifi.EnvCertSHA256, "abcd"), unifi.ErrBadFingerprint, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg, err := unifi.ConfigFrom(t.Context(), env(tt.env))
			if tt.wantErr == nil {
				if err != nil {
					t.Fatal(err)
				}
				wantPin := tt.env[unifi.EnvCertSHA256] != ""
				if cfg.Host.Scheme != "https" || cfg.APIKey != "k" || (len(cfg.CertSHA256) == 32) != wantPin || cfg.RootCAs != nil {
					t.Fatalf("cfg = %+v", cfg)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantMsg != "" && !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("err = %q, want it to contain %q", err, tt.wantMsg)
			}
		})
	}
}

func TestParseFingerprint(t *testing.T) {
	t.Parallel()
	want, _ := unifi.ParseFingerprint(fpHex)
	colons := strings.ToUpper(fpHex[0:2])
	for i := 2; i < len(fpHex); i += 2 {
		colons += ":" + strings.ToUpper(fpHex[i:i+2])
	}
	for _, in := range []string{
		fpHex,
		strings.ToUpper(fpHex),
		colons,
		"sha256 Fingerprint=" + colons,
		"SHA256 Fingerprint=" + colons + "\n",
	} {
		got, err := unifi.ParseFingerprint(in)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("ParseFingerprint(%q) = %x, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "zz", fpHex[:62], fpHex + "00"} {
		if _, err := unifi.ParseFingerprint(in); !errors.Is(err, unifi.ErrBadFingerprint) {
			t.Errorf("ParseFingerprint(%q) err = %v, want ErrBadFingerprint", in, err)
		}
	}
}
