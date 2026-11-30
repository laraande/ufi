// Package version reports ufi's own version from the build information Go
// embeds in the binary (git tag or pseudo-version, commit, dirty flag), and
// the UniFi Network versions ufi was built for and tested with.
package version

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/laraande/ufi/internal/unifi"
)

// Info describes this build.
type Info struct {
	Version  string `json:"version"`            // e.g. v0.1.0, a pseudo-version, or "dev"
	Revision string `json:"revision,omitempty"` // git commit
	Modified bool   `json:"modified,omitempty"` // built from a tree with uncommitted changes
	Go       string `json:"go"`
	API      API    `json:"api"`
}

// API is the UniFi Network compatibility of this build.
type API struct {
	BuiltFor   string   `json:"builtFor"`
	TestedWith []string `json:"testedWith"`
}

// Get reads the build information. It never needs the network.
func Get() Info {
	info := Info{
		Version: "dev",
		API:     API{BuiltFor: unifi.APIVersion, TestedWith: slices.Clone(unifi.TestedWith)},
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}
	info.Go = bi.GoVersion
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		info.Version = v
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			info.Revision = s.Value
		case "vcs.modified":
			info.Modified = s.Value == "true"
		}
	}
	return info
}

// String is the text --version prints.
func (i Info) String() string {
	var meta []string
	if i.Revision != "" {
		rev := i.Revision[:min(len(i.Revision), 7)]
		if i.Modified {
			rev += ", modified"
		}
		meta = append(meta, rev)
	}
	if i.Go != "" {
		meta = append(meta, i.Go)
	}
	s := "ufi " + i.Version
	if len(meta) > 0 {
		s += " (" + strings.Join(meta, ", ") + ")"
	}
	return s + fmt.Sprintf("\nUniFi Network Integration API: built for %s, tested with %s",
		i.API.BuiltFor, strings.Join(i.API.TestedWith, ", "))
}
