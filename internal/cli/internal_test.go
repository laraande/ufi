package cli_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/cli"
	"github.com/laraande/ufi/internal/unifitest"
)

const (
	officeSwitch = "00:00:5e:00:53:10"
	flexSwitch   = "00:00:5e:00:53:11"
	livingAP     = "00:00:5e:00:53:20"
)

// Synthetic internal API data, shaped after real stat/sta, stat/device and
// stat/health responses (Network 11.0.104). Not real gateway output. Two
// clients use fixture MACs so their names come from the Integration API.
var (
	statSta = []any{
		map[string]any{ // client-3 in clients.json
			"mac": "02:00:00:00:00:03", "hostname": "pi-chief", "ip": "10.0.2.241", "is_wired": true,
			"network": "Default", "sw_mac": officeSwitch, "sw_port": 2, "last_uplink_mac": officeSwitch,
			"wired-tx_bytes": 5 << 30, "wired-rx_bytes": 300 << 20, "wired-tx_bytes-r": 125000.5, "wired-rx_bytes-r": 1500,
		},
		map[string]any{ // no Integration name: falls back to hostname
			"mac": "00:00:5e:00:53:31", "hostname": "lab01", "ip": "10.0.4.103", "is_wired": true,
			"network": "Lab", "sw_mac": flexSwitch, "sw_port": 1, "last_uplink_mac": flexSwitch,
			"wired-tx_bytes": 1 << 20, "wired-rx_bytes": 2048, "wired-tx_bytes-r": 0, "wired-rx_bytes-r": 0,
		},
		map[string]any{ // client-2 in clients.json
			"mac": "02:00:00:00:00:02", "hostname": "phone", "ip": "10.0.1.50", "is_wired": false,
			"network": "Default", "essid": "Home", "ap_mac": livingAP, "last_uplink_mac": livingAP,
			"tx_bytes": 40 << 20, "rx_bytes": 8 << 20, "tx_bytes-r": 2500000, "rx_bytes-r": 31.25,
		},
		map[string]any{ // no names at all, unknown AP
			"mac": "00:00:5e:00:53:32", "ip": "10.0.1.51", "is_wired": false, "network": "IoT",
			"ap_mac": "00:00:5e:00:53:99", "tx_bytes": 0, "rx_bytes": 0,
		},
	}
	statDevice = []any{
		map[string]any{
			"mac": officeSwitch, "name": "Office Switch", "model": "US8P60", "type": "usw",
			"port_table": []any{
				map[string]any{"port_idx": 2, "name": "Port 2", "up": true, "enable": true, "speed": 1000,
					"tx_bytes": 5 << 30, "rx_bytes": 300 << 20, "tx_errors": 0, "rx_errors": 3, "tx_dropped": 7, "rx_dropped": 0,
					"poe_power": "2.34"},
				map[string]any{"port_idx": 1, "name": "Uplink", "up": true, "enable": true, "speed": 10000, "is_uplink": true,
					"tx_bytes": 9 << 30, "rx_bytes": 12 << 30, "poe_power": ""},
				map[string]any{"port_idx": 3, "name": "Port 3", "up": false, "enable": true, "speed": 0},
				map[string]any{"port_idx": 4, "name": "Port 4", "up": false, "enable": false},
			},
		},
		map[string]any{
			"mac": flexSwitch, "name": "Switch Flex XG", "model": "USFXG", "type": "usw",
			"port_table": []any{
				map[string]any{"port_idx": 1, "name": "Port 1", "up": true, "enable": true, "speed": 100,
					"tx_bytes": 1 << 20, "rx_bytes": 2048},
			},
		},
		map[string]any{"mac": livingAP, "name": "Living Room AP", "model": "U7PG2", "type": "uap"},
	}
	statHealth = []any{
		map[string]any{"subsystem": "wlan", "status": "warning", "num_user": 18, "tx_bytes-r": 2500000, "rx_bytes-r": 40000},
		map[string]any{"subsystem": "wan", "status": "ok", "wan_ip": "192.0.2.10", "tx_bytes-r": 12000, "rx_bytes-r": 900000},
		map[string]any{"subsystem": "www", "status": "ok", "latency": 12, "xput_down": 941.23, "xput_up": 40.5,
			"tx_bytes-r": 12000, "rx_bytes-r": 900000},
		map[string]any{"subsystem": "lan", "status": "ok", "num_user": 3, "tx_bytes-r": 0, "rx_bytes-r": 0},
		map[string]any{"subsystem": "vpn", "status": "ok"},
	}
)

func envelope(data []any) map[string]any {
	return map[string]any{"meta": map[string]any{"rc": "ok"}, "data": data}
}

func internalServer(t *testing.T) *unifitest.Server {
	t.Helper()
	srv := unifitest.New(t)
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/sta", envelope(statSta))
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/device", envelope(statDevice))
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/health", envelope(statHealth))
	return srv
}

func TestInternalGoldenTables(t *testing.T) {
	t.Parallel()
	srv := internalServer(t)
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"traffic", []string{"traffic"}},
		{"traffic-match", []string{"traffic", "CLIENT-3"}},
		{"ports", []string{"ports"}},
		{"ports-match", []string{"ports", "flex"}},
		{"ports-json", []string{"ports", "flex", "--json"}},
		{"health", []string{"health"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := run(t, srv, tc.args...)
			if r.code != cli.ExitOK {
				t.Fatalf("exit %d: %s", r.code, r.err)
			}
			if r.err != "" {
				t.Errorf("unexpected stderr: %s", r.err)
			}
			golden(t, tc.name, r.out)
		})
	}
}

func TestInternalJSONIsUnchangedAPIData(t *testing.T) {
	t.Parallel()
	srv := internalServer(t)
	for _, tc := range []struct {
		args []string
		want []any
	}{
		{[]string{"traffic", "--json"}, statSta},
		{[]string{"health", "--json"}, statHealth},
		{[]string{"traffic", "10.0.4.103", "--json"}, statSta[1:2]},
	} {
		r := run(t, srv, tc.args...)
		if r.code != 0 {
			t.Fatalf("%v: exit %d: %s", tc.args, r.code, r.err)
		}
		var got []any
		if err := json.Unmarshal([]byte(r.out), &got); err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(tc.want)
		var wantAny []any
		_ = json.Unmarshal(want, &wantAny)
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(wantAny)
		if string(gb) != string(wb) {
			t.Errorf("%v:\n got %s\nwant %s", tc.args, gb, wb)
		}
	}
}

func TestTrafficMatching(t *testing.T) {
	t.Parallel()
	srv := internalServer(t)
	for _, tc := range []struct {
		want, host string
	}{
		{"10.0.2.241", "pi-chief"},        // IP
		{"02:00:00:00:00:03", "pi-chief"}, // MAC
		{"chief", "pi-chief"},             // hostname substring
		{"lab", "lab01"},
	} {
		r := run(t, srv, "traffic", tc.want, "--json")
		var got []map[string]any
		if err := json.Unmarshal([]byte(r.out), &got); err != nil || len(got) != 1 || got[0]["hostname"] != tc.host {
			t.Errorf("traffic %s: code %d, %v, %s", tc.want, r.code, got, r.err)
		}
	}
	if r := run(t, srv, "traffic", "nobody"); r.code != cli.ExitUsage || !strings.Contains(r.err, "no connected client matches") {
		t.Errorf("no match: code %d, err %q", r.code, r.err)
	}
	if r := run(t, srv, "ports", "nothing"); r.code != cli.ExitUsage {
		t.Errorf("ports no match: code %d, err %q", r.code, r.err)
	}
}

func TestInternalErrors(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/sta", envelope(statSta))
	srv.Handle(unifitest.InternalPrefix+"s/default/stat/device", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"meta":{"rc":"error","msg":"api.err.LoginRequired"},"data":[]}`))
	})
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/health",
		map[string]any{"meta": map[string]any{"rc": "error", "msg": "api.err.NoSiteContext"}, "data": []any{}})

	// Device names only decorate traffic: warn and show MACs.
	r := run(t, srv, "traffic")
	if r.code != 0 || !strings.Contains(r.err, "device names unavailable") || !strings.Contains(r.out, officeSwitch+" port 2") {
		t.Errorf("traffic with device error: code %d\nout %s\nerr %s", r.code, r.out, r.err)
	}
	// ports needs the devices.
	if r := run(t, srv, "ports"); r.code != cli.ExitAPI || !strings.Contains(r.err, "[api.err.LoginRequired]") {
		t.Errorf("ports 401: code %d, err %q", r.code, r.err)
	}
	// rc != ok inside a 200 is an API error too.
	if r := run(t, srv, "health"); r.code != cli.ExitAPI || !strings.Contains(r.err, "api.err.NoSiteContext") {
		t.Errorf("health rc error: code %d, err %q", r.code, r.err)
	}
	for _, req := range srv.Requests() {
		if req.Method != http.MethodGet {
			t.Errorf("non-GET request %+v", req)
		}
	}
}

func TestInternalOddData(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/sta", envelope(nil))
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/device", envelope([]any{
		map[string]any{"mac": "00:00:5e:00:53:40", "name": "", "model": "USW", "port_table": []any{
			// A value that is not a number must not hide the other ports.
			map[string]any{"port_idx": 1, "up": true, "enable": true, "speed": 1000, "poe_power": "N/A", "rx_errors": true},
			map[string]any{"port_idx": 2, "up": true, "enable": true, "speed": "1000", "tx_bytes": 2048},
		}},
	}))
	r := run(t, srv, "ports")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	lines := strings.Split(strings.TrimSpace(r.out), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[1], "00:00:5e:00:53:40") || !strings.Contains(lines[2], "2.0 KiB") {
		t.Errorf("unnamed device should show its MAC, and both ports should be listed:\n%s", r.out)
	}
}

func TestInternalSiteWithoutReference(t *testing.T) {
	t.Parallel()
	srv := internalServer(t)
	srv.SetList("sites", map[string]any{"id": srv.SiteID, "name": "Default"})
	for _, args := range [][]string{{"traffic"}, {"ports"}, {"health"}, {"internal-api", "s/{site}/stat/sta"}} {
		r := run(t, srv, args...)
		if r.code != cli.ExitAPI || !strings.Contains(r.err, "has no internalReference") {
			t.Errorf("%v: code %d, err %q", args, r.code, r.err)
		}
	}
	// A path without {site} does not need it.
	if r := run(t, srv, "internal-api", "s/default/stat/health"); r.code != 0 {
		t.Errorf("internal-api without {site}: code %d, err %q", r.code, r.err)
	}
}

func TestInternalAPI(t *testing.T) {
	t.Parallel()
	srv := internalServer(t)
	r := run(t, srv, "internal-api", "s/{site}/stat/health")
	if r.code != 0 || !strings.Contains(r.out, `"subsystem": "wan"`) {
		t.Errorf("health: code %d, out %q, err %q", r.code, r.out, r.err)
	}
	var paths []string
	for _, req := range srv.Requests() {
		paths = append(paths, req.Path)
	}
	if !slices.Contains(paths, unifitest.InternalPrefix+"s/default/stat/health") {
		t.Errorf("{site} not replaced by the internal reference: %v", paths)
	}
	if r := run(t, srv, "internal-api", "s/{site}/stat/nothing"); r.code != cli.ExitAPI {
		t.Errorf("404: code %d, err %q", r.code, r.err)
	}
	if r := run(t, srv, "internal-api", "../integration/v1/sites"); r.code != cli.ExitUsage {
		t.Errorf("bad path: code %d, err %q", r.code, r.err)
	}
	if r := run(t, srv, "internal-api", "https://gw/x"); r.code != cli.ExitUsage || !strings.Contains(r.err, "/proxy/network/api") {
		t.Errorf("URL: code %d, err %q", r.code, r.err)
	}
	// Configuration paths hold credentials and are refused before any request.
	before := len(srv.Requests())
	for _, p := range []string{"s/{site}/rest/wlanconf", "s/{site}/get/setting/mgmt", "s/{site}/stat/../rest/wlanconf"} {
		if r := run(t, srv, "internal-api", p); r.code != cli.ExitUsage || !strings.Contains(r.err, `"`+p+`"`) {
			t.Errorf("%s: code %d, err %q", p, r.code, r.err)
		}
	}
	if n := len(srv.Requests()); n != before {
		t.Errorf("refused paths sent %d requests", n-before)
	}
	help := run(t, srv, "--help").out
	i, j := strings.Index(help, "Integration API commands:"), strings.Index(help, "Internal API commands")
	if i < 0 || j < i || !strings.Contains(help[j:], "traffic") || strings.Contains(help[i:j], "traffic") {
		t.Errorf("internal commands must be listed in their own group:\n%s", help)
	}
}
