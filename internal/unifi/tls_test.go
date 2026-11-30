package unifi_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
		// Never show the presented fingerprint: it would be the
		// attacker's if the connection were intercepted.
		presented := sha256.Sum256(srv.Certificate().Raw)
		if strings.Contains(err.Error(), hex.EncodeToString(presented[:])) {
			t.Errorf("mismatch error shows the presented fingerprint: %v", err)
		}
	})

	// A nil pin means "no pin" (standard verification); an empty but set
	// pin is invalid.
	for name, pin := range map[string][]byte{"empty": {}, "short": make([]byte, 16), "long": make([]byte, 33)} {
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

// Without a pin, the certificate must pass standard verification.
func TestVerifiedTLS(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	caFile := srv.CAFile(t)
	pool, err := unifi.LoadCAFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	withoutPin := func(host string, roots *x509.CertPool) unifi.Config {
		cfg := srv.Config()
		cfg.CertSHA256, cfg.RootCAs = nil, roots
		if host != "" {
			u := *cfg.Host
			u.Host = host + ":" + cfg.Host.Port()
			cfg.Host = &u
		}
		return cfg
	}

	t.Run("CA file", func(t *testing.T) {
		t.Parallel()
		c, err := unifi.New(withoutPin("", pool))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.GetRaw(t.Context(), "sites", nil); err != nil {
			t.Fatalf("GetRaw with the server's CA: %v", err)
		}
	})

	t.Run("system CAs reject a self-signed certificate", func(t *testing.T) {
		t.Parallel()
		c, err := unifi.New(withoutPin("", nil))
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.GetRaw(t.Context(), "sites", nil)
		if !errors.Is(err, unifi.ErrCertUntrusted) {
			t.Fatalf("err = %v, want ErrCertUntrusted", err)
		}
		for _, want := range []string{unifi.EnvCertSHA256, "openssl s_client -connect 127.0.0.1:", unifi.EnvCAFile,
			"on your own network", "may be intercepted"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error should mention %q: %v", want, err)
			}
		}
		if strings.Contains(strings.ToLower(err.Error()), "insecure") {
			t.Errorf("error must not suggest skipping verification: %v", err)
		}
	})

	t.Run("name not on the certificate", func(t *testing.T) {
		t.Parallel()
		c, err := unifi.New(withoutPin("localhost", pool)) // cert names 127.0.0.1 and example.com
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.GetRaw(t.Context(), "sites", nil); !errors.Is(err, unifi.ErrCertUntrusted) {
			t.Fatalf("err = %v, want ErrCertUntrusted", err)
		}
	})

	t.Run("a different CA", func(t *testing.T) {
		t.Parallel()
		// httptest servers all share one certificate, so make a real
		// other CA.
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "other CA"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		otherCA, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		otherPool := x509.NewCertPool()
		otherPool.AddCert(otherCA)
		c, err := unifi.New(withoutPin("", otherPool))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.GetRaw(t.Context(), "sites", nil); !errors.Is(err, unifi.ErrCertUntrusted) {
			t.Fatalf("err = %v, want ErrCertUntrusted", err)
		}
	})

	t.Run("a pin wins over everything", func(t *testing.T) {
		t.Parallel()
		cfg := srv.Config() // pinned
		cfg.RootCAs = x509.NewCertPool()
		c, err := unifi.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.GetRaw(t.Context(), "sites", nil); err != nil {
			t.Fatalf("pinned: %v", err)
		}
	})
}

func TestLoadCAFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	notPEM := filepath.Join(dir, "x.pem")
	if err := os.WriteFile(notPEM, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{notPEM, filepath.Join(dir, "missing.pem")} {
		if _, err := unifi.LoadCAFile(p); !errors.Is(err, unifi.ErrBadCAFile) {
			t.Errorf("%s: err = %v, want ErrBadCAFile", p, err)
		}
	}
}
