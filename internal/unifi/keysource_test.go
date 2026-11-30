package unifi_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/laraande/ufi/internal/unifi"
)

// Key commands in these tests are /bin/sh one-liners: ufi supports macOS
// and Linux, which both have it.

func TestResolveKeySource(t *testing.T) {
	t.Parallel()
	credDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(credDir, unifi.CredentialName), []byte("cred-key\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	emptyDir := t.TempDir()
	for _, tc := range []struct {
		name     string
		env      map[string]string
		want     unifi.KeyKind
		wantErr  error
		wantText string
	}{
		{"env", map[string]string{unifi.EnvAPIKey: "k"}, unifi.KeyFromEnv, nil, "UFI_API_KEY"},
		{"file", map[string]string{unifi.EnvAPIKeyFile: " /run/k "}, unifi.KeyFromFile, nil, "UFI_API_KEY_FILE: /run/k"},
		{"command", map[string]string{unifi.EnvAPIKeyCommand: `secrets-agent get "unifi api key"`}, unifi.KeyFromCommand, nil,
			"UFI_API_KEY_COMMAND: secrets-agent + 2 arguments (timeout 1m0s)"},
		{"command without arguments", map[string]string{unifi.EnvAPIKeyCommand: `get-key`}, unifi.KeyFromCommand, nil,
			"UFI_API_KEY_COMMAND: get-key (timeout"},
		{"command timeout", map[string]string{unifi.EnvAPIKeyCommand: "x", unifi.EnvAPIKeyCommandTimeout: "90s"}, unifi.KeyFromCommand, nil, "(timeout 1m30s)"},
		{"systemd", map[string]string{unifi.EnvCredentialsDirectory: credDir}, unifi.KeyFromSystemd, nil, "systemd credential ufi-api-key"},
		{"explicit beats systemd", map[string]string{unifi.EnvAPIKey: "k", unifi.EnvCredentialsDirectory: credDir}, unifi.KeyFromEnv, nil, ""},
		{"systemd dir without the credential", map[string]string{unifi.EnvCredentialsDirectory: emptyDir}, "", unifi.ErrMissingKey, ""},
		{"nothing", nil, "", unifi.ErrMissingKey, "LoadCredentialEncrypted=ufi-api-key"},
		{"blank values are unset", map[string]string{unifi.EnvAPIKey: " ", unifi.EnvAPIKeyFile: "/k"}, unifi.KeyFromFile, nil, ""},
		{"env and file", map[string]string{unifi.EnvAPIKey: "k", unifi.EnvAPIKeyFile: "/k"}, "", unifi.ErrKeyConflict, "UFI_API_KEY and UFI_API_KEY_FILE"},
		{"all three", map[string]string{unifi.EnvAPIKey: "k", unifi.EnvAPIKeyFile: "/k", unifi.EnvAPIKeyCommand: "c"}, "", unifi.ErrKeyConflict,
			"UFI_API_KEY and UFI_API_KEY_FILE and UFI_API_KEY_COMMAND"},
		{"bad timeout", map[string]string{unifi.EnvAPIKeyCommand: "x", unifi.EnvAPIKeyCommandTimeout: "soon"}, "", unifi.ErrKeySource, "positive duration"},
		{"zero timeout", map[string]string{unifi.EnvAPIKeyCommand: "x", unifi.EnvAPIKeyCommandTimeout: "0s"}, "", unifi.ErrKeySource, ""},
		{"unterminated quote", map[string]string{unifi.EnvAPIKeyCommand: `secrets-agent get "x`}, "", unifi.ErrKeySource, "unterminated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			src, err := unifi.ResolveKeySource(env(tc.env))
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) || !strings.Contains(err.Error(), tc.wantText) {
					t.Fatalf("err = %v, want %v containing %q", err, tc.wantErr, tc.wantText)
				}
				return
			}
			if err != nil || src.Kind != tc.want || !strings.Contains(src.String(), tc.wantText) {
				t.Fatalf("src = %v (%s), err = %v", src.Kind, src, err)
			}
		})
	}
}

func TestSplitWords(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"secrets-agent get vault://home/unifi", []string{"secrets-agent", "get", "vault://home/unifi"}},
		{`  a   b  `, []string{"a", "b"}},
		{`a "b c" 'd e'`, []string{"a", "b c", "d e"}},
		{`a "x\"y" "p\\q" "\n"`, []string{"a", `x"y`, `p\q`, `\n`}},
		{`a b\ c 'it''s' $HOME *`, []string{"a", "b c", "its", "$HOME", "*"}},
		{`sh -c 'echo key | cat'`, []string{"sh", "-c", "echo key | cat"}},
		{`""`, []string{""}},
	} {
		src, err := unifi.ResolveKeySource(env(map[string]string{unifi.EnvAPIKeyCommand: tc.in}))
		if err != nil || !slices.Equal(src.Argv, tc.want) {
			t.Errorf("%s: got %q, %v; want %q", tc.in, src.Argv, err, tc.want)
		}
	}
	for _, in := range []string{`a "b`, `a 'b`, `a \`, `a "b\`} {
		if _, err := unifi.ResolveKeySource(env(map[string]string{unifi.EnvAPIKeyCommand: in})); err == nil {
			t.Errorf("%s: accepted", in)
		}
	}
}

func TestKeyFromFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ok := write("ok", "  file-key\n")
	src, _ := unifi.ResolveKeySource(env(map[string]string{unifi.EnvAPIKeyFile: ok}))
	if key, err := src.Key(t.Context()); err != nil || key != "file-key" {
		t.Errorf("Key = %q, %v", key, err)
	}
	for name, path := range map[string]string{
		"empty":     write("empty", "\n\n"),
		"two lines": write("two", "leaked-a\nleaked-b\n"),
		"spaces":    write("spaces", "leaked a"),
		"too large": write("big", strings.Repeat("x", 5000)),
		"directory": dir,
		"missing":   filepath.Join(dir, "nope"),
	} {
		src, _ := unifi.ResolveKeySource(env(map[string]string{unifi.EnvAPIKeyFile: path}))
		_, err := src.Key(t.Context())
		if !errors.Is(err, unifi.ErrKeySource) || strings.Contains(err.Error(), "leaked") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestKeyFromSystemdCredential(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, unifi.CredentialName), []byte("cred-key"), 0o400); err != nil {
		t.Fatal(err)
	}
	src, err := unifi.ResolveKeySource(env(map[string]string{unifi.EnvCredentialsDirectory: dir}))
	if err != nil {
		t.Fatal(err)
	}
	if key, err := src.Key(t.Context()); err != nil || key != "cred-key" {
		t.Errorf("Key = %q, %v", key, err)
	}
}

func commandSource(t *testing.T, cmdline string, timeout time.Duration) (unifi.KeySource, *bytes.Buffer) {
	t.Helper()
	e := map[string]string{unifi.EnvAPIKeyCommand: cmdline}
	if timeout > 0 {
		e[unifi.EnvAPIKeyCommandTimeout] = timeout.String()
	}
	src, err := unifi.ResolveKeySource(env(e))
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	src.Stderr, src.Stdin = &stderr, strings.NewReader("")
	return src, &stderr
}

func TestKeyFromCommand(t *testing.T) {
	t.Parallel()
	src, stderr := commandSource(t, `/bin/sh -c 'echo approve on your Mac >&2; printf "%s\n" cmd-key'`, 0)
	key, err := src.Key(t.Context())
	if err != nil || key != "cmd-key" {
		t.Fatalf("Key = %q, %v", key, err)
	}
	if got := stderr.String(); got != "approve on your Mac\n" {
		t.Errorf("stderr passed through = %q", got)
	}

	// Arguments arrive exactly as quoted, with nothing expanded.
	src, _ = commandSource(t, `/bin/sh -c 'test "$1" = "a b" && test "$2" = "\$HOME" && echo argv-key' sh "a b" "$HOME"`, 0)
	if key, err := src.Key(t.Context()); err != nil || key != "argv-key" {
		t.Errorf("quoting: Key = %q, %v", key, err)
	}

	// The command can read the terminal (stdin).
	src, _ = commandSource(t, `/bin/sh -c 'read k; echo "$k"'`, 0)
	src.Stdin = strings.NewReader("typed-key\n")
	if key, err := src.Key(t.Context()); err != nil || key != "typed-key" {
		t.Errorf("stdin: Key = %q, %v", key, err)
	}
}

func TestKeyFromCommandErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, cmd, want string
	}{
		{"non-zero exit", `/bin/sh -c 'echo leaked-key; exit 3'`, "exited with status 3"},
		{"empty output", `/bin/sh -c 'exit 0'`, "it is empty"},
		{"two lines", `/bin/sh -c 'printf "leaked-a\nleaked-b\n"'`, "line breaks"},
		{"too much output", `/bin/sh -c 'head -c 5000 /dev/zero | tr "\0" x'`, "more than 4096 bytes"},
		{"not found", `/nonexistent/secrets-agent get leaked-arg`, "/nonexistent/secrets-agent"},
		{"killed by a signal", `/bin/sh -c 'echo leaked-key; kill -TERM $$'`, "killed by signal terminated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			src, _ := commandSource(t, tc.cmd, 0)
			_, err := src.Key(t.Context())
			if !errors.Is(err, unifi.ErrKeySource) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "leaked") {
				t.Errorf("error leaks output or arguments: %v", err)
			}
		})
	}
}

func TestKeyFromCommandTimeout(t *testing.T) {
	t.Parallel()
	src, _ := commandSource(t, `/bin/sh -c 'exec sleep 30'`, 200*time.Millisecond)
	start := time.Now()
	_, err := src.Key(t.Context())
	if !errors.Is(err, unifi.ErrKeySource) || !strings.Contains(err.Error(), "timed out after 200ms") ||
		!strings.Contains(err.Error(), unifi.EnvAPIKeyCommandTimeout) {
		t.Errorf("err = %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("took %s", d)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	src, _ = commandSource(t, `/bin/sh -c 'exec sleep 30'`, 0)
	if _, err := src.Key(ctx); !errors.Is(err, unifi.ErrKeySource) || !strings.Contains(err.Error(), "canceled") {
		t.Errorf("cancelled: err = %v", err)
	}

	// The caller's own deadline is not reported as our timeout.
	ctx, cancel = context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	src, _ = commandSource(t, `/bin/sh -c 'exec sleep 30'`, 0)
	_, err = src.Key(ctx)
	if !errors.Is(err, unifi.ErrKeySource) || !strings.Contains(err.Error(), "deadline exceeded") ||
		strings.Contains(err.Error(), unifi.EnvAPIKeyCommandTimeout) {
		t.Errorf("caller deadline: err = %v", err)
	}
}

func TestSystemdCredentialUnreadable(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, unifi.CredentialName), []byte("k"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	_, err := unifi.ResolveKeySource(env(map[string]string{unifi.EnvCredentialsDirectory: dir}))
	if !errors.Is(err, unifi.ErrKeySource) || errors.Is(err, unifi.ErrMissingKey) || !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("err = %v, want a permission error naming the credential", err)
	}
}
