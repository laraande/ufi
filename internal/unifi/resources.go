package unifi

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// ErrUnknownResource means a resource name is not in the registry.
var ErrUnknownResource = errors.New("unknown resource")

// Column is a table column: a header and a dotted JSON path into an object,
// e.g. "securityConfiguration.type".
type Column struct {
	Header string
	Field  string
}

// Resource describes one read-only collection or object of the Integration
// API. Together, the registry's resources cover every GET endpoint of the
// API version ufi targets (see APIVersion).
type Resource struct {
	// Name is the CLI name; Aliases are accepted too.
	Name    string
	Aliases []string
	// Summary is a one-line description for help output.
	Summary string
	// Path is relative to the v1 base. Site-scoped paths contain "{siteId}".
	Path string
	// Paged is true for list endpoints that use the page envelope.
	Paged bool
	// Detail is true when Path + "/{id}" returns a single item.
	Detail bool
	// Subs maps a sub-read name to the path after Path + "/{id}/".
	Subs map[string]string
	// Params are required query parameters.
	Params []string
	// Columns for tables. Empty means pick columns from the data.
	Columns []Column
}

// APIVersion is the UniFi Network application version the registry was
// built from (developer.ui.com/network/v11.0.97).
const APIVersion = "11.0.97"

// TestedWith lists the UniFi Network versions ufi has been checked against
// live (ufi config --check and the main commands). Add a version only after
// such a check, never from release notes. README's Compatibility section
// must list the same versions (TestCompatibilityDocs).
var TestedWith = []string{"11.0.104"}

const sitePlaceholder = "{siteId}"

// SiteScoped reports whether the resource lives under a site.
func (r *Resource) SiteScoped() bool { return strings.Contains(r.Path, sitePlaceholder) }

// ListPath returns the collection (or singleton) path for a site.
func (r *Resource) ListPath(siteID string) string {
	return strings.ReplaceAll(r.Path, sitePlaceholder, url.PathEscape(siteID))
}

// ItemPath returns the path of one item, or of one of its sub-reads.
func (r *Resource) ItemPath(siteID, id, sub string) (string, error) {
	if !r.Detail {
		return "", fmt.Errorf("%s has no detail endpoint", r.Name)
	}
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("%s: empty id", r.Name)
	}
	p := r.ListPath(siteID) + "/" + url.PathEscape(id)
	if sub == "" {
		return p, nil
	}
	rest, ok := r.Subs[sub]
	if !ok {
		return "", fmt.Errorf("%s has no %q sub-resource (have: %s)", r.Name, sub, strings.Join(r.SubNames(), ", "))
	}
	return p + "/" + rest, nil
}

// SubNames returns the sorted sub-read names.
func (r *Resource) SubNames() []string {
	names := make([]string, 0, len(r.Subs))
	for k := range r.Subs {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

// GETPaths returns every GET path this resource covers, with "{id}" for the
// item id, e.g. "sites/{siteId}/networks/{id}/references".
func (r *Resource) GETPaths() []string {
	out := []string{r.Path}
	if r.Detail {
		item := r.Path + "/{id}"
		out = append(out, item)
		for _, n := range r.SubNames() {
			out = append(out, item+"/"+r.Subs[n])
		}
	}
	return out
}

// Resources lists every read-only endpoint group, in display order.
var Resources = []Resource{
	{Name: "info", Summary: "Network application info (version)", Path: "info"},
	{Name: "sites", Summary: "Local sites", Path: "sites", Paged: true,
		Columns: []Column{{"NAME", "name"}, {"REF", "internalReference"}, {"ID", "id"}}},
	{Name: "devices", Summary: "Adopted devices; detail has ports and radios", Path: "sites/{siteId}/devices", Paged: true, Detail: true,
		Subs: map[string]string{"stats": "statistics/latest"}},
	{Name: "pending-devices", Summary: "Devices pending adoption", Path: "pending-devices", Paged: true},
	{Name: "clients", Summary: "Connected clients", Path: "sites/{siteId}/clients", Paged: true, Detail: true},
	{Name: "networks", Aliases: []string{"vlans"}, Summary: "Networks and VLANs; detail has subnets and DHCP",
		Path: "sites/{siteId}/networks", Paged: true, Detail: true,
		Subs:    map[string]string{"references": "references"},
		Columns: []Column{{"NAME", "name"}, {"VLAN", "vlanId"}, {"MANAGEMENT", "management"}, {"ENABLED", "enabled"}, {"DEFAULT", "default"}, {"ID", "id"}}},
	{Name: "wifi", Aliases: []string{"wifi-broadcasts", "ssids", "wlans"}, Summary: "WiFi broadcasts (SSIDs)",
		Path: "sites/{siteId}/wifi/broadcasts", Paged: true, Detail: true,
		Columns: []Column{{"NAME", "name"}, {"TYPE", "type"}, {"SECURITY", "securityConfiguration.type"}, {"NETWORK", "network"}, {"ENABLED", "enabled"}, {"ID", "id"}}},
	{Name: "wans", Summary: "WAN interfaces", Path: "sites/{siteId}/wans", Paged: true},
	{Name: "firewall-zones", Aliases: []string{"zones"}, Summary: "Firewall zones and their networks",
		Path: "sites/{siteId}/firewall/zones", Paged: true, Detail: true,
		Columns: []Column{{"NAME", "name"}, {"NETWORKS", "networkIds"}, {"ORIGIN", "metadata.origin"}, {"ID", "id"}}},
	{Name: "firewall-policies", Aliases: []string{"policies"}, Summary: "Zone-based firewall policies",
		Path: "sites/{siteId}/firewall/policies", Paged: true, Detail: true,
		Columns: []Column{{"INDEX", "index"}, {"NAME", "name"}, {"ACTION", "action.type"}, {"SRC ZONE", "source.zoneId"}, {"DST ZONE", "destination.zoneId"}, {"ENABLED", "enabled"}, {"ID", "id"}}},
	{Name: "firewall-policy-ordering", Summary: "Policy order between two zones",
		Path:   "sites/{siteId}/firewall/policies/ordering",
		Params: []string{"sourceFirewallZoneId", "destinationFirewallZoneId"}},
	{Name: "acl-rules", Summary: "Switch ACL rules", Path: "sites/{siteId}/acl-rules", Paged: true, Detail: true},
	{Name: "acl-rule-ordering", Summary: "ACL rule order", Path: "sites/{siteId}/acl-rules/ordering"},
	{Name: "dns-policies", Summary: "DNS policies (local records, forwarding)", Path: "sites/{siteId}/dns/policies", Paged: true, Detail: true},
	{Name: "traffic-matching-lists", Summary: "Traffic matching lists (IP/port/domain groups)", Path: "sites/{siteId}/traffic-matching-lists", Paged: true, Detail: true},
	{Name: "vpn-servers", Summary: "VPN servers", Path: "sites/{siteId}/vpn/servers", Paged: true},
	{Name: "vpn-tunnels", Aliases: []string{"site-to-site-tunnels"}, Summary: "Site-to-site VPN tunnels", Path: "sites/{siteId}/vpn/site-to-site-tunnels", Paged: true},
	{Name: "radius-profiles", Summary: "RADIUS profiles", Path: "sites/{siteId}/radius/profiles", Paged: true},
	{Name: "device-tags", Summary: "Device tags", Path: "sites/{siteId}/device-tags", Paged: true},
	{Name: "lags", Summary: "Switch link aggregation groups", Path: "sites/{siteId}/switching/lags", Paged: true, Detail: true},
	{Name: "mc-lag-domains", Summary: "Multi-chassis LAG domains", Path: "sites/{siteId}/switching/mc-lag-domains", Paged: true, Detail: true},
	{Name: "switch-stacks", Summary: "Switch stacks", Path: "sites/{siteId}/switching/switch-stacks", Paged: true, Detail: true},
	{Name: "hotspot-vouchers", Aliases: []string{"vouchers"}, Summary: "Hotspot vouchers", Path: "sites/{siteId}/hotspot/vouchers", Paged: true, Detail: true},
	{Name: "dpi-categories", Summary: "DPI application categories", Path: "dpi/categories", Paged: true},
	{Name: "dpi-applications", Summary: "DPI applications", Path: "dpi/applications", Paged: true},
	{Name: "countries", Summary: "Country codes", Path: "countries", Paged: true},
}

// LookupResource finds a resource by name or alias (case-insensitive).
func LookupResource(name string) (*Resource, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	for i := range Resources {
		r := &Resources[i]
		if r.Name == n || slices.Contains(r.Aliases, n) {
			return r, nil
		}
	}
	return nil, fmt.Errorf("%w %q; run 'ufi resources' for the list", ErrUnknownResource, name)
}
