import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { chmodSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import http from 'node:http';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test, { after } from 'node:test';
import { fileURLToPath } from 'node:url';

const SCRIPT = join(dirname(fileURLToPath(import.meta.url)), 'vm', 'chaintax-url-sync.sh');
const TOKEN = 'ghp_test_token_never_print_me';
const VAR = '/repos/MariaPereiraTI/ChainTax/actions/variables/EXPO_PUBLIC_CHAINTAX_API_URL';

const servers = [];
// Closed here, not by each test, so a failed assertion cannot leave a server holding the process open.
after(() => { for (const server of servers) { server.closeAllConnections(); server.close(); } });

/** One server plays both the tunnel (/v1/health) and the GitHub API. */
async function world(setup = {}) {
  const state = { variable: null, health: 200, get: 200, patch: 204, post: 201, dispatch: 204, calls: [], ...setup };
  const server = http.createServer((req, res) => {
    let body = '';
    req.on('data', (chunk) => { body += chunk; });
    req.on('end', () => {
      const call = { method: req.method, path: req.url, auth: req.headers.authorization, body: body ? JSON.parse(body) : null };
      state.calls.push(call);
      const reply = (status, payload) => { res.writeHead(status, { 'Content-Type': 'application/json' }); res.end(payload ? JSON.stringify(payload) : ''); };
      if (req.url === '/v1/health') return reply(state.health, { status: 'ok' });
      if (req.method === 'GET' && req.url === VAR) {
        if (state.get !== 200) return reply(state.get, { message: 'x' });
        return state.variable === null ? reply(404, { message: 'Not Found' }) : reply(200, { name: 'EXPO_PUBLIC_CHAINTAX_API_URL', value: state.variable });
      }
      if (req.method === 'PATCH' && req.url === VAR) return reply(state.patch);
      if (req.method === 'POST' && req.url === '/repos/MariaPereiraTI/ChainTax/actions/variables') return reply(state.post);
      if (req.method === 'POST' && req.url === '/repos/MariaPereiraTI/ChainTax/actions/workflows/release.yml/dispatches') return reply(state.dispatch);
      return reply(599, { message: `unexpected ${req.method} ${req.url}` });
    });
  });
  servers.push(server);
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const url = `http://127.0.0.1:${server.address().port}`;
  const home = mkdtempSync(join(tmpdir(), 'chaintax-sync-'));
  return { state, url, home, writes: () => state.calls.filter((c) => c.method !== 'GET' && c.path !== '/v1/health') };
}

function run(w, { args = [], env = {} } = {}) {
  return new Promise((resolve) => {
    const child = spawn('bash', [SCRIPT, ...args], {
      env: {
        PATH: process.env.PATH,
        HOME: w.home,
        GITHUB_TOKEN: TOKEN,
        GITHUB_API: w.url,
        CHAINTAX_URL_SYNC_ALLOW_HTTP: '1',
        HEALTH_TRIES: '2',
        HEALTH_WAIT: '0',
        STATE_DIR: join(w.home, 'state'),
        ...env,
      },
    });
    let out = '';
    child.stdout.on('data', (d) => { out += d; });
    child.stderr.on('data', (d) => { out += d; });
    child.on('close', (status) => resolve({ status, out }));
  });
}

test('a new address: the variable is set to it, the rebuild is asked for, and the token only goes to GitHub', async () => {
  const w = await world({ variable: 'https://old.trycloudflare.com' });
  const { status, out } = await run(w, { args: [w.url] });
  assert.equal(status, 0, out);
  assert.deepEqual(w.writes().map((c) => [c.method, c.path]), [
    ['PATCH', VAR],
    ['POST', '/repos/MariaPereiraTI/ChainTax/actions/workflows/release.yml/dispatches'],
  ]);
  const [patch, dispatch] = w.writes();
  assert.deepEqual(patch.body, { name: 'EXPO_PUBLIC_CHAINTAX_API_URL', value: w.url });
  assert.deepEqual(dispatch.body, { ref: 'main', inputs: { publish: 'true' } });
  for (const call of w.state.calls.filter((c) => c.path !== '/v1/health')) assert.equal(call.auth, `Bearer ${TOKEN}`);
  assert.equal(w.state.calls.find((c) => c.path === '/v1/health').auth, undefined, 'the tunnel never sees the token');
  assert.ok(!out.includes(TOKEN), 'the token is not printed');
});

test('the same address again does nothing, so a timer can run it forever', async () => {
  const w = await world({ variable: 'placeholder' });
  w.state.variable = w.url;
  assert.equal((await run(w, { args: [w.url] })).status, 0);
  assert.equal(w.writes().length, 1, 'the variable was already right, so the first run only asks for the build');
  const before = w.state.calls.length;
  const again = await run(w, { args: [w.url] });
  assert.equal(again.status, 0);
  assert.match(again.out, /unchanged/);
  assert.deepEqual(w.state.calls.slice(before).map((c) => c.method + ' ' + c.path), ['GET /v1/health', `GET ${VAR}`]);
});

test('a variable that is right but never built is built once', async () => {
  const w = await world();
  w.state.variable = w.url;
  assert.equal((await run(w, { args: [w.url] })).status, 0);
  assert.deepEqual(w.writes().map((c) => c.method + ' ' + c.path.split('/').slice(-1)[0]), ['POST dispatches']);
});

test('a variable that does not exist yet is created', async () => {
  const w = await world({ variable: null });
  assert.equal((await run(w, { args: [w.url] })).status, 0);
  assert.deepEqual(w.writes().map((c) => c.method + ' ' + c.path.split('/').slice(-1)[0]), ['POST variables', 'POST dispatches']);
  assert.deepEqual(w.writes()[0].body, { name: 'EXPO_PUBLIC_CHAINTAX_API_URL', value: w.url });
});

test('an address that does not answer changes nothing and says so (exit 3)', async () => {
  const w = await world({ variable: 'https://old.trycloudflare.com', health: 502 });
  const { status, out } = await run(w, { args: [w.url] });
  assert.equal(status, 3);
  assert.match(out, /does not answer/);
  assert.equal(w.state.calls.filter((c) => c.path === '/v1/health').length, 2, 'it tried the configured number of times');
  assert.equal(w.state.calls.filter((c) => c.path !== '/v1/health').length, 0, 'GitHub was not touched');
});

test('only a bare https address is accepted', async () => {
  const w = await world();
  for (const bad of ['http://x.trycloudflare.com', 'https://x.trycloudflare.com/v1', 'javascript:alert(1)', 'https://x y.com', 'not a url', 'https://x.com"}']) {
    const { status } = await run(w, { args: [bad], env: { CHAINTAX_URL_SYNC_ALLOW_HTTP: '0' } });
    assert.equal(status, 2, bad);
  }
  assert.equal(w.state.calls.length, 0);
});

test('with no argument it reads the address the tunnel wrote', async () => {
  const w = await world({ variable: 'x' });
  const file = join(w.home, 'chaintax.url');
  writeFileSync(file, `${w.url}\n`);
  assert.equal((await run(w, { env: { URL_FILE: file } })).status, 0);
  assert.equal(w.writes()[0].body.value, w.url);
  assert.equal((await run(w, { env: { URL_FILE: join(w.home, 'missing') } })).status, 2);
});

test('GitHub refusing the variable stops before the rebuild (exit 4)', async () => {
  const w = await world({ variable: 'old', patch: 403 });
  const { status, out } = await run(w, { args: [w.url] });
  assert.equal(status, 4);
  assert.match(out, /403 writing EXPO_PUBLIC_CHAINTAX_API_URL/);
  assert.ok(!w.writes().some((c) => c.path.endsWith('/dispatches')));
});

test('a refused rebuild is retried on the next run, without writing the variable again', async () => {
  const w = await world({ variable: 'old', dispatch: 422 });
  assert.equal((await run(w, { args: [w.url] })).status, 4);
  w.state.dispatch = 204;
  w.state.calls.length = 0;
  w.state.variable = w.url;
  assert.equal((await run(w, { args: [w.url] })).status, 0);
  assert.deepEqual(w.writes().map((c) => c.path.split('/').slice(-1)[0]), ['dispatches']);
});

test('a token that cannot read variables is reported, not guessed around', async () => {
  const w = await world({ get: 403 });
  const { status, out } = await run(w, { args: [w.url] });
  assert.equal(status, 4);
  assert.match(out, /403 reading/);
  assert.equal(w.writes().length, 0);
});

test('a dry run asks GitHub what it would change and changes nothing', async () => {
  const w = await world({ variable: 'old' });
  const { status, out } = await run(w, { args: [w.url], env: { DRY_RUN: '1' } });
  assert.equal(status, 0);
  assert.match(out, /dry run: would set/);
  assert.equal(w.writes().length, 0);
});

test('an env file other users can read is refused, because it holds the token', async () => {
  const w = await world();
  const file = join(w.home, 'url-sync.env');
  writeFileSync(file, `GITHUB_TOKEN=${TOKEN}\n`);
  chmodSync(file, 0o644);
  const { status, out } = await run(w, { args: [w.url], env: { CHAINTAX_URL_SYNC_ENV: file, GITHUB_TOKEN: '' } });
  assert.equal(status, 2);
  assert.match(out, /must not be readable by others/);
  assert.ok(!out.includes(TOKEN));
  chmodSync(file, 0o600);
  assert.equal((await run(w, { args: [w.url], env: { CHAINTAX_URL_SYNC_ENV: file, GITHUB_TOKEN: '' } })).status, 0);
});

test('the token is not on the command line, where ps would show it', () => {
  const source = readFileSync(SCRIPT, 'utf8');
  assert.ok(!/--header[^\n]*Authorization/.test(source));
  assert.ok(!/-H[^\n]*Authorization/.test(source));
  assert.match(source, /curl --config -/);
});
