package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// Argument checks with messages that say what the command expects, instead
// of cobra's "accepts between 2 and 3 arg(s), received 1" or "unknown
// command" for a stray argument. Execute adds the --help hint.

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usagef("%s takes no arguments; got %q", cmdName(cmd), strings.Join(args, " "))
	}
	return nil
}

// argsBetween allows min to max arguments, as named in the command's Use
// line (e.g. "show <resource> <id> [sub]").
func argsBetween(minN, maxN int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) >= minN && len(args) <= maxN {
			return nil
		}
		want := "no arguments"
		if _, rest, ok := strings.Cut(cmd.Use, " "); ok {
			want = rest
		}
		got := "none"
		if len(args) > 0 {
			got = strings.Join(quoteAll(args), " ")
		}
		return usagef("%s takes %s; got %s", cmdName(cmd), want, got)
	}
}

// cmdName is the command path without the leading "ufi", which the error
// prefix already says.
func cmdName(cmd *cobra.Command) string {
	return strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name()+" ")
}

func quoteAll(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = `"` + a + `"`
	}
	return out
}
