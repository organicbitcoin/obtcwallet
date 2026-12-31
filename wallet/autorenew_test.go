package wallet

import (
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

func TestDefaultAutoRenewPolicyDirect(t *testing.T) {
	p := DefaultAutoRenewPolicy()
	if p.Enabled {
		t.Fatalf("default should be disabled")
	}
	if p.WindowStartBlocks < p.WindowEndBlocks {
		t.Fatalf("default window invalid")
	}
}

func TestDefaultAutoRenewRuntimeConfigDirect(t *testing.T) {
	cfg := DefaultAutoRenewRuntimeConfig()
	if cfg.Interval <= 0 {
		t.Fatalf("default interval should be positive")
	}
	if cfg.FailureBackoff <= 0 {
		t.Fatalf("default failure backoff should be positive")
	}
	if cfg.Policy.MaxUtxosPerRun <= 0 {
		t.Fatalf("default max utxos should be positive")
	}
	if cfg.Policy.Enabled {
		t.Fatalf("default runtime config should be disabled")
	}
}

func TestValidateAutoRenewPolicyDirect(t *testing.T) {
	ok := AutoRenewPolicy{Enabled: true, WindowStartBlocks: 100, WindowEndBlocks: 50, MaxUtxosPerRun: 10, MaxFeeRateSatPerKB: 1000}
	if err := ValidateAutoRenewPolicy(ok); err != nil {
		t.Fatalf("expected valid policy, got %v", err)
	}

	bad := ok
	bad.WindowStartBlocks = 1
	bad.WindowEndBlocks = 2
	if err := ValidateAutoRenewPolicy(bad); err == nil {
		t.Fatalf("expected invalid window error")
	}

	bad = ok
	bad.MaxUtxosPerRun = 0
	if err := ValidateAutoRenewPolicy(bad); err == nil {
		t.Fatalf("expected invalid max utxos error")
	}
}

func TestValidateAutoRenewRuntimeConfigDirect(t *testing.T) {
	cfg := DefaultAutoRenewRuntimeConfig()
	cfg.Policy.Enabled = true
	cfg.Amount = btcutil.Amount(50_000)
	if err := ValidateAutoRenewRuntimeConfig(cfg); err != nil {
		t.Fatalf("expected valid runtime config, got %v", err)
	}

	bad := cfg
	bad.Amount = 0
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected amount validation error when enabled")
	}

	bad = cfg
	bad.Interval = 0
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected interval validation error")
	}

	bad = cfg
	bad.FailureBackoff = -1
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected failure backoff validation error")
	}

	bad = cfg
	bad.MaxRenewAmountPerRun = -1
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected max renew amount per run validation error")
	}

	bad = cfg
	bad.MinConf = -1
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected minconf validation error")
	}

	bad = cfg
	bad.ExpiryWindowBlocks = 0
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected expiry window validation error")
	}

	bad = cfg
	bad.MaxRenewAmountPerRun = cfg.Amount - 1
	if err := ValidateAutoRenewRuntimeConfig(bad); err == nil {
		t.Fatalf("expected max renew amount >= amount validation error")
	}
}

func TestAutoRenewBackoffDirect(t *testing.T) {
	cfg := DefaultAutoRenewRuntimeConfig()
	cfg.FailureBackoff = time.Minute
	now := time.Unix(1000, 0)
	w := &Wallet{}

	w.updateAutoRenewBackoff(cfg, now, 1)
	if got := w.autoRenewBackoffRemaining(now.Add(30 * time.Second)); got != 30*time.Second {
		t.Fatalf("unexpected backoff remaining: %v", got)
	}

	w.updateAutoRenewBackoff(cfg, now.Add(time.Minute), 0)
	if got := w.autoRenewBackoffRemaining(now.Add(time.Minute)); got != 0 {
		t.Fatalf("expected backoff to clear after successful run, got %v", got)
	}

	cfg.FailureBackoff = 0
	w.updateAutoRenewBackoff(cfg, now, 1)
	if got := w.autoRenewBackoffRemaining(now); got != 0 {
		t.Fatalf("expected zero backoff setting to stay clear, got %v", got)
	}
}

func TestNormalizeAutoRenewRuntimeConfigDirect(t *testing.T) {
	cfg := AutoRenewRuntimeConfig{
		Policy: DefaultAutoRenewPolicy(),
	}
	cfg = normalizeAutoRenewRuntimeConfig(cfg)
	if cfg.Interval != 30*time.Minute {
		t.Fatalf("unexpected default interval after normalization: %v", cfg.Interval)
	}
	if cfg.Label == "" {
		t.Fatalf("label should be defaulted")
	}
}

func TestIsInAutoRenewWindowDirect(t *testing.T) {
	p := AutoRenewPolicy{Enabled: true, WindowStartBlocks: 100, WindowEndBlocks: 50, MaxUtxosPerRun: 10, MaxFeeRateSatPerKB: 1000}
	if !IsInAutoRenewWindow(75, p) {
		t.Fatalf("75 should be in window")
	}
	if IsInAutoRenewWindow(120, p) {
		t.Fatalf("120 should be out of window")
	}
	if IsInAutoRenewWindow(40, p) {
		t.Fatalf("40 should be out of window")
	}
	p.Enabled = false
	if IsInAutoRenewWindow(75, p) {
		t.Fatalf("disabled policy should always be false")
	}
}

func TestSelectAutoRenewCandidatesDirect(t *testing.T) {
	p := AutoRenewPolicy{Enabled: true, WindowStartBlocks: 100, WindowEndBlocks: 50, MaxUtxosPerRun: 2, MaxFeeRateSatPerKB: 1000}
	items := []ExpiryInfo{
		{BlocksToExpiry: 120},
		{BlocksToExpiry: 90},
		{BlocksToExpiry: 70},
		{BlocksToExpiry: 40},
	}
	idx := SelectAutoRenewCandidates(items, p)
	if len(idx) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(idx))
	}
	if idx[0] != 1 || idx[1] != 2 {
		t.Fatalf("unexpected selected indexes: %v", idx)
	}
}

func TestLimitAutoRenewCandidatesByBudgetDirect(t *testing.T) {
	mkCandidate := func(id byte) autoRenewCandidate {
		var h chainhash.Hash
		h[0] = id
		return autoRenewCandidate{outpoint: wire.OutPoint{Hash: h, Index: 0}}
	}

	candidates := []autoRenewCandidate{mkCandidate(1), mkCandidate(2), mkCandidate(3)}
	renewAmount := btcutil.Amount(1000)

	if got := limitAutoRenewCandidatesByBudget(candidates, renewAmount, 0); len(got) != 3 {
		t.Fatalf("expected unlimited budget to keep all candidates, got=%d", len(got))
	}

	if got := limitAutoRenewCandidatesByBudget(candidates, renewAmount, 500); len(got) != 0 {
		t.Fatalf("expected too-small budget to remove all candidates, got=%d", len(got))
	}

	if got := limitAutoRenewCandidatesByBudget(candidates, renewAmount, 2000); len(got) != 2 {
		t.Fatalf("expected budget to cap candidates to 2, got=%d", len(got))
	}
}

func TestAutoRenewWindowWarnings(t *testing.T) {
	for _, params := range []*chaincfg.Params{
		&chaincfg.ObtcRegTestParams, &chaincfg.ObtcTestNetParams,
		&chaincfg.ObtcMainNetParams, &chaincfg.ObtcMainNet72hParams,
	} {
		cfg := DefaultAutoRenewRuntimeConfig()
		cfg.ExpiryWindowBlocks = chaincfg.GetExpiryParams(params).WindowBlocks
		if warnings := autoRenewWindowWarnings(cfg, params); len(warnings) != 0 {
			t.Fatalf("%s disabled: %v", params.Name, warnings)
		}
		cfg.Policy.Enabled = true
		if warnings := autoRenewWindowWarnings(cfg, params); len(warnings) != 1 {
			t.Fatalf("%s expected unreachable window warning: %v", params.Name, warnings)
		}
		cfg.Policy.WindowEndBlocks = 2
		if warnings := autoRenewWindowWarnings(cfg, params); len(warnings) != 0 {
			t.Fatalf("%s reachable window: %v", params.Name, warnings)
		}
		cfg.Policy.WindowStartBlocks, cfg.Policy.WindowEndBlocks = 1, 0
		if warnings := autoRenewWindowWarnings(cfg, params); len(warnings) == 0 {
			t.Fatalf("%s missing too-late warning", params.Name)
		}
	}
}

func TestAutoRenewConfigChangeInvalidatesTimer(t *testing.T) {
	w := &Wallet{chainParams: &chaincfg.ObtcRegTestParams}
	cfg := DefaultAutoRenewRuntimeConfig()
	cfg.Policy.Enabled = true
	cfg.Amount = 1_000
	if err := w.ConfigureAutoRenew(cfg); err != nil {
		t.Fatal(err)
	}
	old, changed := w.autoRenewConfigSnapshot()
	if !old.Policy.Enabled || old.ExpiryWindowBlocks != 144 {
		t.Fatalf("unexpected resolved policy: %+v", old)
	}
	cfg.Policy.Enabled = false
	if err := w.ConfigureAutoRenew(cfg); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	default:
		t.Fatal("prior timer remains active")
	}
	now := time.Now()
	w.updateAutoRenewBackoff(old, now, 1)
	if w.autoRenewBackoffRemaining(now) != 0 {
		t.Fatal("stale run reintroduced backoff after disable")
	}
}
