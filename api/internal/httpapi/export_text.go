package httpapi

import (
	"fmt"

	"chaintax/api/internal/costing"
	"chaintax/api/internal/questions"
)

// packageReadme is the first thing the receiver of a package reads. It says
// what is inside and how to check it without the app or the API.
const packageReadme = `# ChainTax package

A record of one wallet's history in USD, with the evidence behind each number.
It states facts. It does not apply any country's tax rules and it is not tax
advice. See methodology.md for how the numbers are made.

## Files

- manifest.json: the wallet, the network, the method, the result, and the
  SHA-256 of every other file. If evidence_complete is false, raw_missing lists
  the responses the API no longer had.
- events.csv: one row per event of every transaction, with its USD price range
  and the SHA-256 of the response that price came from.
- results.csv: one row per sale, with proceeds, cost and gain as ranges.
- questions.csv: every question about an asset that arrived without a matching
  sale, with the answer the owner gave, if any.
- costing.json: the full result the CSV files were made from.
- ledger.jsonl: the owner's answers, one sealed record per line, each linked to
  the one before.
- pages/: the wallet pages exactly as the API served them.
- raw/: the responses the pages cite, named by the SHA-256 of their bytes.

## Check it

From the ChainTax repository, in api/, with no network and no key:

    go run ./cmd/replay -raw <this folder>/raw <this folder>/pages/*.json
    go run ./cmd/verify-ledger <this folder>/ledger.jsonl

Both exit 0 when everything checks, 1 when something does not match, and 2 when
it could not be checked (for example, a response is missing from raw/). Compare
each file's SHA-256 with manifest.json to see that nothing was edited after the
package was made.
`

// methodology is what the numbers mean, in plain words and without invented
// claims: every line here is true of the code that built the package.
func methodology(method costing.Method) string {
	var cost string
	switch method {
	case costing.AverageCost:
		cost = "average_cost: every unit of an asset is priced at the weighted average cost of what the wallet holds."
	default:
		cost = "fifo: a sale consumes the oldest lots first."
	}
	return fmt.Sprintf(`# Methodology

- Events come from what changed in the owner's balances in each transaction,
  not from decoding each program. A failed transaction moves nothing and only
  charges its fee, and a transaction that only names the wallet is left out.
- Every price is a range in USD, not a point. It comes from the hourly candle of
  the price source (CoinGecko) that holds the time of the event. Each price
  carries the request that was made and the SHA-256 of the response; the
  response itself is in raw/. Without a price the event says why (price_reason)
  and is never given a made-up one.
- On devnet nothing is traded, so a price is the market price of the same asset
  and valuation_network says so.
- Cost basis method: %s
- An asset that arrived with no matching sale is ambiguous: it may have been
  paid for or earned (%s), or cost nothing (%s). The owner's answer decides its
  cost. With no answer, or with %q, the result stays a range.
- Fees are not part of the costs here.
- A sale with no gain says why in results.csv: insufficient_lots (it sold more
  than the lots acquired), lot_unpriced (a lot it used has no price) or
  sale_unpriced (the sale itself has no price).
- A total is complete only when every sale in it has a gain.
`, cost, questions.MarketValue, questions.NoCost, questions.DontKnow)
}
