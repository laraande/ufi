## ufi completion fish

Generate the autocompletion script for fish

### Synopsis

Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

	ufi completion fish | source

To load completions for every new session, execute once:

	ufi completion fish > ~/.config/fish/completions/ufi.fish

You will need to start a new shell for this setup to take effect.


```
ufi completion fish [flags]
```

### Options

```
  -h, --help              help for fish
      --no-descriptions   disable completion descriptions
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

* [ufi completion](ufi_completion.md)	 - Generate the autocompletion script for the specified shell

