package unifi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestCleanPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want, query string
		ok              bool
	}{
		{"sites", "sites", "", true},
		{"/sites/", "sites", "", true},
		{"v1/sites", "sites", "", true},
		{"/v1/sites/abc/devices?limit=5&offset=0", "sites/abc/devices", "limit=5&offset=0", true},
		{"info", "info", "", true},
		{"", "", "", false},
		{"/", "", "", false},
		{"https://evil.example/sites", "", "", false},
		{"//evil.example/sites", "", "", false},
		{"sites/../../admin", "", "", false},
		{"sites//devices", "", "", false},
		{"sites/./x", "", "", false},
		{"sites/%2e%2e/admin", "", "", false},
		{"..%2F..%2Fapi%2Fself", "", "", false},
		{"sites/..%2f..%2f..%2fapi", "", "", false},
		{"sites/a%2Fb/devices", "", "", false},
		{"sites/a%5Cb/devices", "", "", false},
		{"sites/a%ZZ/devices", "", "", false},
		{"sites/a%20b/devices", "sites/a%20b/devices", "", true},
	}
	for _, tt := range tests {
		got, q, err := unifi.CleanPath(tt.in)
		if tt.ok != (err == nil) {
			t.Errorf("CleanPath(%q) err = %v, want ok=%v", tt.in, err, tt.ok)
			continue
		}
		if !tt.ok {
			if !errors.Is(err, unifi.ErrBadPath) {
				t.Errorf("CleanPath(%q) err = %v, want ErrBadPath", tt.in, err)
			}
			continue
		}
		if got != tt.want || q.Encode() != tt.query {
			t.Errorf("CleanPath(%q) = %q, %q; want %q, %q", tt.in, got, q.Encode(), tt.want, tt.query)
		}
	}
}

func TestGetSendsHeaders(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	gotCh := make(chan http.Header, 1)
	srv.Handle("info", func(w http.ResponseWriter, r *http.Request) {
		gotCh <- r.Header.Clone()
		_, _ = w.Write([]byte(`{"applicationVersion":"11.0.97"}`))
	})
	var info map[string]string
	if err := srv.Client(t).Get(t.Context(), "info", nil, &info); err != nil {
		t.Fatal(err)
	}
	got := <-gotCh
	if info["applicationVersion"] != "11.0.97" {
		t.Fatalf("info = %v", info)
	}
	if got.Get("X-API-Key") != unifitest.APIKey || got.Get("Accept") != "application/json" {
		t.Fatalf("headers = %v", got)
	}
}

func TestAPIErrors(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Handle("plain500", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "gateway exploded", http.StatusInternalServerError)
	})
	srv.Handle("garbage", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data": [`))
	})
	srv.Handle("redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.invalid/", http.StatusFound)
	})

	t.Run("bad key", func(t *testing.T) {
		t.Parallel()
		cfg := srv.Config()
		cfg.APIKey = "wrong"
		c, err := unifi.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.GetRaw(t.Context(), "sites", nil)
		var apiErr *unifi.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized ||
			apiErr.Code != "api.authentication.missing-credentials" {
			t.Fatalf("err = %#v", err)
		}
		if !strings.Contains(err.Error(), "check the API key; 'ufi config'") {
			t.Errorf("401 message should point to ufi config: %v", err)
		}
		if apiErr.RequestID != "test-request" || !strings.Contains(err.Error(), "request id test-request") {
			t.Errorf("message should carry the request id: %v", err)
		}
	})

	for name, want := range map[string]int{"nope": 404, "plain500": 500, "redirect": 302} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := srv.Client(t).GetRaw(t.Context(), name, nil)
			var apiErr *unifi.APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != want {
				t.Fatalf("err = %v, want status %d", err, want)
			}
		})
	}

	t.Run("plain body in message", func(t *testing.T) {
		t.Parallel()
		_, err := srv.Client(t).GetRaw(t.Context(), "plain500", nil)
		if err == nil || !strings.Contains(err.Error(), "gateway exploded") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		t.Parallel()
		var v any
		err := srv.Client(t).Get(t.Context(), "garbage", nil, &v)
		var syn *json.SyntaxError
		if err == nil || (!errors.As(err, &syn) && !strings.Contains(err.Error(), "unexpected end")) {
			t.Fatalf("err = %v, want JSON decode error", err)
		}
	})

	t.Run("bad path never sent", func(t *testing.T) {
		t.Parallel()
		before := len(srv.Requests())
		_, err := srv.Client(t).GetRaw(t.Context(), "../../etc", nil)
		if !errors.Is(err, unifi.ErrBadPath) {
			t.Fatalf("err = %v", err)
		}
		if len(srv.Requests()) != before {
			t.Fatal("request was sent")
		}
	})
}

func TestAPIErrorKeepsRequestFields(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Handle("odd", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"method":"DELETE","path":"/somewhere/else","statusCode":200,"message":"m"}`))
	})
	_, err := srv.Client(t).GetRaw(t.Context(), "odd", nil)
	var apiErr *unifi.APIError
	if !errors.As(err, &apiErr) {
		t.Fatal(err)
	}
	if apiErr.Method != http.MethodGet || apiErr.Path != "odd" || apiErr.StatusCode != http.StatusBadRequest || apiErr.Message != "m" {
		t.Fatalf("APIError = %+v; method, path and status must come from the request", apiErr)
	}
}

func TestAPIErrorTruncatesByRune(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("é", 300)
	e := &unifi.APIError{Method: "GET", Path: "x", StatusCode: 500, Body: []byte(body)}
	if msg := e.Error(); !utf8.ValidString(msg) || !strings.HasSuffix(msg, "...") {
		t.Fatalf("message is not valid UTF-8 or not truncated: %q", msg)
	}
	if got := unifi.Truncate("abc", 5); got != "abc" {
		t.Errorf("Truncate short = %q", got)
	}
}

// Not parallel: it lowers a package-level cap.
func TestResponseTooLarge(t *testing.T) {
	restore := unifi.SetMaxBody(1 << 10)
	defer restore()
	srv := unifitest.New(t)
	srv.Handle("big", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":"` + strings.Repeat("x", 2<<10) + `"}`))
	})
	srv.Handle("exact", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`"` + strings.Repeat("x", 1<<10-2) + `"`))
	})
	c := srv.Client(t)
	if _, err := c.GetRaw(t.Context(), "big", nil); !errors.Is(err, unifi.ErrResponseTooLarge) {
		t.Fatalf("err = %v, want ErrResponseTooLarge", err)
	}
	if _, err := c.GetRaw(t.Context(), "exact", nil); err != nil {
		t.Fatalf("body of exactly the cap: %v", err)
	}
}

func TestNewValidates(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	cfg := srv.Config()
	cfg.Host = nil
	if _, err := unifi.New(cfg); !errors.Is(err, unifi.ErrMissingHost) {
		t.Errorf("nil host: %v", err)
	}
	cfg = srv.Config()
	cfg.APIKey = ""
	if _, err := unifi.New(cfg); !errors.Is(err, unifi.ErrMissingKey) {
		t.Errorf("empty key: %v", err)
	}
}

func TestNetworkErrorsAreExplained(t *testing.T) {
	t.Parallel()
	// A slow console: the request times out.
	srv := unifitest.New(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	srv.Handle("slow", func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	c, err := unifi.New(srv.Config(), unifi.WithTimeout(50*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.GetRaw(t.Context(), "slow", nil)
	if !errors.Is(err, unifi.ErrUnreachable) || !strings.Contains(err.Error(), "no response from 127.0.0.1") ||
		!strings.Contains(err.Error(), "within 50ms (GET slow)") || !strings.Contains(err.Error(), "--timeout") {
		t.Errorf("timeout: %v", err)
	}

	// Nothing listening: connection refused.
	gone := unifitest.New(t)
	cfg := gone.Config()
	gone.Close()
	c, err = unifi.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetRaw(t.Context(), "sites", nil); !errors.Is(err, unifi.ErrUnreachable) || !strings.Contains(err.Error(), "refused the connection") ||
		!strings.Contains(err.Error(), unifi.EnvHost) {
		t.Errorf("refused: %v", err)
	}

	// A cancelled context is not reported as unreachable.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := srv.Client(t).GetRaw(ctx, "sites", nil); errors.Is(err, unifi.ErrUnreachable) || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func TestExplainNetworkCases(t *testing.T) {
	t.Parallel()
	host, _ := url.Parse("https://unifi.lan")
	for _, tc := range []struct {
		name        string
		err         error
		unreachable bool
		want        string
	}{
		{"dial refused", &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, true, "refused the connection"},
		{"dial other", &net.OpError{Op: "dial", Err: errors.New("boom")}, true, "unifi.lan: boom"},
		{"TLS alert from the console", &net.OpError{Op: "remote error", Err: errors.New("tls: handshake failure")}, false, "handshake failure"},
		{"reset mid-read", &net.OpError{Op: "read", Err: syscall.ECONNRESET}, false, ""},
		{"DNS timeout is DNS", &net.DNSError{Name: "unifi.lan", IsTimeout: true}, true, "cannot resolve unifi.lan"},
		{"TLS handshake timeout", handshakeTimeout{}, true, "accepted the connection but did not complete the TLS handshake"},
		{"cancelled", context.Canceled, false, ""},
	} {
		err := unifi.ExplainNetwork(tc.err, host, "sites", time.Second)
		if errors.Is(err, unifi.ErrUnreachable) != tc.unreachable || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
		if tc.unreachable && !strings.Contains(err.Error(), "UFI_HOST or --host") {
			t.Errorf("%s: hint should name both sources: %v", tc.name, err)
		}
	}
}

// A console that sends headers and then stalls is explained too.
func TestBodyReadTimeoutIsExplained(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	srv.Handle("stall", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":`))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	c, err := unifi.New(srv.Config(), unifi.WithTimeout(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetRaw(t.Context(), "stall", nil); !errors.Is(err, unifi.ErrUnreachable) || !strings.Contains(err.Error(), "no response from") {
		t.Errorf("err = %v", err)
	}
}

// handshakeTimeout mimics net/http's TLS handshake timeout error.
type handshakeTimeout struct{}

func (handshakeTimeout) Error() string   { return "net/http: TLS handshake timeout" }
func (handshakeTimeout) Timeout() bool   { return true }
func (handshakeTimeout) Temporary() bool { return true }

// ';' would let Tomcat's path-parameter handling turn "..;" into "..".
func TestCleanPathRejectsSemicolons(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"sites/..;/..;/..;/api/s/default/rest/wlanconf", "sites/.;/x", "sites;x", "sites/%3B", "a/..;foo/b",
		"sites/%252e%252e/x", "sites/%253B"} {
		if _, _, err := unifi.CleanPath(p); !errors.Is(err, unifi.ErrBadPath) {
			t.Errorf("CleanPath(%q) accepted", p)
		}
	}
	if _, _, err := unifi.CleanInternalPath("s/default/stat/..;/rest/wlanconf"); !errors.Is(err, unifi.ErrBadPath) {
		t.Error("CleanInternalPath accepted ..;")
	}
}
