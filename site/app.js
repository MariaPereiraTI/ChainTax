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
  period: 'novembro de 2026',
  block: '305.490.221',
  received: 311280,
  sent: 101310,
  events: [
    { date: '03/11/2026', op: 'Recebido · 12 SOL', direction: 'in', usd: 218880, level: 'reference',
      hash: '5xR9kLp8vN2wQ7zT4mP4qW9bH3cF6jD1sA8eY2uKa7Lm3', slot: '303.881.020 · 03/11/2026 09:14',
      source: 'CoinGecko · vela de 1 h das 09:00', range: 'US$ 181,90 – 182,85', price: 'US$ 182,40 / SOL',
      formula: '12 × US$ 182,40', raw: '4f1c2a9e07b3d85c61e0f94a2b7d3c58e19a0b6f2d4c8e73a5b9061f3e2d7c48' },
    { date: '14/11/2026', op: 'Enviado · 5,5 SOL', direction: 'out', usd: 101310, level: 'reference',
      hash: '3mK7vB9nQ4wE8rT2yU6iO1pA5sD7fG9hJ2kL4zX8cV1bN', slot: '304.889.104 · 14/11/2026 18:42',
      source: 'CoinGecko · vela de 1 h das 18:00', range: 'US$ 183,70 – 184,55', price: 'US$ 184,20 / SOL',
      formula: '5,5 × US$ 184,20', raw: 'a83d0e5b6c2f1947d8e3b0a5c71f629e4d8b3a06c5f2e19d7b4a8063e1c5f92a' },
    { date: '21/11/2026', op: 'Recebido · 4.000 JUP', direction: 'in', usd: 92400, level: 'reference',
      hash: '9pL2wM6nB4vC8xZ1aS3dF5gH7jK9qW2eR4tY6uI8oP5mK', slot: '305.112.980 · 21/11/2026 14:15',
      source: 'CoinGecko · vela de 1 h das 14:00', range: 'US$ 0,2296 – 0,2322', price: 'US$ 0,2310 / JUP',
      formula: '4.000 × US$ 0,2310', raw: '1e6b9d2f4a8c07e3b5d91f6a2c4e8b03d7f5a19c6e2b4d80a3f7c1e95b2d6a04' },
    { date: '27/11/2026', op: 'Recebido · 1.250.000 de um token fora da lista', direction: 'in', usd: null, level: 'no_price',
      hash: '2vC8xZ1aS3dF5gH7jK9qW2eR4tY6uI8oP0lK9jH7gF3dS', slot: '305.490.221 · 27/11/2026 21:08',
      source: 'Nenhuma fonte confiável para este ativo', range: '—', price: '—',
      formula: 'Fica fora dos totais, com o motivo', raw: 'c94e1a7d3b6f2058e9d4c1a7b3f6e2905d8c4b1a7e3f6d29c05b8e4a1d7c3f62' }
  ]
};

const LEVEL_LABEL = { reference: 'Referência', no_price: 'Sem preço' };
const BASE58 = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)');
const finePointer = matchMedia('(pointer: fine)');

const $ = (id) => document.getElementById(id);
const short = (a, head = 4, tail = 4) => `${a.slice(0, head)}…${a.slice(-tail)}`;
const isValid = (a) => /^[1-9A-HJ-NP-Za-km-z]{32,44}$/.test(a.trim());

/** Formats integer cents as "US$ 1.234,56" without floating point. */
function usd(cents) {
  const sign = cents < 0 ? '-' : '';
  const abs = Math.abs(cents);
  const whole = String(Math.floor(abs / 100)).replace(/\B(?=(\d{3})+(?!\d))/g, '.');
  return `${sign}US$ ${whole},${String(abs % 100).padStart(2, '0')}`;
}

const input = $('wallet');
const form = $('audit-form');
const submit = $('submit');
const submitLabel = $('submit-label');
const statusEl = $('status');
const jaca = $('jaca');
const mascot = $('mascot');
const results = $('resultado');
const rowsEl = $('ledger-rows');

// ===========================================================================
// Mascots
// ===========================================================================
function setStatus(state, message, tone) {
  jaca.dataset.state = state;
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

// He leans toward the pointer and ducks behind the counter as you scroll away.
function followPointer() {
  const hero = document.querySelector('.hero');
  let frame = 0;
  hero.addEventListener('pointermove', (e) => {
    if (reduceMotion.matches || !finePointer.matches) return;
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      const r = mascot.getBoundingClientRect();
      const dx = (e.clientX - (r.left + r.width / 2)) / window.innerWidth;
      mascot.style.setProperty('--tilt', `${Math.max(-5, Math.min(5, dx * 12)).toFixed(2)}deg`);
    });
  });
  hero.addEventListener('pointerleave', () => mascot.style.setProperty('--tilt', '0deg'));
}

function duckOnScroll() {
  let ticking = false;
  const update = () => {
    ticking = false;
    if (reduceMotion.matches) return;
    mascot.style.setProperty('--sink', `${Math.min(window.scrollY * 0.22, 70).toFixed(1)}px`);
  };
  window.addEventListener('scroll', () => {
    if (!ticking) { ticking = true; requestAnimationFrame(update); }
  }, { passive: true });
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
  s.textContent = level === 'reference' ? 'Prova: referência' : 'Sem preço';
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
input.addEventListener('input', () => {
  const v = input.value.trim();
  input.removeAttribute('aria-invalid');
  if (!v) return setStatus('idle', 'Cole um endereço Solana para abrir no app, ou veja um relatório de exemplo.');
  if (isValid(v)) return setStatus('ready', 'Endereço válido. Toque em Abrir no app ChainTax.', 'ok');
  setStatus('idle', `Endereço com ${v.length} caracteres. Os endereços Solana têm de 32 a 44.`);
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
  toast('Não foi possível ler a área de transferência. Cole com Ctrl+V ou ⌘+V.');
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
  submitLabel.textContent = 'Abrir no app ChainTax';
}

form.addEventListener('submit', (e) => {
  e.preventDefault();
  const v = input.value.trim();
  if (!v) return fail('Cole um endereço antes, ou veja um relatório de exemplo.');
  if (!isValid(v)) return fail('Esse endereço não é um endereço Solana válido. Confira se copiou inteiro.');
  openInApp(v);
});

/** Hands the address to the installed app; if nothing takes it, points to the install. */
function openInApp(address) {
  setStatus('busy', 'Abrindo a carteira no app ChainTax…');
  submit.disabled = true;
  submit.setAttribute('aria-busy', 'true');
  submitLabel.textContent = 'Abrindo…';

  let left = false;
  const onHide = () => { if (document.hidden) left = true; };
  document.addEventListener('visibilitychange', onHide);
  window.location.href = APP_WALLET_URL + encodeURIComponent(address);

  setTimeout(() => {
    document.removeEventListener('visibilitychange', onHide);
    resetSubmit();
    if (left) {
      setStatus('done', 'Carteira aberta no app.', 'ok');
      react('hop');
      return;
    }
    setStatus('error', 'O app não abriu. Instale o ChainTax no Android e cole o endereço lá.', 'error');
    react('shake');
  }, APP_OPEN_WAIT_MS);
}

$('sample').addEventListener('click', () => {
  setStatus('busy', 'Montando o relatório de exemplo…');
  setTimeout(() => {
    setStatus('done', 'Pronto. Selecione um lançamento para ver de onde saiu o número.', 'ok');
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
  op.append(Object.assign(document.createElement('small'), { textContent: `Transação ${short(ev.hash, 6, 4)}` }));
  const level = Object.assign(document.createElement('span'), { className: 'ledger__level', textContent: LEVEL_LABEL[ev.level] });
  level.dataset.level = ev.level;
  const value = document.createElement('span');
  if (ev.usd === null) {
    value.className = 'ledger__pnl is-none';
    value.textContent = 'sem preço';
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
    ? '1 operação fica fora dos totais, com o motivo'
    : `${unpriced} operações ficam fora dos totais, com o motivo`;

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
  $('pf-usd').textContent = ev.usd === null ? 'sem preço' : usd(ev.usd);
  stamp(ev.level);
}

// ===========================================================================
// CSV export of the example (BOM + decimal comma for Excel in pt-BR)
// ===========================================================================
$('export').addEventListener('click', () => {
  const plain = (cents) => (cents === null ? '' : usd(cents).replace('US$ ', ''));
  const lines = [
    'Data;Operacao;Direcao;Valor_USD;Nivel_de_prova;Faixa_da_hora;Assinatura_Solana;Resposta_bruta_SHA256',
    ...EXAMPLE.events.map((ev) => [
      ev.date, ev.op, ev.direction === 'out' ? 'saida' : 'entrada', plain(ev.usd),
      LEVEL_LABEL[ev.level], ev.range, ev.hash, ev.raw
    ].join(';'))
  ];
  const blob = new Blob(['﻿' + lines.join('\r\n')], { type: 'text/csv;charset=utf-8;' });
  const url = URL.createObjectURL(blob);
  const a = Object.assign(document.createElement('a'), { href: url, download: 'ChainTax_exemplo_nov2026.csv' });
  document.body.append(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
  toast('Exemplo baixado.');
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
document.querySelectorAll('.reveal').forEach((el) => revealer.observe(el));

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
  .observe($('auditar'));

followPointer();
duckOnScroll();
trackSteps();
