# ChainTax

**A proof-carrying ledger for Solana wallets, in US dollars.**
Every number in your report shows where it came from, and the app tells you exactly what is still missing for it to be right.

> **Status: in development for the [Long Tail Hackathon](https://superteam.fun/earn/hackathon/long-tail) (CoinGecko API × Superteam), Consumer Apps track.**
> This README follows the technical design in [`docs/06-chaintax-documento-tecnico.md`](docs/06-chaintax-documento-tecnico.md). Anything marked **(planned)** or `TODO` does not exist yet. This README never describes a feature as working before it works.
> Where the design document and this README disagree, the decisions in [`docs/README.md`](docs/README.md) win.

Data provided by [CoinGecko](https://www.coingecko.com).

---

## What it does

> **Today** (Dec 12) the Android app (React Native, Expo) takes a public Solana address and shows the wallet's transactions as a monthly timeline, each value in USD with a proof badge (**Reference** or **No price**), the hourly price range, and a "Why this number?" sheet with the source, candle and request behind it. For a receipt that could have cost nothing, the **questions screen** asks whether it was paid for, free, or unknown, and keeps each answer as a sealed record on the device. The Go API reads the wallet over RPC, derives events from balance changes, prices them with CoinGecko and seals the answers. The result range, the question queue ordered by value, and ownership proofs are the target, not what works yet: each is marked **(planned)** below. The result screen can export the accountant package (`POST /v1/export`).

Paste a public Solana address. ChainTax:

1. **Reads what happened** in the wallet and shows it as a monthly timeline, not a raw table.
2. **Prices every event in USD at the time it happened**, using CoinGecko historical, on-chain and pool data, and shows how much you can trust each price.
3. **Computes your result as a range** when the data is coarse, instead of pretending to be exact.
4. **Asks you the few questions that matter most** ("Is this address one of your wallets?") and shows how much each answer would narrow the range.
5. **Exports an accountant package**: CSV, methodology, raw API responses with hashes, and a `replay` command that recomputes every number offline. The result screen has an **Export for your accountant** button that builds the package through `POST /v1/export` and hands the ZIP to the share sheet. The package was checked with `replay` and `verify-ledger` (both exit `0`) on the demo wallet.

ChainTax is read-only. It never asks for a private key, never signs a transaction for you, and never moves funds.

ChainTax does **not** hard-code any country's tax rules. It records facts in USD. Tax rules for any country can be applied on top as signed, versioned rule packs written by someone qualified to sign them. None ship with the app.

## Screenshots

`TODO: 2–4 screenshots of the demo wallet, added at submission (Dec 14)`. They will show only what runs today: the monthly timeline with proof badges, the "Why this number?" sheet and the questions screen. The result range, the question queue ordered by value and the Memo-anchored operation are **(planned)** and will not appear in screenshots.

## Demo

- Android app: an installable APK built by the release workflow (Gradle on the GitHub runner), `TODO: link, added at submission`. See [Install on Android](#install-on-android).
- 3-minute video: `TODO: link, added at submission`

The demo runs on **Solana devnet**: the wallet history is read from devnet (`CHAINTAX_SOLANA_NETWORK=devnet`, [`docs/api-v1.md`](docs/api-v1.md#networks-devnet-by-default-mainnet-on-purpose)) and every page says `devnet`. Nothing is traded on devnet, so a price is the market price of the same asset, and each price says so (`valuation_network`).

---

## Quick start

### Requirements

Node.js 22.13 or later (see `.nvmrc`). The app is built with Expo SDK 58 (React Native 0.88), TypeScript and Tailwind CSS 4 (through [Uniwind](https://docs.uniwind.dev)). To run it on a phone, install [Expo Go](https://expo.dev/go). The API needs Go 1.27.

### 1. Get a CoinGecko API key

The hackathon gives registered builders a free Analyst plan key until Dec 31, 2026 (request form closes Dec 12, 23:59 UTC).

### 2. Configure

```bash
cp .env.example .env
# then put your own key in .env
```

The variables that matter (the full list, with comments, is in [`.env.example`](.env.example)):

| Variable | Used by | What it is |
|---|---|---|
| `COINGECKO_API_KEY` | API | Your CoinGecko key. Secret: it never goes to the app. |
| `CHAINTAX_SOLANA_NETWORK` | API | `devnet` (default) or `mainnet-beta`, see [Networks](#3-build-and-run). |
| `SOLANA_DEVNET_RPC_URL` | API | Devnet RPC endpoint. May carry a credential: keep it in `.env` only. |
| `CHAINTAX_API_ADDR` | API | Address the API listens on (`:8080` by default). |
| `EXPO_PUBLIC_CHAINTAX_API_URL` | App | API the app calls. Public. On a phone use the computer's IP, not `localhost`. |
| `EXPO_PUBLIC_CHAINTAX_NETWORK` | App | Network the app is set for (`devnet` when empty). Public. |

Never prefix a secret with `EXPO_PUBLIC_`: those variables are bundled into the app.

### 3. Build and run

```bash
npm install
npm start        # Expo dev server; scan the QR code with Expo Go
npm run api      # API on :8080 (events, costing, answers, ledger verify)
```

Phone setup and troubleshooting (in Portuguese): [`docs/rodar-no-celular.md`](docs/rodar-no-celular.md).

**Networks.** Everything runs on devnet: the API (`CHAINTAX_SOLANA_NETWORK`, devnet when unset), the app (`EXPO_PUBLIC_CHAINTAX_NETWORK`, devnet when unset), the tests and the demo. Mainnet-beta is supported and off: it needs its own endpoint, `CHAINTAX_SOLANA_NETWORK=mainnet-beta` and `CHAINTAX_ALLOW_MAINNET=true`, with no code change. The API checks the node's genesis hash at start-up, and the app refuses a page of another network. Details and the table of variables: [`docs/api-v1.md`](docs/api-v1.md#networks-devnet-by-default-mainnet-on-purpose).

Paste a Solana address and wait for the timeline. The app reads the API at
`EXPO_PUBLIC_CHAINTAX_API_URL`; on a phone, use the computer's LAN IP or the
HTTPS tunnel URL, not `localhost`.

The API loads `.env` by itself (variables already set in your shell win).

The same engine is available from the command line **(planned)**:

```bash
chaintax init                       # create the local ledger (file mode 0600)
chaintax ingest <address>           # read history over RPC, store raw responses
chaintax questions                  # list the question queue
chaintax answer <id> <value>        # record an answer as sealed evidence
chaintax report                     # report with ranges, coverage and open questions
```

### Install on Android

The app is delivered as an Android APK. A tag `vX.Y.Z` makes GitHub Actions build it (Expo prebuild and Gradle, no Expo account), check its signature and publish it as a GitHub release; the landing page in `site/` then offers that APK. The steps are in [`docs/RELEASE.md`](docs/RELEASE.md) (Portuguese). To build one by hand on a machine with the Android SDK:

```bash
npx expo prebuild --platform android
cd android && ./gradlew assembleRelease   # app/build/outputs/apk/release/app-release.apk
```

`EXPO_PUBLIC_CHAINTAX_API_URL` is embedded in the APK at build time and is public, so it must point to the published API and never carry a secret. Until the API is published, run the app with Expo Go as described above.

### 4. Check the numbers yourself

```bash
cd api
go run ./cmd/replay -raw data/raw page.json      # a saved page of GET /v1/wallets/{address}/events
go run ./cmd/verify-ledger ledger.jsonl          # the answers chain
```

`replay` rebuilds a saved page from the raw responses it cites, **with no network calls and no AI**, and compares it with the page. Exit codes: `0` identical, `1` differs, `2` could not verify. What it rebuilds and what it leaves out is in [`docs/replay.md`](docs/replay.md) (Portuguese). The accountant package from `POST /v1/export` carries the pages, the raw responses and the ledger so the receiver can run both commands on it. Replaying the costs of a whole ledger is **(planned)**.

### 5. Run the tests

```bash
npm run check    # lint, typecheck and tests (app and API)
```

---

## How the CoinGecko API is used

> **Status.** Built: hourly candles (`/coins/{id}/ohlc/range`), the on-chain token lookup, and pool selection with pool candles (optional, off by default: `CHAINTAX_POOL_PRICES=1`, and always off on devnet). Not built: the second opinion from `/simple/token_price/solana` and any use of wallet endpoints **(planned)**.

Without CoinGecko there are no numbers. Every USD value in the app comes from one of these calls, and the endpoint, parameters, query time and SHA-256 of the raw response body are stored next to the value.

| Need | Endpoint family | How ChainTax uses it |
|---|---|---|
| Historical price of listed coins | `/coins/{id}/ohlc/range` with `vs_currency=usd` and `interval=hourly` | The open or close nearest to the trade is the point; the low and high of that hourly candle are the range |
| Long-tail tokens with no coin listing | Onchain token price (network `solana`) | USD price straight from on-chain data, no currency conversion step |
| Pool selection and candles | Onchain pools, OHLCV, trades | Pick a trustworthy pool by a fixed rule (see [Pool selection](#pool-selection)). Candle high/low becomes the price range. |
| Second opinion on large trades | `/simple/token_price/solana` | Shown next to the on-chain price when they diverge beyond a configurable threshold |
| Wallet trades / PnL | Wallet endpoints | Not used. Possible reconciliation source against RPC data, never the only source **(planned)** |

What we measured so far:

- Historical coin prices come back as **one point per hour** for windows from 6 hours to 5 days, including a year back. CoinGecko does not give the price at the exact second of a trade, so ChainTax shows a range and the distance to the trade time instead of faking precision.
- Over 335 hours of SOL (measured on 2026-12-09), the real hourly low or high fell outside the range built from the two neighbouring hourly points 99% of the time. This is why the range comes from the hourly candle.
- The "top" pool returned for a token can be junk (implausible pairs with billions in reserve). This is why pool selection is a rule, not "take the first one".
- SOL differed by about 1.0–1.2% between `/simple/token_price` and the on-chain price.

Stablecoins are priced like any other asset. USDC and USDT are never assumed to be exactly $1.00, so a de-peg shows up.

**Attribution.** Every screen that shows CoinGecko data displays "Data provided by [CoinGecko](https://www.coingecko.com)" with a link, following the [attribution guide](https://brand.coingecko.com/resources/attribution-guide).

**Key safety.** The key lives only in the API and in your local `.env`. It is never committed and never sent to the app. Prices are cached by `(asset, hour)`, which saves quota and identifies no one.

## How Solana is used

> **Status.** Built: wallet history over RPC and events derived from balance changes. Not built: proof of ownership by signature and the Memo anchors of Circuit Breaker operations **(planned)**.

- **Wallet history.** ChainTax reads transactions for the address over RPC (`getSignaturesForAddress`, `getTransaction`). Versioned transactions are read with the accounts they load from lookup tables, so every account is known.
- **Events from balance changes.** Events are derived from what changed in the owner's balances (`preBalances`/`postBalances` and `preTokenBalances`/`postTokenBalances`), not from decoding each program. This covers protocols it has never seen:

  | Owner's net flow in one transaction | Candidate event |
  |---|---|
  | one asset out, a different asset in | swap |
  | one asset out, nothing in, external destination | payment / outgoing transfer |
  | one asset in, nothing out | incoming (ambiguous: becomes a question) |
  | only a small amount of SOL out | fee or account rent |
  | several assets out, an LP token in | liquidity deposit |
  | unknown token of negligible value in | suspected dust / spam (quarantined) |

  Account rent, wrap/unwrap of SOL and fees on failed transactions are handled explicitly. A multi-hop swap is one swap, because only the owner's net flow counts. Transfers between your own wallets need the proof of ownership **(planned)**. Anything that does not fit stays "unclassified" and never enters a total.
- **Proof of ownership.** You prove that several addresses are yours by **signing a message in your own wallet**. There is no transaction and no cost. Transfers between proven wallets stop counting as economic events.
- **On-chain anchors.** Operations executed through the companion Circuit Breaker are verified against their Memo anchor on Solana (see [Circuit Breaker](#using-it-together-with-circuit-breaker)).

---

## How to read a report

> **Status.** The **Reference** and **No price** levels and the per-value range are in the app today, and so is the questions screen. The **Proven** level, the result range and the queue ordered by value are **(planned)**.

### Proof levels

| Level | Where the price comes from | Counts in totals |
|---|---|---|
| **Proven** | A Circuit Breaker evidence bundle that ChainTax verified itself (hash, raw response, Memo on-chain) | Yes |
| **Reference** | CoinGecko history with query time, granularity and distance to the trade recorded | Yes, as a range |
| **No price** | No acceptable source, or every pool rejected | No. The reason is shown. Never an invented value or today's price. |

### Ranges and the question queue

A sale's result is the sale price minus the cost basis, and both can be ranges. The report then says something like:

> Result for the year: between $4,210 and $5,380. 70% of that range comes from 3 operations. Answer these 3 questions and it narrows to $4,700–$4,900.

Each answer is stored as a sealed record and becomes part of the evidence. "I don't know" is recorded too and keeps the event open. Today the app asks one question per receipt (paid for or earned, free, or unknown) and keeps the answers on the device; the API already orders the questions by value, and showing the range and that order is **(planned)**.

### "Why this number?"

Every value opens its chain: result → lot → operation → price → raw CoinGecko response → hash.

Today, tapping a USD value opens a sheet with the price per unit, the candle it came from, the distance to the transaction, the request that was made and the SHA-256 of the raw response. The API keeps the response and serves it by that hash (`GET /v1/raw/{hash}`), but the app does not show it yet, so the last link of the chain in the app is **(planned)**.

---

## Technical design

The full specification, with requirements, traceability and threat model, is in [`docs/06-chaintax-documento-tecnico.md`](docs/06-chaintax-documento-tecnico.md). This section is the short version. **Everything below is the design; parts of it are not built yet.**

> **Decided on 2026-12-08:** ChainTax is a React Native mobile app, and the engine is an API written in Go (`api/`). It is not a local WebAssembly library, so the wallet address the user pastes is sent to the API. The ledger is stored **on the device**; the API seals and verifies records without keeping them (decision #002, see [`docs/README.md`](docs/README.md)). The design document still describes the local-first design in places; see [`docs/README.md`](docs/README.md).

### Architecture

A deterministic engine runs in the API. Only three edges touch the network, and every result goes into an append-only ledger.

```mermaid
flowchart TB
  U[User and accountant<br/>questions and report] <--> I
  I["Mobile app<br/>React Native (Expo)"] <-->|HTTPS| M
  X[Exchanges<br/>CSV exports] -->|CSV| M
  C[Circuit Breaker<br/>bundle and snapshot] <-->|"bundle / snapshot"| M
  M["ChainTax API (Go)<br/>deterministic engine<br/>events, prices, lots,<br/>intervals, lenses, replay"] <-->|append / read| L["Ledger<br/>append-only, hashed<br/>(on the device)"]
  M -->|reads| R[Solana RPC<br/>history and balances]
  M -->|price| G[CoinGecko API]
```

- The engine is a Go library behind the API. The mobile app is only a client: it holds no key and does no calculation. A command line over the same library is optional and later.
- The **API** is the only server. It holds the CoinGecko key and the RPC URL, and it talks to the Solana RPC and CoinGecko. It receives the public wallet address the user pastes (and, later, exchange files).
- The core uses no clock, no randomness, no network and **no floating point**: amounts and prices are exact decimal strings.
- Every edge stores the raw response with its hash before interpreting it. Nothing in the ledger is edited; a correction is a new record pointing to the old one.

### Engine components

| ID | Component | Responsibility |
|---|---|---|
| C1 | Ingestor | Fetch transactions over RPC, resolve lookup tables, store raw bodies with hashes |
| C2 | Event deriver | Net flow → events; rent, wSOL, fees, multi-hop; send dust to quarantine |
| C3 | Classifier | Keep every plausible hypothesis, build the question queue, record answers |
| C4 | Price resolver | Build price claims with proof levels, select pools |
| C5 | Cost engine | Lots, FIFO and average cost, interval arithmetic |
| C6 | Lenses | Apply a signed rule pack on top of the ledger |
| C7 | Ledger | JCS records with SHA-256 and `prev_hash`, append-only |
| C8 | Replay and verifiers | Offline replay; verify chain, raw bodies and bundles |
| C9 | Exchange importer | One CSV adapter per exchange; match withdrawals to wallet deposits |
| C10 | Report | Ranges, "why this number", accountant package |
| C11 | Wallets | Declared wallets and proof of ownership |
| C12 | Circuit Breaker bridge | Verify bundles, issue snapshots, answer impact previews |
| C13 | Price service (inside the API) | CoinGecko key, cache, rate limit |
| C14 | Read-only API (optional) | `position`, `cost_basis`, `impact_preview` |

### Data flow

1. The ingestor fetches transactions and writes the raw bodies to the ledger.
2. The event deriver turns net flows into events, and the classifier attaches hypotheses.
3. Each open ambiguity becomes a question. An answer goes into the ledger as a sealed record.
4. The price resolver attaches a price claim to every event that needs a value.
5. The cost engine builds lots and computes the result as a range.
6. If a rule pack is active, the lens produces the tax view. Without one, the report shows facts only.
7. The report and the accountant package cite, for every number, the chain down to the raw data.

### Evidence record

Every record ChainTax produces (answers, price claims, snapshots, reports) uses the same envelope. The hash covers the envelope without `record_hash`, serialized with the JSON Canonicalization Scheme ([RFC 8785](https://www.rfc-editor.org/rfc/rfc8785)). Values are illustrative.

```json
{
  "schema_version": "chaintax/1",
  "type": "answer",
  "id": "ans_0001",
  "prev_hash": "<hash of the previous record>",
  "created_at": "2026-12-08T12:00:00Z",
  "payload": {
    "question_id": "q_0007",
    "event_id": "ev_0042",
    "value": "own_wallet"
  },
  "record_hash": "<sha256, 64 hex characters>"
}
```

A price claim carries `asset`, `at`, `point_usd`, `lo_usd`, `hi_usd`, `source`, `queried_at`, `raw_hash`, `distance`, `granularity`, `pool_liquidity` and `proof_level`.

Ledger invariants:

- For each transaction and asset, the owner's events add up to the balance change.
- A lot's quantity never goes negative.
- An "unclassified" event never enters a total.
- A USD value without a price claim does not exist; the absence becomes **No price**.
- Every record's `prev_hash` equals the previous record's `record_hash`.

### Core algorithms

#### Pool selection

```text
select_pool(asset, instant):
  candidates = pools of the asset with data at the instant
  drop if: reserve < MIN_RESERVE, incoherent volume or trade count,
           trade flagged is_anomalous, price far from the median
  if none left: return NO_PRICE(reason)
  price    = median price of the survivors
  interval = [min, max] of the survivors, widened by the time distance
  return claim(price, interval, pools used, hashes)
```

Thresholds are named parameters; their values still need calibration.

#### Interval arithmetic

Each term is a closed interval of exact decimals, so uncertainty propagates deterministically, with no invented probabilities:

$$[a,b] - [c,d] = [a-d,\ b-c] \qquad [a,b]\cdot[c,d] = [ac,\ bd]\quad (a,c \ge 0)$$

$$\text{result} = \sum_{v \in \text{sales}} \Big( q_v \cdot P_v - \sum_{l \in \text{lots}(v)} q_{v,l} \cdot C_l \Big)$$

$P_v$ is the sale's price interval and $C_l$ the lot's unit-cost interval. Lot order depends only on exact on-chain times, so it carries no uncertainty; only cost does. The same ledger runs under FIFO and average cost to show sensitivity, as a comparison of facts, never as advice.

#### Question queue

For each open question, the engine recomputes the result under every plausible hypothesis and takes the worst-case shrink of the range:

$$\text{VOI}(q) = W_{\text{now}} - \max_{h \in H(q)} W_h$$

$W$ is the width of the result range and $H(q)$ the question's plausible hypotheses. The queue is sorted by VOI, descending, with ties broken by id so the order is reproducible.

#### Replay

```text
chaintax replay:
  1. recompute every record_hash and prev_hash
  2. check every raw body against its raw_hash
  3. rebuild events, claims, lots and results from the raw bodies
  4. compare byte for byte with the stored output
  5. exit 0 (identical), 1 (differs) or 2 (could not verify)
```

### Interfaces

#### Command line (planned, optional)

| Command | What it does |
|---|---|
| `chaintax init` | Create the local ledger (file mode 0600) |
| `chaintax wallet add <address> [--prove]` | Declare a wallet; `--prove` prints a message to sign in your own wallet and records the signature |
| `chaintax ingest <address>` | Import history over RPC and store raw bodies; prints coverage |
| `chaintax import-cex <file.csv> --source <name>` | Import an exchange export and propose matches |
| `chaintax questions` | List the question queue by value of information |
| `chaintax answer <id> <value>` | Record an answer as sealed evidence |
| `chaintax report [--lens <pack>]` | Report with ranges, coverage and open questions |
| `chaintax explain <value-or-id>` | Show the chain down to the raw response |
| `chaintax replay` | Recompute offline and compare (exit 0 / 1 / 2) |
| `chaintax verify-bundle <file>` | Verify a Circuit Breaker evidence bundle (exit 0 / 1 / 2) |
| `chaintax export --accountant` | Build the accountant package |
| `chaintax rulepack verify <file>` | Check a rule pack's signature, validity period and citation |
| `chaintax snapshot --period <YYYY-MM>` | Issue a signed monthly snapshot (flow B) |

Exit codes match Circuit Breaker's `cbctl verify`. Secrets come from environment variables, never from command-line arguments, and no output prints the RPC URL or a private key.

#### API

The v1 contract between the app and the API is in [`docs/api-v1.md`](docs/api-v1.md).

| Method and path | Input | Response |
|---|---|---|
| `GET /v1/health` | none | Service status and the network it reads |
| `GET /v1/wallets/{address}/events` | `address` (path), `limit` (1–20), `cursor` | Transactions with events and a price claim each, page bounds and `next_cursor` |
| `POST /v1/costing` | `method`, `network`, the pages already read, the ledger chain | The result per asset and the queue of questions |
| `POST /v1/answers` | `prev_hash`, `event_id`, `value` | The answer sealed as the next record of the chain on the device |
| `POST /v1/ledger/verify` | `records` | Whether the chain verifies and where it breaks |
| `GET /v1/raw/{hash}` | `hash` (path): the `raw_hash` of a transaction or a price | The stored response, after checking it hashes to `hash` |
| `POST /v1/export` | `method`, `network`, the pages exactly as served, the ledger chain | A ZIP: CSV of events and results, methodology, answers, pages and the raw responses they cite, checkable with `replay` and `verify-ledger` |
| `GET /v1/price` (planned) | `asset`, `at` (UTC instant rounded to the hour), `vs=usd` | Price claim with `raw_hash`, range and source |

A missing price is not an error: it is a `no_price` claim inside a `200`. `429` carries `Retry-After` when a client sends too many requests.

#### Files

| File | Content |
|---|---|
| Ledger | Chained records and raw bodies; encrypted export for backup or for the accountant |
| Accountant package | Report, claims, answers, referenced raw bodies, rule packs used; verifiable with `verify-bundle` |
| Rule pack | Jurisdiction, validity period, citation, parameters and signature, in the record envelope |
| Snapshot | Monthly position and expiry, signed with ed25519 |

---

## Using it together with Circuit Breaker

[Circuit Breaker](https://github.com/Santozz-x/circuit-breaker) is our separate entry in the AI Agents track. It is a guardrail that agents must pass through before they move funds, and it anchors every decision on Solana. Each project works alone, has its own repository and README, and shares no product code. They connect through files, HTTP and signatures only.

| Capability | Side | State |
|---|---|---|
| Memo anchor and `cbctl verify` | Circuit Breaker | Exists, verified end to end on devnet |
| Executor that signs the transfer and records its signature | Circuit Breaker | Not built yet |
| Evidence bundle export (`cbctl export`) | Circuit Breaker | Done: format `cb-evidence/1`, [`docs/EXPORT.md`](https://github.com/Santozz-x/circuit-breaker/blob/develop/docs/EXPORT.md) there |
| `REVIEW` verdict and `fiscal_context` policy rule | Circuit Breaker | Planned |
| Bundle verifier (`verify-bundle`) | ChainTax | Reads the real export, checked against a real devnet run; `proven` needs the anchor found on chain ([`docs/circuit-breaker.md`](docs/circuit-breaker.md)) |
| Snapshot issuer | ChainTax | Planned |

### Flow A: Circuit Breaker proves, ChainTax consumes

```mermaid
sequenceDiagram
  participant AG as AI agent
  participant CB as Circuit Breaker
  participant SOL as Solana
  participant CT as ChainTax
  AG->>CB: 1. requests a transfer
  CB->>SOL: 2. writes the Memo anchor
  CB-->>SOL: 3. sends the transfer (planned)
  CB-->>CT: 4. evidence bundle file (planned)
  CT-->>SOL: 5. checks the anchor (planned)
  SOL-->>CT: 6. returns the transaction
  Note over CT: 7. matches by signature,<br/>raises the price to Proven
```

Solid arrows exist today; dashed arrows are planned.

The bundle holds the decision, the anchor, the raw CoinGecko response, the execution record with the transfer signature, and the gateway public key. ChainTax verifies it on its own and matches the transfer signature against the wallet history. Matches become **Proven**. Mismatches stay **Reference** with a "bundle does not verify" warning and are never hidden. A side effect is a reconciliation between what was decided and what actually happened on-chain.

### Flow B: ChainTax tightens Circuit Breaker's policy

You pick a limit of your own, for example a monthly cap on outgoing value in USD. ChainTax publishes a **signed snapshot** of the month's position, with its uncertainty range. Circuit Breaker treats it like any other external input: it stores body, hash and signature inside the decision's evidence, so its own replay never needs to call ChainTax.

| Condition | Circuit Breaker result |
|---|---|
| Position within your limit | Engine decision unchanged |
| Position would cross your limit | `REVIEW` (or `BLOCK`, if you configure it) |
| Snapshot missing, expired or with an invalid signature | `BLOCK` |

The limit is yours; ChainTax does not claim it matches any tax rule. Circuit Breaker handles transfers only for now, so the first version is a limit on value leaving your own wallets.

Snapshot (illustrative values):

```json
{
  "schema_version": "chaintax-snapshot/1",
  "period": "2026-12",
  "outflow_usd_lo": "0.00",
  "outflow_usd_hi": "0.00",
  "issued_at": "2026-12-08T12:00:00Z",
  "expires_at": "2026-12-08T13:00:00Z",
  "pubkey": "<ed25519 public key>",
  "signature": "<signature over the JCS of the fields above>"
}
```

### Other flows (planned, optional)

- **C. Impact preview.** Before executing, Circuit Breaker asks ChainTax what would change; the answer enters the decision with its hash and is later compared with what happened.
- **D. Accounting per agent.** Every decision carries the agent id, so ChainTax can show a ledger per agent: a cost center for teams and DAOs.
- **E. Automatic reserve.** You choose a percentage to set aside from each realized gain. A reference agent requests the transfer to your reserve wallet *through* Circuit Breaker, which allows a single destination. ChainTax stays read-only.
- **F. Tool for other agents.** A read-only API or MCP server.

One rule runs through both projects: **external data can only add caution, never remove it.**

---

## Security and privacy

> These are the intended controls. Built today: `.env` ignored by git, secrets wrapped in a type that prints `[redacted]`, the secret scan in CI (`npm run scan:secrets`), a price client that refuses redirects and uses a fixed host, a per-IP rate limit, the genesis-hash check of the RPC endpoint, and the ledger chain verifier. The rest of the table is **(planned)**.

| Threat | Control |
|---|---|
| Forged or edited Circuit Breaker bundle | ChainTax's own verifier rejects it (hash, raw body, Memo, signer); the operation shows "bundle does not verify" and does not disappear |
| Real bundle from another wallet | Does not match any transaction signature in the history; ignored |
| Forged or stale snapshot | Signature checked against the configured public key, plus a maximum age; failure means `BLOCK` |
| Compromised ChainTax sending a loose limit | A snapshot can only tighten a verdict, never loosen it |
| Compromised Circuit Breaker sending a fake Proven price | ChainTax rechecks against the raw response and the source; a mismatch drops it to Reference with a warning |
| Manipulated pool | Minimum liquidity, median, `is_anomalous`; no acceptable pool means No price |
| Fake token or address poisoning | Quarantine, outside every total |
| Forged rule pack | Signature checked against a known public key; without a valid one the lens does not run |
| Edited ledger | Hash chain and replay catch it |
| Address exposure | The API receives public wallet addresses. It logs only an abbreviated address, keeps raw responses and logs for 30 days at most (the host deletes them with the cleanup job in [`docs/DEPLOY.md`](docs/DEPLOY.md); the API process does not), and keeps no ledger: the ledger lives on the device, and the API seals and verifies records without storing them (decision #002). It is served over TLS with a per-IP rate limit; authentication is not decided. Explorer links open only on click |
| Secret in logs or errors | Secrets wrapped in a type that prints `[redacted]`; secret scanning in CI; HTTP clients refuse redirects and use fixed hosts |
| Generated text with an invented number | No language model in the number path; any future generated text passes a mechanical number checker |

- The snapshot signing key is ed25519 in a file with mode 0600; ChainTax refuses to start if the permissions are looser. Only the public key goes to Circuit Breaker.
- `.env` files are never committed.
- **Known limit of offline verification.** A record and an anchor forged together by whoever holds the gateway key pass offline verification and fail online, when the verifier fetches the Memo transaction from the network. The report says whether each price was verified offline or online.

## Testing

> Today `npm run check` runs lint, the type check, the app tests (Jest) and the API tests (`go vet`, `gofmt` and `go test`), and CI runs the same command. The app tests cover the money formatting, the timeline, the price proof sheet, the questions screen, the on-device ledger and the API client; the API tests cover decimals, intervals, prices, events and the ledger. The levels below are the plan; property, two-engine, replay, adversarial and mutation tests are **(planned)**.

| Level | What it covers |
|---|---|
| Unit | Price grammar, interval arithmetic, pool selection, secret wrapper |
| Property | Quantity conservation, no negative lots, no double-counted swap, realized + unrealized = change in holdings, on random synthetic wallets with a fixed seed |
| Two engines | Cost and result computed by two independent programs; any divergence is a bug in one of them |
| Chain fixtures | Recorded responses for rent, wSOL, multi-hop, lookup tables, failed-transaction fees; no network in tests |
| Replay | Byte-for-byte identical output; tampering detected |
| Adversarial | One scenario per row of the threat table |
| Mutation | Verifiers and pool selection; every surviving mutant is killed or explained |
| Integration | Real Circuit Breaker bundle, online check on devnet; tagged `integration` and kept out of the default test run |

All test data is labelled synthetic or real, and synthetic data is never presented as real.

## Design decisions

| # | Decision | Status |
|---|---|---|
| 1 | A ledger with optional lenses, not a tax calculator | Proposed |
| 2 | Events from net balance flow, not program decoding | Proposed |
| 3 | Keep every plausible hypothesis; ask instead of guessing | Proposed |
| 4 | Results as ranges | Proposed |
| 5 | Tax rules only as signed rule packs | Proposed |
| 6 | Engine as a server API, React Native app as its client (replaces local-first WebAssembly) | Decided |
| 7 | Shared evidence format (JCS, SHA-256, chaining, Memo anchor) with independent verifiers | Proposed |
| 8 | Go for the engine (Circuit Breaker already uses Go) | Decided, for now |
| 9 | External data can only add caution | Proposed |
| 10 | Exact decimal arithmetic, no floating point | Proposed |
| 11 | A language model is never a source of numbers | Proposed |
| 12 | USD is the only currency; no country-specific rules in the code | Decided |

## Limitations

- Prices are hourly references, not exact-second prices. Results are shown as ranges for this reason.
- Public RPC nodes may not keep old history. The report states its real coverage.
- Complex DeFi, NFTs, staking and lending are out of scope. They appear as "unclassified" and are excluded from totals.
- Cost basis from centralized exchanges needs a CSV import, which is planned per exchange. No exchange is supported yet.
- Not measured yet: the share of unclassified events on real wallets, the typical width of the range, and CoinGecko calls per wallet.
- **Not tax, legal or financial advice.** ChainTax reports facts and ranges in USD. Any tax figure must come from a rule pack signed by a qualified professional.

## Contributing

GitFlow: daily work branches from `develop` as `feature/<issue>-<short-description>` and returns through a pull request; `main` only receives `release/*` and `hotfix/*` branches. Code, comments, commit messages and pull requests are in English; commit messages follow [Conventional Commits](https://www.conventionalcommits.org). `npm run check` must pass (CI runs it). A change to the evidence format shared with Circuit Breaker requires updating both verifiers and the shared test vectors before any release.

## Built during the hackathon

All code in this repository was written from Dec 1, 2026 onward for the Long Tail Hackathon.

## Project docs

- [`docs/06-chaintax-documento-tecnico.md`](docs/06-chaintax-documento-tecnico.md): requirements, architecture, data model, algorithms, interfaces, threat model, traceability
- [`docs/05-chaintax-visao-expandida.md`](docs/05-chaintax-visao-expandida.md): product vision and integration design (in Portuguese)
- [`docs/04-chaintax-e-integracao.md`](docs/04-chaintax-e-integracao.md): earlier v2 proposal, partly superseded (in Portuguese)

## License

MIT, see [`LICENSE`](LICENSE). Third-party notices are in [`NOTICE`](NOTICE).
