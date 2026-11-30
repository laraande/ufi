package cli

import (
	"context"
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
		Long: `Show the gateway host, how its certificate is checked and where the API
key comes from. The key itself is never printed.

The certificate is checked one of three ways:

  UNIFI_CERT_SHA256  pin: trust exactly the certificate with this SHA-256
                     fingerprint (for the console's self-signed default)
  UNIFI_CA_FILE      trust certificates signed by the CAs in this PEM file
  neither            standard verification against the system's CAs (for a
                     certificate from a public CA, e.g. Let's Encrypt;
                     UNIFI_HOST must then be the name on the certificate)

Setting both UNIFI_CERT_SHA256 and UNIFI_CA_FILE is an error, and so is an
IP address in UNIFI_HOST with neither (a public CA can't vouch for it).
ufi never skips verification.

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
			getenv := g.getenv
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
			hostValue := strings.TrimSpace(getenv(unifi.EnvHost))
			if g.host != "" {
				hostValue += " (--host)"
			}
			add("HOST", hostValue, err)
			cfg := unifi.Config{Host: host}
			err = unifi.TLSFrom(getenv, &cfg)
			add("CERTIFICATE", tlsValue(cfg, err, getenv), err)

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
					cfg.APIKey = key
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
