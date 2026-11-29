package unifi_test

import (
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestPinnedTLS(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)

	t.Run("matching pin", func(t *testing.T) {
		t.Parallel()
		if _, err := srv.Client(t).GetRaw(t.Context(), "sites", nil); err != nil {
			t.Fatalf("GetRaw with correct pin: %v", err)
		}
	})

	t.Run("wrong pin", func(t *testing.T) {
		t.Parallel()
		cfg := srv.Config()
		wrong := sha256.Sum256([]byte("not the certificate"))
		cfg.CertSHA256 = wrong[:]
		c, err := unifi.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.GetRaw(t.Context(), "sites", nil)
		if !errors.Is(err, unifi.ErrCertMismatch) {
			t.Fatalf("err = %v, want ErrCertMismatch", err)
		}
	})

	for name, pin := range map[string][]byte{"empty": nil, "short": make([]byte, 16), "long": make([]byte, 33)} {
		t.Run("invalid pin "+name, func(t *testing.T) {
			t.Parallel()
			if _, err := unifi.PinnedTLSConfig(pin); !errors.Is(err, unifi.ErrBadFingerprint) {
				t.Fatalf("PinnedTLSConfig: err = %v, want ErrBadFingerprint", err)
			}
			cfg := srv.Config()
			cfg.CertSHA256 = pin
			if _, err := unifi.New(cfg); !errors.Is(err, unifi.ErrBadFingerprint) {
				t.Fatalf("New: err = %v, want ErrBadFingerprint", err)
			}
		})
	}
}
