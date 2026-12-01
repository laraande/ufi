# ufi

A read-only command-line explorer for a UniFi network (Dream Machine and other
UniFi consoles), built on the official
[UniFi Network Integration API](https://developer.ui.com/network/v11.0.97/gettingstarted).
It is meant for a person, or Claude Code, who wants to understand how the
network is set up: devices, clients, VLANs, SSIDs, firewall zones and policies.
A few commands also read traffic and port statistics from the network app's
undocumented internal API (see [Internal API commands](#internal-api-commands)).

ufi is an independent project. It is not affiliated with, endorsed by or
supported by Ubiquiti Inc. UniFi is a trademark of Ubiquiti Inc.

## Install

**macOS (Apple Silicon) or Linux with Homebrew:**

```sh
brew install laraande/tap/ufi
```

**Debian, Ubuntu or Raspberry Pi OS** (64-bit; use `amd64` instead of
`arm64` on a PC). Pick the current version from the
[releases page](https://github.com/laraande/ufi/releases):

```sh
v=0.1.0
curl -LO "https://github.com/laraande/ufi/releases/download/v$v/ufi_${v}_linux_arm64.deb"
sudo apt-get install "./ufi_${v}_linux_arm64.deb"   # update: the same with a newer version
```

**Any other macOS or Linux machine:** download the archive for your system
from the [releases page](https://github.com/laraande/ufi/releases), check
it against `checksums.txt`, and put `ufi` on your `PATH`.

**From source** (Go 1.27 or later):

```sh
go install github.com/laraande/ufi/cmd/ufi@latest    # into ~/go/bin
```

Check it with `ufi --version`.

**Uninstall.** Remove the Claude Code skill first, while ufi is still
installed: package managers don't touch your home directory, so the skill
would otherwise stay behind and keep pre-approving whatever `ufi` is on
your `PATH`.

```sh
ufi skill uninstall --agent all
brew uninstall ufi                 # or: sudo apt-get remove ufi
```

If ufi is already gone, remove the skill by hand, e.g.
`rm -r ~/.claude/skills/ufi ~/.codex/skills/ufi ~/.agents/skills/ufi`.

## Quickstart

You need ufi [installed](#install) and your console's IP address.

**1. Get the console's certificate fingerprint**, once, while you're on your
own network. Set `GW` to your console's IP:

```sh
GW=192.168.1.1
openssl s_client -connect $GW:443 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256
```

It prints something like `sha256 Fingerprint=C3:1F:…:7B:5D`. Copy that value.

**2. Store an API key.** Create one in UniFi Network (Settings → Control
Plane → Integrations), then save it where ufi can read it. Pick one:

```sh
# macOS Keychain (the prompt hides what you type)
security add-generic-password -a "$USER" -s ufi-api-key -w

# Linux desktop keyring (needs libsecret-tools on Debian/Ubuntu and a running keyring)
secret-tool store --label='UniFi API key' service ufi-api-key

# Headless Linux (a Pi or a server, no keyring): a file only you can read
mkdir -p ~/.config/ufi && (umask 077; cat > ~/.config/ufi/api-key)   # paste the key, then Ctrl-D
```

With a password manager, see [step 4 of Setup](#4-ufi_api_key_command-a-command-that-prints-the-api-key).

**3. Add the three settings to `~/.zshrc` or `~/.bashrc`**, with your IP and
the fingerprint you copied pasted in as plain text. Use the key line that
matches step 2:

```sh
export UFI_HOST=https://192.168.1.1
export UFI_CERT_SHA256=C3:1F:…:7B:5D
export UFI_API_KEY_COMMAND='security find-generic-password -s ufi-api-key -w'   # macOS Keychain
# export UFI_API_KEY_COMMAND='secret-tool lookup service ufi-api-key'          # Linux keyring
# export UFI_API_KEY_FILE=~/.config/ufi/api-key                                # headless Linux
```

Paste the value, not the `openssl` command: a command in your profile would
trust whatever certificate the network presents each time a shell starts,
which defeats the pin.

**4. Check and run** (in a new terminal):

```sh
ufi config --check     # every row should say ok
ufi devices
ufi --help
ufi skill install      # optional: let Claude Code use ufi
```

[Setup](#setup) explains each step and the alternatives: other password
managers, systemd and CI, and CA-signed certificates.

## Read-only by construction

Every request goes through an `http.RoundTripper` that refuses any method
except GET and HEAD before anything leaves the process. ufi has no code that
writes, and tests prove that POST, PUT, PATCH and DELETE are refused.

## Setup

The [Quickstart](#quickstart) in detail. ufi runs on macOS on Apple
Silicon and on Linux (amd64 and arm64); Intel Macs and Windows are not
supported. It needs three environment variables:

| Variable | What it is | Example |
|---|---|---|
| `UFI_HOST` | Your console's address | `https://192.168.1.1` |
| `UFI_CERT_SHA256` | The fingerprint of the console's certificate, so ufi can trust it | `c3:1f:f0:…:7b:5d` |
| `UFI_API_KEY_COMMAND` | A command that prints your API key | `pass show unifi/api-key` |

The steps below get each value, put them in your shell profile, and check
the result.

### 1. Install ufi

See [Install](#install): Homebrew, a `.deb` for Debian and Raspberry Pi OS,
a release archive, or `go install`.

### 2. `UFI_HOST`: the console's address

`https://` followed by your UniFi console's IP address, usually your
default gateway. To find it:

```sh
route -n get default | awk '/gateway/ {print $2}'   # macOS
ip route show default | awk '{print $3}'            # Linux
```

### 3. `UFI_CERT_SHA256`: the certificate fingerprint

UniFi consoles use a self-signed certificate, which ufi pins by its SHA-256
fingerprint. Get it while you're on your own network:

```sh
openssl s_client -connect 192.168.1.1:443 </dev/null 2>/dev/null \
  | openssl x509 -noout -fingerprint -sha256
```

Copy the hex value it prints into `UFI_CERT_SHA256` as plain text. Colons
and the `sha256 Fingerprint=` prefix are fine either way. Don't put the
`openssl` command itself into your profile: it would trust whatever
certificate the network presents each time a shell starts, which defeats
the pin. If you've given your console a certificate from a public
or private CA, see [Certificates](#certificates) instead.

### 4. `UFI_API_KEY_COMMAND`: a command that prints the API key

1. **Create a key:** in UniFi Network, go to Settings → Control Plane →
   Integrations and create an API key. Copy it.
2. **Store it** in your password manager. Or, if you don't use one, in your
   OS keyring (the prompt hides what you type):

   ```sh
   security add-generic-password -a "$USER" -s ufi-api-key -w       # macOS Keychain
   secret-tool store --label='UniFi API key' service ufi-api-key    # Linux desktop keyring
   ```

3. **Pick the command** that prints it:

   | Where the key is | `UFI_API_KEY_COMMAND` |
   |---|---|
   | Bitwarden | `bw get password ufi-api-key` |
   | pass | `pass show unifi/api-key` |
   | macOS Keychain | `security find-generic-password -s ufi-api-key -w` |
   | Linux desktop keyring | `secret-tool lookup service ufi-api-key` |
   | Your own secrets agent | whatever prints the key, e.g. `secrets-agent get ufi-api-key` |

ufi runs the command only when it talks to the console, so your password
manager may ask you to approve. It runs it without a shell (quotes work;
`$VARS` and pipes don't) and gives it 60 seconds
(`UFI_API_KEY_COMMAND_TIMEOUT=90s` to change that). ufi never stores,
caches or prints the key.

### 5. Put them in your shell profile

In `~/.zshrc` or `~/.bashrc`:

```sh
export UFI_HOST=https://192.168.1.1
export UFI_CERT_SHA256=c3:1f:f0:…:7b:5d
export UFI_API_KEY_COMMAND='pass show unifi/api-key'
```

Open a new terminal (and restart Claude Code, if you use it).

### 6. Check

```sh
ufi config --check
```

```
SETTING      VALUE                                          STATUS
HOST         https://192.168.1.1                            ok
CERTIFICATE  pinned c3:1f:f0:…:7b:5d                        ok
API KEY      UFI_API_KEY_COMMAND: pass + 2 arguments (...)  ok
GATEWAY      GET info (UniFi Network 11.0.104)              ok
```

If a row isn't `ok`, the output says what to fix. Then try `ufi devices`.

## Other ways to supply the API key

`UFI_API_KEY_COMMAND` suits a person at a terminal. ufi also accepts the
key in three other ways. Use exactly one: setting more than one is an error,
so a forgotten variable can't silently win.

| Variable | Use it for |
|---|---|
| `UFI_API_KEY_FILE` | A file that holds the key: a headless machine (`chmod 600`), Docker or Kubernetes secrets, files from a secrets tool |
| `UFI_API_KEY` | The key itself, set by a wrapper or by CI |
| systemd credential `ufi-api-key` | A systemd service; used when none of the variables is set |

**A container, CI job or script:**

```sh
UFI_HOST=https://192.168.1.1 \
UFI_CERT_SHA256=<fingerprint> \
UFI_API_KEY_FILE=/run/secrets/ufi-api-key \
  ufi health --json
```

(or `UFI_API_KEY="$SECRET_FROM_CI"` instead of the file).

**A systemd service** (e.g. on a Raspberry Pi): encrypt the key once, then
load it as a credential. systemd decrypts it into a private file that only
that service can read, and ufi finds it there:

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

## Certificates

ufi always verifies the console's certificate. [Setup](#setup) covers the
usual case, a self-signed certificate pinned with `UFI_CERT_SHA256`. If
your console has a different kind of certificate:

| Console certificate | Set | Notes |
|---|---|---|
| Self-signed (the UniFi default) | `UFI_CERT_SHA256=<fingerprint>` | Only that exact certificate is trusted. If the console gets a new certificate, update the fingerprint. |
| From a public CA (e.g. Let's Encrypt on your own domain) | nothing | Verified against your system's CAs, and keeps working after renewals. `UFI_HOST` must use the name on the certificate (`https://unifi.example.com`), not the IP. |
| From your own CA | `UFI_CA_FILE=/path/to/ca.pem` | Verified against the CAs in that file only. |

Setting both `UFI_CERT_SHA256` and `UFI_CA_FILE` is an error, and so is
an IP address in `UFI_HOST` with neither: public CAs don't issue
certificates for private IPs, so that is almost always a forgotten pin, and
ufi says so before running any key command. There is no option to skip
verification. `ufi config` shows which mode is in use.

If verification fails, don't copy a fingerprint from anywhere you can't
trust: someone intercepting the connection would show you theirs. Run the
`openssl` command from [Setup](#3-ufi_cert_sha256-the-certificate-fingerprint)
while you're on your own network.

`--host` overrides `UFI_HOST` for one command, e.g. to reach a second
console. It needs `UFI_CERT_SHA256` or `UFI_CA_FILE`: with only the system's
CAs, any host with a public certificate would pass verification and receive
the API key.

## Using ufi from Claude Code, Codex and other agents

ufi carries an agent skill that tells an AI agent when to use ufi and how,
in the open [Agent Skills](https://agentskills.io) format. It's built into
the binary, so it always matches the ufi you installed:

```sh
ufi skill install --dry-run        # show what would change, change nothing
ufi skill install                  # Claude Code: ~/.claude/skills/ufi/SKILL.md
ufi skill install --agent codex    # Codex: ~/.codex/skills (or $CODEX_HOME/skills)
ufi skill install --agent agents   # vendor-neutral ~/.agents/skills, read by several agents
ufi skill install --agent all      # all three
ufi skill install --dir <skills dir>   # any other agent
ufi skill                          # just print it
```

Run it again after upgrading ufi; `ufi config` shows when an installed copy
is outdated. Before uninstalling ufi, run `ufi skill uninstall` with the
same `--agent` (or `--agent all`).

In Claude Code, the skill allows `ufi` commands without a permission prompt
while it is loaded (`allowed-tools: Bash(ufi *)`). Codex and other agents
may ignore that line and ask as usual; allow `ufi` in their own approval
settings if you want, and make sure their sandbox lets ufi reach your
console on the network. ufi never changes your network and only sends the API key to your
configured console. Its only local writes are this skill file, and
`ufi skill install` and `uninstall` only ever replace or remove ufi's own
skill (they refuse anything else, and the skill tells Claude never to run
them). A hand-edited copy of the skill is overwritten by the next install.
`ufi config` shows whether the installed skill matches your ufi. Never allow your secrets tool
itself (`pass`, `bw`, ...): that would let any command get your secrets.
The skill follows the open [Agent Skills](https://agentskills.io) format;

Working on ufi itself? `make skill` symlinks the repo's `skills/ufi` into
`~/.claude/skills` instead, so edits apply at once; `ufi skill install`
refuses to replace that symlink (exit 1) unless you pass `--force`.

If you followed [Setup](#setup), Claude Code can use ufi after a restart:
it reads your shell profile when a session starts. Use the exports, not an
alias that wraps ufi in a secrets tool. Such an alias asks your password manager
on every call (even `ufi --help`), only exists in interactive shells, and
puts the key into the environment of the whole process.

When Claude runs a ufi command that needs the key, your password manager or
secrets agent asks you to approve it as usual. Claude can't see or answer
that prompt, and the key never reaches its shell or the conversation. If
nobody approves, the key command times out after 60 seconds and ufi exits
2; the skill tells Claude to report that and stop.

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
| `ufi show <resource> <id> [sub]` | One item as JSON, e.g. device ports and radios, device `stats`, network subnets |
| `ufi api <path>` | Raw GET of any Integration API path; `{siteId}` is filled in |
| `ufi config [--check]` | Where each setting and the API key come from; `--check` also calls the console |
| `ufi version` | ufi's version and the UniFi Network versions it was built for and tested with |
| `ufi completion bash\|zsh\|fish` | Shell completion script |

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
| `ufi internal-api <path>` | Raw GET of an internal statistics path (`s/{site}/stat/...`); `{site}` becomes the site's internal reference |

They use the same API key, the same GET-only transport and the same pinned
TLS. Only statistics paths (`s/<site>/stat/...`) are allowed: configuration
paths (`rest/...`) hold WiFi passphrases and other credentials. Secret fields
in any internal API response (`x_authkey`, `x_passphrase`, tokens, passwords,
keys) are replaced with `REDACTED` before ufi prints or uses them. ufi never logs in with a username and password, so endpoints that need
POST, such as historical reports (`stat/report/*`), are not available.

Every command takes `--json`. Data commands (`sites`, `devices`, `clients`,
`networks`, `wifi`, `list`, `traffic`, `health`) print the API's objects
unchanged; `network-usage`, `ports`, `resources`, `config` and `version`
print a shape of ufi's own, described in their help; `show`, `api` and
`internal-api` always print JSON. Commands that work on a site use `--site`
(id, name or internal reference), or the only site when there is exactly
one. `devices`, `clients`, `networks`, `wifi` and `list` take `--filter`
with the API's [filter syntax](https://developer.ui.com/network/v11.0.97/filtering),
e.g. `--filter "state.eq('OFFLINE')"`.

The full reference is in [`docs/cli/`](docs/cli/ufi.md) (generated from `--help`).

### Exit codes

| Code | Meaning |
|---|---|
| 0 | OK |
| 1 | Usage error: bad command, flag or argument, unknown resource, or the site can't be chosen |
| 2 | API, auth, TLS, network or configuration error, or a local file error |
| 130 | Interrupted (Ctrl-C) |

Errors go to stderr and say what to do next: usage errors point to the
command's `--help`, and settings problems to `ufi config`.

### Shell completion

```sh
source <(ufi completion zsh)    # or bash; add to your shell profile to keep it
ufi completion fish | source
```

`ufi completion --help` shows how to install it permanently.

### What the API does not expose

The Integration API has no endpoints for routes, port forwards, DHCP leases,
switch port profiles, events or alarms, or historical statistics. ufi can't
show those. Current traffic counters are available through the
[internal API commands](#internal-api-commands); history is not.

On UniFi Network 11.0.104, `GET sites/{siteId}/networks/{id}/references`
returns `500 api.unexpected-error` for every network. This is a gateway bug.
`ufi network-usage` covers the main cases (zones, SSIDs, policies) from
endpoints that work.

## Compatibility

ufi is built against one version of the UniFi Network Integration API and
checked live against consoles before a version is listed here:

| | UniFi Network |
|---|---|
| Built for (API spec) | 11.0.97 |
| Tested with | 11.0.104 |

The internal API commands (`traffic`, `ports`, `health`, `internal-api`)
are verified on 11.0.104 only. `ufi --version` shows the same information,
and `ufi config --check` warns if your console is older than 11.0.97 or
runs a different major version. When something misbehaves, run the command
with `--debug` (or `UFI_DEBUG=1`): it logs each request and the console's
version to stderr, never the API key.

## Versions and changes

ufi uses [semantic versioning](https://semver.org) with git tags; see
[CHANGELOG.md](CHANGELOG.md). While the version is 0.x, a change in the
middle number (0.1 → 0.2) may break commands, flags, `--json` shapes, exit
codes or `UFI_*` variables; the last number is for new features and fixes.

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
| `make run ARGS=...` | `go run ./cmd/ufi ...` | Run against the gateway with your exported `UFI_*` settings |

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

## License

[MIT](LICENSE).
