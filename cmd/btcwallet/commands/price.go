package commands

import (
	"fmt"
	"strconv"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

func init() {
	rootCmd.AddCommand(priceCmd)
}

var priceCmd = &cobra.Command{
	Use:   "price [amount]",
	Short: "Set or show the BTC price",
	Long:  "Set the price of 1 BTC (e.g. in USD) for fiat estimates, or show the current price.",
	RunE:  runPrice,
}

func runPrice(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	bold := color.New(color.Bold)
	green := color.New(color.FgGreen)

	if len(args) == 0 {
		// Show current price
		price := w.BTCPrice()
		if price == 0 {
			fmt.Println("  No BTC price set. Usage: btcwallet price <amount>")
		} else {
			fmt.Printf("  %s %s\n", bold.Sprint("BTC Price:"), green.Sprintf("$%s", formatFiat(price)))
		}
		return nil
	}

	price, err := strconv.ParseFloat(args[0], 64)
	if err != nil || price <= 0 {
		return fmt.Errorf("invalid price: %s (must be a positive number)", args[0])
	}

	if err := w.SetBTCPrice(price); err != nil {
		return fmt.Errorf("saving price: %w", err)
	}

	fmt.Printf("  %s %s per BTC\n", bold.Sprint("Price set:"), green.Sprintf("$%s", formatFiat(price)))
	return nil
}
