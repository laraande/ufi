# ufi

A read-only command-line explorer for a UniFi network (Dream Machine and other
UniFi consoles), built on the official
[UniFi Network Integration API](https://developer.ui.com/network/v11.0.97/gettingstarted).
It is meant for a person, or Claude Code, who wants to understand how the
network is set up: devices, clients, VLANs, SSIDs, firewall zones and policies.
A few commands also read traffic and port statistics from the network app's
undocumented internal API (see [Internal API commands](#internal-api-commands)).

## Read-only by construction

Every request goes through an `http.RoundTripper` that refuses any method
except GET and HEAD before anything leaves the process. ufi has no code that
writes, and tests prove that POST, PUT, PATCH and DELETE are refused.

## Setup

Runs on macOS and Linux (Windows may work but is not tested). Requires Go 1.27+.

1. **API key:** in UniFi Network, go to Settings → Control Plane → Integrations
   and create a key.
2. **Certificate:** by default the console uses a self-signed certificate,
   which ufi pins by its SHA-256 fingerprint. Get it while you're on your own
   network:

   ```sh
   openssl s_client -connect <gateway-ip>:443 </dev/null 2>/dev/null \
     | openssl x509 -noout -fingerprint -sha256
   ```

   Any format works: with or without colons, and with or without the
   `sha256 Fingerprint=` prefix. If your console has a certificate from a
   public or private CA instead, see [Certificates](#certificates).
3. **Host and fingerprint:** set `UFI_HOST=https://<gateway-ip>` and
   `UFI_CERT_SHA256=<fingerprint>`. They aren't secret. `--host` overrides
   `UFI_HOST` for one command, e.g. to reach a second console.
4. **API key:** give ufi the key one of the ways in
   [Supplying the API key](#supplying-the-api-key).
5. **Check and run:**

   ```sh
   go install ./cmd/ufi    # into ~/go/bin; or: make install
   ufi config --check      # shows where each setting comes from and calls the gateway once
   ufi devices
   ```

## Certificates

ufi always verifies the console's certificate. Pick the way that matches
your console:

| Console certificate | Set | Notes |
|---|---|---|
| Self-signed (the UniFi default) | `UFI_CERT_SHA256=<fingerprint>` | Only that exact certificate is trusted. If the console gets a new certificate, update the fingerprint. |
| From a public CA (e.g. Let's Encrypt on your own domain) | nothing | Verified against your system's CAs, and keeps working after renewals. `UFI_HOST` must use the name on the certificate (`https://unifi.example.com`), not the IP. |
| From your own CA | `UFI_CA_FILE=/path/to/ca.pem` | Verified against the CAs in that file only. |

Setting both `UFI_CERT_SHA256` and `UFI_CA_FILE` is an error, and so is
an IP address in `UFI_HOST` with neither: public CAs don't issue
certificates for private IPs, so that is almost always a forgotten pin, and
ufi says so before running any key command. There is no option to skip
verification: pinning covers self-signed consoles safely.
`ufi config` shows which mode is in use.

If verification fails, don't copy a fingerprint from anywhere you can't
trust: someone intercepting the connection would show you theirs. Run the
`openssl` command above while you're on your own network.

## Supplying the API key

Every setup needs three settings: `UFI_HOST`, `UFI_CERT_SHA256` (for
the default self-signed certificate; see [Certificates](#certificates)),
and one source for the API key. Each example below shows all three.
(Earlier builds read `UNIFI_*` names. ufi now reads only `UFI_*`, and when
a setting is missing but its old name is set, the error tells you which to
rename.)
`ufi config` shows which are set and where the key comes from.

ufi reads the key from exactly one of these. Setting more than one is an
error, so a forgotten variable can't silently win. ufi never stores, caches
or prints the key, and `ufi config` shows which source is in use.

| Source | Example |
|---|---|
| `UFI_API_KEY_COMMAND`: a command that prints the key | `UFI_API_KEY_COMMAND='pass show unifi/api-key'` |
| `UFI_API_KEY_FILE`: a file holding the key | `UFI_API_KEY_FILE=/run/secrets/ufi-api-key` |
| `UFI_API_KEY`: the key itself, set by a wrapper or CI | `op run --env-file=.env.tpl -- ufi devices` |
| systemd credential `ufi-api-key`, used when none of the above is set | `LoadCredentialEncrypted=ufi-api-key:/etc/credstore.encrypted/ufi-api-key` |

**A command** (password managers, secrets agents): ufi runs it only when
it needs to talk to the gateway, without a shell. Quotes work; `$VARS`,
pipes and globs don't, so write `sh -c '...'` if you need them. The
command's stdin and stderr are passed through, so it can prompt ("approve
on your Mac", Touch ID). It must print only the key on stdout. It has 60
seconds, or `UFI_API_KEY_COMMAND_TIMEOUT` (e.g. `90s`). Errors show its
exit status, never its output. Examples:

```sh
UFI_API_KEY_COMMAND='security find-generic-password -s ufi-api-key -w'   # macOS Keychain
UFI_API_KEY_COMMAND='secret-tool lookup service ufi-api-key'   # Linux desktop keyring
UFI_API_KEY_COMMAND='pass show unifi/api-key'                  # pass
UFI_API_KEY_COMMAND='bw get password ufi-api-key'              # Bitwarden
UFI_API_KEY_COMMAND='op read op://Private/UniFi/credential'    # 1Password
UFI_API_KEY_COMMAND='secrets-agent get ufi-api-key'          # your own agent or gateway
```

**No password manager?** Your OS keyring works. Store the key once (the
prompt hides it), then use the matching command above:

```sh
security add-generic-password -a "$USER" -s ufi-api-key -w       # macOS
secret-tool store --label='UniFi API key' service ufi-api-key    # Linux desktop
```

**Your shell** (also what Claude Code uses): put all three in your shell
profile (`~/.zshrc` or `~/.bashrc`):

```sh
export UFI_HOST=https://192.168.1.1
export UFI_CERT_SHA256=<fingerprint>
export UFI_API_KEY_COMMAND='security find-generic-password -s ufi-api-key -w'
```

**1Password with `op run`** also works: copy `.env.example.tpl` to
`.env.tpl` (gitignored) and fill it in:

```sh
UFI_HOST=https://192.168.1.1
UFI_CERT_SHA256=<fingerprint>
UFI_API_KEY=op://<vault>/<item>/credential
```

then run `op run --env-file=.env.tpl -- ufi devices`.

**A container, CI job or script** that already has the key in a file or a
variable:

```sh
UFI_HOST=https://192.168.1.1 \
UFI_CERT_SHA256=<fingerprint> \
UFI_API_KEY_FILE=/run/secrets/ufi-api-key \
  ufi health --json
```

(or `UFI_API_KEY="$SECRET_FROM_CI"` instead of the file).

**A systemd service** (e.g. on a Raspberry Pi): encrypt the key once, then
load it as a credential. systemd decrypts it into a private file only that
service can read, and ufi finds it there:

```sh
sudo mkdir -p /etc/credstore.encrypted
systemd-ask-password -n "UniFi API key:" \
  | sudo systemd-creds encrypt --name=ufi-api-key - /etc/credstore.encrypted/ufi-api-key
```

```ini
[Service]
LoadCredentialEncrypted=ufi-api-key:/etc/credstore.encrypted/ufi-api-key
Environment=UFI_HOST=https://192.168.1.1
Environment=UFI_CERT_SHA256=<fingerprint>
ExecStart=/usr/local/bin/ufi health --json
```

To try it without writing a unit:
`sudo systemd-run --wait --pipe -p LoadCredentialEncrypted=ufi-api-key:/etc/credstore.encrypted/ufi-api-key -E UFI_HOST=... -E UFI_CERT_SHA256=... /usr/local/bin/ufi config --check`.
CI runs the same check with `LoadCredential=` on every PR.

## Using ufi from Claude Code

`skills/ufi/SKILL.md` is a Claude Code skill. It tells Claude when to use
ufi and how, and it allows `ufi` commands without a permission prompt while
the skill is loaded. Because ufi is read-only, this is safe. Never allow
your secrets tool itself (`op run`, `pass`, ...): that would let any command
get your secrets.

```sh
make install   # binary into ~/go/bin
make skill     # symlink skills/ufi into ~/.claude/skills (git pull keeps it current)
```

The skill only needs `ufi` on your `PATH` and the three settings exported
in your shell profile, with the key coming from a command. For example, with
1Password:

```sh
export UFI_HOST=https://192.168.1.1
export UFI_CERT_SHA256=<fingerprint>
export UFI_API_KEY_COMMAND='op read op://<vault>/<item>/credential'
```

Use exports rather than an alias that wraps ufi in `op run`. An alias asks
your password manager on every call, even `ufi --help`; it only exists in
interactive shells; and it puts the key into the environment of the whole
process. With a key command, ufi fetches the key only when it talks to the
gateway, and hands it to nothing else.

Claude Code reads your profile when a session starts, so restart it after
changing your profile. When Claude runs a ufi command that needs the key,
your password manager or secrets agent asks you to approve it as usual.
Claude can't see or answer that prompt, and the key never reaches its
shell or the conversation. If nobody approves, the key command times out
after 60 seconds and ufi exits 2; the skill tells Claude to report that and
stop.

## Commands

| Command | What it shows |
|---|---|
| `ufi sites` | Sites, with their ids |
| `ufi devices` | Adopted devices: model, state, IP, firmware |
| `ufi clients` | Connected clients and the device each one is connected through |
| `ufi networks` | Networks and VLANs, with subnet and DHCP mode |
| `ufi wifi` | SSIDs and the network each one uses |
| `ufi network-usage` | For each VLAN: its firewall zone, its SSIDs, and policy counts from and to its zone |
| `ufi resources` | Everything ufi can read (all 41 GET endpoints of API 11.0.97) |
| `ufi list <resource>` | Any list: `firewall-zones`, `firewall-policies`, `wans`, `dns-policies`, `vpn-servers`, `lags`, ... |
| `ufi show <resource> <id> [sub]` | One item as JSON, e.g. device ports and radios, `stats`, network `references` |
| `ufi get <path>` | Raw GET of any Integration API path; `{siteId}` is filled in |

### Internal API commands

The Integration API has no traffic data: no byte counters on clients, no
per-port counters, and no way to see which switch port a client is on. These
commands read that from the network app's classic internal API
(`/proxy/network/api/s/<site>/...`). That API is **undocumented and
version-dependent**: it has no published spec and its fields can change with
any UniFi Network release. Verified on Network 11.0.104.

| Command | What it shows |
|---|---|
| `ufi traffic [client]` | Clients, busiest first: bytes and current rate, and the switch port or AP/SSID each is on. `ufi traffic <name or IP>` shows which port a host is on |
| `ufi ports [device]` | Every switch and gateway port: link speed, wired clients on it, bytes, errors, drops, PoE |
| `ufi health` | Status and throughput of WAN, internet (latency, speed test), LAN, WiFi and VPN |
| `ufi internal-get <path>` | Raw GET of an internal statistics path (`s/{site}/stat/...`); `{site}` becomes the site's internal reference |

They use the same API key, the same GET-only transport and the same pinned
TLS. Only statistics paths (`s/<site>/stat/...`) are allowed: configuration
paths (`rest/...`) hold WiFi passphrases and other credentials. Secret fields
in any internal API response (`x_authkey`, `x_passphrase`, tokens, passwords,
keys) are replaced with `REDACTED` before ufi prints or uses them. ufi never logs in with a username and password, so endpoints that need
POST, such as historical reports (`stat/report/*`), are not available.

Every command takes `--json`, which prints the API's objects unchanged.
Commands that work on a site use `--site` (id, name or internal reference),
or the only site when there is exactly one. List commands take
`--filter` with the API's [filter syntax](https://developer.ui.com/network/v11.0.97/filtering),
e.g. `--filter "state.eq('OFFLINE')"`.

The full reference is in [`docs/cli/`](docs/cli/ufi.md) (generated from `--help`).

### Exit codes

| Code | Meaning |
|---|---|
| 0 | OK |
| 1 | Usage error: bad command, flag or argument, unknown resource, or the site can't be chosen |
| 2 | API, auth, TLS or configuration error |

### What the API does not expose

The Integration API has no endpoints for routes, port forwards, DHCP leases,
switch port profiles, events or alarms, or historical statistics. ufi can't
show those. Current traffic counters are available through the
[internal API commands](#internal-api-commands); history is not.

On UniFi Network 11.0.104, `GET sites/{siteId}/networks/{id}/references`
returns `500 api.unexpected-error` for every network. This is a gateway bug.
`ufi network-usage` covers the main cases (zones, SSIDs, policies) from
endpoints that work.

## Development

`make help` lists the tasks. Each one is a plain `go` command, so you can run
them directly too:

| Task | Command | What it does |
|---|---|---|
| `make check` | tidy, vet, test, lint | Everything CI checks; run before committing |
| `make test` | `go test -race ./...` | Tests against an httptest server serving `testdata/` |
| `make lint` | `golangci-lint run` | Lint |
| `make docs` | `go run ./internal/tools/gendocs` | Regenerate `docs/cli` after changing commands |
| `make golden` | `go test ./internal/cli -update` | Accept changed table output (golden files) |
| `make build` | `go build -o ufi ./cmd/ufi` | Build `./ufi` (gitignored) |
| `make run ARGS=...` | `go run ./cmd/ufi ...` | Run against the gateway; wrapped in `op run --env-file=.env.tpl` when that file exists and `op` is installed |

- `testdata/*.json` are scrubbed real responses. To refresh them, save real
  responses to `testdata/raw/` (gitignored) and run
  `python3 scripts/scrub_fixtures.py`. Name internal API captures
  `internal-clients.json` (`stat/sta`), `internal-devices.json`
  (`stat/device`) and `internal-health.json` (`stat/health`). The script
  replaces MACs, IPv4/IPv6 addresses, ids, names, SSIDs, serials, location
  and ISP details, and redacts device keys and tokens. It then lists every
  string it left alone, so you can check them by eye.
- Resources without fixtures are tested with small synthetic objects shaped
  after the API spec. These live in test code. The internal API commands are
  tested the same way, with data shaped after real `stat/sta`, `stat/device`
  and `stat/health` responses.
