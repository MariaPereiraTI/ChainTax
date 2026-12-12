#!/usr/bin/env node
// Smoke test for a running ChainTax API (#018 acceptance, #045 integration).
//
//   node scripts/smoke-api.mjs <base-url> [wallet-address]
//   npm run smoke:api -- https://example.trycloudflare.com 7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU
//
// Without a wallet it checks the routes that never touch the Solana RPC: health,
// the error contract and the response headers. With a wallet it also reads one
// small page and checks its shape. Exit code 1 when anything fails. It prints
// statuses and codes only, never a response body or the RPC URL.

const SLOW_MS = 25_000; // The host cuts a response at 30 seconds.
const SYSTEM_PROGRAM = '11111111111111111111111111111111';
// The network the API must be reading. Development, tests and the demo are devnet;
// a mainnet check is asked for on purpose (CHAINTAX_EXPECT_NETWORK=mainnet-beta).
const EXPECTED_NETWORK = (process.env.CHAINTAX_EXPECT_NETWORK ?? 'devnet').trim();
if (EXPECTED_NETWORK !== 'devnet' && EXPECTED_NETWORK !== 'mainnet-beta') {
  console.error('CHAINTAX_EXPECT_NETWORK must be devnet or mainnet-beta');
  process.exit(2);
}

const [baseArg, wallet] = process.argv.slice(2);
if (!baseArg) {
  console.error('usage: node scripts/smoke-api.mjs <base-url> [wallet-address]');
  process.exit(2);
}

let base;
try {
  base = new URL(baseArg);
} catch {
  console.error('the base URL is not a valid URL');
  process.exit(2);
}
if (base.protocol !== 'https:' && base.protocol !== 'http:') {
  console.error('the base URL must be http or https');
  process.exit(2);
}

const failures = [];
let passed = 0;

function check(name, ok, detail = '') {
  if (ok) {
    passed += 1;
    console.log(`PASS  ${name}`);
  } else {
    failures.push(name);
    console.log(`FAIL  ${name}${detail ? `  (${detail})` : ''}`);
  }
}

async function call(path, init = {}) {
  const started = Date.now();
  try {
    const response = await fetch(new URL(path, base), {
      signal: AbortSignal.timeout(35_000),
      ...init,
    });
    const text = await response.text();
    let json = null;
    try {
      json = JSON.parse(text);
    } catch {
      // Not JSON: json stays null and the check that needs it fails.
    }
    return { response, json, text, ms: Date.now() - started };
  } catch (error) {
    return { response: null, json: null, text: '', ms: Date.now() - started, error };
  }
}

function isLoopback(host) {
  return host === 'localhost' || host === '[::1]' || /^127\./.test(host);
}

async function expectError(name, path, status, code) {
  const { response, json, error } = await call(path);
  if (!response) {
    check(name, false, `no response: ${error?.name ?? 'error'}`);
    return;
  }
  const keys = json?.error ? Object.keys(json.error).sort().join(',') : '';
  check(
    name,
    response.status === status && json?.error?.code === code && keys === 'code,message',
    `status ${response.status}, code ${json?.error?.code ?? 'none'}`,
  );
}

async function main() {
  check(
    'served over https (or loopback)',
    base.protocol === 'https:' || isLoopback(base.hostname),
    'the phone outside your network needs https',
  );

  for (const path of ['/v1/health', '/healthz']) {
    const { response, json, error } = await call(path);
    check(
      `GET ${path} answers {"status":"ok"}`,
      response?.status === 200 && json?.status === 'ok',
      response ? `status ${response.status}` : `no response: ${error?.name ?? 'error'}`,
    );
  }

  const health = await call('/v1/health');
  check(`the API reads ${EXPECTED_NETWORK}`, health.json?.network === EXPECTED_NETWORK, `says ${health.json?.network ?? 'nothing'}`);

  const head = await call('/v1/health', { method: 'HEAD' });
  check('HEAD /v1/health answers 200 (uptime monitors)', head.response?.status === 200);

  const headers = (await call('/v1/health')).response?.headers;
  check('responses carry X-Request-Id', Boolean(headers?.get('x-request-id')));
  check('responses carry X-Content-Type-Options: nosniff', headers?.get('x-content-type-options') === 'nosniff');
  check('responses are JSON', (headers?.get('content-type') ?? '').startsWith('application/json'));

  await expectError('unknown route is 404 not_found', '/v1/nope', 404, 'not_found');
  await expectError(
    'an invalid address is 400 invalid_address',
    '/v1/wallets/not-an-address/events',
    400,
    'invalid_address',
  );
  await expectError(
    'limit=0 is 400 invalid_limit',
    `/v1/wallets/${SYSTEM_PROGRAM}/events?limit=0`,
    400,
    'invalid_limit',
  );
  await expectError(
    'limit=21 is 400 invalid_limit',
    `/v1/wallets/${SYSTEM_PROGRAM}/events?limit=21`,
    400,
    'invalid_limit',
  );
  await expectError(
    'a malformed cursor is 400 invalid_cursor',
    `/v1/wallets/${SYSTEM_PROGRAM}/events?cursor=zzz`,
    400,
    'invalid_cursor',
  );

  const post = await call(`/v1/wallets/${SYSTEM_PROGRAM}/events`, { method: 'POST' });
  check('POST on the events route is 405', post.response?.status === 405 && post.json?.error?.code === 'method_not_allowed');

  if (!wallet) {
    console.log('SKIP  the events page (pass a wallet address as the second argument)');
    return;
  }

  const page = await call(`/v1/wallets/${wallet}/events?limit=3`);
  const body = page.json;
  if (page.response?.status === 429) {
    check('the events page', false, 'rate limited (429): wait for Retry-After and run again');
    return;
  }
  check('GET events?limit=3 answers 200', page.response?.status === 200, `status ${page.response?.status ?? 'none'}`);
  if (page.response?.status !== 200) return;

  check('the page echoes the address', body?.address === wallet);
  check(`the page is from ${EXPECTED_NETWORK}`, body?.network === EXPECTED_NETWORK);
  check('transactions is a list of at most 3', Array.isArray(body?.transactions) && body.transactions.length <= 3);
  check(
    'next_cursor is a string or null',
    body?.next_cursor === null || typeof body?.next_cursor === 'string',
  );
  check(
    'page has from, to, history_complete and the two counters',
    ['from', 'to', 'history_complete', 'unavailable_count', 'failed_decode_count'].every(
      (key) => body?.page && key in body.page,
    ),
  );
  const events = (body?.transactions ?? []).flatMap((tx) => tx.events ?? []);
  check('every event carries a price claim', events.every((event) => event.price && typeof event.price === 'object'));
  check(`the page took under ${SLOW_MS / 1000}s`, page.ms < SLOW_MS, `${Math.round(page.ms / 1000)}s`);
}

await main();

console.log(`\n${passed} passed, ${failures.length} failed`);
if (failures.length > 0) {
  console.log(`failed: ${failures.join('; ')}`);
  process.exit(1);
}
