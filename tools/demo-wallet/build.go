package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"strings"

	solana "github.com/solana-foundation/solana-go/v2"
)

const (
	usdcDecimals = 6
	mintSize     = 82 // bytes of an SPL token mint account
	// feeMargin covers the network fee of a transaction with several
	// signatures and the rent of the accounts it may open.
	feeMargin = 10_000_000 // 0.01 SOL
	// tokenAccountRent is the rent-exempt minimum of a token account on Devnet.
	tokenAccountRent = 2_039_280
)

var (
	systemProgram = solana.SystemProgramID
	tokenProgram  = solana.TokenProgramID
	ataProgram    = solana.SPLAssociatedTokenAccountProgramID
)

// parseAmount reads a decimal string such as "1.5" into base units with the
// given number of decimals. It never goes through floating point.
func parseAmount(text string, decimals int) (uint64, error) {
	text = strings.TrimSpace(text)
	whole, fraction, _ := strings.Cut(text, ".")
	if whole == "" || strings.ContainsAny(text, "-+eE ") || len(fraction) > decimals {
		return 0, fmt.Errorf("%q is not an amount with at most %d decimals", text, decimals)
	}
	digits := whole + fraction + strings.Repeat("0", decimals-len(fraction))
	value, ok := new(big.Int).SetString(digits, 10)
	if !ok || !value.IsUint64() || value.Sign() <= 0 {
		return 0, fmt.Errorf("%q is not a positive amount", text)
	}
	return value.Uint64(), nil
}

func formatAmount(units uint64, decimals int) string {
	text := fmt.Sprintf("%0*d", decimals+1, units)
	whole, fraction := text[:len(text)-decimals], strings.TrimRight(text[len(text)-decimals:], "0")
	if fraction == "" {
		return whole
	}
	return whole + "." + fraction
}

func associatedToken(wallet, mint solana.PublicKey) solana.PublicKey {
	address, _, err := solana.FindAssociatedTokenAddress(wallet, mint)
	if err != nil {
		panic(err) // only for a point on the curve; never for a wallet and a mint
	}
	return address
}

func u64(value uint64) []byte {
	out := make([]byte, 8)
	binary.LittleEndian.PutUint64(out, value)
	return out
}

func systemTransfer(from, to solana.PublicKey, lamports uint64) solana.Instruction {
	data := binary.LittleEndian.AppendUint32(nil, 2)
	return solana.NewInstruction(systemProgram, solana.AccountMetaSlice{
		solana.Meta(from).WRITE().SIGNER(), solana.Meta(to).WRITE(),
	}, append(data, u64(lamports)...))
}

func systemCreateAccount(from, created solana.PublicKey, lamports, space uint64, owner solana.PublicKey) solana.Instruction {
	data := binary.LittleEndian.AppendUint32(nil, 0)
	data = append(data, u64(lamports)...)
	data = append(data, u64(space)...)
	data = append(data, owner.Bytes()...)
	return solana.NewInstruction(systemProgram, solana.AccountMetaSlice{
		solana.Meta(from).WRITE().SIGNER(), solana.Meta(created).WRITE().SIGNER(),
	}, data)
}

// createTokenAccount opens the associated token account of a wallet, paid by
// payer. It does nothing when the account exists (CreateIdempotent).
func createTokenAccount(payer, wallet, mint solana.PublicKey) solana.Instruction {
	return solana.NewInstruction(ataProgram, solana.AccountMetaSlice{
		solana.Meta(payer).WRITE().SIGNER(),
		solana.Meta(associatedToken(wallet, mint)).WRITE(),
		solana.Meta(wallet),
		solana.Meta(mint),
		solana.Meta(systemProgram),
		solana.Meta(tokenProgram),
	}, []byte{1})
}

func initializeMint(mint, authority solana.PublicKey, decimals uint8) solana.Instruction {
	data := append([]byte{20, decimals}, authority.Bytes()...)
	data = append(data, 0) // no freeze authority
	return solana.NewInstruction(tokenProgram, solana.AccountMetaSlice{solana.Meta(mint).WRITE()}, data)
}

func mintTo(mint, destination, authority solana.PublicKey, amount uint64) solana.Instruction {
	return solana.NewInstruction(tokenProgram, solana.AccountMetaSlice{
		solana.Meta(mint).WRITE(), solana.Meta(destination).WRITE(), solana.Meta(authority).SIGNER(),
	}, append([]byte{7}, u64(amount)...))
}

func transferChecked(source, mint, destination, owner solana.PublicKey, amount uint64, decimals uint8) solana.Instruction {
	data := append([]byte{12}, u64(amount)...)
	return solana.NewInstruction(tokenProgram, solana.AccountMetaSlice{
		solana.Meta(source).WRITE(), solana.Meta(mint), solana.Meta(destination).WRITE(), solana.Meta(owner).SIGNER(),
	}, append(data, decimals))
}

// swapInstructions is an atomic swap between two wallets: a gives lamports to b
// and b gives USDC to a, in one transaction that both sign. Either both
// transfers happen or neither does. a pays the fee and opens a's USDC account.
func swapInstructions(a, b solana.PublicKey, lamports, usdcUnits uint64) []solana.Instruction {
	usdc := solana.MustPublicKeyFromBase58(circleUSDCMint)
	return []solana.Instruction{
		createTokenAccount(a, a, usdc),
		systemTransfer(a, b, lamports),
		transferChecked(associatedToken(b, usdc), usdc, associatedToken(a, usdc), b, usdcUnits, usdcDecimals),
	}
}

// tokenInstructions creates a new token, mints supply to the authority and
// sends amount of it to the recipient. The mint is a fresh keypair that signs
// once and is thrown away.
func tokenInstructions(authority, recipient, mint solana.PublicKey, mintRent uint64, decimals uint8, supply, amount uint64) []solana.Instruction {
	return []solana.Instruction{
		systemCreateAccount(authority, mint, mintRent, mintSize, tokenProgram),
		initializeMint(mint, authority, decimals),
		createTokenAccount(authority, authority, mint),
		createTokenAccount(authority, recipient, mint),
		mintTo(mint, associatedToken(authority, mint), authority, supply),
		transferChecked(associatedToken(authority, mint), mint, associatedToken(recipient, mint), authority, amount, decimals),
	}
}

var errUnexpectedInstruction = errors.New("the transaction holds an instruction this tool does not build")

// describe turns a compiled message back into plain lines, from its bytes. It
// is what the signer reads, so it never trusts a summary that travels with the
// message, and it refuses any instruction the tool does not build.
func describe(message *solana.Message) ([]string, error) {
	keys := message.AccountKeys
	key := func(index uint16) (solana.PublicKey, error) {
		if int(index) >= len(keys) {
			return solana.PublicKey{}, errUnexpectedInstruction
		}
		return keys[index], nil
	}
	var lines []string
	for _, instruction := range message.Instructions {
		program, err := key(instruction.ProgramIDIndex)
		if err != nil {
			return nil, err
		}
		accounts := make([]solana.PublicKey, len(instruction.Accounts))
		for i, index := range instruction.Accounts {
			if accounts[i], err = key(index); err != nil {
				return nil, err
			}
		}
		data := []byte(instruction.Data)
		line, err := describeOne(program, accounts, data)
		if err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	return lines, nil
}

func describeOne(program solana.PublicKey, accounts []solana.PublicKey, data []byte) (string, error) {
	switch {
	case program.Equals(systemProgram):
		if len(data) == 12 && binary.LittleEndian.Uint32(data) == 2 && len(accounts) == 2 {
			return fmt.Sprintf("send %s SOL from %s to %s", formatAmount(binary.LittleEndian.Uint64(data[4:]), 9), accounts[0], accounts[1]), nil
		}
		if len(data) == 52 && binary.LittleEndian.Uint32(data) == 0 && len(accounts) == 2 {
			return fmt.Sprintf("create account %s (%d bytes, rent %s SOL) paid by %s",
				accounts[1], binary.LittleEndian.Uint64(data[12:]), formatAmount(binary.LittleEndian.Uint64(data[4:]), 9), accounts[0]), nil
		}
	case program.Equals(ataProgram):
		if len(data) == 1 && data[0] == 1 && len(accounts) == 6 {
			return fmt.Sprintf("open the token account of %s for mint %s (paid by %s, only if missing)", accounts[2], accounts[3], accounts[0]), nil
		}
	case program.Equals(tokenProgram):
		switch {
		case len(data) == 35 && data[0] == 20 && data[34] == 0 && len(accounts) == 1:
			// InitializeMint2 without a freeze authority: opcode, decimals, authority(32), option byte.
			return fmt.Sprintf("initialize token %s with %d decimals, mint authority %s", accounts[0], data[1], solana.PublicKeyFromBytes(data[2:34])), nil
		case len(data) == 9 && data[0] == 7 && len(accounts) == 3:
			return fmt.Sprintf("mint %d base units of token %s to %s (authority %s)", binary.LittleEndian.Uint64(data[1:]), accounts[0], accounts[1], accounts[2]), nil
		case len(data) == 10 && data[0] == 12 && len(accounts) == 4:
			return fmt.Sprintf("transfer %s of token %s from %s to %s (owner %s)",
				formatAmount(binary.LittleEndian.Uint64(data[1:9]), int(data[9])), accounts[1], accounts[0], accounts[2], accounts[3]), nil
		}
	}
	return "", errUnexpectedInstruction
}
