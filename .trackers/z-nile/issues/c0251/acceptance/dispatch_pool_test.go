package dispatch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/spendutil"
	internaldispatch "znile/internal/dispatch"
	"znile/internal/modelstep"
	"znile/internal/store"
)

func TestC0251AC4_DispatchPool(t *testing.T) {
	t.Parallel()

	// 1. ExitQuota is distinct from ExitPaused (6) and ExitGate (4).
	if internaldispatch.ExitQuota != 7 {
		t.Fatalf("ExitQuota = %d, want 7", internaldispatch.ExitQuota)
	}

	// 2. --frontier is rejected outside zz-review --mode final.
	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: t.TempDir(),
		Stdout:   &out,
		Stderr:   &errBuf,
	}, []string{"zz-review", "c0010", "--mode", "design", "--frontier"}, Deps{})
	if code == 0 || !strings.Contains(errBuf.String(), "--frontier") {
		t.Fatalf("--frontier on design mode: code=%d stderr=%q, want non-zero mentioning --frontier", code, errBuf.String())
	}

	// 3. PlanFiling allows an extra final round when Frontier is true (both with and without OnMain)
	//    only when settled, and still refuses unanswered findings.
	settled := &internaldispatch.RoundStep{Kind: "settled", Number: 1, Max: 1}
	filing := internaldispatch.PlanFiling(internaldispatch.FilingInput{
		Mode:     "final",
		Dir:      ".trackers/z-nile/rafts/active/R0010",
		Prefix:   "final-review-",
		RaftID:   "R0010",
		Reviews:  map[string]string{"final-review-001.md": "Verdict: approve\n"},
		Step:     settled,
		Frontier: true,
	})
	if filing.Refusal != "" || filing.Number != 2 {
		t.Fatalf("PlanFiling(Frontier=true) = %+v, want Number=2 with no refusal", filing)
	}
	filingOnMain := internaldispatch.PlanFiling(internaldispatch.FilingInput{
		Mode:     "final",
		Dir:      ".trackers/z-nile/rafts/active/R0010",
		Prefix:   "final-review-",
		RaftID:   "R0010",
		Reviews:  map[string]string{"final-review-002.md": "Verdict: approve\n"},
		OnMain:   []int{1},
		Step:     &internaldispatch.RoundStep{Kind: "settled", Number: 2, Max: 2},
		Frontier: true,
	})
	if filingOnMain.Refusal != "" || filingOnMain.Number != 3 {
		t.Fatalf("PlanFiling(Frontier=true, OnMain=[1]) = %+v, want Number=3 with no refusal", filingOnMain)
	}
	unanswered := internaldispatch.PlanFiling(internaldispatch.FilingInput{
		Mode:     "final",
		Dir:      ".trackers/z-nile/rafts/active/R0010",
		Prefix:   "final-review-",
		RaftID:   "R0010",
		Reviews:  map[string]string{"final-review-001.md": "Verdict: changes\n"},
		Step:     &internaldispatch.RoundStep{Kind: "answer", Number: 1, Max: 2},
		Frontier: true,
	})
	if unanswered.Refusal == "" {
		t.Fatalf("PlanFiling(Frontier=true, answer) must still refuse unanswered review")
	}

	// 4. End-to-end dispatch.Run on a 3-CLI fixture with [families] and [review] frontier:
	//    - canonical 12-column spendutil.AppendTSV rows
	//    - SpendWriters reads prep author while PriorReviewers ignores quota + refute rows
	//    - --dry-run prints pool:, try:, pick:
	//    - proactive Tier-1 cross-family selection runs agy before claude
	//    - round-2 rotation picks grok (Tier 1) ahead of round-1's agy (Tier 2) and author's claude (Tier 3)
	modelsTOML := `
[dispatch]
stall_seconds = 60
tool_seconds = 60
fallthrough = true
fallbacks = ["claude", "agy", "grok"]

[clis.claude]
heavy = { model = "claude-opus-5-5", effort = "high" }

[clis.agy]
heavy = { model = "gemini-4-neon-high" }

[clis.grok]
heavy = { model = "grok-4.7", effort = "xhigh" }

[activities.idea]
max_tokens = 1000
all = "heavy"
[activities.idea-challenge]
max_tokens = 1000
all = "heavy"
[activities.design]
max_tokens = 1000
all = "heavy"
[activities.design-review]
max_tokens = 1000
all = "heavy"
[activities.raft]
max_tokens = 1000
all = "heavy"
[activities.raft-review]
max_tokens = 1000
all = "heavy"
[activities.code]
max_tokens = 1000
all = "heavy"
[activities.final-review]
max_tokens = 1000
all = "heavy"
[activities.approve]
max_tokens = 1000
all = "heavy"

[families]
opus = ["claude-opus-"]
gemini-neon = ["gemini-4-neon"]
grok = ["grok-"]

[review]
frontier = ["claude-opus-5-5", "gemini-4-neon", "grok-4.7@xhigh"]
`
	tok := func(v int64) *int64 { return &v }
	round1TSV := spendutil.AppendTSV("", []spendutil.Row{
		{When: "2026-12-31 10:00", Subject: "prep", Phase: "prep", Tokens: tok(1000), Model: "claude-opus-5-5-high"},
		{When: "2026-12-31 10:05", Subject: "dispatch zz-review (quota)", Phase: "design-review", Tokens: tok(12), Model: "grok-4.7-xhigh"},
		{When: "2026-12-31 10:15", Subject: "design-refute-001", Phase: "design-review", Tokens: tok(2000), Model: "claude-opus-5-5-high"},
	})
	r := newRig(t, map[string]string{
		".models.toml":                                   modelsTOML,
		".trackers/z-nile/issues/c0100/c0100.md":         "---\nid: c0100\ntype: chore\nslug: pool-test\nrisk: normal\ndesign: reviewed\nstatus: preparing-a-b-c\n---\n\n# c0100\n",
		".trackers/z-nile/issues/c0100/spend.d/host.tsv": round1TSV,
	})
	// Install catalog-aware fake agy and grok executables so guardutil.PreflightCLI passes.
	r.write(r.main+"/.cache/bin/agy", "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-neon-high\\tNH\\n'; exit 0; fi\nexit 0\n")
	r.write(r.main+"/.cache/bin/grok", "#!/bin/sh\nif [ \"$1\" = models ]; then printf '  - grok-4.7\\n'; exit 0; fi\nexit 0\n")
	tree := r.author("prep-pool-test")

	tr, err := store.OpenTracker(tree)
	if err != nil {
		t.Fatalf("OpenTracker: %v", err)
	}
	item, err := tr.Get("c0100")
	if err != nil {
		t.Fatalf("Get c0100: %v", err)
	}
	writers, why := spendutil.SpendWriters(tr, *item, "prep", tree)
	if why != "" || len(writers) != 1 || writers[0] != "claude-opus-5-5-high" {
		t.Fatalf("SpendWriters = (%v, %q), want ([claude-opus-5-5-high], \"\")", writers, why)
	}
	if priors := spendutil.PriorReviewers(tr, *item, "design-review", tree); len(priors) != 0 {
		t.Fatalf("PriorReviewers with only quota+refute rows = %v, want empty", priors)
	}

	// Verify --dry-run prints pool:, try:, and pick: selecting agy (Tier 1) over claude (Tier 3).
	r.expect(r.in(tree, nil, "zz-review", "c0100", "--cli", "claude", "--mode", "design", "--dry-run"), 0, "pool:", "try:", "pick: agy")

	// Verify proactive Tier-1 dispatch runs agy first when claude wrote the design.
	var pickedProgram string
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		pickedProgram = filepath.Base(req.Program)
		r.write(req.StateDir+"/review.md", "# Review 001\n\n### F1 [medium] check\nErred: z-design\nUpstream: none\n\nVerdict: changes\n")
		return ended("ok", "done", 10)
	}
	r.expect(r.in(tree, nil, "zz-review", "c0100", "--cli", "claude", "--mode", "design"), 0, "design-review-001.md")
	if pickedProgram != "agy" {
		t.Fatalf("proactive cross-family dispatch ran %q, want agy (Tier 1)", pickedProgram)
	}

	// Round-2 rotation: record completed design-review-001 on agy (gemini-4-neon-high) + author refute,
	// and verify PriorReviewers returns [gemini-4-neon-high] and --dry-run rotates to grok (Tier 1).
	round2TSV := spendutil.AppendTSV(round1TSV, []spendutil.Row{
		{When: "2026-12-31 10:20", Subject: "design-review-001", Phase: "design-review", Tokens: tok(3000), Model: "gemini-4-neon-high"},
		{When: "2026-12-31 10:25", Subject: "design-refute-001", Phase: "design-review", Tokens: tok(1000), Model: "claude-opus-5-5-high"},
	})
	r.write(filepath.Join(tree, ".trackers/z-nile/issues/c0100/spend.d/host.tsv"), round2TSV)
	if priors := spendutil.PriorReviewers(tr, *item, "design-review", tree); len(priors) != 1 || priors[0] != "gemini-4-neon-high" {
		t.Fatalf("round-2 PriorReviewers = %v, want [gemini-4-neon-high]", priors)
	}
	r.expect(r.in(tree, nil, "zz-review", "c0100", "--cli", "claude", "--mode", "design", "--dry-run"), 0, "pool:", "pick: grok")

	// 5. Verify --frontier returns ExitQuota (7) when all frontier models hit quota on a settled review
	//    (valid Verdict: approve line, and agy binary installed), and landRun propagates ExitQuota on no-frontier-review.
	validApproved := "# Review 001: R0010 (final mode)\n\nVerdict: approve\n"
	r2 := newRig(t, map[string]string{
		".models.toml": modelsTOML,
		".trackers/z-nile/rafts/active/R0010/R0010.md":            "---\nid: R0010\ntype: chore\nslug: r\nissues: [c0100]\nstatus: active-a-b-c\n---\n\n# R0010\n",
		".trackers/z-nile/issues/active/c0100/c0100.md":           "---\nid: c0100\ntype: chore\nslug: f\nraft: R0010\nrisk: normal\nstatus: active-a-b-c\n---\n\n# c0100\n",
		".trackers/z-nile/rafts/active/R0010/final-review-001.md": validApproved,
	})
	r2.write(r2.main+"/.cache/bin/agy", "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-neon-high\\tNH\\n'; exit 0; fi\nexit 0\n")
	r2.write(r2.main+"/.cache/bin/grok", "#!/bin/sh\nif [ \"$1\" = models ]; then printf '  - grok-4.7\\n'; exit 0; fi\nexit 0\n")
	tree2 := r2.author("R0010/1/c0100")
	r2.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		return ended("quota", "rate limited", 10)
	}
	res := r2.in(tree2, nil, "zz-review", "R0010", "--cli", "claude", "--mode", "final", "--frontier")
	if res.code != internaldispatch.ExitQuota {
		t.Fatalf("--frontier quota exit = %d, want ExitQuota (%d)\nstdout:\n%s\nstderr:\n%s",
			res.code, internaldispatch.ExitQuota, res.out, res.err)
	}

	// Verify landRun triggers --frontier when zn done fails with no-frontier-review and returns ExitQuota when frontier CLIs are out of quota.
	head := strings.TrimSpace(r2.git(tree2, "rev-parse", "HEAD"))
	r2.write(filepath.Join(tree2, "zn"), "#!/bin/sh\necho 'no-frontier-review: R0010 needs a frontier review' >&2\nexit 1\n")
	d := r2.dispatcher()
	d.cli = "claude"
	landCode, landErr := d.landRun("R0010", internaldispatch.Action{Head: head}, internaldispatch.PR{Branch: "R0010/1/c0100", Head: head})
	if landErr != nil || landCode != internaldispatch.ExitQuota {
		t.Fatalf("landRun(no-frontier-review, all quota) = (%d, %v), want (ExitQuota=%d, nil)", landCode, landErr, internaldispatch.ExitQuota)
	}
	_ = os.RemoveAll(filepath.Join(tree2, ".cache"))
}
