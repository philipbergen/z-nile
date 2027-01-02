package stats_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	cmdstats "znile/internal/cmd/stats"
	"znile/internal/outcomes"
	"znile/internal/stats"
	"znile/internal/trust"
)

func TestAC2_UnifiedStatsCollectAndRaftRefusal(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	liveDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Seed a done issue with spend, review friction, guesses, and approval.
	doneDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "f0010")
	if err := os.MkdirAll(filepath.Join(doneDir, "spend.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "f0010.md"), []byte("---\nid: f0010\ntype: feature\nrisk: normal\ntributary: ui\ncreated: 2026-12-01\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "review-001.md"), []byte("### F1 a\n### F2 b\n### F3 c\n### F4 d\n### F5 e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "guesses.md"), []byte("# guesses\n- G1 (design, 2026-12-01): risk of f0010 Chose: normal Why: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "approval.md"), []byte("when\twho\thash\tguesses\n2026-12-01T12:00:00Z\towner\tdeadbeef\t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tsv := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
		"2026-12-01 10:00\tbuild\t10\t2\tbuild\t1000\tclaude\t60\t10\t30\t350\t\n"
	if err := os.WriteFile(filepath.Join(doneDir, "spend.d", "w1.tsv"), []byte(tsv), 0o644); err != nil {
		t.Fatal(err)
	}

	env := []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + liveDir}
	facts, err := cmdstats.RefreshFacts(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Environ:  env,
	})
	if err != nil {
		t.Fatalf("RefreshFacts: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(liveDir, "stats.json"))
	if err != nil {
		t.Fatalf("read stats.json: %v", err)
	}
	var decoded stats.StatsFacts
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal stats.json: %v", err)
	}
	if decoded.Version != stats.FactsVersion {
		t.Fatalf("stats.json version = %d, want %d", decoded.Version, stats.FactsVersion)
	}
	if decoded.Escapes == nil || len(decoded.Escapes.Cells) == 0 {
		t.Fatalf("stats.json missing escapes grid: %+v", decoded.Escapes)
	}
	if decoded.Trust == nil || decoded.Trust.ReadyAt != trust.ReadyAt || len(decoded.Trust.Streaks) != len(trust.Categories) {
		t.Fatalf("stats.json trust invalid: %+v", decoded.Trust)
	}
	if decoded.Outcomes == nil || decoded.Outcomes.WindowDays != outcomes.WindowDays {
		t.Fatalf("stats.json outcomes invalid: %+v", decoded.Outcomes)
	}
	if decoded.LeadTime == nil {
		t.Fatalf("stats.json missing leadtime summary")
	}
	if len(decoded.Bottlenecks) == 0 {
		t.Fatalf("stats.json expected at least one bottleneck card for f0010 (5 findings, 350s gate)")
	}

	// RaftRefusal must remain enforced on QueryFacts.
	if _, qerr := stats.QueryFacts(facts, stats.Query{Measure: "tokens_total", Slice: "raft", Range: "all"}); qerr == nil || !strings.Contains(qerr.Error(), stats.RaftRefusal) {
		t.Fatalf("raft slice query err = %v, want %q", qerr, stats.RaftRefusal)
	}
}
