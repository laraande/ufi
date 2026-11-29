package unifi_test

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

type countingRT struct{ calls atomic.Int32 }

func (c *countingRT) RoundTrip(*http.Request) (*http.Response, error) {
	c.calls.Add(1)
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error { c.closed = true; return nil }

func TestReadOnlyTransport(t *testing.T) {
	t.Parallel()
	tests := []struct {
		method  string
		allowed bool
	}{
		{http.MethodGet, true},
		{http.MethodHead, true},
		{http.MethodPost, false},
		{http.MethodPut, false},
		{http.MethodPatch, false},
		{http.MethodDelete, false},
		{http.MethodOptions, false},
		{http.MethodConnect, false},
		{http.MethodTrace, false},
		{"get", false}, // methods are case-sensitive
		{"PROPFIND", false},
	}
	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			t.Parallel()
			next := &countingRT{}
			rt := unifi.ReadOnly(next)
			body := &closeTracker{Reader: strings.NewReader(`{"x":1}`)}
			req, err := http.NewRequestWithContext(t.Context(), tt.method, "https://gateway.invalid/x", body)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := rt.RoundTrip(req)
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			if tt.allowed {
				if err != nil || next.calls.Load() != 1 {
					t.Fatalf("%s: err=%v calls=%d, want pass-through", tt.method, err, next.calls.Load())
				}
				return
			}
			if !errors.Is(err, unifi.ErrMethodNotAllowed) {
				t.Fatalf("%s: err=%v, want ErrMethodNotAllowed", tt.method, err)
			}
			if n := next.calls.Load(); n != 0 {
				t.Fatalf("%s: next transport called %d times, want 0", tt.method, n)
			}
			if !body.closed {
				t.Errorf("%s: request body not closed", tt.method)
			}
		})
	}
}

func TestReadOnlyIdempotent(t *testing.T) {
	t.Parallel()
	rt := unifi.ReadOnly(nil)
	if unifi.ReadOnly(rt) != rt {
		t.Fatal("wrapping twice should return the same transport")
	}
}

// TestClientTransportBlocksWrites proves the guard sits in the real client's
// path: write requests sent through it never reach the server.
func TestClientTransportBlocksWrites(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	c := srv.Client(t)
	hc := &http.Client{Transport: c.Transport()}

	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		req, err := http.NewRequestWithContext(t.Context(), m, c.BaseURL()+"/sites", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-API-Key", unifitest.APIKey)
		resp, err := hc.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if !errors.Is(err, unifi.ErrMethodNotAllowed) {
			t.Errorf("%s: err=%v, want ErrMethodNotAllowed", m, err)
		}
	}
	if got := srv.Requests(); len(got) != 0 {
		t.Fatalf("server saw %d requests, want 0: %+v", len(got), got)
	}

	// And a GET does get through, so the test above is meaningful.
	if _, err := c.GetRaw(t.Context(), "sites", nil); err != nil {
		t.Fatal(err)
	}
	if got := srv.Requests(); len(got) != 1 || got[0].Method != http.MethodGet {
		t.Fatalf("requests = %+v, want one GET", got)
	}
}
