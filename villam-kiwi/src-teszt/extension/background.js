// VANTA Teszt GX: toolbar button opens the resource panel served by
// the launcher; the network limit is applied per tab through the
// DevTools protocol (Network.emulateNetworkConditions), the only
// real throttling route Chromium exposes. While a network limit is
// active the browser shows its debugging banner; RAM/CPU limits are
// enforced by the launcher's Windows Job Object, not here.
const PANEL = 'http://127.0.0.1:17331/';
let netMbps = 0;
const attached = new Set();

// One panel tab only: focus it if already open (toolbar button and
// the fixed left-edge GX button on web pages both land here).
async function openPanel() {
  const tabs = await chrome.tabs.query({url: PANEL + '*'});
  if (tabs.length) {
    await chrome.tabs.update(tabs[0].id, {active: true});
    await chrome.windows.update(tabs[0].windowId, {focused: true});
  } else {
    await chrome.tabs.create({url: PANEL});
  }
}
chrome.action.onClicked.addListener(openPanel);
chrome.runtime.onMessage.addListener(msg => {
  if (msg && msg.type === 'vanta-gx-open') openPanel();
});

async function applyToTab(tabId) {
  if (!tabId) return;
  try {
    if (netMbps > 0) {
      if (!attached.has(tabId)) {
        await chrome.debugger.attach({tabId}, '1.3');
        attached.add(tabId);
        await chrome.debugger.sendCommand({tabId}, 'Network.enable');
      }
      const bytesPerSec = Math.round(netMbps * 1000000 / 8);
      await chrome.debugger.sendCommand({tabId}, 'Network.emulateNetworkConditions', {
        offline: false, latency: 0,
        downloadThroughput: bytesPerSec, uploadThroughput: bytesPerSec
      });
    } else if (attached.has(tabId)) {
      await chrome.debugger.detach({tabId});
      attached.delete(tabId);
    }
  } catch (e) { attached.delete(tabId); }
}

async function poll() {
  try {
    const r = await fetch(PANEL + 'api/config');
    const cfg = await r.json();
    const next = (cfg.enabled && cfg.net_mbps > 0) ? cfg.net_mbps : 0;
    if (next !== netMbps) {
      netMbps = next;
      const tabs = await chrome.tabs.query({url: ['http://*/*', 'https://*/*']});
      for (const t of tabs) applyToTab(t.id);
    }
  } catch (e) { /* launcher panel not up yet */ }
}
chrome.tabs.onUpdated.addListener((tabId, info, tab) => {
  if (info.status === 'loading' && tab.url && /^https?:/.test(tab.url)) applyToTab(tabId);
});
chrome.debugger.onDetach.addListener(src => attached.delete(src.tabId));
chrome.alarms.create('gx-poll', {periodInMinutes: 0.5});
chrome.alarms.onAlarm.addListener(poll);
poll();
setInterval(poll, 3000);
