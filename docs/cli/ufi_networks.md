## ufi networks

List networks and VLANs with their subnets

### Synopsis

List the site's networks (VLANs). The list endpoint does not include
addressing, so ufi also reads each network's detail to show its gateway
address and prefix (SUBNET) and its DHCP mode.

--json prints the detail objects, which include IPv4/IPv6 and DHCP settings.
To see what uses a network (firewall zone, SSIDs, policies), use
'ufi network-usage'. ('ufi show networks <id> references' returns HTTP 500
on UniFi Network 11.0.104.)

```
ufi networks [flags]
```

### Examples

```
  ufi networks
  ufi networks --json | jq '.[] | {name, vlanId, ipv4Configuration}'
  ufi network-usage
```

### Options

```
      --filter string   API filter expression, e.g. "name.like('ap*')" or
                        "and(state.eq('ONLINE'), model.like('U7*'))". Strings use single quotes.
                        See https://developer.ui.com/network/v11.0.97/filtering
  -h, --help            help for networks
```

### Options inherited from parent commands

```
      --debug              log each request and the console's version to stderr (or set UFI_DEBUG=1); never logs the API key
      --host string        console URL, e.g. https://192.168.1.1 (overrides UFI_HOST)
      --json               print JSON instead of a table
      --site string        site id, name or internal reference (default: the only site)
      --timeout duration   per-request timeout (default 30s)
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network

