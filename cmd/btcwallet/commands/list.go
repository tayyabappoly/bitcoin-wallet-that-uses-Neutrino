package commands

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

func init() {
	rootCmd.AddCommand(listCmd)
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all wallet addresses",
	Long:  "Show all addresses in the wallet with their balances and labels.",
	RunE:  runList,
}

func runList(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	keys := w.ListKeys()
	if len(keys) == 0 {
		color.Yellow("  No addresses in wallet. Use 'btcwallet generate' to create one.")
		return nil
	}

	bold := color.New(color.FgCyan, color.Bold)
	fmt.Println()
	bold.Printf("  Wallet (%s) - %d address(es)\n", w.Network(), len(keys))
	fmt.Println()

	table := tablewriter.NewWriter(os.Stdout)
	table.Header([]string{"#", "Address", "Label", "Balance (BTC)", "Balance (sats)"})

	for i, k := range keys {
		btcStr := fmt.Sprintf("%.8f", float64(k.BalanceSat)/1e8)
		satStr := formatNumber(k.BalanceSat)
		label := k.Label
		if label == "" {
			label = "-"
		}
		table.Append([]string{
			fmt.Sprintf("%d", i+1),
			k.Address,
			label,
			btcStr,
			satStr,
		})
	}
	table.Render()

	confirmed, total := w.TotalBalance()
	fmt.Println()
	fmt.Printf("  Total: %s\n", formatBTC(total))
	if confirmed != total {
		fmt.Printf("  Confirmed: %s\n", formatBTC(confirmed))
	}
	fmt.Println()

	return nil
}
