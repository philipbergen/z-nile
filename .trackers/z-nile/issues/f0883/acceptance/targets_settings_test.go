package host_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/host"
)

// TestAC1_TargetsSettingsReader verifies the single pure Go reader for [targets] in z-nile/settings.toml.
func TestAC1_TargetsSettingsReader(t *testing.T) {
	t.Parallel()

	// 1. Defaults when [targets] is omitted.
	plain, err := host.ParseSettings("[tracker]\nmode = \"in-repo\"\n")
	if err != nil {
		t.Fatalf("ParseSettings without [targets]: %v", err)
	}
	if plain.Targets.Configured {
		t.Fatalf("expected Targets.Configured=false when [targets] omitted")
	}
	eff := plain.EffectiveTargets()
	wantDef := host.TargetsConfig{
		AIWaitMaxPct:       10,
		BlockedWaitMaxPct:  10,
		HumanWaitMaxPct:    10,
		StageIdeaDesignPct: 33,
		StageCodePct:       33,
		StageReviewPct:     33,
		ReworkMaxPct:       20,
		EscapesMax:         0,
	}
	if eff != wantDef {
		t.Fatalf("EffectiveTargets() = %+v, want %+v", eff, wantDef)
	}
	if strings.Contains(host.FormatSettings(plain), "[targets]") {
		t.Fatalf("FormatSettings must omit [targets] when unconfigured")
	}

	// 2. Partial override preserves defaults for unspecified keys and round-trips cleanly.
	customRaw := `[tracker]
mode = "in-repo"

[targets]
ai_wait_max_pct = 8
blocked_wait_max_pct = 12
human_wait_max_pct = 5
stage_idea_design_pct = 30
stage_code_pct = 40
stage_review_pct = 30
rework_max_pct = 15
escapes_max = 1
`
	custom, err := host.ParseSettings(customRaw)
	if err != nil {
		t.Fatalf("ParseSettings valid [targets]: %v", err)
	}
	if !custom.Targets.Configured {
		t.Fatalf("expected Targets.Configured=true")
	}
	got := custom.EffectiveTargets()
	if got.AIWaitMaxPct != 8 || got.BlockedWaitMaxPct != 12 || got.HumanWaitMaxPct != 5 ||
		got.StageIdeaDesignPct != 30 || got.StageCodePct != 40 || got.StageReviewPct != 30 ||
		got.ReworkMaxPct != 15 || got.EscapesMax != 1 {
		t.Fatalf("unexpected custom targets: %+v", got)
	}
	formatted := host.FormatSettings(custom)
	if !strings.Contains(formatted, "[targets]\n") || !strings.Contains(formatted, "ai_wait_max_pct = 8\n") {
		t.Fatalf("FormatSettings missing [targets]:\n%s", formatted)
	}
	rt, err := host.ParseSettings(formatted)
	if err != nil || rt.EffectiveTargets() != got {
		t.Fatalf("roundtrip mismatch: %+v err=%v", rt.EffectiveTargets(), err)
	}

	// 3. ReadTargets from disk (missing file falls back to defaults; valid file loads overrides).
	tmp := t.TempDir()
	defDisk, err := host.ReadTargets(tmp)
	if err != nil || defDisk != wantDef {
		t.Fatalf("ReadTargets(missing) = %+v, %v; want %+v", defDisk, err, wantDef)
	}
	if err := os.MkdirAll(filepath.Join(tmp, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "z-nile", "settings.toml"), []byte(customRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	disk, err := host.ReadTargets(tmp)
	if err != nil || disk != got {
		t.Fatalf("ReadTargets(custom) = %+v, %v; want %+v", disk, err, got)
	}

	// 4. Strict refusal of invalid keys, out-of-range values, and bad stage sums.
	badCases := []struct {
		name string
		body string
	}{
		{"unknown key", "bogus_pct = 10\n"},
		{"zero wait target", "ai_wait_max_pct = 0\n"},
		{"wait target > 100", "human_wait_max_pct = 101\n"},
		{"negative escapes", "escapes_max = -1\n"},
		{"stage sum too high", "stage_idea_design_pct = 50\nstage_code_pct = 50\nstage_review_pct = 50\n"},
		{"stage sum too low", "stage_idea_design_pct = 10\nstage_code_pct = 10\nstage_review_pct = 10\n"},
	}
	for _, tc := range badCases {
		if _, err := host.ParseSettings("[tracker]\nmode = \"in-repo\"\n\n[targets]\n" + tc.body); err == nil {
			t.Errorf("expected ParseSettings error for %s", tc.name)
		}
	}
}
