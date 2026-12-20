#!/usr/bin/env python3
import json, os, shutil, zipfile

ROOT = os.path.expanduser('~/workspace/projects/villam-kiwi-pc-helium')
BRAVE = os.path.expanduser('~/workspace/projects/villam-kiwi-pc')
STAGE = os.path.join(ROOT, 'build', 'VANTA-PC')
BACKUP = os.path.expanduser('~/workspace/projects/kiwi-mouse/backup/adblock-szabalyok-2026-12-11')
NETMOZI = os.path.expanduser('~/workspace/proactivity/netmozi-ublock-szabalyok.txt')

if os.path.exists(STAGE):
    shutil.rmtree(STAGE)
os.makedirs(STAGE)

# Browser: official Helium Windows portable zip, locales trimmed hu/en
with zipfile.ZipFile(os.path.join(ROOT, 'downloads', 'helium_0.23.4.1_x64-windows.zip')) as z:
    z.extractall(os.path.join(ROOT, 'build', 'win-extract'))
inner = os.path.join(ROOT, 'build', 'win-extract', 'helium_0.23.4.1_x64-windows')
shutil.copytree(inner, os.path.join(STAGE, 'Browser'))
loc = os.path.join(STAGE, 'Browser', 'locales')
for f in os.listdir(loc):
    if not (f.startswith('hu') or f.startswith('en-')):
        os.remove(os.path.join(loc, f))
hyph = os.path.join(STAGE, 'Browser', 'hyphen-data')
if os.path.isdir(hyph):
    for f in os.listdir(hyph):
        if not (f.startswith('hyph-hu') or f.startswith('hyph-en') or f.startswith('hyph-und') or f == 'manifest.json'):
            os.remove(os.path.join(hyph, f))

# Extensions reused from Brave package stage (same keys/IDs): AdGuard MV2 (off by default),
# monochrome theme, custom NTP. uBlock Origin is embedded in Helium, no folder needed.
ext_root = os.path.join(STAGE, 'Extensions')
os.makedirs(ext_root)
for name, dest in (('AdGuard','AdGuard'), ('VillamKiwiTheme','VantaTheme'), ('VillamKiwiNTP','VantaNTP')):
    shutil.copytree(os.path.join(BRAVE, 'build', 'VillamKiwi-PC', 'Extensions', name),
                    os.path.join(ext_root, dest))
# NTP: modern monochrome design, Google search (src/ntp.html)
shutil.copy(os.path.join(ROOT, 'src', 'ntp.html'),
            os.path.join(ext_root, 'VantaNTP', 'ntp.html'))
# Theme polish (same key/ID, monochrome)
theme_manifest = os.path.join(ext_root, 'VantaTheme', 'manifest.json')
tm = json.load(open(theme_manifest))
# Black frame (user choice 2026-12-20: black frame, blue accent);
# proven in build/black-exp p-themeblack: frame #000000, toolbar #050505.
tm['theme']['colors'].update({'toolbar': [5,5,5], 'omnibox_background': [16,16,16],
    # button_background paints the Windows caption buttons
    # (minimise/maximise/close): white here made them white blocks
    # on the black frame (user screenshot 2026-12-20), keep black.
    'button_background': [0,0,0], 'control_background': [0,0,0],
    'frame': [0,0,0], 'frame_inactive': [8,8,8],
    'frame_incognito': [0,0,0], 'frame_incognito_inactive': [8,8,8],
    'ntp_background': [0,0,0], 'ntp_header': [5,5,5],
    'tab_background_text': [255,255,255], 'tab_background_text_inactive': [255,255,255],
    'tab_background': [0,0,0], 'background_tab': [0,0,0]})
tm['theme'].setdefault('tints', {}).update({'frame': [0,0,0.0], 'background_tab': [0,0,0.0]})
tm['version'] = '1.5'
tm['name'] = 'VANTA Monochrome'
tm['homepage_url'] = 'https://szaby.pages.dev/'
json.dump(tm, open(theme_manifest, 'w'), indent=1)
cached = os.path.join(ext_root, 'VantaTheme', 'Cached Theme.pak')
if os.path.exists(cached):
    os.remove(cached)

# VantaNTP: QR fix content script + Google search override. The
# mandatory DefaultSearchProvider registry policy did not land on
# the user's Windows (omnibox stayed DuckDuckGo, 2026-12-20), and
# externally written search prefs are HMAC-reset there; an
# extension search_provider override is enforced by the browser
# itself. New tab stays built into resources.pak, no override here.
ntp_manifest = os.path.join(ext_root, 'VantaNTP', 'manifest.json')
nm = json.load(open(ntp_manifest))
nm.pop('chrome_url_overrides', None)
nm['name'] = 'VANTA QR javítás'
nm['version'] = '1.6'
nm['homepage_url'] = 'https://szaby.pages.dev/'
nm['chrome_settings_overrides'] = {'search_provider': {
    'name': 'Google', 'keyword': 'google.com',
    'search_url': 'https://www.google.com/search?q={searchTerms}&hl=hu',
    'suggest_url': 'https://www.google.com/complete/search?client=chrome&q={searchTerms}&hl=hu',
    'favicon_url': 'https://www.google.com/favicon.ico',
    'encoding': 'UTF-8', 'is_default': True}}
nm['content_scripts'] = [{'matches': ['http://*/*', 'https://*/*'],
    'js': ['qr-fix.js'], 'run_at': 'document_idle', 'all_frames': True}]
json.dump(nm, open(ntp_manifest, 'w'), indent=1)
shutil.copy(os.path.join(ROOT, 'src', 'qr-fix.js'),
            os.path.join(ext_root, 'VantaNTP', 'qr-fix.js'))

# VANTA icon is generated separately (black rounded square, white V + lightning)
shutil.copy(os.path.join(ROOT, 'src', 'Vanta.ico'), os.path.join(STAGE, 'Vanta.ico'))
shutil.copy(os.path.join(ROOT, 'src', 'Vanta.png'), os.path.join(STAGE, 'Vanta.png'))

# Filters folder (importable copies)
sz = os.path.join(STAGE, 'Szurok')
os.makedirs(sz)
shutil.copy(os.path.join(BACKUP, 'ublock', 'user-filters.txt'), os.path.join(sz, 'ublock-sajat-szurok.txt'))
shutil.copy(os.path.join(BACKUP, 'adguard', 'user-filter.txt'), os.path.join(sz, 'adguard-sajat-szurok.txt'))
shutil.copy(os.path.join(BACKUP, 'beallitasok', 'ublock-mentesem_2026-12-11_18.58.55.txt'), os.path.join(sz, 'ublock-beallitas-mentes.txt'))
shutil.copy(os.path.join(BACKUP, 'beallitasok', 'adg_ext_settings_5.6.2.9_111226-185625.json'), os.path.join(sz, 'adguard-beallitas-mentes.json'))
if os.path.exists(NETMOZI):
    shutil.copy(NETMOZI, os.path.join(sz, 'netmozi-szabalyok.txt'))

shutil.copy(os.path.join(ROOT, 'src', 'Frissites.ps1'), os.path.join(STAGE, 'Frissites.ps1'))
print('stage ready', STAGE)
print(os.listdir(STAGE))
