package commands

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	qrterminal "github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

var (
	generateLabel string
	generateQR    bool
)

func init() {
	generateCmd.Flags().StringVarP(&generateLabel, "label", "l", "", "Label for the new address")
	generateCmd.Flags().BoolVar(&generateQR, "qr", false, "Display address as a QR code")
	rootCmd.AddCommand(generateCmd)
}

var generateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Generate a new Bitcoin address",
	Long:  "Generate a new key pair and add it to the wallet.",
	RunE:  runGenerate,
}

func runGenerate(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	entry, err := w.GenerateKey(generateLabel)
	if err != nil {
		return err
	}

	bold := color.New(color.Bold)
	green := color.New(color.FgGreen, color.Bold)

	fmt.Println()
	green.Println("  New address generated!")
	fmt.Println()
	fmt.Printf("  %s  %s\n", bold.Sprint("Address:"), entry.Address)
	if entry.Label != "" {
		fmt.Printf("  %s    %s\n", bold.Sprint("Label:"), entry.Label)
	}
	fmt.Printf("  %s  %s\n", bold.Sprint("Network:"), w.Network())
	fmt.Println()

	if generateQR {
		uri := "bitcoin:" + entry.Address
		qrterminal.GenerateWithConfig(uri, qrterminal.Config{
			Level:     qrterminal.M,
			Writer:    os.Stdout,
			BlackChar: qrterminal.BLACK,
			WhiteChar: qrterminal.WHITE,
			QuietZone: 1,
		})
		fmt.Println()
	}

	return nil
}
