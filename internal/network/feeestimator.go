package network

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/lightninglabs/neutrino"
	"go.etcd.io/bbolt"
)

var (
	feeBucket    = []byte("fees")
	feeKey       = []byte("estimate")
	feeTimeKey   = []byte("timestamp")
	feeCacheTTL  = 10 * time.Minute
)

// FeeEstimator estimates fee rates from recent blocks.
type FeeEstimator struct {
	cs          *neutrino.ChainService
	chainParams *chaincfg.Params
	db          *bbolt.DB
}

// NewFeeEstimator creates a new block-based fee estimator.
func NewFeeEstimator(cs *neutrino.ChainService, chainParams *chaincfg.Params, dbPath string) (*FeeEstimator, error) {
	db, err := bbolt.Open(dbPath, 0600, nil)
	if err != nil {
		return nil, fmt.Errorf("opening fee db: %w", err)
	}

	err = db.Update(func(tx *bbolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(feeBucket)
		return err
	})
	if err != nil {
		db.Close()
		return nil, err
	}

	return &FeeEstimator{
		cs:          cs,
		chainParams: chainParams,
		db:          db,
	}, nil
}

// Close closes the underlying database.
func (fe *FeeEstimator) Close() error {
	return fe.db.Close()
}

// Estimate returns fee rate estimates based on recent blocks.
func (fe *FeeEstimator) Estimate() (*FeeEstimate, error) {
	// Check cache
	cached, err := fe.getCached()
	if err == nil && cached != nil {
		return cached, nil
	}

	// Compute from recent blocks
	estimate, err := fe.computeFromBlocks()
	if err != nil {
		return nil, err
	}

	// Cache result
	_ = fe.cache(estimate)
	return estimate, nil
}

func (fe *FeeEstimator) computeFromBlocks() (*FeeEstimate, error) {
	bestBlock, err := fe.cs.BestBlock()
	if err != nil {
		return nil, fmt.Errorf("getting best block: %w", err)
	}

	bestHeight := bestBlock.Height
	numBlocks := int32(6)
	if bestHeight < numBlocks {
		numBlocks = bestHeight
	}
	if numBlocks == 0 {
		return &FeeEstimate{
			FastestFee:  10,
			HalfHourFee: 5,
			HourFee:     2,
			EconomyFee:  1,
			MinimumFee:  1,
		}, nil
	}

	var totalFeeRate float64
	counted := 0

	for i := int32(0); i < numBlocks; i++ {
		height := bestHeight - i
		hash, err := fe.cs.GetBlockHash(int64(height))
		if err != nil {
			continue
		}

		block, err := fe.cs.GetBlock(*hash)
		if err != nil {
			continue
		}

		// Compute block subsidy
		subsidy := blockSubsidy(height, fe.chainParams)

		// Coinbase reward = subsidy + total fees
		msgBlock := block.MsgBlock()
		if len(msgBlock.Transactions) == 0 {
			continue
		}

		var coinbaseValue int64
		for _, out := range msgBlock.Transactions[0].TxOut {
			coinbaseValue += out.Value
		}

		totalFees := coinbaseValue - subsidy
		if totalFees < 0 {
			totalFees = 0
		}

		// Estimate total block weight (sum of all tx serialized sizes * 4 as rough weight)
		var blockWeight int64
		for _, tx := range msgBlock.Transactions[1:] { // skip coinbase
			blockWeight += int64(tx.SerializeSize()) * 4
		}

		if blockWeight > 0 {
			// fee rate in sat/vB = totalFees / (blockWeight / 4)
			feeRate := float64(totalFees) / (float64(blockWeight) / 4.0)
			totalFeeRate += feeRate
			counted++
		}
	}

	if counted == 0 {
		return &FeeEstimate{
			FastestFee:  10,
			HalfHourFee: 5,
			HourFee:     2,
			EconomyFee:  1,
			MinimumFee:  1,
		}, nil
	}

	avgFeeRate := totalFeeRate / float64(counted)

	fastest := int(math.Ceil(avgFeeRate * 2.0))
	halfHour := int(math.Ceil(avgFeeRate * 1.5))
	hour := int(math.Ceil(avgFeeRate))
	economy := int(math.Ceil(avgFeeRate * 0.5))

	if fastest < 2 {
		fastest = 2
	}
	if halfHour < 2 {
		halfHour = 2
	}
	if hour < 1 {
		hour = 1
	}
	if economy < 1 {
		economy = 1
	}

	return &FeeEstimate{
		FastestFee:  fastest,
		HalfHourFee: halfHour,
		HourFee:     hour,
		EconomyFee:  economy,
		MinimumFee:  1,
	}, nil
}

func blockSubsidy(height int32, params *chaincfg.Params) int64 {
	subsidyHalvingInterval := int32(params.SubsidyReductionInterval)
	if subsidyHalvingInterval == 0 {
		subsidyHalvingInterval = 210000
	}
	halvings := height / subsidyHalvingInterval
	if halvings >= 64 {
		return 0
	}
	subsidy := int64(50 * 1e8) // 50 BTC in sats
	subsidy >>= uint(halvings)
	return subsidy
}

func (fe *FeeEstimator) getCached() (*FeeEstimate, error) {
	var estimate *FeeEstimate
	err := fe.db.View(func(tx *bbolt.Tx) error {
		b := tx.Bucket(feeBucket)

		// Check timestamp
		tsData := b.Get(feeTimeKey)
		if tsData == nil || len(tsData) < 8 {
			return fmt.Errorf("no cached estimate")
		}
		ts := int64(binary.BigEndian.Uint64(tsData))
		cached := time.Unix(ts, 0)
		if time.Since(cached) > feeCacheTTL {
			return fmt.Errorf("cache expired")
		}

		data := b.Get(feeKey)
		if data == nil {
			return fmt.Errorf("no cached estimate")
		}
		estimate = &FeeEstimate{}
		return json.Unmarshal(data, estimate)
	})
	return estimate, err
}

func (fe *FeeEstimator) cache(estimate *FeeEstimate) error {
	return fe.db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket(feeBucket)
		data, err := json.Marshal(estimate)
		if err != nil {
			return err
		}
		if err := b.Put(feeKey, data); err != nil {
			return err
		}
		tsBuf := make([]byte, 8)
		binary.BigEndian.PutUint64(tsBuf, uint64(time.Now().Unix()))
		return b.Put(feeTimeKey, tsBuf)
	})
}
