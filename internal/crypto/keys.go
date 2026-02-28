// Package crypto provides Bitcoin key generation, address derivation,
// and WIF encoding/decoding using secp256k1.
package crypto

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
)

// KeyPair holds a generated Bitcoin key pair and its derived address.
type KeyPair struct {
	PrivateKey   *btcec.PrivateKey
	PublicKey     *btcec.PublicKey
	WIF          string
	PublicKeyHex string
	Address      string
}

// AddressInfo holds information derived from a WIF private key.
type AddressInfo struct {
	PublicKeyHex string
	Address      string
	Network      string
}

// GenerateKeyPair creates a new secp256k1 key pair and derives a P2PKH address.
func GenerateKeyPair(testnet bool) (*KeyPair, error) {
	privKey, err := btcec.NewPrivateKey()
	if err != nil {
		return nil, fmt.Errorf("generating private key: %w", err)
	}

	net := MainNetParams()
	if testnet {
		net = TestNet3Params()
	}

	wif, err := btcutil.NewWIF(privKey, net, true)
	if err != nil {
		return nil, fmt.Errorf("creating WIF: %w", err)
	}

	pubKey := privKey.PubKey()
	address, err := P2PKHAddress(pubKey, net)
	if err != nil {
		return nil, fmt.Errorf("deriving address: %w", err)
	}

	pubKeyBytes := pubKey.SerializeCompressed()

	return &KeyPair{
		PrivateKey:   privKey,
		PublicKey:     pubKey,
		WIF:          wif.String(),
		PublicKeyHex: fmt.Sprintf("%x", pubKeyBytes),
		Address:      address,
	}, nil
}

// DeriveFromWIF decodes a WIF string and derives the public key and P2PKH address.
func DeriveFromWIF(wifStr string) (*AddressInfo, error) {
	wif, err := DecodeWIF(wifStr)
	if err != nil {
		return nil, err
	}

	var net *chaincfg.Params
	var networkName string
	if wif.IsForNet(&chaincfg.MainNetParams) {
		net = MainNetParams()
		networkName = "mainnet"
	} else if wif.IsForNet(&chaincfg.TestNet3Params) {
		net = TestNet3Params()
		networkName = "testnet"
	} else {
		return nil, errors.New("unknown network for WIF key")
	}

	pubKey := wif.PrivKey.PubKey()
	address, err := P2PKHAddress(pubKey, net)
	if err != nil {
		return nil, fmt.Errorf("deriving address: %w", err)
	}

	pubKeyBytes := pubKey.SerializeCompressed()

	return &AddressInfo{
		PublicKeyHex: fmt.Sprintf("%x", pubKeyBytes),
		Address:      address,
		Network:      networkName,
	}, nil
}

// DecodeWIF decodes a WIF-encoded private key string.
func DecodeWIF(wifStr string) (*btcutil.WIF, error) {
	wif, err := btcutil.DecodeWIF(wifStr)
	if err != nil {
		return nil, fmt.Errorf("decoding WIF: %w", err)
	}
	return wif, nil
}

// EncodeWIF encodes a private key as WIF for the given network.
func EncodeWIF(privKey *btcec.PrivateKey, testnet bool, compressed bool) (string, error) {
	net := MainNetParams()
	if testnet {
		net = TestNet3Params()
	}
	wif, err := btcutil.NewWIF(privKey, net, compressed)
	if err != nil {
		return "", fmt.Errorf("encoding WIF: %w", err)
	}
	return wif.String(), nil
}

// P2PKHAddress derives a Pay-to-Public-Key-Hash address from a public key.
func P2PKHAddress(pubKey *btcec.PublicKey, net *chaincfg.Params) (string, error) {
	pubKeyHash := btcutil.Hash160(pubKey.SerializeCompressed())
	addr, err := btcutil.NewAddressPubKeyHash(pubKeyHash, net)
	if err != nil {
		return "", fmt.Errorf("creating P2PKH address: %w", err)
	}
	return addr.EncodeAddress(), nil
}

// ValidatePrivateKey checks if raw bytes represent a valid secp256k1 private key.
// The key must be exactly 32 bytes and in the range [1, N-1] where N is the
// curve order. Values >= N are rejected because btcec silently reduces them
// mod N, which would give the caller a different key than they intended.
func ValidatePrivateKey(keyBytes []byte) bool {
	if len(keyBytes) != 32 {
		return false
	}
	keyInt := new(big.Int).SetBytes(keyBytes)
	// Key must be >= 1 (zero is invalid)
	if keyInt.Sign() == 0 {
		return false
	}
	// Key must be < N (the secp256k1 curve order)
	curveOrder := btcec.S256().N
	if keyInt.Cmp(curveOrder) >= 0 {
		return false
	}
	return true
}

// ValidatePublicKey checks if raw bytes represent a valid secp256k1 public key.
func ValidatePublicKey(keyBytes []byte) bool {
	_, err := btcec.ParsePubKey(keyBytes)
	return err == nil
}

// ValidateAddress checks if a string is a valid Bitcoin address for the given network.
func ValidateAddress(address string, testnet bool) bool {
	net := MainNetParams()
	if testnet {
		net = TestNet3Params()
	}
	_, err := btcutil.DecodeAddress(address, net)
	return err == nil
}

// GenerateRandomBytes returns cryptographically secure random bytes.
func GenerateRandomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	if err != nil {
		return nil, fmt.Errorf("generating random bytes: %w", err)
	}
	return b, nil
}

// MainNetParams returns the Bitcoin mainnet chain configuration.
func MainNetParams() *chaincfg.Params {
	return &chaincfg.MainNetParams
}

// TestNet3Params returns the Bitcoin testnet3 chain configuration.
func TestNet3Params() *chaincfg.Params {
	return &chaincfg.TestNet3Params
}
