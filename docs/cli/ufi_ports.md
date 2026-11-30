## ufi ports

Switch and gateway ports: link, connected clients, traffic, errors

### Synopsis

List the ports of every device that has a port table (switches and the
gateway), with link speed, the wired clients seen on each port, byte
counters, errors, drops and PoE power. TX is what the device sent out of the
port. Counters are cumulative since the device last restarted.

Give a device (name, model or MAC; names also match by substring) to show
only its ports.

--json prints one object per port: {device, port, clients}, where port is
the API's port object unchanged.

This command uses the network app's undocumented internal API
(/proxy/network/api), not the Integration API. Its fields are not
published and can change with any UniFi Network release. Secret fields in
its responses are replaced with "REDACTED".

```
ufi ports [device] [flags]
```

### Examples

```
  ufi ports
  ufi ports "office switch"
  ufi ports --json | jq '.[] | select(.port.rx_errors > 0)'
```

### Options

```
  -h, --help   help for ports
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

