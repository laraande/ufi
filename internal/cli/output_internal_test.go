package cli

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitize(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"plain":         "plain",
		"tab\there":     "tab here",
		"new\nline":     "new line",
		"esc\x1b[2Jx":   "esc [2Jx",
		"csi\u009b2Jx":  "csi 2Jx",
		"nel\u0085x":    "nel x",
		"bidi\u202eabc": "bidi abc",
		"del\x7fx":      "del x",
		"bad\xffutf8":   "bad utf8",
		"Café ☕ 日本":     "Café ☕ 日本",
	}
	for in, want := range tests {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCellTruncatesByRune(t *testing.T) {
	t.Parallel()
	v := map[string]any{"name": strings.Repeat("é", 60), "x": 1}
	got := cell(v)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "...") || utf8.RuneCountInString(got) != 48 {
		t.Fatalf("cell = %q (%d runes)", got, utf8.RuneCountInString(got))
	}
}

func TestCompareNames(t *testing.T) {
	t.Parallel()
	if compareNames("ap-office", "Zebra") >= 0 {
		t.Error("sort should be case-insensitive")
	}
	if compareNames("A", "a") == 0 {
		t.Error("ties should break on exact value for a stable order")
	}
}
