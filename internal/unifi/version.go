package unifi

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CompareVersions compares dotted numeric versions such as "11.0.97" and
// "11.0.104". ok is false if either is not of that form.
func CompareVersions(a, b string) (cmp int, ok bool) {
	pa, okA := parseVersion(a)
	pb, okB := parseVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

func parseVersion(v string) ([]int, bool) {
	parts := strings.Split(strings.TrimSpace(v), ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	return out, len(out) > 0
}

// ConsoleVersionNote compares the console's UniFi Network version with the
// version ufi was built for and tested with. It returns warn for versions
// likely to cause trouble (older than APIVersion, or another major
// version) and a note for untested ones; both are "" when all is well.
func ConsoleVersionNote(console string) (note string, warn bool) {
	cmp, ok := CompareVersions(console, APIVersion)
	if !ok {
		return fmt.Sprintf("console version %q is not in the expected form; ufi was built for %s", console, APIVersion), false
	}
	pc, _ := parseVersion(console)
	pa, _ := parseVersion(APIVersion)
	if pc[0] != pa[0] {
		return fmt.Sprintf("console runs UniFi Network %s, a different major version than ufi was built for (%s); it is untested", console, APIVersion), true
	}
	if cmp < 0 {
		return fmt.Sprintf("console runs UniFi Network %s, older than the API ufi was built for (%s); some endpoints may be missing", console, APIVersion), true
	}
	for _, v := range TestedWith {
		if c, ok := CompareVersions(v, console); ok && c == 0 {
			return "", false
		}
	}
	return fmt.Sprintf("console runs UniFi Network %s; ufi was tested with %s. It should work; report anything odd", console, strings.Join(TestedWith, ", ")), false
}

// debugTransport logs each request when w is set. It sits inside the
// read-only transport, so a refused method is never sent or logged as sent,
// and it never logs headers.
func debugTransport(next http.RoundTripper, w io.Writer) http.RoundTripper {
	if w == nil {
		return next
	}
	return roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		start := time.Now()
		resp, err := next.RoundTrip(req)
		target := req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			target += "?" + req.URL.RawQuery
		}
		if err != nil {
			_, _ = fmt.Fprintf(w, "ufi: debug: %s %s: %v (%s)\n", req.Method, target, err, time.Since(start).Round(time.Millisecond))
			return nil, err
		}
		// Log when the body is closed, so the time includes reading it.
		status := resp.StatusCode
		var once sync.Once
		resp.Body = &closeHook{ReadCloser: resp.Body, onClose: func() {
			once.Do(func() {
				_, _ = fmt.Fprintf(w, "ufi: debug: %s %s -> %d (%s)\n", req.Method, target, status, time.Since(start).Round(time.Millisecond))
			})
		}}
		return resp, nil
	})
}

// closeHook runs onClose when the body is closed.
type closeHook struct {
	io.ReadCloser
	onClose func()
}

func (c *closeHook) Close() error {
	err := c.ReadCloser.Close()
	c.onClose()
	return err
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
