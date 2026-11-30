## ufi get

GET any Integration API path and print the JSON

### Synopsis

Raw escape hatch: GET a path relative to /proxy/network/integration/v1
and pretty-print the response. A leading "/" or "v1/" is optional, and a
query string is allowed. "{siteId}" in the path is replaced with the
selected site's id (see --site).

Only GET is possible; the client refuses every other method.

```
ufi get <path> [flags]
```

### Examples

```
  ufi get info
  ufi get sites
  ufi get 'sites/{siteId}/devices?limit=5'
  ufi get sites/{siteId}/wans
```

### Options

```
  -h, --help   help for get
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

