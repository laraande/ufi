## ufi health

Site health: status and throughput of WAN, internet, LAN, WiFi, VPN

### Synopsis

Show the status of each subsystem (wan, www, lan, wlan, vpn) with its
user count and current throughput. For www, DETAIL has the latency and the
last speed test (down/up); for wan, the WAN IP.

--json prints the API's objects unchanged.

This command uses the network app's undocumented internal API
(/proxy/network/api), not the Integration API. Its fields are not
published and can change with any UniFi Network release. Secret fields in
its responses are replaced with "REDACTED".

```
ufi health [flags]
```

### Examples

```
  ufi health
  ufi health --json | jq '.[] | select(.status != "ok")'
```

### Options

```
  -h, --help   help for health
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

