package cli

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/version"
)

func versionCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show ufi's version and the UniFi Network versions it supports",
		Long: `Show ufi's version (git tag or pseudo-version, commit, Go version) and the
UniFi Network versions it was built for and tested with. Works offline and
never reads the API key; 'ufi --version' prints the same text.

--json prints {version, revision, modified, go, api: {builtFor, testedWith}}.
Every field is always present; revision is "" when the build has no git
information (e.g. go install).

To see the version your console runs, use 'ufi config --check' or any
command with --debug.`,
		Example: `  ufi version
  ufi --version
  ufi version --json`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error { return printVersion(g) },
	}
}

// errVersionShown stops a run after --version printed the version.
var errVersionShown = errors.New("version shown")

// printVersion is shared by 'ufi version' and --version, so both honor --json.
func printVersion(g *globals) error {
	info := version.Get()
	if g.json {
		return printJSON(g.app.Out, info)
	}
	_, err := g.app.Out.Write([]byte(info.String() + "\n"))
	return err
}
