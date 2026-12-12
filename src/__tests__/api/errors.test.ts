import { ApiRequestError, userMessageFor } from '@/api/errors';

function refused(code: 'invalid_answer' | 'invalid_request' | 'invalid_ledger') {
  return new ApiRequestError('http', 'refused', { status: 400, code });
}

describe('userMessageFor a request the API refused', () => {
  it.each(['invalid_answer', 'invalid_request', 'invalid_ledger'] as const)(
    'does not blame an answer when %s comes while loading, and never shows server text',
    (code) => {
      const text = userMessageFor(refused(code));

      expect(text).toBe('ChainTax could not use what the app sent. Go back and try again.');
      expect(text).not.toMatch(/refused|answer/);
    },
  );
});
