package cli

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/skills"
)

const skillName = "ufi"

// agentSkillDirs are the personal skills directories ufi knows, by
// --agent name. Claude Code is the default; "agents" is the emerging
// vendor-neutral location for Agent Skills (agentskills.io).
var agentSkillDirs = []struct {
	Name, Label, EnvVar, Default string
}{
	{"claude", "Claude Code", "CLAUDE_CONFIG_DIR", ".claude"},
	{"codex", "Codex", "CODEX_HOME", ".codex"},
	{"agents", "agents (vendor-neutral)", "", ".agents"},
}

// skillTarget is where one install or uninstall acts.
type skillTarget struct{ Label, Dir string }

// skillTargets resolves --agent (a comma list, or "all") and --dir.
func skillTargets(agents, dir string, dirSet, agentSet bool, getenv func(string) string) ([]skillTarget, error) {
	if dirSet && agentSet {
		return nil, usagef("use --agent or --dir, not both")
	}
	if dirSet {
		d, err := skillDir(dir, getenv)
		return []skillTarget{{"the agent", d}}, err
	}
	var names []string
	for _, n := range strings.Split(agents, ",") {
		if n = strings.TrimSpace(strings.ToLower(n)); n == "all" {
			names = nil
			for _, a := range agentSkillDirs {
				names = append(names, a.Name)
			}
			break
		} else if n != "" {
			names = append(names, n)
		}
	}
	var out []skillTarget
	for _, n := range names {
		d, label, err := agentDir(n, getenv)
		if err != nil {
			return nil, err
		}
		out = append(out, skillTarget{label, d})
	}
	return out, nil
}

// agentDir is <skills dir>/ufi for a known agent.
func agentDir(name string, getenv func(string) string) (dir, label string, err error) {
	for _, a := range agentSkillDirs {
		if a.Name != name {
			continue
		}
		base := ""
		if a.EnvVar != "" {
			base = getenv(a.EnvVar)
		}
		if base == "" {
			home := getenv("HOME")
			if home == "" {
				return "", "", fmt.Errorf("cannot find your home directory (HOME is not set); use --dir")
			}
			base = filepath.Join(home, a.Default)
		}
		d, err := skillDir(filepath.Join(base, "skills"), getenv)
		return d, a.Label, err
	}
	known := make([]string, 0, len(agentSkillDirs))
	for _, a := range agentSkillDirs {
		known = append(known, a.Name)
	}
	return "", "", usagef("unknown agent %q; use %s or all (or --dir)", name, strings.Join(known, ", "))
}

func skillCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Print or install the agent skill for this version of ufi",
		Long: `Print the agent skill that teaches Claude Code, Codex or another agent that
reads the Agent Skills format (agentskills.io) how to use ufi. It is built
into this binary, so it always matches the commands of the installed ufi.

'ufi skill install' writes it where the agent finds personal skills; run it
again after upgrading ufi, and 'ufi skill uninstall' before uninstalling
ufi. --agent picks the agent (default claude):

  claude   $CLAUDE_CONFIG_DIR/skills or ~/.claude/skills
  codex    $CODEX_HOME/skills or ~/.codex/skills
  agents   ~/.agents/skills (vendor-neutral, read by several agents)
  all      all of the above

or --dir names any other skills directory.

In Claude Code the skill pre-approves 'ufi ...' commands (allowed-tools:
Bash(ufi *)), so Claude can run ufi without asking. Other agents may ignore
that line and use their own approval and sandbox settings. ufi never
changes your network and only sends the API key to your configured console;
its only local writes are this skill file, and install and uninstall only
ever replace or remove ufi's own skill (a SKILL.md with "name: ufi").`,
		Example: `  ufi skill                         # print it
  ufi skill install                 # for Claude Code
  ufi skill install --agent codex
  ufi skill install --agent all --dry-run
  ufi skill install --dir ~/.config/other-agent/skills
  ufi skill uninstall --agent all`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := g.app.Out.Write(skills.UFI)
			return err
		},
	}
	var dir, agents string
	var force, dryRun bool
	targets := func(c *cobra.Command) ([]skillTarget, error) {
		return skillTargets(agents, dir, c.Flags().Changed("dir"), c.Flags().Changed("agent"), g.getenv)
	}
	install := &cobra.Command{
		Use:   "install",
		Short: "Install the skill for Claude Code, Codex, other agents (--agent, --dir)",
		Long: `Write the skill to <skills dir>/ufi/SKILL.md for each agent chosen with
--agent (default claude; codex, agents, all; see 'ufi skill --help'), or
for --dir. An older copy of the ufi skill is replaced. A symlink (as 'make
skill' creates for development) is refused unless --force is given, and
anything that isn't the ufi skill is never replaced. A leading ~/ in --dir
is expanded. --dry-run runs the same checks and shows what would change
(and what would be refused, with the same exit code) without writing
anything.`,
		Example: `  ufi skill install --dry-run      # show what would change
  ufi skill install
  ufi skill install --agent codex
  ufi skill install --agent claude,agents
  ufi skill install --dir ~/.config/other-agent/skills`,
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			ts, err := targets(c)
			if err != nil {
				return err
			}
			var out strings.Builder
			changed := false
			var firstErr error
			for _, t := range ts {
				msg, err := installSkill(t.Dir, force, dryRun)
				if err != nil {
					firstErr = cmp.Or(firstErr, err)
					fmt.Fprintf(g.app.Err, "ufi: %s: %s: %v\n", t.Label, pick(dryRun, "would not install", "not installed"), err)
					continue
				}
				fmt.Fprintf(&out, "%s %s\n", msg, filepath.Join(t.Dir, "SKILL.md"))
				if msg != "Already up to date:" && !dryRun {
					changed = true
				}
			}
			if changed {
				out.WriteString("ufi only reads your network and never changes it. In Claude Code the skill lets\n" +
					"Claude run 'ufi ...' without asking; other agents use their own approval settings.\n" +
					"Start a new agent session to load it.\n")
			}
			if dryRun {
				out.WriteString("Dry run: nothing was changed.\n")
			}
			if _, err := io.WriteString(g.app.Out, out.String()); err != nil {
				return err
			}
			return reported(firstErr)
		},
	}
	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the installed skill (--agent, --dir)",
		Long: `Remove <skills dir>/ufi/SKILL.md and the ufi skill directory for each agent
chosen with --agent (default claude; codex, agents, all), or for --dir.
Other files in that directory are kept; nothing is removed if SKILL.md
isn't the ufi skill, or if it is a symlink (from 'make skill') and --force
isn't given. --dry-run shows what would be removed without removing it.`,
		Example: `  ufi skill uninstall --agent all --dry-run
  ufi skill uninstall --agent all
  ufi skill uninstall --dir ~/.config/other-agent/skills`,
		Args: noArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			ts, err := targets(c)
			if err != nil {
				return err
			}
			var firstErr error
			for _, t := range ts {
				msg, err := uninstallSkill(t.Dir, force, dryRun)
				if err != nil {
					firstErr = cmp.Or(firstErr, err)
					fmt.Fprintf(g.app.Err, "ufi: %s: %s: %v\n", t.Label, pick(dryRun, "would not remove", "not removed"), err)
					continue
				}
				if _, err := fmt.Fprintln(g.app.Out, msg); err != nil {
					return err
				}
			}
			if dryRun {
				if _, err := fmt.Fprintln(g.app.Out, "Dry run: nothing was changed."); err != nil {
					return err
				}
			}
			return reported(firstErr)
		},
	}
	for _, c := range []*cobra.Command{install, uninstall} {
		c.Flags().StringVar(&agents, "agent", "claude", "agents to install for: claude, codex, agents, all (comma-separated)")
		c.Flags().StringVar(&dir, "dir", "", "any other skills directory (instead of --agent)")
		c.Flags().BoolVar(&force, "force", false, "replace or remove a symlink at the target")
		c.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would change, and change nothing")
	}
	cmd.AddCommand(install, uninstall)
	return alwaysJSONFree(cmd)
}

// reported turns an error the skill commands already printed into its
// exit code only, so it isn't printed a second time.
func reported(err error) error {
	if err == nil {
		return nil
	}
	return reportedError{exitCode(err, true)}
}

// pick returns a if cond, else b.
func pick(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// alwaysJSONFree hides global flags that mean nothing for the skill
// commands (they never contact the console and never print JSON).
func alwaysJSONFree(cmd *cobra.Command) *cobra.Command {
	for _, c := range append([]*cobra.Command{cmd}, cmd.Commands()...) {
		c.Flags().Bool("json", false, "no effect")
		c.Flags().Bool("debug", false, "no effect")
		c.Flags().String("host", "", "no effect")
		c.Flags().String("site", "", "no effect")
		c.Flags().String("timeout", "", "no effect")
		for _, f := range []string{"json", "debug", "host", "site", "timeout"} {
			_ = c.Flags().MarkHidden(f)
		}
	}
	return cmd
}

// skillDir is <dir>/ufi as an absolute path. A leading "~/" that the
// shell didn't expand (--dir=~/x) is expanded here.
func skillDir(dir string, getenv func(string) string) (string, error) {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home := getenv("HOME")
		if home == "" {
			return "", errors.New("cannot expand ~: HOME is not set")
		}
		dir = filepath.Join(home, strings.TrimPrefix(dir, "~"))
	}
	abs, err := filepath.Abs(filepath.Join(dir, skillName))
	if err != nil {
		return "", err
	}
	return abs, nil
}

// isOurSkill reports whether file (following symlinks) is a SKILL.md for
// the ufi skill. ufi only ever replaces or deletes files it can identify as
// its own, so install and uninstall can't be used to remove anything else,
// even by an agent with the skill's pre-approval.
func isOurSkill(file string) bool {
	b, err := os.ReadFile(file) //nolint:gosec // a SKILL.md path built by skillDir
	if err != nil || !bytes.HasPrefix(b, []byte("---\n")) {
		return false
	}
	front, _, ok := strings.Cut(string(b[4:]), "\n---")
	if !ok {
		return false
	}
	for _, line := range strings.Split(front, "\n") {
		if strings.TrimSpace(line) == "name: "+skillName {
			return true
		}
	}
	return false
}

// checkTarget decides what may be done with target (<dir>/ufi) before
// anything is changed. It returns whether target is a symlink to replace.
func checkTarget(target string, force bool) (replaceLink bool, err error) {
	fi, err := os.Lstat(target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case fi.Mode()&fs.ModeSymlink != 0:
		if !force {
			return false, usagef("%s is a symlink%s, e.g. from 'make skill'; use --force to replace it", target, linkTarget(target))
		}
		if !isOurSkill(filepath.Join(target, "SKILL.md")) {
			return false, usagef("%s is a symlink to something that isn't the ufi skill; not touching it", target)
		}
		return true, nil
	case !fi.IsDir():
		return false, usagef("%s exists and is not a directory; not touching it", target)
	}
	file := filepath.Join(target, "SKILL.md")
	ffi, err := os.Lstat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case ffi.Mode()&fs.ModeSymlink != 0 && !force:
		return false, usagef("%s is a symlink%s; use --force to replace it", file, linkTarget(file))
	case !isOurSkill(file):
		return false, usagef("%s is not the ufi skill; not touching it", file)
	}
	return false, nil
}

// installSkill writes SKILL.md into target, replacing an older copy of the
// ufi skill atomically. Anything that isn't ufi's own skill is refused
// before any change.
// With dryRun it only reports what it would do.
func installSkill(target string, force, dryRun bool) (string, error) {
	replaceLink, err := checkTarget(target, force)
	if err != nil {
		return "", err
	}
	file := filepath.Join(target, "SKILL.md")
	if !replaceLink {
		if fi, err := os.Lstat(file); err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o444 == 0o444 {
			if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, skills.UFI) { //nolint:gosec // path from skillDir
				return "Already up to date:", nil
			}
		}
	}
	existed := fileExists(file)
	if dryRun {
		switch {
		case replaceLink:
			return "Would replace the symlink " + target + " with a directory and install", nil
		case existed:
			return "Would update", nil
		}
		return "Would install", nil
	}
	if replaceLink {
		if err := os.Remove(target); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(target, 0o755); err != nil { //nolint:gosec // a skills directory the agent must read
		return "", err
	}
	tmp, err := os.CreateTemp(target, ".SKILL.md-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(skills.UFI); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Chmod(0o644); err != nil { //nolint:gosec // readable, like any skill file
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	// Rename replaces a SKILL.md symlink itself (allowed with --force), never
	// the file it points to.
	if err := os.Rename(tmp.Name(), file); err != nil {
		return "", err
	}
	if existed {
		return "Updated", nil
	}
	return "Installed", nil
}

// uninstallSkill removes the ufi skill: its SKILL.md and the directory,
// only if the directory holds nothing else. Everything is checked first.
// With dryRun it only reports what it would do.
func uninstallSkill(target string, force, dryRun bool) (string, error) {
	if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
		return "Not installed: " + target, nil
	}
	replaceLink, err := checkTarget(target, force)
	if err != nil {
		return "", err
	}
	if replaceLink {
		if dryRun {
			return "Would remove the symlink " + target, nil
		}
		if err := os.Remove(target); err != nil {
			return "", err
		}
		return "Removed the symlink " + target, nil
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return "", err
	}
	var others []string
	for _, e := range entries {
		if e.Name() != "SKILL.md" {
			others = append(others, e.Name())
		}
	}
	if dryRun {
		if len(others) > 0 {
			return fmt.Sprintf("Would remove %s; would keep %s (it also holds %s)", filepath.Join(target, "SKILL.md"), target, strings.Join(others, ", ")), nil
		}
		return "Would remove " + target, nil
	}
	if err := os.Remove(filepath.Join(target, "SKILL.md")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if len(others) > 0 {
		return fmt.Sprintf("Removed %s; kept %s (it also holds %s)", filepath.Join(target, "SKILL.md"), target, strings.Join(others, ", ")), nil
	}
	if err := os.Remove(target); err != nil {
		return "", err
	}
	return "Removed " + target, nil
}

// skillRow is one SKILL row of 'ufi config'.
type skillRow struct{ Name, Path, Status, Note string }

// skillStates describes the installed skill for each known agent, for
// 'ufi config': Claude Code always, the others only where installed.
func skillStates(getenv func(string) string) []skillRow {
	var rows []skillRow
	for _, a := range agentSkillDirs {
		name := "SKILL (" + a.Name + ")"
		target, _, err := agentDir(a.Name, getenv)
		if err != nil {
			if a.Name == "claude" {
				rows = append(rows, skillRow{name, "-", "unknown", ""})
			}
			continue
		}
		file := filepath.Join(target, "SKILL.md")
		install := "ufi skill install --agent " + a.Name
		if fi, err := os.Lstat(target); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			rows = append(rows, skillRow{name, file, "symlink (development)", ""})
			continue
		}
		b, err := os.ReadFile(file) //nolint:gosec // path from agentDir
		switch {
		case err != nil && a.Name == "claude":
			rows = append(rows, skillRow{name, notSet, "not installed", "to let Claude Code use ufi, run '" + install + "'"})
		case err != nil:
		case bytes.Equal(b, skills.UFI):
			rows = append(rows, skillRow{name, file, "up to date", ""})
		default:
			rows = append(rows, skillRow{name, file, "outdated", "run '" + install + "' to update it to this version of ufi"})
		}
	}
	return rows
}

// linkTarget describes where a symlink points, for messages.
func linkTarget(p string) string {
	if t, err := os.Readlink(p); err == nil {
		return " (to " + t + ")"
	}
	return ""
}

func fileExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}
