## ufi sites

List sites

### Synopsis

List the console's local sites.

Site-scoped commands need a site's id (a UUID). With a single site, ufi
picks it automatically; otherwise pass --site with an id, name or internal
reference shown here.

```
ufi sites [flags]
```

### Examples

```
  ufi sites
  ufi sites --json
```

### Options

```
  -h, --help   help for sites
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

