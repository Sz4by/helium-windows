const { spawn } = require('child_process');
const fs = require('fs');
const path = require('path');

const ROOT = path.join(process.env.HOME, 'workspace/projects/villam-kiwi-pc-helium');
const BRAVE = path.join(process.env.HOME, 'workspace/projects/villam-kiwi-pc');
const STAGE = path.join(ROOT, 'build/VANTA-PC');
const PROFILE = path.join(STAGE, 'Profile');
const EXT = path.join(STAGE, 'Extensions');
const BIN = path.join(ROOT, 'build/helium-0.23.4.1-x86_64_linux/helium');
const PORT = 9445;
const sleep = ms => new Promise(r => setTimeout(r, ms));

// --- seed prefs + bookmarks before first run ---
fs.rmSync(PROFILE, { recursive: true, force: true });
fs.mkdirSync(path.join(PROFILE, 'Default'), { recursive: true });
const themeId = JSON.parse(fs.readFileSync(path.join(BRAVE, 'build/extension-ids.json'), 'utf8')).theme;
const prefs = {
  helium: {
    browser: { layout: 0, rounded_frame: false, zen_mode: false, centered_location_bar: false },
    services: { browser_updates: false },
    completed_onboarding: true,
  },
  browser: {
    check_default_browser: false,
    show_home_button: true, // real pref path (audit 2026-12-21)
    has_seen_welcome_page: true,
    theme: { color_scheme2: 2, is_grayscale2: true, follows_system_colors: false }, // black frame theme, blue accent (user choice 2026-12-20)
  },
  // Dark mode darkens web pages too (Chromium auto-dark for light-only
  // sites); the launcher keeps this in sync with the appearance setting.
  webkit: { webprefs: { force_dark_mode_enabled: true } },
  net: { network_prediction_options: 2, compression_dictionary_transport_enabled: true },
  dns_over_https: { mode: 'secure', templates: 'https://DNS-HOSTNAME-PLACEHOLDER/dns-query' },
  extensions: { theme: { id: themeId, system_theme: 0 } },
  homepage: 'https://szaby.pages.dev/',
  homepage_is_newtabpage: false,
  spellcheck: { dictionaries: ['hu', 'en-US'] },
  intl: { accept_languages: 'hu,en-US,en', selected_languages: 'hu,en-US,en' },
  ntp: { shortcuts_visible: false },
  profile: { name: 'VANTA',
    // NetMozi/Megnezed "Lejátszás" opens player hosts in a new tab;
    // allow popups from these origins only (launcher re-syncs this).
    content_settings: { exceptions: { popups: {
      'https://mindjart.megnezed.com,*': { setting: 1 },
      'https://netmozi.com,*': { setting: 1 },
      'https://www.netmozi.com,*': { setting: 1 },
    } } },
  },
  session: { restore_on_startup: 5 },
  bookmark_bar: { show_on_all_tabs: true },
  default_search_provider_data: { template_url_data: {
    short_name: 'Google', keyword: 'google.com',
    url: 'https://www.google.com/search?q={searchTerms}&hl=hu',
    suggestions_url: 'https://www.google.com/complete/search?client=chrome&q={searchTerms}&hl=hu',
    favicon_url: 'https://www.google.com/favicon.ico', input_encodings: ['UTF-8'],
    safe_for_autoreplace: true, prepopulate_id: 1, is_active: 1, id: '1', sync_guid: '',
  } },
  toolbar: { pinned_actions: [] },
  // Built-in password manager + autofill + suggestions on
  // (audit 2026-12-21: browser defaults them off in Helium).
  credentials_enable_service: true,
  credentials_enable_autosignin: true,
  autofill: { profile_enabled: true, credit_card_enabled: false },
  search: { suggest_enabled: true },
};
fs.writeFileSync(path.join(PROFILE, 'Default', 'Preferences'), JSON.stringify(prefs, null, 1));
// Gaming low-RAM: Memory Saver aggressive (Local State pref), GPU accel on
fs.writeFileSync(path.join(PROFILE, 'Local State'), JSON.stringify({
  performance_tuning: { high_efficiency_mode: { state: 2, aggressiveness: 2, time_before_discard_in_minutes: 5 } },
  hardware_acceleration_mode: { enabled: true },
  // DoH lives in Local State in Chromium 159 (audit 2026-12-21)
  dns_over_https: { mode: 'secure', templates: 'https://DNS-HOSTNAME-PLACEHOLDER/dns-query' },
}));
fs.copyFileSync(path.join(BRAVE, 'build/VillamKiwi-PC/Profile/Default/Bookmarks'),
                path.join(PROFILE, 'Default', 'Bookmarks'));
console.log('seeded prefs + bookmarks, theme', themeId);

async function main() {
  const backup = JSON.parse(fs.readFileSync(path.join(process.env.HOME,
    'workspace/projects/kiwi-mouse/backup/adblock-szabalyok-2026-12-11/beallitasok/ublock-mentesem_2026-12-11_18.58.55.txt'), 'utf8'));
  const netmozi = fs.readFileSync(path.join(process.env.HOME,
    'workspace/proactivity/netmozi-ublock-szabalyok.txt'), 'utf8');
  if (!backup.userFilters.includes('NetMozi (PC)')) {
    backup.userFilters = backup.userFilters.trimEnd() + '\n\n! === NetMozi (PC) ===\n' + netmozi.trim() + '\n';
  }
  // The own-filter popup lock (||voe.sx^$popup, ||mxdrop.click^$popup)
  // swallows NetMozi/Megnezed "Lejátszás" clicks; scope an exception
  // to those two origins only. Ad filtering on the player sites stays.
  if (!backup.userFilters.includes('@@||voe.sx^$popup')) {
    backup.userFilters = backup.userFilters.trimEnd() +
      '\n\n! === NetMozi lejatszas popup-kivetelek ===\n' +
      '@@||voe.sx^$popup,popunder,domain=mindjart.megnezed.com|netmozi.com\n' +
      '@@||mxdrop.click^$popup,popunder,domain=mindjart.megnezed.com|netmozi.com\n';
  }
  const p = spawn(BIN, [
    '--headless=new', '--no-sandbox', '--disable-gpu',
    '--user-data-dir=' + PROFILE,
    '--load-extension=' + [path.join(EXT, 'VantaTheme'), path.join(EXT, 'VantaNTP')].join(','),
    '--lang=hu', '--no-first-run', '--no-default-browser-check',
    '--remote-debugging-port=' + PORT, '--remote-allow-origins=*',
    'about:blank',
  ], { stdio: ['ignore', 'pipe', 'pipe'] });
  let version;
  for (let i = 0; i < 60; i++) {
    try { version = await (await fetch(`http://127.0.0.1:${PORT}/json/version`)).json(); break; }
    catch { await sleep(1000); }
  }
  if (!version) throw new Error('CDP not up');
  console.log('Browser:', version.Browser);
  const ws = new WebSocket(version.webSocketDebuggerUrl);
  await new Promise(r => ws.onopen = r);
  let id = 0; const pending = new Map();
  ws.onmessage = e => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); } };
  const send = (method, params = {}, sessionId) => new Promise(res => {
    const i = ++id; pending.set(i, res);
    ws.send(JSON.stringify({ id: i, method, params, ...(sessionId ? { sessionId } : {}) }));
  });
  await sleep(8000);
  const targets = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
  for (const t of targets) console.log('TARGET', t.type, t.url);
  const uboId = 'blockjmkbacgjkknlgpkjjiijinjdanf';
  async function evalIn(url, expr) {
    const t = await send('Target.createTarget', { url });
    const att = await send('Target.attachToTarget', { targetId: t.result.targetId, flatten: true });
    const sid = att.result.sessionId;
    await send('Runtime.enable', {}, sid);
    await sleep(3000);
    const ev = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }, sid);
    return ev.result;
  }
  let r = await evalIn(`chrome-extension://${uboId}/dashboard.html#settings`,
    `(async () => {
      const userData = ${JSON.stringify(backup)};
      const r = await vAPI.messaging.send('dashboard', { what: 'restoreUserData', userData, file: 'ublock-mentes.txt' });
      return JSON.stringify(r || 'ok');
    })()`);
  console.log('restore:', JSON.stringify(r).slice(0, 400));
  await sleep(20000);
  r = await evalIn(`chrome-extension://${uboId}/dashboard.html#settings`,
    `(async () => {
      const r = await vAPI.messaging.send('dashboard', { what: 'backupUserData' });
      const u = (r && r.userData) || {};
      return JSON.stringify({ lists: u.selectedFilterLists, count: (u.selectedFilterLists||[]).length,
        ufLines: (u.userFilters||'').split('\\n').length,
        hasNetmozi: (u.userFilters||'').includes('netmozi.com##'),
        hasHun: (u.selectedFilterLists||[]).includes('HUN-0'),
        trusted: u.userSettings && u.userSettings.userFiltersTrusted,
        version: u.version, storageUsed: r && r.localData && r.localData.storageUsed });
    })()`);
  console.log('verify:', (r && r.result && r.result.value) || JSON.stringify(r).slice(0, 800));
  // NTP screenshot
  const t2 = await send('Target.createTarget', { url: 'chrome://newtab/' });
  const att2 = await send('Target.attachToTarget', { targetId: t2.result.targetId, flatten: true });
  const sid2 = att2.result.sessionId;
  await send('Page.enable', {}, sid2);
  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false }, sid2);
  await sleep(4000);
  const shot = await send('Page.captureScreenshot', { format: 'png' }, sid2);
  if (shot.result && shot.result.data) {
    fs.writeFileSync(path.join(ROOT, 'build/ntp-screenshot.png'), Buffer.from(shot.result.data, 'base64'));
    console.log('screenshot saved');
  }
  await send('Browser.close');
  await sleep(3000);
  try { p.kill('SIGTERM'); } catch {}
  await sleep(2000);
  const finalPrefs = JSON.parse(fs.readFileSync(path.join(PROFILE, 'Default', 'Preferences'), 'utf8'));
  console.log('final helium prefs:', JSON.stringify(finalPrefs.helium));
  console.log('final dns:', JSON.stringify(finalPrefs.dns_over_https));
  console.log('final browser theme:', JSON.stringify(finalPrefs.browser && finalPrefs.browser.theme));
  console.log('final ext theme:', JSON.stringify(finalPrefs.extensions && finalPrefs.extensions.theme));
  const exts = (finalPrefs.extensions && finalPrefs.extensions.settings) || {};
  for (const [k, val] of Object.entries(exts)) {
    console.log('EXT', k, val.manifest && val.manifest.name, val.manifest && val.manifest.version, 'state', val.state);
  }
  console.log('done');
}
main().catch(e => { console.error(e); process.exit(1); });
