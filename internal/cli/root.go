// Package cli implements the ufi command tree.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

// Exit codes.
const (
	ExitOK    = 0
	ExitUsage = 1
	ExitAPI   = 2
)

// App holds the dependencies of the command tree.
type App struct {
	// NewClient builds an API client. It is called only by commands that
	// talk to the gateway, so --help works without any configuration and
	// the API key is never fetched for commands that don't need it.
	// getenv reads settings, with command-line overrides such as --host
	// already applied.
	NewClient func(ctx context.Context, getenv func(string) string, timeout time.Duration) (*unifi.Client, error)
	// Getenv looks up configuration variables ('ufi config' reads them).
	Getenv   func(string) string
	Out, Err io.Writer
}

// DefaultApp reads its configuration from the process environment.
func DefaultApp() *App {
	return EnvApp(os.Getenv, os.Stdout, os.Stderr)
}

// EnvApp reads its configuration through getenv. A key command's prompts
// go to errOut.
func EnvApp(getenv func(string) string, out, errOut io.Writer) *App {
	return &App{
		NewClient: func(ctx context.Context, getenv func(string) string, timeout time.Duration) (*unifi.Client, error) {
			cfg, src, err := unifi.Settings(getenv)
			if err != nil {
				return nil, err
			}
			src.Stderr = errOut
			if cfg.APIKey, err = src.Key(ctx); err != nil {
				return nil, err
			}
			return unifi.New(cfg, unifi.WithTimeout(timeout))
		},
		Getenv: getenv,
		Out:    out,
		Err:    errOut,
	}
}

// usageError marks an error as the caller's fault (exit code 1).
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func usagef(format string, args ...any) error {
	return usageError{fmt.Errorf(format, args...)}
}

// globals are the persistent flags plus per-run state.
type globals struct {
	app     *App
	json    bool
	site    string
	host    string
	timeout time.Duration
	started bool // set once flag and argument parsing succeeded
}

func (g *globals) client(ctx context.Context) (*unifi.Client, error) {
	return g.app.NewClient(ctx, g.getenv, g.timeout)
}

// getenv reads a setting: a command-line override (--host) first, then
// the environment.
func (g *globals) getenv(name string) string {
	if name == unifi.EnvHost && g.host != "" {
		return g.host
	}
	if g.app.Getenv == nil {
		return ""
	}
	return g.app.Getenv(name)
}

// siteID resolves --site, or the only site. A site that cannot be chosen
// is a usage error: the fix is to pass (a different) --site.
func (g *globals) siteID(ctx context.Context, c *unifi.Client) (string, error) {
	s, err := g.resolveSite(ctx, c)
	return s.ID, err
}

func (g *globals) resolveSite(ctx context.Context, c *unifi.Client) (unifi.Site, error) {
	s, err := c.ResolveSite(ctx, g.site)
	if errors.Is(err, unifi.ErrSiteSelection) {
		return unifi.Site{}, usageError{err}
	}
	return s, err
}

const rootLong = `ufi is a read-only explorer for a UniFi console (Dream Machine) through the
official UniFi Network Integration API (v1). It can never change anything:
every request goes through a transport that only allows GET and HEAD.

Configuration comes from the environment:

  UNIFI_HOST         console URL, e.g. https://192.168.1.1 (or --host)
  UNIFI_CERT_SHA256  pin: SHA-256 fingerprint of the console's certificate,
                     for its self-signed default
  UNIFI_CA_FILE      or: PEM file of a private CA that signed it
                     (with neither, the system's CAs must trust it)

and the API key (UniFi Network > Settings > Control Plane > Integrations)
from exactly one of:

  UNIFI_API_KEY          the key itself
  UNIFI_API_KEY_FILE     a file that holds the key
  UNIFI_API_KEY_COMMAND  a command that prints the key
  the systemd credential "unifi-api-key", when none of these is set

'ufi config' shows what is in use; 'ufi config --help' has the details.

Get the fingerprint of a self-signed console with:

  openssl s_client -connect <gateway-ip>:443 </dev/null 2>/dev/null \
    | openssl x509 -noout -fingerprint -sha256

Output is a table by default, sorted by name. --json prints the API's
objects unchanged and in the API's order.
Site-scoped commands use --site (id, name or internal reference), or the only
site when there is exactly one.

Exit codes: 0 ok, 1 usage error, 2 API, auth, TLS or configuration error.`

const rootExample = `  # Once: the gateway, its certificate, and where the key comes from
  # (any password manager or secrets agent)
  export UNIFI_HOST=https://192.168.1.1
  export UNIFI_CERT_SHA256=<fingerprint>
  export UNIFI_API_KEY_COMMAND='pass show unifi/api-key'
  ufi config --check

  ufi sites
  ufi clients --json
  ufi networks
  ufi network-usage                 # zone, SSIDs and policies per VLAN
  ufi resources                     # everything ufi can read
  ufi list firewall-policies
  ufi show devices <device-id>
  ufi get sites/{siteId}/wans`

// NewRootCmd builds the command tree.
func NewRootCmd(app *App) *cobra.Command {
	root, _ := newRoot(app)
	return root
}

const integrationGroup = "integration"

func newRoot(app *App) (*cobra.Command, *globals) {
	g := &globals{app: app}
	root := &cobra.Command{
		Use:           "ufi",
		Short:         "Read-only explorer for a UniFi network",
		Long:          rootLong,
		Example:       rootExample,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(*cobra.Command, []string) error {
			if g.host != "" {
				if _, err := unifi.ParseHost(g.host); err != nil {
					return usageError{fmt.Errorf("--host: %w", err)}
				}
			}
			g.started = true
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	root.SetOut(app.Out)
	root.SetErr(app.Err)
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	root.CompletionOptions.HiddenDefaultCmd = true

	pf := root.PersistentFlags()
	pf.BoolVar(&g.json, "json", false, "print JSON instead of a table")
	pf.StringVar(&g.site, "site", "", "site id, name or internal reference (default: the only site)")
	pf.StringVar(&g.host, "host", "", "console URL, e.g. https://192.168.1.1 (overrides "+unifi.EnvHost+")")
	pf.DurationVar(&g.timeout, "timeout", 30*time.Second, "per-request timeout")

	root.AddCommand(
		sitesCmd(g),
		devicesCmd(g),
		clientsCmd(g),
		networksCmd(g),
		wifiCmd(g),
		networkUsageCmd(g),
		resourcesCmd(g),
		listCmd(g),
		showCmd(g),
		getCmd(g),
		configCmd(g),
	)
	for _, c := range root.Commands() {
		c.GroupID = integrationGroup
	}
	root.AddGroup(
		&cobra.Group{ID: integrationGroup, Title: "Integration API commands:"},
		&cobra.Group{ID: internalGroup, Title: "Internal API commands (undocumented, may change with any Network release):"},
	)
	root.SetHelpCommandGroupID(integrationGroup)
	root.AddCommand(
		trafficCmd(g),
		portsCmd(g),
		healthCmd(g),
		internalGetCmd(g),
	)
	return root, g
}

// Execute runs the command line and returns the process exit code.
func Execute(ctx context.Context, app *App, args []string) int {
	root, g := newRoot(app)
	if args == nil {
		args = []string{} // cobra would otherwise read os.Args
	}
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return ExitOK
	}
	_, _ = fmt.Fprintln(app.Err, "ufi: "+err.Error())
	return exitCode(err, g.started)
}

func exitCode(err error, started bool) int {
	var u usageError
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &u), !started:
		return ExitUsage
	default:
		return ExitAPI
	}
}
