## ufi resources

List everything ufi can read

### Synopsis

List every read-only resource of the UniFi Network Integration API
(application version 11.0.97) that 'ufi list' and 'ufi show' understand.
'ufi list' without a resource prints the same catalog.

SCOPE is "site" for resources under a site, "global" otherwise. DETAIL means
'ufi show <resource> <id>' works; SUBS are extra reads under an item, as in
'ufi show <resource> <id> <sub>'. PARAMS must be passed with --param.

Not available through this API: routes, port forwards, DHCP leases, port
profiles, events and historical statistics.

```
ufi resources [flags]
```

### Examples

```
  ufi resources
  ufi resources --json
```

### Options

```
  -h, --help   help for resources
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

