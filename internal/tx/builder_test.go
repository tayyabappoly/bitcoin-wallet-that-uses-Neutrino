package tx

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
)

func TestEstimateTxSize(t *testing.T) {
	tests := []struct {
		inputs   int
		outputs  int
		expected int
	}{
		{1, 1, 10 + 148 + 34},
		{1, 2, 10 + 148 + 68},
		{2, 2, 10 + 296 + 68},
		{3, 2, 10 + 444 + 68},
	}

	for _, tt := range tests {
		size := EstimateTxSize(tt.inputs, tt.outputs)
		if size != tt.expected {
			t.Errorf("EstimateTxSize(%d, %d) = %d, want %d",
				tt.inputs, tt.outputs, size, tt.expected)
		}
	}
}

func TestEstimateFee(t *testing.T) {
	// 1 input, 2 outputs at 10 sat/vbyte
	fee := EstimateFee(1, 2, 10)
	expectedSize := 10 + 148 + 68 // = 226
	if fee != int64(expectedSize)*10 {
		t.Errorf("EstimateFee(1, 2, 10) = %d, want %d", fee, expectedSize*10)
	}
}

// zeroTxID is a 64-char hex string representing a 32-byte zero hash.
var zeroTxID = strings.Repeat("00", 32)

func TestSelectUTXOs_SingleUTXO(t *testing.T) {
	utxos := []UTXO{
		{TxID: zeroTxID, Vout: 0, Amount: 100000},
	}

	selected, totalIn, fee, err := SelectUTXOs(utxos, 50000, 10)
	if err != nil {
		t.Fatalf("SelectUTXOs failed: %v", err)
	}
	if len(selected) != 1 {
		t.Errorf("expected 1 selected UTXO, got %d", len(selected))
	}
	if totalIn != 100000 {
		t.Errorf("expected totalIn 100000, got %d", totalIn)
	}
	if fee <= 0 {
		t.Error("fee should be positive")
	}
	if totalIn < 50000+fee {
		t.Error("total input should cover amount + fee")
	}
}

func TestSelectUTXOs_MultipleUTXOs(t *testing.T) {
	utxos := []UTXO{
		{TxID: zeroTxID, Vout: 0, Amount: 10000},
		{TxID: zeroTxID, Vout: 1, Amount: 20000},
		{TxID: zeroTxID, Vout: 2, Amount: 50000},
	}

	selected, totalIn, fee, err := SelectUTXOs(utxos, 60000, 1)
	if err != nil {
		t.Fatalf("SelectUTXOs failed: %v", err)
	}
	if totalIn < 60000+fee {
		t.Error("total input should cover amount + fee")
	}
	// Should select largest first: 50000, then 20000
	if len(selected) < 2 {
		t.Errorf("expected at least 2 selected UTXOs, got %d", len(selected))
	}
}

func TestSelectUTXOs_InsufficientFunds(t *testing.T) {
	utxos := []UTXO{
		{TxID: zeroTxID, Vout: 0, Amount: 1000},
	}

	_, _, _, err := SelectUTXOs(utxos, 100000, 10)
	if err == nil {
		t.Error("expected error for insufficient funds")
	}
}

func TestSelectUTXOs_Empty(t *testing.T) {
	_, _, _, err := SelectUTXOs(nil, 100000, 10)
	if err == nil {
		t.Error("expected error for empty UTXOs")
	}
}

const fakeTxIDHex = "a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2"

func TestBuildAndSignP2PKH(t *testing.T) {
	// Generate a test key pair
	privKey, err := btcec.NewPrivateKey()
	if err != nil {
		t.Fatalf("NewPrivateKey failed: %v", err)
	}

	net := &chaincfg.TestNet3Params

	// Derive sender address
	pubKeyHash := btcutil.Hash160(privKey.PubKey().SerializeCompressed())
	senderAddr, err := btcutil.NewAddressPubKeyHash(pubKeyHash, net)
	if err != nil {
		t.Fatalf("NewAddressPubKeyHash failed: %v", err)
	}

	utxos := []UTXO{
		{TxID: fakeTxIDHex, Vout: 0, Amount: 100000},
	}

	result, err := BuildAndSignP2PKH(BuildParams{
		PrivateKey:    privKey,
		UTXOs:         utxos,
		ToAddress:     senderAddr.EncodeAddress(), // send to self for testing
		Amount:        50000,
		FeeRate:       10,
		ChangeAddress: senderAddr.EncodeAddress(),
		Testnet:       true,
	})
	if err != nil {
		t.Fatalf("BuildAndSignP2PKH failed: %v", err)
	}

	if len(result.RawTx) == 0 {
		t.Error("raw transaction is empty")
	}
	if result.TxID == "" {
		t.Error("transaction ID is empty")
	}
	if result.Size <= 0 {
		t.Error("transaction size should be positive")
	}
	if result.Fee <= 0 {
		t.Error("fee should be positive")
	}
	if result.NumInputs != 1 {
		t.Errorf("expected 1 input, got %d", result.NumInputs)
	}
	if result.NumOutputs < 1 || result.NumOutputs > 2 {
		t.Errorf("expected 1-2 outputs, got %d", result.NumOutputs)
	}

	t.Logf("TxID: %s", result.TxID)
	t.Logf("Size: %d bytes", result.Size)
	t.Logf("Fee: %d sat", result.Fee)
	t.Logf("Raw: %s", hex.EncodeToString(result.RawTx))
}

func TestBuildAndSignP2PKH_DustChange(t *testing.T) {
	privKey, err := btcec.NewPrivateKey()
	if err != nil {
		t.Fatalf("NewPrivateKey failed: %v", err)
	}

	net := &chaincfg.TestNet3Params
	pubKeyHash := btcutil.Hash160(privKey.PubKey().SerializeCompressed())
	addr, err := btcutil.NewAddressPubKeyHash(pubKeyHash, net)
	if err != nil {
		t.Fatalf("NewAddressPubKeyHash failed: %v", err)
	}

	// With 1 input, 2 outputs, feeRate=10: fee = (10+148+68)*10 = 2260
	// UTXO=100000, amount=99000 => change = 100000 - 99000 - 2260 = -1260 (needs 1-output)
	// With 1 input, 1 output, feeRate=10: fee = (10+148+34)*10 = 1920
	// change = 100000 - 99000 - 1920 = -920 still negative
	// So let's use: UTXO=5000, amount=4200, feeRate=1
	// fee(1in,2out) = (10+148+68)*1 = 226 => change = 5000-4200-226 = 574 > 546 (not dust)
	// fee(1in,2out) at feeRate=2 => 452 => change = 5000-4200-452 = 348 < 546 (dust!)
	utxos := []UTXO{
		{TxID: fakeTxIDHex, Vout: 0, Amount: 5000},
	}

	result, err := BuildAndSignP2PKH(BuildParams{
		PrivateKey:    privKey,
		UTXOs:         utxos,
		ToAddress:     addr.EncodeAddress(),
		Amount:        4200,
		FeeRate:       2,
		ChangeAddress: addr.EncodeAddress(),
		Testnet:       true,
	})
	if err != nil {
		t.Fatalf("BuildAndSignP2PKH failed: %v", err)
	}

	// Change (348 sat) is below dust threshold (546 sat), so it should be absorbed into fee
	if result.NumOutputs != 1 {
		t.Errorf("expected 1 output (dust change absorbed), got %d outputs", result.NumOutputs)
	}
	// Fee should be the entire remainder: 5000 - 4200 = 800 sat
	if result.Fee != 800 {
		t.Errorf("expected fee 800 sat (amount + dust absorbed), got %d sat", result.Fee)
	}
}

func TestBuildAndSignP2PKH_Validation(t *testing.T) {
	privKey, _ := btcec.NewPrivateKey()

	tests := []struct {
		name   string
		params BuildParams
	}{
		{
			name:   "nil private key",
			params: BuildParams{UTXOs: []UTXO{{TxID: zeroTxID, Amount: 1000}}, Amount: 500, FeeRate: 1, ToAddress: "x", ChangeAddress: "x"},
		},
		{
			name:   "empty UTXOs",
			params: BuildParams{PrivateKey: privKey, Amount: 500, FeeRate: 1, ToAddress: "x", ChangeAddress: "x"},
		},
		{
			name:   "zero amount",
			params: BuildParams{PrivateKey: privKey, UTXOs: []UTXO{{TxID: zeroTxID, Amount: 1000}}, FeeRate: 1, ToAddress: "x", ChangeAddress: "x"},
		},
		{
			name:   "zero fee rate",
			params: BuildParams{PrivateKey: privKey, UTXOs: []UTXO{{TxID: zeroTxID, Amount: 1000}}, Amount: 500, ToAddress: "x", ChangeAddress: "x"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := BuildAndSignP2PKH(tt.params)
			if err == nil {
				t.Error("expected validation error")
			}
		})
	}
}

func TestReverseTxIDBytes(t *testing.T) {
	// Test with a known txid
	txid := "0102030405060708091011121314151617181920212223242526272829303132"
	reversed, err := ReverseTxIDBytes(txid)
	if err != nil {
		t.Fatalf("ReverseTxIDBytes failed: %v", err)
	}
	if len(reversed) != 32 {
		t.Fatalf("expected 32 bytes, got %d", len(reversed))
	}
	// First byte of reversed should be last byte of original
	if reversed[0] != 0x32 {
		t.Errorf("expected first byte 0x32, got 0x%02x", reversed[0])
	}
	if reversed[31] != 0x01 {
		t.Errorf("expected last byte 0x01, got 0x%02x", reversed[31])
	}

	// Test invalid hex
	_, err = ReverseTxIDBytes("not-hex")
	if err == nil {
		t.Error("expected error for invalid hex")
	}

	// Test wrong length
	_, err = ReverseTxIDBytes("0102")
	if err == nil {
		t.Error("expected error for wrong length")
	}
}

func TestSelectUTXOs_NegativeAmount(t *testing.T) {
	utxos := []UTXO{
		{TxID: zeroTxID, Vout: 0, Amount: -1000},
	}
	_, _, _, err := SelectUTXOs(utxos, 500, 1)
	if err == nil {
		t.Error("expected error for negative UTXO amount")
	}
}

func TestSelectUTXOs_ZeroAmount(t *testing.T) {
	utxos := []UTXO{
		{TxID: zeroTxID, Vout: 0, Amount: 0},
	}
	_, _, _, err := SelectUTXOs(utxos, 500, 1)
	if err == nil {
		t.Error("expected error for zero UTXO amount")
	}
}
