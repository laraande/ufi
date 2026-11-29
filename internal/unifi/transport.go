package unifi

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrMethodNotAllowed is returned for any request that is not GET or HEAD.
// The request never leaves the process.
var ErrMethodNotAllowed = errors.New("ufi is read-only: only GET and HEAD are allowed")

// readOnlyTransport rejects every method except GET and HEAD before
// delegating to next.
type readOnlyTransport struct {
	next http.RoundTripper
}

// ReadOnly wraps next so only GET and HEAD requests are sent.
func ReadOnly(next http.RoundTripper) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	if ro, ok := next.(*readOnlyTransport); ok {
		return ro
	}
	return &readOnlyTransport{next: next}
}

// RoundTrip implements http.RoundTripper.
func (t *readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.Method {
	case http.MethodGet, http.MethodHead:
		return t.next.RoundTrip(req)
	default:
		// The RoundTripper contract says to close the body even on error.
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, fmt.Errorf("%w (refused %s %s)", ErrMethodNotAllowed, req.Method, req.URL.Path)
	}
}
