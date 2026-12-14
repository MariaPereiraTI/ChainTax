import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

import { buildSite, latestRelease, NO_RELEASE, releaseFrom, SCHEMA } from '../site/build.mjs';

const SITE = join(dirname(fileURLToPath(import.meta.url)), '..', 'site');
const REPO = 'MariaPereiraTI/ChainTax';
const TAG = 'v1.2.3';
const SHA = 'ab'.repeat(32);
const url = (name, tag = TAG) => `https://github.com/${REPO}/releases/download/${tag}/${name}`;

const githubRelease = (over = {}) => ({
  tag_name: TAG,
  published_at: '2026-12-13T10:00:00Z',
  assets: [
    { name: `ChainTax-${TAG}.apk`, size: 61_000_000, browser_download_url: url(`ChainTax-${TAG}.apk`) },
    { name: `ChainTax-${TAG}.apk.sha256`, size: 90, browser_download_url: url(`ChainTax-${TAG}.apk.sha256`) },
  ],
  ...over,
});

test('the latest release becomes the page data, with the checksum read from the .sha256 file', () => {
  assert.deepEqual(releaseFrom(githubRelease(), REPO, `${SHA}  ChainTax-${TAG}.apk\n`), {
    schema: SCHEMA,
    version: '1.2.3',
    tag: TAG,
    publishedAt: '2026-12-13T10:00:00Z',
    releaseUrl: `https://github.com/${REPO}/releases/tag/${TAG}`,
    apk: { name: `ChainTax-${TAG}.apk`, url: url(`ChainTax-${TAG}.apk`), sizeBytes: 61_000_000, sha256: SHA },
  });
});

test('a missing or malformed checksum is left out, never invented', () => {
  assert.equal(releaseFrom(githubRelease(), REPO, null).apk.sha256, null);
  assert.equal(releaseFrom(githubRelease(), REPO, 'not a hash  file').apk.sha256, null);
  assert.equal(releaseFrom(githubRelease(), REPO, 'AB'.repeat(32)).apk.sha256, SHA, 'upper case is normalised');
  assert.equal(releaseFrom(githubRelease(), REPO, 'ab'.repeat(31)).apk.sha256, null, 'wrong length');
});

test('a release that is not ours to offer is refused', () => {
  assert.throws(() => releaseFrom(githubRelease({ tag_name: 'nightly' }), REPO, null), /not vX\.Y\.Z/);
  assert.throws(() => releaseFrom(githubRelease({ assets: [] }), REPO, null), /has no ChainTax-v1\.2\.3\.apk/);
  assert.throws(
    () => releaseFrom(githubRelease({ assets: [{ name: `ChainTax-${TAG}.apk`, size: 1, browser_download_url: 'https://evil.example/ChainTax.apk' }] }), REPO, null),
    /not served from/,
  );
  assert.throws(
    () => releaseFrom(githubRelease({ assets: [{ name: `ChainTax-${TAG}.apk`, size: 1, browser_download_url: url(`ChainTax-${TAG}.apk`, 'v9.9.9') }] }), REPO, null),
    /not served from/,
  );
  assert.throws(() => releaseFrom(null, REPO, null), /not vX\.Y\.Z/);
});

/** Replaces fetch for one test. `routes` maps a URL to [status, body]. */
function withFetch(routes, body) {
  const original = globalThis.fetch;
  const seen = [];
  globalThis.fetch = async (input, init = {}) => {
    const address = String(input);
    seen.push({ address, headers: init.headers ?? {} });
    const route = routes[address];
    if (!route) return new Response('unexpected', { status: 599 });
    const [status, payload] = route;
    return new Response(typeof payload === 'string' ? payload : JSON.stringify(payload), { status });
  };
  return Promise.resolve(body(seen)).finally(() => { globalThis.fetch = original; });
}

const API = `https://api.github.com/repos/${REPO}/releases/latest`;

test('a repository with no release yet gives the "no app yet" page data', () =>
  withFetch({ [API]: [404, { message: 'Not Found' }] }, async () => {
    assert.deepEqual(await latestRelease(REPO), NO_RELEASE);
  }));

test('the checksum file is fetched without the API token', () =>
  withFetch(
    { [API]: [200, githubRelease()], [url(`ChainTax-${TAG}.apk.sha256`)]: [200, `${SHA}  ChainTax-${TAG}.apk\n`] },
    async (seen) => {
      const release = await latestRelease(REPO, 'secret-token');
      assert.equal(release.apk.sha256, SHA);
      const [api, sum] = seen;
      assert.equal(api.headers.Authorization, 'Bearer secret-token');
      assert.equal(sum.headers.Authorization, undefined);
    },
  ));

test('a GitHub outage fails the build instead of publishing a page without the app', () =>
  withFetch({ [API]: [503, 'down'] }, async (seen) => {
    await assert.rejects(latestRelease(REPO, undefined, { retryMs: 1 }), /could not read api\.github\.com\/repos\/.*HTTP 503/);
    assert.equal(seen.length, 3, 'it retried before giving up');
  }));

test('the build copies the public files only and writes release.json', () =>
  withFetch({ [API]: [200, githubRelease()], [url(`ChainTax-${TAG}.apk.sha256`)]: [200, SHA] }, async () => {
    const source = mkdtempSync(join(tmpdir(), 'chaintax-site-src-'));
    const out = join(mkdtempSync(join(tmpdir(), 'chaintax-site-out-')), 'dist');
    mkdirSync(join(source, 'assets'));
    writeFileSync(join(source, 'index.html'), '<html></html>');
    writeFileSync(join(source, 'assets', 'a.txt'), 'a');
    for (const private_ of ['build.mjs', 'vercel.json', 'release.json', 'README.md', '.env']) writeFileSync(join(source, private_), 'not public');
    mkdirSync(join(source, 'node_modules'));

    const release = await buildSite({ repo: REPO, source, out });
    assert.equal(release.version, '1.2.3');

    const { readdirSync } = await import('node:fs');
    assert.deepEqual(readdirSync(out).sort(), ['assets', 'index.html', 'release.json']);
    assert.equal(JSON.parse(readFileSync(join(out, 'release.json'), 'utf8')).apk.sha256, SHA);
  }));

test('a repository name that is not owner/name is refused before any request', async () => {
  await assert.rejects(buildSite({ repo: 'not a repo' }), /owner\/name/);
});

test('vercel.json builds into the folder the build script writes', () => {
  const config = JSON.parse(readFileSync(join(SITE, 'vercel.json'), 'utf8'));
  assert.equal(config.buildCommand, 'node build.mjs');
  assert.equal(config.outputDirectory, 'dist');
  assert.equal(config.framework, null);
});

test('the security policy allows exactly the inline script the page has', () => {
  const config = JSON.parse(readFileSync(join(SITE, 'vercel.json'), 'utf8'));
  const policy = config.headers.flatMap((rule) => rule.headers).find((header) => header.key === 'Content-Security-Policy').value;
  const html = readFileSync(join(SITE, 'index.html'), 'utf8');

  const inline = [...html.matchAll(/<script(?![^>]*\bsrc=)[^>]*>([\s\S]*?)<\/script>/g)].map((match) => match[1]);
  assert.ok(inline.length > 0);
  for (const code of inline) {
    const hash = createHash('sha256').update(code).digest('base64');
    assert.ok(policy.includes(`'sha256-${hash}'`), `edit vercel.json: the inline script now hashes to sha256-${hash}`);
  }
  assert.ok(!/unsafe-inline[^;]*script|script-src[^;]*unsafe-inline/.test(policy), 'scripts must not be allowed inline wholesale');
  assert.ok(!/<script[^>]*\bsrc="https?:/.test(html), 'the page loads no script from another host');
});

test('the page has a link for the app that the release data can replace', () => {
  const html = readFileSync(join(SITE, 'index.html'), 'utf8');
  assert.ok(/data-apk/.test(html));
  assert.ok(html.includes('id="apk-meta"'));
});
