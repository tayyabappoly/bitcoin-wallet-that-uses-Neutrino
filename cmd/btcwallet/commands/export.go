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

var exportAll bool

func init() {
	exportCmd.Flags().BoolVar(&exportAll, "all", false, "Export all private keys")
	rootCmd.AddCommand(exportCmd)
}

var exportCmd = &cobra.Command{
	Use:   "export [address]",
	Short: "Export private key(s)",
	Long:  "Export private key(s) in WIF format. Use with caution!",
	RunE:  runExport,
}

func runExport(cmd *cobra.Command, args []string) error {
	w, err := wallet.Load()
	if err != nil {
		return err
	}

	red := color.New(color.FgRed, color.Bold)
	yellow := color.New(color.FgYellow)
	bold := color.New(color.Bold)

	// Security warning
	fmt.Println()
	red.Println("  WARNING: Private keys give full control of your Bitcoin!")
	yellow.Println("  Never share your private keys with anyone.")
	yellow.Println("  Make sure no one can see your screen.")
	fmt.Println()

	yellow.Print("  Are you sure you want to export? [y/N]: ")
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(strings.ToLower(input))
	if input != "y" && input != "yes" {
		fmt.Println("  Export cancelled.")
		return nil
	}

	fmt.Println()

	if exportAll {
		keys := w.ExportAllKeys()
		if len(keys) == 0 {
			color.Yellow("  No keys in wallet.")
			return nil
		}
		for _, k := range keys {
			label := k.Label
			if label != "" {
				label = " (" + label + ")"
			}
			fmt.Printf("  %s%s\n", bold.Sprint("Address: "), k.Address+label)
			fmt.Printf("  %s%s\n\n", bold.Sprint("WIF:     "), k.PrivateKeyWIF)
		}
		return nil
	}

	if len(args) == 0 {
		return fmt.Errorf("specify an address or use --all to export all keys")
	}

	address := args[0]
	wif, err := w.ExportKey(address)
	if err != nil {
		return err
	}

	fmt.Printf("  %s %s\n", bold.Sprint("Address:"), address)
	fmt.Printf("  %s %s\n\n", bold.Sprint("WIF:"), wif)

	return nil
}
