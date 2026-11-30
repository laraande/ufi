## ufi api

GET any Integration API path (raw) and print the JSON

### Synopsis

Raw escape hatch: GET a path relative to /proxy/network/integration/v1
and pretty-print the response, which is always JSON (--json has no effect).
A leading "/" or "v1/" is optional, and a query string is allowed. "{siteId}"
in the path is replaced with the selected site's id (see --site).

Only GET is possible; the client refuses every other method.

```
ufi api <path> [flags]
```

### Examples

```
  ufi api info
  ufi api sites
  ufi api 'sites/{siteId}/devices?limit=5'
  ufi api sites/{siteId}/wans
```

### Options

```
  -h, --help   help for api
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

