package commands

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	qrterminal "github.com/mdp/qrterminal/v3"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/wallet"
)

func init() {
	rootCmd.AddCommand(qrCmd)
}

var qrCmd = &cobra.Command{
	Use:   "qr [address]",
	Short: "Display a Bitcoin address as a QR code",
	Long:  "Render a Bitcoin address as a scannable QR code in the terminal.\nIf no address is given, the first wallet address is used.",
	RunE:  runQR,
}

func runQR(cmd *cobra.Command, args []string) error {
	var address string

	if len(args) > 0 {
		address = args[0]
	} else {
		w, err := wallet.Load()
		if err != nil {
			return err
		}
		keys := w.ListKeys()
		if len(keys) == 0 {
			return fmt.Errorf("no addresses in wallet; generate one first with 'btcwallet generate'")
		}
		address = keys[0].Address
	}

	bold := color.New(color.Bold)
	fmt.Println()
	fmt.Printf("  %s  %s\n\n", bold.Sprint("Address:"), address)

	uri := "bitcoin:" + address
	qrterminal.GenerateWithConfig(uri, qrterminal.Config{
		Level:     qrterminal.M,
		Writer:    os.Stdout,
		BlackChar: qrterminal.BLACK,
		WhiteChar: qrterminal.WHITE,
		QuietZone: 1,
	})
	fmt.Println()

	return nil
}
