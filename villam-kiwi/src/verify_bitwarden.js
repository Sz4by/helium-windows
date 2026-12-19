const { spawn } = require('child_process');
const fs = require('fs');
const path = require('path');
const ROOT = path.join(process.env.HOME, 'workspace/projects/villam-kiwi-pc-helium');
const STAGE = path.join(ROOT, 'build/VillamKiwi-PC-Helium');
const PROFILE = '/tmp/vk-bw-test-profile';
const EXT = path.join(STAGE, 'Extensions');
const BIN = path.join(ROOT, 'build/helium-0.23.4.1-x86_64_linux/helium');
const PORT = 9446;
const sleep = ms => new Promise(r => setTimeout(r, ms));
fs.rmSync(PROFILE, { recursive: true, force: true });
fs.cpSync(path.join(STAGE, 'Profile'), PROFILE, { recursive: true });
async function main() {
  const p = spawn(BIN, [
    '--headless=new', '--no-sandbox', '--disable-gpu',
    '--user-data-dir=' + PROFILE,
    '--load-extension=' + ['VillamKiwiTheme','VillamKiwiNTP','Bitwarden'].map(n => path.join(EXT, n)).join(','),
    '--lang=hu', '--no-first-run', '--no-default-browser-check',
    '--remote-debugging-port=' + PORT, '--remote-allow-origins=*',
    'about:blank',
  ], { stdio: ['ignore', 'pipe', 'pipe'] });
  let err = '';
  p.stderr.on('data', d => { err += d; });
  let version;
  for (let i = 0; i < 60; i++) {
    try { version = await (await fetch(`http://127.0.0.1:${PORT}/json/version`)).json(); break; }
    catch { await sleep(1000); }
  }
  if (!version) throw new Error('CDP not up: ' + err.slice(-2000));
  console.log('Browser:', version.Browser);
  await sleep(10000);
  const targets = await (await fetch(`http://127.0.0.1:${PORT}/json/list`)).json();
  for (const t of targets) console.log('TARGET', t.type, t.url);
  const ws = new WebSocket(version.webSocketDebuggerUrl);
  await new Promise(r => ws.onopen = r);
  let id = 0; const pending = new Map();
  ws.onmessage = e => { const m = JSON.parse(e.data); if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); } };
  const send = (method, params = {}) => new Promise(res => { const i = ++id; pending.set(i, res); ws.send(JSON.stringify({ id: i, method, params })); });
  await send('Browser.close');
  await sleep(3000);
  try { p.kill('SIGTERM'); } catch {}
  await sleep(2000);
  const prefs = JSON.parse(fs.readFileSync(path.join(PROFILE, 'Default', 'Preferences'), 'utf8'));
  const exts = (prefs.extensions && prefs.extensions.settings) || {};
  for (const [k, v] of Object.entries(exts)) {
    console.log('EXT', k, v.manifest && v.manifest.name, v.manifest && v.manifest.version, 'mv', v.manifest && v.manifest.manifest_version, 'state', v.state, 'path', v.path);
  }
  console.log('helium prefs:', JSON.stringify(prefs.helium && prefs.helium.browser));
  console.log('dns:', JSON.stringify(prefs.dns_over_https));
  const bwErr = err.split('\n').filter(l => /bitwarden|manifest/i.test(l)).slice(0, 10);
  console.log('stderr manifest/bitwarden lines:', JSON.stringify(bwErr));
}
main().catch(e => { console.error(e); process.exit(1); });
