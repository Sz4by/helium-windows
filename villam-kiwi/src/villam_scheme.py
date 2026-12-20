#!/usr/bin/env python3
"""Patch Villám Kiwi PC internal URL scheme: chrome:// -> villam://.

User-approved 2026-12-19 ("Át tudod írni minden működjön jól villam:// ?")
after being told this invalidates the upstream Authenticode signature of
chrome.dll (SmartScreen/Defender risk accepted by user).

All replacements are same-length (chrome=6, helium=6, villam=6), so binary
offsets never move:
  chrome-untrusted:// -> villam-untrusted://
  chrome-search://    -> villam-search://
  chrome://           -> villam://
  helium://           -> villam://
  (plus UTF-16LE variants)
Scheme-registration strings (standalone, context-matched so unrelated
"chrome" strings like policy names are untouched):
  ...chrome-extension / isolated-app / chrome / chrome-search table
  view-source / chrome / version  (omnibox internal-page table)
  chrome / devtools scheme table
  standalone chrome-untrusted -> villam-untrusted
  standalone helium -> chrome   (keeps old chrome:// URLs working as an
                                 alias that canonicalizes to villam://;
                                 helium:// stops existing)
chrome-extension:// is deliberately NOT renamed: extension URLs/IDs in
existing profiles stay valid.
resources.pak WebUI JS is gzip-compressed per resource; those resources are
decompressed, patched, recompressed and the pak rebuilt (IDs/aliases kept).
Locale paks get the plain byte rules (helium:// help strings -> villam://).

Usage: villam_scheme.py <browser_dir>   (Linux test dir or Windows stage)
Prints a patch inventory; fails loudly if a required pattern is missing
(so an upstream update that changes layout cannot silently half-patch).
"""
import gzip
import os
import re
import struct
import sys

PLAIN_RULES = [
    (b'chrome-untrusted://', b'villam-untrusted://'),
    (b'chrome-search://', b'villam-search://'),
    (b'chrome://', b'villam://'),
    (b'helium://', b'villam://'),
]
UTF16_RULES = [
    (a.decode().encode('utf-16-le'), b.decode().encode('utf-16-le'))
    for a, b in PLAIN_RULES
]

WEBSTORE_RULES = [
    # Helium/ungoogled domain substitution neuters Google hosts to a
    # fake .qjz9zk TLD, so the theme/extension "open in web store"
    # link lands on ERR_BLOCKED_BY_CLIENT. Point the web store hosts
    # back at the real store, same length. NO userinfo padding: the
    # earlier aa@ form broke Google's consent continue URL
    # (consent.google.com error page). http + /%2e/ pads to the same
    # length, the store 302-redirects to the clean https detail URL
    # (curl-verified 200, no consent hop), and HSTS upgrades anyway.
    (b'https://chromewebstore.9oo91e.qjz9zk/', b'http://chromewebstore.google.com/%2e/'),
    # migrate binaries patched with the old aa@ form
    (b'https://aa@chromewebstore.google.com/', b'http://chromewebstore.google.com/%2e/'),
    (b'chrome.9oo91e.qjz9zk/webstore', b'chrome.google.com////webstore'),
]

def apply_plain(data):
    counts = {}
    for a, b in WEBSTORE_RULES:
        assert len(a) == len(b)
        n = data.count(a)
        if n:
            data = data.replace(a, b)
            counts[a.decode()] = n
    for a, b in PLAIN_RULES + UTF16_RULES:
        n = data.count(a)
        if n:
            data = data.replace(a, b)
            counts[(a.decode('utf-16-le')+' (utf16)') if b'\x00' in a else a.decode()] = n
    return data, counts

def patch_binary(path, required=True):
    data = open(path, 'rb').read()
    orig_len = len(data)
    inventory = {}

    # 1. scheme-registration table: chrome-extension/isolated-app/chrome/chrome-search
    pat = re.compile(rb'(isolated-app\x00+)chrome(\x00+)chrome-search\x00')
    data, n = pat.subn(lambda m: m.group(1)+b'villam'+m.group(2)+b'villam-search\x00', data)
    inventory['scheme-table chrome+chrome-search'] = n
    # 2. omnibox table view-source/chrome/version
    pat = re.compile(rb'(view-source\x00)chrome(\x00+version\x00)')
    data, n = pat.subn(lambda m: m.group(1)+b'villam'+m.group(2), data)
    inventory['view-source/chrome table'] = n
    # 3. chrome/devtools scheme table (padding varies by platform)
    pat = re.compile(rb'\x00chrome(\x00+)devtools\x00')
    data, n = pat.subn(lambda m: b'\x00villam'+m.group(1)+b'devtools\x00', data)
    inventory['chrome/devtools table'] = n
    # 3b. app/chrome/.../chrome-extension/devtools table (Linux layout)
    pat = re.compile(rb'(\x00app\x00)chrome(\x00+)')
    data, n = pat.subn(lambda m: m.group(1)+b'villam'+m.group(2), data)
    inventory['app/chrome table'] = n
    # 4. standalone chrome-untrusted scheme strings
    n = data.count(b'\x00chrome-untrusted\x00')
    data = data.replace(b'\x00chrome-untrusted\x00', b'\x00villam-untrusted\x00')
    inventory['standalone chrome-untrusted'] = n
    # 5. standalone helium alias -> chrome (old chrome:// keeps working)
    n = data.count(b'\x00helium\x00')
    data = data.replace(b'\x00helium\x00', b'\x00chrome\x00')
    inventory['standalone helium->chrome alias'] = n
    # 6. all URL literals
    data, counts = apply_plain(data)
    inventory.update(counts)

    assert len(data) == orig_len
    if required:
        missing = [k for k in ('scheme-table chrome+chrome-search',
                               'standalone chrome-untrusted')
                   if not inventory.get(k)]
        if missing:
            raise SystemExit(f'REQUIRED PATTERN MISSING in {path}: {missing} '
                             f'(inventory={inventory}) - not writing')
    open(path, 'wb').write(data)
    print(f'{os.path.basename(path)}: {inventory}')
    return inventory

def parse_pak(data):
    ver, enc = struct.unpack_from('<IB', data, 0)
    assert ver == 5, ver
    rc, ac = struct.unpack_from('<HH', data, 8)
    off = 12
    entries = []
    for _ in range(rc + 1):
        rid, roff = struct.unpack_from('<HI', data, off)
        off += 6
        entries.append((rid, roff))
    aliases = []
    for _ in range(ac):
        rid, target = struct.unpack_from('<HH', data, off)
        off += 4
        aliases.append((rid, target))
    resources = {}
    for i in range(rc):
        resources[entries[i][0]] = data[entries[i][1]:entries[i + 1][1]]
    return enc, resources, aliases

def build_pak(enc, resources, aliases):
    ids = sorted(resources)
    header_size = 12 + 6 * (len(ids) + 1) + 4 * len(aliases)
    out = bytearray(struct.pack('<IB3xHH', 5, enc, len(ids), len(aliases)))
    body = bytearray()
    offset = header_size
    for rid in ids:
        out += struct.pack('<HI', rid, offset)
        body += resources[rid]
        offset += len(resources[rid])
    out += struct.pack('<HI', 0, offset)
    for rid, target in aliases:
        out += struct.pack('<HH', rid, target)
    assert len(out) == header_size
    return bytes(out) + bytes(body)

def patch_pak(path):
    data = open(path, 'rb').read()
    enc, resources, aliases = parse_pak(data)
    assert build_pak(enc, resources, aliases) == data, f'roundtrip {path}'
    changed = 0
    total = {}
    for rid, raw in list(resources.items()):
        if raw[:3] == b'\x1f\x8b\x08':  # gzip WebUI JS/CSS resource
            try:
                dec = gzip.decompress(raw)
            except Exception:
                continue
            new, counts = apply_plain(dec)
            if new != dec:
                resources[rid] = gzip.compress(new, compresslevel=6, mtime=0)
                changed += 1
                for k, v in counts.items():
                    total[k] = total.get(k, 0) + v
        else:
            new, counts = apply_plain(raw)
            if new != raw:
                resources[rid] = new
                changed += 1
                for k, v in counts.items():
                    total[k] = total.get(k, 0) + v
    out = build_pak(enc, resources, aliases)
    enc2, res2, al2 = parse_pak(out)
    assert len(res2) == len(resources) and al2 == aliases
    assert build_pak(enc2, res2, al2) == out
    open(path, 'wb').write(out)
    print(f'{os.path.basename(path)}: {changed} resources patched {total}, '
          f'{len(data)} -> {len(out)} bytes')
    return total

def main(browser_dir):
    # main binary: Linux 'helium' or Windows 'chrome.dll'
    for name in ('helium', 'chrome.dll'):
        p = os.path.join(browser_dir, name)
        if os.path.isfile(p) and not os.path.islink(p):
            patch_binary(p)
    for name in ('resources.pak', 'chrome_100_percent.pak',
                 'chrome_200_percent.pak'):
        p = os.path.join(browser_dir, name)
        if os.path.isfile(p):
            patch_pak(p)
    loc = os.path.join(browser_dir, 'locales')
    if os.path.isdir(loc):
        for f in sorted(os.listdir(loc)):
            if f.endswith('.pak'):
                patch_pak(os.path.join(loc, f))

if __name__ == '__main__':
    main(sys.argv[1])
