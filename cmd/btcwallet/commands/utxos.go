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
	rootCmd.AddCommand(utxosCmd)
}

var utxosCmd = &cobra.Command{
	Use:   "utxos [address]",
	Short: "Show UTXOs for an address",
	Long:  "List unspent transaction outputs for a specific address or all wallet addresses.",
	RunE:  runUTXOs,
}

func runUTXOs(cmd *cobra.Command, args []string) error {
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

	var addresses []string
	if len(args) > 0 {
		addresses = []string{args[0]}
	} else {
		addresses = w.Addresses()
	}

	if len(addresses) == 0 {
		color.Yellow("  No addresses in wallet.")
		return nil
	}

	var totalValue int64
	var totalUTXOs int

	for _, addr := range addresses {
		fmt.Printf("\n  Fetching UTXOs for %s...\n", addr)
		utxos, err := client.GetAddressUTXOs(addr)
		if err != nil {
			color.Red("  Error: %v\n", err)
			continue
		}

		if len(utxos) == 0 {
			color.Yellow("  No UTXOs found.\n")
			continue
		}

		bold.Printf("\n  %s (%d UTXOs)\n\n", addr, len(utxos))

		table := tablewriter.NewWriter(os.Stdout)
		table.Header([]string{"TxID", "Vout", "Value (sats)", "Confirmed"})

		for _, u := range utxos {
			confirmed := "no"
			if u.Status.Confirmed {
				confirmed = "yes"
			}
			txid := u.TxID
			if len(txid) > 16 {
				txid = txid[:8] + "..." + txid[len(txid)-8:]
			}
			table.Append([]string{
				txid,
				fmt.Sprintf("%d", u.Vout),
				formatNumber(u.Value),
				confirmed,
			})
			totalValue += u.Value
			totalUTXOs++
		}
		table.Render()
	}

	fmt.Printf("\n  Total: %d UTXOs, %s\n\n", totalUTXOs, formatBTC(totalValue))

	return nil
}
