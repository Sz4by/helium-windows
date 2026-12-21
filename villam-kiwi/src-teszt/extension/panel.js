// VANTA Teszt GX side panel: the browser's own sidebar small
// window (Opera GX style), not a web page or tab; no local IP is
// shown anywhere. Values go to the launcher's local API, which
// persists Profile/gx.json and applies the Job Object limits.
const API = 'http://127.0.0.1:17331';
const $ = id => document.getElementById(id);
let cfg = null, timer = null;
function fmt() {
  $('ramVal').textContent = cfg.ram_mb === 0 ? 'Korlátlan' : (cfg.ram_mb >= 1024 ? (cfg.ram_mb / 1024) + ' GB' : cfg.ram_mb + ' MB');
  $('cpuVal').textContent = cfg.cpu_percent >= 100 ? 'Korlátlan' : cfg.cpu_percent + '%';
  $('netVal').textContent = cfg.net_mbps === 0 ? 'Korlátlan' : cfg.net_mbps + ' Mbps';
}
function render() {
  $('enabled').checked = cfg.enabled; $('gaming').checked = cfg.gaming;
  $('ram').value = cfg.ram_mb; $('cpu').value = cfg.cpu_percent; $('net').value = cfg.net_mbps; fmt();
  const w = [];
  if (cfg.enabled && cfg.ram_mb > 0 && cfg.ram_mb < 1024) w.push('A RAM korlát nagyon szűk: fülek összeomolhatnak. Ajánlott legalább 1024 MB.');
  if (cfg.enabled && cfg.cpu_percent < 25) w.push('A CPU korlát nagyon szűk: az oldalak lassúak lesznek. Ajánlott legalább 25%.');
  if (cfg.enabled && cfg.net_mbps > 0 && cfg.net_mbps < 2) w.push('A hálózat korlát nagyon szűk: videók akadozhatnak.');
  $('warn').style.display = w.length ? 'block' : 'none'; $('warn').textContent = w.join(' ');
}
async function save() {
  try {
    const r = await fetch(API + '/api/config', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(cfg)});
    cfg = await r.json(); render();
    $('saved').textContent = 'Mentve: ' + new Date().toLocaleTimeString('hu-HU');
  } catch (e) { $('saved').textContent = 'A VANTA indító nem érhető el, az érték nem mentődött.'; }
}
function queue() { clearTimeout(timer); timer = setTimeout(save, 250); }
$('enabled').onchange = e => { cfg.enabled = e.target.checked; render(); queue(); };
$('gaming').onchange = e => { if (e.target.checked) { cfg = {enabled: true, ram_mb: 2048, cpu_percent: 50, net_mbps: 0, gaming: true}; } else { cfg.gaming = false; } render(); queue(); };
$('ram').oninput = e => { cfg.ram_mb = +e.target.value; cfg.gaming = false; $('gaming').checked = false; fmt(); render(); queue(); };
$('cpu').oninput = e => { cfg.cpu_percent = +e.target.value; cfg.gaming = false; $('gaming').checked = false; fmt(); render(); queue(); };
$('net').oninput = e => { cfg.net_mbps = +e.target.value; fmt(); render(); queue(); };
$('reset').onclick = async () => {
  try {
    const r = await fetch(API + '/api/reset', {method: 'POST'});
    cfg = await r.json(); render(); $('saved').textContent = 'Alapérték visszaállítva.';
  } catch (e) { $('saved').textContent = 'A VANTA indító nem érhető el.'; }
};
$('close').onclick = async () => {
  try {
    const win = await chrome.windows.getCurrent();
    if (chrome.sidePanel.close) await chrome.sidePanel.close({windowId: win.id});
  } catch (e) { /* sidebar header X still closes it */ }
};
fetch(API + '/api/config').then(r => r.json()).then(c => { cfg = c; render(); })
  .catch(() => { cfg = {enabled: false, ram_mb: 0, cpu_percent: 100, net_mbps: 0, gaming: false}; render(); $('saved').textContent = 'A VANTA indító nem érhető el.'; });
