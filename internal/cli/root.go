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
	ExitOK          = 0
	ExitUsage       = 1
	ExitAPI         = 2
	ExitInterrupted = 130 // Ctrl-C, as shells report SIGINT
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

// reportedError means the command has already told the user what went
// wrong; only its exit code is left.
type reportedError struct{ code int }

func (e reportedError) Error() string { return fmt.Sprintf("failed (exit %d)", e.code) }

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
	if err := g.hostOverrideError(); err != nil {
		return nil, err
	}
	c, err := g.app.NewClient(ctx, g.getenv, g.timeout, g.clientOptions()...)
	if err == nil && g.debugOn() {
		g.logConsoleVersion(ctx, c)
	}
	return c, err
}

// hostOverrideError refuses --host without a pin or CA file. With only the
// system's CAs, any host with a publicly trusted certificate would pass
// verification and receive the API key, for example if an agent were
// talked into passing --host. It is checked where a client is built, so
// commands that send nothing (config without --check, completion) work.
func (g *globals) hostOverrideError() error {
	if g.host == "" || strings.TrimSpace(g.getenv(unifi.EnvCertSHA256)) != "" || strings.TrimSpace(g.getenv(unifi.EnvCAFile)) != "" {
		return nil
	}
	return usagef("--host needs %s or %s: without a pin or a private CA, any host with a public certificate would receive the API key; set %s instead",
		unifi.EnvCertSHA256, unifi.EnvCAFile, unifi.EnvHost)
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
official UniFi Network Integration API (v1), plus traffic and port
statistics from the network app's undocumented internal API. It can never
change anything: every request goes through a transport that only allows
GET and HEAD.

Configuration comes from the environment:

  UFI_HOST         console URL, e.g. https://192.168.1.1 (--host overrides
                   it, and needs UFI_CERT_SHA256 or UFI_CA_FILE)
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

Output is a table by default. --json prints the API's objects unchanged
(in API order) for data commands (sites, devices, clients, networks, wifi,
list, traffic, health); a shape of ufi's own, described in each command's
help, for network-usage, ports, resources, config and version; and show,
api and internal-api always print JSON.
Site-scoped commands use --site (id, name or internal reference), or the only
site when there is exactly one.

Exit codes: 0 ok, 1 usage error, 2 API, auth, TLS, network, configuration or
local file error, 130 interrupted (Ctrl-C).`

const rootExample = `  # Once: the gateway, its certificate, and where the key comes from
  # (any password manager or secrets agent)
  export UFI_HOST=https://192.168.1.1
  export UFI_CERT_SHA256=<fingerprint>
  export UFI_API_KEY_COMMAND='pass show unifi/api-key'
  ufi config --check

  ufi skill install                 # let Claude Code use ufi
  ufi sites
  ufi clients --json
  ufi networks
  ufi network-usage                 # zone, SSIDs and policies per VLAN
  ufi resources                     # everything ufi can read
  ufi list firewall-policies
  ufi show devices <device-id>
  ufi api sites/{siteId}/wans`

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
					return usagef("--host is invalid: %s", strings.TrimPrefix(err.Error(), unifi.ErrBadHost.Error()+": "))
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

	pf := root.PersistentFlags()
	pf.BoolVar(&g.json, "json", false, "print JSON instead of a table")
	pf.StringVar(&g.site, "site", "", "site id, name or internal reference (default: the only site)")
	pf.StringVar(&g.host, "host", "", "console URL, e.g. https://192.168.1.1 (overrides "+unifi.EnvHost+")")
	pf.DurationVar(&g.timeout, "timeout", 30*time.Second, "per-request timeout")
	pf.BoolVar(&g.debug, "debug", false, "log each request and the console's version to stderr (or set "+EnvDebug+"=1); never logs the API key")

	// A flag of our own rather than cobra's root.Version, so --json applies.
	root.Flags().BoolVarP(&g.showVersion, "version", "v", false, "print ufi's version and exit (as JSON with --json)")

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
		apiCmd(g),
	)
	for _, c := range root.Commands() {
		c.GroupID = integrationGroup
	}
	cfgCmd, verCmd, sklCmd := configCmd(g), versionCmd(g), skillCmd(g)
	cfgCmd.GroupID, verCmd.GroupID, sklCmd.GroupID = setupGroup, setupGroup, setupGroup
	root.AddCommand(cfgCmd, verCmd, sklCmd)
	root.AddGroup(
		&cobra.Group{ID: setupGroup, Title: "Setup commands:"},
		&cobra.Group{ID: integrationGroup, Title: "Integration API commands:"},
		&cobra.Group{ID: internalGroup, Title: "Internal API commands (undocumented, may change with any Network release):"},
	)
	root.SetHelpCommand(helpCmd())
	root.SetHelpCommandGroupID(setupGroup)
	root.SetCompletionCommandGroupID(setupGroup)
	root.InitDefaultCompletionCmd() // now, so it shows in --help and docs/cli
	tidyCompletion(root)
	root.AddCommand(
		trafficCmd(g),
		portsCmd(g),
		healthCmd(g),
		internalAPICmd(g),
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
	cmd, err := root.ExecuteContextC(ctx)
	if err == nil || errors.Is(err, errVersionShown) {
		return ExitOK
	}
	if ctx.Err() != nil {
		_, _ = fmt.Fprintln(app.Err, "ufi: interrupted")
		return ExitInterrupted
	}
	if r := (reportedError{}); errors.As(err, &r) {
		return r.code
	}
	msg, code := err.Error(), exitCode(err, g.started)
	switch {
	case code == ExitUsage && cmd != nil && cmd.Name() != "help": // help errors name 'ufi --help' themselves
		msg = strings.TrimRight(msg, "\n") + "\nRun '" + cmd.CommandPath() + " --help' for usage."
	case isSetupError(err) && (cmd == nil || cmd.Name() != "config"):
		msg += "\nRun 'ufi config' to check your setup."
	}
	_, _ = fmt.Fprintln(app.Err, "ufi: "+msg)
	return code
}

// isSetupError reports whether err is about ufi's settings, where
// 'ufi config' shows what is wrong.
func isSetupError(err error) bool {
	for _, target := range []error{
		unifi.ErrMissingHost, unifi.ErrBadHost, unifi.ErrMissingFingerprint, unifi.ErrBadFingerprint,
		unifi.ErrBadCAFile, unifi.ErrTLSConflict, unifi.ErrMissingKey, unifi.ErrKeyConflict, unifi.ErrKeySource,
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// tidyCompletion limits shell completion to the supported platforms (bash,
// zsh, fish; Windows is not supported, so no powershell) and makes wrong
// arguments usage errors like everywhere else.
func tidyCompletion(root *cobra.Command) {
	for _, c := range root.Commands() {
		if c.Name() != "completion" {
			continue
		}
		for _, sub := range c.Commands() {
			if sub.Name() == "powershell" {
				c.RemoveCommand(sub)
				continue
			}
			sub.Args = noArgs
		}
		c.Args = func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usagef("unknown shell %q; use bash, zsh or fish", args[0])
			}
			return nil
		}
		c.DisableFlagsInUseLine = true
		c.RunE = func(*cobra.Command, []string) error {
			return usagef("completion needs a shell: bash, zsh or fish")
		}
	}
}

// helpCmd replaces cobra's help command, which prints the full usage and
// exits 0 for an unknown topic.
func helpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Help about any command",
		Long:  "Show the help for any command, e.g. 'ufi help config'.",
		// Complete command names, as cobra's own help command does.
		ValidArgsFunction: func(c *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			cmd, _, err := c.Root().Find(args)
			if err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			var names []string
			for _, sub := range cmd.Commands() {
				if sub.IsAvailableCommand() && strings.HasPrefix(sub.Name(), toComplete) {
					names = append(names, sub.Name()+"\t"+sub.Short)
				}
			}
			return names, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(c *cobra.Command, args []string) error {
			cmd, _, err := c.Root().Find(args)
			if err != nil || (cmd == c.Root() && len(args) > 0) {
				return usagef("unknown help topic %q; run 'ufi --help' for the list of commands", strings.Join(args, " "))
			}
			// Like 'ufi <cmd> --help' (extra words after the command are
			// ignored, as cobra does); set up the flags cobra adds only to
			// the command it runs.
			cmd.InitDefaultHelpFlag()
			return cmd.Help()
		},
	}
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
