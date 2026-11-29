---
name: ufi
description: Inspect the user's home UniFi network (Dream Machine) read-only with the ufi CLI - devices, connected clients, networks/VLANs and subnets, WiFi SSIDs, WANs, firewall zones and policies, DNS, VPN, switching. Use when asked how the home network is set up, what is connected, which VLAN or SSID something is on, or why traffic is allowed or blocked.
allowed-tools: Bash(ufi *)
---

# ufi: read-only UniFi network explorer

`ufi` reads the UniFi Network Integration API on the user's gateway. It can
only send GET and HEAD, so it can never change the network. To change
something, tell the user what to change in the UniFi Network app; there is
no way to do it from here.

`ufi` is a shell alias that runs the binary through `op run`, which injects
the API key from 1Password. The first call may wait for the user to approve
1Password. Never try to read or print the API key, and never call the API
any other way (curl, scripts): if ufi can't do it, say so.

## Start here

- `ufi resources`: every resource ufi can read, with its sub-reads and
  required params.
- `ufi <command> --help`: usage with examples.
- Add `--json` when you will process the output. It prints the API objects
  unchanged and in API order. Tables are for showing the user.

## Commands

| Command | Shows |
|---|---|
| `ufi sites` | Sites and their ids |
| `ufi devices` | Gateway, switches, APs: model, state, IP, firmware |
| `ufi clients` | Connected clients and the device each is connected through |
| `ufi networks` | Networks/VLANs with subnet, DHCP mode and zone |
| `ufi wifi` | SSIDs, security and the network each one uses |
| `ufi network-usage` | Per VLAN: firewall zone, SSIDs, policy counts from/to its zone |
| `ufi list <resource>` | Any list, e.g. `firewall-zones`, `firewall-policies`, `wans`, `dns-policies`, `vpn-servers` |
| `ufi show <resource> <id> [sub]` | One item in full (JSON), e.g. `ufi show devices <id> stats` |
| `ufi get <path>` | Raw GET of an Integration API path; `{siteId}` is filled in |

`--site` picks a site by id, name or reference; with one site it is chosen
automatically. List commands take `--filter` with the API's filter syntax,
e.g. `--filter "state.eq('OFFLINE')"` (strings in single quotes).

## Answering common questions

- **What's on VLAN X?** `ufi networks --json`, then `ufi clients --json`
  and match client IPs against the subnets.
- **Why is traffic allowed or blocked?** `ufi network-usage`, then
  `ufi list firewall-policies --json` and read the policies whose source or
  destination zone is the network's zone. For order,
  `ufi list firewall-policy-ordering --param sourceFirewallZoneId=<id> --param destinationFirewallZoneId=<id>`.
- **Is a device healthy?** `ufi devices`, then `ufi show devices <id> stats`.

## Limits

- The API has no routes, port forwards, DHCP leases, port profiles, events,
  alarms or history. Say so instead of guessing.
- `ufi show networks <id> references` returns HTTP 500 on Network 11.0.104
  (a gateway bug). Use `ufi network-usage` instead.

## Errors

- Exit 1: usage error (bad command, flag, resource, or the site can't be
  chosen). Fix the command.
- Exit 2: API, auth, TLS or config error. Report it to the user and stop;
  don't retry in a loop. A request id in the message helps Ubiquiti support.
- `UNIFI_HOST is not set` (or `UNIFI_API_KEY`) means the alias isn't loaded in
  this shell (the binary ran without `op run`). Ask the user to restart
  Claude Code or run `source ~/.zshrc`.
