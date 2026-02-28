package commands

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

func init() {
	rootCmd.AddCommand(syncCmd)
}

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sync all wallet balances",
	Long:  "Fetch and update balances for all addresses from the network.",
	RunE:  runSync,
}

func runSync(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	keys := w.ListKeys()
	if len(keys) == 0 {
		color.Yellow("  No addresses to sync.")
		return nil
	}

	client, err := initChainBackend(w)
	if err != nil {
		return err
	}
	defer client.Stop()

	green := color.New(color.FgGreen)
	bold := color.New(color.Bold)

	fmt.Printf("  Syncing %d address(es)...\n\n", len(keys))

	var totalConf, totalAll int64
	errors := 0

	for i, k := range keys {
		fmt.Printf("  [%d/%d] %s ", i+1, len(keys), k.Address[:12]+"...")
		info, err := client.GetAddress(k.Address)
		if err != nil {
			color.Red(" FAIL: %v", err)
			errors++
			continue
		}

		confirmed, total := info.Balance()
		_ = w.UpdateBalance(k.Address, confirmed, total)
		totalConf += confirmed
		totalAll += total

		green.Printf(" %s\n", formatBTC(total))
	}

	fmt.Println()
	if errors > 0 {
		color.Red("  %d address(es) failed to sync.\n", errors)
	}
	fmt.Printf("  %s %s\n", bold.Sprint("Total Balance:"), green.Sprint(formatBTC(totalAll)))
	if totalConf != totalAll {
		fmt.Printf("  %s  %s\n", bold.Sprint("Confirmed:"), formatBTC(totalConf))
	}
	green.Println("\n  Sync complete!")
	fmt.Println()

	return nil
}
