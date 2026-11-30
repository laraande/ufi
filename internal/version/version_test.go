package version_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/version"
)

func TestInfo(t *testing.T) {
	t.Parallel()
	info := version.Get()
	if info.Version == "" || info.API.BuiltFor != unifi.APIVersion || !slices.Equal(info.API.TestedWith, unifi.TestedWith) {
		t.Fatalf("Get() = %+v", info)
	}
	s := info.String()
	if !strings.HasPrefix(s, "ufi ") || !strings.Contains(s, "built for "+unifi.APIVersion) ||
		!strings.Contains(s, "tested with "+strings.Join(unifi.TestedWith, ", ")) {
		t.Errorf("String() = %q", s)
	}
	full := version.Info{Version: "v0.1.0", Revision: "0123456789abcdef", Modified: true, Go: "go1.27.4",
		API: version.API{BuiltFor: "11.0.97", TestedWith: []string{"11.0.104"}}}
	if got, want := strings.SplitN(full.String(), "\n", 2)[0], "ufi v0.1.0 (0123456, modified, go1.27.4)"; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}
}
