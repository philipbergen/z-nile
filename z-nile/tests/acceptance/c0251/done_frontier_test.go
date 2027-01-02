package done

import (
	"strings"
	"testing"

	"znile/internal/cmd/deliverytest"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
)

func TestC0251AC5_DoneFrontier(t *testing.T) {
	t.Parallel()

	frontier := []string{"claude-opus-5-5", "claude-fable-5-2", "gemini-4-neon", "gemini-4-carbon", "kimi-code-k3.1-pro", "grok-4.7@xhigh"}

	// 1. CompletedReviewModels filters out author refutes, quota-failed attempts, and rounds below minRound.
	rows := []spendutil.Row{
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "R0010: final-review-001"},     // below minRound=2
		{Phase: "code-review", Model: "claude-fable-5-2-high", Subject: "dispatch zz-review (quota)"}, // aborted attempt
		{Phase: "code-review", Model: "claude-opus-5-5-high", Subject: "R0010: final-refute-002"},     // author refute
		{Phase: "code-review", Model: "claude-haiku-5-5-low", Subject: "R0010: final-review-002"},     // weak completed review
	}
	models := spendutil.CompletedReviewModels(rows, "final-review", "R0010", 2)
	if len(models) != 1 || models[0] != "claude-haiku-5-5-low" {
		t.Fatalf("CompletedReviewModels(minRound=2) = %v, want [claude-haiku-5-5-low]", models)
	}

	// 2. Weak-only reviews fail checkFrontierFloor with no-frontier-review naming the raft.
	if err := checkFrontierFloor("R0010", models, frontier); err == nil || !strings.Contains(err.Error(), "no-frontier-review") || !strings.Contains(err.Error(), "R0010") {
		t.Fatalf("checkFrontierFloor(weak) = %v, want error with no-frontier-review and R0010", err)
	}

	// 3. Adding a completed frontier final-review-003 satisfies the floor; empty frontier allows landing.
	rows = append(rows, spendutil.Row{Phase: "code-review", Model: "gemini-4-neon-high", Subject: "R0010: final-review-003"})
	if err := checkFrontierFloor("R0010", spendutil.CompletedReviewModels(rows, "final-review", "R0010", 2), frontier); err != nil {
		t.Fatalf("checkFrontierFloor(frontier) = %v, want nil", err)
	}
	if err := checkFrontierFloor("R0010", []string{"claude-haiku-5-5-low"}, nil); err != nil {
		t.Fatalf("checkFrontierFloor(empty frontier) = %v, want nil", err)
	}

	// 4. End-to-end done.Run refuses when origin/main:.models.toml sets [review] frontier and only weak/refute/quota rows exist,
	//    even if the working tree removes [review] frontier, and passes the frontier guard once a completed frontier review row is added.
	r := deliverytest.New(t, deliverytest.Options{})
	// Seed [review] frontier on main and push to origin/main BEFORE branching Layer (no add/add conflict).
	r.Write(".models.toml", "[review]\nfrontier = [\"claude-opus-5-5\", \"gemini-4-neon\"]\n")
	r.Commit("add frontier floor")
	r.Git(r.Main, "push", "origin", "main")
	r.StartLayer()
	r.Write(deliverytest.RaftDir+"/final-review-001.md", "# Review 001\n\n### F1 [high] something\nWhere: x\n\nVerdict: approve\n")
	r.Write(deliverytest.RaftDir+"/harvest.md", "- final-review-001 F1 (erred zz-execute): one-off: fixture finding\n")
	// Working tree removes [review] frontier (done must read from origin/main, not working tree).
	r.Write(".models.toml", "[dispatch]\nstall_seconds = 60\n")
	tok := func(v int64) *int64 { return &v }
	weakTSV := spendutil.AppendTSV("", []spendutil.Row{
		{When: "2026-12-31 10:00", Subject: deliverytest.Raft + ": final-review-001", Phase: "code-review", Tokens: tok(1000), Model: "claude-haiku-5-5-low"},
		{When: "2026-12-31 10:05", Subject: deliverytest.Raft + ": final-refute-001", Phase: "code-review", Tokens: tok(1000), Model: "claude-opus-5-5-high"},
		{When: "2026-12-31 10:10", Subject: "dispatch zz-review (quota)", Phase: "code-review", Tokens: tok(12), Model: "gemini-4-neon-high"},
	})
	r.Write(deliverytest.IssueDir+"/spend.d/host.tsv", weakTSV)
	r.Commit("weak review and working-tree models edit")
	refused(t, r, nil, "no-frontier-review")

	// Adding a completed frontier final-review-001 spend row satisfies the frontier guard (done.Run advances past no-frontier-review).
	withFrontierTSV := spendutil.AppendTSV(weakTSV, []spendutil.Row{
		{When: "2026-12-31 10:15", Subject: deliverytest.Raft + ": final-review-001", Phase: "code-review", Tokens: tok(2000), Model: "gemini-4-neon-high"},
	})
	r.Write(deliverytest.IssueDir+"/spend.d/host.tsv", withFrontierTSV)
	r.Commit("completed frontier review spend row")
	_, _, errOut := doneOn(t, r, nil, deliverytest.Raft)
	if strings.Contains(errOut, "no-frontier-review") {
		t.Fatalf("done.Run still refused with no-frontier-review after completed frontier row:\n%s", errOut)
	}

	// Verify guardutil.CheckFrontier agrees.
	ok, _ := guardutil.CheckFrontier([]string{"grok-4.7-xhigh"}, frontier)
	if !ok {
		t.Fatalf("expected grok-4.7-xhigh to satisfy frontier")
	}
}
