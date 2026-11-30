package cli_test

import (
	"bytes"
	"context"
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

// The raw commands are api and internal-api; the old names still work.
func TestAPICommandNames(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	addSynthetic(srv)
	a, b := run(t, srv, "api", "info"), run(t, srv, "get", "info")
	if a.code != 0 || a.out != b.out || b.code != 0 {
		t.Errorf("api vs get: %d/%d\n%s\n%s", a.code, b.code, a.out, b.out)
	}
	help := runEnv(t, nil, "--help").out
	if !strings.Contains(help, "\n  api ") || !strings.Contains(help, "\n  internal-api ") || strings.Contains(help, "\n  get ") {
		t.Errorf("root help should list api and internal-api, not get:\n%s", help)
	}
	if r := runEnv(t, nil, "internal-get", "--help"); r.code != 0 || !strings.Contains(r.out, "ufi internal-api <path>") {
		t.Errorf("internal-get alias: code %d\n%s%s", r.code, r.out, r.err)
	}
}
