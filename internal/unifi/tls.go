package unifi

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
)

// TLS errors.
var (
	// ErrCertMismatch means the server's certificate did not match the pin.
	ErrCertMismatch = errors.New("gateway certificate does not match " + EnvCertSHA256)
	// ErrCertUntrusted means standard verification (no pin) failed.
	ErrCertUntrusted = errors.New("gateway certificate is not trusted")
)

// VerifiedTLSConfig returns a TLS config with standard verification: the
// certificate must chain to roots (the system's CAs when nil) and name the
// host. It is used when no pin is set, for consoles with a CA-signed
// certificate. It never skips verification.
func VerifiedTLSConfig(roots *x509.CertPool) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}
}

// tlsConfig picks pinned or standard verification for cfg.
func tlsConfig(cfg Config) (*tls.Config, error) {
	if cfg.CertSHA256 != nil {
		return PinnedTLSConfig(cfg.CertSHA256)
	}
	return VerifiedTLSConfig(cfg.RootCAs), nil
}

// explainTLS turns a failed standard verification into an error that says
// what to do. It never suggests skipping verification.
func explainTLS(err error, host *url.URL) error {
	var verr *tls.CertificateVerificationError
	if !errors.As(err, &verr) {
		return err
	}
	return fmt.Errorf(`%w: %w.
If the console uses its self-signed default certificate, pin it: set %s to
its fingerprint, from this command run while you're on your own network:
  %s
If the console normally has a CA-signed certificate, don't pin it: the
connection may be intercepted. Otherwise, for a certificate from a public
CA, set %s to the name on the certificate (not the IP); for a private CA,
set %s to its PEM file`,
		ErrCertUntrusted, verr.Err, EnvCertSHA256, FingerprintCommand(host), EnvHost, EnvCAFile)
}

// PinnedTLSConfig returns a TLS config that trusts exactly one leaf
// certificate: the one whose DER encoding hashes to fingerprint (SHA-256).
//
// The console's default certificate is self-signed and usually does not name the IP
// it is reached on, so standard chain and hostname verification cannot pass.
// Go only runs custom verification after standard verification unless
// InsecureSkipVerify is set, so it is set here, and only here, always together
// with VerifyConnection, which rejects any certificate that is not the pinned
// one. A config without a valid pin cannot be built.
func PinnedTLSConfig(fingerprint []byte) (*tls.Config, error) {
	if len(fingerprint) != sha256.Size {
		return nil, fmt.Errorf("%w: need a %d-byte SHA-256 pin", ErrBadFingerprint, sha256.Size)
	}
	pin := append([]byte(nil), fingerprint...)
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// Safe: VerifyConnection below enforces the certificate pin.
		InsecureSkipVerify: true, //nolint:gosec // pinned by VerifyConnection
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("%w: server sent no certificate", ErrCertMismatch)
			}
			got := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], pin) != 1 {
				// Don't show the presented fingerprint: if the connection is
				// intercepted, it is the attacker's.
				return fmt.Errorf("%w. If you expected a new certificate (a reset or reinstall) or this is a different console, "+
					"get its fingerprint with the openssl command in 'ufi --help' while on your own network; "+
					"otherwise the connection may be intercepted", ErrCertMismatch)
			}
			return nil
		},
	}, nil
}
