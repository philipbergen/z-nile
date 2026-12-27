package spendutil

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
)

func cleanTestPath() string {
	parts := filepath.SplitList(os.Getenv("PATH"))
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasSuffix(filepath.ToSlash(p), "z-nile/bin") {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return gitx.PreferRealGitPath("/usr/bin:/bin")
	}
	return gitx.PreferRealGitPath(strings.Join(kept, string(os.PathListSeparator)))
}

func cleanTestEnv(t *testing.T) []string {
	t.Helper()
	base := t.TempDir()
	homeDir := filepath.Join(base, "home")
	if err := os.MkdirAll(homeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + cleanTestPath(),
		"HOME=" + homeDir,
		"XDG_CONFIG_HOME=" + filepath.Join(base, "xdg"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=Tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=Tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
		"ZN_LIVE=off",
	}
	if td := os.Getenv("TMPDIR"); td != "" {
		env = append(env, "TMPDIR="+td)
	}
	return env
}

func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		var err error
		gitBin, err = exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
	}
	gitBin = gitx.PreferRealGit(gitBin)
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s%s", args, dir, err, string(out), errBuf.String())
	}
	return strings.TrimSpace(string(out))
}

func TestLedgerParseRenderExtendsAppendOnly(t *testing.T) {
	t.Parallel()
	tok := int64(250)
	wall := 1.25
	row1 := Row{
		When:    "2026-10-05 10:00",
		Subject: "first | line\nwrap",
		Added:   10,
		Removed: 2,
		Minutes: 3.5,
		How:     "explicit",
		Phase:   "build",
		Tokens:  &tok,
		Model:   "claude-opus-4-6",
	}
	rendered := RenderLedger("c0010", "Sample", []Row{row1})
	parsed, err := ParseLedger(rendered)
	if err != nil {
		t.Fatalf("ParseLedger failed: %v", err)
	}
	if parsed.ID != "c0010" || parsed.Title != "Sample" || len(parsed.Rows) != 1 {
		t.Fatalf("unexpected ledger: %+v", parsed)
	}
	if parsed.Rows[0].Subject != "first / line wrap" {
		t.Fatalf("unexpected sanitized subject: %q", parsed.Rows[0].Subject)
	}

	row2 := Row{
		When:       "2026-10-05 10:15",
		Subject:    "measured",
		Added:      5,
		Removed:    1,
		Minutes:    0,
		How:        "measured",
		Phase:      "prep",
		Model:      "claude-opus-4-6",
		Wall:       &wall,
		Unmeasured: "tokens,ai",
	}
	appended, err := AppendLedger(&rendered, "c0010", "Sample", row2)
	if err != nil {
		t.Fatalf("AppendLedger failed: %v", err)
	}
	if err := LedgerAppendOnly(&rendered, appended, "c0010"); err != nil {
		t.Fatalf("LedgerAppendOnly failed: %v", err)
	}
	if err := LedgerAppendOnly(&rendered, rendered, "c0010"); err == nil {
		t.Fatal("expected LedgerAppendOnly to refuse unchanged ledger")
	}
	p2, err := ParseLedger(appended)
	if err != nil {
		t.Fatalf("ParseLedger(appended) failed: %v", err)
	}
	if !LedgerExtends(parsed.Rows, p2.Rows) {
		t.Fatal("expected LedgerExtends(parsed, p2) to be true")
	}
	if LedgerExtends(p2.Rows, parsed.Rows) {
		t.Fatal("expected LedgerExtends(p2, parsed) to be false")
	}
	cost := CostLedger(p2.Rows)
	if cost.Reported != 3.5 || cost.Wall != 1.25 || !cost.TokensOpen || !cost.AIOpen || cost.N != 2 {
		t.Fatalf("unexpected CostLedger: %+v", cost)
	}
}

func TestBufferFoldAndTSV(t *testing.T) {
	t.Parallel()
	nowMS := int64(1760000000000)
	w1, c1 := 1.5, 0.5
	w2, c2 := 2.0, 0.75
	lines := []BufferLine{
		{MS: nowMS - 10000, Kind: "begin", Phase: "prep", Subject: "prep", ID: "c0010", Branch: "prep-c0010"},
		{MS: nowMS - 9000, Kind: "run", Phase: "other", Subject: "probe1", Wall: &w1, CPU: &c1, ID: "c0010", Branch: "prep-c0010"},
		{MS: nowMS - 8000, Kind: "run", Phase: "other", Subject: "probe2", Wall: &w2, CPU: &c2, ID: "c0010", Branch: "prep-c0010"},
		{MS: nowMS - 7000, Kind: "test", Phase: "test", Subject: "unit", Wall: &w1, CPU: &c1, Test: &w1, ID: "", Branch: "prep-c0010"},
		{MS: nowMS - 6000, Kind: "mark", Phase: "mark", Subject: "totals ", ID: "c0010", Branch: "prep-c0010"},
		{MS: nowMS - 5000, Kind: "test", Phase: "test", Subject: "other-ticket", Wall: &w1, ID: "c0099", Branch: "prep-c0010"},
	}
	text := RenderBufferLines(lines)
	reparsed := ParseBuffer(text)
	if len(reparsed) != len(lines) {
		t.Fatalf("ParseBuffer got %d lines, want %d", len(reparsed), len(lines))
	}
	fold := FoldBuffer(reparsed, []string{"c0010"}, "prep-c0010", "deadbeef", nowMS, true)
	got := fold.Rows["c0010"]
	if len(got) != 2 {
		t.Fatalf("expected 2 folded rows for c0010, got %d: %+v", len(got), got)
	}
	if got[0].Phase != "test" || got[1].Phase != "other" || got[1].Subject != "2 runs prep" {
		t.Fatalf("unexpected folded rows: %+v", got)
	}
	if len(fold.Kept) != 2 {
		t.Fatalf("expected mark + c0099 kept, got %+v", fold.Kept)
	}
	tsv := AppendTSV("", got)
	parsedRows, err := ParseTSV(tsv)
	if err != nil || len(parsedRows) != 2 {
		t.Fatalf("ParseTSV failed: err=%v rows=%+v", err, parsedRows)
	}
}

func TestAppendBufferLineRefusesSymlinkCache(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	target := filepath.Join(tmp, "real-cache")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(tmp, ".cache")); err != nil {
		t.Fatal(err)
	}
	if err := AppendBufferLine(tmp, BufferLine{Kind: "test", Phase: "test", Subject: "x"}); err == nil {
		t.Fatal("expected AppendBufferLine to refuse symlinked .cache")
	}
}

func TestAutospendPrepStatsVsCommittedPrepStats(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	runGit(t, tmp, env, "init", "--bare", "-q", "-b", "main", origin)
	runGit(t, tmp, env, "init", "-q", "-b", "main", repo)
	runGit(t, repo, env, "remote", "add", "origin", origin)

	itemDir := ".trackers/z-nile/issues/c0010"
	absItem := filepath.Join(repo, filepath.FromSlash(itemDir))
	if err := os.MkdirAll(filepath.Join(absItem, "acceptance"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(absItem, "check.sh"), []byte("#!/usr/bin/env bash\necho base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-qm", "base")
	runGit(t, repo, env, "push", "-q", "-u", "origin", "main")
	runGit(t, repo, env, "checkout", "-q", "-b", "prep-c0010")

	// Commit 1 added line to check.sh on the prep branch.
	if err := os.WriteFile(filepath.Join(absItem, "check.sh"), []byte("#!/usr/bin/env bash\necho base\necho committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, env, "add", itemDir+"/check.sh")
	runGit(t, repo, env, "commit", "-qm", "committed check update")

	// Now make an uncommitted edit to check.sh (+1 more line) and add two untracked acceptance specs:
	// one WITH trailing newline (3 lines) and one WITHOUT trailing newline (2 lines).
	if err := os.WriteFile(filepath.Join(absItem, "check.sh"), []byte("#!/usr/bin/env bash\necho base\necho committed\necho uncommitted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(absItem, "acceptance", "with-nl.spec.luau"), []byte("line1\nline2\nline3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(absItem, "acceptance", "no-nl.spec.luau"), []byte("line1\nline2"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	item := store.Item{ID: "c0010", Kind: store.KindIssue, State: store.StateBacklog, Dir: itemDir, Doc: itemDir + "/c0010.md"}

	// Committed PrepStats (for ./zn spend --phase prep) must count ONLY the committed origin/main...HEAD diff (+1 line).
	committedStats, owners := PrepStats(ctx, repo, env, []store.Item{item}, nil)
	committedAdded := 0
	for _, st := range committedStats {
		committedAdded += st.Added
	}
	if committedAdded != 1 {
		t.Fatalf("PrepStats committedAdded = %d, want 1 (stats=%+v)", committedAdded, committedStats)
	}
	if len(owners["c0010"]) != 1 || owners["c0010"][0] != itemDir {
		t.Fatalf("unexpected PrepStats owners: %+v", owners)
	}

	// Working-tree AutospendPrepStats (for ./zn status <id> prepared) must count working-tree check.sh diff (+2)
	// plus untracked acceptance specs (3 + 2 = 5) = 7 lines total.
	owned, autoStats := AutospendPrepStats(ctx, repo, env, itemDir)
	autoAdded := 0
	for _, st := range autoStats {
		autoAdded += st.Added
	}
	if autoAdded != 7 {
		t.Fatalf("AutospendPrepStats autoAdded = %d, want 7 (owned=%v stats=%+v)", autoAdded, owned, autoStats)
	}
	if len(owned) != 3 {
		t.Fatalf("AutospendPrepStats owned = %v, want 3 paths", owned)
	}
}

func TestReworkClassificationAndLines(t *testing.T) {
	t.Parallel()
	front := map[string]string{"fixes": "[f0010]", "shipped": "no"}
	if !IsRuled(front, `Ruled (user, 2026-11-01), shipped: no: "never shipped"`) {
		t.Fatal("expected IsRuled true")
	}
	if IsRuled(front, "```\nRuled (user, 2026-11-01), shipped: no: \"fenced\"\n```\n") {
		t.Fatal("expected fenced Ruled line to be ignored")
	}
	if !KeyIgnored(front, "plain text without ruling\n") {
		t.Fatal("expected KeyIgnored true when shipped: no has no ruling")
	}
	verdicts := ClassifyRework(
		[]Defect{
			{ID: "d0010", Created: "2026-10-10", Fixes: []string{"f0010"}},
			{ID: "d0011", Created: "2026-10-01", Fixes: []string{"f0010"}},
			{ID: "d0012", Created: "2026-10-10"},
			{ID: "d0013", Created: "2026-10-10", Fixes: []string{"f0010"}, Ruled: true},
			{ID: "d0014", Created: "2026-10-05", Fixes: []string{"f0010"}},
		},
		map[string]string{"f0010": "2026-10-05"},
		func(id string) bool { return id == "f0010" },
	)
	if verdicts[0].Class != "shipped" || verdicts[1].Class != "open" || verdicts[2].Class != "unrecorded" || verdicts[3].Class != "ruled" || verdicts[4].Class != "shipped" {
		t.Fatalf("unexpected verdicts: %+v", verdicts)
	}
	lines := ReworkLines([]ReworkRow{
		{ID: "f0010", Type: "feature", Added: 100, Minutes: 10},
		{ID: "d0010", Type: "defect", Added: 30, Minutes: 5},
		{ID: "d0011", Type: "defect", Added: 20, Minutes: 2},
	}, verdicts, true)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "OVER 20% TARGET") || !strings.Contains(joined, "d0011 (fixes f0010)") {
		t.Fatalf("unexpected ReworkLines:\n%s", joined)
	}
}

func TestDispatchPendingAndRounds(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	home := DispatchHomeAt(tmp)
	if err := os.MkdirAll(filepath.Join(home, "f0010"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "judge-tmp"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"pending":[{"id":"f0010","phase":"prep","tokens":500,"minutes":0,"model":"claude-opus-4-6","note":"dispatch z-design"}]}`
	if err := os.WriteFile(filepath.Join(home, "f0010", "state.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "judge-tmp", "state.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := PendingReport(home, "")
	if len(rep) != 1 || !strings.Contains(rep[0], `f0010 prep 500 tokens, 0 min, claude-opus-4-6, note "dispatch z-design"`) {
		t.Fatalf("unexpected PendingReport: %+v", rep)
	}
	d, c := CountReviewRounds([]string{"a/design-review-001.md", "a/design-review-001.md", "a/review-001.md", "a/final-review-001.md"})
	if d != 1 || c != 1 {
		t.Fatalf("CountReviewRounds = (%d,%d), want (1,1)", d, c)
	}
}

func TestParseHistoryAndDoneDays(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	tmp := t.TempDir()
	runGit(t, tmp, env, "init", "-q", "-b", "main")
	if err := os.MkdirAll(filepath.Join(tmp, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "z-nile", "projects.toml"), []byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doneDir := filepath.Join(tmp, ".trackers", "z-nile", "issues", "done", "f0010")
	if err := os.MkdirAll(doneDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(doneDir, "f0010.md"), []byte("---\nid: f0010\nstatus: done-a-b-c\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, tmp, env, "add", "-A")
	runGit(t, tmp, env, "commit", "-qm", "done f0010")
	days := HistoryDoneDays(context.Background(), tmp, env)
	if days == nil || days["f0010"] == "" {
		t.Fatalf("expected f0010 done day, got %+v", days)
	}
}

func TestSpendWritersRaftPrepAndErrors(t *testing.T) {
	t.Parallel()
	env := cleanTestEnv(t)
	repo := t.TempDir()
	runGit(t, repo, env, "init", "-q", "-b", "main")
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Sample\nslug: sample\nissues: [c0010, c0011]\nstatus: prepared-a-b-c\n---\n# R0010\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0010\n")
	write(".trackers/z-nile/issues/c0010/spend.d/host-00000001.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"+
			"2026-12-21 10:00\tprep\t12\t2\tprep\t500\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai\n"+
			"2026-12-21 10:01\tprep\t1\t0\tprep\t100\t\t\t\t\t\twall,cpu,ai\n")
	write(".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Two\nslug: two\nraft: R0010\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0011\n")
	write(".trackers/z-nile/issues/c0011/spend.d/host-00000002.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"+
			"2026-12-21 10:02\tprep\t5\t1\tprep\t200\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai\n"+
			"2026-12-21 10:03\tprep\t3\t0\tprep\t150\tclaude-sonnet-4-6\t\t\t\t\twall,cpu,ai\n"+
			"2026-12-21 10:04\tbuild\t9\t1\tbuild\t300\tgemini-4-neon\t\t\t\t\twall,cpu,ai\n")
	write(".trackers/z-nile/rafts/R0020/R0020.md", "---\nid: R0020\ntype: chore\ntitle: Empty\nslug: empty\nissues: []\nstatus: prepared-a-b-c\n---\n# R0020\n")
	write(".trackers/z-nile/rafts/R0030/R0030.md", "---\nid: R0030\ntype: chore\ntitle: Broken\nslug: broken\nissues: [c9999]\nstatus: prepared-a-b-c\n---\n# R0030\n")
	runGit(t, repo, env, "add", "-A")
	runGit(t, repo, env, "commit", "-qm", "seed")

	reg, err := projects.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	tr := store.NewTracker(repo, reg)

	// Raft prep discovers unique models across members in order, skipping empty models and ignoring subject prefix.
	r10, err := tr.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	got, why := SpendWriters(tr, *r10, "prep", repo)
	want := []string{"claude-opus-4-6", "claude-sonnet-4-6"}
	if why != "" || !slices.Equal(got, want) {
		t.Fatalf("SpendWriters(R0010, prep) = (%v, %q), want (%v, \"\")", got, why, want)
	}

	// Raft build still discovers member build rows.
	gotBuild, whyBuild := SpendWriters(tr, *r10, "build", repo)
	if whyBuild != "" || !slices.Equal(gotBuild, []string{"gemini-4-neon"}) {
		t.Fatalf("SpendWriters(R0010, build) = (%v, %q), want ([gemini-4-neon], \"\")", gotBuild, whyBuild)
	}

	// Raft with no members returns empty list and exact missing-row reason.
	r20, err := tr.Get("R0020")
	if err != nil {
		t.Fatal(err)
	}
	gotEmpty, whyEmpty := SpendWriters(tr, *r20, "prep", repo)
	if len(gotEmpty) != 0 || whyEmpty != "R0020 has no prep spend row with a model" {
		t.Fatalf("SpendWriters(R0020, prep) = (%v, %q)", gotEmpty, whyEmpty)
	}

	// tr.Members error propagates with the expected refusal wording.
	badRepo := t.TempDir()
	badWrite := func(rel, content string) {
		t.Helper()
		p := filepath.Join(badRepo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	badWrite("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	badWrite(".trackers/z-nile/rafts/R0030/R0030.md", "---\nid: R0030\ntype: chore\ntitle: Broken\nslug: broken\nissues: [c0030]\nstatus: prepared-a-b-c\n---\n# R0030\n")
	badWrite(".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\nbroken frontmatter without closing fence\n")
	badReg, err := projects.Load(badRepo)
	if err != nil {
		t.Fatal(err)
	}
	badTr := store.NewTracker(badRepo, badReg)
	r30, err := badTr.Get("R0030")
	if err != nil {
		t.Fatal(err)
	}
	gotErr, whyErr := SpendWriters(badTr, *r30, "prep", badRepo)
	if len(gotErr) != 0 || !strings.HasPrefix(whyErr, "the spend rows of R0030 could not be read (") {
		t.Fatalf("SpendWriters(R0030, prep) = (%v, %q)", gotErr, whyErr)
	}

	// ReviewRecNoteFor matches member prep writers for raft design-review.
	note := ReviewRecNoteFor(tr, *r10, "prep", "claude-opus-4-6", repo)
	wantNote := "(same-model: reviewed on claude-opus-4-6's model, which wrote the text)"
	if note != wantNote {
		t.Fatalf("ReviewRecNoteFor(R0010, prep) = %q, want %q", note, wantNote)
	}
}
