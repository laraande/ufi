package unifi_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestGetInternalRaw(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	keys := make(chan string, 1)
	srv.Handle(unifitest.InternalPrefix+"s/default/stat/sta", func(w http.ResponseWriter, r *http.Request) {
		keys <- r.Header.Get("X-API-Key")
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[{"mac":"00:00:5e:00:53:01","tx_bytes":1}]}`))
	})
	c := srv.Client(t)
	body, err := c.GetInternalRaw(t.Context(), "s/default/stat/sta", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"data":[{"mac":"00:00:5e:00:53:01","tx_bytes":1}],"meta":{"rc":"ok"}}`; string(body) != want {
		t.Errorf("body = %s", body)
	}
	if k := <-keys; k != unifitest.APIKey {
		t.Errorf("X-API-Key = %q", k)
	}
}

func TestGetInternalRawErrors(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Handle(unifitest.InternalPrefix+"s/default/stat/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"meta":{"rc":"error","msg":"api.err.LoginRequired"},"data":[]}`))
	})
	c := srv.Client(t)
	_, err := c.GetInternalRaw(t.Context(), "s/default/stat/health", nil)
	var apiErr *unifi.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("err = %v, want 401 APIError", err)
	}
	for _, p := range []string{"../integration/v1/sites", "s/%2e%2e/stat", "https://example.com/x"} {
		if _, err := c.GetInternalRaw(t.Context(), p, nil); !errors.Is(err, unifi.ErrBadPath) {
			t.Errorf("%s: err = %v, want ErrBadPath", p, err)
		}
	}
	for _, r := range srv.Requests() {
		if r.Method != http.MethodGet || r.Path != unifitest.InternalPrefix+"s/default/stat/health" {
			t.Errorf("unexpected request %+v", r)
		}
	}
}

func TestNum(t *testing.T) {
	t.Parallel()
	var v struct {
		A, B, C, D, E unifi.Num
	}
	if err := json.Unmarshal([]byte(`{"A":1.5,"B":"2.34","C":"","D":null,"E":7}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != 1.5 || v.B != 2.34 || v.C != 0 || v.D != 0 || v.E != 7 {
		t.Errorf("got %+v", v)
	}
	// Odd values from an undocumented API decode as 0 instead of failing
	// the whole response.
	var odd []unifi.Num
	if err := json.Unmarshal([]byte(`["N/A", true, {"x":1}, [1], "-", "NaN", "1e999", 3]`), &odd); err != nil {
		t.Fatal(err)
	}
	for i, n := range odd[:7] {
		if n != 0 {
			t.Errorf("odd[%d] = %v, want 0", i, n)
		}
	}
	if odd[7] != 3 {
		t.Errorf("odd[7] = %v, want 3", odd[7])
	}
}

func TestCleanInternalPath(t *testing.T) {
	t.Parallel()
	if p, _, err := unifi.CleanInternalPath("/s/default/stat/sta?within=1"); err != nil || p != "s/default/stat/sta" {
		t.Errorf("stat path: %q, %v", p, err)
	}
	// Only statistics: configuration (rest/...) holds credentials. A leading
	// v1/ is not stripped, so it is rejected rather than silently dropped.
	for _, p := range []string{"v1/s/default/stat/sta", "s/default/rest/wlanconf", "s/default/get/setting",
		"s/default/stat", "self", "s/default/cmd/devmgr", "stat/sta", "s/%73tat/stat/x/../../rest/user"} {
		if _, _, err := unifi.CleanInternalPath(p); !errors.Is(err, unifi.ErrBadPath) {
			t.Errorf("%s: err = %v, want ErrBadPath", p, err)
		}
	}
	if p, _, err := unifi.CleanPath("/v1/sites"); err != nil || p != "sites" {
		t.Errorf("v1/ is stripped for the Integration API: %q, %v", p, err)
	}
	_, _, err := unifi.CleanInternalPath("https://gw/proxy/network/api/s/default/stat/sta")
	if !errors.Is(err, unifi.ErrBadPath) || !strings.Contains(err.Error(), unifi.InternalBasePath) || strings.Contains(err.Error(), unifi.BasePath) {
		t.Errorf("URL error should name the internal base: %v", err)
	}
}

func TestInternalResponseTooLargeHint(t *testing.T) {
	restore := unifi.SetMaxBody(8) // not parallel: changes a package variable
	defer restore()
	srv := unifitest.New(t)
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/device", map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{"0123456789"}})
	c := srv.Client(t)
	_, err := c.GetInternalRaw(t.Context(), "s/default/stat/device", nil)
	if !errors.Is(err, unifi.ErrResponseTooLarge) || strings.Contains(err.Error(), "page size") {
		t.Errorf("internal API has no paging; err = %v", err)
	}
}

func TestStatClientTraffic(t *testing.T) {
	t.Parallel()
	var wired, wifi unifi.StatClient
	_ = json.Unmarshal([]byte(`{"is_wired":true,"tx_bytes":1,"wired-tx_bytes":10,"wired-rx_bytes":20,"wired-tx_bytes-r":3,"wired-rx_bytes-r":4,"x":1}`), &wired)
	_ = json.Unmarshal([]byte(`{"is_wired":false,"tx_bytes":1,"rx_bytes":2,"tx_bytes-r":0.5,"rx_bytes-r":0.25}`), &wifi)
	if tx, rx, txr, rxr := wired.Traffic(); tx != 10 || rx != 20 || txr != 3 || rxr != 4 {
		t.Errorf("wired = %v %v %v %v", tx, rx, txr, rxr)
	}
	if tx, rx, txr, rxr := wifi.Traffic(); tx != 1 || rx != 2 || txr != 0.5 || rxr != 0.25 {
		t.Errorf("wireless = %v %v %v %v", tx, rx, txr, rxr)
	}
	if b, _ := json.Marshal(wired); !strings.Contains(string(b), `"x":1`) {
		t.Errorf("unknown field dropped: %s", b)
	}
}

func TestGetInternalEnvelope(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.SetObject(unifitest.InternalPrefix+"s/site%201/stat/health", map[string]any{"meta": map[string]any{"rc": "ok"}})
	srv.SetObject(unifitest.InternalPrefix+"s/default/stat/health", map[string]any{"meta": map[string]any{"rc": "error", "msg": "api.err.Invalid"}})
	c := srv.Client(t)
	hs, err := c.Health(t.Context(), "site 1") // escaped site reference, missing data
	if err != nil || hs == nil || len(hs) != 0 {
		t.Errorf("Health = %v, %v", hs, err)
	}
	if _, err := c.Health(t.Context(), "default"); !errors.Is(err, unifi.ErrInternalAPI) || !strings.Contains(err.Error(), "api.err.Invalid") {
		t.Errorf("rc error = %v", err)
	}
}

func TestGetInternalRawRedactsSecrets(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	srv.Handle(unifitest.InternalPrefix+"s/default/stat/device", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"meta":{"rc":"ok"},"data":[{"mac":"m","x_authkey":"s1","x_vwirekey":"s2",
			"config_network":{"x_ssh_password":"s3","ip":"10.0.0.1"},"guest_token":"s4","syslog_key":"s5",
			"x_unset":"","x_null":null,"x_obj":{"a":"s6"},"keys":["kept"],"monkey":"kept","privateKey":"s8","radius_credential":"s9","apikey":"s10","sshkey":"s11","APIKEY":"s12","hotkey":"kept","tx_bytes":12345678901234567890,
			"port_table":[{"x_secret":"s7","name":"Port 1"}]}]}`))
	})
	c := srv.Client(t)
	body, err := c.GetInternalRaw(t.Context(), "s/default/stat/device", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9", "s10", "s11", "s12"} {
		if strings.Contains(string(body), `"`+secret+`"`) {
			t.Errorf("secret %s not redacted: %s", secret, body)
		}
	}
	for _, kept := range []string{`"ip":"10.0.0.1"`, `"keys":["kept"]`, `"monkey":"kept"`, `"x_unset":""`, `"x_null":null`,
		`"tx_bytes":12345678901234567890`, `"name":"Port 1"`, `"x_authkey":"REDACTED"`} {
		if !strings.Contains(string(body), kept) {
			t.Errorf("want %s in %s", kept, body)
		}
	}
	// The typed readers see the redacted data too.
	devs, err := c.StatDevices(t.Context(), "default")
	if err != nil || len(devs) != 1 || strings.Contains(string(devs[0].Raw), `"s1"`) {
		t.Errorf("StatDevices = %v, %v", devs, err)
	}
}
