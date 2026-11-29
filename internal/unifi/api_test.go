package unifi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

func TestListFixtures(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	c := srv.Client(t)
	ctx := t.Context()

	sites, err := c.ListSites(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) != 1 || sites[0].ID != srv.SiteID || sites[0].InternalReference != "default" {
		t.Fatalf("sites = %+v", sites)
	}

	devices, err := c.ListDevices(ctx, srv.SiteID, unifi.ListOptions{PageSize: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 7 {
		t.Fatalf("got %d devices, want 7", len(devices))
	}
	d := devices[0]
	if d.Model != "UniFi Dream Machine PRO SE" || d.State != "ONLINE" || !d.Supported ||
		len(d.Features) != 1 || d.Features[0] != "switching" {
		t.Fatalf("device[0] = %+v", d)
	}

	clients, err := c.ListClients(ctx, srv.SiteID, unifi.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 22 {
		t.Fatalf("got %d clients, want 22", len(clients))
	}
	wired := 0
	deviceIDs := map[string]bool{}
	for _, d := range devices {
		deviceIDs[d.ID] = true
	}
	for _, cl := range clients {
		if cl.Type == "WIRED" {
			wired++
		}
		if cl.ConnectedAt.IsZero() || cl.Access.Type == "" {
			t.Errorf("client %s: missing connectedAt/access: %+v", cl.Name, cl)
		}
		if !deviceIDs[cl.UplinkDeviceID] {
			t.Errorf("client %s: uplink %s is not a known device", cl.Name, cl.UplinkDeviceID)
		}
	}
	if wired != 3 {
		t.Errorf("wired = %d, want 3", wired)
	}
	if want := time.Date(2026, 11, 13, 11, 56, 27, 0, time.UTC); !clients[0].ConnectedAt.Equal(want) {
		t.Errorf("connectedAt = %v, want %v", clients[0].ConnectedAt, want)
	}
}

// TestModelsKeepUnknownFields checks that marshalling a typed model returns
// the original object, including fields the model does not know about.
func TestModelsKeepUnknownFields(t *testing.T) {
	t.Parallel()
	in := []byte(`{"id":"d1","name":"x","model":"m","futureField":{"a":[1,2]},"state":"ONLINE"}`)
	var d unifi.Device
	if err := json.Unmarshal(in, &d); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, in) {
		t.Fatalf("round trip:\n got %s\nwant %s", out, in)
	}

	// The fixtures round-trip byte-for-byte too (modulo indentation).
	for _, name := range []string{"sites.json", "devices.json", "clients.json"} {
		var raw unifi.Page[json.RawMessage]
		if err := json.Unmarshal(unifitest.Fixture(t, name), &raw); err != nil {
			t.Fatal(err)
		}
		for i, item := range raw.Data {
			var v json.Marshaler
			switch name {
			case "sites.json":
				var s unifi.Site
				err = json.Unmarshal(item, &s)
				v = s
			case "devices.json":
				var d unifi.Device
				err = json.Unmarshal(item, &d)
				v = d
			default:
				var c unifi.NetClient
				err = json.Unmarshal(item, &c)
				v = c
			}
			if err != nil {
				t.Fatalf("%s[%d]: %v", name, i, err)
			}
			got, _ := v.MarshalJSON()
			if !bytes.Equal(got, item) {
				t.Fatalf("%s[%d] did not round-trip", name, i)
			}
		}
	}

	// A zero value with no Raw falls back to the typed fields.
	b, err := json.Marshal(unifi.Site{ID: "s", Name: "n"})
	if err != nil || !strings.Contains(string(b), `"id":"s"`) {
		t.Fatalf("fallback marshal = %s, %v", b, err)
	}
}

func TestPickSite(t *testing.T) {
	t.Parallel()
	one := []unifi.Site{{ID: "11111111-aaaa", InternalReference: "default", Name: "Default"}}
	two := append([]unifi.Site{{ID: "22222222-bbbb", InternalReference: "cabin", Name: "Cabin"}}, one...)
	dup := []unifi.Site{{ID: "a", Name: "Same"}, {ID: "b", Name: "same"}}
	tests := []struct {
		name   string
		sites  []unifi.Site
		want   string
		wantID string
	}{
		{"only site", one, "", "11111111-aaaa"},
		{"by id", two, "22222222-BBBB", "22222222-bbbb"},
		{"by ref", two, "default", "11111111-aaaa"},
		{"by name", two, "cabin", "22222222-bbbb"},
		{"ambiguous default", two, "", ""},
		{"no sites", nil, "", ""},
		{"no match", two, "garage", ""},
		{"ambiguous name", dup, "same", ""},
		{"id beats ambiguity", dup, "b", "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := unifi.PickSite(tt.sites, tt.want)
			if tt.wantID == "" {
				if !errors.Is(err, unifi.ErrSiteSelection) {
					t.Fatalf("err = %v, want ErrSiteSelection", err)
				}
				return
			}
			if err != nil || got.ID != tt.wantID {
				t.Fatalf("got %+v, %v; want %s", got, err, tt.wantID)
			}
		})
	}
}

func TestResolveSiteFixture(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	s, err := srv.Client(t).ResolveSite(t.Context(), "")
	if err != nil || s.ID != srv.SiteID {
		t.Fatalf("ResolveSite = %+v, %v", s, err)
	}
}

func TestSiteScopedRoutesNeedUUID(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	_, err := srv.Client(t).ListDevices(t.Context(), "default", unifi.ListOptions{})
	var apiErr *unifi.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("err = %v, want 404 (site-scoped endpoints take the UUID)", err)
	}
}
