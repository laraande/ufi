package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

const filterHelp = `API filter expression, e.g. "name.like('ap*')" or
"and(state.eq('ONLINE'), model.like('U7*'))". Strings use single quotes.
See https://developer.ui.com/network/v11.0.97/filtering`

// siteRun resolves the client and site, then calls fn.
func siteRun(g *globals, fn func(ctx context.Context, c *unifi.Client, siteID string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		c, err := g.client(cmd.Context())
		if err != nil {
			return err
		}
		siteID, err := g.siteID(cmd.Context(), c)
		if err != nil {
			return err
		}
		return fn(cmd.Context(), c, siteID)
	}
}

func sitesCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "sites",
		Short: "List sites",
		Long: `List the console's local sites.

Site-scoped commands need a site's id (a UUID). With a single site, ufi
picks it automatically; otherwise pass --site with an id, name or internal
reference shown here.`,
		Example: `  ufi sites
  ufi sites --json`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			sites, err := c.ListSites(cmd.Context())
			if err != nil {
				return err
			}
			if g.json {
				return printJSON(cmd.OutOrStdout(), sites)
			}
			rows := make([][]string, 0, len(sites))
			for _, s := range sites {
				rows = append(rows, []string{s.Name, s.InternalReference, s.ID})
			}
			return printTable(cmd.OutOrStdout(), []string{"NAME", "REF", "ID"}, rows)
		},
	}
}

func devicesCmd(g *globals) *cobra.Command {
	var filter string
	cmd := &cobra.Command{
		Use:     "devices",
		Aliases: []string{"device"},
		Short:   "List adopted devices (gateway, switches, access points)",
		Long: `List the site's adopted UniFi devices, sorted by name.

For a device's ports, radios and uplink use 'ufi show devices <id>'; for
live CPU, memory and uptime use 'ufi show devices <id> stats'.`,
		Example: `  ufi devices
  ufi devices --filter "state.eq('OFFLINE')"
  ufi devices --json | jq '.[] | {name, model, firmwareVersion}'
  ufi show devices <device-id>`,
		Args: noArgs,
		RunE: siteRun(g, func(ctx context.Context, c *unifi.Client, siteID string) error {
			devices, err := c.ListDevices(ctx, siteID, unifi.ListOptions{Filter: filter})
			if err != nil {
				return err
			}
			if g.json {
				return printJSON(g.app.Out, devices) // API order, unchanged
			}
			slices.SortStableFunc(devices, func(a, b unifi.Device) int { return compareNames(a.Name, b.Name) })
			rows := make([][]string, 0, len(devices))
			for _, d := range devices {
				rows = append(rows, []string{d.Name, d.Model, d.State, d.IPAddress, d.MACAddress, d.FirmwareVersion,
					strings.Join(d.Features, ","), d.ID})
			}
			return printTable(g.app.Out, []string{"NAME", "MODEL", "STATE", "IP", "MAC", "FIRMWARE", "FEATURES", "ID"}, rows)
		}),
	}
	cmd.Flags().StringVar(&filter, "filter", "", filterHelp)
	return cmd
}

func clientsCmd(g *globals) *cobra.Command {
	var filter string
	cmd := &cobra.Command{
		Use:     "clients",
		Aliases: []string{"client"},
		Short:   "List connected clients",
		Long: `List the clients connected to the site, sorted by name. UPLINK is the
name of the UniFi device the client is connected through.`,
		Example: `  ufi clients
  ufi clients --filter "type.eq('WIRED')"
  ufi clients --json | jq -r '.[] | select(.type=="WIRELESS") | .name'
  ufi show clients <client-id>`,
		Args: noArgs,
		RunE: siteRun(g, func(ctx context.Context, c *unifi.Client, siteID string) error {
			clients, err := c.ListClients(ctx, siteID, unifi.ListOptions{Filter: filter})
			if err != nil {
				return err
			}
			if g.json {
				return printJSON(g.app.Out, clients) // API order, unchanged
			}
			slices.SortStableFunc(clients, func(a, b unifi.NetClient) int { return compareNames(a.Name, b.Name) })
			// Device names only decorate the UPLINK column; show ids if
			// they can't be read rather than failing the whole command.
			devices, err := c.ListDevices(ctx, siteID, unifi.ListOptions{})
			if err != nil {
				_, _ = fmt.Fprintf(g.app.Err, "ufi: warning: showing uplink ids, device names unavailable: %v\n", err)
			}
			names := make(map[string]string, len(devices))
			for _, d := range devices {
				names[d.ID] = d.Name
			}
			rows := make([][]string, 0, len(clients))
			for _, cl := range clients {
				uplink := cmp.Or(names[cl.UplinkDeviceID], cl.UplinkDeviceID)
				connected := ""
				if !cl.ConnectedAt.IsZero() {
					connected = cl.ConnectedAt.UTC().Format(time.RFC3339)
				}
				rows = append(rows, []string{cl.Name, cl.Type, cl.IPAddress, cl.MACAddress, uplink, connected, cl.ID})
			}
			return printTable(g.app.Out, []string{"NAME", "TYPE", "IP", "MAC", "UPLINK", "CONNECTED", "ID"}, rows)
		}),
	}
	cmd.Flags().StringVar(&filter, "filter", "", filterHelp)
	return cmd
}

func networksCmd(g *globals) *cobra.Command {
	var filter string
	cmd := &cobra.Command{
		Use:     "networks",
		Aliases: []string{"vlans", "network"},
		Short:   "List networks and VLANs with their subnets",
		Long: `List the site's networks (VLANs). The list endpoint does not include
addressing, so ufi also reads each network's detail to show its gateway
address and prefix (SUBNET) and its DHCP mode.

--json prints the detail objects, which include IPv4/IPv6 and DHCP settings.
To see what uses a network (firewall zone, SSIDs, policies), use
'ufi network-usage'. ('ufi show networks <id> references' returns HTTP 500
on UniFi Network 11.0.104.)`,
		Example: `  ufi networks
  ufi networks --json | jq '.[] | {name, vlanId, ipv4Configuration}'
  ufi network-usage`,
		Args: noArgs,
		RunE: siteRun(g, func(ctx context.Context, c *unifi.Client, siteID string) error {
			res, _ := unifi.LookupResource("networks")
			list, err := unifi.ListAll[json.RawMessage](ctx, c, res.ListPath(siteID), unifi.ListOptions{Filter: filter})
			if err != nil {
				return err
			}
			details := make([]json.RawMessage, 0, len(list))
			for _, item := range list {
				var id struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(item, &id); err != nil {
					return err
				}
				p, err := res.ItemPath(siteID, id.ID, "")
				if err != nil {
					return err
				}
				body, err := c.GetRaw(ctx, p, nil)
				if err != nil {
					return fmt.Errorf("network %s detail: %w", id.ID, err)
				}
				details = append(details, body)
			}
			if g.json {
				return printJSON(g.app.Out, details)
			}
			objs, err := decodeObjects(details)
			if err != nil {
				return err
			}
			sortObjects(objs, "vlanId", "name")
			rows := make([][]string, 0, len(objs))
			for _, o := range objs {
				subnet := ""
				if ip := cell(field(o, "ipv4Configuration.hostIpAddress")); ip != "" {
					subnet = ip
					if pl := cell(field(o, "ipv4Configuration.prefixLength")); pl != "" {
						subnet += "/" + pl
					}
				}
				rows = append(rows, []string{
					cell(o["name"]), cell(o["vlanId"]), subnet,
					cell(field(o, "ipv4Configuration.dhcpConfiguration.mode")),
					cell(o["management"]), cell(o["zoneId"]), cell(o["enabled"]), cell(o["id"]),
				})
			}
			return printTable(g.app.Out, []string{"NAME", "VLAN", "SUBNET", "DHCP", "MANAGEMENT", "ZONE", "ENABLED", "ID"}, rows)
		}),
	}
	cmd.Flags().StringVar(&filter, "filter", "", filterHelp)
	return cmd
}

func wifiCmd(g *globals) *cobra.Command {
	var filter string
	cmd := &cobra.Command{
		Use:     "wifi",
		Aliases: []string{"ssids", "wlans"},
		Short:   "List WiFi broadcasts (SSIDs) and the network each one uses",
		Long: `List the site's WiFi broadcasts (SSIDs). NETWORK is the name of the network
(VLAN) the SSID puts clients on, or "native" for the default network.`,
		Example: `  ufi wifi
  ufi wifi --json
  ufi show wifi <broadcast-id>`,
		Args: noArgs,
		RunE: siteRun(g, func(ctx context.Context, c *unifi.Client, siteID string) error {
			res, _ := unifi.LookupResource("wifi")
			list, err := unifi.ListAll[json.RawMessage](ctx, c, res.ListPath(siteID), unifi.ListOptions{Filter: filter})
			if err != nil {
				return err
			}
			if g.json {
				return printJSON(g.app.Out, list)
			}
			objs, err := decodeObjects(list)
			if err != nil {
				return err
			}
			netRes, _ := unifi.LookupResource("networks")
			nets, err := unifi.ListAll[json.RawMessage](ctx, c, netRes.ListPath(siteID), unifi.ListOptions{})
			if err != nil {
				return err
			}
			netObjs, err := decodeObjects(nets)
			if err != nil {
				return err
			}
			netNames := map[string]string{}
			for _, n := range netObjs {
				netNames[cell(n["id"])] = cell(n["name"])
			}
			sortObjects(objs, "name")
			rows := make([][]string, 0, len(objs))
			for _, o := range objs {
				network := strings.ToLower(cell(field(o, "network.type")))
				if id := cell(field(o, "network.networkId")); id != "" {
					network = cmp.Or(netNames[id], id)
				}
				rows = append(rows, []string{
					cell(o["name"]), cell(o["type"]), cell(field(o, "securityConfiguration.type")),
					network, cell(o["enabled"]), cell(o["id"]),
				})
			}
			return printTable(g.app.Out, []string{"NAME", "TYPE", "SECURITY", "NETWORK", "ENABLED", "ID"}, rows)
		}),
	}
	cmd.Flags().StringVar(&filter, "filter", "", filterHelp)
	return cmd
}

// sortObjects sorts by the given fields; numbers numerically, missing last.
func sortObjects(objs []object, fields ...string) {
	slices.SortStableFunc(objs, func(a, b object) int {
		for _, f := range fields {
			av, bv := field(a, f), field(b, f)
			an, aNum := av.(float64)
			bn, bNum := bv.(float64)
			var c int
			switch {
			case aNum && bNum:
				c = cmp.Compare(an, bn)
			case aNum:
				c = -1
			case bNum:
				c = 1
			default:
				c = compareNames(cell(av), cell(bv))
			}
			if c != 0 {
				return c
			}
		}
		return 0
	})
}

// compareNames orders names case-insensitively, then by exact value.
func compareNames(a, b string) int {
	return cmp.Or(cmp.Compare(strings.ToLower(a), strings.ToLower(b)), cmp.Compare(a, b))
}
