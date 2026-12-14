const BASE58_ALPHABET = '123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz';
const BASE = 58;
const BYTE_MASK = 0xff;
const BITS_PER_BYTE = 8;

const digitByChar = new Map([...BASE58_ALPHABET].map((char, index) => [char, index]));

/**
 * Decodes a Bitcoin-alphabet base58 string into bytes.
 * Returns null when the input contains a character outside the alphabet.
 */
export function decodeBase58(input: string): Uint8Array | null {
  // Bytes are accumulated little-endian and reversed at the end.
  const bytes: number[] = [];

  for (const char of input) {
    const digit = digitByChar.get(char);
    if (digit === undefined) {
      return null;
    }
    let carry = digit;
    for (let i = 0; i < bytes.length; i++) {
      carry += bytes[i] * BASE;
      bytes[i] = carry & BYTE_MASK;
      carry >>= BITS_PER_BYTE;
    }
    while (carry > 0) {
      bytes.push(carry & BYTE_MASK);
      carry >>= BITS_PER_BYTE;
    }
  }

  // Each leading '1' encodes one leading zero byte.
  for (const char of input) {
    if (char !== BASE58_ALPHABET[0]) {
      break;
    }
    bytes.push(0);
  }

  return Uint8Array.from(bytes.reverse());
}
