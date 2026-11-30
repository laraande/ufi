package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

var update = flag.Bool("update", false, "rewrite golden files")

type result struct {
	out, err string
	code     int
}

func run(t *testing.T, srv *unifitest.Server, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	app := &cli.App{
		NewClient: func(context.Context, func(string) string, time.Duration, ...unifi.Option) (*unifi.Client, error) {
			if srv == nil {
				return nil, unifi.ErrMissingHost
			}
			return srv.Client(t), nil
		},
		Out: &out,
		Err: &errb,
	}
	code := cli.Execute(t.Context(), app, args)
	return result{out.String(), errb.String(), code}
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/cli -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s mismatch (run go test ./internal/cli -update to accept)\n--- got\n%s\n--- want\n%s", name, got, want)
	}
}

// addSynthetic serves made-up data for resources without fixtures. Values
// are shaped after the v11.0.97 spec; they are not real gateway output.
func addSynthetic(srv *unifitest.Server) {
	site := "sites/" + srv.SiteID + "/"
	srv.SetList(site+"networks",
		map[string]any{"id": "n2", "name": "IoT", "vlanId": 20, "management": "GATEWAY", "enabled": true, "default": false, "metadata": map[string]any{"origin": "USER_DEFINED"}},
		map[string]any{"id": "n1", "name": "Default", "vlanId": 1, "management": "GATEWAY", "enabled": true, "default": true, "metadata": map[string]any{"origin": "SYSTEM_DEFINED"}},
		map[string]any{"id": "n3", "name": "Lab", "vlanId": 30, "management": "SWITCH", "enabled": false, "default": false, "metadata": map[string]any{"origin": "USER_DEFINED"}},
	)
	srv.SetObject(site+"networks/n1", map[string]any{"id": "n1", "name": "Default", "vlanId": 1, "management": "GATEWAY", "enabled": true, "default": true, "zoneId": "z-int",
		"ipv4Configuration": map[string]any{"hostIpAddress": "10.0.1.1", "prefixLength": 24, "dhcpConfiguration": map[string]any{"mode": "SERVER"}}})
	srv.SetObject(site+"networks/n2", map[string]any{"id": "n2", "name": "IoT", "vlanId": 20, "management": "GATEWAY", "enabled": true, "default": false, "zoneId": "z-iot",
		"ipv4Configuration": map[string]any{"hostIpAddress": "10.0.20.1", "prefixLength": 24, "dhcpConfiguration": map[string]any{"mode": "SERVER"}}})
	srv.SetObject(site+"networks/n3", map[string]any{"id": "n3", "name": "Lab", "vlanId": 30, "management": "SWITCH", "enabled": false, "default": false})
	srv.SetObject(site+"networks/n2/references", map[string]any{"referenceResources": []any{}})

	srv.SetList(site+"wifi/broadcasts",
		map[string]any{"id": "w2", "name": "things", "type": "STANDARD", "enabled": true,
			"network": map[string]any{"type": "SPECIFIC", "networkId": "n2"}, "securityConfiguration": map[string]any{"type": "WPA2_PERSONAL"}},
		map[string]any{"id": "w1", "name": "home", "type": "STANDARD", "enabled": true,
			"network": map[string]any{"type": "NATIVE"}, "securityConfiguration": map[string]any{"type": "WPA2_WPA3_PERSONAL"}},
	)
	srv.SetList(site+"firewall/zones",
		map[string]any{"id": "z-int", "name": "Internal", "networkIds": []any{"n1"}, "metadata": map[string]any{"origin": "SYSTEM_DEFINED"}},
		map[string]any{"id": "z-iot", "name": "IoT", "networkIds": []any{"n2", "n3"}, "metadata": map[string]any{"origin": "USER_DEFINED"}},
	)
	srv.SetList(site+"firewall/policies",
		map[string]any{"id": "p1", "index": 1, "name": "iot to lan", "enabled": true, "action": map[string]any{"type": "BLOCK"},
			"source": map[string]any{"zoneId": "z-iot"}, "destination": map[string]any{"zoneId": "z-int"}},
		map[string]any{"id": "p2", "index": 2, "name": "lan to iot", "enabled": true, "action": map[string]any{"type": "ALLOW"},
			"source": map[string]any{"zoneId": "z-int"}, "destination": map[string]any{"zoneId": "z-iot"}},
		map[string]any{"id": "p3", "index": 3, "name": "iot dns", "enabled": true, "action": map[string]any{"type": "ALLOW"},
			"source": map[string]any{"zoneId": "z-iot"}, "destination": map[string]any{"zoneId": "z-ext"}},
	)
	srv.SetList("countries",
		map[string]any{"code": "US", "name": "United States"},
		map[string]any{"code": "NO", "name": "Norway"},
	)
	srv.SetObject("info", map[string]any{"applicationVersion": unifi.APIVersion})
	srv.SetObject(site+"devices/00000000-0000-4000-8000-000000000016/statistics/latest", map[string]any{"uptimeSec": 1000, "cpuUtilizationPct": 3.5})
}

func TestGoldenTables(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	addSynthetic(srv)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"sites", []string{"sites"}},
		{"devices", []string{"devices"}},
		{"clients", []string{"clients"}},
		{"networks", []string{"networks"}},
		{"wifi", []string{"wifi"}},
		{"network-usage", []string{"network-usage"}},
		{"network-usage-json", []string{"network-usage", "--json"}},
		{"resources", []string{"resources"}},
		{"list-firewall-zones", []string{"list", "zones"}},
		{"list-countries", []string{"list", "countries"}},
		{"list-info", []string{"list", "info"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := run(t, srv, tc.args...)
			if r.code != cli.ExitOK {
				t.Fatalf("exit %d: %s", r.code, r.err)
			}
			golden(t, tc.name, r.out)
		})
	}
}

// fixtureByID maps each fixture item's id to its decoded object.
func fixtureByID(t *testing.T, name string) map[string]any {
	t.Helper()
	var p unifi.Page[map[string]any]
	if err := json.Unmarshal(unifitest.Fixture(t, name), &p); err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	for _, o := range p.Data {
		m[o["id"].(string)] = o
	}
	return m
}

func TestJSONOutputIsUnchangedAPIData(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	for _, tc := range []struct{ cmd, fixture string }{
		{"sites", "sites.json"},
		{"devices", "devices.json"},
		{"clients", "clients.json"},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			t.Parallel()
			r := run(t, srv, tc.cmd, "--json")
			if r.code != 0 {
				t.Fatalf("exit %d: %s", r.code, r.err)
			}
			var got []map[string]any
			if err := json.Unmarshal([]byte(r.out), &got); err != nil {
				t.Fatalf("--json output is not a JSON array: %v\n%s", err, r.out)
			}
			want := fixtureByID(t, tc.fixture)
			if len(got) != len(want) {
				t.Fatalf("got %d items, want %d", len(got), len(want))
			}
			for _, o := range got {
				if !reflect.DeepEqual(o, want[o["id"].(string)]) {
					t.Errorf("item %v differs from fixture", o["id"])
				}
			}
		})
	}
	for _, args := range [][]string{{"resources", "--json"}, {"list", "clients", "--json"}, {"get", "sites"}, {"show", "devices", "00000000-0000-4000-8000-000000000016", "stats"}} {
		if args[0] == "show" {
			addSynthetic(srv)
		}
		r := run(t, srv, args...)
		if r.code != 0 || !json.Valid([]byte(r.out)) {
			t.Errorf("%v: exit %d, valid JSON %v: %s", args, r.code, json.Valid([]byte(r.out)), r.err)
		}
	}
}

func TestJSONKeepsAPIOrder(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	for _, tc := range []struct{ cmd, fixture string }{{"clients", "clients.json"}, {"devices", "devices.json"}} {
		var want unifi.Page[struct {
			ID string `json:"id"`
		}]
		if err := json.Unmarshal(unifitest.Fixture(t, tc.fixture), &want); err != nil {
			t.Fatal(err)
		}
		r := run(t, srv, tc.cmd, "--json")
		var got []struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal([]byte(r.out), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want.Data) {
			t.Errorf("%s --json is not in API order", tc.cmd)
		}
	}
}

func TestClientsWithoutDeviceNames(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Handle("sites/"+srv.SiteID+"/devices", func(w http.ResponseWriter, _ *http.Request) {
		unifitest.Error(w, http.StatusInternalServerError, "api.unexpected-error", "Unexpected error")
	})
	r := run(t, srv, "clients")
	if r.code != cli.ExitOK {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	if !strings.Contains(r.err, "warning") || !strings.Contains(r.out, "00000000-0000-4000-8000-000000000002") {
		t.Fatalf("want a warning and uplink ids\nstdout: %s\nstderr: %s", r.out, r.err)
	}
	if strings.Count(r.out, "\n") != 23 {
		t.Errorf("want header + 22 rows, got:\n%s", r.out)
	}
}

func TestSiteSelection(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	for _, site := range []string{"", "default", "Default", srv.SiteID} {
		r := run(t, srv, "devices", "--site", site)
		if r.code != 0 || !strings.Contains(r.out, "device-1") {
			t.Errorf("--site %q: exit %d %s", site, r.code, r.err)
		}
	}
	r := run(t, srv, "devices", "--site", "garage")
	if r.code != cli.ExitUsage || !strings.Contains(r.err, "garage") {
		t.Errorf("unknown site: exit %d %s", r.code, r.err)
	}

	multi := unifitest.New(t)
	multi.SetList("sites",
		map[string]any{"id": multi.SiteID, "internalReference": "default", "name": "Default"},
		map[string]any{"id": "00000000-0000-4000-8000-0000000000ff", "internalReference": "cabin", "name": "Cabin"},
	)
	r = run(t, multi, "clients")
	if r.code != cli.ExitUsage || !strings.Contains(r.err, "--site") {
		t.Errorf("ambiguous site: exit %d %s", r.code, r.err)
	}
	r = run(t, multi, "clients", "--site", "default")
	if r.code != 0 {
		t.Errorf("multi --site default: exit %d %s", r.code, r.err)
	}
}

func TestExitCodes(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	addSynthetic(srv)
	srv.Handle("sites/"+srv.SiteID+"/wans", func(w http.ResponseWriter, _ *http.Request) {
		unifitest.Error(w, http.StatusUnauthorized, "api.authentication.missing-credentials", "nope")
	})
	tests := []struct {
		name string
		srv  *unifitest.Server
		args []string
		want int
	}{
		{"ok", srv, []string{"sites"}, cli.ExitOK},
		{"help", srv, []string{"--help"}, cli.ExitOK},
		{"no args shows help", srv, nil, cli.ExitOK},
		{"unknown command", srv, []string{"bogus"}, cli.ExitUsage},
		{"unknown flag", srv, []string{"sites", "--nope"}, cli.ExitUsage},
		{"extra args", srv, []string{"sites", "x"}, cli.ExitUsage},
		{"show missing id", srv, []string{"show", "devices"}, cli.ExitUsage},
		{"unknown resource", srv, []string{"list", "routes"}, cli.ExitUsage},
		{"no detail endpoint", srv, []string{"show", "wans", "x"}, cli.ExitUsage},
		{"unknown sub", srv, []string{"show", "devices", "x", "ports"}, cli.ExitUsage},
		{"missing param", srv, []string{"list", "firewall-policy-ordering"}, cli.ExitUsage},
		{"bad param", srv, []string{"list", "firewall-policy-ordering", "--param", "x"}, cli.ExitUsage},
		{"filter on singleton", srv, []string{"list", "info", "--filter", "x"}, cli.ExitUsage},
		{"get absolute url", srv, []string{"get", "https://example.com/x"}, cli.ExitUsage},
		{"get dotdot", srv, []string{"get", "sites/../x"}, cli.ExitUsage},
		{"api 401", srv, []string{"list", "wans"}, cli.ExitAPI},
		{"api 404", srv, []string{"show", "devices", "no-such-device"}, cli.ExitAPI},
		{"get 404", srv, []string{"get", "nothing/here"}, cli.ExitAPI},
		{"config error", nil, []string{"sites"}, cli.ExitAPI},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := run(t, tt.srv, tt.args...)
			if r.code != tt.want {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.code, tt.want, r.out, r.err)
			}
			if tt.want != cli.ExitOK && !strings.HasPrefix(r.err, "ufi: ") {
				t.Errorf("stderr = %q, want a ufi: error line", r.err)
			}
		})
	}
}

func TestGetAndShowPaths(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	addSynthetic(srv)

	r := run(t, srv, "get", "/v1/sites/{siteId}/devices?limit=2")
	if r.code != 0 {
		t.Fatalf("exit %d %s", r.code, r.err)
	}
	var page unifi.Page[json.RawMessage]
	if err := json.Unmarshal([]byte(r.out), &page); err != nil || page.Count != 2 || page.TotalCount != 7 {
		t.Fatalf("page = %+v, %v", page, err)
	}

	r = run(t, srv, "show", "vlans", "n2", "references")
	if r.code != 0 || !strings.Contains(r.out, "referenceResources") {
		t.Fatalf("show references: exit %d %s %s", r.code, r.out, r.err)
	}

	r = run(t, srv, "list", "firewall-policy-ordering", "--param", "sourceFirewallZoneId=z-int", "--param", "destinationFirewallZoneId=z-iot")
	if r.code != cli.ExitAPI { // not served by the fake; we only check the request
		t.Fatalf("exit %d", r.code)
	}
	last := srv.Requests()[len(srv.Requests())-1]
	if last.Path != "sites/"+srv.SiteID+"/firewall/policies/ordering" ||
		last.Query.Get("sourceFirewallZoneId") != "z-int" || last.Query.Get("destinationFirewallZoneId") != "z-iot" {
		t.Fatalf("request = %+v", last)
	}

	r = run(t, srv, "clients", "--filter", "type.eq('WIRED')")
	if r.code != 0 {
		t.Fatal(r.err)
	}
	found := false
	for _, req := range srv.Requests() {
		if strings.HasSuffix(req.Path, "/clients") && req.Query.Get("filter") == "type.eq('WIRED')" {
			found = true
		}
	}
	if !found {
		t.Error("--filter was not sent")
	}

	for _, req := range srv.Requests() {
		if req.Method != http.MethodGet {
			t.Fatalf("non-GET request: %+v", req)
		}
	}
}

// TestHelpText checks every command has a description and examples.
func TestHelpText(t *testing.T) {
	t.Parallel()
	root := cli.NewRootCmd(&cli.App{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" || c.Parent() != nil && c.Parent().Name() == "completion" {
			return
		}
		if c.Short == "" || c.Long == "" || c.Example == "" {
			t.Errorf("%s: needs Short, Long and Example", c.CommandPath())
		}
		if c.Runnable() && !c.HasExample() {
			t.Errorf("%s: no example", c.CommandPath())
		}
		if c.Flag("json") == nil {
			t.Errorf("%s: no --json flag", c.CommandPath())
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}
