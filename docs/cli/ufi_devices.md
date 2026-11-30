## ufi devices

List adopted devices (gateway, switches, access points)

### Synopsis

List the site's adopted UniFi devices, sorted by name.

For a device's ports, radios and uplink use 'ufi show devices <id>'; for
live CPU, memory and uptime use 'ufi show devices <id> stats'.

```
ufi devices [flags]
```

### Examples

```
  ufi devices
  ufi devices --filter "state.eq('OFFLINE')"
  ufi devices --json | jq '.[] | {name, model, firmwareVersion}'
  ufi show devices <device-id>
```

### Options

```
      --filter string   API filter expression, e.g. "name.like('ap*')" or
                        "and(state.eq('ONLINE'), model.like('U7*'))". Strings use single quotes.
                        See https://developer.ui.com/network/v11.0.97/filtering
  -h, --help            help for devices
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

