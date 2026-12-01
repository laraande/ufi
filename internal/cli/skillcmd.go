package cli

import (
	"bytes"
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

func skillCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Print or install the Claude Code skill for this version of ufi",
		Long: `Print the agent skill that teaches Claude Code (or another agent that reads
the Agent Skills format, agentskills.io) how to use ufi. It is built into
this binary, so it always matches the commands of the installed ufi.

'ufi skill install' writes it to ~/.claude/skills/ufi/SKILL.md, where Claude
Code finds personal skills; run it again after upgrading ufi. The skill
pre-approves 'ufi ...' commands (allowed-tools: Bash(ufi *)), so Claude can
run ufi without asking each time. ufi never changes your network and only
sends the API key to your configured console; its only local writes are
this skill file, and install and uninstall only ever replace or remove
ufi's own skill (a SKILL.md with "name: ufi").`,
		Example: `  ufi skill                    # print it
  ufi skill install            # into ~/.claude/skills/ufi/
  ufi skill install --dir ~/.config/agent/skills
  ufi skill uninstall`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error {
			_, err := g.app.Out.Write(skills.UFI)
			return err
		},
	}
	var dir string
	var force bool
	install := &cobra.Command{
		Use:   "install",
		Short: "Install the skill into ~/.claude/skills (or --dir)",
		Long: `Write the skill to <dir>/ufi/SKILL.md, where <dir> is ~/.claude/skills by
default. An older copy of the ufi skill is replaced. A symlink (as 'make
skill' creates for development) is refused unless --force is given, and
anything that isn't the ufi skill is never replaced. A leading ~/ in --dir
is expanded.`,
		Example: `  ufi skill install
  ufi skill install --dir ~/.config/agent/skills`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error {
			target, err := skillDir(dir, g.getenv)
			if err != nil {
				return err
			}
			msg, err := installSkill(target, force)
			if err != nil {
				return err
			}
			out := fmt.Sprintf("%s %s\n", msg, filepath.Join(target, "SKILL.md"))
			if msg != "Already up to date:" {
				agent := "Claude Code"
				if dir != "" {
					agent = "the agent"
				}
				out += "The skill lets " + agent + " run 'ufi ...' commands without asking; ufi only reads your\n" +
					"network and never changes it. Start a new " + agent + " session to load it.\n"
			}
			_, err = io.WriteString(g.app.Out, out)
			return err
		},
	}
	uninstall := &cobra.Command{
		Use:   "uninstall",
		Short: "Remove the installed skill",
		Long: `Remove <dir>/ufi/SKILL.md and the ufi skill directory (<dir> is
~/.claude/skills by default). Nothing is removed if the directory holds
other files, if SKILL.md isn't the ufi skill, or if it is a symlink (from
'make skill') and --force isn't given.`,
		Example: `  ufi skill uninstall
  ufi skill uninstall --dir ~/.config/agent/skills`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error {
			target, err := skillDir(dir, g.getenv)
			if err != nil {
				return err
			}
			msg, err := uninstallSkill(target, force)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(g.app.Out, msg)
			return err
		},
	}
	for _, c := range []*cobra.Command{install, uninstall} {
		c.Flags().StringVar(&dir, "dir", "", "skills directory (default ~/.claude/skills)")
		c.Flags().BoolVar(&force, "force", false, "replace or remove a symlink at the target")
	}
	cmd.AddCommand(install, uninstall)
	return alwaysJSONFree(cmd)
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

// skillDir is <dir>/ufi as an absolute path, with dir defaulting to
// $CLAUDE_CONFIG_DIR/skills or ~/.claude/skills. A
// leading "~/" that the shell didn't expand (--dir=~/x) is expanded here.
func skillDir(dir string, getenv func(string) string) (string, error) {
	home := getenv("HOME")
	var homeErr error
	if home == "" {
		homeErr = errors.New("HOME is not set")
	}
	switch {
	case dir == "" && getenv("CLAUDE_CONFIG_DIR") != "":
		dir = filepath.Join(getenv("CLAUDE_CONFIG_DIR"), "skills")
	case dir == "":
		if homeErr != nil {
			return "", fmt.Errorf("cannot find your home directory: %w; use --dir", homeErr)
		}
		dir = filepath.Join(home, ".claude", "skills")
	case dir == "~" || strings.HasPrefix(dir, "~/"):
		if homeErr != nil {
			return "", fmt.Errorf("cannot expand ~: %w", homeErr)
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
			return false, usagef("%s is a symlink%s, so it was not changed (e.g. a dotfiles or 'make skill' setup). Use --force to replace it", target, linkTarget(target))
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
		return false, usagef("%s is a symlink%s, so it was not changed. Use --force to replace it", file, linkTarget(file))
	case !isOurSkill(file):
		return false, usagef("%s is not the ufi skill; not touching it", file)
	}
	return false, nil
}

// installSkill writes SKILL.md into target, replacing an older copy of the
// ufi skill atomically. Anything that isn't ufi's own skill is refused
// before any change.
func installSkill(target string, force bool) (string, error) {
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
func uninstallSkill(target string, force bool) (string, error) {
	if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
		return "Not installed: " + target, nil
	}
	replaceLink, err := checkTarget(target, force)
	if err != nil {
		return "", err
	}
	if replaceLink {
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

// skillState describes the installed skill in the default location, for
// 'ufi config': whether it matches this binary's skill.
func skillState(getenv func(string) string) (path, status, note string) {
	target, err := skillDir("", getenv)
	if err != nil {
		return "-", "unknown", ""
	}
	file := filepath.Join(target, "SKILL.md")
	if fi, err := os.Lstat(target); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return file, "symlink (development)", ""
	}
	b, err := os.ReadFile(file) //nolint:gosec // path from skillDir
	switch {
	case err != nil:
		return notSet, "not installed", "for Claude Code, run 'ufi skill install'"
	case bytes.Equal(b, skills.UFI):
		return file, "up to date", ""
	}
	return file, "outdated", "run 'ufi skill install' to update it to this version of ufi"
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
