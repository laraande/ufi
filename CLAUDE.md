# ufi

`ufi` is a read-only Go CLI for exploring a home UniFi network (Dream Machine) through the
official UniFi Network Integration API. Main use: helping a human and Claude Code
understand how the network is set up.

## Hard rules
- **Read-only.** All HTTP goes through `internal/unifi`, which uses a custom
  `http.RoundTripper` that rejects any method except GET and HEAD. A test must prove
  that POST, PUT, PATCH and DELETE are rejected. Never add write calls.
- **No secrets in the repo.** The API key comes only from the `UNIFI_API_KEY`
  environment variable. Locally:
  `op run --env-file=.env.tpl -- go run ./cmd/ufi <cmd>`.
  `.env.tpl` holds only `op://` references.
- **TLS:** the gateway uses a self-signed certificate. Pin it (fingerprint in
  config). Do not use `InsecureSkipVerify`.

## API facts (verified against the real gateway)
- Base URL: `$UNIFI_HOST/proxy/network/integration/v1`
- Auth header: `X-API-Key`
- List responses are paginated: `{offset, limit, count, totalCount, data[]}`,
  with a default limit of 25. Use one generic pager.
- Site-scoped endpoints take the site UUID (`sites/{id}/...`), not `"default"`.
- Saved real responses are in `testdata/` (sites, devices, clients).

## Layout
- `internal/unifi`: typed client, pager, GET-only transport
- `cmd/ufi`: cobra CLI (`sites`, `devices`, `clients`, `get <path>` raw escape hatch)

## CLI conventions (Claude Code will use this tool too)
- Human-readable tables by default; every command takes `--json`.
- Useful `--help` text on every command, with examples.
- Exit codes: 0 ok, 1 usage error, 2 API/auth error.

## Definition of done
- `go test ./...` passes, using `httptest.Server` to serve the files in `testdata/`.
- `golangci-lint run` is clean.
- Cloud sessions cannot reach the gateway or 1Password: work from `testdata/` only.
