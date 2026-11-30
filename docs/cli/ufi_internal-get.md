## ufi internal-get

GET a statistics path (s/{site}/stat/...) of the internal API

### Synopsis

Raw escape hatch for the internal API: GET a path relative to
/proxy/network/api and pretty-print the response. "{site}" is replaced with
the selected site's internal reference (e.g. "default"), which is what this
API uses instead of the site id.

Only statistics paths (s/{site}/stat/...) are allowed. Configuration paths
(rest/..., get/...) hold WiFi passphrases and other credentials, so ufi
refuses them, and it replaces secret fields (x_authkey, x_passphrase,
tokens, passwords, keys) with "REDACTED" in every internal API response.

Only GET is possible, and ufi never logs in with a password, so endpoints
that need POST (such as stat/report) are not available.

This command uses the network app's undocumented internal API
(/proxy/network/api), not the Integration API. Its fields are not
published and can change with any UniFi Network release. Secret fields in
its responses are replaced with "REDACTED".

```
ufi internal-get <path> [flags]
```

### Examples

```
  ufi internal-get 's/{site}/stat/health'
  ufi internal-get 's/{site}/stat/sta'
  ufi internal-get 's/{site}/stat/device'
```

### Options

```
  -h, --help   help for internal-get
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

