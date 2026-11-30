## ufi traffic

Per-client traffic and the switch port or AP each client is on

### Synopsis

List connected clients with their traffic counters (since the client
connected) and current rates, busiest first. VIA is the switch and port a
wired client is plugged into, or the access point and SSID of a wireless one.

Give a client (name, hostname, IP or MAC; names also match by substring) to
show only matching clients, e.g. to find which switch port a host is on.

TX and RX are the controller's counters as reported. --json prints the
API's client objects unchanged, in API order.

This command uses the network app's undocumented internal API
(/proxy/network/api), not the Integration API. Its fields are not
published and can change with any UniFi Network release. Secret fields in
its responses are replaced with "REDACTED".

```
ufi traffic [client] [flags]
```

### Examples

```
  ufi traffic
  ufi traffic chief                  # which switch port is "chief" on?
  ufi traffic 192.168.1.241 --json
```

### Options

```
  -h, --help   help for traffic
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

