## ufi list

List any resource (networks, firewall policies, WANs, ...)

### Synopsis

List all items of a resource, following pagination. Without a resource,
'ufi list' shows the same catalog as 'ufi resources': every resource ufi can
list or show.

Tables show a few useful columns; --json prints the API objects unchanged.
Resources that are a single object rather than a list (info, *-ordering)
are always printed as JSON.

```
ufi list [resource] [flags]
```

### Examples

```
  ufi list
  ufi list firewall-zones
  ufi list firewall-policies --filter "enabled.eq(true)"
  ufi list firewall-policy-ordering --param sourceFirewallZoneId=<id> --param destinationFirewallZoneId=<id>
  ufi list dns-policies --json
  ufi list info
```

### Options

```
      --filter string       API filter expression, e.g. "name.like('ap*')" or
                            "and(state.eq('ONLINE'), model.like('U7*'))". Strings use single quotes.
                            See https://developer.ui.com/network/v11.0.97/filtering
  -h, --help                help for list
      --param stringArray   query parameter as key=value (repeatable)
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

