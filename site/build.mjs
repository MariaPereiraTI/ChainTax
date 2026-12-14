#!/usr/bin/env node
// Builds the landing page for Vercel (root directory "site", see vercel.json).
//
//   node build.mjs          # run from site/, writes site/dist
//
// The page is static. The one thing that changes between releases is which APK it offers, so this
// script reads the latest GitHub release and writes it to dist/release.json, which app.js shows.
// The release workflow (.github/workflows/release.yml) triggers a new Vercel deploy after it
// publishes a release, and this script runs again on every deploy. Nothing is committed per release.
//
// Environment (all optional):
//   CHAINTAX_REPO   owner/name of the repository that publishes the releases
//   GITHUB_TOKEN    only to raise the API rate limit; it is sent to api.github.com and nowhere else

import { cp, mkdir, readdir, rm, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const DEFAULT_REPO = 'MariaPereiraTI/ChainTax';
export const SCHEMA = 'chaintax.release/v1';
const HERE = dirname(fileURLToPath(import.meta.url));
const OUT = join(HERE, 'dist');

// What is not part of the public page.
const NOT_PUBLISHED = new Set(['build.mjs', 'vercel.json', 'dist', 'node_modules', 'release.json', 'README.md']);

const TAG = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$/;
const SHA256 = /^[0-9a-f]{64}$/;

export const NO_RELEASE = Object.freeze({ schema: SCHEMA, version: null });

/**
 * Turns the GitHub "latest release" response into what the page needs.
 * Throws when the release is not one this project published, so a wrong download link is never shown.
 * `checksumText` is the content of ChainTax-<tag>.apk.sha256 ("<hex>  <file>"), or null when absent.
 */
export function releaseFrom(release, repo, checksumText) {
  const tag = release?.tag_name;
  if (typeof tag !== 'string' || !TAG.test(tag)) throw new Error(`the latest release has a tag that is not vX.Y.Z: ${JSON.stringify(tag)}`);

  const apkName = `ChainTax-${tag}.apk`;
  const apk = (release.assets ?? []).find((asset) => asset?.name === apkName);
  if (!apk) throw new Error(`the latest release ${tag} has no ${apkName}; mark it as a pre-release or add the file`);

  const downloadPrefix = `https://github.com/${repo}/releases/download/${tag}/`;
  if (apk.browser_download_url !== `${downloadPrefix}${apkName}`) {
    throw new Error(`the APK of ${tag} is not served from ${downloadPrefix}`);
  }

  const claimed = String(checksumText ?? '').trim().split(/\s+/)[0]?.toLowerCase() ?? '';
  const out = {
    schema: SCHEMA,
    version: tag.slice(1),
    tag,
    publishedAt: release.published_at ?? null,
    releaseUrl: `https://github.com/${repo}/releases/tag/${tag}`,
    apk: {
      name: apkName,
      url: apk.browser_download_url,
      sizeBytes: Number.isSafeInteger(apk.size) && apk.size > 0 ? apk.size : null,
      sha256: SHA256.test(claimed) ? claimed : null,
    },
  };
  return out;
}

async function getWithRetry(url, { headers = {}, attempts = 3, retryMs = 1500 } = {}) {
  let last;
  for (let attempt = 1; attempt <= attempts; attempt += 1) {
    try {
      const response = await fetch(url, { headers, redirect: 'follow', signal: AbortSignal.timeout(15_000) });
      if (response.status === 404) return null;
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      return response;
    } catch (error) {
      last = error;
      if (attempt < attempts) await new Promise((resolve) => setTimeout(resolve, attempt * retryMs));
    }
  }
  throw new Error(`could not read ${new URL(url).host}${new URL(url).pathname}: ${last.message}`);
}

/** Reads the latest published release. A repository with no release yet gives NO_RELEASE. */
export async function latestRelease(repo, token, { retryMs } = {}) {
  const headers = { Accept: 'application/vnd.github+json', 'X-GitHub-Api-Version': '2022-11-28', 'User-Agent': 'chaintax-site-build' };
  if (token) headers.Authorization = `Bearer ${token}`;

  const response = await getWithRetry(`https://api.github.com/repos/${repo}/releases/latest`, { headers, retryMs });
  if (!response) return NO_RELEASE;
  const release = await response.json();

  const sumAsset = (release.assets ?? []).find((asset) => asset?.name === `ChainTax-${release.tag_name}.apk.sha256`);
  let checksumText = null;
  if (sumAsset?.browser_download_url?.startsWith(`https://github.com/${repo}/releases/download/`)) {
    const sum = await getWithRetry(sumAsset.browser_download_url, { headers: { 'User-Agent': 'chaintax-site-build' }, retryMs });
    checksumText = sum ? await sum.text() : null;
  }
  return releaseFrom(release, repo, checksumText);
}

/** Writes the public page to `out`. `source` and `out` are only different in the tests. */
export async function buildSite({ repo = DEFAULT_REPO, token, source = HERE, out = OUT, retryMs } = {}) {
  if (!/^[\w.-]+\/[\w.-]+$/.test(repo)) throw new Error('CHAINTAX_REPO must be owner/name');

  // A failure here stops the deploy on purpose: Vercel keeps serving the previous version, which is
  // better than publishing a page that suddenly says there is no app.
  const release = await latestRelease(repo, token, { retryMs });

  await rm(out, { recursive: true, force: true });
  await mkdir(out, { recursive: true });
  for (const name of await readdir(source)) {
    if (NOT_PUBLISHED.has(name) || name.startsWith('.')) continue;
    await cp(join(source, name), join(out, name), { recursive: true });
  }
  await writeFile(join(out, 'release.json'), `${JSON.stringify(release, null, 2)}\n`);
  return release;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  buildSite({ repo: (process.env.CHAINTAX_REPO ?? DEFAULT_REPO).trim(), token: process.env.GITHUB_TOKEN })
    .then((release) => {
      console.log(release.version ? `landing page built, offering ${release.tag} (${release.apk.name})` : 'landing page built, no release published yet');
    })
    .catch((error) => {
      console.error(`site build failed: ${error.message}`);
      process.exit(1);
    });
}
