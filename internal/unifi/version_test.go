package unifi_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestCompareVersions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want int
		ok   bool
	}{
		{"11.0.104", "11.0.97", 1, true}, // numeric, not lexical
		{"11.0.97", "11.0.97", 0, true},
		{"10.3.1", "11.0.97", -1, true},
		{"11.1", "11.0.97", 1, true},
		{"11", "11.0.0", 0, true},
		{"11.0.x", "11.0.97", 0, false},
		{"", "11.0.97", 0, false},
	} {
		got, ok := unifi.CompareVersions(tc.a, tc.b)
		if got != tc.want || ok != tc.ok {
			t.Errorf("CompareVersions(%q, %q) = %d, %v; want %d, %v", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
}

func TestConsoleVersionNote(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		console  string
		wantNote string
		warn     bool
	}{
		{unifi.TestedWith[0], "", false},
		{"11.0.200", "tested with", false},
		{"11.0.50", "older than the API", true},
		{"12.0.3", "different major version", true},
		{"10.3.1", "different major version", true},
		{"banana", "not in the expected form", false},
	} {
		note, warn := unifi.ConsoleVersionNote(tc.console)
		if warn != tc.warn || (tc.wantNote == "") != (note == "") || !strings.Contains(note, tc.wantNote) {
			t.Errorf("ConsoleVersionNote(%q) = %q, %v", tc.console, note, warn)
		}
	}
}

func TestDebugLogsRequestsWithoutHeaders(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	var log bytes.Buffer
	c, err := unifi.New(srv.Config(), unifi.WithDebug(&log))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetRaw(t.Context(), "sites", nil); err != nil {
		t.Fatal(err)
	}
	_, _ = c.GetRaw(t.Context(), "nope", nil)
	got := log.String()
	for _, want := range []string{"ufi: debug: GET /proxy/network/integration/v1/sites -> 200 (", "GET /proxy/network/integration/v1/nope -> 404"} {
		if !strings.Contains(got, want) {
			t.Errorf("log missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, unifitest.APIKey) || strings.Contains(strings.ToLower(got), "x-api-key") {
		t.Errorf("debug log contains the key or headers:\n%s", got)
	}

	// A refused method never reaches the logging transport.
	log.Reset()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/x", nil)
	resp, err := c.Transport().RoundTrip(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err == nil {
		t.Fatal("POST was not refused")
	}
	if log.Len() != 0 {
		t.Errorf("refused request was logged: %s", log.String())
	}
}

func TestConsoleVersionNoteNormalizes(t *testing.T) {
	t.Parallel()
	for _, v := range []string{" " + unifi.TestedWith[0], unifi.TestedWith[0] + "\n"} {
		if note, warn := unifi.ConsoleVersionNote(strings.TrimSpace(v)); note != "" || warn {
			t.Errorf("%q: %q, %v", v, note, warn)
		}
	}
	if _, warn := unifi.ConsoleVersionNote("011.0.200"); warn {
		t.Error("011 is major 11")
	}
}
