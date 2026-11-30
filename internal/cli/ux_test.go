package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestUsageMessages(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"sites", "extra"}, []string{`ufi: sites takes no arguments; got "extra"`, "Run 'ufi sites --help' for usage."}},
		{[]string{"show", "devices"}, []string{`ufi: show takes <resource> <id> [sub]; got "devices"`, "Run 'ufi show --help'"}},
		{[]string{"api"}, []string{"ufi: api takes <path>; got none"}},
		{[]string{"devics"}, []string{"Did you mean this?", "devices", "Run 'ufi --help' for usage."}},
		{[]string{"devices", "--nope"}, []string{"unknown flag: --nope", "Run 'ufi devices --help'"}},
		{[]string{"help", "nope"}, []string{`unknown help topic "nope"`}},
		{[]string{"--host", "192.168.1.1", "sites"}, []string{"--host is invalid", "did you mean https://192.168.1.1?"}},
	} {
		r := runEnv(t, nil, tc.args...)
		if r.code != cli.ExitUsage {
			t.Errorf("%v: code %d, want 1\n%s", tc.args, r.code, r.err)
		}
		for _, w := range tc.want {
			if !strings.Contains(r.err, w) {
				t.Errorf("%v: stderr lacks %q:\n%s", tc.args, w, r.err)
			}
		}
	}
	if r := runEnv(t, nil, "help", "config"); r.code != 0 || !strings.Contains(r.out, "ufi config [flags]") {
		t.Errorf("help config: code %d\n%s", r.code, r.out)
	}
}

// Settings errors from data commands point to 'ufi config'.
func TestSetupHint(t *testing.T) {
	t.Parallel()
	r := runEnv(t, nil, "sites")
	if r.code != cli.ExitAPI || !strings.Contains(r.err, "UFI_HOST is not set") || !strings.Contains(r.err, "Run 'ufi config' to check your setup.") {
		t.Errorf("sites: code %d\n%s", r.code, r.err)
	}
	if r := runEnv(t, nil, "config"); strings.Contains(r.err, "Run 'ufi config'") {
		t.Errorf("config should not suggest itself:\n%s", r.err)
	}
}

func TestConfigCheckGatewayFailure(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	e := serverEnv(srv)
	e[unifi.EnvAPIKey] = "wrong-key"
	r := runEnv(t, e, "config", "--check")
	if r.code != cli.ExitAPI || !strings.Contains(r.err, "settings look right, but the gateway check failed; see 'To fix' above") ||
		!strings.Contains(r.out, "key rejected") {
		t.Errorf("code %d\n%s%s", r.code, r.out, r.err)
	}
}

func TestCompletionIsListed(t *testing.T) {
	t.Parallel()
	r := runEnv(t, nil, "--help")
	setup, _, _ := strings.Cut(r.out, "Integration API commands:")
	if !strings.Contains(setup, "completion") {
		t.Errorf("completion not under Setup commands:\n%s", r.out)
	}
	if r := runEnv(t, nil, "completion", "zsh"); r.code != 0 || !strings.Contains(r.out, "#compdef ufi") {
		t.Errorf("completion zsh: code %d", r.code)
	}
}

// Ctrl-C (a cancelled context) exits 130 with a short message.
func TestInterrupted(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	e := serverEnv(srv)
	e[unifi.EnvAPIKey] = unifitest.APIKey
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, errb bytes.Buffer
	code := cli.Execute(ctx, cli.EnvApp(func(k string) string { return e[k] }, &out, &errb), []string{"sites"})
	if code != cli.ExitInterrupted || strings.TrimSpace(errb.String()) != "ufi: interrupted" {
		t.Errorf("code %d, stderr %q", code, errb.String())
	}
}

func TestHelpCommand(t *testing.T) {
	t.Parallel()
	// Same help as --help, including the -h line.
	a, b := runEnv(t, nil, "help", "config"), runEnv(t, nil, "config", "--help")
	if a.code != 0 || a.out != b.out || !strings.Contains(a.out, "-h, --help") {
		t.Errorf("help config differs from config --help:\n%s\n---\n%s", a.out, b.out)
	}
	// Extra words are ignored, as cobra does.
	if r := runEnv(t, nil, "help", "sites", "extra"); r.code != 0 || !strings.Contains(r.out, "ufi sites") {
		t.Errorf("help sites extra: code %d\n%s%s", r.code, r.out, r.err)
	}
	// One hint, not two.
	if r := runEnv(t, nil, "help", "nope"); r.code != cli.ExitUsage || strings.Contains(r.err, "Run 'ufi help --help'") {
		t.Errorf("help nope: code %d\n%s", r.code, r.err)
	}
	// Completion of help topics.
	r := runEnv(t, nil, "__complete", "help", "")
	for _, want := range []string{"sites", "devices", "config"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("help completion lacks %s:\n%s", want, r.out)
		}
	}
	if r := runEnv(t, nil, "__complete", "help", "dev"); !strings.Contains(r.out, "devices") || strings.Contains(r.out, "sites") {
		t.Errorf("help completion with prefix:\n%s", r.out)
	}
}

func TestConfigSummaryNamesFailures(t *testing.T) {
	t.Parallel()
	r := runEnv(t, map[string]string{unifi.EnvHost: "https://192.0.2.1", unifi.EnvCertSHA256: "abcd", unifi.EnvAPIKey: "k"}, "config")
	if r.code != cli.ExitAPI || !strings.Contains(r.err, "ufi: CERTIFICATE needs attention; see 'To fix' above") {
		t.Errorf("one failure: %s", r.err)
	}
	r = runEnv(t, map[string]string{unifi.EnvHost: "https://192.0.2.1", unifi.EnvCertSHA256: "abcd"}, "config")
	if !strings.Contains(r.err, "CERTIFICATE and API KEY need attention") {
		t.Errorf("two failures: %s", r.err)
	}
}

// The raw commands are api and internal-api; the pre-release names
// get and internal-get are gone.
func TestAPICommandNames(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	addSynthetic(srv)
	if r := run(t, srv, "api", "info"); r.code != 0 {
		t.Errorf("api info: code %d: %s", r.code, r.err)
	}
	for _, old := range []string{"get", "internal-get"} {
		if r := runEnv(t, nil, old, "x"); r.code != cli.ExitUsage {
			t.Errorf("%s: code %d, want usage error", old, r.code)
		}
	}
	help := runEnv(t, nil, "--help").out
	if !strings.Contains(help, "\n  api ") || !strings.Contains(help, "\n  internal-api ") {
		t.Errorf("root help should list api and internal-api:\n%s", help)
	}
}

// --host can't send the key to an arbitrary host: it needs a pin or a CA
// file, so a host with merely a public certificate fails verification.
func TestHostNeedsPinOrCA(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	e := map[string]string{unifi.EnvHost: "https://192.0.2.1", unifi.EnvAPIKey: unifitest.APIKey}
	r := runEnv(t, e, "--host", srv.Config().Host.String(), "sites")
	if r.code != cli.ExitUsage || !strings.Contains(r.err, "--host needs UFI_CERT_SHA256 or UFI_CA_FILE") {
		t.Errorf("code %d\n%s", r.code, r.err)
	}
	if n := len(srv.Requests()); n != 0 {
		t.Errorf("%d requests reached the --host server", n)
	}
	// Commands that send nothing still work, and config shows the problem.
	r = runEnv(t, e, "--host", srv.Config().Host.String(), "config")
	if !strings.Contains(r.out, "HOST ") || !strings.Contains(r.out, "--host needs UFI_CERT_SHA256 or UFI_CA_FILE") {
		t.Errorf("config --host: code %d\n%s", r.code, r.out)
	}
	if r := runEnv(t, e, "--host", srv.Config().Host.String(), "completion", "zsh"); r.code != 0 {
		t.Errorf("completion with --host: code %d\n%s", r.code, r.err)
	}
	if n := len(srv.Requests()); n != 0 {
		t.Errorf("%d requests reached the --host server", n)
	}
	e[unifi.EnvCAFile] = srv.CAFile(t)
	if r := runEnv(t, e, "--host", srv.Config().Host.String(), "sites"); r.code != 0 {
		t.Errorf("with a CA file: code %d\n%s", r.code, r.err)
	}
}

func TestCompletionShells(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"completion"}, {"completion", "nope"}, {"completion", "zsh", "extra"}, {"completion", "powershell"}} {
		if r := runEnv(t, nil, args...); r.code != cli.ExitUsage {
			t.Errorf("%v: code %d\n%s", args, r.code, r.err)
		}
	}
	for _, sh := range []string{"bash", "zsh", "fish"} {
		if r := runEnv(t, nil, "completion", sh); r.code != 0 || r.out == "" {
			t.Errorf("completion %s: code %d", sh, r.code)
		}
	}
}

// ufi config catches a key command whose program doesn't exist, without
// running anything.
func TestConfigFindsMissingKeyProgram(t *testing.T) {
	t.Parallel()
	e := map[string]string{unifi.EnvHost: "https://unifi.example.com", unifi.EnvAPIKeyCommand: "no-such-secrets-tool get key"}
	r := runEnv(t, e, "config")
	if r.code != cli.ExitAPI || !strings.Contains(r.out, "program not found") || !strings.Contains(r.out, "unreadable") {
		t.Errorf("code %d\n%s%s", r.code, r.out, r.err)
	}
}

// networks and wifi take --filter, like the other list commands.
func TestFilterOnNetworksAndWifi(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	addSynthetic(srv)
	for _, c := range []string{"networks", "wifi"} {
		r := run(t, srv, c, "--filter", "name.eq('x')")
		if r.code != 0 {
			t.Errorf("%s --filter: code %d: %s", c, r.code, r.err)
		}
	}
	var filtered int
	for _, req := range srv.Requests() {
		if req.Query.Get("filter") == "name.eq('x')" {
			filtered++
		}
	}
	if filtered < 2 {
		t.Errorf("filter reached the API %d times, want 2", filtered)
	}
}

// A key program that exists but can't be run is not reported as missing.
func TestConfigKeyProgramNotExecutable(t *testing.T) {
	t.Parallel()
	prog := filepath.Join(t.TempDir(), "getkey")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\necho k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runEnv(t, map[string]string{unifi.EnvHost: "https://unifi.example.com", unifi.EnvAPIKeyCommand: prog}, "config")
	if r.code != cli.ExitAPI || strings.Contains(r.out, "program not found") || !strings.Contains(r.out, "permission denied") {
		t.Errorf("code %d\n%s", r.code, r.out)
	}
}

// ufi config never reads the key while the host or certificate is wrong,
// even with --check.
func TestConfigDoesNotReadKeyForBadSettings(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	runs := filepath.Join(t.TempDir(), "runs")
	e := map[string]string{unifi.EnvHost: "https://192.0.2.1",
		unifi.EnvAPIKeyCommand: `/bin/sh -c 'echo run >> "$1"; echo k' sh ` + runs}
	for _, args := range [][]string{
		{"--host", srv.Config().Host.String(), "config", "--check"}, // --host without a pin
		{"config", "--check"}, // IP host without a pin
	} {
		r := runEnv(t, e, args...)
		if r.code != cli.ExitAPI || !strings.Contains(r.out, "not read (fix the settings above first)") {
			t.Errorf("%v: code %d\n%s", args, r.code, r.out)
		}
	}
	if _, err := os.Stat(runs); err == nil {
		t.Error("the key command ran although the host or certificate was wrong")
	}
}
