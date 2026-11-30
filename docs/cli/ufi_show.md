## ufi show

Show one item in full (device ports and radios, network subnets, ...)

### Synopsis

Show one item of a resource as JSON. Detail objects are nested (ports,
radios, IP configuration), so the output is always JSON.

Some resources have sub-reads, e.g. 'stats' for devices and 'references'
for networks; 'ufi resources' lists them.

```
ufi show <resource> <id> [sub] [flags]
```

### Examples

```
  ufi show devices <device-id>
  ufi show devices <device-id> stats
  ufi show networks <network-id>
  ufi show networks <network-id> references
  ufi show firewall-policies <policy-id>
```

### Options

```
  -h, --help   help for show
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

