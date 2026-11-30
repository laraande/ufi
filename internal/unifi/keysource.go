package unifi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// Where the API key can come from. ufi never stores, caches or prints it.
const (
	// EnvAPIKeyFile names a file that holds the key.
	EnvAPIKeyFile = "UFI_API_KEY_FILE" //nolint:gosec // variable name, not a credential
	// EnvAPIKeyCommand is a command that prints the key on stdout.
	EnvAPIKeyCommand = "UFI_API_KEY_COMMAND" //nolint:gosec // variable name, not a credential
	// EnvAPIKeyCommandTimeout overrides DefaultKeyCommandTimeout, e.g. "90s".
	EnvAPIKeyCommandTimeout = "UFI_API_KEY_COMMAND_TIMEOUT" //nolint:gosec // variable name, not a credential
	// EnvCredentialsDirectory is set by systemd for units with
	// LoadCredential= or LoadCredentialEncrypted=.
	EnvCredentialsDirectory = "CREDENTIALS_DIRECTORY"
	// CredentialName is the systemd credential ufi reads from
	// $CREDENTIALS_DIRECTORY.
	CredentialName = "ufi-api-key" //nolint:gosec // the credential's name, not a credential
	// DefaultKeyCommandTimeout leaves time to approve a prompt from a
	// secrets agent, without hanging an unattended run.
	DefaultKeyCommandTimeout = 60 * time.Second
	// maxKeyBytes bounds key files and command output.
	maxKeyBytes = 4 << 10
)

// Key source errors.
var (
	// ErrKeyConflict means more than one explicit key source is set.
	ErrKeyConflict = errors.New("more than one API key source is set")
	// ErrKeySource means a key source is set but did not yield a key.
	ErrKeySource = errors.New("cannot read API key")
)

// KeyKind says where a key comes from.
type KeyKind string

// Key source kinds, in order of precedence.
const (
	KeyFromEnv     KeyKind = "env"
	KeyFromFile    KeyKind = "file"
	KeyFromCommand KeyKind = "command"
	KeyFromSystemd KeyKind = "systemd"
)

// KeySource is where the API key will be read from. It never holds a key
// read from a file or a command until Key is called.
type KeySource struct {
	Kind    KeyKind
	Path    string        // file sources
	Argv    []string      // command source
	Timeout time.Duration // command source

	// Stdin and Stderr are passed to the key command so it can show a
	// prompt; they default to the process's own.
	Stdin  io.Reader
	Stderr io.Writer

	envKey string
}

// String describes the source without the key.
func (s KeySource) String() string {
	switch s.Kind {
	case KeyFromEnv:
		return EnvAPIKey
	case KeyFromFile:
		return EnvAPIKeyFile + ": " + s.Path
	case KeyFromSystemd:
		return "systemd credential " + CredentialName + ": " + s.Path
	case KeyFromCommand:
		return fmt.Sprintf("%s: %s (timeout %s)", EnvAPIKeyCommand, commandName(s.Argv), s.Timeout)
	}
	return "none"
}

// commandName shows the program and how many arguments it gets, not the
// arguments themselves: they may carry something sensitive.
func commandName(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	switch n := len(argv) - 1; n {
	case 0:
		return argv[0]
	case 1:
		return argv[0] + " + 1 argument"
	default:
		return fmt.Sprintf("%s + %d arguments", argv[0], n)
	}
}

// ResolveKeySource decides where the key comes from, without reading a
// file or running a command. UFI_API_KEY, UFI_API_KEY_FILE and
// UFI_API_KEY_COMMAND are explicit, and setting more than one is an error.
// With none set, a systemd credential named ufi-api-key is used if
// present.
func ResolveKeySource(getenv func(string) string) (KeySource, error) {
	var set []string
	for _, name := range []string{EnvAPIKey, EnvAPIKeyFile, EnvAPIKeyCommand} {
		if strings.TrimSpace(getenv(name)) != "" {
			set = append(set, name)
		}
	}
	if len(set) > 1 {
		return KeySource{}, fmt.Errorf("%w: %s; unset all but one", ErrKeyConflict, strings.Join(set, " and "))
	}
	src := KeySource{Stdin: os.Stdin, Stderr: os.Stderr}
	switch {
	case len(set) == 0:
		dir := strings.TrimSpace(getenv(EnvCredentialsDirectory))
		if dir == "" {
			return KeySource{}, missingKey(getenv)
		}
		path := filepath.Join(dir, CredentialName)
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return KeySource{}, missingKey(getenv)
		} else if err != nil {
			return KeySource{}, fmt.Errorf("%w: systemd credential %s: %w", ErrKeySource, path, err)
		}
		src.Kind, src.Path = KeyFromSystemd, path
	case set[0] == EnvAPIKey:
		src.Kind, src.envKey = KeyFromEnv, getenv(EnvAPIKey)
	case set[0] == EnvAPIKeyFile:
		src.Kind, src.Path = KeyFromFile, strings.TrimSpace(getenv(EnvAPIKeyFile))
	default:
		argv, err := splitWords(getenv(EnvAPIKeyCommand))
		if err != nil {
			return KeySource{}, fmt.Errorf("%w: %s: %w", ErrKeySource, EnvAPIKeyCommand, err)
		}
		timeout := DefaultKeyCommandTimeout
		if raw := strings.TrimSpace(getenv(EnvAPIKeyCommandTimeout)); raw != "" {
			timeout, err = time.ParseDuration(raw)
			if err != nil || timeout <= 0 {
				return KeySource{}, fmt.Errorf("%w: %s must be a positive duration such as 90s, got %q",
					ErrKeySource, EnvAPIKeyCommandTimeout, raw)
			}
		}
		src.Kind, src.Argv, src.Timeout = KeyFromCommand, argv, timeout
	}
	return src, nil
}

func missingKey(getenv func(string) string) error {
	return fmt.Errorf(`%w. Set one of:
  %-19s  the key itself
  %-19s  a file that holds the key
  %-19s  a command that prints the key, e.g. "pass show unifi/api-key"
or run ufi from a systemd unit with LoadCredentialEncrypted=%s.
Create a key in UniFi Network: Settings > Control Plane > Integrations%s`,
		ErrMissingKey, EnvAPIKey, EnvAPIKeyFile, EnvAPIKeyCommand, CredentialName,
		legacyHint(getenv, EnvAPIKey, EnvAPIKeyFile, EnvAPIKeyCommand))
}

// Key reads the key. File sources are read; the command source runs the
// command, with stdin and stderr passed through and stdout captured. Errors
// never contain the key or the command's output.
func (s KeySource) Key(ctx context.Context) (string, error) {
	var raw string
	switch s.Kind {
	case KeyFromEnv:
		raw = s.envKey
	case KeyFromFile, KeyFromSystemd:
		b, err := readKeyFile(s.Path)
		if err != nil {
			return "", fmt.Errorf("%w from %s: %w", ErrKeySource, s, err)
		}
		raw = string(b)
	case KeyFromCommand:
		out, err := s.runCommand(ctx)
		if err != nil {
			return "", err
		}
		raw = out
	default:
		return "", missingKey(func(string) string { return "" })
	}
	key := strings.TrimSpace(raw)
	if err := checkKey(key); err != nil {
		return "", fmt.Errorf("%w from %s: %w", ErrKeySource, s.describeShort(), err)
	}
	return key, nil
}

// Locate checks that a key command's program exists, without running it,
// so 'ufi config' can catch a typo or a missing tool before any prompt.
// Other sources need no check here.
func (s KeySource) Locate() error {
	if s.Kind != KeyFromCommand || len(s.Argv) == 0 {
		return nil
	}
	if _, err := exec.LookPath(s.Argv[0]); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%w: %s: program not found (is it installed and on PATH?)", ErrKeySource, s.describeShort())
		}
		return fmt.Errorf("%w: %s: %w", ErrKeySource, s.describeShort(), err)
	}
	return nil
}

// describeShort names the source for errors: for a command, only the
// program, since arguments may carry something sensitive.
func (s KeySource) describeShort() string {
	if s.Kind == KeyFromCommand && len(s.Argv) > 0 {
		return EnvAPIKeyCommand + " (" + s.Argv[0] + ")"
	}
	return s.String()
}

func readKeyFile(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // path comes from the user's own environment
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxKeyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxKeyBytes {
		return nil, fmt.Errorf("larger than %d bytes; is this the right file?", maxKeyBytes)
	}
	return b, nil
}

func (s KeySource) runCommand(ctx context.Context) (string, error) {
	tctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	cmd := exec.CommandContext(tctx, s.Argv[0], s.Argv[1:]...) //nolint:gosec // the user's own UFI_API_KEY_COMMAND, run without a shell
	var out limitedBuffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.Stdin, &out, s.Stderr
	// Don't wait forever for a child that keeps stdout open after the
	// command itself exits or is killed.
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	name := s.describeShort()
	var exitErr *exec.ExitError
	switch {
	case err == nil && out.overflow:
		return "", fmt.Errorf("%w: %s printed more than %d bytes", ErrKeySource, name, maxKeyBytes)
	case err == nil:
		// A key the command delivered is good even if ctx ends right after.
		return out.String(), nil
	case ctx.Err() != nil:
		// Stopped by the caller (Ctrl-C or its own deadline), not by our
		// timeout, so raising UFI_API_KEY_COMMAND_TIMEOUT would not help.
		return "", fmt.Errorf("%w: %s stopped: %w", ErrKeySource, name, ctx.Err())
	case errors.Is(tctx.Err(), context.DeadlineExceeded):
		return "", fmt.Errorf("%w: %s timed out after %s (raise it with %s)", ErrKeySource, name, s.Timeout, EnvAPIKeyCommandTimeout)
	case errors.As(err, &exitErr):
		if ws, ok := exitErr.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return "", fmt.Errorf("%w: %s was killed by signal %s", ErrKeySource, name, ws.Signal())
		}
		return "", fmt.Errorf("%w: %s exited with status %d", ErrKeySource, name, exitErr.ExitCode())
	default:
		return "", fmt.Errorf("%w: %s: %w", ErrKeySource, name, err)
	}
}

// checkKey rejects values that cannot be an API key, without quoting them.
func checkKey(key string) error {
	if key == "" {
		return errors.New("it is empty")
	}
	for _, r := range key {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("it contains spaces, line breaks or control characters (expected a single token)")
		}
	}
	return nil
}

// limitedBuffer keeps at most maxKeyBytes and records whether more came.
// It holds the buffer as a field, not embedded: an embedded bytes.Buffer
// would bring ReadFrom along, and io.Copy (used by os/exec) would call it
// instead of Write, bypassing the limit.
type limitedBuffer struct {
	buf      bytes.Buffer
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxKeyBytes - b.buf.Len(); len(p) > room {
		b.overflow = true
		if room > 0 {
			b.buf.Write(p[:room])
		}
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *limitedBuffer) String() string { return b.buf.String() }

// splitWords splits a command line into words the way a shell would for
// plain words and quotes, without expanding anything: no variables, globs,
// pipes or redirection. Single quotes are literal; inside double quotes a
// backslash escapes " and \; outside quotes a backslash escapes any
// character.
func splitWords(s string) ([]string, error) {
	var (
		words   []string
		cur     strings.Builder
		inWord  bool
		quote   rune
		escaped bool // after a backslash outside quotes
		dqEsc   bool // after a backslash inside double quotes
	)
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case dqEsc:
			if r != '"' && r != '\\' {
				cur.WriteRune('\\') // like sh: other backslashes stay
			}
			cur.WriteRune(r)
			dqEsc = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case quote == '"':
			switch r {
			case '"':
				quote = 0
			case '\\':
				dqEsc = true
			default:
				cur.WriteRune(r)
			}
		case r == '\\':
			escaped, inWord = true, true
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case unicode.IsSpace(r):
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 || escaped || dqEsc {
		return nil, errors.New("unterminated quote or trailing backslash")
	}
	if inWord {
		words = append(words, cur.String())
	}
	if len(words) == 0 {
		return nil, errors.New("empty command")
	}
	return words, nil
}
