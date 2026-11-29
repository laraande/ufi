package unifi

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
)

// ErrCertMismatch means the server's certificate did not match the pin.
var ErrCertMismatch = errors.New("gateway certificate does not match " + EnvCertSHA256)

// PinnedTLSConfig returns a TLS config that trusts exactly one leaf
// certificate: the one whose DER encoding hashes to fingerprint (SHA-256).
//
// The console's certificate is self-signed and usually does not name the IP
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
				return fmt.Errorf("%w: server presented %s", ErrCertMismatch, hex.EncodeToString(got[:]))
			}
			return nil
		},
	}, nil
}
