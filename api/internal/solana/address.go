// Package solana reads Solana wallets through a JSON-RPC node.
package solana

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// AddressSize is the length in bytes of a Solana address.
const AddressSize = 32

// SignatureSize is the length in bytes of a Solana transaction signature.
const SignatureSize = 64

// MaxAddressLength bounds the base58 input before decoding.
const MaxAddressLength = 64

// MaxSignatureLength bounds the base58 input before decoding.
const MaxSignatureLength = 128

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// ErrInvalidAddress reports a malformed or wrong-length address.
var ErrInvalidAddress = errors.New("invalid address")

// ErrInvalidSignature reports a malformed or wrong-length signature.
var ErrInvalidSignature = errors.New("invalid signature")

// Address is a 32-byte Solana public key.
type Address [AddressSize]byte

// ParseAddress decodes a base58 address that must be exactly 32 bytes.
func ParseAddress(s string) (Address, error) {
	var addr Address
	if s == "" {
		return addr, fmt.Errorf("%w: empty", ErrInvalidAddress)
	}
	if len(s) > MaxAddressLength {
		return addr, fmt.Errorf("%w: too long", ErrInvalidAddress)
	}
	decoded, err := decodeBase58(s)
	if err != nil {
		return addr, fmt.Errorf("%w: %w", ErrInvalidAddress, err)
	}
	if len(decoded) != AddressSize {
		return addr, fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidAddress, len(decoded), AddressSize)
	}
	copy(addr[:], decoded)
	return addr, nil
}

// ParseSignature validates a base58 transaction signature and returns it as
// given. Signatures are 64 bytes, which is what `before` accepts.
func ParseSignature(s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("%w: empty", ErrInvalidSignature)
	}
	if len(s) > MaxSignatureLength {
		return "", fmt.Errorf("%w: too long", ErrInvalidSignature)
	}
	decoded, err := decodeBase58(s)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidSignature, err)
	}
	if len(decoded) != SignatureSize {
		return "", fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidSignature, len(decoded), SignatureSize)
	}
	return s, nil
}

// String returns the base58 representation of the address.
func (a Address) String() string {
	leadingZeros := 0
	for leadingZeros < len(a) && a[leadingZeros] == 0 {
		leadingZeros++
	}

	value := new(big.Int).SetBytes(a[leadingZeros:])
	base := big.NewInt(58)
	remainder := new(big.Int)
	encoded := make([]byte, 0, MaxAddressLength)
	for value.Sign() > 0 {
		value.QuoRem(value, base, remainder)
		encoded = append(encoded, base58Alphabet[remainder.Int64()])
	}
	for i := 0; i < leadingZeros; i++ {
		encoded = append(encoded, '1')
	}
	reverse(encoded)
	return string(encoded)
}

func decodeBase58(s string) ([]byte, error) {
	leadingZeros := 0
	for leadingZeros < len(s) && s[leadingZeros] == '1' {
		leadingZeros++
	}

	value := new(big.Int)
	base := big.NewInt(58)
	digit := new(big.Int)
	for i := 0; i < len(s); i++ {
		index := strings.IndexByte(base58Alphabet, s[i])
		if index < 0 {
			return nil, fmt.Errorf("invalid base58 character %q", s[i])
		}
		value.Mul(value, base)
		value.Add(value, digit.SetInt64(int64(index)))
	}

	body := value.Bytes()
	decoded := make([]byte, leadingZeros+len(body))
	copy(decoded[leadingZeros:], body)
	return decoded, nil
}

func reverse(b []byte) {
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
}
