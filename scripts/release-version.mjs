#!/usr/bin/env node
// The version of a release lives in one place per file and the git tag must agree with all of them.
//
//   node scripts/release-version.mjs check v1.2.3   # fails when the tag and the files disagree
//   node scripts/release-version.mjs set 1.2.3      # writes the version into the files
//
// `check` is what the release workflow runs first, so an APK is never built under the wrong number.
// With GITHUB_OUTPUT set it also writes `version` and `prerelease` for the next steps.
// Android compares `versionCode`, not this number; EAS raises that one by itself (eas.json).

import { appendFileSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..');
const NUMBER = '(0|[1-9]\\d*)';
const PRE = '[0-9A-Za-z-]+';
const VERSION = new RegExp(`^${NUMBER}\\.${NUMBER}\\.${NUMBER}(?:-${PRE}(?:\\.${PRE})*)?$`);

/** "v1.2.3" -> "1.2.3". Throws when the tag is not a release tag. */
export function versionFromTag(tag) {
  if (typeof tag !== 'string' || !tag.startsWith('v') || !VERSION.test(tag.slice(1))) {
    throw new Error(`"${tag}" is not a release tag: use v<major>.<minor>.<patch>, e.g. v1.2.3 or v1.2.3-rc.1`);
  }
  return tag.slice(1);
}

/** A version with a "-" suffix (1.2.3-rc.1) is a pre-release: it is built, but never becomes the latest. */
export function isPrerelease(version) {
  return version.includes('-');
}

/** Returns the problems found; an empty list means the tag and the files agree. */
export function mismatches(version, files) {
  return Object.entries(files)
    .filter(([, found]) => found !== version)
    .map(([name, found]) => `${name} says ${found === undefined ? 'nothing' : `"${found}"`}, the tag says "${version}"`);
}

const readJson = (name) => JSON.parse(readFileSync(join(ROOT, name), 'utf8'));
const writeJson = (name, value) => writeFileSync(join(ROOT, name), `${JSON.stringify(value, null, 2)}\n`);

function versionsOnDisk() {
  const lock = readJson('package-lock.json');
  return {
    'app.json (expo.version)': readJson('app.json').expo?.version,
    'package.json': readJson('package.json').version,
    'package-lock.json': lock.version,
    'package-lock.json (packages[""])': lock.packages?.['']?.version,
  };
}

function setVersion(version) {
  const app = readJson('app.json');
  app.expo.version = version;
  writeJson('app.json', app);

  const pkg = readJson('package.json');
  pkg.version = version;
  writeJson('package.json', pkg);

  const lock = readJson('package-lock.json');
  lock.version = version;
  if (lock.packages?.['']) lock.packages[''].version = version;
  writeJson('package-lock.json', lock);
}

function main([command, value]) {
  try {
    if (command === 'check') {
      const version = versionFromTag(value);
      const problems = mismatches(version, versionsOnDisk());
      if (problems.length > 0) {
        console.error(`The tag ${value} does not match the code:\n- ${problems.join('\n- ')}`);
        console.error(`Run "npm run release:version -- ${version}", commit it, and tag that commit.`);
        return 1;
      }
      console.log(`${value} matches the code (version ${version}${isPrerelease(version) ? ', pre-release' : ''}).`);
      if (process.env.GITHUB_OUTPUT) {
        appendFileSync(process.env.GITHUB_OUTPUT, `version=${version}\nprerelease=${isPrerelease(version)}\n`);
      }
      return 0;
    }
    if (command === 'set') {
      if (!VERSION.test(value ?? '')) throw new Error(`"${value}" is not a version: use <major>.<minor>.<patch>, e.g. 1.2.3`);
      setVersion(value);
      console.log(`Version set to ${value} in app.json, package.json and package-lock.json. Commit it, then tag v${value}.`);
      return 0;
    }
  } catch (error) {
    console.error(error.message);
    return 2;
  }
  console.error('usage: node scripts/release-version.mjs check <tag> | set <version>');
  return 2;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  process.exit(main(process.argv.slice(2)));
}
