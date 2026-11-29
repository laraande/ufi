package unifi_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestListAllPages(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	c := srv.Client(t)
	path := unifi.SitePath(srv.SiteID, "clients")

	tests := []struct {
		pageSize  int
		wantCalls int
	}{
		{5, 5}, // 22 clients: 5+5+5+5+2
		{11, 2},
		{22, 1},
		{0, 1}, // default 200
		{500, 1},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.pageSize), func(t *testing.T) {
			before := len(srv.Requests())
			got, err := unifi.ListAll[json.RawMessage](t.Context(), c, path, unifi.ListOptions{PageSize: tt.pageSize})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 22 {
				t.Fatalf("got %d items, want 22", len(got))
			}
			reqs := srv.Requests()[before:]
			if len(reqs) != tt.wantCalls {
				t.Fatalf("made %d requests, want %d", len(reqs), tt.wantCalls)
			}
			for i, r := range reqs {
				if r.Query.Get("limit") == "" || r.Query.Get("offset") == "" {
					t.Errorf("request %d missing offset/limit: %v", i, r.Query)
				}
			}
		})
	}
}

func TestListAllFilterAndQuery(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	c := srv.Client(t)
	_, err := unifi.ListAll[json.RawMessage](t.Context(), c, "sites", unifi.ListOptions{
		Filter: "name.eq('Default')",
		Query:  map[string][]string{"extra": {"1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	q := srv.Requests()[0].Query
	if q.Get("filter") != "name.eq('Default')" || q.Get("extra") != "1" {
		t.Fatalf("query = %v", q)
	}
}

func page(w http.ResponseWriter, offset, count, total int) {
	data := make([]map[string]int, count)
	for i := range data {
		data[i] = map[string]int{"n": offset + i}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"offset": offset, "limit": count, "count": count, "totalCount": total, "data": data,
	})
}

func TestListAllEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("empty list", func(t *testing.T) {
		t.Parallel()
		srv := unifitest.New(t)
		srv.SetList("empty")
		got, err := unifi.ListAll[json.RawMessage](t.Context(), srv.Client(t), "empty", unifi.ListOptions{})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("got %v, %v; want empty non-nil slice", got, err)
		}
	})

	t.Run("count zero before totalCount", func(t *testing.T) {
		t.Parallel()
		srv := unifitest.New(t)
		var calls atomic.Int32
		srv.Handle("short", func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			if off == 0 {
				page(w, 0, 3, 10)
				return
			}
			page(w, off, 0, 10) // server claims more but returns nothing
		})
		got, err := unifi.ListAll[json.RawMessage](t.Context(), srv.Client(t), "short", unifi.ListOptions{})
		if err != nil || len(got) != 3 || calls.Load() != 2 {
			t.Fatalf("got %d items, calls=%d, err=%v", len(got), calls.Load(), err)
		}
	})

	t.Run("totalCount shrinks mid-walk", func(t *testing.T) {
		t.Parallel()
		srv := unifitest.New(t)
		srv.Handle("shrink", func(w http.ResponseWriter, r *http.Request) {
			off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			if off == 0 {
				page(w, 0, 2, 6)
				return
			}
			page(w, off, 1, 3) // a client disconnected
		})
		got, err := unifi.ListAll[json.RawMessage](t.Context(), srv.Client(t), "shrink", unifi.ListOptions{PageSize: 2})
		if err != nil || len(got) != 3 {
			t.Fatalf("got %d items, err=%v; want 3", len(got), err)
		}
	})

	t.Run("api error mid-walk", func(t *testing.T) {
		t.Parallel()
		srv := unifitest.New(t)
		srv.Handle("broken", func(w http.ResponseWriter, r *http.Request) {
			off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			if off == 0 {
				page(w, 0, 1, 2)
				return
			}
			unifitest.Error(w, http.StatusInternalServerError, "api.internal", "boom")
		})
		_, err := unifi.ListAll[json.RawMessage](t.Context(), srv.Client(t), "broken", unifi.ListOptions{})
		var apiErr *unifi.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusInternalServerError {
			t.Fatalf("err = %v, want 500 APIError", err)
		}
	})
}

// Not parallel: it lowers a package-level guard.
func TestListAllNeverEnding(t *testing.T) {
	restore := unifi.SetMaxPages(5)
	defer restore()
	srv := unifitest.New(t)
	srv.Handle("forever", func(w http.ResponseWriter, r *http.Request) {
		off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		page(w, off, 1, 1_000_000)
	})
	_, err := unifi.ListAll[json.RawMessage](t.Context(), srv.Client(t), "forever", unifi.ListOptions{})
	if !errors.Is(err, unifi.ErrTooManyPages) {
		t.Fatalf("err = %v, want ErrTooManyPages", err)
	}
}
