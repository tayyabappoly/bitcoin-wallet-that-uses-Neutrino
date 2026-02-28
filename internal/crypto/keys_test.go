package crypto

import (
	"encoding/hex"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
)

func TestGenerateKeyPair_Mainnet(t *testing.T) {
	kp, err := GenerateKeyPair(false)
	if err != nil {
		t.Fatalf("GenerateKeyPair(mainnet) failed: %v", err)
	}
	if kp.PrivateKey == nil {
		t.Fatal("private key is nil")
	}
	if kp.PublicKey == nil {
		t.Fatal("public key is nil")
	}
	if kp.WIF == "" {
		t.Fatal("WIF is empty")
	}
	if kp.Address == "" {
		t.Fatal("address is empty")
	}
	// Mainnet P2PKH addresses start with '1'
	if kp.Address[0] != '1' {
		t.Errorf("expected mainnet address starting with '1', got %s", kp.Address)
	}
	// WIF compressed mainnet starts with 'K' or 'L'
	if kp.WIF[0] != 'K' && kp.WIF[0] != 'L' {
		t.Errorf("expected mainnet WIF starting with 'K' or 'L', got %c", kp.WIF[0])
	}
}

func TestGenerateKeyPair_Testnet(t *testing.T) {
	kp, err := GenerateKeyPair(true)
	if err != nil {
		t.Fatalf("GenerateKeyPair(testnet) failed: %v", err)
	}
	// Testnet P2PKH addresses start with 'm' or 'n'
	if kp.Address[0] != 'm' && kp.Address[0] != 'n' {
		t.Errorf("expected testnet address starting with 'm' or 'n', got %s", kp.Address)
	}
	// WIF compressed testnet starts with 'c'
	if kp.WIF[0] != 'c' {
		t.Errorf("expected testnet WIF starting with 'c', got %c", kp.WIF[0])
	}
}

func TestWIFRoundTrip(t *testing.T) {
	kp, err := GenerateKeyPair(false)
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	// Encode the private key as WIF
	wifStr, err := EncodeWIF(kp.PrivateKey, false, true)
	if err != nil {
		t.Fatalf("EncodeWIF failed: %v", err)
	}

	// Decode the WIF back
	wif, err := DecodeWIF(wifStr)
	if err != nil {
		t.Fatalf("DecodeWIF failed: %v", err)
	}

	// Verify the private key matches
	if !wif.PrivKey.Key.Equals(&kp.PrivateKey.Key) {
		t.Error("decoded private key does not match original")
	}
}

func TestDeriveFromWIF(t *testing.T) {
	kp, err := GenerateKeyPair(false)
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	info, err := DeriveFromWIF(kp.WIF)
	if err != nil {
		t.Fatalf("DeriveFromWIF failed: %v", err)
	}

	if info.Address != kp.Address {
		t.Errorf("address mismatch: got %s, want %s", info.Address, kp.Address)
	}
	if info.Network != "mainnet" {
		t.Errorf("network mismatch: got %s, want mainnet", info.Network)
	}
}

func TestValidatePrivateKey(t *testing.T) {
	kp, err := GenerateKeyPair(false)
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	keyBytes := kp.PrivateKey.Serialize()
	if !ValidatePrivateKey(keyBytes) {
		t.Error("valid private key reported as invalid")
	}

	// Zero bytes should be invalid
	if ValidatePrivateKey(make([]byte, 32)) {
		t.Error("zero key reported as valid")
	}

	// Wrong length should be invalid
	if ValidatePrivateKey(make([]byte, 16)) {
		t.Error("wrong length key reported as valid")
	}

	// secp256k1 curve order N (should be rejected because key must be < N)
	curveOrderN, _ := hex.DecodeString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364141")
	if ValidatePrivateKey(curveOrderN) {
		t.Error("curve order N reported as valid (should be invalid, key must be < N)")
	}

	// N+1 should also be invalid
	curveOrderNPlus1, _ := hex.DecodeString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364142")
	if ValidatePrivateKey(curveOrderNPlus1) {
		t.Error("N+1 reported as valid (should be invalid)")
	}

	// N-1 should be valid (largest valid key)
	curveOrderNMinus1, _ := hex.DecodeString("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEBAAEDCE6AF48A03BBFD25E8CD0364140")
	if !ValidatePrivateKey(curveOrderNMinus1) {
		t.Error("N-1 reported as invalid (should be the largest valid key)")
	}

	// All 0xFF bytes (much larger than N) should be invalid
	allFF := make([]byte, 32)
	for i := range allFF {
		allFF[i] = 0xFF
	}
	if ValidatePrivateKey(allFF) {
		t.Error("all-0xFF key reported as valid (should be > N)")
	}
}

func TestValidatePublicKey(t *testing.T) {
	kp, err := GenerateKeyPair(false)
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	compressed := kp.PublicKey.SerializeCompressed()
	if !ValidatePublicKey(compressed) {
		t.Error("valid compressed public key reported as invalid")
	}

	uncompressed := kp.PublicKey.SerializeUncompressed()
	if !ValidatePublicKey(uncompressed) {
		t.Error("valid uncompressed public key reported as invalid")
	}

	if ValidatePublicKey([]byte{0x00, 0x01, 0x02}) {
		t.Error("invalid public key reported as valid")
	}
}

func TestValidateAddress(t *testing.T) {
	kp, err := GenerateKeyPair(false)
	if err != nil {
		t.Fatalf("GenerateKeyPair failed: %v", err)
	}

	if !ValidateAddress(kp.Address, false) {
		t.Error("valid mainnet address reported as invalid")
	}

	if ValidateAddress("invalid-address", false) {
		t.Error("invalid address reported as valid")
	}

	tkp, err := GenerateKeyPair(true)
	if err != nil {
		t.Fatalf("GenerateKeyPair(testnet) failed: %v", err)
	}

	if !ValidateAddress(tkp.Address, true) {
		t.Error("valid testnet address reported as invalid")
	}
}

func TestP2PKHAddress_KnownVector(t *testing.T) {
	// Use a known private key to verify deterministic address derivation
	privKeyBytes, _ := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000001")

	kp1, err := deriveFromBytes(privKeyBytes, false)
	if err != nil {
		t.Fatalf("deriveFromBytes failed: %v", err)
	}
	kp2, err := deriveFromBytes(privKeyBytes, false)
	if err != nil {
		t.Fatalf("deriveFromBytes failed: %v", err)
	}

	if kp1 != kp2 {
		t.Errorf("deterministic derivation failed: %s != %s", kp1, kp2)
	}
}

// deriveFromBytes derives a P2PKH address from raw private key bytes.
func deriveFromBytes(privKeyBytes []byte, testnet bool) (string, error) {
	privKey, _ := btcec.PrivKeyFromBytes(privKeyBytes)
	net := MainNetParams()
	if testnet {
		net = TestNet3Params()
	}
	return P2PKHAddress(privKey.PubKey(), net)
}
