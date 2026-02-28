package network

import (
	"encoding/binary"
	"encoding/json"
	"fmt"

	"go.etcd.io/bbolt"
)

var (
	utxoBucket    = []byte("utxos")   // address -> JSON([]UTXO)
	undoBucket    = []byte("undo")    // height(8 bytes) -> JSON(undoEntry)
	syncBucket    = []byte("sync")    // "height" -> 8 bytes
	syncHeightKey = []byte("height")
	versionKey    = []byte("version")

	// Increment this to force a full rescan (wipes UTXO + undo data).
	currentVersion = []byte{4}
)

// undoEntry stores changes for a block to support reorg rollback.
type undoEntry struct {
	Added   map[string][]UTXO `json:"added"`   // address -> UTXOs added in this block
	Removed map[string][]UTXO `json:"removed"` // address -> UTXOs removed in this block
}

// UTXOIndex tracks UTXOs per address in a bbolt database.
type UTXOIndex struct {
	db *bbolt.DB
}

// NewUTXOIndex opens or creates a UTXO index at the given path.
// If the on-disk schema version doesn't match, all data is wiped to force a
// clean rescan (handles stale state from prior bugs).
func NewUTXOIndex(dbPath string) (*UTXOIndex, error) {
	db, err := bbolt.Open(dbPath, 0600, &bbolt.Options{NoSync: false})
	if err != nil {
		return nil, fmt.Errorf("opening utxo index: %w", err)
	}

	err = db.Update(func(tx *bbolt.Tx) error {
		// Ensure all buckets exist.
		for _, b := range [][]byte{utxoBucket, undoBucket, syncBucket} {
			if _, err := tx.CreateBucketIfNotExists(b); err != nil {
				return err
			}
		}

		// Check schema version; wipe if stale.
		sb := tx.Bucket(syncBucket)
		v := sb.Get(versionKey)
		if !bytesEqual(v, currentVersion) {
			// Wipe and recreate utxo + undo buckets, reset sync height.
			for _, name := range [][]byte{utxoBucket, undoBucket} {
				if err := tx.DeleteBucket(name); err != nil {
					return err
				}
				if _, err := tx.CreateBucket(name); err != nil {
					return err
				}
			}
			_ = sb.Delete(syncHeightKey)
			return sb.Put(versionKey, currentVersion)
		}
		return nil
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("creating utxo buckets: %w", err)
	}

	return &UTXOIndex{db: db}, nil
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Close closes the underlying database.
func (idx *UTXOIndex) Close() error {
	return idx.db.Close()
}

// AddUTXO adds a UTXO to an address, recording the undo entry for the given block height.
func (idx *UTXOIndex) AddUTXO(address string, utxo UTXO, height int32) error {
	return idx.db.Update(func(tx *bbolt.Tx) error {
		// Add to address UTXOs
		b := tx.Bucket(utxoBucket)
		utxos := idx.getUTXOsFromBucket(b, address)
		utxos = append(utxos, utxo)
		if err := idx.putUTXOs(b, address, utxos); err != nil {
			return err
		}

		// Record undo
		return idx.recordUndo(tx, height, address, utxo, true)
	})
}

// RemoveUTXO removes a UTXO by txid:vout from an address.
func (idx *UTXOIndex) RemoveUTXO(address string, txid string, vout uint32, height int32) error {
	return idx.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(utxoBucket)
		utxos := idx.getUTXOsFromBucket(b, address)

		var removed *UTXO
		filtered := utxos[:0]
		for i := range utxos {
			if utxos[i].TxID == txid && utxos[i].Vout == vout {
				removed = &utxos[i]
			} else {
				filtered = append(filtered, utxos[i])
			}
		}

		if err := idx.putUTXOs(b, address, filtered); err != nil {
			return err
		}

		if removed != nil {
			return idx.recordUndo(tx, height, address, *removed, false)
		}
		return nil
	})
}

// GetUTXOs returns all UTXOs for an address.
func (idx *UTXOIndex) GetUTXOs(address string) ([]UTXO, error) {
	var utxos []UTXO
	err := idx.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(utxoBucket)
		utxos = idx.getUTXOsFromBucket(b, address)
		return nil
	})
	return utxos, err
}

// GetBalance returns the total confirmed balance for an address.
func (idx *UTXOIndex) GetBalance(address string) (int64, error) {
	utxos, err := idx.GetUTXOs(address)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, u := range utxos {
		total += u.Value
	}
	return total, nil
}

// RollbackBlock reverses all UTXO changes made at the given block height.
func (idx *UTXOIndex) RollbackBlock(height int32) error {
	return idx.db.Update(func(tx *bbolt.Tx) error {
		ub := tx.Bucket(undoBucket)
		key := heightKey(height)
		data := ub.Get(key)
		if data == nil {
			return nil
		}

		var entry undoEntry
		if err := json.Unmarshal(data, &entry); err != nil {
			return fmt.Errorf("decoding undo entry: %w", err)
		}

		b := tx.Bucket(utxoBucket)

		// Reverse additions (remove UTXOs that were added)
		for addr, addedUTXOs := range entry.Added {
			utxos := idx.getUTXOsFromBucket(b, addr)
			for _, au := range addedUTXOs {
				filtered := utxos[:0]
				for _, u := range utxos {
					if u.TxID != au.TxID || u.Vout != au.Vout {
						filtered = append(filtered, u)
					}
				}
				utxos = filtered
			}
			if err := idx.putUTXOs(b, addr, utxos); err != nil {
				return err
			}
		}

		// Reverse removals (re-add UTXOs that were removed)
		for addr, removedUTXOs := range entry.Removed {
			utxos := idx.getUTXOsFromBucket(b, addr)
			utxos = append(utxos, removedUTXOs...)
			if err := idx.putUTXOs(b, addr, utxos); err != nil {
				return err
			}
		}

		return ub.Delete(key)
	})
}

// SetSyncHeight stores the last synced block height.
func (idx *UTXOIndex) SetSyncHeight(height int32) error {
	return idx.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(syncBucket)
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, uint32(height))
		return b.Put(syncHeightKey, buf)
	})
}

// GetSyncHeight returns the last synced block height.
func (idx *UTXOIndex) GetSyncHeight() (int32, error) {
	var height int32
	err := idx.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(syncBucket)
		data := b.Get(syncHeightKey)
		if data == nil {
			return nil
		}
		height = int32(binary.BigEndian.Uint32(data))
		return nil
	})
	return height, err
}

func (idx *UTXOIndex) getUTXOsFromBucket(b *bbolt.Bucket, address string) []UTXO {
	data := b.Get([]byte(address))
	if data == nil {
		return nil
	}
	var utxos []UTXO
	_ = json.Unmarshal(data, &utxos)
	return utxos
}

func (idx *UTXOIndex) putUTXOs(b *bbolt.Bucket, address string, utxos []UTXO) error {
	if len(utxos) == 0 {
		return b.Delete([]byte(address))
	}
	data, err := json.Marshal(utxos)
	if err != nil {
		return err
	}
	return b.Put([]byte(address), data)
}

func (idx *UTXOIndex) recordUndo(tx *bbolt.Tx, height int32, address string, utxo UTXO, added bool) error {
	ub := tx.Bucket(undoBucket)
	key := heightKey(height)

	var entry undoEntry
	data := ub.Get(key)
	if data != nil {
		_ = json.Unmarshal(data, &entry)
	}
	if entry.Added == nil {
		entry.Added = make(map[string][]UTXO)
	}
	if entry.Removed == nil {
		entry.Removed = make(map[string][]UTXO)
	}

	if added {
		entry.Added[address] = append(entry.Added[address], utxo)
	} else {
		entry.Removed[address] = append(entry.Removed[address], utxo)
	}

	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	return ub.Put(key, encoded)
}

func heightKey(height int32) []byte {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, uint32(height))
	return buf
}
