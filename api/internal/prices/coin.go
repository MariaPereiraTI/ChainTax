package prices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"chaintax/api/internal/events"
	"chaintax/api/internal/solana"
)

const (
	nativeCoinID = "solana"
	// tokenLookupPath is used only to learn a token's coin id. Its prices come
	// from a single pool, which anyone can create and move, so they are never
	// used.
	tokenLookupPath = "/onchain/networks/solana/tokens/"
)

// knownCoins are the mainnet mints that need no lookup. Wrapped SOL is SOL in a
// token account.
var knownCoins = map[string]string{
	events.WrappedSOLMint: nativeCoinID,
	events.USDCMint:       "usd-coin",
	events.USDTMint:       "tether",
}

// devnetCoins are the mints of devnet that stand for a coin CoinGecko lists on
// mainnet. Devnet has no market: its prices are the mainnet prices of the same
// asset, and a claim says so (Valuation). Every other mint of devnet is
// unsupported, and is never asked about.
var devnetCoins = map[string]string{
	events.WrappedSOLMint: nativeCoinID,
	events.DevnetUSDCMint: "usd-coin",
}

// coinsOf is the table of mints that need no lookup on a network. An empty
// network is mainnet.
func coinsOf(network string) map[string]string {
	if network == solana.NetworkDevnet {
		return devnetCoins
	}
	return knownCoins
}

var (
	// mintPattern is a base58 public key.
	mintPattern = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)
	// coinIDPattern and isCoinID keep an id from a response from reaching
	// another path. Real ids may start with a hyphen.
	coinIDPattern = regexp.MustCompile(`^[a-z0-9._-]+$`)
)

// coinID resolves an asset to its CoinGecko coin id; a nil mint is native SOL.
// A token CoinGecko does not list is unsupported.
func (s *Service) coinID(ctx context.Context, mint *string) (string, Reason) {
	if mint == nil {
		return nativeCoinID, ""
	}
	if id, ok := coinsOf(s.network)[*mint]; ok {
		return id, ""
	}
	if s.network == solana.NetworkDevnet {
		return "", ReasonUnsupportedAsset
	}
	if !mintPattern.MatchString(*mint) {
		return "", ReasonUnsupportedAsset
	}
	if s.client.apiKey.IsZero() {
		return "", ReasonSourceUnavailable
	}
	id, reason := s.coins.get(ctx, *mint, func(ctx context.Context) (string, Reason) {
		return s.lookup(ctx, *mint)
	})
	if reason == "" && id == "" {
		return "", ReasonUnsupportedAsset
	}
	return id, reason
}

// lookup asks CoinGecko which coin a mint is. An empty id with no reason means
// the token is not listed, which is an answer worth caching.
func (s *Service) lookup(ctx context.Context, mint string) (string, Reason) {
	raw, err := s.client.get(ctx, tokenLookupPath+mint, nil)
	var status statusError
	if errors.As(err, &status) && status.code == http.StatusNotFound {
		return "", ""
	}
	if err == nil {
		_, err = s.keep(ctx, raw)
	}
	var id string
	if err == nil {
		id, err = parseCoinID(raw)
	}
	if err != nil {
		s.logger.Warn("token lookup failed", "mint", mint, "error", err)
		return "", ReasonSourceUnavailable
	}
	return id, ""
}

// isCoinID reports whether id is safe as one path segment.
func isCoinID(id string) bool {
	return coinIDPattern.MatchString(id) && id != "." && id != ".."
}

// parseCoinID reads the coin id of a token response; null means not listed.
func parseCoinID(raw []byte) (string, error) {
	var response struct {
		Data *struct {
			Attributes *struct {
				CoinID *string `json:"coingecko_coin_id"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return "", fmt.Errorf("decode token: %w", err)
	}
	if response.Data == nil || response.Data.Attributes == nil {
		return "", errors.New("token response has no attributes")
	}
	id := response.Data.Attributes.CoinID
	if id == nil {
		return "", nil
	}
	if !isCoinID(*id) {
		return "", errors.New("token response has a malformed coin id")
	}
	return *id, nil
}
