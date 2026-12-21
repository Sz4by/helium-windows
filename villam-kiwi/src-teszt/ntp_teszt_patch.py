#!/usr/bin/env python3
"""VANTA Teszt new tab: same built-in page as VANTA. The GX
resource panel is the browser sidebar small window (sidePanel,
left-aligned), opened by the toolbar GX button or the fixed
left-edge GX button on web pages; it is never a page and no local
IP is shown, so the new tab carries no GX link (the previous
127.0.0.1 link was removed at the user's request 2026-12-21).
Only the teszt stage's resources.pak is patched; the main VANTA
pak is never touched by this script.

Usage: ntp_teszt_patch.py <browser_dir>
Idempotent: an already-patched pak is refreshed in place.
"""
import gzip
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'src'))
from villam_scheme import parse_pak, build_pak
from ntp_patch import vanta_html, MARKER

def teszt_html(scheme):
    return vanta_html(scheme)

def main(browser_dir):
    pak = os.path.join(browser_dir, 'resources.pak')
    if not os.path.isfile(pak):
        raise SystemExit(f'no resources.pak in {browser_dir}')
    data = open(pak, 'rb').read()
    enc, resources, aliases = parse_pak(data)
    assert build_pak(enc, resources, aliases) == data, f'roundtrip {pak}'
    scheme = 'villam' if b'villam://' in data else 'chrome'
    hits = []
    for rid, raw in resources.items():
        dec = raw
        if raw[:3] == b'\x1f\x8b\x08':
            try:
                dec = gzip.decompress(raw)
            except Exception:
                continue
        if MARKER in dec or (b'<ntp-app>' in dec and b'new_tab_page.js' in dec):
            hits.append(rid)
            if b'villam://' in dec:
                scheme = 'villam'
    if len(hits) != 1:
        raise SystemExit(f'NTP resource hits={hits} in {pak}, expected exactly 1')
    rid = hits[0]
    resources[rid] = gzip.compress(teszt_html(scheme), compresslevel=6, mtime=0)
    out = build_pak(enc, resources, aliases)
    enc2, res2, al2 = parse_pak(out)
    assert len(res2) == len(resources) and al2 == aliases
    dec = gzip.decompress(res2[rid])
    assert MARKER in dec and b'127.0.0.1:17331' not in dec and b'gx-left' not in dec
    open(pak, 'wb').write(out)
    print(f'{pak}: teszt NTP resource {rid} -> VANTA (GX oldalsav, IP nelkul) '
          f'({len(data)} -> {len(out)} bytes)')

if __name__ == '__main__':
    main(sys.argv[1])
