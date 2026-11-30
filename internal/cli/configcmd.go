package cli

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

// errConfig marks 'ufi config' finding a problem it has already printed.
var errConfig = errors.New("configuration is incomplete; see above")

func configCmd(g *globals) *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show where ufi gets its settings and API key, and test them",
		Long: `Show the gateway host, the pinned certificate fingerprint and where the
API key comes from. The key itself is never printed.

The API key is read from exactly one of:

  UNIFI_API_KEY             the key itself
  UNIFI_API_KEY_FILE        a file that holds the key
  UNIFI_API_KEY_COMMAND     a command that prints the key on stdout, run
                            without a shell (quotes work; $VARS, pipes and
                            globs don't); its stderr and stdin are passed
                            through so it can prompt. Timeout 60s, or
                            UNIFI_API_KEY_COMMAND_TIMEOUT (e.g. 90s)

Setting more than one of these is an error. With none set, ufi uses the
systemd credential "unifi-api-key" ($CREDENTIALS_DIRECTORY/unifi-api-key)
when it runs in a unit with LoadCredential= or LoadCredentialEncrypted=.

ufi config reads key files to check them but never runs the key command.
--check also runs the command if that is the source, then calls the
gateway once (GET info) to prove the whole setup works.`,
		Example: `  ufi config
  ufi config --check

  # Try a key source, with UNIFI_HOST and UNIFI_CERT_SHA256 already set:
  UNIFI_API_KEY_COMMAND='pass show unifi/api-key' ufi config --check
  UNIFI_API_KEY_FILE=/run/secrets/unifi-api-key ufi config --json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			getenv := g.app.Getenv
			type line struct {
				Name   string `json:"-"`
				Value  string `json:"value"`
				Status string `json:"status"`
			}
			var lines []line
			ok := true
			add := func(name, value string, err error) {
				status := "ok"
				if err != nil {
					status, ok = err.Error(), false
				}
				lines = append(lines, line{name, value, status})
			}

			host, err := unifi.HostFrom(getenv)
			add("HOST", strings.TrimSpace(getenv(unifi.EnvHost)), err)
			fp, err := unifi.FingerprintFrom(getenv, host)
			add("FINGERPRINT", fingerprint(fp, getenv), err)

			src, srcErr := unifi.ResolveKeySource(getenv)
			src.Stderr = g.app.Err
			keyStatus := srcErr
			var key string
			switch {
			case srcErr != nil:
			case src.Kind == unifi.KeyFromCommand && !check:
				// Running the command could prompt; only --check does that.
			default:
				key, keyStatus = src.Key(ctx)
			}
			keyValue := src.String()
			if srcErr != nil {
				keyValue = ""
			}
			add("API KEY", keyValue, keyStatus)
			if srcErr == nil && src.Kind == unifi.KeyFromCommand && !check {
				lines[len(lines)-1].Status = "not run (use --check)"
			}

			if check {
				if !ok {
					add("GATEWAY", "", errors.New("skipped: fix the settings above first"))
				} else {
					cfg := unifi.Config{Host: host, CertSHA256: fp, APIKey: key}
					version, err := gatewayCheck(ctx, cfg, g)
					add("GATEWAY", strings.TrimSpace("GET info "+version), err)
				}
			}

			if g.json {
				m := map[string]line{}
				for _, l := range lines {
					m[strings.ToLower(strings.ReplaceAll(l.Name, " ", "_"))] = l
				}
				if err := printJSON(g.app.Out, m); err != nil {
					return err
				}
			} else {
				rows := make([][]string, 0, len(lines))
				for _, l := range lines {
					status := l.Status
					if i := strings.IndexByte(status, '\n'); i >= 0 {
						status = status[:i] + " (see 'ufi config --help')"
					}
					rows = append(rows, []string{l.Name, l.Value, status})
				}
				if err := printTable(g.app.Out, []string{"SETTING", "VALUE", "STATUS"}, rows); err != nil {
					return err
				}
			}
			if !ok {
				return errConfig
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "also run the key command and call the gateway once")
	return cmd
}

// fingerprint shows a parsed fingerprint with colons, or the raw value.
func fingerprint(fp []byte, getenv func(string) string) string {
	if fp == nil {
		return strings.TrimSpace(getenv(unifi.EnvCertSHA256))
	}
	h := hex.EncodeToString(fp)
	var b strings.Builder
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(h[i : i+2])
	}
	return b.String()
}

// gatewayCheck makes one read with the key already fetched, so a key
// command runs (and prompts) only once. It returns the Network version.
func gatewayCheck(ctx context.Context, cfg unifi.Config, g *globals) (string, error) {
	c, err := unifi.New(cfg, unifi.WithTimeout(g.timeout))
	if err != nil {
		return "", err
	}
	var info struct {
		ApplicationVersion string `json:"applicationVersion"`
	}
	if err := c.Get(ctx, "info", nil, &info); err != nil {
		return "", err
	}
	if info.ApplicationVersion == "" {
		return "", nil
	}
	return "(UniFi Network " + info.ApplicationVersion + ")", nil
}
