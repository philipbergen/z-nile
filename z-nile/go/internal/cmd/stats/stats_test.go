package stats

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	st "znile/internal/stats"
)

func TestCollectAttributesTicketCountsOnce(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)

	// f0010 has 2 spend rows, 2 review files (3 findings), 2 guesses, and 1 send-back.
	tDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "active", "f0010")
	_ = os.MkdirAll(filepath.Join(tDir, "spend.d"), 0o755)
	_ = os.WriteFile(filepath.Join(tDir, "f0010.md"), []byte("---\nid: f0010\ntype: feature\nrisk: normal\ntributary: ui\ncreated: 2026-12-01\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "review-001.md"), []byte("### F1 first\n### F2 second\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "review-002.md"), []byte("### F1 third\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "guesses.md"), []byte("- G1 (build, 2026-12-01): a\n- G2 (build, 2026-12-01): b\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir, "rework.md"), []byte("- W1 (2026-12-01): fix (guess: G1)\n"), 0o644)
	tsv := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
		"2026-12-01 10:00\tbuild 1\t10\t2\tbuild\t1000\tclaude\t60\t10\t30\t0\t\n" +
		"2026-12-01 11:00\tbuild 2\t5\t1\tbuild\t500\tclaude\t30\t5\t15\t0\t\n"
	_ = os.WriteFile(filepath.Join(tDir, "spend.d", "w1.tsv"), []byte(tsv), 0o644)

	// f0011 has zero spend rows but 1 review file (1 finding) — must get a metadata step.
	tDir2 := filepath.Join(dir, ".trackers", "z-nile", "issues", "active", "f0011")
	_ = os.MkdirAll(tDir2, 0o755)
	_ = os.WriteFile(filepath.Join(tDir2, "f0011.md"), []byte("---\nid: f0011\ntype: feature\nrisk: easy\ntributary: core\ncreated: 2026-12-02\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tDir2, "review-001.md"), []byte("### F1 only\n"), 0o644)

	facts, err := Collect(context.Background(), dir, []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	want := map[string]float64{
		"review_rounds": 3,
		"findings":      4,
		"guesses":       2,
		"send_backs":    1,
	}
	for m, w := range want {
		res, qerr := st.QueryFacts(facts, st.Query{Measure: m, Slice: "stage", Range: "all"})
		if qerr != nil {
			t.Fatalf("QueryFacts %s: %v", m, qerr)
		}
		if res.Total == nil || *res.Total != w {
			t.Fatalf("%s total = %v, want %v", m, res.Total, w)
		}
	}
}

func TestStatsCLIRefusesUnknownFlagsAndRafts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)

	var out, errBuf bytes.Buffer
	code := Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Stdout:   &out,
		Stderr:   &errBuf,
		Environ:  []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()},
	}, []string{"--bogus"})
	if code != 2 {
		t.Fatalf("unknown flag exit = %d, want 2", code)
	}

	out.Reset()
	errBuf.Reset()
	code = Run(context.Background(), guardutil.Env{
		RepoRoot: dir,
		Stdout:   &out,
		Stderr:   &errBuf,
		Environ:  []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()},
	}, []string{"--slice", "raft"})
	if code != 1 || !strings.Contains(errBuf.String(), "2026-11-21") {
		t.Fatalf("raft slice exit=%d stderr=%q, want exit 1 mentioning 2026-11-21", code, errBuf.String())
	}
}

func TestCollectUnifiesMetricsAndBottlenecks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "z-nile"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644)

	doneDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "f0010")
	_ = os.MkdirAll(filepath.Join(doneDir, "spend.d"), 0o755)
	_ = os.WriteFile(filepath.Join(doneDir, "f0010.md"), []byte("---\nid: f0010\ntype: feature\nrisk: normal\ntributary: ui\ncreated: 2026-12-01\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(doneDir, "review-001.md"), []byte("### F1 a\n### F2 b\n### F3 c\n### F4 d\n### F5 e\n"), 0o644)
	tsv := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
		"2026-12-01 10:00\tbuild\t10\t2\tbuild\t1000\tclaude\t60\t10\t30\t350\t\n"
	_ = os.WriteFile(filepath.Join(doneDir, "spend.d", "w1.tsv"), []byte(tsv), 0o644)

	facts, err := Collect(context.Background(), dir, []string{"ZN_LIVE=off", "ZN_LIVE_DIR=" + t.TempDir()})
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if facts.Escapes == nil || len(facts.Escapes.Cells) == 0 {
		t.Fatalf("Escapes missing: %+v", facts.Escapes)
	}
	if facts.Trust == nil || facts.Trust.ReadyAt <= 0 || len(facts.Trust.Streaks) == 0 {
		t.Fatalf("Trust missing: %+v", facts.Trust)
	}
	if facts.Outcomes == nil || facts.Outcomes.WindowDays <= 0 {
		t.Fatalf("Outcomes missing: %+v", facts.Outcomes)
	}
	if facts.LeadTime == nil {
		t.Fatalf("LeadTime missing")
	}
	if len(facts.Bottlenecks) == 0 {
		t.Fatalf("Bottlenecks missing for ticket with 5 findings and 350s gate")
	}
}

func TestCollectGitBackedEscapesTrustOutcomesAndLeadTime(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := gittest.Env(t)
	gittest.Run(t, dir, env, "init", "-q", "-b", "main")

	if err := os.MkdirAll(filepath.Join(dir, "z-nile", "skills", "z-design"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "skills", "z-design", "SKILL.md"), []byte("# z-design\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Commit 1: ticket f0010 created in backlog.
	t1 := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	env1 := append(append([]string(nil), env...),
		"GIT_AUTHOR_DATE="+t1.Format(time.RFC3339),
		"GIT_COMMITTER_DATE="+t1.Format(time.RFC3339),
	)
	backlogDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "f0010")
	if err := os.MkdirAll(backlogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	doc := "---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\nrisk: normal\ntributary: ui\ncreated: " + t1.Format("2006-01-02") + "\nstops: 1\n---\n\n# f0010: Demo\n"
	if err := os.WriteFile(filepath.Join(backlogDir, "f0010.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env1, "add", "-A")
	gittest.Run(t, dir, env1, "commit", "-qm", "tracker: capture f0010")

	// Commit 2: move f0010 to done with harvest escape, approval, guesses, spend, and code change.
	t2 := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Second)
	env2 := append(append([]string(nil), env...),
		"GIT_AUTHOR_DATE="+t2.Format(time.RFC3339),
		"GIT_COMMITTER_DATE="+t2.Format(time.RFC3339),
	)
	doneDir := filepath.Join(dir, ".trackers", "z-nile", "issues", "done", "f0010")
	if err := os.MkdirAll(filepath.Join(doneDir, "spend.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(backlogDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "f0010.md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "harvest.md"), []byte("# harvest\n- escape stop 1 (erred zz-execute): one-off: stopped\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "guesses.md"), []byte("# guesses\n- G1 (design, "+t2.Format("2006-01-02")+"): risk of f0010 Chose: normal Why: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "approval.md"), []byte("# approval\nwhen\twho\thash\tparts\n"+t2.Format(time.RFC3339)+"\towner\t"+strings.Repeat("a", 64)+"\tdesign="+strings.Repeat("b", 64)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tsv := "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n" +
		t2.Format("2006-01-02 15:04") + "\tbuild\t10\t2\tbuild\t1000\tclaude\t60\t10\t30\t5\t\n"
	if err := os.WriteFile(filepath.Join(doneDir, "spend.d", "w1.tsv"), []byte(tsv), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "z-nile", "go", "internal", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "z-nile", "go", "internal", "demo", "demo.go"), []byte("package demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env2, "add", "-A")
	gittest.Run(t, dir, env2, "commit", "-qm", "R0001: bind f0010")
	mergedSHA := strings.TrimSpace(gittest.Run(t, dir, env2, "rev-parse", "HEAD"))

	// Commit 3: record a post-merge outcome referencing mergedSHA.
	outcomesDoc := "# Outcomes\n\n| merged | merged_at | filed_at | kind | ref | risk | approval | findings | flagged | summary |\n|---|---|---|---|---|---|---|---|---|---|\n" +
		"| " + mergedSHA + " | " + t2.Format(time.RFC3339) + " | " + t2.Add(5*time.Minute).Format(time.RFC3339) + " | post-merge-check | d0011 | normal | pre-code:approved | - | no | demo failure |\n"
	if err := os.WriteFile(filepath.Join(dir, ".trackers", "z-nile", "outcomes.md"), []byte(outcomesDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env2, "add", "-A")
	gittest.Run(t, dir, env2, "commit", "-qm", "record outcome")

	collectEnv := append(append([]string(nil), env...), "ZN_LIVE=off", "ZN_LIVE_DIR="+t.TempDir())
	facts, err := Collect(context.Background(), dir, collectEnv)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	// Verify non-zero Escapes count.
	escapeTotal := 0
	for _, c := range facts.Escapes.Cells {
		escapeTotal += c.Count
	}
	if escapeTotal == 0 {
		t.Fatalf("expected non-zero escape count from done ticket harvest, got %+v", facts.Escapes)
	}

	// Verify non-zero Trust counts and streaks.
	if facts.Trust.Counts.Tickets == 0 || facts.Trust.Counts.Approvals == 0 {
		t.Fatalf("expected non-zero trust counts, got %+v", facts.Trust.Counts)
	}
	hasPositiveStreak := false
	for _, s := range facts.Trust.Streaks {
		if s.Current > 0 {
			hasPositiveStreak = true
			break
		}
	}
	if !hasPositiveStreak {
		t.Fatalf("expected at least one positive trust streak, got %+v", facts.Trust.Streaks)
	}

	// Verify Outcomes with history and populated tiers/records.
	if !facts.Outcomes.HasHistory || facts.Outcomes.Records == 0 || len(facts.Outcomes.Tiers) == 0 {
		t.Fatalf("expected git-backed outcomes with records and tiers, got %+v", facts.Outcomes)
	}

	// Verify LeadTime with history, non-empty tickets, and positive lead time.
	if !facts.LeadTime.HasHistory || len(facts.LeadTime.Tickets) == 0 || facts.LeadTime.All.LeadSeconds <= 0 {
		t.Fatalf("expected git-backed leadtime with positive lead seconds, got %+v", facts.LeadTime)
	}

	// Second Collect on same HEAD should hit metrics cache and return identical summaries.
	facts2, err := Collect(context.Background(), dir, collectEnv)
	if err != nil {
		t.Fatalf("Collect (cached): %v", err)
	}
	if facts2.LeadTime.All.LeadSeconds != facts.LeadTime.All.LeadSeconds || facts2.Outcomes.Records != facts.Outcomes.Records {
		t.Fatalf("cached Collect diverged: first=%+v second=%+v", facts.LeadTime.All, facts2.LeadTime.All)
	}
}
