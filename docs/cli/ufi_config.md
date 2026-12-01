## ufi config

Show where ufi gets its settings and API key, and test them

### Synopsis

Show the gateway host, how its certificate is checked and where the API
key comes from. The key itself is never printed.

The certificate is checked one of three ways:

  UFI_CERT_SHA256  pin: trust exactly the certificate with this SHA-256
                   fingerprint (for the console's self-signed default)
  UFI_CA_FILE      trust certificates signed by the CAs in this PEM file
  neither          standard verification against the system's CAs (for a
                   certificate from a public CA, e.g. Let's Encrypt;
                   UFI_HOST must then be the name on the certificate)

Setting both UFI_CERT_SHA256 and UFI_CA_FILE is an error, and so is an
IP address in UFI_HOST with neither (a public CA can't vouch for it).
ufi never skips verification.

The API key is read from exactly one of:

  UFI_API_KEY          the key itself
  UFI_API_KEY_FILE     a file that holds the key
  UFI_API_KEY_COMMAND  a command that prints the key on stdout, run
                       without a shell (quotes work; $VARS, pipes and
                       globs don't); its stderr and stdin are passed
                       through so it can prompt. Timeout 60s, or
                       UFI_API_KEY_COMMAND_TIMEOUT (e.g. 90s)

Setting more than one of these is an error. With none set, ufi uses the
systemd credential "ufi-api-key" ($CREDENTIALS_DIRECTORY/ufi-api-key)
when it runs in a unit with LoadCredential= or LoadCredentialEncrypted=.

--json prints {ok, settings: [{name, value, status, detail, note}]}, one
setting each for host, certificate, api_key, "skill:claude" and, where
installed, "skill:codex" and "skill:agents" (whether the skill from
'ufi skill install' matches this ufi; never an error)
and, with --check, gateway, in that order. value is null when unset; detail says what to fix; note is
information that needs no fix. Example: ufi config --json | jq
'.settings[] | select(.name == "api_key") | .status'.

ufi config reads key files to check them but never runs the key command.
--check also runs the command if that is the source, then calls the
gateway once (GET info) to prove the whole setup works.

```
ufi config [flags]
```

### Examples

```
  ufi config
  ufi config --check

  # Try a key source, with UFI_HOST and UFI_CERT_SHA256 already set:
  UFI_API_KEY_COMMAND='pass show unifi/api-key' ufi config --check
  UFI_API_KEY_FILE=/run/secrets/ufi-api-key ufi config --json
```

### Options

```
      --check   also run the key command and call the gateway once
  -h, --help    help for config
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

