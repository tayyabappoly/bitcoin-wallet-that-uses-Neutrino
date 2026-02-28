package commands

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/user/btcwallet/internal/crypto"
	"github.com/user/btcwallet/internal/tx"
	"github.com/user/btcwallet/internal/wallet"
)

var (
	sendFeeRate    int64
	sendFromAddr   string
	sendNoBroadcast bool
)

func init() {
	sendCmd.Flags().Int64Var(&sendFeeRate, "fee-rate", 0, "Fee rate in sat/vB (0 = use recommended)")
	sendCmd.Flags().StringVar(&sendFromAddr, "from", "", "Send from specific address")
	sendCmd.Flags().BoolVar(&sendNoBroadcast, "no-broadcast", false, "Build transaction without broadcasting")
	rootCmd.AddCommand(sendCmd)
}

var sendCmd = &cobra.Command{
	Use:   "send <to-address> <amount-in-btc>",
	Short: "Send Bitcoin to an address",
	Long:  "Build, sign, and broadcast a P2PKH transaction.",
	Args:  cobra.ExactArgs(2),
	RunE:  runSend,
}

func runSend(cmd *cobra.Command, args []string) error {
	toAddress := args[0]
	amountStr := args[1]

	w, err := wallet.Load()
	if err != nil {
		return err
	}

	// Parse amount (accept BTC or sats)
	amountSat, err := parseBTCAmount(amountStr)
	if err != nil {
		return fmt.Errorf("invalid amount: %w", err)
	}

	if amountSat <= 0 {
		return fmt.Errorf("amount must be positive")
	}

	// Validate destination address
	if !crypto.ValidateAddress(toAddress, w.IsTestnet()) {
		return fmt.Errorf("invalid destination address: %s", toAddress)
	}

	client, err := initChainBackend(w)
	if err != nil {
		return err
	}
	defer client.Stop()

	// Get fee rate
	feeRate := sendFeeRate
	if feeRate == 0 {
		fees, err := client.GetFeeEstimates()
		if err != nil {
			color.Yellow("  Could not fetch fee estimates, using 10 sat/vB")
			feeRate = 10
		} else {
			feeRate = int64(fees.HalfHourFee)
			fmt.Printf("  Using recommended fee rate: %d sat/vB\n", feeRate)
		}
	}

	// Find a funded address
	var fromKey *wallet.KeyEntry
	if sendFromAddr != "" {
		k, err := w.GetKey(sendFromAddr)
		if err != nil {
			return err
		}
		fromKey = k
	} else {
		// Use first address with sufficient balance, or just try all
		keys := w.ListKeys()
		if len(keys) == 0 {
			return fmt.Errorf("no addresses in wallet")
		}
		// Try to find one with cached balance
		for i := range keys {
			if keys[i].BalanceSat > 0 {
				fromKey = &keys[i]
				break
			}
		}
		if fromKey == nil {
			fromKey = &keys[0]
		}
	}

	fmt.Printf("  Fetching UTXOs for %s...\n", fromKey.Address)

	// Fetch UTXOs
	apiUTXOs, err := client.GetAddressUTXOs(fromKey.Address)
	if err != nil {
		return fmt.Errorf("fetching UTXOs: %w", err)
	}

	if len(apiUTXOs) == 0 {
		return fmt.Errorf("no UTXOs available for address %s", fromKey.Address)
	}

	// Convert API UTXOs to tx UTXOs
	utxos := make([]tx.UTXO, len(apiUTXOs))
	for i, u := range apiUTXOs {
		utxos[i] = tx.UTXO{
			TxID:   u.TxID,
			Vout:   u.Vout,
			Amount: u.Value,
		}
	}

	// Decode the private key
	wif, err := crypto.DecodeWIF(fromKey.PrivateKeyWIF)
	if err != nil {
		return fmt.Errorf("decoding private key: %w", err)
	}

	// Build and sign transaction
	signedTx, err := tx.BuildAndSignP2PKH(tx.BuildParams{
		PrivateKey:    wif.PrivKey,
		UTXOs:         utxos,
		ToAddress:     toAddress,
		Amount:        amountSat,
		FeeRate:       feeRate,
		ChangeAddress: fromKey.Address,
		Testnet:       w.IsTestnet(),
	})
	if err != nil {
		return fmt.Errorf("building transaction: %w", err)
	}

	bold := color.New(color.Bold)
	yellow := color.New(color.FgYellow, color.Bold)
	green := color.New(color.FgGreen, color.Bold)

	// Show transaction details
	fmt.Println()
	yellow.Println("  Transaction Details")
	fmt.Println("  -------------------")
	fmt.Printf("  %s  %s\n", bold.Sprint("From:"), fromKey.Address)
	fmt.Printf("  %s    %s\n", bold.Sprint("To:"), toAddress)
	fmt.Printf("  %s %s\n", bold.Sprint("Amount:"), formatBTC(amountSat))
	fmt.Printf("  %s    %s\n", bold.Sprint("Fee:"), formatBTC(signedTx.Fee))
	fmt.Printf("  %s   %d bytes\n", bold.Sprint("Size:"), signedTx.Size)
	fmt.Printf("  %s %d in / %d out\n", bold.Sprint("Inputs:"), signedTx.NumInputs, signedTx.NumOutputs)
	fmt.Println()

	if sendNoBroadcast {
		fmt.Printf("  %s\n", bold.Sprint("Raw Transaction:"))
		fmt.Printf("  %s\n\n", hex.EncodeToString(signedTx.RawTx))
		fmt.Printf("  %s %s\n\n", bold.Sprint("TxID:"), signedTx.TxID)
		color.Yellow("  Transaction NOT broadcast (--no-broadcast flag)")
		return nil
	}

	// Confirm before broadcasting
	yellow.Print("  Broadcast this transaction? [y/N]: ")
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(strings.ToLower(input))

	if input != "y" && input != "yes" {
		color.Yellow("  Transaction cancelled.")
		return nil
	}

	// Broadcast
	fmt.Println("  Broadcasting transaction...")
	rawHex := hex.EncodeToString(signedTx.RawTx)
	txid, err := client.BroadcastTransaction(rawHex)
	if err != nil {
		return fmt.Errorf("broadcast failed: %w", err)
	}

	fmt.Println()
	green.Println("  Transaction broadcast successfully!")
	fmt.Printf("  %s %s\n\n", bold.Sprint("TxID:"), txid)

	return nil
}

// parseBTCAmount parses a BTC amount string to satoshis.
// Accepts decimal BTC (e.g., "0.001") or integer sats with "sat" suffix (e.g., "100000sat").
func parseBTCAmount(s string) (int64, error) {
	s = strings.TrimSpace(s)

	if strings.HasSuffix(s, "sat") || strings.HasSuffix(s, "sats") {
		s = strings.TrimSuffix(s, "sats")
		s = strings.TrimSuffix(s, "sat")
		return strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	}

	// Parse as BTC decimal
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}

	return int64(f * 1e8), nil
}
