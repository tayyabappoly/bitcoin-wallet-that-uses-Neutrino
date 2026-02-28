package network

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/rpcclient"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/walletdb"
	_ "github.com/btcsuite/btcwallet/walletdb/bdb" // register bdb driver
	"github.com/lightninglabs/neutrino"
	"github.com/lightninglabs/neutrino/headerfs"
)

// NeutrinoClient is a P2P light client using BIP 157/158 compact block filters.
type NeutrinoClient struct {
	chainService *neutrino.ChainService
	chainParams  *chaincfg.Params
	dataDir      string
	db           walletdb.DB
	utxoIndex    *UTXOIndex
	txIndex      *TxIndex
	feeEstimator *FeeEstimator
	addresses    []string
	rescan       *neutrino.Rescan
	rescanQuit   chan struct{}
	rescanHeight atomic.Int32 // last block height processed by the rescan
}

// NewClient creates a new Neutrino P2P light client.
func NewClient(testnet bool, dataDir string, addresses []string) (*NeutrinoClient, error) {
	var chainParams *chaincfg.Params
	if testnet {
		chainParams = &chaincfg.TestNet3Params
	} else {
		chainParams = &chaincfg.MainNetParams
	}

	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("creating data directory: %w", err)
	}

	// Open walletdb for neutrino chain service
	dbPath := filepath.Join(dataDir, "neutrino.db")
	db, err := walletdb.Create("bdb", dbPath, true, 60*time.Second, false)
	if err != nil {
		// Try opening existing
		db, err = walletdb.Open("bdb", dbPath, true, 60*time.Second, false)
		if err != nil {
			return nil, fmt.Errorf("opening neutrino database: %w", err)
		}
	}

	// Create chain service
	cs, err := neutrino.NewChainService(neutrino.Config{
		DataDir:     dataDir,
		Database:    db,
		ChainParams: *chainParams,
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("creating chain service: %w", err)
	}

	// Open UTXO index
	utxoPath := filepath.Join(dataDir, "utxos.db")
	utxoIndex, err := NewUTXOIndex(utxoPath)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("opening utxo index: %w", err)
	}

	// Open TX index
	txPath := filepath.Join(dataDir, "txindex.db")
	txIndex, err := NewTxIndex(txPath)
	if err != nil {
		utxoIndex.Close()
		db.Close()
		return nil, fmt.Errorf("opening tx index: %w", err)
	}

	// Create fee estimator
	feePath := filepath.Join(dataDir, "fees.db")
	feeEstimator, err := NewFeeEstimator(cs, chainParams, feePath)
	if err != nil {
		txIndex.Close()
		utxoIndex.Close()
		db.Close()
		return nil, fmt.Errorf("creating fee estimator: %w", err)
	}

	return &NeutrinoClient{
		chainService: cs,
		chainParams:  chainParams,
		dataDir:      dataDir,
		db:           db,
		utxoIndex:    utxoIndex,
		txIndex:      txIndex,
		feeEstimator: feeEstimator,
		addresses:    addresses,
		rescanQuit:   make(chan struct{}),
	}, nil
}

// Start starts the chain service. The rescan is started later by WaitForSync
// after headers are available.
func (nc *NeutrinoClient) Start() error {
	if err := nc.chainService.Start(context.Background()); err != nil {
		return fmt.Errorf("starting chain service: %w", err)
	}
	return nil
}

// Stop stops the rescan and chain service, and closes databases.
func (nc *NeutrinoClient) Stop() {
	// Signal rescan to quit
	select {
	case <-nc.rescanQuit:
	default:
		close(nc.rescanQuit)
	}

	nc.chainService.Stop()
	nc.feeEstimator.Close()
	nc.txIndex.Close()
	nc.utxoIndex.Close()
	nc.db.Close()
}

// WaitForSync waits for headers to sync, then starts a rescan and waits for
// it to process all blocks up to the chain tip.
func (nc *NeutrinoClient) WaitForSync(progressFn func(phase string, height int32, total int32)) error {
	// Phase 1: Wait for header sync (IsCurrent).
	// First, wait for at least one peer connection. Without peers,
	// IsCurrent() returns true based on stale cached headers (since
	// syncPeer is nil and the timestamp check passes for recent headers).
	for len(nc.chainService.Peers()) == 0 {
		if progressFn != nil {
			progressFn("headers", 0, 0)
		}
		time.Sleep(time.Second)
	}
	for !nc.chainService.IsCurrent() {
		best, err := nc.chainService.BestBlock()
		if err == nil && best.Height > 0 && progressFn != nil {
			total := estimateChainHeight(nc.chainParams)
			progressFn("headers", best.Height, total)
		}
		time.Sleep(time.Second)
	}

	best, err := nc.chainService.BestBlock()
	if err != nil {
		return fmt.Errorf("getting best block: %w", err)
	}
	if progressFn != nil {
		progressFn("headers", best.Height, best.Height)
	}

	// Phase 2: Start rescan for watched addresses
	if len(nc.addresses) == 0 {
		return nil
	}

	if err := nc.startRescan(); err != nil {
		return fmt.Errorf("starting rescan: %w", err)
	}

	// Phase 3: Wait for rescan to reach the chain tip.
	// The rescan fires OnFilteredBlockConnected for every block (even those
	// with no matching txs), so rescanHeight advances monotonically.
	targetHeight := best.Height
	for {
		rescanH := nc.rescanHeight.Load()
		if rescanH >= targetHeight {
			break
		}
		if progressFn != nil {
			progressFn("rescan", rescanH, targetHeight)
		}
		time.Sleep(500 * time.Millisecond)
	}

	if progressFn != nil {
		progressFn("rescan", targetHeight, targetHeight)
	}
	return nil
}

// GetAddress returns address info by summing UTXOs from the local index.
func (nc *NeutrinoClient) GetAddress(address string) (*AddressInfo, error) {
	utxos, err := nc.utxoIndex.GetUTXOs(address)
	if err != nil {
		return nil, fmt.Errorf("getting UTXOs for address: %w", err)
	}

	var fundedSum int64
	for _, u := range utxos {
		fundedSum += u.Value
	}

	return &AddressInfo{
		Address: address,
		ChainStats: AddrStats{
			FundedTxoCount: len(utxos),
			FundedTxoSum:   fundedSum,
			SpentTxoCount:  0,
			SpentTxoSum:    0,
		},
		MempoolStats: AddrStats{},
	}, nil
}

// GetAddressUTXOs returns UTXOs from the local index.
func (nc *NeutrinoClient) GetAddressUTXOs(address string) ([]UTXO, error) {
	return nc.utxoIndex.GetUTXOs(address)
}

// GetTransaction retrieves a transaction from the local index (wallet txs only).
func (nc *NeutrinoClient) GetTransaction(txid string) (*Transaction, error) {
	return nc.txIndex.GetTx(txid)
}

// BroadcastTransaction broadcasts a raw transaction hex via P2P.
func (nc *NeutrinoClient) BroadcastTransaction(rawTxHex string) (string, error) {
	rawBytes, err := hex.DecodeString(rawTxHex)
	if err != nil {
		return "", fmt.Errorf("decoding transaction hex: %w", err)
	}

	var msgTx wire.MsgTx
	if err := msgTx.Deserialize(bytes.NewReader(rawBytes)); err != nil {
		return "", fmt.Errorf("deserializing transaction: %w", err)
	}

	if err := nc.chainService.SendTransaction(&msgTx); err != nil {
		return "", fmt.Errorf("broadcasting transaction: %w", err)
	}

	return msgTx.TxHash().String(), nil
}

// GetFeeEstimates returns fee rate estimates from recent blocks.
func (nc *NeutrinoClient) GetFeeEstimates() (*FeeEstimate, error) {
	return nc.feeEstimator.Estimate()
}

func (nc *NeutrinoClient) startRescan() error {
	// Decode watched addresses
	watchAddrs := make([]btcutil.Address, 0, len(nc.addresses))
	for _, addrStr := range nc.addresses {
		addr, err := btcutil.DecodeAddress(addrStr, nc.chainParams)
		if err != nil {
			continue
		}
		watchAddrs = append(watchAddrs, addr)
	}
	if len(watchAddrs) == 0 {
		return nil
	}

	// Get start height from sync state.
	// IMPORTANT: We must always provide a StartBlock. If omitted, the
	// neutrino rescan defaults to BestBlock (the chain tip) and only
	// processes new blocks — it won't scan historical blocks at all.
	syncHeight, _ := nc.utxoIndex.GetSyncHeight()
	var startBlock *headerfs.BlockStamp
	if syncHeight > 0 {
		hash, err := nc.chainService.GetBlockHash(int64(syncHeight))
		if err == nil {
			startBlock = &headerfs.BlockStamp{
				Height: syncHeight,
				Hash:   *hash,
			}
		}
	}
	if startBlock == nil {
		// Start from genesis to scan the entire chain history.
		startBlock = &headerfs.BlockStamp{
			Height: 0,
			Hash:   *nc.chainParams.GenesisHash,
		}
	}

	rescanOpts := []neutrino.RescanOption{
		neutrino.WatchAddrs(watchAddrs...),
		neutrino.QuitChan(nc.rescanQuit),
		neutrino.StartBlock(startBlock),
		neutrino.NotificationHandlers(rpcclient.NotificationHandlers{
			OnFilteredBlockConnected: nc.onBlockConnected,
			OnFilteredBlockDisconnected: nc.onBlockDisconnected,
		}),
	}

	// Pre-seed rescanHeight only when fully caught up. If there are blocks
	// to process, leave rescanHeight at 0 so WaitForSync waits for the
	// rescan to actually scan them (otherwise it returns before new blocks
	// are indexed and balances appear stale).
	if best, err := nc.chainService.BestBlock(); err == nil && syncHeight >= best.Height {
		nc.rescanHeight.Store(syncHeight)
	}

	chainSource := &neutrino.RescanChainSource{ChainService: nc.chainService}
	nc.rescan = neutrino.NewRescan(chainSource, rescanOpts...)
	errChan := nc.rescan.Start()

	// Monitor for errors in background
	go func() {
		select {
		case err := <-errChan:
			if err != nil {
				fmt.Fprintf(os.Stderr, "rescan error: %v\n", err)
			}
		case <-nc.rescanQuit:
		}
	}()

	return nil
}

func (nc *NeutrinoClient) onBlockConnected(height int32, header *wire.BlockHeader, txs []*btcutil.Tx) {
	// Build a set of watched addresses for quick lookup
	watchSet := make(map[string]bool, len(nc.addresses))
	for _, addr := range nc.addresses {
		watchSet[addr] = true
	}

	for _, btcTx := range txs {
		msgTx := btcTx.MsgTx()
		txHash := msgTx.TxHash().String()
		isRelevant := false

		// Check outputs for watched addresses
		for i, out := range msgTx.TxOut {
			_, addrs, _, err := txscript.ExtractPkScriptAddrs(out.PkScript, nc.chainParams)
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				addrStr := addr.EncodeAddress()
				if watchSet[addrStr] {
					isRelevant = true
					utxo := UTXO{
						TxID:  txHash,
						Vout:  uint32(i),
						Value: out.Value,
					}
					utxo.Status.Confirmed = true
					utxo.Status.BlockHeight = int(height)
					utxo.Status.BlockHash = header.BlockHash().String()
					utxo.Status.BlockTime = header.Timestamp.Unix()
					_ = nc.utxoIndex.AddUTXO(addrStr, utxo, height)
				}
			}
		}

		// Check inputs for spent UTXOs
		for _, in := range msgTx.TxIn {
			prevHash := in.PreviousOutPoint.Hash.String()
			prevIdx := in.PreviousOutPoint.Index

			// Check each watched address for the spent UTXO
			for _, addr := range nc.addresses {
				_ = nc.utxoIndex.RemoveUTXO(addr, prevHash, prevIdx, height)
			}
			isRelevant = true
		}

		// Index the transaction if relevant
		if isRelevant {
			transaction := nc.msgTxToTransaction(msgTx, height, header)
			_ = nc.txIndex.IndexTx(transaction, height)
		}
	}

	_ = nc.utxoIndex.SetSyncHeight(height)
	nc.rescanHeight.Store(height)
}

func (nc *NeutrinoClient) onBlockDisconnected(height int32, header *wire.BlockHeader) {
	_ = nc.utxoIndex.RollbackBlock(height)
	_ = nc.txIndex.RollbackBlock(height)
}

func (nc *NeutrinoClient) msgTxToTransaction(msgTx *wire.MsgTx, height int32, header *wire.BlockHeader) *Transaction {
	tx := &Transaction{
		TxID:     msgTx.TxHash().String(),
		Version:  int(msgTx.Version),
		Locktime: int(msgTx.LockTime),
		Size:     msgTx.SerializeSize(),
		Weight:   msgTx.SerializeSizeStripped()*3 + msgTx.SerializeSize(),
	}

	tx.Status.Confirmed = true
	tx.Status.BlockHeight = int(height)
	if header != nil {
		tx.Status.BlockHash = header.BlockHash().String()
		tx.Status.BlockTime = header.Timestamp.Unix()
	}

	// Convert inputs
	for _, in := range msgTx.TxIn {
		vin := Vin{
			TxID:     in.PreviousOutPoint.Hash.String(),
			Vout:     in.PreviousOutPoint.Index,
			Sequence: in.Sequence,
		}
		if in.SignatureScript != nil {
			vin.ScriptSig = hex.EncodeToString(in.SignatureScript)
		}
		tx.Vin = append(tx.Vin, vin)
	}

	// Convert outputs
	for _, out := range msgTx.TxOut {
		vout := Vout{
			Value:        out.Value,
			ScriptPubKey: hex.EncodeToString(out.PkScript),
		}
		_, addrs, _, err := txscript.ExtractPkScriptAddrs(out.PkScript, nc.chainParams)
		if err == nil && len(addrs) > 0 {
			vout.ScriptPubKeyAddr = addrs[0].EncodeAddress()
		}
		scriptClass := txscript.GetScriptClass(out.PkScript)
		vout.ScriptPubKeyType = scriptClass.String()
		tx.Vout = append(tx.Vout, vout)
	}

	return tx
}

func estimateChainHeight(params *chaincfg.Params) int32 {
	genesisTime := params.GenesisBlock.Header.Timestamp
	elapsed := time.Since(genesisTime)
	// ~10 minutes per block
	return int32(elapsed.Minutes() / 10.0)
}

// UpdateAddresses updates the watched addresses and restarts the rescan.
func (nc *NeutrinoClient) UpdateAddresses(addresses []string) error {
	if nc.rescan != nil {
		// Add new addresses to running rescan
		newAddrs := make([]btcutil.Address, 0)
		for _, addrStr := range addresses {
			addr, err := btcutil.DecodeAddress(addrStr, nc.chainParams)
			if err != nil {
				continue
			}
			newAddrs = append(newAddrs, addr)
		}
		if len(newAddrs) > 0 {
			return nc.rescan.Update(neutrino.AddAddrs(newAddrs...))
		}
	}
	nc.addresses = addresses
	return nil
}

// IsSynced returns true if the chain service is synced to the tip.
func (nc *NeutrinoClient) IsSynced() bool {
	return nc.chainService.IsCurrent()
}

// BestBlockHeight returns the best known block height.
func (nc *NeutrinoClient) BestBlockHeight() (int32, error) {
	best, err := nc.chainService.BestBlock()
	if err != nil {
		return 0, err
	}
	return best.Height, nil
}

// GetBlockHash returns the block hash at a given height.
func (nc *NeutrinoClient) GetBlockHash(height int64) (*chainhash.Hash, error) {
	return nc.chainService.GetBlockHash(height)
}
