// Package unifitest serves the repo's testdata fixtures (and synthetic data)
// over TLS so tests can drive the real client end to end. It is imported
// only from tests.
package unifitest

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
)

// APIKey is the key the server accepts.
const APIKey = "test-api-key"

// Server is a fake Integration API.
type Server struct {
	*httptest.Server
	// SiteID is the id of the fixture site.
	SiteID string

	mu       sync.Mutex
	lists    map[string][]json.RawMessage // path (relative to v1) -> items
	objects  map[string]json.RawMessage   // path -> single object
	handlers map[string]http.HandlerFunc  // path -> override
	requests []Request
}

// Request is a recorded request.
type Request struct {
	Method string
	Path   string // relative to v1
	Query  url.Values
}

// New starts a TLS server serving testdata/{sites,devices,clients}.json.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{
		lists:    map[string][]json.RawMessage{},
		objects:  map[string]json.RawMessage{},
		handlers: map[string]http.HandlerFunc{},
	}
	sites := loadFixture(t, "sites.json")
	var first struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(sites[0], &first); err != nil {
		t.Fatal(err)
	}
	s.SiteID = first.ID
	s.lists["sites"] = sites
	s.lists["sites/"+s.SiteID+"/devices"] = loadFixture(t, "devices.json")
	s.lists["sites/"+s.SiteID+"/clients"] = loadFixture(t, "clients.json")

	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Config returns a client config that trusts this server's certificate.
func (s *Server) Config() unifi.Config {
	u, _ := url.Parse(s.URL)
	fp := sha256.Sum256(s.Certificate().Raw)
	return unifi.Config{Host: u, APIKey: APIKey, CertSHA256: fp[:]}
}

// CAFile writes this server's certificate as a PEM CA file and returns its
// path. The certificate is valid for 127.0.0.1, ::1 and example.com.
func (s *Server) CAFile(t testing.TB) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ca.pem")
	b := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Client returns a real unifi.Client pointed at this server.
func (s *Server) Client(t testing.TB) *unifi.Client {
	t.Helper()
	c, err := unifi.New(s.Config())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// SetList serves items as a paginated list at path (relative to v1).
func (s *Server) SetList(path string, items ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw := make([]json.RawMessage, 0, len(items))
	for _, it := range items {
		raw = append(raw, mustJSON(it))
	}
	s.lists[path] = raw
}

// SetObject serves v as a single JSON object at path.
func (s *Server) SetObject(path string, v any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[path] = mustJSON(v)
}

// Handle overrides path with h (for error injection).
func (s *Server) Handle(path string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[path] = h
}

// Requests returns the recorded requests.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Error writes an API-style error body.
func Error(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"statusCode": status, "statusName": http.StatusText(status),
		"code": code, "message": msg, "requestId": "test-request",
	})
}

// InternalPrefix marks paths of the classic API (unifi.InternalBasePath) in
// Handle, SetObject and Requests, e.g. InternalPrefix+"s/default/stat/sta".
const InternalPrefix = "internal:"

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	rel, ok := strings.CutPrefix(r.URL.EscapedPath(), unifi.BasePath+"/")
	if irel, internal := strings.CutPrefix(r.URL.EscapedPath(), unifi.InternalBasePath+"/"); internal {
		rel, ok = InternalPrefix+irel, true
	}
	s.mu.Lock()
	s.requests = append(s.requests, Request{Method: r.Method, Path: rel, Query: r.URL.Query()})
	h := s.handlers[rel]
	list, isList := s.lists[rel]
	obj, isObj := s.objects[rel]
	s.mu.Unlock()

	if !ok {
		Error(w, http.StatusNotFound, "api.not-found", "not under "+unifi.BasePath)
		return
	}
	if r.Header.Get("X-API-Key") != APIKey {
		Error(w, http.StatusUnauthorized, "api.authentication.missing-credentials", "Missing or invalid API key")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		Error(w, http.StatusMethodNotAllowed, "api.method", "method not allowed")
		return
	}
	switch {
	case h != nil:
		h(w, r)
	case isList:
		writePage(w, r, list)
	case isObj:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(obj)
	default:
		Error(w, http.StatusNotFound, "api.request.not-found", "no route for "+rel)
	}
}

func writePage(w http.ResponseWriter, r *http.Request, items []json.RawMessage) {
	q := r.URL.Query()
	offset, limit := 0, 25 // API default limit
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			Error(w, http.StatusBadRequest, "api.request.argument-type-mismatch", "bad offset")
			return
		}
		offset = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > unifi.MaxPageLimit {
			Error(w, http.StatusBadRequest, "api.request.argument-type-mismatch", "bad limit")
			return
		}
		limit = n
	}
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	page := items[start:end]
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"offset": offset, "limit": limit, "count": len(page),
		"totalCount": len(items), "data": page,
	})
}

// RepoRoot returns the module root directory.
func RepoRoot(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

// Fixture returns the raw bytes of testdata/name.
func Fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(RepoRoot(t), "testdata", filepath.Base(name))) //nolint:gosec // fixed fixture dir
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func loadFixture(t testing.TB, name string) []json.RawMessage {
	t.Helper()
	var p unifi.Page[json.RawMessage]
	if err := json.Unmarshal(Fixture(t, name), &p); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(p.Data) == 0 {
		t.Fatalf("%s: no data", name)
	}
	return p.Data
}

func mustJSON(v any) json.RawMessage {
	if raw, ok := v.(json.RawMessage); ok {
		return raw
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(fmt.Sprintf("unifitest: %v", err))
	}
	return b
}
