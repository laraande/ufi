package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

// configResult says which part of 'ufi config' failed, after the details
// have been printed.
func configResult(failed []string, gatewayOK, json bool) error {
	where := "'To fix' above"
	if json {
		where = "the detail fields"
	}
	switch {
	case len(failed) == 1:
		return fmt.Errorf("%s needs attention; see %s", failed[0], where)
	case len(failed) > 1:
		return fmt.Errorf("%s need attention; see %s", joinAnd(failed), where)
	case !gatewayOK:
		return fmt.Errorf("settings look right, but the gateway check failed; see %s", where)
	}
	return nil
}

// joinAnd joins names as "A", "A and B" or "A, B and C".
func joinAnd(names []string) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// shortFingerprint shortens a pinned fingerprint for the table; --json
// keeps it whole.
func shortFingerprint(v string) string {
	fp, ok := strings.CutPrefix(v, "pinned ")
	if !ok || len(fp) < 30 {
		return v
	}
	return "pinned " + fp[:8] + "…" + fp[len(fp)-5:]
}

func configCmd(g *globals) *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show where ufi gets its settings and API key, and test them",
		Long: `Show the gateway host, how its certificate is checked and where the API
key comes from. The key itself is never printed.

The certificate is checked one of three ways:

  UFI_CERT_SHA256  pin: trust exactly the certificate with this SHA-256
                   fingerprint (for the console's self-signed default)
  UFI_CA_FILE      trust certificates signed by the CAs in this PEM file
  neither          standard verification against the system's CAs (for a
                   certificate from a public CA, e.g. Let's Encrypt;
                   UFI_HOST must then be the name on the certificate)

Setting both UFI_CERT_SHA256 and UFI_CA_FILE is an error, and so is an
IP address in UFI_HOST with neither (a public CA can't vouch for it).
ufi never skips verification.

The API key is read from exactly one of:

  UFI_API_KEY          the key itself
  UFI_API_KEY_FILE     a file that holds the key
  UFI_API_KEY_COMMAND  a command that prints the key on stdout, run
                       without a shell (quotes work; $VARS, pipes and
                       globs don't); its stderr and stdin are passed
                       through so it can prompt. Timeout 60s, or
                       UFI_API_KEY_COMMAND_TIMEOUT (e.g. 90s)

Setting more than one of these is an error. With none set, ufi uses the
systemd credential "ufi-api-key" ($CREDENTIALS_DIRECTORY/ufi-api-key)
when it runs in a unit with LoadCredential= or LoadCredentialEncrypted=.

--json prints {ok, settings: [{name, value, status, detail, note}]}, one
setting each for host, certificate, api_key, "skill:claude" and, where
installed, "skill:codex" and "skill:agents" (whether the skill from
'ufi skill install' matches this ufi; never an error)
and, with --check, gateway, in that order. value is null when unset; detail says what to fix; note is
information that needs no fix. Example: ufi config --json | jq
'.settings[] | select(.name == "api_key") | .status'.

ufi config reads key files to check them but never runs the key command.
--check also runs the command if that is the source, then calls the
gateway once (GET info) to prove the whole setup works.`,
		Example: `  ufi config
  ufi config --check

  # Try a key source, with UFI_HOST and UFI_CERT_SHA256 already set:
  UFI_API_KEY_COMMAND='pass show unifi/api-key' ufi config --check
  UFI_API_KEY_FILE=/run/secrets/ufi-api-key ufi config --json`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			getenv := g.getenv
			type line struct {
				Name   string `json:"-"`
				Value  string `json:"value"`
				Status string `json:"status"`           // short: ok, missing, invalid, ...
				Detail string `json:"detail,omitempty"` // what is wrong and how to fix it
				Note   string `json:"note,omitempty"`   // information that needs no fix
			}
			var lines []line
			ok := true
			add := func(name, value string, err error) {
				l := line{Name: name, Value: value, Status: "ok"}
				if err != nil {
					l.Status, l.Detail, ok = shortStatus(err), err.Error(), false
				}
				lines = append(lines, l)
			}

			host, err := unifi.HostFrom(getenv)
			if err == nil {
				err = g.hostOverrideError()
			}
			hostValue := strings.TrimSpace(getenv(unifi.EnvHost))
			switch {
			case g.host != "":
				hostValue += " (--host)"
			case hostValue == "":
				hostValue = notSet
			}
			add("HOST", hostValue, err)
			cfg := unifi.Config{Host: host}
			if host == nil {
				// How the certificate is checked depends on the host (an IP
				// needs a pin), so don't guess.
				lines = append(lines, line{Name: "CERTIFICATE", Value: "-", Status: "needs HOST"})
			} else {
				err = unifi.TLSFrom(getenv, &cfg)
				value := tlsValue(cfg, err, getenv)
				if value == "" {
					value = notSet
				}
				add("CERTIFICATE", value, err)
			}

			src, srcErr := unifi.ResolveKeySource(getenv)
			src.Stderr = g.app.Err
			keyStatus := srcErr
			var key string
			settingsOK := ok // host and certificate rows so far
			switch {
			case srcErr != nil:
			case !settingsOK:
				// Never read the key while the host or certificate is wrong:
				// it is fetched only for a console ufi would actually trust.
			case src.Kind == unifi.KeyFromCommand && !check:
				// Running the command could prompt; only --check does that.
				// Checking that the program exists is safe.
				keyStatus = src.Locate()
			default:
				key, keyStatus = src.Key(ctx)
			}
			keyValue := src.String()
			switch {
			case errors.Is(srcErr, unifi.ErrMissingKey):
				keyValue = notSet
			case srcErr != nil:
				keyValue = "-"
			}
			add("API KEY", keyValue, keyStatus)
			if srcErr == nil && !settingsOK {
				lines[len(lines)-1].Status = "not read (fix the settings above first)"
			} else if srcErr == nil && keyStatus == nil && src.Kind == unifi.KeyFromCommand && !check {
				lines[len(lines)-1].Status = "not run (use --check)"
			}

			for _, r := range skillStates(getenv) {
				lines = append(lines, line{Name: r.Name, Value: r.Path, Status: r.Status, Note: r.Note})
			}

			if check {
				if !ok {
					lines = append(lines, line{Name: "GATEWAY", Value: "-", Status: "skipped"})
				} else {
					cfg.APIKey = key
					console, err := gatewayCheck(ctx, cfg, g)
					value := "GET info"
					if console != "" {
						value += " (UniFi Network " + console + ")"
					}
					add("GATEWAY", value, err)
					if err == nil && console != "" {
						if note, warn := unifi.ConsoleVersionNote(console); note != "" {
							l := &lines[len(lines)-1]
							l.Note = note
							if warn {
								l.Status = "warning" // still exit 0: the check passed
							}
						}
					}
				}
			}

			var failed []string
			gatewayOK := true
			for _, l := range lines {
				if l.Detail == "" {
					continue
				}
				if l.Name == "GATEWAY" {
					gatewayOK = false
				} else {
					failed = append(failed, l.Name)
				}
			}

			if g.json {
				type jsonSetting struct {
					Name   string  `json:"name"`
					Value  *string `json:"value"` // null when not set
					Status string  `json:"status"`
					Detail string  `json:"detail,omitempty"`
					Note   string  `json:"note,omitempty"`
				}
				out := struct {
					OK       bool          `json:"ok"`
					Settings []jsonSetting `json:"settings"`
				}{OK: ok}
				for _, l := range lines {
					name := strings.NewReplacer(" (", ":", ")", "", " ", "_").Replace(strings.ToLower(l.Name))
					s := jsonSetting{Name: name, Status: l.Status, Detail: l.Detail, Note: l.Note}
					if l.Value != notSet && l.Value != "-" && l.Value != "" {
						v := l.Value
						s.Value = &v
					}
					out.Settings = append(out.Settings, s)
				}
				if err := printJSON(g.app.Out, out); err != nil {
					return err
				}
			} else {
				rows := make([][]string, 0, len(lines))
				for _, l := range lines {
					rows = append(rows, []string{l.Name, shortFingerprint(l.Value), l.Status})
				}
				if err := printTable(g.app.Out, []string{"SETTING", "VALUE", "STATUS"}, rows); err != nil {
					return err
				}
				// The full advice goes below the table, where multi-line
				// messages stay readable.
				var fix, notes strings.Builder
				item := func(name, text string) string {
					return "  " + name + ": " + strings.ReplaceAll(sanitizeLines(text), "\n", "\n    ") + "\n"
				}
				for _, l := range lines {
					if l.Detail != "" {
						fix.WriteString(item(l.Name, l.Detail))
					}
					if l.Note != "" {
						notes.WriteString(item(l.Name, l.Note))
					}
				}
				for _, sec := range []struct {
					title string
					b     *strings.Builder
				}{{"To fix", &fix}, {"Notes", &notes}} {
					if sec.b.Len() == 0 {
						continue
					}
					if _, err := fmt.Fprintf(g.app.Out, "\n%s:\n%s", sec.title, sec.b.String()); err != nil {
						return err
					}
				}
			}
			return configResult(failed, gatewayOK, g.json)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "also run the key command and call the gateway once")
	return cmd
}

const notSet = "(not set)"

// shortStatus names a problem in a word or two for the table; the full
// message goes under "To fix".
func shortStatus(err error) string {
	var apiErr *unifi.APIError
	switch {
	case errors.Is(err, unifi.ErrMissingHost), errors.Is(err, unifi.ErrMissingKey), errors.Is(err, unifi.ErrMissingFingerprint):
		return "missing"
	case errors.Is(err, unifi.ErrKeyConflict), errors.Is(err, unifi.ErrTLSConflict):
		return "conflict"
	case errors.Is(err, unifi.ErrBadHost), errors.Is(err, unifi.ErrBadFingerprint), errors.Is(err, unifi.ErrBadCAFile):
		return "invalid"
	case errors.Is(err, unifi.ErrKeySource):
		return "unreadable"
	case errors.Is(err, unifi.ErrCertUntrusted), errors.Is(err, unifi.ErrCertMismatch):
		return "untrusted"
	case errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden):
		return "key rejected"
	}
	return "failed"
}

// sanitizeLines removes terminal controls from each line of s, keeping
// the line breaks.
func sanitizeLines(s string) string {
	parts := strings.Split(s, "\n")
	for i, p := range parts {
		parts[i] = sanitize(p)
	}
	return strings.Join(parts, "\n")
}

// tlsValue says how the certificate will be checked, or shows the raw
// setting that failed.
func tlsValue(cfg unifi.Config, err error, getenv func(string) string) string {
	if err == nil {
		return cfg.TLSMode()
	}
	fp, ca := strings.TrimSpace(getenv(unifi.EnvCertSHA256)), strings.TrimSpace(getenv(unifi.EnvCAFile))
	switch {
	case fp != "" && ca != "":
		return unifi.EnvCertSHA256 + " and " + unifi.EnvCAFile + "=" + ca
	case fp != "":
		return fp
	}
	return ca
}

// gatewayCheck makes one read with the key already fetched, so a key
// command runs (and prompts) only once. It returns the console's UniFi
// Network version.
func gatewayCheck(ctx context.Context, cfg unifi.Config, g *globals) (string, error) {
	c, err := unifi.New(cfg, g.clientOptions()...)
	if err != nil {
		return "", err
	}
	var info struct {
		ApplicationVersion string `json:"applicationVersion"`
	}
	if err := c.Get(ctx, "info", nil, &info); err != nil {
		return "", err
	}
	return info.ApplicationVersion, nil
}
