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
	host     *url.URL
	base     *url.URL
	internal *url.URL // classic network-app API; see internal.go
	apiKey   string
	http     *http.Client
}

// Option configures a Client.
type Option func(*options)

type options struct {
	timeout time.Duration
	debug   io.Writer
}

// WithDebug logs every request (method, path, status, duration) to w. It
// never logs headers, so the API key is never written.
func WithDebug(w io.Writer) Option {
	return func(o *options) { o.debug = w }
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
	tlsCfg, err := tlsConfig(cfg)
	if err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = tlsCfg
	tr.Proxy = nil // talk to the gateway directly

	base, internal := *cfg.Host, *cfg.Host
	base.Path = BasePath
	internal.Path = InternalBasePath
	return &Client{
		host:     cfg.Host,
		base:     &base,
		internal: &internal,
		apiKey:   cfg.APIKey,
		http: &http.Client{
			Transport: ReadOnly(debugTransport(tr, o.debug)),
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
		s += " (check the API key; 'ufi config' shows where it comes from)"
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
	return cleanPath(p, BasePath)
}

// CleanInternalPath is CleanPath for paths relative to InternalBasePath.
// It keeps a leading "v1/", which means nothing there, and allows only
// s/<site>/stat/... paths: statistics, not configuration (rest/...), which
// holds WiFi passphrases and other credentials.
func CleanInternalPath(p string) (string, url.Values, error) {
	clean, q, err := cleanPath(p, InternalBasePath)
	if err != nil {
		return "", nil, err
	}
	if seg := strings.SplitN(clean, "/", 4); len(seg) < 4 || seg[0] != "s" || seg[2] != "stat" {
		return "", nil, fmt.Errorf("%w %q: only s/<site>/stat/... paths of the internal API are allowed", ErrBadPath, p)
	}
	return clean, q, nil
}

func cleanPath(p, basePath string) (string, url.Values, error) {
	p = strings.TrimSpace(p)
	u, err := url.Parse(p)
	if err != nil {
		return "", nil, fmt.Errorf("%w %q: %w", ErrBadPath, p, err)
	}
	if u.Scheme != "" || u.Host != "" || u.User != nil || strings.HasPrefix(p, "//") {
		return "", nil, fmt.Errorf("%w %q: give a path relative to %s, not a URL", ErrBadPath, p, basePath)
	}
	path := strings.Trim(u.EscapedPath(), "/")
	if basePath == BasePath {
		path = strings.TrimPrefix(path, "v1/")
	}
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
		case strings.Contains(dec, "%"):
			// A '%' left after decoding means double encoding (%252e). Only
			// a component that decodes twice could act on it; refuse it.
			return "", nil, fmt.Errorf("%w %q: double-encoded characters are not allowed", ErrBadPath, p)
		case strings.Contains(dec, ";"):
			// Tomcat (behind the console's proxy) drops ";params" from a
			// segment and then resolves "..", so "..;" would climb out of
			// the API base. No API path needs a ';'.
			return "", nil, fmt.Errorf("%w %q: ';' is not allowed in a path", ErrBadPath, p)
		case strings.ContainsAny(dec, "/\\"):
			// An encoded slash could be decoded by the gateway's proxy and
			// walk out of the API base.
			return "", nil, fmt.Errorf("%w %q: encoded '/' or '\\' in a segment", ErrBadPath, p)
		}
	}
	return path, u.Query(), nil
}

// GetRaw performs a GET of path (relative to the v1 base) and returns the
// response body. Non-2xx responses are returned as *APIError.
func (c *Client) GetRaw(ctx context.Context, path string, query url.Values) ([]byte, error) {
	return c.get(ctx, c.base, path, query)
}

// get performs a GET of path relative to base (c.base or c.internal). It is
// the only place a request is built; every caller shares the GET/HEAD-only
// transport.
func (c *Client) get(ctx context.Context, base *url.URL, path string, query url.Values) ([]byte, error) {
	clean, q, err := CleanPath(path)
	if base.Path == InternalBasePath {
		clean, q, err = CleanInternalPath(path)
	}
	if err != nil {
		return nil, err
	}
	for k, vs := range query {
		q[k] = vs
	}
	target := base.String() + "/" + clean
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
		return nil, explainNetwork(explainTLS(err, c.host), c.host, clean, c.http.Timeout)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, explainNetwork(fmt.Errorf("GET %s: reading body: %w", clean, err), c.host, clean, c.http.Timeout)
	}
	if int64(len(body)) > maxBody {
		hint := ""
		if base.Path == BasePath {
			hint = "; use a smaller page size or a filter"
		}
		return nil, fmt.Errorf("GET %s: %w (over %d MiB)%s", clean, ErrResponseTooLarge, maxBody>>20, hint)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &APIError{Method: http.MethodGet, Path: clean, StatusCode: resp.StatusCode, Body: body}
		_ = json.Unmarshal(body, apiErr) // best effort; fields stay empty otherwise
		if apiErr.Code == "" {
			// The internal API's errors look like {"meta":{"rc":"error","msg":"api.err.X"}}.
			var classic struct {
				Meta struct {
					Msg string `json:"msg"`
				} `json:"meta"`
			}
			if json.Unmarshal(body, &classic) == nil {
				apiErr.Code = classic.Meta.Msg
			}
		}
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
