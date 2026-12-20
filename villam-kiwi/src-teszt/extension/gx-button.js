// VANTA Teszt GX: fixed left-edge button on every web page, like the
// Opera GX sidebar, so the resource panel is one click away from
// anywhere. Chromium cannot move its toolbar to the left, so this
// content script is the left-corner entry point; the toolbar action
// and the new-tab button stay as extra routes. Hidden on the panel
// itself and in fullscreen (video).
(() => {
  if (location.hostname === '127.0.0.1' && location.port === '17331') return;
  if (document.getElementById('vanta-gx-left')) return;
  const host = document.createElement('div');
  host.id = 'vanta-gx-left';
  const shadow = host.attachShadow({mode: 'closed'});
  shadow.innerHTML = `
    <style>
      button{position:fixed;left:0;top:50%;transform:translateY(-50%);
        z-index:2147483647;display:flex;flex-direction:column;align-items:center;gap:6px;
        padding:14px 7px;border:1px solid rgba(255,255,255,.28);border-left:0;
        border-radius:0 14px 14px 0;background:#000;color:#fff;cursor:pointer;
        font:700 13px "Segoe UI",system-ui,Arial,sans-serif;letter-spacing:.5px;
        box-shadow:2px 4px 18px rgba(0,0,0,.45);transition:padding .15s,background .15s}
      button:hover{padding-right:12px;background:#161616}
      button:focus-visible{outline:2px solid #fff;outline-offset:2px}
      .lbl{writing-mode:vertical-rl;font-size:11px;font-weight:600;opacity:.85}
      @media (prefers-color-scheme:light){
        button{background:#fff;color:#111;border-color:rgba(0,0,0,.25)}
        button:hover{background:#f0f0f0}
        button:focus-visible{outline-color:#111}}
    </style>
    <button type="button" title="Erőforrások (RAM, CPU, hálózat, Gaming mód)"
      aria-label="Erőforrások panel megnyitása">
      <span>GX</span><span class="lbl">Erőforrások</span>
    </button>`;
  shadow.querySelector('button').addEventListener('click', () => {
    chrome.runtime.sendMessage({type: 'vanta-gx-open'});
  });
  const mount = () => (document.body || document.documentElement).appendChild(host);
  if (document.body) mount();
  else document.addEventListener('DOMContentLoaded', mount, {once: true});
  document.addEventListener('fullscreenchange', () => {
    host.style.display = document.fullscreenElement ? 'none' : '';
  });
})();
