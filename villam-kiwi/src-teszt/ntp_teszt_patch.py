#!/usr/bin/env python3
"""VANTA Teszt new tab: same built-in page as VANTA, plus a fixed
left-edge GX button (Opera GX sidebar style) opening the resource
panel, so it is one click away from the start screen too. Only the
teszt stage's resources.pak is patched; the main VANTA pak is never
touched by this script.

Usage: ntp_teszt_patch.py <browser_dir>
Idempotent: an already-patched pak is refreshed in place.
"""
import gzip
import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'src'))
from villam_scheme import parse_pak, build_pak
from ntp_patch import vanta_html, MARKER

GX_BUTTON = b"""
<style>
.gx-left{position:fixed;left:0;top:50%;transform:translateY(-50%);z-index:10;
 display:flex;flex-direction:column;align-items:center;gap:6px;padding:14px 7px;
 border:1px solid rgba(255,255,255,.28);border-left:0;border-radius:0 14px 14px 0;
 background:#000;color:#fff;text-decoration:none;font-weight:700;font-size:13px;
 letter-spacing:.5px;box-shadow:2px 4px 18px rgba(0,0,0,.45);transition:padding .15s,background .15s}
.gx-left:hover{padding-right:12px;background:#161616}
.gx-left .lbl{writing-mode:vertical-rl;font-size:11px;font-weight:600;opacity:.85}
@media(prefers-color-scheme:light){
.gx-left{background:#fff;color:#111;border-color:rgba(0,0,0,.25)}
.gx-left:hover{background:#f0f0f0}}
</style>
<a class="gx-left" href="http://127.0.0.1:17331/"
 title="Er\xc5\x91forr\xc3\xa1sok (RAM, CPU, h\xc3\xa1l\xc3\xb3zat, Gaming m\xc3\xb3d)">
<span>GX</span><span class="lbl">Er\xc5\x91forr\xc3\xa1sok</span></a>
"""

def teszt_html(scheme):
    html = vanta_html(scheme)
    assert b'</body>' in html
    return html.replace(b'</body>', GX_BUTTON + b'</body>')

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
    assert MARKER in dec and b'gx-left' in dec and b'127.0.0.1:17331' in dec
    open(pak, 'wb').write(out)
    print(f'{pak}: teszt NTP resource {rid} -> VANTA + bal GX gomb '
          f'({len(data)} -> {len(out)} bytes)')

if __name__ == '__main__':
    main(sys.argv[1])
