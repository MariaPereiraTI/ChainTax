/** What the screens that read the whole history say while they wait. */
export function readingText(pagesRead: number, waitSeconds: number | null): string {
  if (waitSeconds !== null) {
    return `ChainTax asked for a pause. Waiting ${waitSeconds} ${waitSeconds === 1 ? 'second' : 'seconds'}, then reading on…`;
  }
  if (pagesRead === 0) {
    return 'Reading the whole history of this wallet…';
  }
  return `Reading the whole history of this wallet… ${pagesRead} ${pagesRead === 1 ? 'page' : 'pages'} so far.`;
}
