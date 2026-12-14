package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	solana "github.com/solana-foundation/solana-go/v2"
)

const txFileVersion = 1

// preparedTx is a transaction on its way to the chain: built, then signed by
// each of its signers, in any order and on any machine, then submitted. It
// holds public data only; a signature is not a key.
type preparedTx struct {
	Version              int               `json:"version"`
	Network              string            `json:"network"`
	Kind                 string            `json:"kind"`
	Blockhash            string            `json:"blockhash"`
	LastValidBlockHeight uint64            `json:"last_valid_block_height"`
	Transaction          string            `json:"transaction"` // base64, signature slots included
	Signatures           map[string]string `json:"signatures"`  // signer -> signature, base58
	// Summary is for people reading the file. It is never trusted: sign and
	// submit describe the transaction again from its bytes.
	Summary []string `json:"summary"`
}

var errBadTxFile = errors.New("the transaction file is not valid")

// newPreparedTx builds an unsigned transaction paid by payer.
func newPreparedTx(kind string, instructions []solana.Instruction, payer solana.PublicKey, blockhash string, lastValid uint64) (*preparedTx, *solana.Transaction, error) {
	hash, err := solana.HashFromBase58(blockhash)
	if err != nil {
		return nil, nil, errors.New("the node returned an invalid blockhash")
	}
	tx, err := solana.NewTransaction(instructions, hash, solana.TransactionPayer(payer))
	if err != nil {
		return nil, nil, err
	}
	tx.Signatures = make([]solana.Signature, tx.Message.Header.NumRequiredSignatures)
	prepared := &preparedTx{
		Version: txFileVersion, Network: "devnet", Kind: kind,
		Blockhash: blockhash, LastValidBlockHeight: lastValid, Signatures: map[string]string{},
	}
	if prepared.Summary, err = describe(&tx.Message); err != nil {
		return nil, nil, err
	}
	if err := prepared.store(tx); err != nil {
		return nil, nil, err
	}
	return prepared, tx, nil
}

func (p *preparedTx) store(tx *solana.Transaction) error {
	raw, err := tx.MarshalBinary()
	if err != nil {
		return err
	}
	p.Transaction = base64.StdEncoding.EncodeToString(raw)
	return nil
}

// decode returns the transaction with the signatures of the file applied. A
// signature that does not verify against the message makes the file invalid.
func (p *preparedTx) decode() (*solana.Transaction, error) {
	if p.Version != txFileVersion || p.Network != "devnet" {
		return nil, fmt.Errorf("%w: version or network", errBadTxFile)
	}
	raw, err := base64.StdEncoding.DecodeString(p.Transaction)
	if err != nil {
		return nil, fmt.Errorf("%w: encoding", errBadTxFile)
	}
	tx, err := solana.TransactionFromBytes(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: transaction", errBadTxFile)
	}
	signers := requiredSigners(tx)
	if len(tx.Signatures) != len(signers) {
		return nil, fmt.Errorf("%w: signature slots", errBadTxFile)
	}
	message, err := tx.Message.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("%w: message", errBadTxFile)
	}
	for index, signer := range signers {
		text, signed := p.Signatures[signer.String()]
		if !signed {
			continue
		}
		signature, err := solana.SignatureFromBase58(text)
		if err != nil || !signer.Verify(message, signature) {
			return nil, fmt.Errorf("%w: the signature of %s does not verify", errBadTxFile, signer)
		}
		tx.Signatures[index] = signature
	}
	for name := range p.Signatures {
		if !containsSigner(signers, name) {
			return nil, fmt.Errorf("%w: a signature of someone who is not a signer", errBadTxFile)
		}
	}
	return tx, nil
}

func requiredSigners(tx *solana.Transaction) []solana.PublicKey {
	count := int(tx.Message.Header.NumRequiredSignatures)
	if count > len(tx.Message.AccountKeys) {
		count = len(tx.Message.AccountKeys)
	}
	return tx.Message.AccountKeys[:count]
}

func containsSigner(signers []solana.PublicKey, name string) bool {
	for _, signer := range signers {
		if signer.String() == name {
			return true
		}
	}
	return false
}

// missing lists the signers that have not signed.
func (p *preparedTx) missing(tx *solana.Transaction) []string {
	var out []string
	for _, signer := range requiredSigners(tx) {
		if _, signed := p.Signatures[signer.String()]; !signed {
			out = append(out, signer.String())
		}
	}
	return out
}

func readPreparedTx(path string) (*preparedTx, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read the transaction file")
	}
	var prepared preparedTx
	if err := json.Unmarshal(data, &prepared); err != nil {
		return nil, fmt.Errorf("%w: not JSON", errBadTxFile)
	}
	if prepared.Signatures == nil {
		prepared.Signatures = map[string]string{}
	}
	return &prepared, nil
}

func (p *preparedTx) write(path string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
