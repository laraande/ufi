package unifi_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/laraande/ufi/internal/unifi"
	"github.com/laraande/ufi/internal/unifitest"
)

// specGETs is every GET path in the v11.0.97 OpenAPI spec
// (developer.ui.com/network/v11.0.97/openapi.json), without the /v1/ prefix.
var specGETs = []string{
	"countries",
	"dpi/applications",
	"dpi/categories",
	"info",
	"pending-devices",
	"sites",
	"sites/{siteId}/acl-rules",
	"sites/{siteId}/acl-rules/ordering",
	"sites/{siteId}/acl-rules/{aclRuleId}",
	"sites/{siteId}/clients",
	"sites/{siteId}/clients/{clientId}",
	"sites/{siteId}/device-tags",
	"sites/{siteId}/devices",
	"sites/{siteId}/devices/{deviceId}",
	"sites/{siteId}/devices/{deviceId}/statistics/latest",
	"sites/{siteId}/dns/policies",
	"sites/{siteId}/dns/policies/{dnsPolicyId}",
	"sites/{siteId}/firewall/policies",
	"sites/{siteId}/firewall/policies/ordering",
	"sites/{siteId}/firewall/policies/{firewallPolicyId}",
	"sites/{siteId}/firewall/zones",
	"sites/{siteId}/firewall/zones/{firewallZoneId}",
	"sites/{siteId}/hotspot/vouchers",
	"sites/{siteId}/hotspot/vouchers/{voucherId}",
	"sites/{siteId}/networks",
	"sites/{siteId}/networks/{networkId}",
	"sites/{siteId}/networks/{networkId}/references",
	"sites/{siteId}/radius/profiles",
	"sites/{siteId}/switching/lags",
	"sites/{siteId}/switching/lags/{lagId}",
	"sites/{siteId}/switching/mc-lag-domains",
	"sites/{siteId}/switching/mc-lag-domains/{mcLagDomainId}",
	"sites/{siteId}/switching/switch-stacks",
	"sites/{siteId}/switching/switch-stacks/{switchStackId}",
	"sites/{siteId}/traffic-matching-lists",
	"sites/{siteId}/traffic-matching-lists/{trafficMatchingListId}",
	"sites/{siteId}/vpn/servers",
	"sites/{siteId}/vpn/site-to-site-tunnels",
	"sites/{siteId}/wans",
	"sites/{siteId}/wifi/broadcasts",
	"sites/{siteId}/wifi/broadcasts/{wifiBroadcastId}",
}

var itemParam = regexp.MustCompile(`\{[a-zA-Z]+Id\}`)

func TestRegistryCoversSpec(t *testing.T) {
	t.Parallel()
	var want []string
	for _, p := range specGETs {
		// Normalize every non-site path parameter to {id}.
		want = append(want, itemParam.ReplaceAllStringFunc(p, func(m string) string {
			if m == "{siteId}" {
				return m
			}
			return "{id}"
		}))
	}
	var got []string
	for i := range unifi.Resources {
		got = append(got, unifi.Resources[i].GETPaths()...)
	}
	slices.Sort(want)
	slices.Sort(got)
	if len(want) != 41 {
		t.Fatalf("spec list has %d entries, want 41", len(want))
	}
	if !slices.Equal(got, want) {
		for _, p := range want {
			if !slices.Contains(got, p) {
				t.Errorf("registry is missing %s", p)
			}
		}
		for _, p := range got {
			if !slices.Contains(want, p) {
				t.Errorf("registry has %s, which is not a GET in the spec", p)
			}
		}
	}
}

func TestRegistryInvariants(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for i := range unifi.Resources {
		r := &unifi.Resources[i]
		for _, n := range append([]string{r.Name}, r.Aliases...) {
			if n != strings.ToLower(n) {
				t.Errorf("%s: name %q must be lower case", r.Name, n)
			}
			if prev, dup := seen[n]; dup {
				t.Errorf("name %q used by %s and %s", n, prev, r.Name)
			}
			seen[n] = r.Name
		}
		if r.Summary == "" {
			t.Errorf("%s: missing summary", r.Name)
		}
		if strings.HasPrefix(r.Path, "/") || strings.Contains(r.Path, "{id}") {
			t.Errorf("%s: bad path %q", r.Name, r.Path)
		}
		if r.SiteScoped() != strings.HasPrefix(r.Path, "sites/{siteId}/") {
			t.Errorf("%s: {siteId} must only appear as sites/{siteId}/", r.Name)
		}
		if len(r.Subs) > 0 && !r.Detail {
			t.Errorf("%s: sub-reads need a detail endpoint", r.Name)
		}
		lp := r.ListPath("S")
		if strings.ContainsAny(lp, "{}") {
			t.Errorf("%s: placeholder left in %q", r.Name, lp)
		}
		if _, _, err := unifi.CleanPath(lp); err != nil {
			t.Errorf("%s: %v", r.Name, err)
		}
		if got, err := unifi.LookupResource(strings.ToUpper(r.Name)); err != nil || got != r {
			t.Errorf("LookupResource(%s) = %v, %v", r.Name, got, err)
		}
	}
	if _, err := unifi.LookupResource("routes"); !errors.Is(err, unifi.ErrUnknownResource) {
		t.Errorf("unknown resource: %v", err)
	}
}

func TestItemPath(t *testing.T) {
	t.Parallel()
	dev, _ := unifi.LookupResource("devices")
	if p, err := dev.ItemPath("site 1", "dev/1", ""); err != nil || p != "sites/site%201/devices/dev%2F1" {
		t.Errorf("ItemPath = %q, %v", p, err)
	}
	if p, err := dev.ItemPath("s", "d", "stats"); err != nil || p != "sites/s/devices/d/statistics/latest" {
		t.Errorf("ItemPath stats = %q, %v", p, err)
	}
	if _, err := dev.ItemPath("s", "d", "nope"); err == nil || !strings.Contains(err.Error(), "stats") {
		t.Errorf("bad sub err = %v", err)
	}
	if _, err := dev.ItemPath("s", " ", ""); err == nil {
		t.Error("empty id accepted")
	}
	if got := unifi.SitePath("a/b?c", "devices"); got != "sites/a%2Fb%3Fc/devices" {
		t.Errorf("SitePath = %q", got)
	}
	if got, want := unifi.SitePath("s 1", "devices"), func() string { r, _ := unifi.LookupResource("devices"); return r.ListPath("s 1") }(); got != want {
		t.Errorf("SitePath %q and ListPath %q disagree", got, want)
	}
	wans, _ := unifi.LookupResource("wans")
	if _, err := wans.ItemPath("s", "x", ""); err == nil {
		t.Error("wans has no detail endpoint")
	}
}

// TestEveryResourceReadsWithGET walks every registry endpoint against the fake
// server with synthetic data and checks that only GETs were sent.
func TestEveryResourceReadsWithGET(t *testing.T) {
	t.Parallel()
	srv := unifitest.New(t)
	c := srv.Client(t)
	ctx := t.Context()
	for i := range unifi.Resources {
		r := &unifi.Resources[i]
		lp := r.ListPath(srv.SiteID)
		if r.Paged {
			if r.Name != "sites" && r.Name != "devices" && r.Name != "clients" {
				srv.SetList(lp, map[string]any{"id": "x1", "name": r.Name + "-1"}, map[string]any{"id": "x2", "name": r.Name + "-2"})
			}
			items, err := unifi.ListAll[json.RawMessage](ctx, c, lp, unifi.ListOptions{PageSize: 1})
			if err != nil || len(items) == 0 {
				t.Errorf("%s: list = %d items, %v", r.Name, len(items), err)
			}
		} else {
			srv.SetObject(lp, map[string]any{"ok": true})
			if _, err := c.GetRaw(ctx, lp, nil); err != nil {
				t.Errorf("%s: %v", r.Name, err)
			}
		}
		if r.Detail {
			for _, sub := range append([]string{""}, r.SubNames()...) {
				p, err := r.ItemPath(srv.SiteID, "x1", sub)
				if err != nil {
					t.Fatal(err)
				}
				srv.SetObject(p, map[string]any{"id": "x1"})
				if _, err := c.GetRaw(ctx, p, nil); err != nil {
					t.Errorf("%s %s: %v", r.Name, sub, err)
				}
			}
		}
	}
	for _, req := range srv.Requests() {
		if req.Method != http.MethodGet {
			t.Fatalf("non-GET request sent: %+v", req)
		}
	}
}
