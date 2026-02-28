# btcwal

A lightweight, privacy-focused Bitcoin wallet for the command line. No full node required.

btcwal connects directly to the Bitcoin P2P network using **Neutrino** (BIP 157/158) — a light client protocol that lets you verify your own balances without trusting any third-party server and without revealing which addresses are yours.

```
$ ./btcwallet balance
```
```diff
+ Connecting to Bitcoin P2P network...
+ Scanning blocks: 938715 / 938715 (100.0%)
+ Fetching balances...
+ 1Cr8piduKAtvuPndV1JKfBbg4JSUebrbqD (default): 0.00002000 BTC (2,000 sats) ≈ $1.28
+ 1NUob51E5sYmVsutCp5SG4LeSwDjKFwBf3 (tayyab): 0.00005000 BTC (5,000 sats) ≈ $3.20
+ 1NXtcxjsAbCx8ERR4WMPKMB69XS4E1FPVz: 0.00005000 BTC (5,000 sats) ≈ $3.20
+
+ Total: 0.00012000 BTC (12,000 sats) ≈ $7.67
```

---

## Why Neutrino? (Privacy)

Most lightweight wallets work by sending your addresses to a remote server (like Electrum or a block explorer API) and asking "what's my balance?" — this means **that server knows exactly which addresses you own** and can link them together.

btcwal does none of that.

Instead, it uses **Neutrino** (BIP 157/158), which works like this:

1. **Downloads compact block filters** — tiny ~4 KB summaries of every block
2. **Checks filters locally** — your device decides which blocks *might* contain your transactions
3. **Downloads only matching blocks** — fetches the full block data only when needed

The result: **Bitcoin peers never learn which addresses you're watching.** You get the same privacy as running a full node, at a fraction of the storage (~500 MB vs ~600 GB).

| | btcwal (Neutrino) | Electrum / APIs | Full Node |
|---|---|---|---|
| **Privacy** | Peers don't know your addresses | Server sees everything | Full privacy |
| **Storage** | ~500 MB | ~0 | ~600 GB |
| **Trust** | Trustless (verify yourself) | Trust the server | Trustless |
| **First sync** | ~2 hours | Instant | Days |

---

## Getting Started

### Build

```bash
git clone https://github.com/your-username/btcwal.git
cd btcwal
go build ./cmd/btcwallet
```

### Create a wallet

```bash
./btcwallet init
```

This generates your first key pair and stores it locally at `~/.btcwallet/wallet.json` (permissions `0600` — only you can read it).

### Generate a new address

```bash
./btcwallet generate -l "savings"
```

### Check your balance

```bash
./btcwallet balance
```

On first run, btcwal syncs block headers and filters from the P2P network. Subsequent runs are fast (seconds).

---

## Commands

| Command | What it does | Example |
|---|---|---|
| `init` | Create a new wallet | `./btcwallet init` |
| `generate` | Generate a new address | `./btcwallet generate -l "label"` |
| `list` | List all your addresses | `./btcwallet list` |
| `balance` | Check balance | `./btcwallet balance` |
| `send` | Send Bitcoin | `./btcwallet send <address> <amount>` |
| `utxos` | List unspent outputs | `./btcwallet utxos` |
| `tx` | Show transaction details | `./btcwallet tx <txid>` |
| `fees` | Show current fee estimates | `./btcwallet fees` |
| `import` | Import a private key (WIF) | `./btcwallet import <wif> -l "label"` |
| `export` | Export private key(s) | `./btcwallet export <address>` |
| `qr` | Display address as QR code | `./btcwallet qr <address>` |
| `price` | Set/show BTC price for fiat display | `./btcwallet price 64000` |
| `sync` | Sync balances from the network | `./btcwallet sync` |

### Sending Bitcoin

```bash
# Basic send
./btcwallet send 1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa 0.001

# Choose fee rate (sat/vB)
./btcwallet send 1A1zP1... 0.001 --fee-rate 15

# Send from a specific address
./btcwallet send 1A1zP1... 0.001 --from 1Cr8pi...

# Build without broadcasting (inspect first)
./btcwallet send 1A1zP1... 0.001 --no-broadcast
```

### Testnet

Add `--testnet` to any command to use Bitcoin testnet:

```bash
./btcwallet init --testnet
./btcwallet balance --testnet
```

---

## How It Works

```
┌─────────────┐     P2P      ┌──────────────────┐
│  btcwallet  │◄────────────►│  Bitcoin Network  │
│   (you)     │  headers +   │   (peers)         │
│             │  filters     │                   │
└──────┬──────┘              └──────────────────┘
       │
       ▼
  ┌──────────┐
  │ Local DB │  wallet.json, utxos.db, txindex.db
  └──────────┘
```

1. **Keys** are generated locally using secp256k1 (same curve as Bitcoin). Private keys never leave your machine.
2. **Sync** connects to Bitcoin P2P peers, downloads block headers (~80 bytes each) and compact filters (~4 KB each), then scans for transactions matching your addresses — all locally.
3. **UTXOs** (unspent transaction outputs) are tracked in a local database with support for chain reorganization rollback.
4. **Transactions** are built and signed locally, then broadcast directly to peers. No middleman.

---

## Your Keys, Your Bitcoin

- Private keys are stored in `~/.btcwallet/wallet.json` with `0600` permissions
- Keys never leave your device — no cloud sync, no remote backup
- All verification happens locally against block headers
- Transactions are signed locally and broadcast directly to P2P peers
- **Back up your wallet file.** If you lose it, your Bitcoin is gone.

---

## Technical Details

- **Language:** Go
- **Address format:** P2PKH (addresses starting with `1`)
- **Crypto:** ECDSA / secp256k1 via [btcsuite](https://github.com/btcsuite/btcd)
- **Light client:** [Neutrino](https://github.com/lightninglabs/neutrino) (BIP 157/158)
- **Storage:** [bbolt](https://go.etcd.io/bbolt) embedded key-value database
- **Fee estimation:** Derived from last 6 confirmed blocks

---

## License

MIT
