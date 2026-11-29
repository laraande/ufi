package cli_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

var skillCommand = regexp.MustCompile("`(ufi [^`]+)`")

// TestSkillMatchesCommands keeps skills/ufi/SKILL.md honest: every
// `ufi ...` it mentions must name a real command, resource and flags.
func TestSkillMatchesCommands(t *testing.T) {
	t.Parallel()
	path := filepath.Join(unifitest.RepoRoot(t), "skills", "ufi", "SKILL.md")
	b, err := os.ReadFile(path) //nolint:gosec // fixed path in the repo
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	if !strings.HasPrefix(doc, "---\nname: ufi\n") || !strings.Contains(doc, "\nallowed-tools: Bash(ufi *)\n") {
		t.Error("SKILL.md frontmatter must declare name: ufi and allowed-tools: Bash(ufi *)")
	}

	root := cli.NewRootCmd(cli.DefaultApp())
	matches := skillCommand.FindAllStringSubmatch(doc, -1)
	if len(matches) < 10 {
		t.Fatalf("found only %d ufi commands in SKILL.md", len(matches))
	}
	for _, m := range matches {
		args := strings.Fields(m[1])[1:]
		if len(args) == 0 || strings.HasPrefix(args[0], "<") {
			continue // e.g. `ufi <command> --help`
		}
		cmd, rest, err := root.Find(args)
		if err != nil || cmd == root {
			t.Errorf("%q: no such command", m[1])
			continue
		}
		if name := cmd.Name(); (name == "list" || name == "show") && len(rest) > 0 && !strings.HasPrefix(rest[0], "<") {
			if _, err := unifi.LookupResource(rest[0]); err != nil {
				t.Errorf("%q: %v", m[1], err)
			}
		}
		for _, a := range rest {
			if !strings.HasPrefix(a, "--") {
				continue
			}
			flag, _, _ := strings.Cut(strings.TrimPrefix(a, "--"), "=")
			if cmd.Flags().Lookup(flag) == nil && cmd.InheritedFlags().Lookup(flag) == nil {
				t.Errorf("%q: %s has no flag --%s", m[1], cmd.Name(), flag)
			}
		}
	}
}
