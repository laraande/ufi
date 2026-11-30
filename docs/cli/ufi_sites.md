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
      --host string        console URL, e.g. https://192.168.1.1 (overrides UNIFI_HOST)
      --json               print JSON instead of a table
      --site string        site id, name or internal reference (default: the only site)
      --timeout duration   per-request timeout (default 30s)
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network

