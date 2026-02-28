package commands

import (
	"fmt"
	"os"
	"time"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

func init() {
	rootCmd.AddCommand(txCmd)
}

var txCmd = &cobra.Command{
	Use:   "tx <txid>",
	Short: "Show transaction details",
	Long:  "Fetch and display details for a transaction by its ID.",
	Args:  cobra.ExactArgs(1),
	RunE:  runTx,
}

func runTx(cmd *cobra.Command, args []string) error {
	txid := args[0]

	w, err := wallet.Load()
	if err != nil {
		return err
	}

	client, err := initChainBackend(w)
	if err != nil {
		return err
	}
	defer client.Stop()

	fmt.Println("  Fetching transaction (wallet-related only)...")
	transaction, err := client.GetTransaction(txid)
	if err != nil {
		return fmt.Errorf("fetching transaction: %w", err)
	}

	bold := color.New(color.Bold)
	cyan := color.New(color.FgCyan, color.Bold)
	green := color.New(color.FgGreen)

	fmt.Println()
	cyan.Println("  Transaction Details")
	fmt.Println("  -------------------")
	fmt.Printf("  %s    %s\n", bold.Sprint("TxID:"), transaction.TxID)

	status := color.YellowString("unconfirmed")
	if transaction.Status.Confirmed {
		status = green.Sprint("confirmed")
		fmt.Printf("  %s  %s (block %d)\n", bold.Sprint("Status:"), status, transaction.Status.BlockHeight)
		if transaction.Status.BlockTime > 0 {
			t := time.Unix(transaction.Status.BlockTime, 0)
			fmt.Printf("  %s    %s\n", bold.Sprint("Time:"), t.Format("2006-01-02 15:04:05 UTC"))
		}
	} else {
		fmt.Printf("  %s  %s\n", bold.Sprint("Status:"), status)
	}

	fmt.Printf("  %s    %d bytes\n", bold.Sprint("Size:"), transaction.Size)
	fmt.Printf("  %s  %d wu\n", bold.Sprint("Weight:"), transaction.Weight)
	fmt.Printf("  %s     %s\n", bold.Sprint("Fee:"), formatBTC(int64(transaction.Fee)))

	// Inputs
	fmt.Println()
	bold.Printf("  Inputs (%d):\n\n", len(transaction.Vin))

	inTable := tablewriter.NewWriter(os.Stdout)
	inTable.Header([]string{"#", "From TxID", "Vout", "Value (sats)", "Address"})

	for i, vin := range transaction.Vin {
		txidShort := vin.TxID
		if len(txidShort) > 16 {
			txidShort = txidShort[:8] + "..." + txidShort[len(txidShort)-8:]
		}
		value := "-"
		addr := "-"
		if vin.Prevout != nil {
			value = formatNumber(vin.Prevout.Value)
			addr = vin.Prevout.ScriptPubKeyAddr
			if len(addr) > 20 {
				addr = addr[:10] + "..." + addr[len(addr)-8:]
			}
		}
		inTable.Append([]string{
			fmt.Sprintf("%d", i),
			txidShort,
			fmt.Sprintf("%d", vin.Vout),
			value,
			addr,
		})
	}
	inTable.Render()

	// Outputs
	fmt.Println()
	bold.Printf("  Outputs (%d):\n\n", len(transaction.Vout))

	outTable := tablewriter.NewWriter(os.Stdout)
	outTable.Header([]string{"#", "Address", "Value (sats)", "Type"})

	for i, vout := range transaction.Vout {
		addr := vout.ScriptPubKeyAddr
		if addr == "" {
			addr = "(no address)"
		} else if len(addr) > 20 {
			addr = addr[:10] + "..." + addr[len(addr)-8:]
		}
		outTable.Append([]string{
			fmt.Sprintf("%d", i),
			addr,
			formatNumber(vout.Value),
			vout.ScriptPubKeyType,
		})
	}
	outTable.Render()
	fmt.Println()

	return nil
}
