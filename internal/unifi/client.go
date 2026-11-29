package unifi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// BasePath is where the Integration API v1 lives on a console.
const BasePath = "/proxy/network/integration/v1"

// maxBody caps how much of a response is read (a var so tests can lower it).
var maxBody int64 = 32 << 20

// Errors returned by GetRaw.
var (
	// ErrBadPath means a caller-supplied API path was rejected.
	ErrBadPath = errors.New("invalid API path")
	// ErrResponseTooLarge means a response exceeded the size cap.
	ErrResponseTooLarge = errors.New("response too large")
)

// Client is a read-only Integration API client.
type Client struct {
	base   *url.URL
	apiKey string
	http   *http.Client
}

// Option configures a Client.
type Option func(*options)

type options struct {
	timeout time.Duration
}

// WithTimeout sets the per-request timeout (default 30s).
func WithTimeout(d time.Duration) Option {
	return func(o *options) { o.timeout = d }
}

// New builds a Client from cfg. All requests use the pinned TLS config and
// the GET/HEAD-only transport.
func New(cfg Config, opts ...Option) (*Client, error) {
	if cfg.Host == nil {
		return nil, ErrMissingHost
	}
	if cfg.APIKey == "" {
		return nil, ErrMissingKey
	}
	o := options{timeout: 30 * time.Second}
	for _, opt := range opts {
		opt(&o)
	}
	tlsCfg, err := PinnedTLSConfig(cfg.CertSHA256)
	if err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = tlsCfg
	tr.Proxy = nil // talk to the gateway directly

	base := *cfg.Host
	base.Path = BasePath
	return &Client{
		base:   &base,
		apiKey: cfg.APIKey,
		http: &http.Client{
			Transport: ReadOnly(tr),
			Timeout:   o.timeout,
			// Never follow a redirect off the gateway with the API key.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Transport returns the client's transport (for tests and diagnostics).
func (c *Client) Transport() http.RoundTripper { return c.http.Transport }

// BaseURL returns the API base URL.
func (c *Client) BaseURL() string { return c.base.String() }

// APIError is a non-2xx response from the API.
type APIError struct {
	// Set by ufi from the request, never from the response body.
	Method     string `json:"-"`
	Path       string `json:"-"`
	StatusCode int    `json:"-"`
	// From the API's error body, when present.
	StatusName string `json:"statusName"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	RequestID  string `json:"requestId"`
	Body       []byte `json:"-"`
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = truncate(strings.TrimSpace(string(e.Body)), 200)
	}
	s := fmt.Sprintf("%s %s: %d %s", e.Method, e.Path, e.StatusCode, http.StatusText(e.StatusCode))
	if e.Code != "" {
		s += " [" + e.Code + "]"
	}
	if msg != "" {
		s += ": " + msg
	}
	if e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden {
		s += " (check " + EnvAPIKey + ")"
	}
	if e.RequestID != "" {
		// Ubiquiti uses this to find the failure in the console's logs.
		s += " (request id " + e.RequestID + ")"
	}
	return s
}

// CleanPath validates a path relative to the v1 base, such as "sites" or
// "/sites/{id}/devices?limit=5", and splits off any query string. The
// returned path keeps its percent-encoding.
func CleanPath(p string) (string, url.Values, error) {
	p = strings.TrimSpace(p)
	u, err := url.Parse(p)
	if err != nil {
		return "", nil, fmt.Errorf("%w %q: %w", ErrBadPath, p, err)
	}
	if u.Scheme != "" || u.Host != "" || u.User != nil || strings.HasPrefix(p, "//") {
		return "", nil, fmt.Errorf("%w %q: give a path relative to %s, not a URL", ErrBadPath, p, BasePath)
	}
	path := strings.Trim(u.EscapedPath(), "/")
	path = strings.TrimPrefix(path, "v1/")
	if path == "" {
		return "", nil, fmt.Errorf("%w: empty path", ErrBadPath)
	}
	for _, seg := range strings.Split(path, "/") {
		dec, err := url.PathUnescape(seg)
		switch {
		case err != nil || seg == "":
			return "", nil, fmt.Errorf("%w %q: empty or badly escaped segment", ErrBadPath, p)
		case dec == "." || dec == "..":
			return "", nil, fmt.Errorf("%w %q: '.' and '..' segments are not allowed", ErrBadPath, p)
		case strings.ContainsAny(dec, "/\\"):
			// An encoded slash could be decoded by the gateway's proxy and
			// walk out of the Integration API base.
			return "", nil, fmt.Errorf("%w %q: encoded '/' or '\\' in a segment", ErrBadPath, p)
		}
	}
	return path, u.Query(), nil
}

// GetRaw performs a GET of path (relative to the v1 base) and returns the
// response body. Non-2xx responses are returned as *APIError.
func (c *Client) GetRaw(ctx context.Context, path string, query url.Values) ([]byte, error) {
	clean, q, err := CleanPath(path)
	if err != nil {
		return nil, err
	}
	for k, vs := range query {
		q[k] = vs
	}
	target := c.base.String() + "/" + clean
	if len(q) > 0 {
		target += "?" + q.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ufi")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("GET %s: reading body: %w", clean, err)
	}
	if int64(len(body)) > maxBody {
		return nil, fmt.Errorf("GET %s: %w (over %d MiB); use a smaller page size or a filter", clean, ErrResponseTooLarge, maxBody>>20)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &APIError{Method: http.MethodGet, Path: clean, StatusCode: resp.StatusCode, Body: body}
		_ = json.Unmarshal(body, apiErr) // best effort; fields stay empty otherwise
		return nil, apiErr
	}
	return body, nil
}

// Get performs a GET of path and decodes the JSON body into v.
func (c *Client) Get(ctx context.Context, path string, query url.Values, v any) error {
	body, err := c.GetRaw(ctx, path, query)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("GET %s: decoding response: %w", path, err)
	}
	return nil
}

// truncate shortens s to at most n runes, adding "..." when it cuts.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
