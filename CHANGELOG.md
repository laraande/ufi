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
  `show`), and a raw `get`. Every command takes `--json`.
- Commands on the undocumented internal API for traffic and port statistics
  and site health (`traffic`, `ports`, `health`, `internal-get`), limited to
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
- A Claude Code skill (`make skill`), generated CLI docs in `docs/cli`, and
  CI on Linux and macOS.
- MIT license, and a README note that ufi is not affiliated with Ubiquiti.

### Fixed

- `--version` honors `--json`.
- Help is accurate about `--json`: `show`, `get` and `internal-get` always
  print JSON and no longer list `--json` as a switch, and `network-usage`,
  `config` and `version` describe their JSON shapes.
