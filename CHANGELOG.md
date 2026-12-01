# Changelog

All notable changes to ufi are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and ufi uses
[semantic versioning](https://semver.org): while the version is 0.x, a
minor bump (0.1 → 0.2) may include breaking changes, and patch releases
hold new features and fixes.

## [Unreleased]

### Fixed

- GitHub releases get the CHANGELOG section as their notes (v0.1.0's were
  empty).

## [0.1.0] - 2026-11-30

The first release.

### Added

- A read-only command-line explorer for a UniFi console through the UniFi
  Network Integration API (built for 11.0.97, tested with 11.0.104). Every
  request goes through a transport that allows only GET and HEAD; redirects
  and environment proxies are refused, and every API path is validated.
- Commands for sites, devices, clients, networks (with subnets and DHCP),
  WiFi broadcasts, and `network-usage` (each network's firewall zone, SSIDs
  and policy counts).
- `resources` and `list` for all 41 GET endpoints of the API, `show` for one
  item in full (device ports and radios, statistics), and `api` for a raw
  GET of any path.
- Traffic and port statistics from the network app's undocumented internal
  API: `traffic` (per-client bytes and the switch port or AP each client is
  on), `ports` (link, clients, bytes, errors, drops, PoE), `health`, and a
  raw `internal-api`. Limited to statistics paths, with secret fields
  redacted.
- Tables for people and `--json` for scripts and agents; `--filter` with
  the API's filter syntax on `devices`, `clients`, `networks`, `wifi` and
  `list`.
- Certificate verification without an insecure option: pin the console's
  self-signed certificate with `UFI_CERT_SHA256`, or verify a CA-signed one
  against the system's CAs or `UFI_CA_FILE`. `--host` overrides `UFI_HOST`
  and needs a pin or CA file.
- The API key from exactly one of `UFI_API_KEY_COMMAND` (any password
  manager or secrets agent), `UFI_API_KEY_FILE`, `UFI_API_KEY`, or the
  systemd credential `ufi-api-key`. It is fetched only when a command calls
  the console, and never stored, logged or printed.
- `ufi config` (with `--check`) to show where each setting comes from and
  test the whole setup; errors that say what to check and point to
  `ufi config` or a command's `--help`.
- `ufi version` / `--version` with the UniFi Network versions ufi is built
  for and tested with; `config --check` notes an untested console version.
- `--debug` / `UFI_DEBUG=1` to log requests and the console's version,
  never the key.
- Exit codes 0 (ok), 1 (usage), 2 (API, auth, TLS, network,
  configuration or local file) and 130 (interrupted).
- Shell completion for bash, zsh and fish.
- Prebuilt binaries for macOS on Apple Silicon and Linux (amd64 and arm64),
  `.deb` packages
  for Debian, Ubuntu and Raspberry Pi OS, and a Homebrew formula
  (`brew install laraande/tap/ufi`), built by a release workflow on each
  version tag.
- An agent skill built into the binary (Agent Skills format): `ufi skill`
  prints it and `ufi skill install` installs it for Claude Code (default),
  Codex, the vendor-neutral `~/.agents/skills`, or any `--dir`, always
  matching the installed version (`--dry-run` shows what would change); `ufi config` shows when
  the installed copy is outdated. Install and uninstall only ever touch
  ufi's own skill; the README and Homebrew caveats say to run
  `ufi skill uninstall` before uninstalling ufi. Plus CLI reference docs
  in `docs/cli`, and CI on Linux and macOS.
- MIT license. ufi is not affiliated with Ubiquiti.

[Unreleased]: https://github.com/laraande/ufi/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/laraande/ufi/releases/tag/v0.1.0
