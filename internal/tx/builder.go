// Package tx provides P2PKH transaction building and signing for Bitcoin.
package tx

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

// UTXO represents an unspent transaction output.
type UTXO struct {
	TxID   string // Transaction hash in big-endian hex (as displayed by block explorers)
	Vout   uint32 // Output index
	Amount int64  // Amount in satoshis
}

// ReverseTxIDBytes converts a big-endian hex txid (display format) to
// the little-endian byte order used in Bitcoin's wire format.
func ReverseTxIDBytes(txidHex string) ([]byte, error) {
	decoded, err := hex.DecodeString(txidHex)
	if err != nil {
		return nil, fmt.Errorf("decoding txid hex: %w", err)
	}
	if len(decoded) != 32 {
		return nil, fmt.Errorf("txid must be 32 bytes, got %d", len(decoded))
	}
	// Reverse for little-endian wire format
	for i, j := 0, len(decoded)-1; i < j; i, j = i+1, j-1 {
		decoded[i], decoded[j] = decoded[j], decoded[i]
	}
	return decoded, nil
}

// BuildParams holds parameters for building a P2PKH transaction.
type BuildParams struct {
	PrivateKey    *btcec.PrivateKey
	UTXOs         []UTXO
	ToAddress     string // Recipient address
	Amount        int64  // Amount to send in satoshis
	FeeRate       int64  // Fee rate in satoshis per virtual byte
	ChangeAddress string // Address for change output
	Testnet       bool
}

// SignedTx holds the result of a built and signed transaction.
type SignedTx struct {
	RawTx      []byte // Serialized raw transaction
	TxID       string // Transaction ID (hash)
	Size       int    // Transaction size in bytes
	Fee        int64  // Total fee paid
	NumInputs  int
	NumOutputs int
}

// P2PKH overhead estimates (in bytes) for fee calculation.
const (
	// Base transaction overhead: version(4) + locktime(4) + input count(1) + output count(1)
	baseTxSize = 10
	// Per-input size: prevhash(32) + previndex(4) + sequence(4) + scriptsig length(1) + scriptsig(~107)
	inputSize = 148
	// Per-output size: value(8) + scriptpubkey length(1) + scriptpubkey(25)
	outputSize = 34
	// Maximum standard transaction size (100KB)
	maxStandardTxSize = 100000
)

// EstimateTxSize estimates the size of a P2PKH transaction.
func EstimateTxSize(numInputs, numOutputs int) int {
	return baseTxSize + (numInputs * inputSize) + (numOutputs * outputSize)
}

// EstimateFee estimates the fee for a P2PKH transaction at the given fee rate.
func EstimateFee(numInputs, numOutputs int, feeRate int64) int64 {
	size := EstimateTxSize(numInputs, numOutputs)
	return int64(size) * feeRate
}

// SelectUTXOs selects UTXOs to cover the target amount plus estimated fee.
// Uses a simple largest-first strategy.
func SelectUTXOs(utxos []UTXO, targetAmount int64, feeRate int64) (selected []UTXO, totalIn int64, fee int64, err error) {
	if len(utxos) == 0 {
		return nil, 0, 0, errors.New("no UTXOs available")
	}
	for _, utxo := range utxos {
		if utxo.Amount <= 0 {
			return nil, 0, 0, fmt.Errorf("invalid UTXO amount: %d", utxo.Amount)
		}
	}

	// Sort UTXOs by amount descending (largest first)
	sorted := make([]UTXO, len(utxos))
	copy(sorted, utxos)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Amount > sorted[j].Amount
	})

	selected = make([]UTXO, 0)
	totalIn = 0

	for _, utxo := range sorted {
		selected = append(selected, utxo)
		totalIn += utxo.Amount

		// Estimate fee with current number of inputs and 2 outputs (recipient + change)
		fee = EstimateFee(len(selected), 2, feeRate)

		if totalIn >= targetAmount+fee {
			return selected, totalIn, fee, nil
		}
	}

	// Check if we can cover amount with just 1 output (no change) and lower fee
	fee = EstimateFee(len(selected), 1, feeRate)
	if totalIn >= targetAmount+fee {
		return selected, totalIn, fee, nil
	}

	return nil, 0, 0, fmt.Errorf(
		"insufficient funds: have %d sat, need %d sat (amount) + %d sat (fee)",
		totalIn, targetAmount, fee,
	)
}

// BuildAndSignP2PKH builds and signs a P2PKH transaction.
func BuildAndSignP2PKH(params BuildParams) (*SignedTx, error) {
	if params.PrivateKey == nil {
		return nil, errors.New("private key is required")
	}
	if len(params.UTXOs) == 0 {
		return nil, errors.New("at least one UTXO is required")
	}
	if params.Amount <= 0 {
		return nil, errors.New("amount must be positive")
	}
	if params.FeeRate <= 0 {
		return nil, errors.New("fee rate must be positive")
	}

	net := &chaincfg.MainNetParams
	if params.Testnet {
		net = &chaincfg.TestNet3Params
	}

	// Validate recipient address
	toAddr, err := btcutil.DecodeAddress(params.ToAddress, net)
	if err != nil {
		return nil, fmt.Errorf("invalid recipient address: %w", err)
	}

	// Select UTXOs
	selectedUTXOs, totalIn, estimatedFee, err := SelectUTXOs(params.UTXOs, params.Amount, params.FeeRate)
	if err != nil {
		return nil, fmt.Errorf("selecting UTXOs: %w", err)
	}

	// Create the transaction
	msgTx := wire.NewMsgTx(wire.TxVersion)

	// Add inputs
	for _, utxo := range selectedUTXOs {
		txidBytes, err := ReverseTxIDBytes(utxo.TxID)
		if err != nil {
			return nil, fmt.Errorf("parsing UTXO txid: %w", err)
		}
		hash, err := chainhash.NewHash(txidBytes)
		if err != nil {
			return nil, fmt.Errorf("creating hash from txid: %w", err)
		}
		outpoint := wire.NewOutPoint(hash, utxo.Vout)
		txIn := wire.NewTxIn(outpoint, nil, nil)
		txIn.Sequence = 0xffffffff
		msgTx.AddTxIn(txIn)
	}

	// Create recipient output
	toScript, err := txscript.PayToAddrScript(toAddr)
	if err != nil {
		return nil, fmt.Errorf("creating recipient script: %w", err)
	}
	msgTx.AddTxOut(wire.NewTxOut(params.Amount, toScript))

	// Calculate change
	change := totalIn - params.Amount - estimatedFee
	if change < 0 {
		return nil, fmt.Errorf("negative change: %d", change)
	}

	// Add change output if it's worth it (dust threshold ~546 sat)
	const dustThreshold = 546
	if change >= dustThreshold {
		changeAddr, err := btcutil.DecodeAddress(params.ChangeAddress, net)
		if err != nil {
			return nil, fmt.Errorf("invalid change address: %w", err)
		}
		changeScript, err := txscript.PayToAddrScript(changeAddr)
		if err != nil {
			return nil, fmt.Errorf("creating change script: %w", err)
		}
		msgTx.AddTxOut(wire.NewTxOut(change, changeScript))
	} else {
		// Add dust to fee
		estimatedFee += change
		change = 0
	}

	// Sign each input
	pubKey := params.PrivateKey.PubKey()
	pubKeyHash := btcutil.Hash160(pubKey.SerializeCompressed())
	senderAddr, err := btcutil.NewAddressPubKeyHash(pubKeyHash, net)
	if err != nil {
		return nil, fmt.Errorf("creating sender address: %w", err)
	}
	senderScript, err := txscript.PayToAddrScript(senderAddr)
	if err != nil {
		return nil, fmt.Errorf("creating sender script: %w", err)
	}

	for i := range selectedUTXOs {
		sigScript, err := txscript.SignatureScript(
			msgTx,
			i,
			senderScript,
			txscript.SigHashAll,
			params.PrivateKey,
			true, // compressed
		)
		if err != nil {
			return nil, fmt.Errorf("signing input %d: %w", i, err)
		}
		msgTx.TxIn[i].SignatureScript = sigScript
	}

	// Serialize
	var buf bytes.Buffer
	if err := msgTx.Serialize(&buf); err != nil {
		return nil, fmt.Errorf("serializing transaction: %w", err)
	}
	rawTx := buf.Bytes()

	// Check maximum standard transaction size
	if len(rawTx) > maxStandardTxSize {
		return nil, fmt.Errorf("transaction size %d bytes exceeds %d byte standard limit", len(rawTx), maxStandardTxSize)
	}

	// Recalculate actual fee based on actual size
	actualFee := totalIn - params.Amount
	if change > 0 {
		actualFee -= change
	}

	// Verify the effective fee rate meets the requested rate.
	// Actual signatures can vary by 1-2 bytes vs estimates.
	effectiveRate := actualFee / int64(len(rawTx))
	if effectiveRate < params.FeeRate {
		return nil, fmt.Errorf(
			"effective fee rate %d sat/B is below requested %d sat/B (actual size %d bytes, fee %d sat); consider using a slightly higher fee rate",
			effectiveRate, params.FeeRate, len(rawTx), actualFee,
		)
	}

	return &SignedTx{
		RawTx:      rawTx,
		TxID:       msgTx.TxHash().String(),
		Size:       len(rawTx),
		Fee:        actualFee,
		NumInputs:  len(msgTx.TxIn),
		NumOutputs: len(msgTx.TxOut),
	}, nil
}
