#!/usr/bin/env python3
"""Scrub UniFi API captures in testdata/raw/*.json into testdata/*.json.

Replacements are consistent across all files in one run, so cross-references
(e.g. a client's uplinkDeviceId -> a device id) still line up.

  MAC addresses  -> 02:00:00:xx:xx:xx   (locally administered range)
  UUIDs          -> 00000000-0000-4000-8000-00000000000N
  IPv4 addresses -> 10.<k>.<j>.<last octet>   (each /24 gets its own fake prefix)
  name/hostname  -> device-N / client-N / site-N / network-N / name-N

Afterwards, every string value that is left is printed so you can check by eye
for anything personal the rules missed.

Usage: python3 scripts/scrub_fixtures.py [raw_dir] [out_dir]
"""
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
NAME_KEYS = {"name", "hostname", "displayName", "deviceName"}
# Strings that are fine to keep, so they don't clutter the review list.
SAFE_VALUES = {"default", "Default"}

macs, uuids, prefixes, names = {}, {}, {}, {}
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


def scrub(obj, path, key=None):
    if isinstance(obj, dict):
        return {k: scrub(v, path, k) for k, v in obj.items()}
    if isinstance(obj, list):
        return [scrub(v, path, key) for v in obj]
    if isinstance(obj, str):
        if key in NAME_KEYS and obj and obj not in SAFE_VALUES:
            return fake_name(obj, kind_for(path))
        s = MAC_RE.sub(fake_mac, obj)
        s = UUID_RE.sub(fake_uuid, s)
        s = IP_RE.sub(fake_ip, s)
        if s == obj and obj not in SAFE_VALUES:
            leftover.add((key, obj))
        return s
    return obj


def main():
    files = sorted(RAW.glob("*.json"))
    if not files:
        sys.exit(f"no *.json files in {RAW}")
    OUT.mkdir(parents=True, exist_ok=True)
    for f in files:
        data = json.loads(f.read_text())
        (OUT / f.name).write_text(json.dumps(scrub(data, f.name), indent=2) + "\n")
        print(f"scrubbed {f} -> {OUT / f.name}")
    print(
        f"\nreplaced: {len(macs)} MACs, {len(uuids)} UUIDs, "
        f"{len(prefixes)} /24 prefixes, {len(names)} names"
    )
    print("\nRemaining string values -- check for anything personal:")
    for k, v in sorted(leftover, key=lambda kv: (str(kv[0]), kv[1])):
        print(f"  {k}: {v}")


if __name__ == "__main__":
    main()
