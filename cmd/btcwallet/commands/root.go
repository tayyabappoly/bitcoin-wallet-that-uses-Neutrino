// Package commands implements the CLI commands for btcwallet using cobra.
package commands

import (
	"fmt"
	"os"
	"strconv"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/crypto"
	"github.com/user/btcwallet/internal/network"
	"github.com/user/btcwallet/internal/wallet"
)

var testnetFlag bool

var rootCmd = &cobra.Command{
	Use:   "btcwallet",
	Short: "A Bitcoin CLI Wallet",
	Long: `
  ____  _______      __    _ _      _
 |  _ \|_   _\ \    / /_ _| | | ___| |_
 | |_) | | |  \ \/\/ / _  | | |/ _ \ __|
 |  _ <  | |   \    / (_| | | |  __/ |_
 |_| \_\ |_|    \/\/ \__,_|_|_|\___|\__|

  A command-line Bitcoin wallet for key management,
  balance lookups, and P2PKH transactions.
  Uses Neutrino (BIP 157/158) P2P light client for network operations.`,
}

var addressCmd = &cobra.Command{
	Use:   "address <WIF>",
	Short: "Derive address from a WIF private key",
	Args:  cobra.ExactArgs(1),
	RunE:  runAddress,
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&testnetFlag, "testnet", false, "Use Bitcoin testnet")
	rootCmd.AddCommand(addressCmd)
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, color.RedString("Error: %v", err))
		os.Exit(1)
	}
}

func runAddress(cmd *cobra.Command, args []string) error {
	wif := args[0]

	info, err := crypto.DeriveFromWIF(wif)
	if err != nil {
		return fmt.Errorf("deriving address: %w", err)
	}

	bold := color.New(color.Bold)
	green := color.New(color.FgGreen, color.Bold)

	fmt.Println()
	green.Println("  Address Info")
	fmt.Println("  ------------")
	fmt.Printf("  %s      %s\n", bold.Sprint("WIF:"), wif)
	fmt.Printf("  %s  %s\n", bold.Sprint("Pub Key:"), info.PublicKeyHex)
	fmt.Printf("  %s  %s\n", bold.Sprint("Address:"), info.Address)
	fmt.Printf("  %s  %s\n", bold.Sprint("Network:"), info.Network)
	fmt.Println()

	return nil
}

// formatBTC formats a satoshi amount as a BTC string with both units.
func formatBTC(sats int64) string {
	btc := float64(sats) / 1e8
	return fmt.Sprintf("%.8f BTC (%s sats)", btc, formatNumber(sats))
}

// initChainBackend creates and starts a Neutrino client, waiting for sync.
func initChainBackend(w *wallet.Wallet) (*network.NeutrinoClient, error) {
	dataDir, err := wallet.NeutrinoDataDir()
	if err != nil {
		return nil, fmt.Errorf("getting neutrino data dir: %w", err)
	}

	addresses := w.Addresses()
	client, err := network.NewClient(w.IsTestnet(), dataDir, addresses)
	if err != nil {
		return nil, fmt.Errorf("creating neutrino client: %w", err)
	}

	if err := client.Start(); err != nil {
		client.Stop()
		return nil, fmt.Errorf("starting neutrino client: %w", err)
	}

	fmt.Println("  Connecting to Bitcoin P2P network...")
	err = client.WaitForSync(func(phase string, height int32, total int32) {
		if total > 0 {
			pct := float64(height) / float64(total) * 100
			switch phase {
			case "headers":
				fmt.Printf("\r  Syncing headers: %d / %d (%.1f%%)  ", height, total, pct)
			case "rescan":
				fmt.Printf("\r  Scanning blocks: %d / %d (%.1f%%)  ", height, total, pct)
			}
		}
	})
	if err != nil {
		client.Stop()
		return nil, fmt.Errorf("syncing chain: %w", err)
	}
	fmt.Println()

	return client, nil
}

// formatFiat formats a float as a fiat string with 2 decimal places and commas.
func formatFiat(amount float64) string {
	whole := int64(amount)
	frac := int64((amount - float64(whole)) * 100 + 0.5)
	if frac >= 100 {
		whole++
		frac -= 100
	}
	return fmt.Sprintf("%s.%02d", formatNumber(whole), frac)
}

// satsToFiat converts sats to fiat value using the given price per BTC.
func satsToFiat(sats int64, btcPrice float64) string {
	value := float64(sats) / 1e8 * btcPrice
	return "$" + formatFiat(value)
}

// formatNumber formats an integer with comma separators.
func formatNumber(n int64) string {
	if n < 0 {
		return "-" + formatNumber(-n)
	}
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}
