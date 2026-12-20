package budget

import (
	"strings"
	"testing"
	"time"
)

func TestParseConfig_ValidAndDefaults(t *testing.T) {
	t.Parallel()
	raw := `
# comment
[pricing."claude-opus-5-5"]
input_per_mtok = 15.0
cache_write_per_mtok = 18.75
cache_read_per_mtok = 1.5
output_per_mtok = 75.0

[tributaries.pipeline]
envelope_usd = 200.0
period = "weekly"
hard_cap_usd = 25.0
reviewed_period = "2026-W50"
`
	cfg, err := ParseConfig(raw)
	if err != nil {
		t.Fatalf("ParseConfig failed: %v", err)
	}
	if !cfg.Present {
		t.Fatalf("expected Present=true")
	}
	p, ok := cfg.PricingFor("claude-opus-5-5", "high")
	if !ok || p.OutputPerMTok != 75.0 {
		t.Fatalf("PricingFor fallback failed: ok=%v p=%+v", ok, p)
	}
	tc, ok := cfg.Tributary("pipeline")
	if !ok {
		t.Fatalf("missing tributary pipeline")
	}
	if tc.WarnPct != 85 || !tc.BoardWarning {
		t.Fatalf("expected defaults warn_pct=85 board_warning=true, got %+v", tc)
	}
}

func TestParseConfig_Rejections(t *testing.T) {
	t.Parallel()
	base := `[pricing."m"]
input_per_mtok = 1
cache_write_per_mtok = 1
cache_read_per_mtok = 1
output_per_mtok = 1

[tributaries.pipe]
envelope_usd = 10
period = "weekly"
hard_cap_usd = 2
`
	cases := []struct {
		name string
		body string
	}{
		{"unknown section", "[other.x]\na = 1\n"},
		{"key outside section", "envelope_usd = 10\n"},
		{"duplicate section", base + "\n[tributaries.pipe]\nenvelope_usd = 5\nperiod = \"weekly\"\nhard_cap_usd = 1\n"},
		{"duplicate key", strings.Replace(base, "envelope_usd = 10", "envelope_usd = 10\nenvelope_usd = 20", 1)},
		{"unknown key", base + "bogus = true\n"},
		{"zero envelope", strings.Replace(base, "envelope_usd = 10", "envelope_usd = 0", 1)},
		{"negative hard cap", strings.Replace(base, "hard_cap_usd = 2", "hard_cap_usd = -1", 1)},
		{"nan envelope", strings.Replace(base, "envelope_usd = 10", "envelope_usd = nan", 1)},
		{"inf hard cap", strings.Replace(base, "hard_cap_usd = 2", "hard_cap_usd = inf", 1)},
		{"bad period", strings.Replace(base, `period = "weekly"`, `period = "daily"`, 1)},
		{"warn_pct 0", base + "warn_pct = 0\n"},
		{"warn_pct 100", base + "warn_pct = 100\n"},
		{"bad board_warning", base + "board_warning = \"yes\"\n"},
		{"mismatched reviewed_period", base + "reviewed_period = \"2026-12\"\n"},
		{"negative pricing", strings.Replace(base, "output_per_mtok = 1", "output_per_mtok = -0.1", 1)},
		{"missing pricing key", strings.Replace(base, "cache_read_per_mtok = 1\n", "", 1)},
	}
	for _, tc := range cases {
		_, err := ParseConfig(tc.body)
		if err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), "origin/main:"+ConfigPath) {
			t.Errorf("%s: error %q missing origin/main:%s", tc.name, err.Error(), ConfigPath)
		}
	}
}

func TestPeriodBoundariesAndEvaluate(t *testing.T) {
	t.Parallel()
	// Sunday 2026-12-20 belongs to ISO week 2026-W51; Monday 2026-12-21 starts 2026-W52.
	sun := time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC)
	mon := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	kSun, _, _, err := PeriodFor("weekly", sun)
	if err != nil || kSun != "2026-W51" {
		t.Fatalf("sun week = %q err=%v, want 2026-W51", kSun, err)
	}
	kMon, _, _, err := PeriodFor("weekly", mon)
	if err != nil || kMon != "2026-W52" {
		t.Fatalf("mon week = %q err=%v, want 2026-W52", kMon, err)
	}

	cfg := TributaryConfig{Name: "pipe", Period: "weekly", EnvelopeUSD: 100, HardCapUSD: 10, WarnPct: 85, BoardWarning: true}
	rows := []LedgerRow{{When: sun, Tributary: "pipe", Period: "2026-W51", CostUSD: 100}}

	// Same period spent -> wall-spent even if reviewed_period == 2026-W51.
	cfgSame := cfg
	cfgSame.ReviewedPeriod = "2026-W51"
	st, err := Evaluate(cfgSame, rows, sun)
	if err != nil || st.State != StateWallSpent || !st.Blocked {
		t.Fatalf("same-period review bypass check failed: st=%+v err=%v", st, err)
	}

	// Next period unreviewed -> review (blocked).
	st, err = Evaluate(cfg, rows, mon)
	if err != nil || st.State != StateReview || !st.Blocked || st.TrippedPeriod != "2026-W51" {
		t.Fatalf("next-period unreviewed check failed: st=%+v err=%v", st, err)
	}

	// Next period with reviewed_period = 2026-W51 -> ok.
	cfgRev := cfg
	cfgRev.ReviewedPeriod = "2026-W51"
	st, err = Evaluate(cfgRev, rows, mon)
	if err != nil || st.State != StateOK || st.Blocked {
		t.Fatalf("next-period reviewed check failed: st=%+v err=%v", st, err)
	}

	// Warn threshold at exactly 85%.
	warnRows := []LedgerRow{{When: mon, Tributary: "pipe", Period: "2026-W52", CostUSD: 85}}
	st, err = Evaluate(cfgRev, warnRows, mon)
	if err != nil || st.State != StateWarn || st.Blocked {
		t.Fatalf("warn threshold check failed: st=%+v err=%v", st, err)
	}
}

func TestMultiThemeCheckStartAndHardCapFor(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cfg := Config{
		Present: true,
		Tributaries: map[string]TributaryConfig{
			"a": {Name: "a", Period: "monthly", EnvelopeUSD: 50, HardCapUSD: 10, WarnPct: 85, BoardWarning: true},
			"b": {Name: "b", Period: "monthly", EnvelopeUSD: 50, HardCapUSD: 3, WarnPct: 85, BoardWarning: true},
		},
	}
	rows := []LedgerRow{{When: now, Tributary: "a", Period: "2026-12", CostUSD: 50}}
	blocked, reason, _ := CheckStart(cfg, rows, []string{"a", "b"}, now)
	if !blocked || !strings.Contains(reason, "a") {
		t.Fatalf("expected multi-theme block naming tributary a, got blocked=%v reason=%q", blocked, reason)
	}
	capUSD, trib, ok := HardCapFor(cfg, []string{"a", "b"})
	if !ok || capUSD != 3 || trib != "b" {
		t.Fatalf("expected strictest cap 3 from b, got ok=%v cap=%g trib=%q", ok, capUSD, trib)
	}
}
