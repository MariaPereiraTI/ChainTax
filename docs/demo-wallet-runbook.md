# Demo wallet runbook (#044)

How to give the ChainTax demo wallet a real Devnet history, record it as
fixtures, and prove a Circuit Breaker transfer to it. Devnet only: nothing here
runs on Mainnet, and the tools refuse to.

The demo wallet is registered in [`demo-wallet.json`](demo-wallet.json).

## Who does what

| Step | Who | Why |
|------|-----|-----|
| Fund wallets (Circle faucet, SOL faucet) | The wallet owner, in a browser | The faucets ask for a human. Nothing here automates them. |
| Sign the swap and the token transaction | The owner of each wallet, on their own machine | Only the owner's key may sign. The tools never ask for a key in a chat, an issue or a message. |
| Everything else (prepare, submit, verify, record) | Anyone | No key needed. |

**A secret key that was pasted anywhere (chat, issue, document) is compromised.**
Do not use it. Make a new wallet and, if the demo wallet itself was exposed,
register a new address in `demo-wallet.json`.

## What the demo needs on chain

1. Circle's Devnet USDC in the wallets (faucet).
2. A real swap between two wallets controlled by the team: SOL one way, USDC the other.
3. A token the app does not list, sent to the demo wallet.
4. A Circuit Breaker transfer to the demo wallet that verifies online.

The history must come from real transactions. The tools do not fabricate any.

## Setup (once, per machine)

Keys live outside the repository, readable only by you:

```bash
mkdir -p ~/.config/chaintax-demo && chmod 700 ~/.config/chaintax-demo
solana-keygen new --no-bip39-passphrase --outfile ~/.config/chaintax-demo/wallet-a.json
chmod 600 ~/.config/chaintax-demo/wallet-a.json
```

`demo-wallet` refuses a key file that is readable by group or others, that is
not a regular file, or that sits inside a git working tree. Do not copy a key
into the repository; `.gitignore` also blocks `*keypair*.json`.

Put a Devnet RPC URL in your local `.env` (never committed). Only these names
are read, so a Mainnet URL cannot be picked up by mistake:

```bash
CHAINTAX_SOLANA_DEVNET_RPC_URL=https://<your devnet rpc>
```

Build the tool and check the wallet:

```bash
cd tools/demo-wallet
go build -o demo-wallet .
./demo-wallet info
```

`info` asks the node for its genesis hash and stops unless it is Devnet's. It
shows the address, the SOL balance and the USDC balance.

## 1. Fund

- SOL: https://faucet.solana.com, network Devnet.
- USDC: https://faucet.circle.com, chain Solana, network Devnet, token USDC. Ask
  for the USDC for the wallet that will give USDC in the swap (wallet B below).
  Ask for some for the demo wallet too if you want a plain USDC receipt.

Check with `./demo-wallet info -address <ADDRESS>`.

## 2. The SOL/USDC swap

Two wallets: A (the demo wallet, gives SOL and receives USDC) and B (gives USDC
and receives SOL). One transaction moves both sides, so it is atomic and both
owners sign it.

```bash
# Anyone: build the transaction. It checks balances first and writes nothing if short.
./demo-wallet prepare swap -b <WALLET_B_ADDRESS> -sol 1 -usdc 10 -out swap.prepared.json

# Owner of A signs, then owner of B signs, each on their own machine.
./demo-wallet sign -in swap.prepared.json -keypair ~/.config/chaintax-demo/wallet-a.json
./demo-wallet sign -in swap.prepared.json -keypair ~/.config/chaintax-demo/wallet-b.json

# Anyone: submit.
./demo-wallet submit -in swap.prepared.json
```

`sign` and `submit` print what the transaction does, read from the transaction
bytes and not from the file's summary, and wait for you to type `sign` or
`submit`. They refuse a transaction with an instruction the tool does not
build. `submit` refuses a missing signature, a signature that does not verify,
or an expired blockhash (about a minute; prepare again).

The file holds signatures, never keys. It is still kept `0600` and ignored by git.

Exit codes: `0` confirmed, `1` refused or failed (nothing moved, or a failure
the chain reported), `2` sent but not confirmed in time, `3` bad usage. On `2`
run `verify`; the transaction is never sent a second time by the tool.

Expected last lines:

```text
sent  <signature>
confirmed  slot <n>  https://explorer.solana.com/tx/<signature>?cluster=devnet
{"confirmed":true,"explorer":"...","network":"devnet","signature":"<signature>","slot":<n>,"status":"confirmed"}
```

Check on chain:

```bash
./demo-wallet verify -signature <signature>
```

## 3. The unlisted token

The authority creates a new token (no freeze authority) and sends part of it to
the demo wallet. The token's address is a new key that signs this one
transaction and is discarded. The mint authority, who can still mint more of
the token, is the authority wallet itself.

```bash
./demo-wallet prepare token -authority <AUTHORITY_ADDRESS> -decimals 6 -supply 1000000 -amount 1000 -out token.prepared.json
./demo-wallet sign   -in token.prepared.json -keypair ~/.config/chaintax-demo/wallet-b.json
./demo-wallet submit -in token.prepared.json
./demo-wallet verify -signature <signature>
```

The recipient defaults to the demo wallet. The new mint is printed by `prepare`.
The app should show it without a price (`no_price`, `unsupported_asset`).

## 4. Record the fixtures (#011, #012, #012b)

Run the API on Devnet with your RPC, then record. `capture-fixtures` writes
nothing unless the history holds the swap, Circle's USDC, an unlisted token and
a priced event, and every page replays from its raw bodies.

```bash
cd api
CHAINTAX_SOLANA_NETWORK=devnet go run ./cmd/chaintax-api &      # RPC from your .env
go run ./cmd/capture-fixtures                                   # reads docs/demo-wallet.json
go test ./cmd/capture-fixtures -run Recorded -v                 # must PASS, not SKIP
```

It writes `api/testdata/devnet-demo/`: `pages/` (as served), `raw/` (the bodies
they cite, by SHA-256), and `manifest.json` (every signature, slot, explorer
link, and the sha256 of every file). Exit `2` means the wallet does not have the
history yet; nothing was written. Review the files before committing: they are
public chain data and contain no keys, but the tool also rejects a body that
mentions an API key.

Replay by hand:

```bash
cd api && go run ./cmd/replay -raw testdata/devnet-demo/raw testdata/devnet-demo/pages/*.json
```

## 5. Circuit Breaker transfer to the demo wallet

The `circuit-breaker` repository already has a scenario that asks for a
transfer, gets it authorized, anchors it, sends it and checks both anchors. It
takes the destination from `DEMO_DESTINATION`, and `DEMO_NO_ANALYST=1` leaves the
LLM analyst out when no Gemini key is set (the script says so on screen). It
needs the gateway and executor keys of that repository's own `.env`; they stay
there.

```bash
cd ../circuit-breaker
env DEMO_DESTINATION=<DEMO_WALLET_ADDRESS> DEMO_NO_ANALYST=1 scripts/demo.sh s1
cat data/demo/s1/last          # the decision id
```

An older decision cannot be reused: each one is executed at most once, and its
approval lasts about two minutes. Make a new one.

Then export the bundle (no key, no network) and check it here:

```bash
# in circuit-breaker
set -a; . ./.env; set +a
CB_DB=data/demo/s1/cb.db go run ./cmd/cbctl export --decision <decision id> --out /tmp/bundle.json

# in ChainTax/api, with the API running on devnet
curl -s "http://localhost:8080/v1/wallets/<DEMO_WALLET_ADDRESS>/events?limit=20" > /tmp/page.json
CHAINTAX_ANCHOR_RPC_URL=<devnet rpc> go run ./cmd/verify-bundle -online \
  -gateway <CB_ANCHOR_PUBKEY> -page /tmp/page.json /tmp/bundle.json
```

The output keeps the report and adds `proof`, one entry per operation. The
level is `proven` only if all of these hold, and `reference` otherwise:

- the bundle verifies and its anchor is found on chain (so not offline),
- the Circuit Breaker recorded the transfer as `CONFIRMED`,
- that transfer's signature is a successful transaction in the saved page,
- the page and the bundle are on the same network.

Nothing else sets `proven`: not the bundle's own claims, not the page's.

The run of 12/12/2026 is recorded in `api/testdata/devnet-demo-cb/` (the bundle,
the anchor transaction it was checked against, and the result), and
`cmd/verify-bundle/recorded_test.go` reproduces the `proven` from it without
the network.

## Troubleshooting

| Message | Meaning |
|---------|---------|
| `not Devnet` / `it could not be asked` | The RPC is not Devnet, or did not answer. The tools fail closed. Check the URL. |
| `set CHAINTAX_SOLANA_DEVNET_RPC_URL` | No Devnet URL in the environment or `.env`. Mainnet variables are ignored on purpose. |
| `chmod 600` | The key file is readable by others. Run `chmod 600 <file>`. |
| `git working tree` | The key is inside a repository. Move it out. |
| `blockhash expired` | Too slow. Run `prepare` again and sign again. |
| `not confirmed in time` (exit 2) | It may still land. Run `verify -signature`; do not send again. |
| `wallet b ... must hold at least` | Fund B with Devnet USDC at the Circle faucet. |
| `capture-fixtures` exit 2 | The wallet lacks part of the history; the message names which. |
| `RPC 429` | The public RPC rate-limits. Use your own Devnet RPC. |

## What is verified, and how

| Kind | What it proves | Where |
|------|----------------|-------|
| Unit tests with a fake JSON-RPC | The tools' guards and flows. Not Devnet. | `tools/demo-wallet`, `api/cmd/capture-fixtures`, `api/cmd/verify-bundle` |
| Read-only calls to real Devnet | The tools reach Devnet and read it. No transaction. | `demo-wallet info` |
| End to end with the real demo wallet | The swap, token and Circuit Breaker transfer happened on Devnet and the app reads them. | Only after the owner runs sections 1 to 5; `TestRecordedDevnetFixtures` skips until then |
