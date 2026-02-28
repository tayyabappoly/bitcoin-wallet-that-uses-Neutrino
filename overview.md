# BTCWallet Overview

A command-line Bitcoin wallet written in Go. Generates keys, tracks balances, and sends transactions — all without a full node. Uses Neutrino (BIP 157/158) to connect directly to the Bitcoin P2P network.

## How It Works

```
┌─────────────────────────────────────────────────────┐
│                    CLI (Cobra)                       │
│  init · generate · list · balance · sync · send ... │
└────────────────────────┬────────────────────────────┘
                         │
         ┌───────────────┼───────────────┐
         ▼               ▼               ▼
   ┌──────────┐   ┌────────────┐   ┌──────────┐
   │  Wallet  │   │  Network   │   │    Tx    │
   │ Storage  │   │ (Neutrino) │   │ Builder  │
   └──────────┘   └─────┬──────┘   └──────────┘
                        │
         ┌──────────────┼──────────────┐
         ▼              ▼              ▼
   ┌──────────┐  ┌───────────┐  ┌───────────┐
   │UTXO Index│  │  TX Index │  │    Fee    │
   │ (bbolt)  │  │  (bbolt)  │  │ Estimator │
   └──────────┘  └───────────┘  └───────────┘
                        │
                        ▼
              Bitcoin P2P Network
```

### Key Management (`internal/crypto` + `internal/wallet`)

The wallet stores keys in `~/.btcwallet/wallet.json` (file permission 0600). Each key entry contains a WIF-encoded private key, the derived P2PKH address, a user label, and a cached balance.

- Keys are secp256k1 key pairs generated with `crypto/rand`
- Addresses are standard P2PKH (Base58Check-encoded, starting with `1` on mainnet, `m`/`n` on testnet)
- WIF (Wallet Import Format) is used for private key import/export

### Network Layer (`internal/network`)

Instead of calling a public API or running a full node (~600 GB), the wallet runs a **Neutrino light client** that connects to Bitcoin peers over P2P:

1. **Block headers** (~80 bytes each) — downloaded to verify the chain (~75 MB total)
2. **Compact block filters** (BIP 158) — a small GCS filter per block (~4 MB total) that summarizes which scripts appear in that block

**Scanning flow:**

For each block in the chain, the wallet checks: "does this block's filter match any of my addresses?" Most blocks don't match — skip them (no download needed). For the rare blocks that do match, it downloads the full block and extracts the relevant transactions.

This gives full-node-level privacy (peers don't learn which addresses you're watching) at a fraction of the storage cost.

**Local databases (bbolt):**

- **UTXO Index** — tracks unspent outputs per address. Updated in real-time as blocks are scanned. Supports rollback for chain reorganizations via undo entries per block height.
- **TX Index** — stores full transaction details for wallet-related transactions only. Lookup by txid.
- **Fee Estimator** — analyzes the last 6 blocks to estimate fee rates. Computes average sat/vB from coinbase rewards minus block subsidy, cached for 10 minutes.
- **Sync Height** — persisted so subsequent runs only scan new blocks (seconds instead of hours).

### Transaction Building (`internal/tx`)

Transactions are P2PKH (Pay-to-Public-Key-Hash):

1. **Coin selection** — largest-first UTXO selection to cover amount + fees
2. **Fee estimation** — `estimatedSize = 10 + (148 × inputs) + (34 × outputs)` bytes, multiplied by fee rate (sat/vB)
3. **Change handling** — excess goes back to the sender's address (skipped if below 546 sat dust threshold)
4. **Signing** — each input signed with ECDSA (SIGHASH_ALL)
5. **Broadcasting** — raw transaction sent to peers via P2P (no third-party API)

## CLI Commands

| Command | Description |
|---------|-------------|
| `btcwallet init` | Create a new wallet (mainnet or testnet) |
| `btcwallet generate [-l label]` | Generate a new address |
| `btcwallet list` | List all addresses with balances |
| `btcwallet balance [address]` | Check balance (single or all) |
| `btcwallet sync` | Sync all balances from network |
| `btcwallet utxos [address]` | List unspent outputs |
| `btcwallet tx <txid>` | Show transaction details |
| `btcwallet send <to> <amount>` | Send BTC (supports `--fee-rate`, `--from`, `--no-broadcast`) |
| `btcwallet fees` | Show current fee rate estimates |
| `btcwallet address <WIF>` | Derive address from a WIF key (no wallet needed) |
| `btcwallet import <WIF>` | Import a private key |
| `btcwallet export [address]` | Export private key(s) |

Global flag: `--testnet` to use Bitcoin testnet.

## Project Structure

```
btcwal/
├── cmd/btcwallet/
│   ├── main.go                 # Entry point
│   └── commands/
│       ├── root.go             # Cobra setup, initChainBackend helper
│       ├── init.go             # Wallet creation
│       ├── generate.go         # Key generation
│       ├── list.go             # Address listing
│       ├── balance.go          # Balance queries
│       ├── sync.go             # Balance sync
│       ├── utxos.go            # UTXO listing
│       ├── txcmd.go            # Transaction details
│       ├── send.go             # Transaction sending
│       ├── fees.go             # Fee estimates
│       ├── importkey.go        # Key import
│       ├── export.go           # Key export
│       └── qr.go              # QR code display
├── internal/
│   ├── crypto/
│   │   └── keys.go             # Key generation, WIF, address derivation
│   ├── wallet/
│   │   └── wallet.go           # Wallet storage and key management
│   ├── network/
│   │   ├── backend.go          # Shared types (UTXO, Transaction, etc.)
│   │   ├── neutrino.go         # P2P light client
│   │   ├── utxoindex.go        # Local UTXO database
│   │   ├── txindex.go          # Local transaction database
│   │   └── feeestimator.go     # Block-based fee estimation
│   └── tx/
│       └── builder.go          # Transaction construction and signing
├── go.mod
└── go.sum
```

## Trade-offs

- **First sync** downloads headers + filters (~85 MB) and scans all blocks (~2 hours). Subsequent syncs take seconds.
- **No mempool visibility** — balances only update once transactions are mined (confirmed).
- **Transaction lookup** is limited to wallet-related transactions (only those touching watched addresses are indexed).
- **Fee estimation** is approximate — derived from recent block fee rates, not the live mempool.
- **P2PKH only** — does not support SegWit (P2WPKH/P2WSH) or Taproot (P2TR) address types.
