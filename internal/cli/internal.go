package cli

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laraande/ufi/internal/unifi"
)

// Commands in this file read the network app's classic, undocumented API
// (unifi.InternalBasePath). They are grouped separately in --help.

const internalGroup = "internal"

const internalNote = `This command uses the network app's undocumented internal API
(/proxy/network/api), not the Integration API. Its fields are not
published and can change with any UniFi Network release. Secret fields in
its responses are replaced with "REDACTED".`

// internalSite resolves the site and checks it has the internal reference
// (e.g. "default") that the classic API names sites by.
func internalSite(ctx context.Context, g *globals, c *unifi.Client) (unifi.Site, error) {
	site, err := g.resolveSite(ctx, c)
	if err != nil {
		return site, err
	}
	if strings.TrimSpace(site.InternalReference) == "" {
		return site, fmt.Errorf("site %s (%s) has no internalReference, which the internal API needs to name the site", site.Name, site.ID)
	}
	return site, nil
}

// lookup holds names that decorate internal API rows.
type lookup struct {
	clientNames map[string]string // by lower-case MAC, from the Integration API
	devices     map[string]unifi.StatDevice
}

func (l lookup) clientName(s unifi.StatClient) string {
	return cmp.Or(l.clientNames[strings.ToLower(s.MAC)], s.Name, s.Hostname, s.MAC)
}

func (l lookup) deviceName(mac string) string {
	if d, ok := l.devices[strings.ToLower(mac)]; ok && d.Name != "" {
		return d.Name
	}
	return mac
}

// clientNames maps MAC to the Integration API's client name. Names are only
// decoration, so a failure is a warning.
func clientNames(ctx context.Context, g *globals, c *unifi.Client, siteID string) map[string]string {
	names := map[string]string{}
	clients, err := c.ListClients(ctx, siteID, unifi.ListOptions{})
	if err != nil {
		_, _ = fmt.Fprintf(g.app.Err, "ufi: warning: client names unavailable: %v\n", err)
	}
	for _, cl := range clients {
		if cl.Name != "" {
			names[strings.ToLower(cl.MACAddress)] = cl.Name
		}
	}
	return names
}

func deviceMap(devs []unifi.StatDevice) map[string]unifi.StatDevice {
	m := make(map[string]unifi.StatDevice, len(devs))
	for _, d := range devs {
		m[strings.ToLower(d.MAC)] = d
	}
	return m
}

func trafficCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "traffic [client]",
		GroupID: internalGroup,
		Short:   "Per-client traffic and the switch port or AP each client is on",
		Long: `List connected clients with their traffic counters (since the client
connected) and current rates, busiest first. VIA is the switch and port a
wired client is plugged into, or the access point and SSID of a wireless one.

Give a client (name, hostname, IP or MAC; names also match by substring) to
show only matching clients, e.g. to find which switch port a host is on.

TX and RX are the controller's counters as reported. --json prints the
API's client objects unchanged, in API order.

` + internalNote,
		Example: `  ufi traffic
  ufi traffic chief                  # which switch port is "chief" on?
  ufi traffic 192.168.1.241 --json`,
		Args: argsBetween(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			site, err := internalSite(ctx, g, c)
			if err != nil {
				return err
			}
			sta, err := c.StatClients(ctx, site.InternalReference)
			if err != nil {
				return err
			}
			l := lookup{clientNames: clientNames(ctx, g, c, site.ID)}
			if len(args) == 1 {
				sta = slices.DeleteFunc(sta, func(s unifi.StatClient) bool { return !matchClient(s, l.clientName(s), args[0]) })
				if len(sta) == 0 {
					return usagef("no connected client matches %q (try 'ufi traffic' for the list)", args[0])
				}
			}
			if g.json {
				return printJSON(g.app.Out, sta)
			}
			devs, err := c.StatDevices(ctx, site.InternalReference)
			if err != nil {
				_, _ = fmt.Fprintf(g.app.Err, "ufi: warning: showing device MACs, device names unavailable: %v\n", err)
			}
			l.devices = deviceMap(devs)

			slices.SortStableFunc(sta, func(a, b unifi.StatClient) int {
				atx, arx, _, _ := a.Traffic()
				btx, brx, _, _ := b.Traffic()
				return cmp.Or(cmp.Compare(btx+brx, atx+arx), compareNames(l.clientName(a), l.clientName(b)))
			})
			rows := make([][]string, 0, len(sta))
			for _, s := range sta {
				tx, rx, txr, rxr := s.Traffic()
				rows = append(rows, []string{
					l.clientName(s), s.IP, s.Network, via(s, l),
					bytesIEC(tx), bytesIEC(rx), bitRate(txr), bitRate(rxr), s.MAC,
				})
			}
			return printTable(g.app.Out, []string{"NAME", "IP", "NETWORK", "VIA", "TX", "RX", "TX RATE", "RX RATE", "MAC"}, rows)
		},
	}
}

// via describes where a client is connected.
func via(s unifi.StatClient, l lookup) string {
	switch {
	case s.IsWired && s.SwitchMAC != "":
		return fmt.Sprintf("%s port %s", l.deviceName(s.SwitchMAC), num(s.SwitchPort))
	case !s.IsWired && s.APMAC != "":
		if s.ESSID != "" {
			return fmt.Sprintf("%s (%s)", l.deviceName(s.APMAC), s.ESSID)
		}
		return l.deviceName(s.APMAC)
	case s.LastUplinkMAC != "":
		return l.deviceName(s.LastUplinkMAC)
	}
	return ""
}

func matchClient(s unifi.StatClient, name, want string) bool {
	want = strings.TrimSpace(want)
	if strings.EqualFold(s.IP, want) || strings.EqualFold(s.MAC, want) {
		return true
	}
	lw := strings.ToLower(want)
	return strings.Contains(strings.ToLower(name), lw) || strings.Contains(strings.ToLower(s.Hostname), lw)
}

func portsCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "ports [device]",
		GroupID: internalGroup,
		Short:   "Switch and gateway ports: link, connected clients, traffic, errors",
		Long: `List the ports of every device that has a port table (switches and the
gateway), with link speed, the wired clients seen on each port, byte
counters, errors, drops and PoE power. TX is what the device sent out of the
port. Counters are cumulative since the device last restarted.

Give a device (name, model or MAC; names also match by substring) to show
only its ports.

--json prints one object per port: {device, port, clients}, where port is
the API's port object unchanged.

` + internalNote,
		Example: `  ufi ports
  ufi ports "office switch"
  ufi ports --json | jq '.[] | select(.port.rx_errors > 0)'`,
		Args: argsBetween(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			site, err := internalSite(ctx, g, c)
			if err != nil {
				return err
			}
			devs, err := c.StatDevices(ctx, site.InternalReference)
			if err != nil {
				return err
			}
			devs = slices.DeleteFunc(devs, func(d unifi.StatDevice) bool { return len(d.PortTable) == 0 })
			if len(args) == 1 {
				devs = slices.DeleteFunc(devs, func(d unifi.StatDevice) bool { return !matchDevice(d, args[0]) })
				if len(devs) == 0 {
					return usagef("no device with ports matches %q (try 'ufi ports' for the list)", args[0])
				}
			}
			sta, err := c.StatClients(ctx, site.InternalReference)
			if err != nil {
				_, _ = fmt.Fprintf(g.app.Err, "ufi: warning: connected clients unavailable: %v\n", err)
			}
			l := lookup{clientNames: clientNames(ctx, g, c, site.ID)}
			onPort := map[string][]unifi.StatClient{}
			for _, s := range sta {
				if s.IsWired && s.SwitchMAC != "" {
					k := portKey(s.SwitchMAC, s.SwitchPort)
					onPort[k] = append(onPort[k], s)
				}
			}

			slices.SortStableFunc(devs, func(a, b unifi.StatDevice) int {
				return compareNames(cmp.Or(a.Name, a.MAC), cmp.Or(b.Name, b.MAC))
			})
			type portJSON struct {
				Device  map[string]string   `json:"device"`
				Port    unifi.Port          `json:"port"`
				Clients []map[string]string `json:"clients"`
			}
			var out []portJSON
			var rows [][]string
			for _, d := range devs {
				ports := slices.Clone(d.PortTable)
				slices.SortStableFunc(ports, func(a, b unifi.Port) int { return cmp.Compare(a.Index, b.Index) })
				for _, p := range ports {
					clients := onPort[portKey(d.MAC, p.Index)]
					slices.SortStableFunc(clients, func(a, b unifi.StatClient) int { return compareNames(l.clientName(a), l.clientName(b)) })
					names := make([]string, 0, len(clients)+1)
					cj := make([]map[string]string, 0, len(clients))
					if p.IsUplink {
						names = append(names, "(uplink)")
					}
					for _, s := range clients {
						names = append(names, l.clientName(s))
						cj = append(cj, map[string]string{"mac": s.MAC, "name": l.clientName(s), "ip": s.IP})
					}
					out = append(out, portJSON{
						Device:  map[string]string{"mac": d.MAC, "name": d.Name, "model": d.Model},
						Port:    p,
						Clients: cj,
					})
					rows = append(rows, []string{
						cmp.Or(d.Name, d.MAC), num(p.Index), p.Name, link(p), truncate(strings.Join(names, ", "), 40),
						bytesIEC(float64(p.TxBytes)), bytesIEC(float64(p.RxBytes)),
						num(p.TxErrors + p.RxErrors), num(p.TxDropped + p.RxDropped), watts(p.PoEPower),
					})
				}
			}
			if g.json {
				if out == nil {
					out = []portJSON{}
				}
				return printJSON(g.app.Out, out)
			}
			return printTable(g.app.Out, []string{"DEVICE", "PORT", "NAME", "LINK", "CLIENTS", "TX", "RX", "ERRORS", "DROPS", "POE"}, rows)
		},
	}
}

func portKey(mac string, idx unifi.Num) string {
	return strings.ToLower(mac) + "#" + num(idx)
}

func matchDevice(d unifi.StatDevice, want string) bool {
	want = strings.TrimSpace(want)
	if strings.EqualFold(d.MAC, want) || strings.EqualFold(d.Model, want) {
		return true
	}
	return strings.Contains(strings.ToLower(d.Name), strings.ToLower(want))
}

// link shows a port's state: its speed when up, else down or disabled.
func link(p unifi.Port) string {
	switch {
	case !p.Enabled:
		return "disabled"
	case !p.Up:
		return "down"
	case p.Speed >= 1000:
		return num(p.Speed/1000) + "G"
	case p.Speed > 0:
		return num(p.Speed) + "M"
	}
	return "up"
}

func healthCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "health",
		GroupID: internalGroup,
		Short:   "Site health: status and throughput of WAN, internet, LAN, WiFi, VPN",
		Long: `Show the status of each subsystem (wan, www, lan, wlan, vpn) with its
user count and current throughput. For www, DETAIL has the latency and the
last speed test (down/up); for wan, the WAN IP.

--json prints the API's objects unchanged.

` + internalNote,
		Example: `  ufi health
  ufi health --json | jq '.[] | select(.status != "ok")'`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			site, err := internalSite(ctx, g, c)
			if err != nil {
				return err
			}
			hs, err := c.Health(ctx, site.InternalReference)
			if err != nil {
				return err
			}
			if g.json {
				return printJSON(g.app.Out, hs)
			}
			rows := make([][]string, 0, len(hs))
			for _, h := range hs {
				users := ""
				if h.Subsystem == "lan" || h.Subsystem == "wlan" {
					users = num(h.NumUser)
				}
				rows = append(rows, []string{
					h.Subsystem, h.Status, users, bitRate(float64(h.TxRate)), bitRate(float64(h.RxRate)), healthDetail(h),
				})
			}
			return printTable(g.app.Out, []string{"SUBSYSTEM", "STATUS", "USERS", "TX RATE", "RX RATE", "DETAIL"}, rows)
		},
	}
}

func healthDetail(h unifi.Health) string {
	switch h.Subsystem {
	case "www":
		var parts []string
		if h.Latency > 0 {
			parts = append(parts, "latency "+num(h.Latency)+" ms")
		}
		if h.XputDown > 0 || h.XputUp > 0 {
			parts = append(parts, fmt.Sprintf("speed test %s/%s Mb/s", oneDecimal(float64(h.XputDown)), oneDecimal(float64(h.XputUp))))
		}
		return strings.Join(parts, ", ")
	case "wan":
		if h.WANIP != "" {
			return "WAN IP " + h.WANIP
		}
	}
	return ""
}

func internalAPICmd(g *globals) *cobra.Command {
	return alwaysJSON(&cobra.Command{
		Use:     "internal-api <path>",
		Aliases: []string{"internal-get"},
		GroupID: internalGroup,
		Short:   "GET a statistics path (s/{site}/stat/...) of the internal API",
		Long: `Raw escape hatch for the internal API: GET a path relative to
/proxy/network/api and pretty-print the response, which is always JSON
(--json has no effect). "{site}" is replaced with the selected site's
internal reference (e.g. "default"), which is what this
API uses instead of the site id.

Only statistics paths (s/{site}/stat/...) are allowed. Configuration paths
(rest/..., get/...) hold WiFi passphrases and other credentials, so ufi
refuses them, and it replaces secret fields (x_authkey, x_passphrase,
tokens, passwords, keys) with "REDACTED" in every internal API response.

Only GET is possible, and ufi never logs in with a password, so endpoints
that need POST (such as stat/report) are not available.

` + internalNote,
		Example: `  ufi internal-api 's/{site}/stat/health'
  ufi internal-api 's/{site}/stat/sta'
  ufi internal-api 's/{site}/stat/device'`,
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			if _, _, err := unifi.CleanInternalPath(path); err != nil { // "{site}" is a valid segment
				return usageError{err}
			}
			ctx := cmd.Context()
			c, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if strings.Contains(path, "{site}") {
				site, err := internalSite(ctx, g, c)
				if err != nil {
					return err
				}
				path = strings.ReplaceAll(path, "{site}", url.PathEscape(site.InternalReference))
			}
			body, err := c.GetInternalRaw(ctx, path, nil)
			if err != nil {
				return err
			}
			return printRawJSON(g.app.Out, body)
		},
	}, g)
}

// num formats a number without a fraction when it is whole.
func num(n unifi.Num) string {
	return strconv.FormatFloat(float64(n), 'f', -1, 64)
}

func oneDecimal(f float64) string {
	return strconv.FormatFloat(f, 'f', 1, 64)
}

// bytesIEC formats a byte count with binary units: 0 B, 512 B, 1.5 KiB, 2.0 GiB.
// The unit is chosen after rounding, so 1048575 is "1.0 MiB", not "1024.0 KiB".
func bytesIEC(b float64) string {
	b = math.Max(b, 0)
	if math.Round(b) < 1024 {
		return strconv.FormatFloat(b, 'f', 0, 64) + " B"
	}
	return scaled(b, 1024, []string{"KiB", "MiB", "GiB", "TiB", "PiB"})
}

// bitRate formats bytes per second as bits per second with SI units.
func bitRate(bytesPerSec float64) string {
	bits := bytesPerSec * 8
	switch {
	case bits <= 0:
		return "0 b/s"
	case math.Round(bits) < 1000:
		return strconv.FormatFloat(bits, 'f', 0, 64) + " b/s"
	}
	return scaled(bits, 1000, []string{"kb/s", "Mb/s", "Gb/s", "Tb/s"})
}

// scaled divides v (at least step once rounded) by step until it shows
// below step with one decimal, and labels it with the matching unit.
func scaled(v, step float64, units []string) string {
	v /= step
	i := 0
	for i < len(units)-1 && math.Round(v*10)/10 >= step {
		v /= step
		i++
	}
	return oneDecimal(v) + " " + units[i]
}

func watts(w unifi.Num) string {
	if w <= 0 {
		return ""
	}
	return strconv.FormatFloat(float64(w), 'f', 1, 64) + " W"
}
