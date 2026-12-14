# ChainTax API v1 — contract

This document is the agreement between the mobile app and the ChainTax API (`api/`, Go). The API returns exactly what is described here, and the app relies on nothing else. The TypeScript types for the app are in [`src/api/types.ts`](../src/api/types.ts) and must stay in sync with this file.

Status: **draft for the December 14 delivery** (issue #003). Implemented: `GET /v1/health` and `GET /v1/wallets/{address}/events` with CoinGecko price claims. The app still shows placeholder screens.

## General rules

| Rule | Detail |
|---|---|
| Base URL | Configured in the app as `EXPO_PUBLIC_CHAINTAX_API_URL` (for example `https://api.example.com`). Every path starts with `/v1`. |
| Format | JSON, UTF-8, `Content-Type: application/json`. |
| Network | Solana **devnet** in the demo (`CHAINTAX_SOLANA_NETWORK=devnet`, see [Networks](#networks-devnet-by-default-mainnet-on-purpose)); the API can also read **mainnet-beta**, only on purpose. Every page says which in `network`. |
| Times | RFC 3339 in UTC with a `Z` suffix and second precision, for example `2026-11-03T14:22:05Z`. The app converts to local time for display. |
| Decimals | Every amount, price and USD value is a **string** matching `^-?[0-9]+(\.[0-9]+)?$`: no exponent, no thousands separator, never a JSON number. The API never uses floating point for these values. |
| Unknown fields | The app ignores fields it does not know. New optional fields can be added to v1; removing or changing a field requires `/v2`. |
| Privacy | The wallet address travels in the URL path. The API never writes the full address to its logs. |
| Read-only | No endpoint signs, sends or asks for anything that can move funds. |

## `GET /v1/health`

Already implemented. `GET /healthz` is the same route, and both also answer `HEAD`, which uptime monitors use.

```json
{ "status": "ok", "network": "devnet" }
```

`network` is the one the server reads (`devnet` or `mainnet-beta`), so a client can check it before it asks for anything.

## `GET /v1/wallets/{address}/events`

Returns the wallet's transactions, newest first, one page at a time, each with the events derived from the owner's net balance change and a USD price claim for every event.

### Request

| Parameter | Where | Required | Description |
|---|---|---|---|
| `address` | path | yes | Solana address, base58, decoding to 32 bytes. |
| `cursor` | query | no | Opaque value from the previous page's `next_cursor`. Omit for the first page. |
| `limit` | query | no | Transactions per page, from 1 to **20**. Default 20. The cap exists because the public RPC rate-limits calls and the host cuts a response at 30 seconds. |

### Response `200`

```json
{
  "address": "7xKXtg2CW87d97TXJSDpbD5jBkheTqA83TZRuJosgAsU",
  "network": "mainnet-beta",
  "transactions": [
    {
      "signature": "5Kx3...",
      "slot": 287654321,
      "block_time": "2026-11-03T14:22:05Z",
      "succeeded": true,
      "kind": "swap",
      "events": [
        {
          "id": "5Kx3...:0",
          "direction": "out",
          "asset": { "kind": "native", "mint": null, "symbol": "SOL", "decimals": 9 },
          "amount": "1.500000000",
          "in_totals": true,
          "price": {
            "proof_level": "reference",
            "point_usd": "142.10",
            "lo_usd": "141.80",
            "hi_usd": "142.90",
            "value_usd": { "point": "213.150000", "lo": "212.700000", "hi": "214.350000" },
            "reason": null,
            "source": {
              "provider": "coingecko",
              "endpoint": "/coins/solana/ohlc/range",
              "params": { "vs_currency": "usd", "interval": "hourly", "precision": "full", "from": "1793714400", "to": "1793718000" }
            },
            "candle": { "open_time": "2026-11-03T14:00:00Z", "close_time": "2026-11-03T15:00:00Z" },
            "distance_seconds": 1325,
            "granularity": "1h",
            "queried_at": "2026-12-10T18:04:11Z",
            "raw_hash": "9f2c...e1"
          }
        },
        {
          "id": "5Kx3...:1",
          "direction": "in",
          "asset": { "kind": "token", "mint": "DezXAZ8z7PnrnRJjz3wXBoRgixCa6xjnB7YaB1pPB263", "symbol": null, "decimals": 5 },
          "amount": "9000000.00000",
          "in_totals": true,
          "price": {
            "proof_level": "no_price",
            "point_usd": null,
            "lo_usd": null,
            "hi_usd": null,
            "value_usd": null,
            "reason": "unsupported_asset",
            "source": null,
            "candle": null,
            "distance_seconds": null,
            "granularity": null,
            "queried_at": null,
            "raw_hash": null
          }
        }
      ],
      "fee": {
        "paid_by_owner": true,
        "amount": "0.000005000",
        "price": { "proof_level": "reference", "...": "same shape as above" }
      },
      "raw_hash": "c41a...07"
    }
  ],
  "page": {
    "from": "2026-11-03T14:22:05Z",
    "to": "2026-12-09T20:01:44Z",
    "history_complete": false,
    "unavailable_count": 0,
    "failed_decode_count": 0,
    "skipped_token_accounts": 0
  },
  "next_cursor": "4Hq9..."
}
```

Values above are illustrative.

### Transaction

A page lists a transaction only when the wallet took part in it: it signed, paid the fee, or had a SOL or token balance change (its token accounts included). A transaction that only *names* the wallet, for example as a read-only account, moves nothing for it and is left out, including when it failed. Incomplete balance data never hides a transaction: it stays, as `unclassified`.

| Field | Type | Description |
|---|---|---|
| `signature` | string | Transaction signature. Unique key of the transaction. |
| `slot` | integer | Slot of the block. |
| `block_time` | time or `null` | Block time. `null` when the RPC does not return it; then every price in the transaction is `no_price` with reason `missing_block_time`. |
| `succeeded` | boolean | `false` for a failed transaction. A failed transaction still charges its fee, so it appears with `kind: "fee"` and no events. |
| `kind` | `swap` \| `payment` \| `receipt` \| `fee` \| `unclassified` | Classification of the owner's net flow (see below). |
| `events` | Event[] | The owner's net movements, excluding the network fee. Empty for a failed transaction. A `fee` transaction may still list events that stay out of the totals (account rent, SOL wrap). |
| `fee` | Fee or `null` | The network fee in SOL. `null` when the owner did not pay it. |
| `raw_hash` | string | SHA-256 (lowercase hex) of the `result` field of the raw `getTransaction` response the events were derived from. |

**Classification for the delivery.** Any other shape is `unclassified`.

| `kind` | Owner's net flow, fee excluded |
|---|---|
| `swap` | One asset out and one different asset in |
| `payment` | One asset out, nothing in |
| `receipt` | One asset in, nothing out |
| `fee` | Nothing economic in or out except the network fee (account rent and SOL wraps do not count) |
| `unclassified` | Anything else (several assets, liquidity, staking...) |

**Special cases.** Before classifying, the API takes out of the owner's flow
what is not an economic event. Those events are listed with `in_totals: false`
and an `excluded_reason`, and the rest is classified with the table above.

| `excluded_reason` | When | Effect |
|---|---|---|
| `account_rent` | The owner opened a token account (SOL out) or closed one (SOL back). Only taken out when the owner's SOL flow covers it; rent paid by someone else is not the owner's. | Opening your account to receive a token is a `receipt`, not a swap of SOL for that token; closing an empty account is a `fee`, not a SOL receipt. |
| `sol_wrap` | SOL out and the same amount of wrapped SOL in, or the reverse, after rent. | Wrapping or unwrapping is the same SOL changing form: `fee`, never a trade. A partial match is not split. |
| `liquidity` | Several assets one way and one unknown token the other. | The shape of a pool deposit or withdrawal; `unclassified` until the user confirms it. |
| `unclassified` | Every event of an `unclassified` transaction with no other reason. | Out of the totals. |

A swap through several hops shows only the first and the last asset: the
owner's intermediate balances net to zero. A failed transaction is `fee`
with no events.

**Conservation.** For every asset, the sum of the owner's events plus the fee equals the owner's balance change in the transaction. The API tests this property.

### Event

| Field | Type | Description |
|---|---|---|
| `id` | string | `"{signature}:{index}"`. Stable across calls. |
| `direction` | `in` \| `out` | Direction from the owner's point of view. |
| `asset` | Asset | See below. |
| `amount` | decimal string | **Positive** quantity, with exactly `asset.decimals` fraction digits. The sign is in `direction`. |
| `in_totals` | boolean | `false` when the transaction is `unclassified` or the event is one of the special cases above. An event with `in_totals: false`, or with `proof_level: "no_price"`, never enters a USD total. The app does not recompute this rule. |
| `excluded_reason` | string or `null` | Why the event is out of the totals: `account_rent`, `sol_wrap`, `liquidity` or `unclassified`. `null` exactly when `in_totals` is `true`. |
| `price` | PriceClaim | Always present. Missing price is `proof_level: "no_price"`, never an error. |

### Asset

| Field | Type | Description |
|---|---|---|
| `kind` | `native` \| `token` | `native` is SOL itself. Wrapped SOL is a `token` with its mint. |
| `mint` | string or `null` | Token mint address. `null` for native SOL. |
| `symbol` | string or `null` | Known only for supported assets (SOL, USDC, USDT in the delivery). The app shows a shortened mint when `null`. |
| `decimals` | integer | Token decimals (9 for SOL). |

### Fee

| Field | Type | Description |
|---|---|---|
| `paid_by_owner` | boolean | Always `true` when the object is present. |
| `amount` | decimal string | Fee in SOL, 9 fraction digits. |
| `price` | PriceClaim | Price of SOL at the transaction time. |

### PriceClaim

| Field | Type | Description |
|---|---|---|
| `proof_level` | `reference` \| `no_price` | `proven` is reserved for the Circuit Breaker integration and never appears in v1. |
| `point_usd` | decimal string or `null` | Unit price: the open or the close of the hourly candle, whichever is nearer to `block_time`. |
| `lo_usd`, `hi_usd` | decimal string or `null` | Unit price range: the low and the high of that hourly candle. |
| `value_usd` | object or `null` | `amount × price`: `point` rounded half-to-even, `lo` rounded down and `hi` rounded up, all to 6 fraction digits. Rounding outward keeps the real value inside the range. |
| `reason` | string or `null` | Set only for `no_price`. See the reasons below. |
| `source` | object or `null` | `provider`, `endpoint` and `params` of the call that produced the price. Never contains the API key. |
| `candle` | object or `null` | `open_time` and `close_time` of the candle used. |
| `distance_seconds` | integer or `null` | Seconds between `block_time` and the time of `point_usd`. |
| `granularity` | string or `null` | `"1h"` in v1. |
| `queried_at` | time or `null` | When the API called CoinGecko. It is the only field that changes between two identical calls. |
| `raw_hash` | string or `null` | SHA-256 (lowercase hex) of the raw CoinGecko response body. |
| `basis` | `"pools"`, only when present | Present **only** when the price comes from liquidity pools (see below). Absent on every other claim, so a claim without it is exactly the v1 claim. |
| `pools` | array, only when present | Present with `basis`. Every pool the price looked at; see **Prices from pools**. |
| `valuation_network` | `"mainnet-beta"`, only when present | Present **only** on a price of a `devnet` page: devnet has no market, so the price is the one observed on that network for the same asset. Absent on every mainnet claim. |
| `valuation_mint` | string, only when present | Present with `valuation_network` when the price is of another mint than the asset's: the USDC of devnet is valued as the USDC of mainnet. Absent for SOL, whose wrapped form has the same mint on both. |

**`no_price` reasons.** The app shows a readable text for each code.

| `reason` | Meaning | Changes later? |
|---|---|---|
| `unsupported_asset` | CoinGecko does not list the token, so it has no aggregated price. | No (until support is added) |
| `candle_not_closed` | The candle of the trade hour is not available yet: the hour is still open, or it closed minutes ago and CoinGecko has not published it. | Yes, a few minutes after the hour closes |
| `missing_block_time` | The RPC returned no block time. | No |
| `no_data` | CoinGecko returned no candle for that hour. | No |
| `source_unavailable` | CoinGecko failed, its quota ran out, the API has no key, or the page's 8 second pricing budget ended. | Yes, retry later |

**Which assets are priced.** SOL, wrapped SOL, USDC, USDT and every token CoinGecko lists, found by its mint. The price is always the aggregated hourly candle of `/coins/{id}/ohlc/range`, asked with `precision=full`. A price from a single liquidity pool is never used: anyone can create a pool and move its price, and an unsolicited token would then put a made-up value into the USD totals.

## Networks: devnet by default, mainnet on purpose

The project is built, tested and shown on **devnet** (test money). The API reads one network, chosen at start-up and never per request. The whole choice is configuration, with no code change:

| | Devnet (default) | Mainnet-beta |
|---|---|---|
| `CHAINTAX_SOLANA_NETWORK` | `devnet`, or unset | `mainnet-beta` |
| Second confirmation | none | `CHAINTAX_ALLOW_MAINNET=true` (without it the API refuses to start) |
| RPC endpoint | `CHAINTAX_SOLANA_DEVNET_RPC_URL` or `SOLANA_DEVNET_RPC_URL` | `CHAINTAX_SOLANA_RPC_URL` or `SOLANA_RPC_URL` |
| App (`EXPO_PUBLIC_CHAINTAX_NETWORK`) | `devnet`, or unset | `mainnet-beta` |
| Prices | mainnet prices of the same asset, only for SOL, wrapped SOL and devnet USDC | the asset's own price |

- **One network, one set of variables.** Devnet never reads the mainnet endpoint variables and mainnet never reads the devnet ones, so a mainnet key left in the environment is not used for devnet. The log names the other network's variables that are set and ignored, never their values.
- **The endpoint is measured.** At start-up the API asks the node for its genesis hash and refuses to start if it is not the one of the network it was told to read, or if the node cannot be asked. A mainnet URL set as devnet, or the other way round, never serves a page with the wrong label. `verify-bundle -online` does the same for the anchor endpoint, which must be devnet.
- **Nothing is guessed.** An unknown name in `CHAINTAX_SOLANA_NETWORK` stops the start (`devnet` and `mainnet-beta`, exactly). Inside the code the server and the price service refuse a configuration with no network: only `solana.ConfigFromEnv` applies the default.
- **The network is always said.** `network` is on `GET /v1/health` and on every page. The app is set for one network and refuses a page of another (`wrong_network`). `POST /v1/costing` refuses pages of another network than the server's.
- **Read only.** The API never signs or sends a transaction on either network.
- **Prices on devnet are mainnet prices.** Nothing is traded on devnet, so the API prices only the assets that stand for a mainnet one: native SOL, wrapped SOL, and the USDC Circle's faucet mints on devnet (`4zMMC9srt5Ri5X14GAgXhaHii3GnPAEERYPJgZJDncDU`, valued as mainnet USDC). Each such claim carries `valuation_network: "mainnet-beta"`, and the USDC one also `valuation_mint`. Every other devnet token is `no_price` with `unsupported_asset`, and CoinGecko is never asked about its mint. Pool prices are off on devnet.
- **A devnet page is not a tax record.** The amounts are test money. The point of devnet is to exercise the whole product, including the questions a token without a price raises, without spending anything.
- `replay` reads the network from the page and rebuilds its prices accordingly.

**Prices from pools (optional, off by default).** When the API runs with `CHAINTAX_POOL_PRICES=1`, a token CoinGecko does not list can be priced from its liquidity pools, instead of being `unsupported_asset`. The rules are fixed and never use one pool on its word:

- A pool is **consulted** only if it already existed when the hour opened and its reserve is at least US$ 5,000. The four deepest are asked for the candle of the trade hour (`/onchain/networks/solana/pools/{address}/ohlcv/hour`).
- A pool is **dropped** if it traded less than US$ 100 in that hour, or if its point is farther from the median of the pools than 25% of that median.
- The price needs **at least two pools** that remain. With fewer, the claim is `no_price` with `unsupported_asset`. A failure of the source is `source_unavailable` and never a price from the pools that happened to answer.
- `point_usd` is the median of the points of the pools that count, and the range is their lowest low and highest high. The trade happened inside the hour, so that range covers it.
- `source` and `raw_hash` point at the pool list the pools were chosen from. `basis` is `"pools"`.

`pools` lists every pool consulted, deepest first. Each entry has `address`, `reserve_usd` (the reserve when the list was read, not at the trade hour), `volume_usd`, `point_usd`, `lo_usd`, `hi_usd` (all `null` for a pool that made no candle in the hour), `used`, `dropped` (`null` when it counted; otherwise `no_candle`, `low_volume`, `far_from_median` or `not_enough_pools`), and its own `source`, `queried_at` and `raw_hash`.

This is weaker evidence than the aggregated candle: people who spread a token can create several pools that agree. The claim says so by carrying `basis` and the pools, and the thresholds still need calibration. The proof level stays `reference`.

A price is **never** invented, never taken from the current price, and USDC or USDT are never assumed to be worth exactly US$ 1.00. Prices keep at most 24 fraction digits; a longer one is rounded, outward for the range.

### Page

| Field | Type | Description |
|---|---|---|
| `page.from`, `page.to` | time or `null` | Oldest and newest `block_time` in this page. `null` when the page is empty. |
| `page.history_complete` | boolean | `true` when there is no older transaction to read and every token account of the wallet was read. |
| `page.unavailable_count` | integer | Transactions in this page whose raw body the RPC did not return (`result: null`). They are not priced and not counted. |
| `page.failed_decode_count` | integer | Transactions in this page whose raw body could not be decoded. They are not priced and not counted. |
| `page.skipped_token_accounts` | integer | Token accounts of the wallet whose history was not read, because one query reads at most 16. Above zero, `history_complete` is `false` even on the last page. |
| `next_cursor` | string or `null` | Pass it as `cursor` to get older transactions. `null` on the last page. |

A page can hold fewer than `limit` transactions: when the RPC times out or fails partway through, the API returns what it read, with `history_complete: false` and a `next_cursor` that continues from there. It answers `502` only when nothing could be read.

An address with no history returns `200` with an empty `transactions` list, `history_complete: true` and `next_cursor: null`.

**Which history is read.** A token receipt into an existing token account does not name the wallet, so the page merges the wallet's own signatures with those of its open token accounts (Token and Token-2022), newest slot first. A transaction found in several of them appears once. The token accounts are found on the first page and kept in the cursor, which is why it can be long (a few KB).

**Known limitation.** A token account that was already closed is not returned by the RPC, so a transaction that touched only that account is missing. Measurements are in [`spike-rpc.md`](spike-rpc.md).

**Determinism.** Two calls for the same page, with every candle already closed, return identical bodies except for `queried_at`.

## `POST /v1/answers`

Seals the user's answer to a question as a ledger record (#017). The ledger lives on the device (decision #002): the API returns the record and keeps nothing. The app stores it and sends the `record_hash` as the next `prev_hash`.

Request body, at most 4 KiB, unknown fields refused:

```json
{ "prev_hash": "<record_hash of the device's last record, or 64 zeros>", "event_id": "<signature>:0", "value": "market_value" }
```

| `value` | Meaning |
|---|---|
| `market_value` | The owner paid for the asset or earned it: its cost is the market price when it arrived. |
| `no_cost` | An airdrop or a gift: it cost nothing. |
| `dont_know` | Recorded, and the question stays open with both hypotheses. |

Response `200`: the sealed record, in the envelope of [`ledger.md`](ledger.md), with `type: "answer"`, `id: "ans:" + the first 16 digits of prev_hash`, `created_at` from the server clock and `payload: {question_id, event_id, value}`. The question id is `q:` + the event id. A later answer to the same event replaces the earlier one; nothing is edited. Errors: `400 invalid_answer` (value, event id or prev_hash), `400 invalid_request` (body).

## `POST /v1/costing`

Costs the wallet's history and builds the queue of questions (#016, #017). It is **stateless**: it reads nothing from the chain and calls no price source. Every number comes from the price claims of the transactions the app sends, which are the pages it already read from `GET /v1/wallets/{address}/events`. Body, at most 8 MiB and 2000 transactions, unknown fields refused:

```json
{ "method": "fifo", "network": "devnet", "transactions": [ /* Transaction objects, as the events route returned them */ ], "records": [ /* the device's ledger chain; answers only matter */ ] }
```

| Field | Description |
|---|---|
| `method` | Required: `fifo` or `average_cost`. The API never picks one for the user. |
| `network` | Required: the `network` of the pages the transactions came from. It must be the one the server reads; any other is `400 wrong_network`, so the history of two networks is never costed together. |
| `transactions` | Pages concatenated, in any order; the engine orders by `block_time`. The same event twice is refused. |
| `records` | The chain of the ledger on the device. It is verified first (a chain that does not verify is refused with `invalid_ledger`), and a later answer to an event replaces an earlier one. May be omitted. |

**What is costed.** Every event with `in_totals: true`, one holding per asset (`SOL` or the mint). The unit price of an event is the `lo_usd`..`hi_usd` range of its claim, so a result is a range. A `no_price` claim gives an unknown price, never zero. An event with `in_totals: false` and a `fee` are left out: fees are not modelled in v1. An event with no `block_time` cannot be placed in order: it is listed in `skipped` and never guessed.

**Questions.** Each `receipt` (an asset came in, nothing went out) is ambiguous: the chain does not say if it was paid for (`market_value`) or free (`no_cost`). While a question is open its unit cost is the whole range from 0 to the market high, so the result covers both answers. The queue is open questions first, then `dont_know`, then answered; inside each, by value of information (`voi`) descending. `voi` is how much the width of the asset's gain shrinks in the worst case when answered, and `null` when the receipt has no market price. See [`questions.md`](questions.md).

Response `200`:

```json
{
  "method": "fifo",
  "events": 5,
  "assets": [ { "asset": "<mint or SOL>", "symbol": "USDC", "ledger": { "sales": [ { "id": "<event id>", "gain": { "lo": "20.000000", "hi": "32.000000" }, "reason": "" } ], "remaining": [], "pool": null, "total": {} } } ],
  "total": { "gain": { "lo": "20.000000", "hi": "32.000000" }, "sales": 1, "known": 1, "unknown": [], "complete": true },
  "questions": [ { "id": "q:<event id>", "event_id": "<event id>", "asset": "<mint>", "hypotheses": ["market_value", "no_cost"], "state": "open", "voi": "10.000000" } ],
  "skipped": []
}
```

A sale has no `gain` and says why in `reason`: `insufficient_lots` (the history sent does not hold what was sold, usually because older pages were not read), `lot_unpriced` or `sale_unpriced`. `total.gain` adds only the sales whose gain is known; `total.unknown` lists the rest and `total.complete` is `false` while any is left out. Read every page (`history_complete: true`) before trusting a total.

Errors: `invalid_request` (not one JSON object with the documented fields, a `method` that is not one of the two, too many transactions, or an event the engine cannot use such as an inverted price range or a duplicate id) and `invalid_ledger` (the chain does not verify or holds an answer that cannot be read).

## `POST /v1/ledger/verify`

Checks a chain the device sends, without storing it. Body: `{ "records": [ ... ] }`, at most 1 MiB and 4096 records.

```json
{ "verified": false, "count": 2, "head": "", "failure": { "index": 1, "id": "ans:...", "reason": "hash_mismatch" } }
```

`head` is the last `record_hash` (64 zeros for an empty chain) when `verified` is true, and empty otherwise. `reason` is `hash_mismatch` (a record was edited), `broken_chain` (removed, inserted or reordered), `duplicate_id` (replayed) or `invalid_record`. A chain that does not verify is still a `200`; only a malformed body is `400 invalid_request`.

## `GET /v1/raw/{hash}`

Returns the stored response body that a `raw_hash` names (#037b): the last link of "Why this number?", from the number to the exact bytes it was made of. It serves what the API stored when it read the wallet: the RPC response of a transaction (`transactions[].raw_hash`) and the CoinGecko responses of a price (`price.raw_hash`, and `pools[].raw_hash` for a price from pools). It is read-only and keyed by content, so a hash can only open the file with that hash.

| Part | Detail |
|---|---|
| `hash` | Path, required: 64 lowercase hexadecimal digits. |
| Response `200` | The stored bytes exactly as they were stored, `Content-Type: application/json`, `X-Content-Type-Options: nosniff`. The SHA-256 of the body is the `hash` asked for, and the API checks that before it answers: the client can check it again. |

Errors: `invalid_hash` (`400`, not a SHA-256 in lowercase hexadecimal), `not_found` (`404`, no stored response has this hash, or the API keeps none; the same answer, so it does not say which hashes exist), `raw_body_corrupt` (`500`, the stored bytes no longer hash to their name: the body is **not** served and its content is never logged, only the first 12 digits of the hash) and `internal` (`500`, the store could not be read; no path in the message).

What it does not do: it does not fetch anything from the network, and it does not keep a body forever. Decision #002 (`docs/README.md`) keeps raw responses for up to 30 days. The API process does not delete anything: the host does, with the cleanup job of [`DEPLOY.md`](DEPLOY.md#retenção) (a scheduled task or a cron), and a host that does not run it keeps the bodies. A page older than the retention gets `404` for its hashes, and the app must say "the response is no longer stored" and show the hash.

## `POST /v1/export`

Builds the accountant's package of one wallet (#038b), as a ZIP the receiver can check without the app and without the API. Like `POST /v1/costing` it is **stateless**: every number comes from what the app sends. The only thing read on the server is the stored response bodies, each checked against its hash before it goes in.

```json
{ "method": "fifo", "network": "devnet", "pages": [ /* pages exactly as GET /v1/wallets/{address}/events served them */ ], "records": [ /* the device's ledger chain */ ] }
```

| Field | Description |
|---|---|
| `method` | Required: `fifo` or `average_cost`. |
| `network` | Required: the one the server reads, as in `POST /v1/costing`. Every page must say the same. |
| `pages` | Required, from 1 to 200 pages of **one wallet**, up to 2000 transactions in all. Send each page unchanged: the package carries it byte for byte, and the replay refuses a page with an unknown field. |
| `records` | The ledger chain on the device, verified first. May be omitted. |

Response `200`: `application/zip`, `Content-Disposition: attachment; filename="chaintax-export.zip"` (the name never carries the address). The same input and the same clock give the same bytes. Layout, schema `chaintax.export/v1`:

| File | What it is |
|---|---|
| `manifest.json` | Wallet, network, method, counts, the result (`gain`, `sales`, `known`, `unknown`, `complete`), `evidence_complete`, `raw_missing` and the SHA-256 and size of every other file. |
| `README.md`, `methodology.md` | What is inside and how to check it, and how the numbers are made, in plain words. |
| `events.csv` | One row per event of every transaction, with the price range, the value range, why there is no price, the request, and the hashes of the responses behind it. |
| `results.csv` | One row per sale with proceeds, cost and gain as ranges, and why a gain is missing. |
| `questions.csv` | Every question, answered or open, with the answer given. |
| `costing.json` | The full result the CSV files were made from. |
| `ledger.jsonl` | The answers, one canonical record per line, as a ledger file. |
| `pages/page-NNN.json` | The pages as sent. |
| `raw/<hash>.json` | The responses the pages cite, each named by its SHA-256. |

A cell that a spreadsheet would read as a formula (it starts with `=`, `+`, `-`, `@`, a tab or a carriage return) is written with a leading `'`, because a token's symbol is chosen by whoever made the token. Amounts and prices are decimals and keep their sign.

**The receiver checks it** with the tools of this repository, with no network and no key (see [`replay.md`](replay.md)): `replay -raw <folder>/raw <folder>/pages/*.json` rebuilds every page from the stored bodies and `verify-ledger <folder>/ledger.jsonl` checks the answers. Exit `0` everything checks, `1` something does not match (an edited body or answer), `2` it could not be checked (a response is missing).

**A response the API no longer has** does not stop the package: it is listed in `raw_missing`, `evidence_complete` is `false`, and the replay answers `2` for what it cannot rebuild. A stored body that does not hash to its name does stop it, with `raw_body_corrupt`: a package must not carry a forged response.

Errors: those of `POST /v1/costing` (`invalid_request`, `wrong_network`, `invalid_ledger`), `invalid_address` (a page names something that is not a Solana address), `raw_body_corrupt` and `internal`. `invalid_request` also covers no pages, a page that is not a wallet events page, pages of more than one wallet, and a citation that is not a SHA-256 hash. `413` (`invalid_request`) when the response bodies would add up to more than 64 MiB.

Not in the package: the fee of each transaction is in the pages but not in the CSV files, and fees are not part of the costs (see `methodology.md`). A package does not apply any country's tax rules.

## Errors

Every error returns this body, with a stable `code` the app can switch on. `message` is for developers and is never shown to the user as-is.

```json
{ "error": { "code": "invalid_address", "message": "address is not a valid base58 Solana public key" } }
```

| HTTP | `code` | When |
|---|---|---|
| 400 | `invalid_address` | The address is not base58 or does not decode to 32 bytes. |
| 400 | `invalid_cursor` | The cursor is malformed or does not belong to this address. |
| 400 | `invalid_limit` | `limit` is not an integer from 1 to 20. |
| 400 | `invalid_answer` | `POST /v1/answers`: the value, event id or prev_hash is not valid. |
| 400 | `invalid_request` | `POST` routes: the body is not one JSON object with the documented fields, or is too large. `POST /v1/costing` also: a method other than `fifo` or `average_cost`, no `network`, or an event the engine cannot use. |
| 400 | `wrong_network` | `POST /v1/costing` and `POST /v1/export`: the `network` of the pages is not the one this server reads. History of two networks is never costed together. |
| 400 | `invalid_ledger` | `POST /v1/costing` and `POST /v1/export`: the `records` chain does not verify or holds an answer that cannot be read. |
| 400 | `invalid_hash` | `GET /v1/raw/{hash}`: the hash is not 64 lowercase hexadecimal digits. |
| 404 | `not_found` | `GET /v1/raw/{hash}`: no stored response has this hash. |
| 413 | `invalid_request` | `POST /v1/export`: the package would be larger than 64 MiB. |
| 500 | `raw_body_corrupt` | `GET /v1/raw/{hash}` and `POST /v1/export`: a stored response no longer matches its hash. It is not served and not packaged. |
| 429 | `rate_limited` | Too many requests from this client. The `Retry-After` header gives the seconds to wait. |
| 502 | `upstream_unavailable` | The Solana RPC failed or timed out after retries. Retry later. |
| 500 | `internal` | Unexpected failure. The response never includes stack traces, keys or the RPC URL. |

A missing price is not an error: it is a `no_price` claim inside a `200` response.

## CORS

Only if the delivery includes the web version (#041): the API allows the web version's origin and nothing else. The mobile app does not need CORS.

## Out of v1

Planned for later versions, not part of this contract: showing the "why this number" chain from the result down to the raw response in the app (the route that serves the response, `GET /v1/raw/{hash}`, exists), the cleanup of stored responses after 30 days (decision #002), the evidence bundle of Circuit Breaker read by the API, and the `proven` level (only the `verify-bundle` command gives it today).
