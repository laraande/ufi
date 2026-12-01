## ufi

Read-only explorer for a UniFi network

### Synopsis

ufi is a read-only explorer for a UniFi console (Dream Machine) through the
official UniFi Network Integration API (v1), plus traffic and port
statistics from the network app's undocumented internal API. It can never
change anything: every request goes through a transport that only allows
GET and HEAD.

Configuration comes from the environment:

  UFI_HOST         console URL, e.g. https://192.168.1.1 (--host overrides
                   it, and needs UFI_CERT_SHA256 or UFI_CA_FILE)
  UFI_CERT_SHA256  pin: SHA-256 fingerprint of the console's certificate,
                   for its self-signed default
  UFI_CA_FILE      or: PEM file of a private CA that signed it
                   (with neither, the system's CAs must trust it)

and the API key (UniFi Network > Settings > Control Plane > Integrations)
from exactly one of:

  UFI_API_KEY          the key itself
  UFI_API_KEY_FILE     a file that holds the key
  UFI_API_KEY_COMMAND  a command that prints the key
  the systemd credential "ufi-api-key", when none of these is set

'ufi config' shows what is in use; 'ufi config --help' has the details.

Get the fingerprint of a self-signed console with:

  openssl s_client -connect <gateway-ip>:443 </dev/null 2>/dev/null \
    | openssl x509 -noout -fingerprint -sha256

Output is a table by default. --json prints the API's objects unchanged
(in API order) for data commands (sites, devices, clients, networks, wifi,
list, traffic, health); a shape of ufi's own, described in each command's
help, for network-usage, ports, resources, config and version; and show,
api and internal-api always print JSON.
Site-scoped commands use --site (id, name or internal reference), or the only
site when there is exactly one.

Exit codes: 0 ok, 1 usage error, 2 API, auth, TLS, network, configuration or
local file error, 130 interrupted (Ctrl-C).

```
ufi [flags]
```

### Examples

```
  # Once: the gateway, its certificate, and where the key comes from
  # (any password manager or secrets agent)
  export UFI_HOST=https://192.168.1.1
  export UFI_CERT_SHA256=<fingerprint>
  export UFI_API_KEY_COMMAND='pass show unifi/api-key'
  ufi config --check

  ufi skill install                 # let Claude Code use ufi
  ufi sites
  ufi clients --json
  ufi networks
  ufi network-usage                 # zone, SSIDs and policies per VLAN
  ufi resources                     # everything ufi can read
  ufi list firewall-policies
  ufi show devices <device-id>
  ufi api sites/{siteId}/wans
```

### Options

```
      --debug              log each request and the console's version to stderr (or set UFI_DEBUG=1); never logs the API key
  -h, --help               help for ufi
      --host string        console URL, e.g. https://192.168.1.1 (overrides UFI_HOST)
      --json               print JSON instead of a table
      --site string        site id, name or internal reference (default: the only site)
      --timeout duration   per-request timeout (default 30s)
  -v, --version            print ufi's version and exit (as JSON with --json)
```

### SEE ALSO

* [ufi api](ufi_api.md)	 - GET any Integration API path (raw) and print the JSON
* [ufi clients](ufi_clients.md)	 - List connected clients
* [ufi completion](ufi_completion.md)	 - Generate the autocompletion script for the specified shell
* [ufi config](ufi_config.md)	 - Show where ufi gets its settings and API key, and test them
* [ufi devices](ufi_devices.md)	 - List adopted devices (gateway, switches, access points)
* [ufi health](ufi_health.md)	 - Site health: status and throughput of WAN, internet, LAN, WiFi, VPN
* [ufi internal-api](ufi_internal-api.md)	 - GET a statistics path (s/{site}/stat/...) of the internal API
* [ufi list](ufi_list.md)	 - List any resource (networks, firewall policies, WANs, ...)
* [ufi network-usage](ufi_network-usage.md)	 - Show what uses each network: firewall zone, SSIDs, policies
* [ufi networks](ufi_networks.md)	 - List networks and VLANs with their subnets
* [ufi ports](ufi_ports.md)	 - Switch and gateway ports: link, connected clients, traffic, errors
* [ufi resources](ufi_resources.md)	 - List everything ufi can read
* [ufi show](ufi_show.md)	 - Show one item in full (device ports and radios, network subnets, ...)
* [ufi sites](ufi_sites.md)	 - List sites
* [ufi skill](ufi_skill.md)	 - Print or install the Claude Code skill for this version of ufi
* [ufi traffic](ufi_traffic.md)	 - Per-client traffic and the switch port or AP each client is on
* [ufi version](ufi_version.md)	 - Show ufi's version and the UniFi Network versions it supports
* [ufi wifi](ufi_wifi.md)	 - List WiFi broadcasts (SSIDs) and the network each one uses

