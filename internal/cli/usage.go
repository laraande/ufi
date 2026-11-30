package cli

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

// ref is a named API object in network-usage output.
type ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type networkUsage struct {
	Network struct {
		ref
		VLAN    any  `json:"vlanId"`
		Default bool `json:"default"`
	} `json:"network"`
	Zone             *ref  `json:"zone"`
	SSIDs            []ref `json:"ssids"`
	FirewallPolicies struct {
		AsSource      int `json:"asSource"`
		AsDestination int `json:"asDestination"`
	} `json:"firewallPolicies"`
}

func networkUsageCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "network-usage",
		Aliases: []string{"net-usage"},
		Short:   "Show what uses each network: firewall zone, SSIDs, policies",
		Long: `For each network (VLAN), show its firewall zone, the SSIDs that put clients
on it, and how many firewall policies have its zone as source or
destination.

This is built from the networks, wifi, firewall-zones and firewall-policies
endpoints. It stands in for 'ufi show networks <id> references', which
returns HTTP 500 on UniFi Network 11.0.104. It covers SSIDs, zones and
policies, not every kind of reference.

An SSID on the "native" network counts toward the default network.

--json prints ufi's own shape, one object per network:
{network: {id, name, vlanId, default}, zone, ssids: [{id, name}],
firewallPolicies: {asSource, asDestination}}.`,
		Example: `  ufi network-usage
  ufi network-usage --json | jq '.[] | {name: .network.name, ssids: [.ssids[].name]}'`,
		Args: cobra.NoArgs,
		RunE: siteRun(g, func(ctx context.Context, c *unifi.Client, siteID string) error {
			list := func(name string) ([]object, error) {
				r, err := unifi.LookupResource(name)
				if err != nil {
					return nil, err
				}
				items, err := unifi.ListAll[json.RawMessage](ctx, c, r.ListPath(siteID), unifi.ListOptions{})
				if err != nil {
					return nil, err
				}
				return decodeObjects(items)
			}
			nets, err := list("networks")
			if err != nil {
				return err
			}
			wifis, err := list("wifi")
			if err != nil {
				return err
			}
			zones, err := list("firewall-zones")
			if err != nil {
				return err
			}
			policies, err := list("firewall-policies")
			if err != nil {
				return err
			}
			usage := buildUsage(nets, wifis, zones, policies)
			if g.json {
				return printJSON(g.app.Out, usage)
			}
			rows := make([][]string, 0, len(usage))
			for _, u := range usage {
				zone := ""
				if u.Zone != nil {
					zone = u.Zone.Name
				}
				names := make([]string, 0, len(u.SSIDs))
				for _, s := range u.SSIDs {
					names = append(names, s.Name)
				}
				rows = append(rows, []string{
					u.Network.Name, cell(u.Network.VLAN), zone, strings.Join(names, ","),
					strconv.Itoa(u.FirewallPolicies.AsSource), strconv.Itoa(u.FirewallPolicies.AsDestination),
				})
			}
			return printTable(g.app.Out, []string{"NETWORK", "VLAN", "ZONE", "SSIDS", "POLICIES FROM ZONE", "POLICIES TO ZONE"}, rows)
		}),
	}
}

func buildUsage(nets, wifis, zones, policies []object) []networkUsage {
	sortObjects(nets, "vlanId", "name")
	zoneByNet := map[string]ref{}
	zoneByID := map[string]ref{}
	for _, z := range zones {
		zr := ref{ID: cell(z["id"]), Name: cell(z["name"])}
		zoneByID[zr.ID] = zr
		if ids, ok := z["networkIds"].([]any); ok {
			for _, id := range ids {
				zoneByNet[cell(id)] = zr
			}
		}
	}
	fromZone, toZone := map[string]int{}, map[string]int{}
	for _, p := range policies {
		fromZone[cell(field(p, "source.zoneId"))]++
		toZone[cell(field(p, "destination.zoneId"))]++
	}

	out := make([]networkUsage, 0, len(nets))
	for _, n := range nets {
		var u networkUsage
		u.Network.ID, u.Network.Name = cell(n["id"]), cell(n["name"])
		u.Network.VLAN = n["vlanId"]
		u.Network.Default, _ = n["default"].(bool)

		if z, ok := zoneByNet[u.Network.ID]; ok {
			u.Zone = &z
		} else if z, ok := zoneByID[cell(n["zoneId"])]; ok {
			u.Zone = &z
		}
		if u.Zone != nil {
			u.FirewallPolicies.AsSource = fromZone[u.Zone.ID]
			u.FirewallPolicies.AsDestination = toZone[u.Zone.ID]
		}

		u.SSIDs = []ref{}
		for _, w := range wifis {
			netID := cell(field(w, "network.networkId"))
			native := cell(field(w, "network.type")) == "NATIVE"
			if netID == u.Network.ID || (native && netID == "" && u.Network.Default) {
				u.SSIDs = append(u.SSIDs, ref{ID: cell(w["id"]), Name: cell(w["name"])})
			}
		}
		slices.SortFunc(u.SSIDs, func(a, b ref) int { return strings.Compare(a.Name, b.Name) })
		out = append(out, u)
	}
	return out
}
