package network

import (
	"encoding/binary"
	"encoding/json"
	"fmt"

	"go.etcd.io/bbolt"
)

var (
	txBucket       = []byte("txs")       // txid -> JSON(Transaction)
	txHeightBucket = []byte("txheight")  // height(4 bytes) -> JSON([]txid)
	txMetaBucket   = []byte("txmeta")    // version key

	currentTxVersion = []byte{4}
)

// TxIndex stores wallet-related transactions in a bbolt database.
type TxIndex struct {
	db *bbolt.DB
}

// NewTxIndex opens or creates a transaction index at the given path.
// If the on-disk schema version doesn't match, all data is wiped.
func NewTxIndex(dbPath string) (*TxIndex, error) {
	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{NoSync: false})
	if err != nil {
		return nil, fmt.Errorf("opening tx index: %w", err)
	}

	err = db.Update(func(tx *bbolt.Tx) error {
		for _, b := range [][]byte{txBucket, txHeightBucket, txMetaBucket} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return err
			}
		}

		mb := tx.Bucket(txMetaBucket)
		v := mb.Get(versionKey)
		if !bytesEqual(v, currentTxVersion) {
			for _, name := range [][]byte{txBucket, txHeightBucket} {
				if err := tx.DeleteBucket(name); err != nil {
					return err
				}
				if _, err := tx.CreateBucket(name); err != nil {
					return err
				}
			}
			return mb.Put(versionKey, currentTxVersion)
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("creating tx buckets: %w", err)
	}

	return &TxIndex{db: db}, nil
}

// Close closes the underlying database.
func (idx *TxIndex) Close() error {
	return idx.db.Close()
}

// IndexTx stores a transaction and associates it with a block height.
func (idx *TxIndex) IndexTx(transaction *Transaction, height int32) error {
	return idx.db.Update(func(tx *bbolt.Tx) error {
		// Store the transaction
		b := tx.Bucket(txBucket)
		data, err := json.Marshal(transaction)
		if err != nil {
			return fmt.Errorf("marshaling transaction: %w", err)
		}
		if err := b.Put([]byte(transaction.TxID), data); err != nil {
			return err
		}

		// Associate txid with height
		hb := tx.Bucket(txHeightBucket)
		key := txHeightKey(height)
		var txids []string
		if existing := hb.Get(key); existing != nil {
			_ = json.Unmarshal(existing, &txids)
		}
		txids = append(txids, transaction.TxID)
		encoded, err := json.Marshal(txids)
		if err != nil {
			return err
		}
		return hb.Put(key, encoded)
	})
}

// GetTx retrieves a transaction by its txid.
func (idx *TxIndex) GetTx(txid string) (*Transaction, error) {
	var transaction *Transaction
	err := idx.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(txBucket)
		data := b.Get([]byte(txid))
		if data == nil {
			return fmt.Errorf("transaction %s not found (only wallet-related transactions are indexed)", txid)
		}
		transaction = &Transaction{}
		return json.Unmarshal(data, transaction)
	})
	return transaction, err
}

// RollbackBlock removes all transactions associated with a given block height.
func (idx *TxIndex) RollbackBlock(height int32) error {
	return idx.db.Update(func(tx *bbolt.Tx) error {
		hb := tx.Bucket(txHeightBucket)
		key := txHeightKey(height)
		data := hb.Get(key)
		if data == nil {
			return nil
		}

		var txids []string
		if err := json.Unmarshal(data, &txids); err != nil {
			return fmt.Errorf("decoding txids for height %d: %w", height, err)
		}

		b := tx.Bucket(txBucket)
		for _, txid := range txids {
			if err := b.Delete([]byte(txid)); err != nil {
				return err
			}
		}

		return hb.Delete(key)
	})
}

func txHeightKey(height int32) []byte {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, uint32(height))
	return buf
}
