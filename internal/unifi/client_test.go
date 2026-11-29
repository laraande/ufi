package unifi_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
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
		if !strings.Contains(err.Error(), unifi.EnvAPIKey) {
			t.Errorf("401 message should mention %s: %v", unifi.EnvAPIKey, err)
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
