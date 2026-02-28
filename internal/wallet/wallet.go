// Package wallet provides wallet storage and private key management.
package wallet

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/user/btcwallet/internal/crypto"
)

const (
	walletDir  = ".btcwallet"
	walletFile = "wallet.json"
)

// KeyEntry represents a stored key pair in the wallet.
type KeyEntry struct {
	PrivateKeyWIF string `json:"private_key_wif"`
	Address       string `json:"address"`
	PublicKeyHex  string `json:"public_key_hex"`
	Label         string `json:"label"`
	CreatedAt     string `json:"created_at"`
	// Cached balance info (updated on sync)
	BalanceSat    int64 `json:"balance_sat"`
	BalanceConfSat int64 `json:"balance_confirmed_sat"`
}

// WalletData represents the serialized wallet on disk.
type WalletData struct {
	Version        int        `json:"version"`
	Network        string     `json:"network"` // "mainnet" or "testnet"
	Keys           []KeyEntry `json:"keys"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
	BirthdayHeight int32      `json:"birthday_height,omitempty"`
	BTCPrice       float64    `json:"btc_price,omitempty"` // manually set price per 1 BTC (e.g. USD)
}

// Wallet provides operations on the wallet store.
type Wallet struct {
	data     WalletData
	filePath string
}

// WalletDir returns the wallet directory path.
func WalletDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home directory: %w", err)
	}
	return filepath.Join(home, walletDir), nil
}

// walletFilePath returns the full path to the wallet file.
func walletFilePath() (string, error) {
	dir, err := WalletDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, walletFile), nil
}

// Exists checks if a wallet already exists on disk.
func Exists() (bool, error) {
	fp, err := walletFilePath()
	if err != nil {
		return false, err
	}
	_, err = os.Stat(fp)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Create initializes a new wallet for the given network.
func Create(network string) (*Wallet, error) {
	if network != "mainnet" && network != "testnet" {
		return nil, fmt.Errorf("invalid network: %s (must be mainnet or testnet)", network)
	}

	exists, err := Exists()
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("wallet already exists; use 'load' to open it")
	}

	fp, err := walletFilePath()
	if err != nil {
		return nil, err
	}

	// Create directory
	dir := filepath.Dir(fp)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("creating wallet directory: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	w := &Wallet{
		data: WalletData{
			Version:   1,
			Network:   network,
			Keys:      []KeyEntry{},
			CreatedAt: now,
			UpdatedAt: now,
		},
		filePath: fp,
	}

	if err := w.save(); err != nil {
		return nil, err
	}
	return w, nil
}

// Load reads the wallet from disk.
func Load() (*Wallet, error) {
	fp, err := walletFilePath()
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(fp)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("no wallet found; run 'btcwallet init' first")
		}
		return nil, fmt.Errorf("reading wallet file: %w", err)
	}

	var wd WalletData
	if err := json.Unmarshal(data, &wd); err != nil {
		return nil, fmt.Errorf("parsing wallet file: %w", err)
	}

	return &Wallet{data: wd, filePath: fp}, nil
}

// save writes the wallet to disk.
func (w *Wallet) save() error {
	w.data.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(w.data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling wallet: %w", err)
	}
	if err := os.WriteFile(w.filePath, data, 0600); err != nil {
		return fmt.Errorf("writing wallet file: %w", err)
	}
	return nil
}

// Network returns the wallet's network ("mainnet" or "testnet").
func (w *Wallet) Network() string {
	return w.data.Network
}

// IsTestnet returns true if the wallet is on testnet.
func (w *Wallet) IsTestnet() bool {
	return w.data.Network == "testnet"
}

// GenerateKey creates a new key pair and adds it to the wallet.
func (w *Wallet) GenerateKey(label string) (*KeyEntry, error) {
	kp, err := crypto.GenerateKeyPair(w.IsTestnet())
	if err != nil {
		return nil, fmt.Errorf("generating key pair: %w", err)
	}

	entry := KeyEntry{
		PrivateKeyWIF: kp.WIF,
		Address:       kp.Address,
		PublicKeyHex:  kp.PublicKeyHex,
		Label:         label,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	w.data.Keys = append(w.data.Keys, entry)
	if err := w.save(); err != nil {
		return nil, err
	}
	return &entry, nil
}

// ImportKey imports a WIF private key into the wallet.
func (w *Wallet) ImportKey(wifStr string, label string) (*KeyEntry, error) {
	info, err := crypto.DeriveFromWIF(wifStr)
	if err != nil {
		return nil, fmt.Errorf("invalid WIF key: %w", err)
	}

	// Check network match
	if (w.IsTestnet() && info.Network != "testnet") || (!w.IsTestnet() && info.Network != "mainnet") {
		return nil, fmt.Errorf("key is for %s but wallet is %s", info.Network, w.data.Network)
	}

	// Check for duplicate
	for _, k := range w.data.Keys {
		if k.Address == info.Address {
			return nil, fmt.Errorf("address %s already exists in wallet", info.Address)
		}
	}

	entry := KeyEntry{
		PrivateKeyWIF: wifStr,
		Address:       info.Address,
		PublicKeyHex:  info.PublicKeyHex,
		Label:         label,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	w.data.Keys = append(w.data.Keys, entry)
	if err := w.save(); err != nil {
		return nil, err
	}
	return &entry, nil
}

// ExportKey returns the WIF private key for the given address.
func (w *Wallet) ExportKey(address string) (string, error) {
	for _, k := range w.data.Keys {
		if k.Address == address {
			return k.PrivateKeyWIF, nil
		}
	}
	return "", fmt.Errorf("address %s not found in wallet", address)
}

// ExportAllKeys returns all WIF private keys with their addresses.
func (w *Wallet) ExportAllKeys() []KeyEntry {
	result := make([]KeyEntry, len(w.data.Keys))
	copy(result, w.data.Keys)
	return result
}

// ListKeys returns all key entries (without private keys exposed in output).
func (w *Wallet) ListKeys() []KeyEntry {
	return w.data.Keys
}

// GetKey returns the key entry for a given address.
func (w *Wallet) GetKey(address string) (*KeyEntry, error) {
	for i := range w.data.Keys {
		if w.data.Keys[i].Address == address {
			return &w.data.Keys[i], nil
		}
	}
	return nil, fmt.Errorf("address %s not found in wallet", address)
}

// UpdateBalance updates the cached balance for an address.
func (w *Wallet) UpdateBalance(address string, confirmed, total int64) error {
	for i := range w.data.Keys {
		if w.data.Keys[i].Address == address {
			w.data.Keys[i].BalanceConfSat = confirmed
			w.data.Keys[i].BalanceSat = total
			return w.save()
		}
	}
	return fmt.Errorf("address %s not found in wallet", address)
}

// TotalBalance returns the total balance across all addresses.
func (w *Wallet) TotalBalance() (confirmed, total int64) {
	for _, k := range w.data.Keys {
		confirmed += k.BalanceConfSat
		total += k.BalanceSat
	}
	return
}

// SetBTCPrice sets the manual BTC price (per 1 BTC) and saves.
func (w *Wallet) SetBTCPrice(price float64) error {
	w.data.BTCPrice = price
	return w.save()
}

// BTCPrice returns the stored BTC price. Returns 0 if not set.
func (w *Wallet) BTCPrice() float64 {
	return w.data.BTCPrice
}

// AddressCount returns the number of addresses in the wallet.
func (w *Wallet) AddressCount() int {
	return len(w.data.Keys)
}

// NeutrinoDataDir returns the directory for Neutrino chain data.
func NeutrinoDataDir() (string, error) {
	dir, err := WalletDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "neutrino"), nil
}

// Addresses returns all addresses in the wallet.
func (w *Wallet) Addresses() []string {
	addrs := make([]string, len(w.data.Keys))
	for i, k := range w.data.Keys {
		addrs[i] = k.Address
	}
	return addrs
}
