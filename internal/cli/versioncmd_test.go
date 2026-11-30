package cli_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestVersion(t *testing.T) {
	t.Parallel()
	// No settings at all: the version never needs the network or the key.
	for _, args := range [][]string{{"--version"}, {"-v"}, {"version"}} {
		r := runEnv(t, nil, args...)
		if r.code != 0 || !strings.HasPrefix(r.out, "ufi ") || !strings.Contains(r.out, "built for "+unifi.APIVersion) || r.err != "" {
			t.Errorf("%v: code %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
	// --json applies to the flag form too, in any order and with a
	// subcommand (which then does not run).
	for _, args := range [][]string{{"version", "--json"}, {"--version", "--json"}, {"--json", "-v"}, {"-v", "--json"}} {
		r := runEnv(t, nil, args...)
		var v struct {
			Version string
			API     struct {
				BuiltFor   string   `json:"builtFor"`
				TestedWith []string `json:"testedWith"`
			}
		}
		if err := json.Unmarshal([]byte(r.out), &v); r.code != 0 || err != nil || v.Version == "" || v.API.BuiltFor != unifi.APIVersion || len(v.API.TestedWith) == 0 {
			t.Errorf("%v: code %d, %v\n%s%s", args, r.code, err, r.out, r.err)
		}
	}
	// --version belongs to ufi itself, not to every command: -v on a
	// command is not silently turned into "print the version".
	for _, args := range [][]string{{"sites", "-v"}, {"devices", "--version"}} {
		if r := runEnv(t, nil, args...); r.code != cli.ExitUsage || r.out != "" {
			t.Errorf("%v: code %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
}

func TestConsoleVersionInConfigCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		console, status, note string
	}{
		{unifi.TestedWith[0], "ok", ""},
		{"11.0.50", "warning", "older than the API"},
		{"11.0.300", "ok", "tested with"},
	} {
		srv := unifitest.New(t)
		srv.SetObject("info", map[string]any{"applicationVersion": tc.console})
		e := serverEnv(srv)
		e[unifi.EnvAPIKey] = unifitest.APIKey
		r := runEnv(t, e, "config", "--check")
		row := regexp.MustCompile(`(?m)^GATEWAY +GET info \(UniFi Network ` + regexp.QuoteMeta(tc.console) + `\) +(.+)$`).FindStringSubmatch(r.out)
		if r.code != 0 || row == nil || row[1] != tc.status {
			t.Errorf("%s: code %d, row %q\n%s", tc.console, r.code, row, r.out)
		}
		if (tc.note == "") != !strings.Contains(r.out, "\nNotes:\n") || !strings.Contains(r.out, tc.note) || strings.Contains(r.out, "To fix:") {
			t.Errorf("%s: notes wrong:\n%s", tc.console, r.out)
		}
		// JSON keeps notes apart from problems.
		r = runEnv(t, e, "config", "--check", "--json")
		var c configJSON
		if err := json.Unmarshal([]byte(r.out), &c); err != nil || !c.OK || c.setting("gateway").Status != tc.status ||
			c.setting("gateway").Detail != "" || !strings.Contains(c.setting("gateway").Note, tc.note) {
			t.Errorf("%s: json gateway = %+v, %v", tc.console, c.setting("gateway"), err)
		}
	}
}

func TestDebug(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.SetObject("info", map[string]any{"applicationVersion": "11.0.104"})
	e := serverEnv(srv)
	e[unifi.EnvAPIKey] = unifitest.APIKey

	for name, tc := range map[string]struct {
		env  map[string]string
		args []string
		on   bool
	}{
		"flag":           {nil, []string{"--debug", "sites"}, true},
		"env":            {map[string]string{cli.EnvDebug: "1"}, []string{"sites"}, true},
		"env off":        {map[string]string{cli.EnvDebug: "0"}, []string{"sites"}, false},
		"off":            {nil, []string{"sites"}, false},
		"config --check": {nil, []string{"--debug", "config", "--check"}, true},
	} {
		m := map[string]string{}
		for k, v := range e {
			m[k] = v
		}
		for k, v := range tc.env {
			m[k] = v
		}
		r := runEnv(t, m, tc.args...)
		if r.code != 0 {
			t.Errorf("%s: code %d: %s", name, r.code, r.err)
		}
		logged := strings.Contains(r.err, "ufi: debug: GET /proxy/network/integration/v1/")
		if logged != tc.on {
			t.Errorf("%s: debug logged = %v\n%s", name, logged, r.err)
		}
		if tc.on && name != "config --check" && !strings.Contains(r.err, "console runs UniFi Network 11.0.104 (ufi built for "+unifi.APIVersion) {
			t.Errorf("%s: no console version in debug output\n%s", name, r.err)
		}
		if strings.Contains(r.out+r.err, unifitest.APIKey) {
			t.Errorf("%s: key printed", name)
		}
	}
}

// README's Compatibility section lists exactly what the binary reports.
func TestCompatibilityDocs(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(unifitest.RepoRoot(t), "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, sec, ok := strings.Cut(string(b), "\n## Compatibility\n")
	if !ok {
		t.Fatal("README has no Compatibility section")
	}
	sec, _, _ = strings.Cut(sec, "\n## ")
	for _, v := range append([]string{unifi.APIVersion}, unifi.TestedWith...) {
		if !strings.Contains(sec, v) {
			t.Errorf("Compatibility section does not mention %s", v)
		}
	}
}

// Network-sourced text in --debug output is sanitized; an empty version is
// reported as unknown.
func TestDebugConsoleVersionOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ version, want string }{
		{"11.0.104\x1b]0;pwned\x07\x1b[2J", "console runs UniFi Network 11.0.104 ]0;pwned  [2J"},
		{"", "console version unknown"},
	} {
		srv := unifitest.New(t)
		srv.SetObject("info", map[string]any{"applicationVersion": tc.version})
		e := serverEnv(srv)
		e[unifi.EnvAPIKey] = unifitest.APIKey
		r := runEnv(t, e, "--debug", "sites")
		if strings.ContainsAny(r.err, "\x1b\x07") || !strings.Contains(r.err, tc.want) {
			t.Errorf("%q: stderr = %q", tc.version, r.err)
		}
	}
}

// Console-sourced text in errors and --debug output reaches stderr without
// terminal controls; line breaks stay.
func TestStderrIsSanitized(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Handle("sites", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"statusCode":500,"code":"x","message":"boom\u001b]0;pwned\u0007\u001b[2J\u202e"}`))
	})
	e := serverEnv(srv)
	e[unifi.EnvAPIKey] = unifitest.APIKey
	for _, args := range [][]string{{"sites"}, {"--debug", "sites"}} {
		r := runEnv(t, e, args...)
		if r.code != cli.ExitAPI || strings.ContainsAny(r.err, "\x1b\x07\u202e") || !strings.Contains(r.err, "boom ]0;pwned") {
			t.Errorf("%v: code %d, stderr %q", args, r.code, r.err)
		}
	}
	// Multi-line messages keep their line breaks.
	if r := runEnv(t, nil, "sites"); !strings.Contains(r.err, "\n") {
		t.Errorf("line breaks lost: %q", r.err)
	}
}

// Commands whose output is always JSON don't advertise --json as a switch,
// but still accept it.
func TestAlwaysJSONCommands(t *testing.T) {
	t.Parallel()
	flagLine := regexp.MustCompile(`(?m)^\s+--json\s`)
	for _, c := range []string{"show", "api", "internal-api"} {
		r := runEnv(t, nil, c, "--help")
		if r.code != 0 || flagLine.MatchString(r.out) || !strings.Contains(r.out, "always JSON") {
			t.Errorf("%s --help: code %d\n%s", c, r.code, r.out)
		}
	}
	if r := runEnv(t, nil, "devices", "--help"); !flagLine.MatchString(r.out) {
		t.Errorf("devices --help should list --json:\n%s", r.out)
	}
	srv := unifitest.New(t)
	addSynthetic(srv)
	for _, args := range [][]string{{"api", "info"}, {"api", "info", "--json"}} {
		r := run(t, srv, args...)
		if r.code != 0 || !json.Valid([]byte(r.out)) {
			t.Errorf("%v: code %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
}
