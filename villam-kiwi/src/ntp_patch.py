#!/usr/bin/env python3
"""Build the VANTA new tab page into the browser itself.

User requirement 2026-12-20: the tiled VANTA new tab must be built
into the browser start screen, NOT an extension override. The native
new tab page HTML lives in resources.pak (the resource containing
<ntp-app>); this replaces that resource with a self-contained VANTA
page (logo, Google search box, tiles), dark in dark mode and white
in light mode via prefers-color-scheme. No JavaScript, no external
files, so WebUI CSP cannot break it. The VantaNTP extension keeps
only the QR dark-mode fix; its newtab override is removed.

Usage: ntp_patch.py <browser_dir>
Idempotent: an already-patched pak is detected by the VANTA marker.
Fails loudly if the native NTP resource is not found exactly once.
"""
import gzip
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from villam_scheme import parse_pak, build_pak

MARKER = b'VANTA-BUILTIN-NTP'

def vanta_html(scheme):
    return f"""<!doctype html>
<!-- {MARKER.decode()} -->
<html lang="hu"><head><meta charset="utf-8"><title>VANTA</title>
<meta name="color-scheme" content="dark light">
<link rel="preconnect" href="https://www.google.com">
<link rel="preconnect" href="https://www.youtube.com">
<link rel="preconnect" href="https://netmozi.com">
<link rel="preconnect" href="https://szaby.pages.dev">
<link rel="dns-prefetch" href="https://www.google.com">
<link rel="dns-prefetch" href="https://www.youtube.com">
<link rel="dns-prefetch" href="https://netmozi.com">
<link rel="dns-prefetch" href="https://szaby.pages.dev">
<style>
*{{box-sizing:border-box}}
body{{margin:0;min-height:100vh;color:#fff;font-family:"Segoe UI Variable Text","Segoe UI",system-ui,Arial,sans-serif;
 display:flex;flex-direction:column;align-items:center;justify-content:center;padding:32px 20px;
 background:radial-gradient(900px 520px at 50% -10%,#161616 0%,#050505 55%,#000 100%)}}
.logo{{width:104px;height:104px;border-radius:28px;background:#000;color:#fff;display:flex;align-items:center;justify-content:center;
 font-size:64px;font-weight:800;box-shadow:0 18px 44px rgba(0,0,0,.55),0 0 0 1px rgba(255,255,255,.14)}}
h1{{font-size:34px;font-weight:650;letter-spacing:.4px;margin:20px 0 6px}}
.sub{{color:#a8a8a8;font-size:14px;margin:0 0 30px}}
form{{width:min(680px,92vw)}}
.search{{display:flex;align-items:center;gap:12px;padding:6px 8px 6px 24px;border-radius:999px;
 background:rgba(255,255,255,.06);border:1px solid rgba(255,255,255,.14);
 box-shadow:0 14px 36px rgba(0,0,0,.45)}}
input{{flex:1;min-width:0;background:none;border:0;outline:0;color:#fff;font-size:17px;padding:12px 0}}
input::placeholder{{color:#9a9a9a}}
button{{flex:none;border:0;cursor:pointer;border-radius:999px;padding:12px 24px;font-size:15px;font-weight:600;background:#fff;color:#0a0a0a}}
.tiles{{margin-top:34px;display:grid;grid-template-columns:repeat(4,minmax(104px,132px));gap:14px;justify-content:center}}
.tile{{display:flex;flex-direction:column;align-items:center;gap:10px;padding:20px 10px 16px;border-radius:20px;
 color:#fff;text-decoration:none;font-size:14px;font-weight:550;
 background:rgba(255,255,255,.05);border:1px solid rgba(255,255,255,.10)}}
.tile:hover{{transform:translateY(-3px);background:rgba(255,255,255,.10);border-color:rgba(255,255,255,.35)}}
.tile:focus-visible,button:focus-visible{{outline:2px solid #fff;outline-offset:3px}}
.search{{transition:border-color .15s,background .15s,box-shadow .15s}}
.search:focus-within{{border-color:rgba(255,255,255,.65);background:rgba(255,255,255,.09);box-shadow:0 14px 36px rgba(0,0,0,.45),0 0 0 4px rgba(255,255,255,.08)}}
.tile{{transition:transform .15s,background .15s,border-color .15s}}
button{{transition:transform .12s,opacity .12s}}button:hover{{opacity:.88}}button:active{{transform:scale(.97)}}
@keyframes rise{{from{{opacity:0;transform:translateY(10px)}}to{{opacity:1;transform:none}}}}
body>*{{animation:rise .35s ease both}}body>*:nth-child(2){{animation-delay:.04s}}body>*:nth-child(3){{animation-delay:.08s}}body>*:nth-child(4){{animation-delay:.12s}}body>*:nth-child(5){{animation-delay:.16s}}
@media(prefers-reduced-motion:reduce){{body>*{{animation:none}}.tile,button,.search{{transition:none}}}}
.tile .ic{{width:44px;height:44px;border-radius:14px;display:flex;align-items:center;justify-content:center;
 background:rgba(255,255,255,.10);font-size:19px;font-weight:700}}
@media(prefers-color-scheme:light){{
body{{color:#111;background:radial-gradient(900px 520px at 50% -10%,#ffffff 0%,#f4f4f4 55%,#ececec 100%)}}
.sub{{color:#555}}
.search{{background:rgba(0,0,0,.04);border-color:rgba(0,0,0,.14);box-shadow:0 14px 36px rgba(0,0,0,.10)}}
input{{color:#111}}input::placeholder{{color:#777}}
button{{background:#111;color:#fff}}
.tile{{color:#111;background:rgba(0,0,0,.04);border-color:rgba(0,0,0,.10)}}
.tile:hover{{background:rgba(0,0,0,.08);border-color:rgba(0,0,0,.35)}}
.search:focus-within{{border-color:rgba(0,0,0,.55);background:rgba(0,0,0,.06);box-shadow:0 14px 36px rgba(0,0,0,.10),0 0 0 4px rgba(0,0,0,.06)}}
.tile:focus-visible,button:focus-visible{{outline-color:#111}}
.tile .ic{{background:rgba(0,0,0,.08)}}
}}
@media(max-width:640px){{.tiles{{grid-template-columns:repeat(2,minmax(120px,150px))}}h1{{font-size:28px}}}}
</style></head>
<body>
<div class="logo">V</div>
<h1>VANTA</h1>
<p class="sub">Gyors, tiszta, reklámmentes</p>
<form action="https://www.google.com/search" method="get">
 <div class="search">
  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" style="flex:none;opacity:.75"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.8-3.8"/></svg>
  <input name="q" placeholder="Keresés Google-lal vagy webcím" autofocus autocomplete="off">
  <input type="hidden" name="hl" value="hu">
  <button type="submit">Keresés</button>
 </div>
</form>
<div class="tiles">
 <a class="tile" href="https://szaby.pages.dev/"><span class="ic">S</span>Szaby</a>
 <a class="tile" href="https://www.youtube.com/"><span class="ic">&#9654;</span>YouTube</a>
 <a class="tile" href="https://netmozi.com/"><span class="ic">N</span>NetMozi</a>
 <a class="tile" href="{scheme}://settings/"><span class="ic">&#9881;</span>Beállítások</a>
</div>
</body></html>
""".encode('utf-8')

def patch_pak_ntp(path, scheme):
    data = open(path, 'rb').read()
    enc, resources, aliases = parse_pak(data)
    assert build_pak(enc, resources, aliases) == data, f'roundtrip {path}'
    hits = []
    for rid, raw in resources.items():
        dec = raw
        if raw[:3] == b'\x1f\x8b\x08':
            try:
                dec = gzip.decompress(raw)
            except Exception:
                continue
        if MARKER in dec:
            # Already built in: refresh in place so design/speed
            # updates land on an already-patched pak too.
            hits.append(rid)
            continue
        if b'<ntp-app>' in dec and b'new_tab_page.js' in dec:
            hits.append(rid)
    if len(hits) != 1:
        raise SystemExit(f'native NTP resource hits={hits} in {path}, expected exactly 1')
    rid = hits[0]
    resources[rid] = gzip.compress(vanta_html(scheme), compresslevel=6, mtime=0)
    out = build_pak(enc, resources, aliases)
    enc2, res2, al2 = parse_pak(out)
    assert len(res2) == len(resources) and al2 == aliases
    assert MARKER in gzip.decompress(res2[rid])
    open(path, 'wb').write(out)
    print(f'{os.path.basename(path)}: native NTP resource {rid} -> VANTA built-in '
          f'({len(data)} -> {len(out)} bytes)')
    return rid

def main(browser_dir):
    # Windows stage uses villam://, pristine Linux test build chrome://.
    scheme = 'villam'
    pak = os.path.join(browser_dir, 'resources.pak')
    if not os.path.isfile(pak):
        raise SystemExit(f'no resources.pak in {browser_dir}')
    data = open(pak, 'rb').read()
    if b'villam://resources' not in data and b'villam://theme' not in data:
        # gzip resources hide plain strings; check decompressed NTP css link
        enc, resources, _ = parse_pak(data)
        scheme = 'chrome'
        for raw in resources.values():
            if raw[:3] == b'\x1f\x8b\x08':
                try:
                    if b'villam://' in gzip.decompress(raw):
                        scheme = 'villam'
                        break
                except Exception:
                    pass
    patch_pak_ntp(pak, scheme)

if __name__ == '__main__':
    main(sys.argv[1])
