package unifi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ErrUnreachable means the console could not be reached: no answer in
// time, connection refused, no route, or an unknown host name.
var ErrUnreachable = errors.New("cannot reach the console")

// explainNetwork turns low-level network errors from a request into a
// message that says what to check. Other errors, including TLS errors
// already explained and a cancelled context (Ctrl-C), pass through.
func explainNetwork(err error, host *url.URL, path string, timeout time.Duration) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, ErrCertUntrusted) || errors.Is(err, ErrCertMismatch) {
		return err
	}
	where := host.Host
	hint := "Check the console's address (" + EnvHost + " or --host) and that this machine is on its network"
	var (
		ne  net.Error
		dns *net.DNSError
		op  *net.OpError
	)
	switch {
	case errors.As(err, &dns):
		// Before the timeout case: a DNS timeout is a DNS problem, and
		// --timeout won't help.
		return fmt.Errorf("%w: cannot resolve %s. %s", ErrUnreachable, host.Hostname(), hint)
	case errors.As(err, &ne) && ne.Timeout() && strings.Contains(err.Error(), "TLS handshake timeout"):
		// The TCP connection worked, so the host is reachable; something
		// there is not completing TLS (wrong port, not an HTTPS service).
		return fmt.Errorf("%w: %s accepted the connection but did not complete the TLS handshake in time. "+
			"Check that the address (%s or --host) is the console's HTTPS port", ErrUnreachable, where, EnvHost)
	case errors.As(err, &ne) && ne.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%w: no response from %s within %s (GET %s). %s, or raise --timeout",
			ErrUnreachable, where, timeout, path, hint)
	case errors.Is(err, syscall.ECONNREFUSED):
		return fmt.Errorf("%w: %s refused the connection. %s", ErrUnreachable, where, hint)
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return fmt.Errorf("%w: no route to %s. %s", ErrUnreachable, where, hint)
	case errors.As(err, &op) && op.Op == "dial":
		// Only failures to connect mean unreachable. A TLS alert from the
		// console ("remote error") or a reset mid-request means it answered.
		return fmt.Errorf("%w: %s: %w. %s", ErrUnreachable, where, op.Err, hint)
	}
	return err
}
