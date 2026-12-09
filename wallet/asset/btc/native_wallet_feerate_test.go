//go:build !harness

// This code is available on the terms of the project LICENSE.md file,
// also available online at https://blueoakcouncil.org/license/1.0.0.

package btc

import (
	"context"
	"testing"
	"time"

	"github.com/bisoncraft/caribou/util/feeratefetcher"
	"github.com/bisoncraft/caribou/wallet/asset"
	"github.com/btcsuite/btcd/chaincfg"
)

// constFeeSource returns a fee-rate source that always reports rate.
func constFeeSource(name string, rank uint, rate uint64) *feeratefetcher.SourceConfig {
	return &feeratefetcher.SourceConfig{
		Name:   name,
		Rank:   rank,
		Period: time.Hour,
		F: func(context.Context) (uint64, time.Duration, error) {
			return rate, 0, nil
		},
	}
}

// TestFeeRateAboveMax checks that the wallet does not use a fee rate above the
// asset's MaxFeeRate: such a source is passed over for the next one, and with
// no other source there is no rate.
func TestFeeRateAboveMax(t *testing.T) {
	newWallet := func(sources ...*feeratefetcher.SourceConfig) *NativeWallet {
		cc := btcElectrumChainConfig(&chaincfg.MainNetParams)
		info := *cc.Info
		info.MaxFeeRate = 1_000
		cc.Info = &info
		cc.FeeRateSources = sources
		w := NewNativeWallet(cc, &asset.WalletConfig{PeersChange: func(uint32, error) {}}, tLogger)
		w.ctx.Store(tCtx)
		return w
	}

	w := newWallet(constFeeSource("hi", 1, 5_000), constFeeSource("lo", 2, 7))
	if rate := w.FeeRate(); rate != 7 {
		t.Fatalf("fee rate = %d, want 7 from the source below the maximum", rate)
	}

	w = newWallet(constFeeSource("hi", 1, 5_000))
	if rate := w.FeeRate(); rate != 0 {
		t.Fatalf("fee rate = %d, want none when every source is above the maximum", rate)
	}

	w = newWallet(constFeeSource("ok", 1, 1_000))
	if rate := w.FeeRate(); rate != 1_000 {
		t.Fatalf("fee rate = %d, want 1000", rate)
	}
}
