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
	rootCmd.AddCommand(feesCmd)
}

var feesCmd = &cobra.Command{
	Use:   "fees",
	Short: "Show current fee estimates",
	Long:  "Fetch and display recommended fee rates from the network.",
	RunE:  runFees,
}

func runFees(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	client, err := initChainBackend(w)
	if err != nil {
		return err
	}
	defer client.Stop()

	bold := color.New(color.FgCyan, color.Bold)

	fmt.Println("  Fetching fee estimates...")

	fees, err := client.GetFeeEstimates()
	if err != nil {
		return fmt.Errorf("fetching fees: %w", err)
	}

	fmt.Println()
	bold.Println("  Current Fee Estimates (sat/vB)")
	fmt.Println()

	table := tablewriter.NewWriter(os.Stdout)
	table.Header([]string{"Priority", "Fee Rate (sat/vB)", "Est. Time"})

	table.Append([]string{"Fastest", fmt.Sprintf("%d", fees.FastestFee), "~10 min"})
	table.Append([]string{"Half Hour", fmt.Sprintf("%d", fees.HalfHourFee), "~30 min"})
	table.Append([]string{"Hour", fmt.Sprintf("%d", fees.HourFee), "~60 min"})
	table.Append([]string{"Economy", fmt.Sprintf("%d", fees.EconomyFee), "~hours"})
	table.Append([]string{"Minimum", fmt.Sprintf("%d", fees.MinimumFee), "variable"})

	table.Render()

	// Show example costs
	fmt.Println()
	fmt.Println("  Example: typical 1-in-2-out P2PKH tx (~226 bytes)")
	fmt.Printf("  Fastest:   %s sats\n", formatNumber(int64(fees.FastestFee)*226))
	fmt.Printf("  Half Hour: %s sats\n", formatNumber(int64(fees.HalfHourFee)*226))
	fmt.Printf("  Economy:   %s sats\n", formatNumber(int64(fees.EconomyFee)*226))
	fmt.Println()

	return nil
}
