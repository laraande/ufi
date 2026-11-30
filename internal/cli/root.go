// Package cli implements the ufi command tree.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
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
	NewClient func(ctx context.Context, getenv func(string) string, timeout time.Duration, opts ...unifi.Option) (*unifi.Client, error)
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
		NewClient: func(ctx context.Context, getenv func(string) string, timeout time.Duration, opts ...unifi.Option) (*unifi.Client, error) {
			cfg, src, err := unifi.Settings(getenv)
			if err != nil {
				return nil, err
			}
			src.Stderr = errOut
			if cfg.APIKey, err = src.Key(ctx); err != nil {
				return nil, err
			}
			return unifi.New(cfg, append([]unifi.Option{unifi.WithTimeout(timeout)}, opts...)...)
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
	app         *App
	json        bool
	site        string
	host        string
	debug       bool
	showVersion bool
	timeout     time.Duration
	started     bool // set once flag and argument parsing succeeded
}

func (g *globals) client(ctx context.Context) (*unifi.Client, error) {
	c, err := g.app.NewClient(ctx, g.getenv, g.timeout, g.clientOptions()...)
	if err == nil && g.debugOn() {
		g.logConsoleVersion(ctx, c)
	}
	return c, err
}

// clientOptions are the options every client in this run gets.
func (g *globals) clientOptions() []unifi.Option {
	opts := []unifi.Option{unifi.WithTimeout(g.timeout)}
	if g.debugOn() {
		opts = append(opts, unifi.WithDebug(g.app.Err))
	}
	return opts
}

// logConsoleVersion is --debug's one extra request: the console's version,
// next to what ufi was built for and tested with.
func (g *globals) logConsoleVersion(ctx context.Context, c *unifi.Client) {
	var info struct {
		ApplicationVersion string `json:"applicationVersion"`
	}
	if err := c.Get(ctx, "info", nil, &info); err != nil {
		_, _ = fmt.Fprintf(g.app.Err, "ufi: debug: console version unavailable: %v\n", err)
		return
	}
	console := sanitize(strings.TrimSpace(info.ApplicationVersion)) // from the network
	if console == "" {
		_, _ = fmt.Fprintf(g.app.Err, "ufi: debug: console version unknown (ufi built for %s, tested with %s)\n",
			unifi.APIVersion, strings.Join(unifi.TestedWith, ", "))
		return
	}
	_, _ = fmt.Fprintf(g.app.Err, "ufi: debug: console runs UniFi Network %s (ufi built for %s, tested with %s)\n",
		console, unifi.APIVersion, strings.Join(unifi.TestedWith, ", "))
	if note, _ := unifi.ConsoleVersionNote(console); note != "" {
		_, _ = fmt.Fprintf(g.app.Err, "ufi: debug: %s\n", note)
	}
}

// debugOn reports whether --debug or UFI_DEBUG asks for request logging.
func (g *globals) debugOn() bool {
	if g.debug {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(g.getenv(EnvDebug))) {
	case "", "0", "false", "no", "off":
		return false
	}
	return true
}

// EnvDebug turns on --debug when set to anything but "", 0, false, no or off.
const EnvDebug = "UFI_DEBUG"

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

  UFI_HOST         console URL, e.g. https://192.168.1.1 (or --host)
  UFI_CERT_SHA256  pin: SHA-256 fingerprint of the console's certificate,
                   for its self-signed default
  UFI_CA_FILE      or: PEM file of a private CA that signed it
                   (with neither, the system's CAs must trust it)

and the API key (UniFi Network > Settings > Control Plane > Integrations)
from exactly one of:

  UFI_API_KEY          the key itself
  UFI_API_KEY_FILE     a file that holds the key
  UFI_API_KEY_COMMAND  a command that prints the key
  the systemd credential "ufi-api-key", when none of these is set

'ufi config' shows what is in use; 'ufi config --help' has the details.

Get the fingerprint of a self-signed console with:

  openssl s_client -connect <gateway-ip>:443 </dev/null 2>/dev/null \
    | openssl x509 -noout -fingerprint -sha256

Output is a table by default. --json prints JSON instead: the API's objects
unchanged and in the API's order for data commands, and a shape of ufi's
own, described in their help, for network-usage, ports, config and version.
show, get and internal-get always print JSON.
Site-scoped commands use --site (id, name or internal reference), or the only
site when there is exactly one.

Exit codes: 0 ok, 1 usage error, 2 API, auth, TLS or configuration error.`

const rootExample = `  # Once: the gateway, its certificate, and where the key comes from
  # (any password manager or secrets agent)
  export UFI_HOST=https://192.168.1.1
  export UFI_CERT_SHA256=<fingerprint>
  export UFI_API_KEY_COMMAND='pass show unifi/api-key'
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

const (
	integrationGroup = "integration"
	setupGroup       = "setup"
)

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
			if g.showVersion {
				if err := printVersion(g); err != nil {
					return err
				}
				return errVersionShown
			}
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
	pf.BoolVar(&g.debug, "debug", false, "log each request and the console's version to stderr (or set "+EnvDebug+"=1); never logs the API key")

	// A flag of our own rather than cobra's root.Version, so --json applies.
	pf.BoolVarP(&g.showVersion, "version", "v", false, "print ufi's version and exit (as JSON with --json)")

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
	)
	for _, c := range root.Commands() {
		c.GroupID = integrationGroup
	}
	cfgCmd, verCmd := configCmd(g), versionCmd(g)
	cfgCmd.GroupID, verCmd.GroupID = setupGroup, setupGroup
	root.AddCommand(cfgCmd, verCmd)
	root.AddGroup(
		&cobra.Group{ID: setupGroup, Title: "Setup commands:"},
		&cobra.Group{ID: integrationGroup, Title: "Integration API commands:"},
		&cobra.Group{ID: internalGroup, Title: "Internal API commands (undocumented, may change with any Network release):"},
	)
	root.SetHelpCommandGroupID(setupGroup)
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
	// Everything ufi writes to stderr (errors, warnings, --debug) can carry
	// text from the console, such as an error body, so strip terminal
	// controls from all of it in one place.
	a := *app
	a.Err = &stderrSanitizer{w: app.Err}
	app = &a
	root, g := newRoot(app)
	if args == nil {
		args = []string{} // cobra would otherwise read os.Args
	}
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil || errors.Is(err, errVersionShown) {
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
