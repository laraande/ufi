package cli

import (
	"testing"

	"github.com/laraande/ufi/internal/unifi"
)

func TestFormatting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ got, want string }{
		{bytesIEC(0), "0 B"},
		{bytesIEC(1023), "1023 B"},
		{bytesIEC(1536), "1.5 KiB"},
		{bytesIEC(5 << 30), "5.0 GiB"},
		{bytesIEC(-1), "0 B"},
		{bytesIEC(1048575), "1.0 MiB"}, // not "1024.0 KiB"
		{bytesIEC(1048524), "1023.9 KiB"},
		{bytesIEC(1023.6), "1.0 KiB"},   // not "1024 B"
		{bitRate(124999.9), "1.0 Mb/s"}, // not "1000.0 kb/s"
		{bitRate(124.95), "1.0 kb/s"},
		{bitRate(1e15), "8000.0 Tb/s"}, // stays in the largest unit
		{bitRate(0), "0 b/s"},
		{bitRate(100), "800 b/s"},
		{bitRate(125000.5), "1.0 Mb/s"},
		{bitRate(2.5e9), "20.0 Gb/s"},
		{link(unifi.Port{Enabled: false, Up: true}), "disabled"},
		{link(unifi.Port{Enabled: true}), "down"},
		{link(unifi.Port{Enabled: true, Up: true, Speed: 2500}), "2.5G"},
		{link(unifi.Port{Enabled: true, Up: true, Speed: 100}), "100M"},
		{link(unifi.Port{Enabled: true, Up: true}), "up"},
		{watts(2.34), "2.3 W"},
		{watts(0), ""},
		{num(5), "5"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
