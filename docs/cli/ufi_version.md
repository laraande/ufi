## ufi version

Show ufi's version and the UniFi Network versions it supports

### Synopsis

Show ufi's version (git tag or pseudo-version, commit, Go version) and the
UniFi Network versions it was built for and tested with. Works offline and
never reads the API key; 'ufi --version' prints the same text.

--json prints {version, revision, modified, go, api: {builtFor, testedWith}}.
Every field is always present; revision is "" when the build has no git
information (e.g. go install).

To see the version your console runs, use 'ufi config --check' or any
command with --debug.

```
ufi version [flags]
```

### Examples

```
  ufi version
  ufi --version
  ufi version --json
```

### Options

```
  -h, --help   help for version
```

### Options inherited from parent commands

```
      --debug              log each request and the console's version to stderr (or set UFI_DEBUG=1); never logs the API key
      --host string        console URL, e.g. https://192.168.1.1 (overrides UFI_HOST)
      --json               print JSON instead of a table
      --site string        site id, name or internal reference (default: the only site)
      --timeout duration   per-request timeout (default 30s)
```

### SEE ALSO

* [ufi](ufi.md)	 - Read-only explorer for a UniFi network

