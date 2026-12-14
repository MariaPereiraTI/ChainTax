package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Circle's Devnet USDC, the one its faucet mints. The project treats it as
// USDC and prices it with the mainnet price of USDC.
const circleUSDCMint = "4zMMC9srt5Ri5X14GAgXhaHii3GnPAEERYPJgZJDncDU"

// devnetGenesis names the Devnet cluster: a cluster is identified by its first
// block, not by the name or the URL of an endpoint.
const devnetGenesis = "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG"

// ErrNotDevnet is returned when the endpoint is not provably Devnet. Every
// command that talks to the network fails closed on it.
var ErrNotDevnet = errors.New("the RPC endpoint is not Devnet")

// rpcClient is a minimal JSON-RPC client. It never prints, returns or logs the
// endpoint URL, which may carry a provider key.
type rpcClient struct {
	url  string
	http *http.Client
}

func newRPCClient(rawURL string) (*rpcClient, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return nil, errors.New("the RPC URL is not a valid URL")
	}
	host := u.Hostname()
	loopback := host == "localhost" || host == "::1" || strings.HasPrefix(host, "127.")
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return nil, errors.New("the RPC URL must be https (http only for loopback)")
	}
	return &rpcClient{url: rawURL, http: &http.Client{Timeout: 30 * time.Second}}, nil
}

// scrub removes the endpoint from an error: an HTTP client error quotes it.
func (c *rpcClient) scrub(err error) error {
	if err == nil {
		return nil
	}
	message := strings.ReplaceAll(err.Error(), c.url, "<rpc>")
	if u, parseErr := url.Parse(c.url); parseErr == nil {
		if query := u.RawQuery; query != "" {
			message = strings.ReplaceAll(message, query, "<redacted>")
		}
		if secret := strings.Trim(u.Path, "/"); secret != "" {
			message = strings.ReplaceAll(message, secret, "<redacted>")
		}
	}
	return errors.New(message)
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("rpc error %d: %s", e.Code, e.Message) }

func (c *rpcClient) call(ctx context.Context, method string, params []any, out any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return c.scrub(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return c.scrub(fmt.Errorf("%s: %w", method, err))
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return c.scrub(fmt.Errorf("%s: %w", method, err))
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: the RPC answered HTTP %d", method, response.StatusCode)
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  *rpcError       `json:"error"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return fmt.Errorf("%s: the RPC answer is not JSON-RPC", method)
	}
	if envelope.Error != nil {
		return fmt.Errorf("%s: %w", method, envelope.Error)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(envelope.Result, out); err != nil {
		return fmt.Errorf("%s: unexpected result shape", method)
	}
	return nil
}

// requireDevnet asks the node for its genesis hash and refuses anything that
// is not Devnet's. It is the first call of every command.
func (c *rpcClient) requireDevnet(ctx context.Context) error {
	var genesis string
	if err := c.call(ctx, "getGenesisHash", []any{}, &genesis); err != nil {
		return fmt.Errorf("%w: it could not be asked (%v)", ErrNotDevnet, err)
	}
	if genesis != devnetGenesis {
		return ErrNotDevnet
	}
	return nil
}

func (c *rpcClient) balance(ctx context.Context, address string) (uint64, error) {
	var result struct {
		Value uint64 `json:"value"`
	}
	err := c.call(ctx, "getBalance", []any{address, map[string]string{"commitment": "confirmed"}}, &result)
	return result.Value, err
}

// tokenBalance is the raw amount of a token account; exists is false when the
// account is not on the chain yet.
func (c *rpcClient) tokenBalance(ctx context.Context, account string) (amount uint64, exists bool, err error) {
	var result struct {
		Value struct {
			Amount string `json:"amount"`
		} `json:"value"`
	}
	err = c.call(ctx, "getTokenAccountBalance", []any{account, map[string]string{"commitment": "confirmed"}}, &result)
	if err != nil {
		if strings.Contains(err.Error(), "could not find account") || strings.Contains(err.Error(), "Invalid param") {
			return 0, false, nil
		}
		return 0, false, err
	}
	if _, scanErr := fmt.Sscanf(result.Value.Amount, "%d", &amount); scanErr != nil {
		return 0, false, errors.New("getTokenAccountBalance: the amount is not a number")
	}
	return amount, true, nil
}

func (c *rpcClient) rentExempt(ctx context.Context, size uint64) (uint64, error) {
	var lamports uint64
	err := c.call(ctx, "getMinimumBalanceForRentExemption", []any{size}, &lamports)
	return lamports, err
}

func (c *rpcClient) latestBlockhash(ctx context.Context) (hash string, lastValid uint64, err error) {
	var result struct {
		Value struct {
			Blockhash            string `json:"blockhash"`
			LastValidBlockHeight uint64 `json:"lastValidBlockHeight"`
		} `json:"value"`
	}
	err = c.call(ctx, "getLatestBlockhash", []any{map[string]string{"commitment": "confirmed"}}, &result)
	return result.Value.Blockhash, result.Value.LastValidBlockHeight, err
}

func (c *rpcClient) blockhashValid(ctx context.Context, hash string) (bool, error) {
	var result struct {
		Value bool `json:"value"`
	}
	err := c.call(ctx, "isBlockhashValid", []any{hash, map[string]string{"commitment": "confirmed"}}, &result)
	return result.Value, err
}

// send submits a signed, serialized transaction. Preflight is on: the node
// simulates it first and refuses one that would fail.
func (c *rpcClient) send(ctx context.Context, encoded string) (string, error) {
	var signature string
	err := c.call(ctx, "sendTransaction", []any{encoded, map[string]any{
		"encoding": "base64", "skipPreflight": false, "preflightCommitment": "confirmed", "maxRetries": 0,
	}}, &signature)
	return signature, err
}

type signatureStatus struct {
	Slot               uint64 `json:"slot"`
	Err                any    `json:"err"`
	ConfirmationStatus string `json:"confirmationStatus"`
}

// status is nil while the network does not know the signature.
func (c *rpcClient) status(ctx context.Context, signature string) (*signatureStatus, error) {
	var result struct {
		Value []*signatureStatus `json:"value"`
	}
	err := c.call(ctx, "getSignatureStatuses", []any{[]string{signature}, map[string]bool{"searchTransactionHistory": true}}, &result)
	if err != nil || len(result.Value) == 0 {
		return nil, err
	}
	return result.Value[0], nil
}

type tokenBalanceEntry struct {
	AccountIndex  int    `json:"accountIndex"`
	Mint          string `json:"mint"`
	Owner         string `json:"owner"`
	UITokenAmount struct {
		Amount string `json:"amount"`
	} `json:"uiTokenAmount"`
}

type transactionReport struct {
	Slot      uint64 `json:"slot"`
	BlockTime *int64 `json:"blockTime"`
	Meta      *struct {
		Err               any                 `json:"err"`
		Fee               uint64              `json:"fee"`
		PreBalances       []uint64            `json:"preBalances"`
		PostBalances      []uint64            `json:"postBalances"`
		PreTokenBalances  []tokenBalanceEntry `json:"preTokenBalances"`
		PostTokenBalances []tokenBalanceEntry `json:"postTokenBalances"`
	} `json:"meta"`
	Transaction struct {
		Message struct {
			AccountKeys []string `json:"accountKeys"`
		} `json:"message"`
	} `json:"transaction"`
}

func (c *rpcClient) transaction(ctx context.Context, signature string) (*transactionReport, error) {
	var report *transactionReport
	err := c.call(ctx, "getTransaction", []any{signature, map[string]any{
		"encoding": "json", "commitment": "confirmed", "maxSupportedTransactionVersion": 0,
	}}, &report)
	return report, err
}
