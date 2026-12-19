#!/usr/bin/env python3
"""Rebrand staged VANTA PC package: Helium/Villám Kiwi -> VANTA in UI strings.

- Patches locale .pak files (Chromium pak v5): user-visible "Helium" strings
  become "VANTA". helium:// URLs (functional) and the upstream
  copyright/authors attribution are kept.
- Renames Browser/chrome.exe -> VantaBrowser.exe (+ .sig alongside) and
  helium_update_helper.exe -> VantaUpdateHelper.exe.
- Signed PE binaries (chrome.dll etc.) are NOT byte-patched: that would
  invalidate their Authenticode signature. Their version-info metadata
  therefore still names the upstream authors (file Properties only).
"""
import os, struct, sys

ROOT = os.path.expanduser('~/workspace/projects/villam-kiwi-pc-helium')
STAGE = os.path.join(ROOT, 'build', 'VANTA-PC')
BROWSER = os.path.join(STAGE, 'Browser')

def parse_pak(data):
    ver, enc = struct.unpack_from('<IB', data, 0)
    assert ver == 5, ver
    rc, ac = struct.unpack_from('<HH', data, 8)
    off = 12
    entries = []
    for _ in range(rc + 1):
        rid, roff = struct.unpack_from('<HI', data, off); off += 6
        entries.append((rid, roff))
    aliases = []
    for _ in range(ac):
        rid, target = struct.unpack_from('<HH', data, off); off += 4
        aliases.append((rid, target))
    resources = {}
    for i in range(rc):
        rid, roff = entries[i]
        resources[rid] = data[roff:entries[i + 1][1]]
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

def rebrand_string(s):
    if 'Helium Authors' in s or 'Helium szerzői' in s:
        return s  # upstream copyright attribution stays
    s = s.replace('Villám Kiwit', 'VANTÁt')
    s = s.replace('Villám Kiwi', 'VANTA')
    s = s.replace('Heliumot', 'VANTÁt')
    s = s.replace('Helium', 'VANTA')
    return s

def patch_pak(path):
    data = open(path, 'rb').read()
    enc, resources, aliases = parse_pak(data)
    assert build_pak(enc, resources, aliases) == data, f'roundtrip failed {path}'
    changed = 0
    for rid, raw in list(resources.items()):
        if b'Helium' not in raw and 'Villám Kiwi'.encode() not in raw:
            continue
        try:
            s = raw.decode('utf-8')
        except UnicodeDecodeError:
            continue
        new = rebrand_string(s)
        if new != s:
            resources[rid] = new.encode('utf-8')
            changed += 1
    out = build_pak(enc, resources, aliases)
    # structural re-validation
    enc2, res2, al2 = parse_pak(out)
    assert len(res2) == len(resources) and al2 == aliases
    assert build_pak(enc2, res2, al2) == out
    open(path, 'wb').write(out)
    print(f'{os.path.basename(path)}: {changed} strings rebranded, '
          f'{len(data)} -> {len(out)} bytes')
    return changed

def rename(old, new):
    o, n = os.path.join(BROWSER, old), os.path.join(BROWSER, new)
    if os.path.exists(o) and not os.path.exists(n):
        os.rename(o, n)
        print(f'renamed {old} -> {new}')

if __name__ == '__main__':
    total = 0
    loc = os.path.join(BROWSER, 'locales')
    for f in sorted(os.listdir(loc)):
        if f.endswith('.pak'):
            total += patch_pak(os.path.join(loc, f))
    rename('VillamKiwiBrowser.exe', 'VantaBrowser.exe')
    rename('VillamKiwiBrowser.exe.sig', 'VantaBrowser.exe.sig')
    rename('VillamKiwiUpdateHelper.exe', 'VantaUpdateHelper.exe')
    rename('chrome.exe', 'VantaBrowser.exe')
    rename('chrome.exe.sig', 'VantaBrowser.exe.sig')
    rename('helium_update_helper.exe', 'VantaUpdateHelper.exe')
    print('total strings rebranded:', total)
