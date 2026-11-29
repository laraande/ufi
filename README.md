# ufi

A read-only command-line explorer for a UniFi network (Dream Machine and other
UniFi consoles), built on the official
[UniFi Network Integration API](https://developer.ui.com/network/v11.0.97/gettingstarted).
It is meant for a person, or Claude Code, who wants to understand how the
network is set up: devices, clients, VLANs, SSIDs, firewall zones and policies.

## Read-only by construction

Every request goes through an `http.RoundTripper` that refuses any method
except GET and HEAD before anything leaves the process. ufi has no code that
writes, and tests prove that POST, PUT, PATCH and DELETE are refused.

## Setup

Requires Go 1.27+.

1. **API key:** in UniFi Network, go to Settings → Control Plane → Integrations
   and create a key.
2. **Certificate fingerprint:** the console uses a self-signed certificate,
   which ufi pins by its SHA-256 fingerprint:

   ```sh
   openssl s_client -connect <gateway-ip>:443 </dev/null 2>/dev/null \
     | openssl x509 -noout -fingerprint -sha256
   ```

   Any format works: with or without colons, and with or without the
   `sha256 Fingerprint=` prefix.
3. **Environment:** copy `.env.example.tpl` to `.env.tpl` (it's gitignored) and
   fill it in. Secrets go in as `op://` 1Password references. Non-secret
   values can be literals:

   ```sh
   UNIFI_API_KEY=op://<vault>/<item>/credential
   UNIFI_HOST=https://<gateway-ip>
   UNIFI_CERT_SHA256=<fingerprint>
   ```

4. **Run:**

   ```sh
   make run ARGS=devices        # = op run --env-file=.env.tpl -- go run ./cmd/ufi devices
   # or install it: make install (into $(go env GOPATH)/bin, usually ~/go/bin)
   op run --env-file=.env.tpl -- ufi devices
   ```

## Using ufi from Claude Code

`skills/ufi/SKILL.md` is a Claude Code skill. It tells Claude when to use
ufi and how, and it allows `ufi` commands without a permission prompt while
the skill is loaded. Because ufi is read-only, this is safe. Never allow
`op run` itself: that would let any command run with your secrets.

```sh
make install   # binary into ~/go/bin
make skill     # symlink skills/ufi into ~/.claude/skills (git pull keeps it current)
```

The skill expects a `ufi` shell alias that wraps `op run`, for example in
`~/.zshrc`:

```sh
alias ufi='op run --env-file=$HOME/github/laraande/ufi/.env.tpl -- $HOME/go/bin/ufi'
```

Restart Claude Code after adding the alias. 1Password still asks you to
approve the first use of the key.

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
show those.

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
| `make run ARGS=...` | `op run --env-file=.env.tpl -- go run ./cmd/ufi ...` | Run against the gateway |

- `testdata/*.json` are scrubbed real responses. To refresh them, save real
  responses to `testdata/raw/` (gitignored) and run
  `python3 scripts/scrub_fixtures.py`.
- Resources without fixtures are tested with small synthetic objects shaped
  after the API spec. These live in test code.
