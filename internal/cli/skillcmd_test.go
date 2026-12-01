package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifitest"
)

// fakeSkill is a SKILL.md as an older ufi version might have written it.
const fakeSkill = "---\nname: ufi\ndescription: old\n---\nold body\n"

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillPrintsTheRepoSkill(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile(filepath.Join(unifitest.RepoRoot(t), "skills", "ufi", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	r := runEnv(t, nil, "skill")
	if r.code != 0 || r.out != string(want) {
		t.Errorf("ufi skill differs from skills/ufi/SKILL.md (code %d)", r.code)
	}
}

func TestSkillInstall(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "ufi", "SKILL.md")
	install := func() result { return runEnv(t, nil, "skill", "install", "--dir", dir) }

	r := install()
	if r.code != 0 || !strings.HasPrefix(r.out, "Installed "+file) || !strings.Contains(r.out, "never changes it") ||
		!strings.Contains(r.out, "other agents use their own approval settings") || !strings.Contains(r.out, "Start a new agent session") {
		t.Fatalf("first install: code %d\n%s%s", r.code, r.out, r.err)
	}
	got, _ := os.ReadFile(file)
	if string(got) != runEnv(t, nil, "skill").out {
		t.Error("installed file differs from the embedded skill")
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, want 0644", fi.Mode().Perm())
	}
	if r := install(); !strings.HasPrefix(r.out, "Already up to date: "+file) || strings.Contains(r.out, "never changes it") {
		t.Errorf("second install: %s", r.out)
	}
	// Unreadable permissions are repaired even when the content matches.
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := install(); !strings.HasPrefix(r.out, "Updated "+file) {
		t.Errorf("mode repair: %s", r.out)
	}
	write(t, file, fakeSkill)
	if r := install(); !strings.HasPrefix(r.out, "Updated "+file) {
		t.Errorf("update of an older ufi skill: %s", r.out)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "ufi", ".SKILL.md-*")); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}

	if r := runEnv(t, nil, "skill", "uninstall", "--dir", dir); r.code != 0 || !strings.HasPrefix(r.out, "Removed ") {
		t.Errorf("uninstall: code %d %s%s", r.code, r.out, r.err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ufi")); !os.IsNotExist(err) {
		t.Error("skill directory still exists")
	}
	if r := runEnv(t, nil, "skill", "uninstall", "--dir", dir); r.code != 0 || !strings.HasPrefix(r.out, "Not installed") {
		t.Errorf("uninstall again: %s", r.out)
	}
}

// Default location and path handling.
func TestSkillLocation(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	r := runEnv(t, map[string]string{"HOME": home}, "skill", "install")
	if want := filepath.Join(home, ".claude", "skills", "ufi", "SKILL.md"); r.code != 0 || !strings.Contains(r.out, want) || !strings.Contains(r.out, "Claude Code") {
		t.Errorf("default: code %d\n%s%s", r.code, r.out, r.err)
	}
	cfg := t.TempDir()
	r = runEnv(t, map[string]string{"HOME": home, "CLAUDE_CONFIG_DIR": cfg}, "skill", "install")
	if want := filepath.Join(cfg, "skills", "ufi", "SKILL.md"); !strings.Contains(r.out, want) {
		t.Errorf("CLAUDE_CONFIG_DIR: %s%s", r.out, r.err)
	}
	r = runEnv(t, map[string]string{"HOME": home}, "skill", "install", "--dir=~/agent/skills")
	if want := filepath.Join(home, "agent", "skills", "ufi", "SKILL.md"); !strings.Contains(r.out, want) {
		t.Errorf("~ expansion: %s%s", r.out, r.err)
	}
	if r := runEnv(t, nil, "skill", "install"); r.code == 0 || !strings.Contains(r.err, "HOME is not set") {
		t.Errorf("no HOME: code %d %s", r.code, r.err)
	}
	if r := runEnv(t, nil, "skill", "install", "--help"); strings.Contains(r.out, "--host") || strings.Contains(r.out, "--site") {
		t.Errorf("irrelevant global flags shown:\n%s", r.out)
	}
}

// ufi only replaces or removes what it can identify as its own skill, so
// install and uninstall can't delete anything else, even when an agent
// runs them under the skill's pre-approval.
func TestSkillOnlyTouchesItsOwnFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	foreign := filepath.Join(dir, "ufi", "SKILL.md")
	write(t, foreign, "---\nname: something-else\n---\nnot ours\n")
	for _, args := range [][]string{{"install"}, {"install", "--force"}, {"uninstall"}, {"uninstall", "--force"}} {
		r := runEnv(t, nil, append(append([]string{"skill"}, args...), "--dir", dir)...)
		if r.code != cli.ExitUsage || !strings.Contains(r.err, "not the ufi skill") {
			t.Errorf("%v: code %d %s", args, r.code, r.err)
		}
	}
	if got, _ := os.ReadFile(foreign); string(got) != "---\nname: something-else\n---\nnot ours\n" {
		t.Error("a foreign SKILL.md was changed")
	}

	// A symlink named ufi that isn't a ufi skill (like Homebrew's ufi
	// binary link) is never removed or replaced, even with --force.
	bin := t.TempDir()
	write(t, filepath.Join(bin, "real-ufi"), "binary")
	if err := os.Symlink(filepath.Join(bin, "real-ufi"), filepath.Join(bin, "ufi")); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"install", "uninstall"} {
		if r := runEnv(t, nil, "skill", sub, "--dir", bin, "--force"); r.code != cli.ExitUsage {
			t.Errorf("%s on a binary symlink: code %d %s", sub, r.code, r.err)
		}
	}
	if fi, err := os.Lstat(filepath.Join(bin, "ufi")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the binary symlink was touched")
	}
}

// A development symlink (make skill), of the directory or of SKILL.md, is
// only replaced with --force, and never written through.
func TestSkillLeavesSymlinksAlone(t *testing.T) {
	t.Parallel()
	dir, src := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "SKILL.md"), fakeSkill)
	link := filepath.Join(dir, "ufi")
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"install", "uninstall"} {
		r := runEnv(t, nil, "skill", sub, "--dir", dir)
		if r.code != cli.ExitUsage || !strings.Contains(r.err, "is a symlink (to "+src+")") {
			t.Errorf("%s: code %d %s", sub, r.code, r.err)
		}
	}
	if r := runEnv(t, nil, "skill", "install", "--dir", dir, "--force"); r.code != 0 {
		t.Fatalf("install --force: code %d %s", r.code, r.err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Error("--force should replace the symlink with a real directory")
	}
	if got, _ := os.ReadFile(filepath.Join(src, "SKILL.md")); string(got) != fakeSkill {
		t.Error("--force wrote through the symlink into the development copy")
	}

	// A symlinked SKILL.md inside a real directory.
	dir2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir2, "ufi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(src, "SKILL.md"), filepath.Join(dir2, "ufi", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if r := runEnv(t, nil, "skill", "install", "--dir", dir2); r.code != cli.ExitUsage || !strings.Contains(r.err, "is a symlink") {
		t.Errorf("SKILL.md symlink: code %d %s", r.code, r.err)
	}
	if r := runEnv(t, nil, "skill", "install", "--dir", dir2, "--force"); r.code != 0 {
		t.Errorf("SKILL.md symlink --force: code %d %s", r.code, r.err)
	}
	if got, _ := os.ReadFile(filepath.Join(src, "SKILL.md")); string(got) != fakeSkill {
		t.Error("--force wrote through the SKILL.md symlink")
	}
}

// uninstall removes only ufi's SKILL.md and keeps a directory that holds
// other files, without failing half-way.
func TestSkillUninstallKeepsOtherFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if r := runEnv(t, nil, "skill", "install", "--dir", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	other := filepath.Join(dir, "ufi", "notes.md")
	write(t, other, "mine")
	r := runEnv(t, nil, "skill", "uninstall", "--dir", dir)
	if r.code != 0 || !strings.Contains(r.out, "kept") || !strings.Contains(r.out, "notes.md") {
		t.Errorf("code %d %s%s", r.code, r.out, r.err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("uninstall removed a file it didn't write")
	}
	if _, err := os.Stat(filepath.Join(dir, "ufi", "SKILL.md")); !os.IsNotExist(err) {
		t.Error("SKILL.md was not removed")
	}
}

// ufi config shows whether the installed skill matches this binary.
func TestConfigShowsSkillState(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := map[string]string{"HOME": home}
	state := func() string {
		r := runEnv(t, e, "config")
		for _, line := range strings.Split(r.out, "\n") {
			if strings.HasPrefix(line, "SKILL (claude)") {
				return line
			}
		}
		return ""
	}
	if s := state(); !strings.HasSuffix(s, "not installed") {
		t.Errorf("before install: %q", s)
	}
	runEnv(t, e, "skill", "install")
	if s := state(); !strings.HasSuffix(s, "up to date") {
		t.Errorf("after install: %q", s)
	}
	write(t, filepath.Join(home, ".claude", "skills", "ufi", "SKILL.md"), fakeSkill)
	if s := state(); !strings.HasSuffix(s, "outdated") {
		t.Errorf("older copy: %q", s)
	}
	if r := runEnv(t, e, "config"); !strings.Contains(r.out, "run 'ufi skill install --agent claude' to update it") || strings.Contains(r.out, "SKILL: run") && strings.Contains(r.out, "To fix:\n  SKILL") {
		t.Errorf("outdated note:\n%s", r.out)
	}
}

// --agent installs into each agent's personal skills directory.
func TestSkillAgents(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := map[string]string{"HOME": home}
	claude := filepath.Join(home, ".claude", "skills", "ufi", "SKILL.md")
	codex := filepath.Join(home, ".codex", "skills", "ufi", "SKILL.md")
	agents := filepath.Join(home, ".agents", "skills", "ufi", "SKILL.md")

	r := runEnv(t, e, "skill", "install", "--agent", "codex")
	if r.code != 0 || !strings.Contains(r.out, "Installed "+codex) {
		t.Errorf("codex: code %d\n%s%s", r.code, r.out, r.err)
	}
	r = runEnv(t, e, "skill", "install", "--agent", "all")
	for _, want := range []string{"Installed " + claude, "Already up to date: " + codex, "Installed " + agents} {
		if !strings.Contains(r.out, want) {
			t.Errorf("all: want %q in\n%s", want, r.out)
		}
	}
	// CODEX_HOME relocates Codex's directory.
	ch := t.TempDir()
	r = runEnv(t, map[string]string{"HOME": home, "CODEX_HOME": ch}, "skill", "install", "--agent", "codex")
	if !strings.Contains(r.out, filepath.Join(ch, "skills", "ufi", "SKILL.md")) {
		t.Errorf("CODEX_HOME: %s%s", r.out, r.err)
	}
	// ufi config lists the other agents only where installed.
	c := runEnv(t, e, "config").out
	for _, want := range []string{"SKILL (claude)", "SKILL (codex)", "SKILL (agents)"} {
		if !strings.Contains(c, want) {
			t.Errorf("config lacks %s:\n%s", want, c)
		}
	}
	if r := runEnv(t, e, "skill", "uninstall", "--agent", "all"); r.code != 0 || strings.Count(r.out, "Removed ") != 3 {
		t.Errorf("uninstall all: code %d\n%s%s", r.code, r.out, r.err)
	}
	if c := runEnv(t, e, "config").out; strings.Contains(c, "SKILL (codex)") || !strings.Contains(c, "SKILL (claude)") {
		t.Errorf("after uninstall, only the claude row should remain:\n%s", c)
	}

	for _, args := range [][]string{
		{"skill", "install", "--agent", "copilot"},
		{"skill", "install", "--agent", "codex", "--dir", "/tmp/x"},
	} {
		if r := runEnv(t, e, args...); r.code != cli.ExitUsage {
			t.Errorf("%v: code %d %s", args, r.code, r.err)
		}
	}
}

// --dry-run runs every check and reports, but changes nothing.
func TestSkillDryRun(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	e := map[string]string{"HOME": home}
	claude := filepath.Join(home, ".claude", "skills", "ufi")
	r := runEnv(t, e, "skill", "install", "--agent", "all", "--dry-run")
	if r.code != 0 || strings.Count(r.out, "Would install ") != 3 || !strings.Contains(r.out, "Dry run: nothing was changed.") ||
		strings.Contains(r.out, "never changes it") {
		t.Errorf("install: code %d\n%s%s", r.code, r.out, r.err)
	}
	if _, err := os.Lstat(claude); !os.IsNotExist(err) {
		t.Fatal("dry run created the skill directory")
	}

	runEnv(t, e, "skill", "install")
	write(t, filepath.Join(claude, "SKILL.md"), fakeSkill)
	if r := runEnv(t, e, "skill", "install", "-n"); !strings.HasPrefix(r.out, "Would update ") {
		t.Errorf("update: %s", r.out)
	}
	write(t, filepath.Join(claude, "notes.md"), "mine")
	r = runEnv(t, e, "skill", "uninstall", "--dry-run")
	if r.code != 0 || !strings.Contains(r.out, "would keep") || !strings.Contains(r.out, "Dry run") {
		t.Errorf("uninstall: code %d\n%s%s", r.code, r.out, r.err)
	}
	if got, _ := os.ReadFile(filepath.Join(claude, "SKILL.md")); string(got) != fakeSkill {
		t.Error("dry run changed SKILL.md")
	}

	// A refusal is reported with the same exit code as a real run.
	write(t, filepath.Join(claude, "SKILL.md"), "---\nname: other\n---\n")
	r = runEnv(t, e, "skill", "install", "--dry-run")
	if r.code != cli.ExitUsage || !strings.Contains(r.err, "would not install") {
		t.Errorf("refusal: code %d\n%s%s", r.code, r.out, r.err)
	}

	// A development symlink with --force.
	dir, src := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "SKILL.md"), fakeSkill)
	if err := os.Symlink(src, filepath.Join(dir, "ufi")); err != nil {
		t.Fatal(err)
	}
	for sub, want := range map[string]string{"install": "Would replace the symlink", "uninstall": "Would remove the symlink"} {
		if r := runEnv(t, nil, "skill", sub, "--dir", dir, "--force", "-n"); !strings.Contains(r.out, want) {
			t.Errorf("%s: %s%s", sub, r.out, r.err)
		}
	}
	if fi, err := os.Lstat(filepath.Join(dir, "ufi")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Error("dry run touched the symlink")
	}
}

// A refusal is printed once, without a usage hint (nothing was mistyped).
func TestSkillRefusalPrintedOnce(t *testing.T) {
	t.Parallel()
	dir, src := t.TempDir(), t.TempDir()
	write(t, filepath.Join(src, "SKILL.md"), fakeSkill)
	if err := os.Symlink(src, filepath.Join(dir, "ufi")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"install"}, {"install", "-n"}, {"uninstall"}} {
		r := runEnv(t, nil, append(append([]string{"skill"}, args...), "--dir", dir)...)
		if r.code != cli.ExitUsage || strings.Count(r.err, "is a symlink") != 1 || strings.Contains(r.err, "--help") ||
			!strings.HasPrefix(r.err, "ufi: the agent: ") {
			t.Errorf("%v: code %d\nstdout: %s\nstderr: %s", args, r.code, r.out, r.err)
		}
	}
}
