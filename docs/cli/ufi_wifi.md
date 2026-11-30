## ufi wifi

List WiFi broadcasts (SSIDs) and the network each one uses

### Synopsis

List the site's WiFi broadcasts (SSIDs). NETWORK is the name of the network
(VLAN) the SSID puts clients on, or "native" for the default network.

```
ufi wifi [flags]
```

### Examples

```
  ufi wifi
  ufi wifi --json
  ufi show wifi <broadcast-id>
```

### Options

```
      --filter string   API filter expression, e.g. "name.like('ap*')" or
                        "and(state.eq('ONLINE'), model.like('U7*'))". Strings use single quotes.
                        See https://developer.ui.com/network/v11.0.97/filtering
  -h, --help            help for wifi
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

