## ufi clients

List connected clients

### Synopsis

List the clients connected to the site, sorted by name. UPLINK is the
name of the UniFi device the client is connected through.

```
ufi clients [flags]
```

### Examples

```
  ufi clients
  ufi clients --filter "type.eq('WIRED')"
  ufi clients --json | jq -r '.[] | select(.type=="WIRELESS") | .name'
  ufi show clients <client-id>
```

### Options

```
      --filter string   API filter expression, e.g. "name.like('ap*')" or
                        "and(state.eq('ONLINE'), model.like('U7*'))". Strings use single quotes.
                        See https://developer.ui.com/network/v11.0.97/filtering
  -h, --help            help for clients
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

