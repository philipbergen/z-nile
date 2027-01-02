package query_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/store"
)

func TestOpenlistAndRoundsStateMachine(t *testing.T) {
	t.Parallel()
	rev := "# Review 001\n\n### F1 [high] Bad\n### F2 [medium] Med\n### F3 [low] Low\n\n- JC1: fail\n\nVerdict: changes\n"
	fs := query.ParseFindings(rev)
	if len(fs) != 3 || fs[0].ID != "F1" || fs[0].Severity != "high" || fs[2].Severity != "low" {
		t.Fatalf("ParseFindings = %v", fs)
	}
	jcs := query.ParseJudgedFails(rev)
	if len(jcs) != 1 || jcs[0] != "JC1" {
		t.Fatalf("ParseJudgedFails = %v", jcs)
	}

	// fixed without consequences fails Unresponded
	refBad := "- F1: fixed abc123\n- F2: refuted: ok\n- F3: deferred c0099: later\n"
	if msg := query.Unresponded(query.JudgedReview{
		Review: rev, Refute: refBad, Doc: "", ReviewName: "final-review-001.md", RefuteName: "final-refute-001.md",
		IsBacklog: func(id string) bool { return id == "c0099" },
	}); !strings.Contains(msg, "consequences:") {
		t.Fatalf("Unresponded missing consequences = %q", msg)
	}

	// high cannot be deferred
	refDeferHigh := "- F1: deferred c0099: later\n- F2: refuted: ok\n- F3: deferred c0099: later\n"
	if msg := query.Unresponded(query.JudgedReview{
		Review: rev, Refute: refDeferHigh, Doc: "", ReviewName: "final-review-001.md", RefuteName: "final-refute-001.md",
		IsBacklog: func(id string) bool { return id == "c0099" },
	}); !strings.Contains(msg, "only a medium or low finding can be deferred") {
		t.Fatalf("Unresponded defer high = %q", msg)
	}

	// Responded, but F2 refuted and JC1 fail still need ## Open to the human rulings for Unanswered
	refGood := "- F1: fixed abc123; consequences: none\n- F2: refuted: ok\n- F3: deferred c0099: later\n"
	if msg := query.Unresponded(query.JudgedReview{
		Review: rev, Refute: refGood, Doc: "", ReviewName: "final-review-001.md", RefuteName: "final-refute-001.md",
		IsBacklog: func(id string) bool { return id == "c0099" },
	}); msg != "" {
		t.Fatalf("Unresponded valid = %q", msg)
	}
	if msg := query.Unanswered(query.JudgedReview{
		Review: rev, Refute: refGood, Doc: "## Open to the human\nnone\n", ReviewName: "final-review-002.md", RefuteName: "final-refute-002.md",
		IsBacklog: func(id string) bool { return id == "c0099" },
	}); !strings.Contains(msg, "final-review-002 F2, final-review-002 JC1") {
		t.Fatalf("Unanswered multi-round qualified = %q", msg)
	}

	// Ruled in round 2 closes Unanswered
	docRuled := "## Open to the human\n- final-review-002 F2: ok. Ruled (user, 2026-12-07): accept\n- final-review-002 JC1: ok. Ruled (user, 2026-12-07): accept\n"
	if msg := query.Unanswered(query.JudgedReview{
		Review: rev, Refute: refGood, Doc: docRuled, ReviewName: "final-review-002.md", RefuteName: "final-refute-002.md",
		IsBacklog: func(id string) bool { return id == "c0099" },
	}); msg != "" {
		t.Fatalf("Unanswered ruled = %q", msg)
	}

	// Stray 2-digit review file is malformed
	latestStray := query.LatestRound(map[string]string{"design-review-01.md": "x"}, "design", "", func(string) bool { return false })
	if latestStray == nil || !strings.Contains(latestStray.Malformed, "three digits") {
		t.Fatalf("LatestRound stray = %+v", latestStray)
	}

	// At-maximum settled with serious findings
	latestMax := query.LatestRound(map[string]string{
		"design-review-002.md": "### F1 [high] X\nVerdict: changes\n",
		"design-refute-002.md": "- F1: fixed abc; consequences: none\n",
	}, "design", "", func(string) bool { return false })
	stepMax := query.NextRoundStep(latestMax, 2)
	if stepMax.Kind != "settled" || stepMax.AtMaximum != 1 {
		t.Fatalf("NextRoundStep atMax = %+v", stepMax)
	}
	lineMax := query.FormatRoundLine("c0010", "design", stepMax, latestMax)
	if !strings.Contains(lineMax, "settled at the maximum (round 2 of 2) with 1 serious findings answered") {
		t.Fatalf("FormatRoundLine atMax = %q", lineMax)
	}
}

func TestParseModelsRoundsAndCommand(t *testing.T) {
	t.Parallel()
	// ParseModelsRounds errors & multi-layer walk
	if _, err := query.ParseModelsRounds("[order]\na = 1\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "order is gone; a role names its cli, then its fallbacks") {
		t.Fatalf("[order] err = %v", err)
	}
	if _, err := query.ParseModelsRounds("[bogus]\nx = 1\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "[bogus] is not read") {
		t.Fatalf("[bogus] err = %v", err)
	}
	if _, err := query.ParseModelsRounds("[rounds]\nidea = 100\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "1 to 99") {
		t.Fatalf("idea=100 err = %v", err)
	}
	if _, err := query.ParseModelsRounds("[rounds]\nunknown = 2\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "not a setting (idea, design, code)") {
		t.Fatalf("rounds.unknown err = %v", err)
	}

	limits, err := query.WalkModelsRoundsAt(".trackers/z-nile/issues/c0010", func(rel string) (string, bool) {
		switch rel {
		case ".models.toml":
			return "[rounds]\nidea = 2\ndesign = { normal = 4, risky = 5 }\n", true
		case ".trackers/z-nile/.models.toml":
			return "[rounds.design]\nnormal = 6\n[rounds.code]\nrisky = 7\n", true
		default:
			return "", false
		}
	})
	if err != nil || limits.Idea != 2 || limits.Design["easy"] != 1 || limits.Design["normal"] != 6 || limits.Design["risky"] != 5 || limits.Code["risky"] != 7 {
		t.Fatalf("WalkModelsRoundsAt = (%+v, %v)", limits, err)
	}

	// End-to-end RunRounds ignoring working-tree .models.toml
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	repo := filepath.Join(physBase, "main")
	runGitQ(t, physBase, "init", "-q", "-b", "main", repo)
	writeFileQ(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileQ(t, filepath.Join(repo, ".models.toml"), "[rounds]\ndesign = { normal = 4 }\ncode = { risky = 5 }\n")
	writeFileQ(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nrisk: normal\n---\n")
	writeFileQ(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Risky\nslug: risky\nrisk: risky\nraft: R0010\n---\n")
	writeFileQ(t, filepath.Join(repo, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0020]\n---\n")
	runGitQ(t, repo, "add", "-A")
	runGitQ(t, repo, "commit", "-qm", "seed")
	runGitQ(t, physBase, "clone", "--bare", "-q", repo, bare)
	runGitQ(t, repo, "remote", "add", "origin", bare)
	runGitQ(t, repo, "fetch", "-q", "origin", "main")

	// Uncommitted working-tree .models.toml is ignored
	writeFileQ(t, filepath.Join(repo, ".models.toml"), "[rounds]\ndesign = { normal = 99 }\n")

	c, o, e, _ := execQueryQ(repo, nil, "rounds", "c0010")
	if c != 0 || strings.TrimSpace(o) != "c0010 design: no review yet; run design review round 1 of at most 4" || e != "" {
		t.Fatalf("rounds c0010 = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(repo, nil, "rounds", "R0010")
	if c != 0 || strings.TrimSpace(o) != "R0010 final: no review yet; run final review round 1 of at most 5" || e != "" {
		t.Fatalf("rounds R0010 = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(repo, nil, "rounds")
	if c != 1 || strings.TrimSpace(e) != "tracker rounds: usage: rounds <issue-or-raft-id> [--kind design|code|final]" {
		t.Fatalf("rounds no args = (%d, %q)", c, e)
	}
	c, _, e, _ = execQueryQ(repo, nil, "rounds", "c0010", "--kind", "bogus")
	if c != 1 || strings.TrimSpace(e) != "tracker rounds: rounds: --kind is design, code or final, not bogus" {
		t.Fatalf("rounds bad kind = (%d, %q)", c, e)
	}
}

func TestUnansweredZeroFindingsApprove(t *testing.T) {
	t.Parallel()
	approveRev := "# Final review 001\n\n## Findings\n- F1: none\n\nVerdict: approve\n"
	if got := query.Unanswered(query.JudgedReview{Review: approveRev, ReviewName: "final-review-001.md"}); got != "" {
		t.Fatalf("zero-findings approve review should be answered, got %q", got)
	}
	changesRev := "# Final review 001\n\n## Findings\nnone\n\nVerdict: changes\n"
	if got := query.Unanswered(query.JudgedReview{Review: changesRev, ReviewName: "final-review-001.md"}); !strings.Contains(got, "changes") {
		t.Fatalf("zero-findings changes review should fail Unanswered, got %q", got)
	}
}

func TestTaggedRefuteLines(t *testing.T) {
	t.Parallel()
	rev := "# Design review 001\n\n### F1 [high] Bad\n### F2 [medium] Med\n### F3 [low] Low\n\nVerdict: revise\n"
	backlog := func(id string) bool { return id == "c0099" }

	t.Run("tagged fixed refuted deferred parsed", func(t *testing.T) {
		t.Parallel()
		ref := "- F1 [high]: fixed abc; consequences: none\n- F2 [medium]: refuted: reason\n- F3 [low]: deferred c0099: later\n"
		if got := query.AnswerKind(ref, "F1"); got != "fixed" {
			t.Errorf("AnswerKind(F1) = %q, want fixed", got)
		}
		if got := query.AnswerKind(ref, "F2"); got != "refuted" {
			t.Errorf("AnswerKind(F2) = %q, want refuted", got)
		}
		if got := query.AnswerKind(ref, "F3"); got != "deferred" {
			t.Errorf("AnswerKind(F3) = %q, want deferred", got)
		}
		if msg := query.Unresponded(query.JudgedReview{
			Review: rev, Refute: ref, ReviewName: "design-review-001.md", RefuteName: "design-refute-001.md", IsBacklog: backlog,
		}); msg != "" {
			t.Errorf("Unresponded valid tagged = %q, want empty", msg)
		}
		if msg := query.OpenProblem(rev, ref, "", "design-review-001.md"); !strings.Contains(msg, "(F2)") {
			t.Errorf("OpenProblem tagged refuted F2 = %q, want (F2)", msg)
		}
	})

	t.Run("low tag on high review still refused as high", func(t *testing.T) {
		t.Parallel()
		ref := "- F1 [low]: deferred c0099: later\n- F2 [medium]: fixed b; consequences: none\n- F3 [low]: fixed c; consequences: none\n"
		if msg := query.Unresponded(query.JudgedReview{
			Review: rev, Refute: ref, ReviewName: "design-review-001.md", RefuteName: "design-refute-001.md", IsBacklog: backlog,
		}); !strings.Contains(msg, "only a medium or low finding can be deferred") {
			t.Errorf("Unresponded downgrade tag = %q, want high-defer refusal", msg)
		}
		if msg := query.OpenProblem(rev, ref, "", "design-review-001.md"); !strings.Contains(msg, "(F1)") {
			t.Errorf("OpenProblem downgrade tag = %q, want (F1)", msg)
		}
	})

	t.Run("tagged fixed requires consequences", func(t *testing.T) {
		t.Parallel()
		ref := "- F1 [high]: fixed abc\n- F2 [medium]: fixed b; consequences: none\n- F3 [low]: fixed c; consequences: none\n"
		if msg := query.Unresponded(query.JudgedReview{
			Review: rev, Refute: ref, ReviewName: "design-review-001.md", RefuteName: "design-refute-001.md", IsBacklog: backlog,
		}); !strings.Contains(msg, "consequences:") {
			t.Errorf("Unresponded tagged fixed missing consequences = %q", msg)
		}
	})

	t.Run("malformed tags and prefix collisions stay unmatched", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name string
			line string
		}{
			{"extra word after tag", "- F1 [high] extra: fixed abc; consequences: none\n"},
			{"empty tag", "- F1 []: fixed abc; consequences: none\n"},
			{"numeric tag", "- F1 [123]: fixed abc; consequences: none\n"},
			{"newline before colon", "- F1 [high]\n: fixed abc; consequences: none\n"},
			{"prefix collision F10", "- F10 [high]: fixed abc; consequences: none\n"},
		} {
			if got := query.AnswerKind(tc.line, "F1"); got != "" {
				t.Errorf("%s: AnswerKind(%q, F1) = %q, want empty", tc.name, tc.line, got)
			}
		}
	})
}

func TestDesignMinRoundAndFormatRoundLine(t *testing.T) {
	t.Parallel()

	// FormatRoundLine prints step.Number when latest == nil.
	line1 := query.FormatRoundLine("f0010", "design", query.RoundStep{Kind: "file", Number: 1, Max: 3}, nil)
	if line1 != "f0010 design: no review yet; run design review round 1 of at most 3" {
		t.Fatalf("round 1 = %q", line1)
	}
	line4 := query.FormatRoundLine("f0010", "design", query.RoundStep{Kind: "file", Number: 4, Max: 6}, nil)
	if line4 != "f0010 design: no review yet; run design review round 4 of at most 6" {
		t.Fatalf("round 4 = %q", line4)
	}

	// Fast paths for DesignMinRound.
	if got := query.DesignMinRound(context.Background(), t.TempDir(), nil, "origin/main", nil); got != 1 {
		t.Fatalf("nil item = %d, want 1", got)
	}
	if got := query.DesignMinRound(context.Background(), t.TempDir(), nil, "origin/main", &store.Item{Kind: store.KindRaft}); got != 1 {
		t.Fatalf("raft item = %d, want 1", got)
	}
	if got := query.DesignMinRound(context.Background(), t.TempDir(), nil, "", &store.Item{Kind: store.KindIssue}); got != 1 {
		t.Fatalf("empty mainRef = %d, want 1", got)
	}

	// Fail closed on malformed rework.md and currently-ready fast path.
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(physBase, "origin.git")
	repo := filepath.Join(physBase, "main")
	runGitQ(t, physBase, "init", "-q", "-b", "main", repo)
	writeFileQ(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileQ(t, filepath.Join(repo, ".models.toml"),
		"[rounds]\ndesign = { easy = 1, normal = 2, risky = 3 }\n")

	// f0010: malformed rework.md, no ready->draft transition -> fail closed at 1.
	f10Dir := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0010")
	writeFileQ(t, filepath.Join(f10Dir, "f0010.md"), "---\nid: f0010\ntype: feature\ntitle: Bad\nslug: bad\nrisk: risky\ndesign: draft\n---\n")
	writeFileQ(t, filepath.Join(f10Dir, "design-review-001.md"), "Verdict: revise\n")
	writeFileQ(t, filepath.Join(f10Dir, "rework.md"), "not valid rework markdown\n")

	// f0020: currently design: ready after a prior ready->draft -> fast path returns 1.
	f20Dir := filepath.Join(repo, ".trackers", "z-nile", "issues", "f0020")
	writeFileQ(t, filepath.Join(f20Dir, "f0020.md"), "---\nid: f0020\ntype: feature\ntitle: Ready\nslug: ready\nrisk: risky\ndesign: ready\n---\n")
	writeFileQ(t, filepath.Join(f20Dir, "design-review-001.md"), "Verdict: approve\n")
	runGitQ(t, repo, "add", "-A")
	runGitQ(t, repo, "commit", "-qm", "seed")

	writeFileQ(t, filepath.Join(f20Dir, "f0020.md"), "---\nid: f0020\ntype: feature\ntitle: Ready\nslug: ready\nrisk: risky\ndesign: draft\n---\n")
	runGitQ(t, repo, "add", "-A")
	runGitQ(t, repo, "commit", "-qm", "f20 reopen")

	writeFileQ(t, filepath.Join(f20Dir, "f0020.md"), "---\nid: f0020\ntype: feature\ntitle: Ready\nslug: ready\nrisk: risky\ndesign: ready\n---\n")
	runGitQ(t, repo, "add", "-A")
	runGitQ(t, repo, "commit", "-qm", "f20 ready again")

	runGitQ(t, physBase, "clone", "--bare", "-q", repo, bare)
	runGitQ(t, repo, "remote", "add", "origin", bare)
	runGitQ(t, repo, "fetch", "-q", "origin", "main")

	tracker, err := store.OpenTracker(repo)
	if err != nil {
		t.Fatal(err)
	}
	f10, err := tracker.Get("f0010")
	if err != nil {
		t.Fatal(err)
	}
	if got := query.DesignMinRound(context.Background(), repo, nil, "origin/main", f10); got != 1 {
		t.Fatalf("malformed rework.md DesignMinRound = %d, want 1", got)
	}
	f20, err := tracker.Get("f0020")
	if err != nil {
		t.Fatal(err)
	}
	// f0020 has design: ready with only an unquoted review on origin/main -> rebases once past mainRef's reviews (to 2).
	if got := query.DesignMinRound(context.Background(), repo, nil, "origin/main", f20); got != 2 {
		t.Fatalf("legacy ready unquoted DesignMinRound = %d, want 2", got)
	}

	// Once a Design record:-quoted review lands on origin/main with design: ready, minRound stays at 1.
	writeFileQ(t, filepath.Join(f20Dir, "design-review-002.md"), "Design record: 0123456789ab\nVerdict: approve\n")
	runGitQ(t, repo, "add", "-A")
	runGitQ(t, repo, "commit", "-qm", "f20 quoted review")
	runGitQ(t, repo, "push", "-q", "origin", "main")
	runGitQ(t, repo, "fetch", "-q", "origin", "main")
	if got := query.DesignMinRound(context.Background(), repo, nil, "origin/main", f20); got != 1 {
		t.Fatalf("quoted ready DesignMinRound = %d, want 1", got)
	}
}

func TestStepForSinceWithCapVerification(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	physBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	writeFileQ(t, filepath.Join(physBase, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	issueDir := filepath.Join(physBase, ".trackers", "z-nile", "issues", "f0030")
	writeFileQ(t, filepath.Join(issueDir, "f0030.md"),
		"---\nid: f0030\ntype: feature\ntitle: Cap\nslug: cap\nrisk: normal\ndesign: draft\n---\n\n## Open to the human\nnone\n")
	for _, n := range []string{"001", "002"} {
		writeFileQ(t, filepath.Join(issueDir, "design-review-"+n+".md"), "### F1 [high] Bad\nVerdict: changes\n")
		writeFileQ(t, filepath.Join(issueDir, "design-refute-"+n+".md"), "- F1: fixed abc; consequences: none\n")
	}

	tracker, err := store.OpenTracker(physBase)
	if err != nil {
		t.Fatal(err)
	}
	item, err := tracker.Get("f0030")
	if err != nil {
		t.Fatal(err)
	}
	limitsOf := func(string) (query.RoundLimits, error) {
		return query.RoundLimits{
			Design: map[string]int{"easy": 1, "normal": 2, "risky": 3},
			Code:   map[string]int{"easy": 1, "normal": 2, "risky": 3},
		}, nil
	}

	// Ready callback true grants round 3 of 3.
	step, _, err := query.StepForSinceWith(physBase, tracker, item, "design", 1, limitsOf, func() bool { return true })
	if err != nil || step.Kind != "file" || step.Number != 3 || step.Max != 3 {
		t.Fatalf("verifyReady=true: got (%+v, %v), want (file, 3, 3)", step, err)
	}

	// Ready callback false keeps settled at round 2.
	stepFalse, _, err := query.StepForSinceWith(physBase, tracker, item, "design", 1, limitsOf, func() bool { return false })
	if err != nil || stepFalse.Kind != "settled" || stepFalse.Number != 2 {
		t.Fatalf("verifyReady=false: got (%+v, %v), want (settled, 2)", stepFalse, err)
	}

	// After round 3 (N+1) returns Verdict: changes and is fixed, epoch closes (round 4 refused).
	writeFileQ(t, filepath.Join(issueDir, "design-review-003.md"), "### F1 [high] Still bad\nVerdict: changes\n")
	writeFileQ(t, filepath.Join(issueDir, "design-refute-003.md"), "- F1: fixed def; consequences: none\n")
	stepAfter, _, err := query.StepForSinceWith(physBase, tracker, item, "design", 1, limitsOf, func() bool { return true })
	if err != nil || stepAfter.Kind != "settled" || stepAfter.Number != 3 {
		t.Fatalf("after N+1: got (%+v, %v), want (settled, 3)", stepAfter, err)
	}
}
