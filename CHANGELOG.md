# Changelog

All notable changes to ufi are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and ufi uses
[semantic versioning](https://semver.org): while the version is 0.x, a
minor bump (0.1 → 0.2) may include breaking changes, and patch releases
hold new features and fixes.

## [Unreleased]

The first release. It will become v0.1.0.

### Added

- Read-only client for the UniFi Network Integration API: a transport that
  allows only GET and HEAD, no redirects, and every API path validated.
- Commands for sites, devices, clients, networks, WiFi and network usage, a
  registry of all 41 GET endpoints of API 11.0.97 (`resources`, `list`,
  `show`), and a raw `api` (alias `get`). Every command takes `--json`.
- Commands on the undocumented internal API for traffic and port statistics
  and site health (`traffic`, `ports`, `health`, `internal-api` (alias
  `internal-get`)), limited to
  statistics paths, with secret fields redacted.
- Certificate verification: pin a self-signed console with
  `UFI_CERT_SHA256`, or verify a CA-signed certificate against the system's
  CAs or `UFI_CA_FILE`. There is no option to skip verification.
- API key from exactly one of `UFI_API_KEY_COMMAND`, `UFI_API_KEY_FILE`,
  `UFI_API_KEY` or the systemd credential `ufi-api-key`. The key is
  fetched only when a command calls the console, and never stored or printed.
- `ufi config` (and `--check`) to show and test the settings, `--host` to
  override `UFI_HOST`, and `ufi version` / `--version` with the UniFi
  Network versions ufi is built for and tested with.
- `--debug` / `UFI_DEBUG=1` to log requests and the console's version.
- Shell completion (`ufi completion bash|zsh|fish|powershell`), listed under
  "Setup commands".
- A Claude Code skill (`make skill`), generated CLI docs in `docs/cli`, and
  CI on Linux and macOS.
- MIT license, and a README note that ufi is not affiliated with Ubiquiti.

### Fixed

- Network failures say what happened and what to check ("no response from
  192.168.1.1 within 30s", "refused the connection", "cannot resolve",
  "accepted the connection but did not complete the TLS handshake")
  instead of raw Go errors.
- Usage errors name what the command expects and point to its `--help`;
  `ufi sites extra` no longer reports an "unknown command"; `ufi help nope`
  exits 1. Settings errors from data commands point to `ufi config`.
- `ufi config --check` names the settings that need attention, or says the
  gateway check failed. `--json` gives `{ok, settings: [...]}` in check order, with `null`
  for unset values.
- Ctrl-C exits 130 with "ufi: interrupted".
- A 401/403 hint no longer names `UFI_API_KEY` when the key came from
  elsewhere; `--host` errors name `--host`; a host without `https://` gets a
  suggestion.
- Help for `networks` and `show` no longer recommends the `references`
  sub-read, which returns 500 on 11.0.104.
- Tables have no trailing spaces, zero rates show `0 b/s`, and rates use
  `Mb/s` throughout. JSON no longer escapes `<`, `>` and `&`.
- `--version` honors `--json`.
- Help is accurate about `--json`: `show`, `api` and `internal-api` always
  print JSON and no longer list `--json` as a switch, and `network-usage`,
  `config` and `version` describe their JSON shapes.
