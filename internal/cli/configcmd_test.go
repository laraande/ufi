package cli_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

// runEnv runs ufi with configuration from env, the way the real binary
// reads it, against srv's pinned TLS server.
func runEnv(t *testing.T, env map[string]string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	app := cli.EnvApp(func(k string) string { return env[k] }, &out, &errb)
	code := cli.Execute(t.Context(), app, args)
	return result{out.String(), errb.String(), code}
}

func serverEnv(srv *unifitest.Server) map[string]string {
	cfg := srv.Config()
	return map[string]string{
		unifi.EnvHost:       cfg.Host.String(),
		unifi.EnvCertSHA256: hex.EncodeToString(cfg.CertSHA256),
	}
}

func TestConfigCommand(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.SetObject("info", map[string]any{"applicationVersion": "11.0.104"})
	runs := filepath.Join(t.TempDir(), "runs")

	with := func(extra map[string]string) map[string]string {
		m := serverEnv(srv)
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	countingCmd := `/bin/sh -c 'echo run >> "$1"; echo approve >&2; echo ` + unifitest.APIKey + `' sh ` + runs

	// The key command is not run without --check, and its arguments are
	// not shown.
	r := runEnv(t, with(map[string]string{unifi.EnvAPIKeyCommand: countingCmd}), "config")
	if r.code != 0 || !strings.Contains(r.out, "/bin/sh + 4 arguments") || strings.Contains(r.out, runs) ||
		!strings.Contains(r.out, "not run (use --check)") {
		t.Errorf("config: code %d\n%s%s", r.code, r.out, r.err)
	}
	if _, err := os.Stat(runs); err == nil {
		t.Error("ufi config ran the key command without --check")
	}

	// --check runs it exactly once and calls the gateway.
	r = runEnv(t, with(map[string]string{unifi.EnvAPIKeyCommand: countingCmd}), "config", "--check")
	if r.code != 0 || !strings.Contains(r.out, "GET info (UniFi Network 11.0.104)") || !strings.Contains(r.err, "approve") {
		t.Errorf("config --check: code %d\n%s%s", r.code, r.out, r.err)
	}
	if b, _ := os.ReadFile(runs); string(b) != "run\n" {
		t.Errorf("key command ran %d times, want 1", strings.Count(string(b), "run"))
	}

	// The key is never printed, in tables or JSON.
	for _, args := range [][]string{{"config"}, {"config", "--check"}, {"config", "--json"}} {
		r := runEnv(t, with(map[string]string{unifi.EnvAPIKey: unifitest.APIKey}), args...)
		if r.code != 0 || strings.Contains(r.out+r.err, unifitest.APIKey) {
			t.Errorf("%v: code %d, key printed or failed:\n%s%s", args, r.code, r.out, r.err)
		}
	}

	r = runEnv(t, with(map[string]string{unifi.EnvAPIKey: unifitest.APIKey}), "config", "--json")
	var c configJSON
	err := json.Unmarshal([]byte(r.out), &c)
	if err != nil || !c.OK || len(c.Settings) != 3 || c.Settings[0].Name != "host" ||
		c.setting("api_key").Value == nil || *c.setting("api_key").Value != "UFI_API_KEY" || c.setting("host").Status != "ok" {
		t.Errorf("json: %v %+v", err, c)
	}
	// Unset values are null, not "(not set)".
	r = runEnv(t, nil, "config", "--json")
	c = configJSON{}
	if err := json.Unmarshal([]byte(r.out), &c); err != nil || c.OK || c.setting("host").Value != nil || c.setting("host").Status != "missing" ||
		!strings.Contains(r.err, "HOST and API KEY need attention; see the detail fields") || strings.Contains(r.out, `\u003e`) {
		t.Errorf("json unset: %v %+v\n%s%s", err, c, r.out, r.err)
	}

	// A wrong key fails the gateway check (exit 2) without printing the key.
	r = runEnv(t, with(map[string]string{unifi.EnvAPIKey: "wrong-key"}), "config", "--check")
	if r.code != cli.ExitAPI || !strings.Contains(r.out, "401") || strings.Contains(r.out+r.err, "wrong-key") {
		t.Errorf("wrong key: code %d\n%s%s", r.code, r.out, r.err)
	}
}

func TestConfigCommandProblems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"nothing set", nil, []string{"UFI_HOST is not set", "no API key source is set"}},
		{"two sources", map[string]string{
			unifi.EnvHost: "https://192.0.2.1", unifi.EnvCertSHA256: strings.Repeat("ab", 32),
			unifi.EnvAPIKey: "k", unifi.EnvAPIKeyCommand: "x",
		}, []string{"UFI_API_KEY and UFI_API_KEY_COMMAND"}},
		{"check skips gateway", map[string]string{unifi.EnvHost: "https://192.0.2.1", unifi.EnvCertSHA256: "abcd", unifi.EnvAPIKey: "k"},
			[]string{"UFI_CERT_SHA256 is invalid", "skipped"}},
		{"pin and CA file", map[string]string{unifi.EnvHost: "https://192.0.2.1", unifi.EnvCertSHA256: strings.Repeat("ab", 32),
			unifi.EnvCAFile: "/ca.pem", unifi.EnvAPIKey: "k"}, []string{"are both set", "skipped"}},
		{"bad CA file", map[string]string{unifi.EnvHost: "https://192.0.2.1", unifi.EnvCAFile: "/nonexistent.pem", unifi.EnvAPIKey: "k"},
			[]string{"UFI_CA_FILE is invalid", "skipped"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := runEnv(t, tc.env, "config", "--check")
			if r.code != cli.ExitAPI {
				t.Errorf("code %d, want %d", r.code, cli.ExitAPI)
			}
			for _, w := range tc.want {
				if !strings.Contains(r.out, w) {
					t.Errorf("want %q in:\n%s", w, r.out)
				}
			}
		})
	}
}

// Commands that don't talk to the gateway never fetch the key, so they
// never trigger a secrets prompt.
func TestKeyFetchedOnlyWhenNeeded(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	runs := filepath.Join(t.TempDir(), "runs")
	e := serverEnv(srv)
	e[unifi.EnvAPIKeyCommand] = `/bin/sh -c 'echo run >> "$1"; echo ` + unifitest.APIKey + `' sh ` + runs

	for _, args := range [][]string{{"--help"}, {"resources"}, {"list"}, {"devices", "--help"}, {"show", "nope", "x"}, {"api", "../x"}} {
		r := runEnv(t, e, args...)
		if r.code == cli.ExitAPI {
			t.Errorf("%v: code %d: %s", args, r.code, r.err)
		}
	}
	if _, err := os.Stat(runs); err == nil {
		t.Fatal("a command that doesn't call the gateway ran the key command")
	}
	if r := runEnv(t, e, "sites"); r.code != 0 {
		t.Fatalf("sites: code %d: %s", r.code, r.err)
	}
	if b, _ := os.ReadFile(runs); string(b) != "run\n" {
		t.Errorf("sites ran the key command %d times, want 1", strings.Count(string(b), "run"))
	}
}

// .env.example.tpl must define everything ufi needs, so a copy of it works.
func TestEnvExampleIsComplete(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(unifitest.RepoRoot(t), ".env.example.tpl"))
	if err != nil {
		t.Fatal(err)
	}
	vars := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(k, "#") {
			vars[k] = v
		}
	}
	if _, err := unifi.HostFrom(func(k string) string { return strings.ReplaceAll(vars[k], "<gateway-ip>", "192.0.2.1") }); err != nil {
		t.Error(err)
	}
	if vars[unifi.EnvCertSHA256] == "" {
		t.Errorf("%s is missing", unifi.EnvCertSHA256)
	}
	if _, err := unifi.ResolveKeySource(func(k string) string { return vars[k] }); err != nil {
		t.Error(err)
	}
}

func TestCertificateModes(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.SetObject("info", map[string]any{"applicationVersion": "11.0.104"})
	host := srv.Config().Host.String()
	key := map[string]string{unifi.EnvAPIKey: unifitest.APIKey}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{unifi.EnvAPIKey: unifitest.APIKey}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}

	// Both a pin and a CA file: the row names both.
	r := runEnv(t, with(map[string]string{unifi.EnvHost: host, unifi.EnvCertSHA256: strings.Repeat("ab", 32), unifi.EnvCAFile: "/x.pem"}), "config")
	if r.code != cli.ExitAPI || !strings.Contains(r.out, "UFI_CERT_SHA256 and UFI_CA_FILE=/x.pem") {
		t.Errorf("conflict: code %d\n%s", r.code, r.out)
	}

	// A CA file: standard verification against it.
	ca := srv.CAFile(t)
	r = runEnv(t, with(map[string]string{unifi.EnvHost: host, unifi.EnvCAFile: ca}), "config", "--check")
	if r.code != 0 || !strings.Contains(r.out, "CAs from "+ca) || !strings.Contains(r.out, "GET info") {
		t.Errorf("CA file: code %d\n%s%s", r.code, r.out, r.err)
	}

	// Neither, with a host name: the system's CAs, which don't trust the
	// test server. The error says how to fix it, and nothing suggests
	// skipping verification.
	named := "https://localhost:" + srv.Config().Host.Port()
	r = runEnv(t, with(map[string]string{unifi.EnvHost: named}), "sites")
	if r.code != cli.ExitAPI || !strings.Contains(r.err, "not trusted") || !strings.Contains(r.err, unifi.EnvCertSHA256) {
		t.Errorf("system CAs: code %d\n%s", r.code, r.err)
	}
	r = runEnv(t, with(map[string]string{unifi.EnvHost: named}), "config")
	if r.code != 0 || !strings.Contains(r.out, "system CAs") {
		t.Errorf("config, system CAs: code %d\n%s%s", r.code, r.out, r.err)
	}

	// Neither, with an IP host: a forgotten pin, reported before the key
	// command runs (no needless secrets prompt).
	runs := filepath.Join(t.TempDir(), "runs")
	ipEnv := map[string]string{unifi.EnvHost: host,
		unifi.EnvAPIKeyCommand: `/bin/sh -c 'echo run >> "$1"; echo k' sh ` + runs}
	for _, args := range [][]string{{"sites"}, {"config"}} {
		r = runEnv(t, ipEnv, args...)
		if r.code != cli.ExitAPI || !strings.Contains(r.out+r.err, "UFI_CERT_SHA256 is not set") {
			t.Errorf("%v, IP without pin: code %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
	if _, err := os.Stat(runs); err == nil {
		t.Error("the key command ran although the certificate setting was missing")
	}

	// --host overrides UFI_HOST, for every command and in ufi config.
	e := serverEnv(srv)
	for k, v := range key {
		e[k] = v
	}
	e[unifi.EnvHost] = "https://192.0.2.1" // unreachable: must not be used
	r = runEnv(t, e, "--host", host, "sites")
	if r.code != 0 {
		t.Errorf("--host: code %d: %s", r.code, r.err)
	}
	r = runEnv(t, e, "config", "--host", host)
	if r.code != 0 || !strings.Contains(r.out, host+" (--host)") || strings.Contains(r.out, "192.0.2.1") {
		t.Errorf("config --host: code %d\n%s", r.code, r.out)
	}
	if r := runEnv(t, e, "--host", "http://"+srv.Config().Host.Host, "sites"); r.code != cli.ExitUsage || !strings.Contains(r.err, "--host is invalid") {
		t.Errorf("--host http: code %d: %s", r.code, r.err)
	}
}

// The table stays short; the full advice is listed under "To fix".
func TestConfigOutputLayout(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"config-unset", nil},
		{"config-problems", map[string]string{
			unifi.EnvHost: "https://192.168.1.1", unifi.EnvCertSHA256: "abcd",
			unifi.EnvAPIKey: "k", unifi.EnvAPIKeyFile: "/run/secrets/ufi-api-key",
		}},
		{"config-ok", map[string]string{
			unifi.EnvHost: "https://unifi.example.com", unifi.EnvAPIKeyCommand: "/bin/echo not-a-real-key",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := runEnv(t, tc.env, "config")
			golden(t, tc.name, r.out)
			for _, line := range strings.Split(r.out, "\n") {
				if len(line) > 100 && !strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "  ") {
					t.Errorf("table line too long (%d): %s", len(line), line)
				}
			}
		})
	}
}

// Docs must never set the pin from a live command: in a shell profile that
// would trust whatever certificate is presented at every shell start.
func TestDocsNeverPinFromALiveCommand(t *testing.T) {
	t.Parallel()
	live := regexp.MustCompile(`UFI_CERT_SHA256=["']?(\$\(|` + "`" + `)`)
	root := unifitest.RepoRoot(t)
	files := []string{"README.md", filepath.Join("skills", "ufi", "SKILL.md")}
	docs, _ := filepath.Glob(filepath.Join(root, "docs", "cli", "*.md"))
	for _, d := range docs {
		rel, _ := filepath.Rel(root, d)
		files = append(files, rel)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f)) //nolint:gosec // fixed files in the repo
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if live.MatchString(line) {
				t.Errorf("%s:%d sets UFI_CERT_SHA256 from a command: %s", f, i+1, line)
			}
		}
	}
	if !live.MatchString(`export UFI_CERT_SHA256="$(openssl s_client ...)"`) {
		t.Error("pattern no longer catches the bad form")
	}
}

// configJSON is the shape of 'ufi config --json'.
type configJSON struct {
	OK       bool `json:"ok"`
	Settings []struct {
		Name                 string
		Value                *string
		Status, Detail, Note string
	} `json:"settings"`
}

// setting returns the named setting, or a zero value.
func (c configJSON) setting(name string) (s struct {
	Name                 string
	Value                *string
	Status, Detail, Note string
}) {
	for _, x := range c.Settings {
		if x.Name == name {
			return x
		}
	}
	return s
}
