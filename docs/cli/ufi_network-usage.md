## ufi network-usage

Show what uses each network: firewall zone, SSIDs, policies

### Synopsis

For each network (VLAN), show its firewall zone, the SSIDs that put clients
on it, and how many firewall policies have its zone as source or
destination.

This is built from the networks, wifi, firewall-zones and firewall-policies
endpoints. It stands in for 'ufi show networks <id> references', which
returns HTTP 500 on UniFi Network 11.0.104. It covers SSIDs, zones and
policies, not every kind of reference.

An SSID on the "native" network counts toward the default network.

--json prints ufi's own shape, one object per network:
{network: {id, name, vlanId, default}, zone, ssids: [{id, name}],
firewallPolicies: {asSource, asDestination}}.

```
ufi network-usage [flags]
```

### Examples

```
  ufi network-usage
  ufi network-usage --json | jq '.[] | {name: .network.name, ssids: [.ssids[].name]}'
```

### Options

```
  -h, --help   help for network-usage
```

### Options inherited from parent commands

```
      --debug              log each request and the console's version to stderr (or set UFI_DEBUG=1); never logs the API key
      --host string        console URL, e.g. https://192.168.1.1 (overrides UFI_HOST)
      --json               print JSON instead of a table
      --site string        site id, name or internal reference (default: the only site)
      --timeout duration   per-request timeout (default 30s)
  -v, --version            print ufi's version and exit (as JSON with --json)
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network

