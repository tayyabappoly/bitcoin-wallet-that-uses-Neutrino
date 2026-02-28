package commands

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

func init() {
	rootCmd.AddCommand(initCmd)
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a new wallet",
	Long:  "Initialize a new Bitcoin wallet. Choose mainnet or testnet.",
	RunE:  runInit,
}

func runInit(cmd *cobra.Command, args []string) error {
	bold := color.New(color.Bold)
	green := color.New(color.FgGreen, color.Bold)
	yellow := color.New(color.FgYellow)

	exists, err := wallet.Exists()
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("wallet already exists; delete ~/.btcwallet/ to start fresh")
	}

	network := "mainnet"
	if testnetFlag {
		network = "testnet"
	} else {
		yellow.Print("Select network [mainnet/testnet] (default: mainnet): ")
		reader := bufio.NewReader(os.Stdin)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(strings.ToLower(input))
		if input == "testnet" {
			network = "testnet"
		}
	}

	w, err := wallet.Create(network)
	if err != nil {
		return err
	}

	// Generate the first address
	entry, err := w.GenerateKey("default")
	if err != nil {
		return fmt.Errorf("generating initial key: %w", err)
	}

	fmt.Println()
	green.Println("  Wallet created successfully!")
	fmt.Println()
	fmt.Printf("  %s  %s\n", bold.Sprint("Network:"), network)
	fmt.Printf("  %s  %s\n", bold.Sprint("Address:"), entry.Address)
	fmt.Println()

	dir, _ := wallet.WalletDir()
	yellow.Printf("  Wallet stored at: %s\n", dir)
	yellow.Println("  Keep your private keys safe! Use 'btcwallet export' to back them up.")
	fmt.Println()

	return nil
}
