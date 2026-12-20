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

  const MIN = 64, MAX = 640; // QR login/payment codes are ~120-400px
  const done = new WeakSet();

  // Explicit QR hint in class/id/aria-label/title (Discord uses
  // qrCode/qr-code style names). A hinted element is fixed even when
  // pixel sampling is impossible (tainted canvas, CSS background),
  // because the page itself says it is a QR code.
  function qrHint(el) {
    const s = ((el.className && el.className.baseVal !== undefined
      ? el.className.baseVal : el.className || '') + ' ' + (el.id || '') +
      ' ' + (el.getAttribute && (el.getAttribute('aria-label') || '') || '') +
      ' ' + (el.getAttribute && (el.getAttribute('title') || '') || ''));
    return /qr[-_ ]?code|qrcode|\bqr\b/i.test(s);
  }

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
      // Quiet-zone polarity from the outermost border ring: a normal
      // QR has a white quiet zone, an inverted (Discord dark card)
      // QR has a black one. Corner blocks are NOT reliable here,
      // the finder patterns sit in the corners.
      let cornerDark = 0, cornerN = 0;
      for (let j = 0; j < S; j++) for (let i = 0; i < S; i++) {
        if (i >= 3 && i < S - 3 && j >= 3 && j < S - 3) continue;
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
    return s.black >= 0.08 && (s.white + s.trans) >= 0.15 &&
           s.black + s.white + s.trans >= 0.80 && s.colored <= 0.20;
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
    if (isQrLike(s)) { fix(el, s); return; }
    // Hinted QR with a big centre logo can fail the colour budget;
    // both polarities present is enough when the page calls it QR.
    if (s && s.black >= 0.05 && s.white >= 0.05 &&
        (qrHint(el) || (el.parentElement && qrHint(el.parentElement)))) {
      fix(el, s); return;
    }
    // Hinted QR we cannot sample (tainted): still opt out of force
    // dark and give it a white quiet zone. If it was originally
    // white-on-black (Discord dark card), sampling normally works
    // for data/blob URLs and the invert path above handles it.
    if (!s && (qrHint(el) || (el.parentElement && qrHint(el.parentElement))))
      fix(el, { cornerDark: 0, white: 0.5 });
  }

  function checkBackground(el) {
    // QR as CSS background-image on a square div.
    if (done.has(el) || !squareVisible(el)) return;
    const bg = getComputedStyle(el).backgroundImage;
    if (!bg || bg === 'none' || !/url\(/.test(bg)) return;
    const m = bg.match(/url\(["']?(.*?)["']?\)/);
    if (!m) return;
    const img = new Image();
    img.onload = () => {
      const s = samplePixels((x, S) => x.drawImage(img, 0, 0, S, S));
      if (isQrLike(s)) fix(el, s);
      else if (!s && qrHint(el)) fix(el, { cornerDark: 0, white: 0.5 });
    };
    img.src = m[1];
  }

  function checkHinted(el) {
    // Wrapper div around a QR canvas/img/svg (Discord card): fix the
    // wrapper so the whole card gets the white quiet zone, and make
    // sure the inner raster is checked too.
    if (done.has(el) || !squareVisible(el) || !qrHint(el)) return;
    const inner = el.querySelector('canvas, img, svg');
    if (inner) {
      if (inner.tagName === 'SVG') checkSvg(inner); else checkRaster(inner);
      if (!done.has(inner)) fix(el, { cornerDark: 0, white: 0.5 });
    } else if (el.children.length < 100) {
      checkBackground(el);
      if (!done.has(el)) fix(el, { cornerDark: 0, white: 0.5 });
    }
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
    root.querySelectorAll('div').forEach(el => {
      checkDivGrid(el); checkHinted(el);
    });
    // Shadow DOM: scan open shadow roots too.
    root.querySelectorAll('*').forEach(el => {
      if (el.shadowRoot) scan(el.shadowRoot);
    });
  }

  scan(document);
  // Images/SVG may finish loading after document_idle; rescan a few
  // times, then keep a slow periodic rescan for SPA login pages
  // (Discord) that insert/refresh the QR without DOM mutations we
  // can see. Scan is cheap: done elements are skipped via WeakSet.
  [400, 1200, 3000].forEach(t => setTimeout(() => scan(document), t));
  // Periodic rescan for SPA login pages, but stop after 60s so
  // long-lived pages do not pay CPU forever (speed audit
  // 2026-12-21); the MutationObserver below stays active.
  const rescan = setInterval(() => scan(document), 5000);
  setTimeout(() => clearInterval(rescan), 60000);
  document.addEventListener('load', e => {
    if (e.target && e.target.tagName === 'IMG') checkRaster(e.target);
  }, true);
  // SPA pages (Discord login) insert/refresh the QR after load.
  let queued = false;
  new MutationObserver(() => {
    if (queued) return; queued = true;
    setTimeout(() => { queued = false; scan(document); }, 300);
  }).observe(document.documentElement,
    { childList: true, subtree: true, attributes: true,
      attributeFilter: ['src', 'class', 'style'] });
})();
