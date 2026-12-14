'use strict';

// ===========================================================================
// The app opens a wallet from chaintax://wallet/<address> (app.json "scheme",
// route src/app/wallet/[address].tsx).
// ===========================================================================
const APP_WALLET_URL = 'chaintax://wallet/';
const APP_OPEN_WAIT_MS = 1600;

// ===========================================================================
// Example report. Amounts in cents of US dollars; sums checked:
// received 2,188.80 + 924.00 = 3,112.80, sent 1,013.10, one event without price.
// ===========================================================================
const EXAMPLE = {
  address: '7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU',
  period: 'November 2026',
  block: '305,490,221',
  received: 311280,
  sent: 101310,
  events: [
    { date: 'Nov 3, 2026', op: 'Received · 12 SOL', direction: 'in', usd: 218880, level: 'reference',
      hash: '5xR9kLp8vN2wQ7zT4mP4qW9bH3cF6jD1sA8eY2uKa7Lm3', slot: '303,881,020 · 2026-11-03 09:14',
      source: 'CoinGecko · 1 h candle from 09:00', range: '$181.90 – 182.85', price: '$182.40 / SOL',
      formula: '12 × $182.40', raw: '4f1c2a9e07b3d85c61e0f94a2b7d3c58e19a0b6f2d4c8e73a5b9061f3e2d7c48' },
    { date: 'Nov 14, 2026', op: 'Sent · 5.5 SOL', direction: 'out', usd: 101310, level: 'reference',
      hash: '3mK7vB9nQ4wE8rT2yU6iO1pA5sD7fG9hJ2kL4zX8cV1bN', slot: '304,889,104 · 2026-11-14 18:42',
      source: 'CoinGecko · 1 h candle from 18:00', range: '$183.70 – 184.55', price: '$184.20 / SOL',
      formula: '5.5 × $184.20', raw: 'a83d0e5b6c2f1947d8e3b0a5c71f629e4d8b3a06c5f2e19d7b4a8063e1c5f92a' },
    { date: 'Nov 21, 2026', op: 'Received · 4,000 JUP', direction: 'in', usd: 92400, level: 'reference',
      hash: '9pL2wM6nB4vC8xZ1aS3dF5gH7jK9qW2eR4tY6uI8oP5mK', slot: '305,112,980 · 2026-11-21 14:15',
      source: 'CoinGecko · 1 h candle from 14:00', range: '$0.2296 – 0.2322', price: '$0.2310 / JUP',
      formula: '4,000 × $0.2310', raw: '1e6b9d2f4a8c07e3b5d91f6a2c4e8b03d7f5a19c6e2b4d80a3f7c1e95b2d6a04' },
    { date: 'Nov 27, 2026', op: 'Received · 1,250,000 of an unlisted token', direction: 'in', usd: null, level: 'no_price',
      hash: '2vC8xZ1aS3dF5gH7jK9qW2eR4tY6uI8oP0lK9jH7gF3dS', slot: '305,490,221 · 2026-11-27 21:08',
      source: 'No reliable source for this asset', range: '—', price: '—',
      formula: 'Kept out of the totals, with the reason', raw: 'c94e1a7d3b6f2058e9d4c1a7b3f6e2905d8c4b1a7e3f6d29c05b8e4a1d7c3f62' }
  ]
};

const LEVEL_LABEL = { reference: 'Reference', no_price: 'No price' };
const BASE58 = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)');
const finePointer = matchMedia('(pointer: fine)');

const $ = (id) => document.getElementById(id);
const short = (a, head = 4, tail = 4) => `${a.slice(0, head)}…${a.slice(-tail)}`;
const isValid = (a) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(a.trim());

/** Formats integer cents as "1234.56" without floating point. */
function plainUsd(cents) {
  const abs = Math.abs(cents);
  return `${cents < 0 ? '-' : ''}${Math.floor(abs / 100)}.${String(abs % 100).padStart(2, '0')}`;
}

/** Formats integer cents as "$1,234.56" without floating point. */
function usd(cents) {
  const [whole, frac] = plainUsd(Math.abs(cents)).split('.');
  return `${cents < 0 ? '-' : ''}$${whole.replace(/\B(?=(\d{3})+(?!\d))/g, ',')}.${frac}`;
}

const input = $('wallet');
const form = $('audit-form');
const submit = $('submit');
const submitLabel = $('submit-label');
const statusEl = $('status');
const mascot = $('mascot');
const results = $('sample-report');
const rowsEl = $('ledger-rows');

// ===========================================================================
// Mascots
// ===========================================================================
function setStatus(state, message, tone) {
  if (message) statusEl.textContent = message;
  if (tone) statusEl.dataset.tone = tone; else delete statusEl.dataset.tone;
}

/** Plays a one-off reaction on the standing mascot. */
function react(kind) {
  const cls = kind === 'hop' ? 'is-hop' : 'is-shake';
  mascot.classList.remove('is-hop', 'is-shake');
  void mascot.offsetWidth; // restart the animation
  mascot.classList.add(cls);
  mascot.addEventListener('animationend', () => mascot.classList.remove(cls), { once: true });
}

// He leans toward the pointer.
function followPointer() {
  const hero = document.querySelector('.hero');
  let frame = 0;
  hero.addEventListener('pointermove', (e) => {
    if (reduceMotion.matches || !finePointer.matches) return;
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const r = mascot.getBoundingClientRect();
      const dx = (e.clientX - (r.left + r.width / 2)) / window.innerWidth;
      mascot.style.setProperty('--tilt', `${Math.max(-3, Math.min(3, dx * 8)).toFixed(2)}deg`);
    });
  });
  hero.addEventListener('pointerleave', () => mascot.style.setProperty('--tilt', '0deg'));
}

// ===========================================================================
// Small motion helpers (skipped when the reader asks for less motion)
// ===========================================================================
function countUp(el, value, format, duration = 800) {
  if (reduceMotion.matches) { el.textContent = format(value); return; }
  const start = performance.now();
  const tick = (now) => {
    const t = Math.min(1, (now - start) / duration);
    el.textContent = format(Math.round(value * (1 - Math.pow(1 - t, 3))));
    if (t < 1) requestAnimationFrame(tick);
  };
  requestAnimationFrame(tick);
}

/** Shows a signature as if it were being read off the chain. */
function decodeText(el, finalText, duration = 520) {
  if (reduceMotion.matches) { el.textContent = finalText; return; }
  const start = performance.now();
  const tick = (now) => {
    const t = Math.min(1, (now - start) / duration);
    const settled = Math.floor(finalText.length * t);
    let out = finalText.slice(0, settled);
    for (let i = settled; i < finalText.length; i++) {
      out += finalText[i] === '…' ? '…' : BASE58[(Math.random() * BASE58.length) | 0];
    }
    el.textContent = out;
    if (t < 1) requestAnimationFrame(tick); else el.textContent = finalText;
  };
  requestAnimationFrame(tick);
}

function stamp(level) {
  const s = $('stamp');
  s.dataset.level = level;
  s.textContent = level === 'reference' ? 'Proof: reference' : 'No price';
  s.classList.remove('is-stamping');
  void s.offsetWidth;
  s.classList.add('is-stamping');
}

let toastTimer;
function toast(message) {
  const t = $('toast');
  t.textContent = message;
  t.classList.add('is-visible');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove('is-visible'), 3600);
}

// ===========================================================================
// Form: opens the wallet in the app
// ===========================================================================
let wasValid = false;
input.addEventListener('input', () => {
  const v = input.value.trim();
  input.removeAttribute('aria-invalid');
  const valid = isValid(v);
  // He pops up once, the moment the address becomes valid: feedback, not decoration.
  if (valid && !wasValid) react('hop');
  wasValid = valid;
  if (!v) return setStatus('idle', 'Paste a Solana address to open it in the app, or see a sample report.');
  if (valid) return setStatus('ready', 'Valid address. Tap Open in the ChainTax app.', 'ok');
  setStatus('idle', `This address has ${v.length} characters. Solana addresses have 32 to 44.`);
});

$('paste').addEventListener('click', async () => {
  try {
    const text = await navigator.clipboard.readText();
    if (text) {
      input.value = text.trim();
      input.dispatchEvent(new Event('input'));
      input.focus();
      return;
    }
  } catch { /* no clipboard permission: fall through */ }
  toast('Could not read the clipboard. Paste with Ctrl+V or ⌘+V.');
  input.focus();
});

function fail(message) {
  input.setAttribute('aria-invalid', 'true');
  setStatus('error', message, 'error');
  react('shake');
  input.focus();
}

function resetSubmit() {
  submit.disabled = false;
  submit.removeAttribute('aria-busy');
  submitLabel.textContent = 'Open in the ChainTax app';
}

form.addEventListener('submit', (e) => {
  e.preventDefault();
  const v = input.value.trim();
  if (!v) return fail('Paste an address first, or see a sample report.');
  if (!isValid(v)) return fail('This is not a valid Solana address. Check that you copied all of it.');
  openInApp(v);
});

/** Hands the address to the installed app; if nothing takes it, points to the install. */
function openInApp(address) {
  setStatus('busy', 'Opening the wallet in the ChainTax app…');
  submit.disabled = true;
  submit.setAttribute('aria-busy', 'true');
  submitLabel.textContent = 'Opening…';

  let left = false;
  const onHide = () => { if (document.hidden) left = true; };
  document.addEventListener('visibilitychange', onHide);
  window.location.href = APP_WALLET_URL + encodeURIComponent(address);

  setTimeout(() => {
    document.removeEventListener('visibilitychange', onHide);
    resetSubmit();
    if (left) {
      setStatus('done', 'Wallet opened in the app.', 'ok');
      react('hop');
      return;
    }
    setStatus('error', 'The app did not open. Install ChainTax on Android and paste the address there.', 'error');
    react('shake');
  }, APP_OPEN_WAIT_MS);
}

$('sample').addEventListener('click', () => {
  setStatus('busy', 'Building the sample report…');
  setTimeout(() => {
    setStatus('done', 'Done. Select an entry to see where its number came from.', 'ok');
    react('hop');
    render(EXAMPLE);
  }, reduceMotion.matches ? 0 : 700);
});

// ===========================================================================
// Example report
// ===========================================================================
function ledgerRow(ev, index) {
  const row = document.createElement('button');
  row.type = 'button';
  row.className = 'ledger__row';
  row.style.setProperty('--i', index);
  row.setAttribute('aria-pressed', String(index === 0));

  const date = Object.assign(document.createElement('span'), { className: 'ledger__date', textContent: ev.date });
  const op = Object.assign(document.createElement('span'), { className: 'ledger__op', textContent: ev.op });
  op.append(Object.assign(document.createElement('small'), { textContent: `Transaction ${short(ev.hash, 6, 4)}` }));
  const level = Object.assign(document.createElement('span'), { className: 'ledger__level', textContent: LEVEL_LABEL[ev.level] });
  level.dataset.level = ev.level;
  const value = document.createElement('span');
  if (ev.usd === null) {
    value.className = 'ledger__pnl is-none';
    value.textContent = 'no price';
  } else {
    value.className = `ledger__pnl${ev.direction === 'out' ? ' is-out' : ''}`;
    value.textContent = `${ev.direction === 'out' ? '−' : '+'} ${usd(ev.usd)}`;
  }
  row.append(date, op, level, value);

  row.addEventListener('click', () => {
    rowsEl.querySelectorAll('.ledger__row').forEach((r) => r.setAttribute('aria-pressed', 'false'));
    row.setAttribute('aria-pressed', 'true');
    showProof(ev);
  });
  return row;
}

function render(d) {
  $('res-period').textContent = d.period;
  $('res-wallet').textContent = short(d.address);
  $('res-block').textContent = d.block;
  rowsEl.replaceChildren(...d.events.map(ledgerRow));

  const unpriced = d.events.filter((ev) => ev.usd === null).length;
  $('res-unpriced-note').textContent = unpriced === 1
    ? '1 transaction is kept out of the totals, with the reason'
    : `${unpriced} transactions are kept out of the totals, with the reason`;

  results.hidden = false;
  results.classList.remove('is-entering');
  void results.offsetWidth;
  results.classList.add('is-entering');

  countUp($('res-in'), d.received, usd);
  countUp($('res-out'), d.sent, usd);
  countUp($('res-unpriced'), unpriced, String, 400);
  showProof(d.events[0]);

  results.scrollIntoView({ behavior: reduceMotion.matches ? 'auto' : 'smooth', block: 'start' });
}

function showProof(ev) {
  const hash = $('pf-hash');
  hash.title = ev.hash;
  decodeText(hash, short(ev.hash, 10, 6));
  $('pf-slot').textContent = ev.slot;
  $('pf-source').textContent = ev.source;
  $('pf-range').textContent = ev.range;
  $('pf-price').textContent = ev.price;
  $('pf-formula').textContent = ev.formula;
  const raw = $('pf-raw');
  raw.title = ev.raw;
  raw.textContent = short(ev.raw, 12, 8);
  $('pf-usd').textContent = ev.usd === null ? 'no price' : usd(ev.usd);
  stamp(ev.level);
}

// ===========================================================================
// CSV export of the example (UTF-8 BOM so spreadsheets read the symbols)
// ===========================================================================
$('export').addEventListener('click', () => {
  const cell = (v) => `"${String(v).replace(/"/g, '""')}"`;
  const lines = [
    'Date,Transaction,Direction,Value_USD,Proof_level,Hourly_range,Solana_signature,Raw_response_SHA256',
    ...EXAMPLE.events.map((ev) => [
      ev.date, ev.op, ev.direction === 'out' ? 'out' : 'in', ev.usd === null ? '' : plainUsd(ev.usd),
      LEVEL_LABEL[ev.level], ev.range, ev.hash, ev.raw
    ].map(cell).join(','))
  ];
  const blob = new Blob(['﻿' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const a = Object.assign(document.createElement('a'), { href: url, download: 'ChainTax_sample_nov2026.csv' });
  document.body.append(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
  toast('Sample downloaded.');
});

// ===========================================================================
// Page behaviour
// ===========================================================================
document.querySelectorAll('[data-focus-input]').forEach((a) => {
  a.addEventListener('click', () => setTimeout(() => input.focus({ preventScroll: true }), 450));
});

// Reveal on scroll; the statement also counts its total once it is printed.
const revealer = new IntersectionObserver((entries) => {
  entries.forEach((e) => {
    if (!e.isIntersecting) return;
    e.target.classList.add('is-visible');
    revealer.unobserve(e.target);
    e.target.querySelectorAll('[data-count]').forEach((el) => {
      if (!reduceMotion.matches) el.textContent = usd(0);
      setTimeout(() => countUp(el, Number(el.dataset.count), usd, 900), reduceMotion.matches ? 0 : 900);
    });
  });
}, { threshold: 0.15, rootMargin: '0px 0px -40px 0px' });
document.querySelectorAll('.reveal, .beat, .showcase, .guard').forEach((el) => revealer.observe(el));

// The brass line under the steps fills as the section crosses the screen.
function trackSteps() {
  const section = $('process');
  const bar = $('steps-progress');
  let ticking = false;
  const update = () => {
    ticking = false;
    const r = section.getBoundingClientRect();
    const progress = Math.min(1, Math.max(0, (window.innerHeight * 0.85 - r.top) / (r.height * 0.7)));
    bar.style.setProperty('--progress', reduceMotion.matches ? 1 : progress.toFixed(3));
  };
  window.addEventListener('scroll', () => {
    if (!ticking) { ticking = true; requestAnimationFrame(update); }
  }, { passive: true });
  update();
}

// Mobile: a fixed call to action once the form leaves the screen.
const sticky = $('sticky-cta');
new IntersectionObserver(([e]) => sticky.classList.toggle('is-visible', !e.isIntersecting), { threshold: 0 })
  .observe($('open-wallet'));

followPointer();
trackSteps();

// ===========================================================================
// The lens: the number turns into its proof under the pointer. Both faces share one grid cell
// (see styles.css), so only the mask moves. Keyboard and screen reader users get the button.
// ===========================================================================
function setupLens() {
  const lens = $('lens');
  const toggle = $('lens-toggle');
  const face = lens.querySelector('.lens__face');
  let frame = 0;
  let sweeping = 0;

  const place = (x, y) => {
    lens.style.setProperty('--mx', `${x.toFixed(1)}px`);
    lens.style.setProperty('--my', `${y.toFixed(1)}px`);
  };
  const follow = (e) => {
    cancelAnimationFrame(sweeping);
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const r = face.getBoundingClientRect();
      place(e.clientX - r.left, e.clientY - r.top);
    });
  };
  const rest = () => lens.removeAttribute('data-active');

  lens.addEventListener('pointerenter', (e) => { lens.dataset.active = ''; follow(e); });
  lens.addEventListener('pointerdown', (e) => { lens.dataset.active = ''; follow(e); });
  lens.addEventListener('pointermove', follow);
  lens.addEventListener('pointerleave', rest);
  lens.addEventListener('pointerup', (e) => { if (e.pointerType !== 'mouse') rest(); });
  lens.addEventListener('pointercancel', rest);

  toggle.addEventListener('click', () => {
    const open = lens.toggleAttribute('data-open');
    toggle.setAttribute('aria-pressed', String(open));
    toggle.textContent = open ? 'Hide the proof' : 'Show the whole proof';
  });

  // Once, the first time it is on screen, the lens sweeps across so the trick is seen before it is read.
  if (reduceMotion.matches) return;
  new IntersectionObserver(([entry], observer) => {
    if (!entry.isIntersecting) return;
    observer.disconnect();
    const start = performance.now() + 700;
    const duration = 1500;
    const tick = (now) => {
      if (lens.matches('[data-active]')) return;
      const t = Math.min(1, Math.max(0, (now - start) / duration));
      const r = face.getBoundingClientRect();
      const eased = t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2;
      lens.dataset.active = '';
      place(r.width * (0.1 + 0.62 * eased), r.height * 0.32);
      if (t < 1) { sweeping = requestAnimationFrame(tick); } else { lens.removeAttribute('data-active'); }
    };
    sweeping = requestAnimationFrame(tick);
  }, { threshold: 0.6 }).observe(lens);
}
setupLens();

// ===========================================================================
// The Android download. The HTML links to the install instructions, which is right until an APK is
// published. The deploy writes release.json from the latest GitHub release (site/build.mjs); when it
// names an APK the links point straight at it. Anything unexpected leaves the instructions in place.
// ===========================================================================
function formatSize(bytes) {
  return `${Math.round(bytes / 1_000_000)} MB`;
}

/** Returns the release when release.json describes a download this page may link to, otherwise null. */
function readRelease(data) {
  if (!data || typeof data.version !== 'string' || !data.apk) return null;
  if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(data.version)) return null;
  if (typeof data.apk.url !== 'string' || !data.apk.url.startsWith('https://github.com/')) return null;
  if (typeof data.releaseUrl !== 'string' || !data.releaseUrl.startsWith('https://github.com/')) return null;
  return data;
}

async function setupRelease() {
  const links = document.querySelectorAll('[data-apk]');
  const meta = $('apk-meta');
  if (!links.length) return;
  let release = null;
  try {
    const response = await fetch('release.json', { cache: 'no-cache' });
    if (response.ok) release = readRelease(await response.json());
  } catch {
    // Offline or blocked: the install instructions stay.
  }
  if (!release) return;

  for (const link of links) {
    link.href = release.apk.url;
    link.setAttribute('download', '');
    link.textContent = link.classList.contains('btn') ? `Download for Android · v${release.version}` : `Download it for Android (v${release.version})`;
  }
  if (meta) {
    const size = Number.isFinite(release.apk.sizeBytes) ? ` · ${formatSize(release.apk.sizeBytes)}` : '';
    meta.textContent = `Android APK${size} · `;
    const notes = document.createElement('a');
    notes.href = release.releaseUrl;
    notes.rel = 'noopener';
    notes.textContent = 'release notes and checksum';
    meta.append(notes);
    meta.hidden = false;
  }
}
setupRelease();
