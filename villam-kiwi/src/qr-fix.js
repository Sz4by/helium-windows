// VANTA QR fix: Chromium force-dark (auto dark mode) can make QR codes
// unreadable: a transparent-canvas / div-grid / CSS-background SVG QR ends
// up black-on-black (white card inverted, black modules kept), and a
// selectively inverted QR image ends up white-on-black. A plain
// filter:invert(1) is WRONG here: canvas/img QRs that force-dark leaves
// untouched would be inverted by us. The correct opt-out is
// `color-scheme: only light` on the QR element itself (verified on
// Helium 0.23.4.1 / Chromium 159, Linux headless, 2026-12-20), plus a
// white background + quiet-zone padding so black modules sit on white.
(() => {
  'use strict';
  // VANTA ties force-dark to the dark appearance, which also makes
  // prefers-color-scheme: dark true. In light appearance do nothing,
  // so a normal black-on-white QR is never touched.
  if (!matchMedia('(prefers-color-scheme: dark)').matches) return;

  const MIN = 80, MAX = 560; // QR login/payment codes are ~120-400px
  const done = new WeakSet();

  function samplePixels(draw, w, h) {
    // Returns {black, white, transparent, colored, cornerDark} fractions,
    // or null when sampling is impossible (tainted canvas / CORS img).
    try {
      const S = 96;
      const c = document.createElement('canvas'); c.width = c.height = S;
      const x = c.getContext('2d', { willReadFrequently: true });
      x.imageSmoothingEnabled = false; // keep modules pure black/white
      draw(x, S);
      const d = x.getImageData(0, 0, S, S).data;
      let black = 0, white = 0, trans = 0, colored = 0;
      for (let i = 0; i < d.length; i += 4) {
        const r = d[i], g = d[i + 1], b = d[i + 2], a = d[i + 3];
        if (a < 128) { trans++; continue; }
        const lum = 0.2126 * r + 0.7152 * g + 0.0722 * b;
        const spread = Math.max(r, g, b) - Math.min(r, g, b);
        if (spread > 60) colored++;
        else if (lum < 90) black++;
        else if (lum > 170) white++;
        else colored++; // mid-grey counts against QR-likeness
      }
      const n = S * S;
      // Quiet-zone polarity from the four corners (5x5 blocks).
      let cornerDark = 0, cornerN = 0;
      for (const [cx, cy] of [[0,0],[S-5,0],[0,S-5],[S-5,S-5]])
        for (let j = cy; j < cy + 5; j++) for (let i = cx; i < cx + 5; i++) {
          const k = (j * S + i) * 4; cornerN++;
          if (d[k + 3] >= 128 && d[k] < 80) cornerDark++;
        }
      return { black: black/n, white: white/n, trans: trans/n,
               colored: colored/n, cornerDark: cornerDark/cornerN };
    } catch (e) { return null; } // tainted: cannot verify, do not touch
  }

  function isQrLike(s) {
    if (!s) return false;
    // Two-colour, high contrast, both polarities present. A photo fails
    // on `colored`; a solid logo/icon fails on the minority fraction.
    // Small centre logo (Discord) stays under the colored budget.
    return s.black >= 0.10 && (s.white + s.trans) >= 0.20 &&
           s.black + s.white + s.trans >= 0.85 && s.colored <= 0.15;
  }

  function fix(el, s) {
    if (done.has(el)) return; done.add(el);
    const r = el.getBoundingClientRect();
    const invertedOriginal = s && s.cornerDark > 0.6 && s.white >= 0.10;
    el.style.setProperty('color-scheme', 'only light', 'important');
    if (invertedOriginal) {
      // Originally white-on-black: invert to black-on-white; the padding
      // background must be black pre-filter so it becomes white.
      el.style.setProperty('filter', 'invert(1)', 'important');
      el.style.setProperty('background', '#000', 'important');
    } else {
      el.style.setProperty('background', '#fff', 'important');
    }
    // Quiet zone without changing outer layout size: add padding and
    // shrink the content box by the same amount.
    const p = Math.max(8, Math.round(r.width * 0.04));
    if (r.width > 0 && getComputedStyle(el).boxSizing !== 'border-box') {
      el.style.setProperty('padding', p + 'px', 'important');
      el.style.setProperty('width', (r.width - 2 * p) + 'px', 'important');
      el.style.setProperty('height', (r.height - 2 * p) + 'px', 'important');
    }
    el.dataset.vantaQrFixed = invertedOriginal ? 'inverted' : 'only-light';
  }

  function squareVisible(el) {
    const r = el.getBoundingClientRect();
    return r.width >= MIN && r.width <= MAX &&
           Math.abs(r.width - r.height) <= r.width * 0.08 &&
           r.bottom > 0 && r.right > 0;
  }

  function checkRaster(el) {
    if (done.has(el) || !squareVisible(el)) return;
    if (el.tagName === 'IMG' && (!el.complete || !el.naturalWidth)) return;
    const s = samplePixels((x, S) => x.drawImage(el, 0, 0, S, S));
    if (isQrLike(s)) fix(el, s);
  }

  function checkSvg(el) {
    if (done.has(el) || !squareVisible(el)) return;
    // Rasterise a clone; inline SVG from the same document is not tainted.
    try {
      const clone = el.cloneNode(true);
      clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
      const r = el.getBoundingClientRect();
      clone.setAttribute('width', r.width); clone.setAttribute('height', r.height);
      const url = URL.createObjectURL(new Blob(
        [new XMLSerializer().serializeToString(clone)], { type: 'image/svg+xml' }));
      const img = new Image();
      img.onload = () => {
        const s = samplePixels((x, S) => x.drawImage(img, 0, 0, S, S));
        URL.revokeObjectURL(url);
        if (isQrLike(s)) fix(el, s);
      };
      img.src = url;
    } catch (e) { /* leave untouched */ }
  }

  function checkDivGrid(el) {
    // QR built from many black/white child divs (some generators).
    if (done.has(el) || el.children.length < 100 || !squareVisible(el)) return;
    let black = 0, white = 0, other = 0;
    const kids = el.children, step = Math.max(1, Math.floor(kids.length / 200));
    for (let i = 0; i < kids.length; i += step) {
      const bg = getComputedStyle(kids[i]).backgroundColor;
      if (bg === 'rgb(0, 0, 0)') black++;
      else if (bg === 'rgb(255, 255, 255)') white++;
      else other++;
    }
    const n = black + white + other;
    if (n && black / n >= 0.15 && white / n >= 0.15 && other / n <= 0.1)
      fix(el, { cornerDark: 0, white: white / n });
  }

  function scan(root) {
    root.querySelectorAll('canvas, img').forEach(checkRaster);
    root.querySelectorAll('svg').forEach(checkSvg);
    root.querySelectorAll('div').forEach(checkDivGrid);
  }

  scan(document);
  // Images/SVG may finish loading after document_idle; rescan a few times.
  [400, 1200, 3000].forEach(t => setTimeout(() => scan(document), t));
  document.addEventListener('load', e => {
    if (e.target && e.target.tagName === 'IMG') checkRaster(e.target);
  }, true);
  // SPA pages (Discord login) insert/refresh the QR after load.
  let queued = false;
  new MutationObserver(() => {
    if (queued) return; queued = true;
    setTimeout(() => { queued = false; scan(document); }, 300);
  }).observe(document.documentElement, { childList: true, subtree: true });
})();
