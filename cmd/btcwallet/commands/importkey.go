package commands

import (
	"fmt"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

var importLabel string

func init() {
	importCmd.Flags().StringVarP(&importLabel, "label", "l", "", "Label for the imported key")
	rootCmd.AddCommand(importCmd)
}

var importCmd = &cobra.Command{
	Use:   "import <wif-private-key>",
	Short: "Import a private key",
	Long:  "Import a WIF-encoded private key into the wallet.",
	Args:  cobra.ExactArgs(1),
	RunE:  runImport,
}

func runImport(cmd *cobra.Command, args []string) error {
	wifStr := args[0]

	w, err := wallet.Load()
	if err != nil {
		return err
	}

	entry, err := w.ImportKey(wifStr, importLabel)
	if err != nil {
		return err
	}

	bold := color.New(color.Bold)
	green := color.New(color.FgGreen, color.Bold)

	fmt.Println()
	green.Println("  Key imported successfully!")
	fmt.Println()
	fmt.Printf("  %s  %s\n", bold.Sprint("Address:"), entry.Address)
	if entry.Label != "" {
		fmt.Printf("  %s    %s\n", bold.Sprint("Label:"), entry.Label)
	}
	fmt.Printf("  %s  %s\n", bold.Sprint("Network:"), w.Network())
	fmt.Println()

	return nil
}
