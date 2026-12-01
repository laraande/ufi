# ufi

`ufi` is a read-only Go CLI for exploring a home UniFi network (Dream Machine) through the
official UniFi Network Integration API. Main use: helping a human and Claude Code
understand how the network is set up.

## Hard rules
- **Read-only.** All HTTP goes through `internal/unifi`, which uses a custom
  `http.RoundTripper` that rejects any method except GET and HEAD. A test must prove
  that POST, PUT, PATCH and DELETE are rejected. Never add write calls.
- **No secrets in the repo.** The API key comes from exactly one of
  `UFI_API_KEY`, `UFI_API_KEY_FILE`, `UFI_API_KEY_COMMAND`, or else the
  systemd credential `ufi-api-key` (`internal/unifi/keysource.go`). More
  than one explicit source is an error. ufi never prompts, never stores or
  caches the key, and never prints or logs it, nor a key command's output.
  The key is fetched only by commands that call the gateway, after the host
  and fingerprint are valid. Docs and examples stay neutral about the
  secrets tool and recommend `UFI_API_KEY_COMMAND`; don't add env-file or
  wrapper (e.g. `op run`) setups. Settings come from `UFI_*` exports in the
  shell profile (`ufi config` shows them); run locally with
  `go run ./cmd/ufi <cmd>` or `make run ARGS=...`.
- **TLS:** the certificate is always verified, one of two ways
  (`internal/unifi/tls.go`):
  - **Pinned** (`UFI_CERT_SHA256`, for the console's self-signed default):
    only the leaf certificate with that SHA-256 is trusted.
    `InsecureSkipVerify` appears exactly once, in `unifi.PinnedTLSConfig`,
    always paired with the `VerifyConnection` pin check (Go cannot run
    custom verification otherwise). Never set it anywhere else and never
    without the pin.
  - **Standard** (no pin): `VerifiedTLSConfig`, chain and hostname checked
    against the system's CAs or `UFI_CA_FILE`.
  A pin and a CA file together are an error. Never fall back from a failed
  verification to anything weaker, never add an "insecure" option, and
  never suggest copying a fingerprint from an error as a fix.

## API facts (verified against the real gateway)
- Base URL: `$UFI_HOST/proxy/network/integration/v1`
- Auth header: `X-API-Key`
- List responses are paginated: `{offset, limit, count, totalCount, data[]}`,
  with a default limit of 25. Use one generic pager.
- Site-scoped endpoints take the site UUID (`sites/{id}/...`), not `"default"`.
- Saved real responses are in `testdata/` (sites, devices, clients). The
  internal API commands are tested with synthetic data in
  `internal/cli/internal_test.go` until real scrubbed responses are saved.
- Target API version: UniFi Network 11.0.97 (41 GET endpoints). The spec is at
  developer.ui.com/network/v11.0.97/openapi.json. List `limit` max is 200.
  `firewall/policies/ordering` requires `sourceFirewallZoneId` and
  `destinationFirewallZoneId`. Network subnets are only in the network detail.

## Internal API (undocumented)
- ufi is an Integration API tool. The only exception: `traffic`, `ports`,
  `health` and `internal-api` read the network app's classic API at
  `$UFI_HOST/proxy/network/api/s/<siteRef>/...` (`unifi.InternalBasePath`),
  because the Integration API has no traffic or port counters.
- It is undocumented and version-dependent (verified on Network 11.0.104).
  Keep it out of the `Resources` registry, keep its commands in the
  "Internal API" help group, and say so in their help text.
- Same rules as everything else: the `X-API-Key` header, GET only through
  `readOnlyTransport`, pinned TLS. Never add a username/password login or
  POST, so `stat/report/*` (history) stays out of reach.
- Statistics only: `CleanInternalPath` allows just `s/<site>/stat/...`.
  Never open `rest/`, `get/` or other configuration paths; they return WiFi
  passphrases and credentials. `GetInternalRaw` redacts secret fields
  (`x_*`, tokens, passwords, keys) in every response; don't bypass it.
- Sites are named by `internalReference` (e.g. `default`), not the UUID.
  Responses are `{meta:{rc,msg}, data:[]}`; `rc != "ok"` is an error.
- Wired clients use `wired-tx_bytes` etc. and carry `sw_mac`/`sw_port`;
  wireless clients use `tx_bytes` and carry `ap_mac`/`essid`. `stat/sta` has
  no client names; take them from the Integration API by MAC.

## Versioning
- ufi uses semantic versioning with git tags (vX.Y.Z). Go stamps the
  version, commit and dirty flag into the binary (`internal/version`);
  never hard-code a version.
- Releases are cut by the user, not per PR. Never create or push a tag
  unless asked.
- Every user-visible change adds a line to CHANGELOG.md under
  "Unreleased" (Added / Changed / Changed (breaking) / Fixed / Security).
- Breaking: renaming or removing a command, flag or `UFI_*` variable;
  changing a `--json` shape or a field's meaning; changing what an exit code
  means. While 0.x, breaking changes bump the minor (0.1.x -> 0.2.0) and
  features and fixes bump the patch; from 1.0, major/minor/patch as usual.
  The most significant change since the last release decides.
- `unifi.APIVersion` is the Integration API spec the registry was built
  from; bump it only together with the registry and TestRegistryCoversSpec.
- `unifi.TestedWith` (shown by `ufi --version` and README "Compatibility",
  kept in sync by TestCompatibilityDocs) gains a version only after a live
  `ufi config --check` and the main commands against a console running it.
  Never add one from release notes.

## Releasing
- Pushing a tag vX.Y.Z runs `.github/workflows/release.yml`: tests,
  GoReleaser (`.goreleaser.yaml`: darwin/arm64, linux/amd64, linux/arm64 archives,
  `.deb` packages, checksums, a GitHub release whose notes are the
  CHANGELOG section `## [X.Y.Z]`, which must exist), then
  `internal/tools/brewformula` writes `Formula/ufi.rb` into
  `laraande/homebrew-tap` using the `HOMEBREW_TAP_TOKEN` secret.
- Homebrew uses a formula, not a GoReleaser cask: formulas work on Linux
  and aren't quarantined, so the unsigned binary runs on macOS.
- Before tagging: a release PR turns "Unreleased" into
  `## [X.Y.Z] - YYYY-MM-DD` and adds the link at the bottom. Tags are
  created by the user, never by Claude unless asked.
- CI's `release-check` job runs `goreleaser check` and a snapshot build on
  every PR. GoReleaser's version is pinned in both workflows; update them
  together.

## Toolchain
- Platforms: macOS on Apple Silicon, and Linux on amd64 and arm64 (e.g. a
  64-bit Raspberry Pi). Intel Macs and Windows are not built, tested or
  packaged.
- Go 1.27 (track the latest stable release; Go supports only the newest two).
- golangci-lint v2, config in `.golangci.yml`.

## Layout
- `internal/unifi`: client, pager, GET-only transport, cert pinning, typed
  models (sites, devices, clients), and `resources.go`, the registry of every
  GET endpoint. Add new endpoints to the registry, not as ad-hoc calls.
  `TestRegistryCoversSpec` must list every spec GET.
- `internal/cli`: cobra commands (`sites`, `devices`, `clients`, `networks`,
  `wifi`, `network-usage`, `resources`, `list`, `show`, `api`, `config`, `version`; internal API:
  `traffic`, `ports`, `health`, `internal-api` in `internal.go`)
- `cmd/ufi`: thin `main`
- `internal/unifitest`: TLS httptest server that serves `testdata/` with real
  paging, plus synthetic data and error injection
- `internal/tools/gendocs`: writes `docs/cli/` from the cobra tree
- `skills/ufi/SKILL.md`: Claude Code skill for using ufi, embedded into the
  binary by `skills/embed.go`; `ufi skill [install|uninstall] [--agent
  claude|codex|agents|all] [--dir]` prints and installs it (users), `make
  skill` symlinks it (development). Claude Code is the default, but the skill
  and docs stay agent-neutral (Agent Skills format); `allowed-tools` is a
  Claude Code extension other agents may ignore.
  `allowed-tools` must stay `Bash(ufi *)`, never the secrets tool itself.

## CLI conventions (Claude Code will use this tool too)
- Human-readable tables by default; every command takes `--json`: the API's
  objects unchanged for data commands, ufi's own documented shape for
  network-usage, ports, resources, config and version; show, api and
  internal-api always print JSON.
- Useful `--help` text on every command, with examples.
- Exit codes: 0 ok, 1 usage error, 2 API, auth, TLS, network,
  configuration or local file error, 130 interrupted.
- `ufi skill install/uninstall` are ufi's only writes (local files). They
  only replace or remove a SKILL.md declaring `name: ufi` (never a foreign
  file or a symlink that isn't the ufi skill), check before changing
  anything, and the skill tells Claude never to run them.
- `--host` needs a pin or CA file (never system CAs alone), so it can't
  send the API key to an arbitrary host. The skill tells Claude never to
  pass it.
- No `;` in API paths (Tomcat path parameters, "..;"), checked in cleanPath.

## Testing conventions
- Tests go end to end through the real client and pinned TLS against
  `unifitest.Server`, never a mocked client.
- Resources without fixtures get small synthetic objects in test code. Never
  write to `testdata/` or `testdata/raw/`; the user captures and scrubs fixtures.
- Table output is checked by golden files in `internal/cli/testdata/golden`
  (`go test ./internal/cli -update`).
- `docs/cli` must match the commands (`go run ./internal/tools/gendocs`).
- Every `ufi ...` in `skills/ufi/SKILL.md` must be a real command, resource
  and flag (`TestSkillMatchesCommands`). Update the skill with command changes.

## Tasks
- `Makefile` wraps the common commands (`make help`). `make check` runs what
  CI runs. Keep the targets as thin wrappers; CI calls `go` directly.

## Definition of done
- `go test -race ./...` passes, using `httptest.Server` to serve the files in `testdata/`.
- `golangci-lint run` is clean.
- `README.md`, `docs/cli` and `skills/ufi/SKILL.md` reflect any command changes.
- CHANGELOG.md has an entry for any user-visible change.
- CI (`.github/workflows/ci.yml`) runs tidy, vet, race tests, build and lint
  on every PR (Linux). The test job also runs on macOS on pushes to main and
  manual runs. Actions are pinned to commit SHAs. Update the SHA and the
  version comment together.
- Cloud sessions cannot reach the gateway or the user's secrets: work from `testdata/` only.
