import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

import { isPrerelease, mismatches, versionFromTag } from './release-version.mjs';

const HERE = dirname(fileURLToPath(import.meta.url));
const SCRIPT = join(HERE, 'release-version.mjs');

test('a release tag is v<major>.<minor>.<patch> with an optional pre-release suffix', () => {
  assert.equal(versionFromTag('v1.2.3'), '1.2.3');
  assert.equal(versionFromTag('v0.0.1'), '0.0.1');
  assert.equal(versionFromTag('v10.20.30'), '10.20.30');
  assert.equal(versionFromTag('v1.2.3-rc.1'), '1.2.3-rc.1');
});

test('anything else is refused, so a stray tag cannot start a release', () => {
  for (const tag of ['1.2.3', 'v1.2', 'v1.2.3.4', 'v01.2.3', 'v1.2.3+build', 'v1.2.3-', 'v1.2.3-rc..1', 'v1.2.x', 'V1.2.3', 'v', '', undefined, 'refs/tags/v1.2.3']) {
    assert.throws(() => versionFromTag(tag), /not a release tag/, String(tag));
  }
});

test('only a suffixed version is a pre-release', () => {
  assert.equal(isPrerelease('1.2.3'), false);
  assert.equal(isPrerelease('1.2.3-rc.1'), true);
});

test('every file must carry the tag version, and each disagreement is named', () => {
  assert.deepEqual(mismatches('1.2.3', { a: '1.2.3', b: '1.2.3' }), []);
  assert.deepEqual(mismatches('1.2.3', { 'app.json': '1.2.2', 'package.json': '1.2.3', lock: undefined }), [
    'app.json says "1.2.2", the tag says "1.2.3"',
    'lock says nothing, the tag says "1.2.3"',
  ]);
});

const run = (cwdScript, ...args) => spawnSync(process.execPath, [cwdScript, ...args], { encoding: 'utf8', env: { ...process.env, GITHUB_OUTPUT: '' } });

test('the version in the repository today is releasable: app.json, package.json and the lockfile agree', () => {
  const version = JSON.parse(readFileSync(join(HERE, '..', 'app.json'), 'utf8')).expo.version;
  const ok = run(SCRIPT, 'check', `v${version}`);
  assert.equal(ok.status, 0, ok.stderr);
  const wrong = run(SCRIPT, 'check', 'v999.0.0');
  assert.equal(wrong.status, 1);
  assert.match(wrong.stderr, /does not match the code/);
  assert.match(wrong.stderr, /npm run release:version -- 999\.0\.0/);
});

test('"set" writes the version into the three files and "check" then accepts the tag', () => {
  const dir = mkdtempSync(join(tmpdir(), 'chaintax-release-'));
  mkdirSync(join(dir, 'scripts'));
  cpSync(SCRIPT, join(dir, 'scripts', 'release-version.mjs'));
  writeFileSync(join(dir, 'app.json'), `${JSON.stringify({ expo: { name: 'X', version: '1.0.0' } }, null, 2)}\n`);
  writeFileSync(join(dir, 'package.json'), `${JSON.stringify({ name: 'x', version: '1.0.0' }, null, 2)}\n`);
  writeFileSync(join(dir, 'package-lock.json'), `${JSON.stringify({ name: 'x', version: '1.0.0', packages: { '': { name: 'x', version: '1.0.0' }, 'node_modules/y': { version: '9.9.9' } } }, null, 2)}\n`);

  const script = join(dir, 'scripts', 'release-version.mjs');
  assert.equal(run(script, 'check', 'v1.1.0').status, 1);
  const set = run(script, 'set', '1.1.0');
  assert.equal(set.status, 0, set.stderr);
  assert.equal(run(script, 'check', 'v1.1.0').status, 0);

  const lock = JSON.parse(readFileSync(join(dir, 'package-lock.json'), 'utf8'));
  assert.equal(lock.packages['node_modules/y'].version, '9.9.9', 'a dependency keeps its own version');
  assert.ok(readFileSync(join(dir, 'app.json'), 'utf8').endsWith('}\n'), 'the file keeps its final newline');

  assert.equal(run(script, 'set', '1.1').status, 2);
  assert.equal(run(script, 'set', 'v1.1.0').status, 2);
});
