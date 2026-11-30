## ufi show

Show one item in full (device ports and radios, network subnets, ...)

### Synopsis

Show one item of a resource as JSON. Detail objects are nested (ports,
radios, IP configuration), so the output is always JSON (--json has no
effect).

Some resources have sub-reads, e.g. 'stats' for devices; 'ufi resources'
lists them. (The networks 'references' sub-read returns HTTP 500 on UniFi
Network 11.0.104; use 'ufi network-usage' instead.)

```
ufi show <resource> <id> [sub] [flags]
```

### Examples

```
  ufi show devices <device-id>
  ufi show devices <device-id> stats
  ufi show networks <network-id>
  ufi show wifi <broadcast-id>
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
      --site string        site id, name or internal reference (default: the only site)
      --timeout duration   per-request timeout (default 30s)
  -v, --version            print ufi's version and exit (as JSON with --json)
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network

