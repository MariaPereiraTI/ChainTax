import { ApiRequestError } from '@/api/errors';

/** Longest the app waits for the API's request limit to clear before it gives up and says so. */
export const MAX_RATE_LIMIT_WAIT_SECONDS = 60;

/** How many times one call is asked again after the API said "too many requests". */
export const MAX_RATE_LIMIT_RETRIES = 3;

/** A little more than the API asked for, so the retry does not land a moment too early. */
const RATE_LIMIT_MARGIN_MS = 250;

/** Seconds to wait when the error is a "too many requests" with a wait the app is willing to sit out. */
function rateLimitWait(error: unknown): number | null {
  if (!(error instanceof ApiRequestError) || error.kind !== 'http' || error.code !== 'rate_limited') {
    return null;
  }
  const seconds = error.retryAfterSeconds;
  return seconds !== undefined && seconds > 0 && seconds <= MAX_RATE_LIMIT_WAIT_SECONDS ? seconds : null;
}

function sleep(milliseconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(done, milliseconds);
    function done() {
      clearTimeout(timer);
      signal.removeEventListener('abort', done);
      resolve();
    }
    signal.addEventListener('abort', done);
  });
}

/**
 * Runs one API call and, when the API answers "too many requests, try again in N seconds", waits
 * and asks again instead of failing a whole read for want of a few seconds. Any other error, or
 * a wait that is too long, goes to the caller.
 */
export async function withRateLimitPatience<T>(
  call: () => Promise<T>,
  signal: AbortSignal,
  onWait?: (seconds: number | null) => void,
): Promise<T> {
  for (let attempt = 0; ; attempt += 1) {
    try {
      return await call();
    } catch (error) {
      const wait = rateLimitWait(error);
      if (wait === null || attempt >= MAX_RATE_LIMIT_RETRIES || signal.aborted) {
        throw error;
      }
      onWait?.(wait);
      await sleep(wait * 1000 + RATE_LIMIT_MARGIN_MS, signal);
      onWait?.(null);
      if (signal.aborted) {
        throw error;
      }
    }
  }
}
