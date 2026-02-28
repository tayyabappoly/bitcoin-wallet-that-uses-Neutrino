// Package network provides the Neutrino (BIP 157/158) P2P light client
// for querying addresses, UTXOs, transactions, and broadcasting raw transactions.
package network

// AddressInfo represents address balance information.
type AddressInfo struct {
	Address      string   `json:"address"`
	ChainStats   AddrStats `json:"chain_stats"`
	MempoolStats AddrStats `json:"mempool_stats"`
}

// AddrStats holds funding/spending statistics for an address.
type AddrStats struct {
	FundedTxoCount int   `json:"funded_txo_count"`
	FundedTxoSum   int64 `json:"funded_txo_sum"`
	SpentTxoCount  int   `json:"spent_txo_count"`
	SpentTxoSum    int64 `json:"spent_txo_sum"`
}

// Balance returns the confirmed and total (confirmed + unconfirmed) balance.
func (a *AddressInfo) Balance() (confirmed int64, total int64) {
	confirmed = a.ChainStats.FundedTxoSum - a.ChainStats.SpentTxoSum
	unconfirmed := a.MempoolStats.FundedTxoSum - a.MempoolStats.SpentTxoSum
	total = confirmed + unconfirmed
	return
}

// UTXO represents an unspent transaction output.
type UTXO struct {
	TxID   string `json:"txid"`
	Vout   uint32 `json:"vout"`
	Status struct {
		Confirmed   bool   `json:"confirmed"`
		BlockHeight int    `json:"block_height"`
		BlockHash   string `json:"block_hash"`
		BlockTime   int64  `json:"block_time"`
	} `json:"status"`
	Value int64 `json:"value"`
}

// Transaction represents a transaction.
type Transaction struct {
	TxID     string `json:"txid"`
	Version  int    `json:"version"`
	Locktime int    `json:"locktime"`
	Vin      []Vin  `json:"vin"`
	Vout     []Vout `json:"vout"`
	Size     int    `json:"size"`
	Weight   int    `json:"weight"`
	Fee      int    `json:"fee"`
	Status   struct {
		Confirmed   bool   `json:"confirmed"`
		BlockHeight int    `json:"block_height"`
		BlockHash   string `json:"block_hash"`
		BlockTime   int64  `json:"block_time"`
	} `json:"status"`
}

// Vin represents a transaction input.
type Vin struct {
	TxID         string `json:"txid"`
	Vout         uint32 `json:"vout"`
	Prevout      *Vout  `json:"prevout"`
	ScriptSig    string `json:"scriptsig"`
	ScriptSigAsm string `json:"scriptsig_asm"`
	Sequence     uint32 `json:"sequence"`
}

// Vout represents a transaction output.
type Vout struct {
	ScriptPubKey     string `json:"scriptpubkey"`
	ScriptPubKeyAsm  string `json:"scriptpubkey_asm"`
	ScriptPubKeyType string `json:"scriptpubkey_type"`
	ScriptPubKeyAddr string `json:"scriptpubkey_address"`
	Value            int64  `json:"value"`
}

// FeeEstimate represents recommended fee rates.
type FeeEstimate struct {
	FastestFee  int `json:"fastestFee"`
	HalfHourFee int `json:"halfHourFee"`
	HourFee     int `json:"hourFee"`
	EconomyFee  int `json:"economyFee"`
	MinimumFee  int `json:"minimumFee"`
}
