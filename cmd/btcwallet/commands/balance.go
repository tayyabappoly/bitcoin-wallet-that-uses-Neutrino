package commands

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	qrterminal "github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

var balanceQR bool

func init() {
	balanceCmd.Flags().BoolVar(&balanceQR, "qr", false, "Display address as a QR code")
	rootCmd.AddCommand(balanceCmd)
}

var balanceCmd = &cobra.Command{
	Use:   "balance [address]",
	Short: "Show address balance",
	Long:  "Query the balance of a specific address or all wallet addresses from the network.",
	RunE:  runBalance,
}

func runBalance(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	client, err := initChainBackend(w)
	if err != nil {
		return err
	}
	defer client.Stop()

	bold := color.New(color.Bold)
	green := color.New(color.FgGreen)
	dim := color.New(color.Faint)
	btcPrice := w.BTCPrice()

	if len(args) > 0 {
		// Query specific address
		address := args[0]
		fmt.Printf("  Fetching balance for %s...\n", address)
		info, err := client.GetAddress(address)
		if err != nil {
			return fmt.Errorf("fetching balance: %w", err)
		}

		confirmed, total := info.Balance()
		fmt.Println()
		fmt.Printf("  %s  %s\n", bold.Sprint("Address:"), address)
		balStr := formatBTC(total)
		if btcPrice > 0 {
			balStr += dim.Sprintf(" ≈ %s", satsToFiat(total, btcPrice))
		}
		green.Printf("  %s  %s\n", bold.Sprint("Balance:"), balStr)
		if confirmed != total {
			fmt.Printf("  %s  %s\n", bold.Sprint("Confirmed:"), formatBTC(confirmed))
			fmt.Printf("  %s  %s\n", bold.Sprint("Unconfirmed:"), formatBTC(total-confirmed))
		}
		if balanceQR {
			uri := "bitcoin:" + address
			qrterminal.GenerateWithConfig(uri, qrterminal.Config{
				Level:     qrterminal.M,
				Writer:    os.Stdout,
				BlackChar: qrterminal.BLACK,
				WhiteChar: qrterminal.WHITE,
				QuietZone: 1,
			})
		}
		fmt.Println()
		return nil
	}

	// Query all wallet addresses
	keys := w.ListKeys()
	if len(keys) == 0 {
		color.Yellow("  No addresses in wallet.")
		return nil
	}

	fmt.Println("  Fetching balances...")
	var totalConfirmed, totalAll int64

	for _, k := range keys {
		info, err := client.GetAddress(k.Address)
		if err != nil {
			color.Red("  Error fetching %s: %v", k.Address, err)
			continue
		}
		confirmed, total := info.Balance()
		totalConfirmed += confirmed
		totalAll += total

		_ = w.UpdateBalance(k.Address, confirmed, total)

		label := k.Label
		if label != "" {
			label = " (" + label + ")"
		}
		balStr := formatBTC(total)
		if btcPrice > 0 {
			balStr += dim.Sprintf(" ≈ %s", satsToFiat(total, btcPrice))
		}
		fmt.Printf("  %s%s: %s\n", k.Address, label, green.Sprint(balStr))
	}

	fmt.Println()
	totalStr := formatBTC(totalAll)
	if btcPrice > 0 {
		totalStr += dim.Sprintf(" ≈ %s", satsToFiat(totalAll, btcPrice))
	}
	fmt.Printf("  %s %s\n", bold.Sprint("Total:"), green.Sprint(totalStr))
	if totalConfirmed != totalAll {
		fmt.Printf("  %s %s\n", bold.Sprint("Confirmed:"), formatBTC(totalConfirmed))
	}
	fmt.Println()

	if balanceQR {
		for _, k := range keys {
			fmt.Printf("  %s  %s\n", bold.Sprint("QR:"), k.Address)
			uri := "bitcoin:" + k.Address
			qrterminal.GenerateWithConfig(uri, qrterminal.Config{
				Level:     qrterminal.M,
				Writer:    os.Stdout,
				BlackChar: qrterminal.BLACK,
				WhiteChar: qrterminal.WHITE,
				QuietZone: 1,
			})
			fmt.Println()
		}
	}

	return nil
}
