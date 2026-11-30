#!/usr/bin/env python3
"""Scrub UniFi API captures in testdata/raw/*.json into testdata/*.json.

Replacements are consistent across all files in one run, so cross-references
(e.g. a client's uplinkDeviceId -> a device id) still line up.

  MAC addresses  -> 02:00:00:xx:xx:xx   (locally administered range)
  UUIDs          -> 00000000-0000-4000-8000-00000000000N
  ObjectIds      -> 24-hex fakes (the internal API's ids)
  IPv4 addresses -> 10.<k>.<j>.<last octet>   (each /24 gets its own fake prefix)
  IPv6 addresses -> 2001:db8:<k>::<n>, fe80::<n>   (each /64 keeps one prefix)
  names, SSIDs, uplink/port/ISP names, domains, city, comments
                 -> device-N / client-N / ssid-N / port-N / ...
  serials        -> derived from the fake MAC, or SERIAL-N
  keys, tokens, hashes (x_authkey, guest_token, ...) -> REDACTED
  latitude/longitude -> 0

Name files after what they hold, so names get the right kind: the
Integration API's sites.json, devices.json, clients.json, and the internal
API's internal-clients.json (stat/sta), internal-devices.json (stat/device),
internal-health.json (stat/health).

Afterwards, every string value that is left is printed so you can check by eye
for anything personal the rules missed.

Usage: python3 scripts/scrub_fixtures.py [raw_dir] [out_dir]
"""
import ipaddress
import json
import re
import sys
from pathlib import Path

RAW = Path(sys.argv[1] if len(sys.argv) > 1 else "testdata/raw")
OUT = Path(sys.argv[2] if len(sys.argv) > 2 else "testdata")

MAC_RE = re.compile(r"\b[0-9a-fA-F]{2}(?:[:-][0-9a-fA-F]{2}){5}\b")
UUID_RE = re.compile(
    r"\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b"
)
IP_RE = re.compile(r"\b(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\b")
# One pass over both families, IPv6 first, so an IPv4-mapped IPv6 address
# (::ffff:192.0.2.5) is handled as a whole and never rewritten twice.
ADDR_RE = re.compile(
    r"(?P<v6>(?<![\w:.])(?:[0-9a-fA-F]{0,4}:){2,7}"
    r"(?:\d{1,3}(?:\.\d{1,3}){3}|[0-9a-fA-F]{0,4})(?![\w:.]))"
    r"|(?P<v4>\b\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}\b)"
)
OBJECTID_RE = re.compile(r"^[0-9a-fA-F]{24}$")
HEX12_RE = re.compile(r"^[0-9a-fA-F]{12}$")
NAME_KEYS = {"name", "hostname", "displayName", "deviceName"}
# Free text that names something in the user's network, by the kind of fake.
TEXT_KEYS = {
    "essid": "ssid",
    "network": "network",
    "network_name": "network",
    "last_connection_network_name": "network",
    "last_uplink_name": "device",
    "uplink_device_name": "device",
    "gw_name": "device",
    "local_port_name": "port",
    "port_descr": "port",
    "isp_name": "isp",
    "isp_organization": "isp",
    "domain_name": "domain",
    "device_domain": "domain",
    "snmp_location": "location",
    "snmp_contact": "contact",
    "comment": "comment",
    "city": "city",
    "region": "region",
}
SERIAL_KEYS = {"serial", "sfp_serial"}
SECRET_RE = re.compile(r"(?i)(authkey|vwirekey|hostkey|_key$|token|secret|password|passphrase|psk|hash_id|anon_client_id|sha_?256)")
GEO_KEYS = {"latitude", "longitude", "lat", "lng", "lon"}
# Strings that are fine to keep, so they don't clutter the review list.
SAFE_VALUES = {"default", "Default"}
SAFE_RE = re.compile(r"^(Port|SFP\+?|WAN|LAN)\s*\d*$")

macs, uuids, objectids, prefixes, prefixes6, ip6s, names, serials = {}, {}, {}, {}, {}, {}, {}, {}
leftover = set()


def fake_mac(m):
    key = m.group(0).lower().replace("-", ":")
    if key not in macs:
        n = len(macs) + 1
        macs[key] = "02:00:00:{:02x}:{:02x}:{:02x}".format(
            (n >> 16) & 0xFF, (n >> 8) & 0xFF, n & 0xFF
        )
    return macs[key]


def fake_uuid(m):
    key = m.group(0).lower()
    if key not in uuids:
        uuids[key] = "00000000-0000-4000-8000-{:012d}".format(len(uuids) + 1)
    return uuids[key]


def fake_addr(m):
    if m.group("v6"):
        return fake_ip6(m.group("v6"))
    return fake_ip(IP_RE.fullmatch(m.group("v4")))


def fake_ip(m):
    octets = [int(x) for x in m.groups()]
    if any(o > 255 for o in octets):
        return m.group(0)  # not an IP (e.g. a version string)
    prefix = tuple(octets[:3])
    if prefix not in prefixes:
        k = len(prefixes) + 1
        prefixes[prefix] = (10, (k >> 8) & 0xFF, k & 0xFF)
    a, b, c = prefixes[prefix]
    return f"{a}.{b}.{c}.{octets[3]}"


def fake_ip6(text):
    try:
        addr = ipaddress.IPv6Address(text)
    except ValueError:
        # Not an address (e.g. a time or an already-faked MAC); still scrub
        # any IPv4 address inside it.
        return IP_RE.sub(fake_ip, text)
    if addr in ip6s:
        return ip6s[addr]
    if addr.ipv4_mapped:
        v4 = IP_RE.sub(fake_ip, str(addr.ipv4_mapped))
        ip6s[addr] = "::ffff:" + v4
        return ip6s[addr]
    if addr.is_link_local:
        fake = ipaddress.IPv6Address(f"fe80::{len(ip6s) + 1:x}")
    elif addr.is_unspecified or addr.is_loopback:
        return text
    else:
        net = ipaddress.IPv6Network((int(addr) >> 64 << 64, 64))
        if net not in prefixes6:
            prefixes6[net] = len(prefixes6) + 1
        fake = ipaddress.IPv6Address(f"2001:db8:{prefixes6[net]:x}::{len(ip6s) + 1:x}")
    ip6s[addr] = str(fake)
    return ip6s[addr]


def fake_objectid(value):
    key = value.lower()
    if key not in objectids:
        objectids[key] = "{:024x}".format(len(objectids) + 1)
    return objectids[key]


def fake_serial(value):
    if value not in serials:
        colon = ":".join(value[i : i + 2] for i in range(0, 12, 2)).lower()
        if HEX12_RE.match(value) and colon in macs:
            serials[value] = macs[colon].replace(":", "").upper()
        else:
            serials[value] = f"SERIAL-{len(serials) + 1}"
    return serials[value]


def kind_for(path):
    p = path.lower()
    for kind in ("client", "device", "site", "network", "wlan"):
        if kind in p:
            return kind
    return "name"


def fake_name(value, kind):
    key = (kind, value)
    if key not in names:
        names[key] = f"{kind}-{sum(1 for k in names if k[0] == kind) + 1}"
    return names[key]


def scrub(obj, path, key=None, parent=None):
    """Scrub obj. key is its JSON key; parent is the key of the enclosing
    object (list items keep the list's key), e.g. "port_table"."""
    if isinstance(obj, dict):
        return {k: scrub(v, path, k, key) for k, v in obj.items()}
    if isinstance(obj, list):
        return [scrub(v, path, key, parent) for v in obj]
    if isinstance(key, str) and key in GEO_KEYS and isinstance(obj, (int, float)):
        return 0
    if not isinstance(obj, str):
        return obj
    if not obj or obj in SAFE_VALUES or SAFE_RE.match(obj):
        return obj
    if isinstance(key, str) and SECRET_RE.search(key):
        return "REDACTED"
    if key in NAME_KEYS:
        kind = "port" if parent == "port_table" else kind_for(path)
        return fake_name(obj, kind)
    if key in TEXT_KEYS:
        return fake_name(obj, TEXT_KEYS[key])
    s = MAC_RE.sub(fake_mac, obj)
    if key in SERIAL_KEYS:
        return fake_serial(obj)
    if OBJECTID_RE.match(s):
        return fake_objectid(s)
    s = UUID_RE.sub(fake_uuid, s)
    s = ADDR_RE.sub(fake_addr, s)
    if s == obj:
        leftover.add((key, obj))
    return s


def main():
    files = sorted(RAW.glob("*.json"))
    if not files:
        sys.exit(f"no *.json files in {RAW}")
    OUT.mkdir(parents=True, exist_ok=True)
    # Two passes: MACs first, so serials (a MAC without colons) map onto them.
    for f in files:
        scrub(json.loads(f.read_text()), f.name)
    leftover.clear()
    serials.clear()
    for f in files:
        data = json.loads(f.read_text())
        (OUT / f.name).write_text(json.dumps(scrub(data, f.name), indent=2) + "\n")
        print(f"scrubbed {f} -> {OUT / f.name}")
    print(
        f"\nreplaced: {len(macs)} MACs, {len(uuids)} UUIDs, {len(objectids)} ObjectIds, "
        f"{len(prefixes)} /24 prefixes, {len(ip6s)} IPv6 addresses, "
        f"{len(names)} names, {len(serials)} serials"
    )
    print("\nRemaining string values -- check for anything personal:")
    for k, v in sorted(leftover, key=lambda kv: (str(kv[0]), kv[1])):
        print(f"  {k}: {v}")


if __name__ == "__main__":
    main()
