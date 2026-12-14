import { decodeBase58 } from './base58';

const PUBLIC_KEY_BYTE_LENGTH = 32;

export type AddressValidationError = 'empty' | 'invalid_characters' | 'wrong_length';

export type AddressValidationResult =
  | { valid: true; address: string }
  | { valid: false; error: AddressValidationError };

/** Checks that the input is a base58 Solana public key (32 bytes). Surrounding whitespace is ignored. */
export function validateSolanaAddress(input: string): AddressValidationResult {
  const address = input.trim();
  if (address.length === 0) {
    return { valid: false, error: 'empty' };
  }

  const bytes = decodeBase58(address);
  if (bytes === null) {
    return { valid: false, error: 'invalid_characters' };
  }
  if (bytes.length !== PUBLIC_KEY_BYTE_LENGTH) {
    return { valid: false, error: 'wrong_length' };
  }
  return { valid: true, address };
}
