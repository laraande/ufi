package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func checksums(version string, skip string) string {
	var b strings.Builder
	for i, p := range platforms {
		name := fmt.Sprintf("ufi_%s_%s_%s.tar.gz", version, p.OS, p.Arch)
		if name == skip {
			continue
		}
		fmt.Fprintf(&b, "%064x  %s\n", i+1, name)
	}
	fmt.Fprintf(&b, "%064x  ufi_%s_linux_arm64.deb\n", 99, version)
	return b.String()
}

func TestRender(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	if err := render(&out, "v0.1.0", strings.NewReader(checksums("0.1.0", ""))); err != nil {
		t.Fatal(err)
	}
	f := out.String()
	for _, want := range []string{
		`class Ufi < Formula`,
		`version "0.1.0"`,
		`url "https://github.com/laraande/ufi/releases/download/v0.1.0/ufi_0.1.0_darwin_arm64.tar.gz"`,
		`url "https://github.com/laraande/ufi/releases/download/v0.1.0/ufi_0.1.0_linux_amd64.tar.gz"`,
		fmt.Sprintf(`sha256 "%064x"`, 1),
		"on_macos do", "on_linux do", "on_arm do", "on_intel do",
		"depends_on arch: :arm64",
		`bin.install "ufi"`,
		`assert_match "ufi v#{version}"`,
		"ufi skill install",
		"ufi skill uninstall",
	} {
		if !strings.Contains(f, want) {
			t.Errorf("formula lacks %q:\n%s", want, f)
		}
	}
	if strings.Count(f, "url ") != 3 || strings.Contains(f, ".deb") || strings.Contains(f, "darwin_amd64") {
		t.Errorf("want exactly the 3 archives (no Intel Mac):\n%s", f)
	}
	// Valid Ruby, when ruby is available.
	if ruby, err := exec.LookPath("ruby"); err == nil {
		cmd := exec.CommandContext(t.Context(), ruby, "-c")
		cmd.Stdin = strings.NewReader(f)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("ruby -c: %v: %s", err, out)
		}
	}
}

func TestRenderErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ version, sums, want string }{
		{"latest", checksums("0.1.0", ""), "not like 1.2.3"},
		{"0.1.0", checksums("0.1.0", "ufi_0.1.0_linux_arm64.tar.gz"), "no ufi_0.1.0_linux_arm64.tar.gz"},
		{"0.2.0", checksums("0.1.0", ""), "no ufi_0.2.0_darwin_arm64.tar.gz"},
	} {
		if err := render(&bytes.Buffer{}, tc.version, strings.NewReader(tc.sums)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.version, err, tc.want)
		}
	}
}
