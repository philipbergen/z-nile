package f0725_acceptance_test

// Black-box acceptance tests for f0725 (Dream artifacts and costs): strictly one Test* per checked ACn.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// AC1: First ./zn dream run creates orphan root commit on refs/heads/dream-log with z-nile/dream/<YYYY-MM-DD>.md and
// z-nile/dream/spend.tsv, leaving main/HEAD/index/working tree and ticket spend ledgers untouched.
func TestF0725AC1OrphanBranchAndIsolation(t *testing.T) {
	f := newFixture(t)
	f.seedItem("c0201", true, map[string]string{"spend.md": "| when | subject |\n|---|---|\n| 2026-12-01 | ticket |\n"})
	f.commitPush("seed ticket with spend.md")
	// Seed a ticket spend ref to verify dream never touches refs/zn/state/spend.
	blob := f.mustEnv(f.main, nil, "sh", "-c", "printf 'ticket spend\\n' | git hash-object -w --stdin")
	f.must(f.main, "git", "update-ref", "refs/zn/state/spend", blob)

	refsBefore := f.refsExcludingDreamLog()
	treeBefore := f.treeOutsideCache()
	headBefore := f.must(f.main, "git", "rev-parse", "HEAD")

	_, out, _ := f.mustDreamAt(f.now, nil)
	if !strings.Contains(out, "dream-log:") {
		t.Errorf("stdout does not mention dream-log commit:\n%s", out)
	}
	if f.refsExcludingDreamLog() != refsBefore {
		t.Error("zn dream modified a ref outside dream-log or modified the index")
	}
	if f.treeOutsideCache() != treeBefore {
		t.Error("zn dream modified a file outside .cache")
	}
	if f.must(f.main, "git", "rev-parse", "HEAD") != headBefore {
		t.Error("zn dream moved HEAD")
	}
	parents := f.must(f.main, "git", "log", "-1", "--format=%P", dreamLogRef)
	if parents != "" {
		t.Errorf("first dream-log commit has parents %q, want orphan root", parents)
	}
	files := sortCopy(strings.Fields(f.must(f.main, "git", "ls-tree", "-r", "--name-only", dreamLogRef)))
	wantFiles := []string{"z-nile/dream/" + f.today() + ".md", dreamSpendPath}
	if strings.Join(files, "\n") != strings.Join(wantFiles, "\n") {
		t.Errorf("dream-log files = %v, want %v", files, wantFiles)
	}
	if got := f.must(f.main, "git", "rev-parse", "refs/zn/state/spend"); got != blob {
		t.Errorf("refs/zn/state/spend changed from %s to %s", blob, got)
	}
	// Verify the commit was also pushed to origin/dream-log.
	localTip := f.must(f.main, "git", "rev-parse", dreamLogRef)
	originTip := f.must(f.main, "git", "--git-dir", f.origin, "rev-parse", dreamLogRef)
	if originTip != localTip {
		t.Errorf("origin dream-log = %s, want local tip %s", originTip, localTip)
	}
}

// AC2: Same-day rerun replaces z-nile/dream/<YYYY-MM-DD>.md, preserves earlier days, appends a new row to
// z-nile/dream/spend.tsv, and records exact added/removed line diff counts.
func TestF0725AC2SameDayRerunDiffAndAppend(t *testing.T) {
	f := newFixture(t)
	day1 := f.now.Add(-24 * time.Hour)
	day2 := f.now
	day1Path := "z-nile/dream/" + day1.Format("2006-01-02") + ".md"
	day2Path := "z-nile/dream/" + day2.Format("2006-01-02") + ".md"

	f.mustDreamAt(day1, nil)
	day1Blob := f.gitShow(dreamLogRef + ":" + day1Path)
	tip1 := f.must(f.main, "git", "rev-parse", dreamLogRef)

	f.mustDreamAt(day2, nil)
	day2First := f.gitShow(dreamLogRef + ":" + day2Path)
	_, rowsAfter2 := parseTSV(t, f.gitShow(dreamLogRef+":"+dreamSpendPath))
	if len(rowsAfter2) != 2 {
		t.Fatalf("after 2 runs, spend.tsv has %d rows, want 2", len(rowsAfter2))
	}
	row1Line := strings.Split(strings.TrimSuffix(f.gitShow(dreamLogRef+":"+dreamSpendPath), "\n"), "\n")[1]

	// Change origin/main so the same-day rerun produces a different report on day2.
	f.write(f.main, "AGENTS.md", agentsDoc+"See `z-nile/missing-for-ac2.sh`.\n", 0o644)
	f.commitPush("add dead ref for AC2 diff")
	tip2 := f.must(f.main, "git", "rev-parse", dreamLogRef)

	f.mustDreamAt(day2, nil)
	tip3 := f.must(f.main, "git", "rev-parse", dreamLogRef)
	if parent := f.must(f.main, "git", "log", "-1", "--format=%P", tip3); parent != tip2 {
		t.Errorf("third commit parent = %s, want %s", parent, tip2)
	}
	if f.must(f.main, "git", "log", "-1", "--format=%P", tip2) != tip1 {
		t.Errorf("second commit parent does not equal tip1 %s", tip1)
	}
	if got := f.gitShow(dreamLogRef + ":" + day1Path); got != day1Blob {
		t.Error("same-day rerun altered or removed day1's report")
	}
	day2Second := f.gitShow(dreamLogRef + ":" + day2Path)
	if day2Second == day2First {
		t.Fatal("fixture did not produce a changed day2 report on rerun")
	}
	spendText := f.gitShow(dreamLogRef + ":" + dreamSpendPath)
	spendLines := strings.Split(strings.TrimSuffix(spendText, "\n"), "\n")
	if len(spendLines) != 4 {
		t.Fatalf("spend.tsv has %d lines, want 4 (header + 3 rows):\n%s", len(spendLines), spendText)
	}
	if spendLines[1] != row1Line {
		t.Errorf("row 1 changed:\ngot:  %s\nwant: %s", spendLines[1], row1Line)
	}
	_, rows := parseTSV(t, spendText)
	wantAdd2, wantRem2 := lcsDiff("", day2First)
	if rows[1]["added"] != strconv.Itoa(wantAdd2) || rows[1]["removed"] != strconv.Itoa(wantRem2) {
		t.Errorf("first day2 row diff = +%s -%s, want +%d -%d", rows[1]["added"], rows[1]["removed"], wantAdd2, wantRem2)
	}
	wantAdd3, wantRem3 := lcsDiff(day2First, day2Second)
	if rows[2]["added"] != strconv.Itoa(wantAdd3) || rows[2]["removed"] != strconv.Itoa(wantRem3) {
		t.Errorf("rerun day2 row diff = +%s -%s, want +%d -%d", rows[2]["added"], rows[2]["removed"], wantAdd3, wantRem3)
	}
	if gotLines := splitLinesCount(day2Second); gotLines == 0 {
		t.Error("day2 report is empty")
	}
}

// AC3: z-nile/dream/spend.tsv uses the 14-column header with no energy column, sets records=1, records wall/minutes, and
// marks absent model metrics (tokens, cpu, ai, cost_usd, test) in unmeasured.
func TestF0725AC3SpendTSVSchemaNoEnergy(t *testing.T) {
	f := newFixture(t)
	f.mustDreamAt(f.now, nil)
	header, rows := parseTSV(t, f.gitShow(dreamLogRef+":"+dreamSpendPath))
	if header != dreamSpendHeader {
		t.Fatalf("header = %q, want %q", header, dreamSpendHeader)
	}
	if strings.Contains(strings.ToLower(header), "energy") {
		t.Errorf("header must not contain energy column: %q", header)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	r := rows[0]
	if r["records"] != "1" {
		t.Errorf("records = %q, want 1", r["records"])
	}
	if !strings.Contains(r["subject"], f.today()) {
		t.Errorf("subject = %q, want date %s", r["subject"], f.today())
	}
	for _, col := range []string{"minutes", "wall"} {
		v, err := strconv.ParseFloat(r[col], 64)
		if err != nil || v < 0 {
			t.Errorf("%s = %q, want non-negative float", col, r[col])
		}
		if hasFlag(r["unmeasured"], col) {
			t.Errorf("%s must not be marked unmeasured: %q", col, r["unmeasured"])
		}
	}
	for _, col := range []string{"tokens", "model", "cpu", "ai", "test", "cost_usd"} {
		if r[col] != "" {
			t.Errorf("%s = %q, want empty when no model step ran", col, r[col])
		}
	}
	for _, flag := range []string{"ai", "cost_usd", "cpu", "test", "tokens"} {
		if !hasFlag(r["unmeasured"], flag) {
			t.Errorf("unmeasured = %q, missing %q", r["unmeasured"], flag)
		}
	}
}

// AC4: When the audit model step emits total_cost_usd/cost_usd (with Pricing: nil), spend.tsv records cost_usd, tokens,
// model, cpu, and ai; when no cost is emitted, cost_usd is empty and marked unmeasured.
func TestF0725AC4ModelMetricsAndCostUSD(t *testing.T) {
	f := newFixture(t)
	f.fakeClaude(streamResult(pairsAns, true, 0.042))
	f.mustDreamAt(f.now, nil, "--cli", "claude")

	f.fakeClaude(streamResult(pairsAns, false, 0))
	f.mustDreamAt(f.now, nil, "--cli", "claude")

	_, rows := parseTSV(t, f.gitShow(dreamLogRef+":"+dreamSpendPath))
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	withCost, noCost := rows[0], rows[1]
	if withCost["cost_usd"] != "0.0420" {
		t.Errorf("withCost cost_usd = %q, want 0.0420", withCost["cost_usd"])
	}
	if withCost["model"] != "claude-sonnet-5-5-medium" {
		t.Errorf("withCost model = %q, want claude-sonnet-5-5-medium", withCost["model"])
	}
	if tok, err := strconv.Atoi(withCost["tokens"]); err != nil || tok <= 0 {
		t.Errorf("withCost tokens = %q, want positive int", withCost["tokens"])
	}
	for _, col := range []string{"cpu", "ai"} {
		if v, err := strconv.ParseFloat(withCost[col], 64); err != nil || v < 0 {
			t.Errorf("withCost %s = %q, want non-negative float", col, withCost[col])
		}
		if hasFlag(withCost["unmeasured"], col) {
			t.Errorf("withCost unmeasured unexpectedly lists %q: %q", col, withCost["unmeasured"])
		}
	}
	if hasFlag(withCost["unmeasured"], "cost_usd") || hasFlag(withCost["unmeasured"], "tokens") {
		t.Errorf("withCost unmeasured = %q, must not list cost_usd or tokens", withCost["unmeasured"])
	}
	if !hasFlag(withCost["unmeasured"], "test") {
		t.Errorf("withCost unmeasured = %q, want test", withCost["unmeasured"])
	}

	if noCost["cost_usd"] != "" {
		t.Errorf("noCost cost_usd = %q, want empty", noCost["cost_usd"])
	}
	if !hasFlag(noCost["unmeasured"], "cost_usd") {
		t.Errorf("noCost unmeasured = %q, want cost_usd", noCost["unmeasured"])
	}
	if tok, err := strconv.Atoi(noCost["tokens"]); err != nil || tok <= 0 {
		t.Errorf("noCost tokens = %q, want positive int", noCost["tokens"])
	}
}

// AC5: Committed dream-log Markdown redacts any claude/-sourced taste candidate text while keeping rework.md-only
// candidates verbatim and leaving .cache/dream/<YYYY-MM-DD>.md unredacted.
func TestF0725AC5TranscriptRedactionAndLocalReport(t *testing.T) {
	f := newFixture(t)
	canary := "CANARY-TRANSCRIPT-9F2A"
	f.session(f.main, "aaaaaaaa-1111", userTurn(f.now.Add(-time.Hour), "No, never leak "+canary))
	f.session(filepath.Join(f.main, ".worktree", "demo"), "bbbbbbbb-2222", userTurn(f.now.Add(-2*time.Hour), "no, never leak "+canary))
	f.seedItem("f0110", false, map[string]string{"rework.md": reworkText(f.now.Add(-time.Hour), "G1", "Don't add extra flags")})
	f.seedItem("f0111", false, map[string]string{"rework.md": reworkText(f.now.Add(-30*time.Minute), "G2", "don't add extra FLAGS")})
	f.commitPush("seed rework candidates")

	local, _, _ := f.mustDreamAt(f.now, nil)
	committed := f.gitShow(dreamLogRef + ":z-nile/dream/" + f.today() + ".md")

	if !strings.Contains(local, canary) {
		t.Errorf("local report should stay unredacted and contain %q:\n%s", canary, local)
	}
	if strings.Contains(committed, canary) {
		t.Errorf("committed dream-log report leaked canary %q:\n%s", canary, committed)
	}
	if !strings.Contains(committed, "[redacted transcript correction (2 sources)]") {
		t.Errorf("committed dream-log report lacks redaction placeholder:\n%s", committed)
	}
	if !strings.Contains(committed, "don't add extra FLAGS") {
		t.Errorf("committed dream-log report lost verbatim rework candidate:\n%s", committed)
	}
}

// AC6: Refuses cleanly when refs/heads/dream-log is checked out in a worktree, refuses malformed spend.tsv, and when
// push fails prints a warning on stderr and exits 0 keeping the local commit.
func TestF0725AC6RefusalsAndOfflinePushWarning(t *testing.T) {
	f := newFixture(t)
	f.mustDreamAt(f.now, nil)
	tip1 := f.must(f.main, "git", "rev-parse", dreamLogRef)

	// 1. Checked-out dream-log worktree refusal.
	wt := filepath.Join(f.tmp, "wt-dream-log")
	f.must(f.main, "git", "worktree", "add", "-q", wt, "dream-log")
	_, _, errOut, code := f.dreamAt(f.now, nil)
	if code == 0 || !strings.Contains(errOut, dreamLogRef) {
		t.Errorf("checked-out dream-log exited %d stderr=%q, want non-zero naming %s", code, errOut, dreamLogRef)
	}
	if got := f.must(f.main, "git", "rev-parse", dreamLogRef); got != tip1 {
		t.Errorf("dream-log moved during checked-out refusal: %s -> %s", tip1, got)
	}
	f.must(f.main, "git", "worktree", "remove", "-f", wt)

	// 2. Malformed spend.tsv refusal.
	badBlob := f.mustEnv(f.main, nil, "sh", "-c", "printf 'bad\\theader\\n' | git hash-object -w --stdin")
	treeSpec := fmt.Sprintf("100644 blob %s\tspend.tsv\n", badBlob)
	dreamTree := f.mustEnv(f.main, nil, "sh", "-c", "printf '"+treeSpec+"' | git mktree")
	znTree := f.mustEnv(f.main, nil, "sh", "-c", "printf '040000 tree "+dreamTree+"\\tdream\\n' | git mktree")
	rootTree := f.mustEnv(f.main, nil, "sh", "-c", "printf '040000 tree "+znTree+"\\tz-nile\\n' | git mktree")
	badTip := f.must(f.main, "git", "commit-tree", rootTree, "-p", tip1, "-m", "corrupt spend.tsv")
	f.must(f.main, "git", "update-ref", dreamLogRef, badTip, tip1)

	_, _, errOut, code = f.dreamAt(f.now, nil)
	if code == 0 || !strings.Contains(errOut, dreamSpendPath) {
		t.Errorf("malformed spend.tsv exited %d stderr=%q, want non-zero naming %s", code, errOut, dreamSpendPath)
	}
	if got := f.must(f.main, "git", "rev-parse", dreamLogRef); got != badTip {
		t.Errorf("dream-log moved during malformed spend.tsv refusal: %s -> %s", badTip, got)
	}

	// 3. Push failure warns on stderr and exits 0 keeping the local commit (reset to good tip1 first).
	f.must(f.main, "git", "update-ref", dreamLogRef, tip1, badTip)
	hookPath := filepath.Join(f.origin, "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hookPath, []byte("#!/bin/sh\necho 'rejected by hook' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, errOut, code = f.dreamAt(f.now, nil)
	if code != 0 {
		t.Errorf("offline push failure exited %d, want 0:\n%s", code, errOut)
	}
	if !strings.Contains(errOut, "dream: warning: could not push dream-log:") {
		t.Errorf("offline push failure stderr lacks warning:\n%s", errOut)
	}
	newTip := f.must(f.main, "git", "rev-parse", dreamLogRef)
	if newTip == tip1 {
		t.Error("offline push failure did not retain the new local dream-log commit")
	}
}

// AC7: z-nile/skills/zz-rules/SKILL.md documents refs/heads/dream-log in Worktrees rule 1 and the dream table row.
func TestF0725AC7DocsNameDreamLog(t *testing.T) {
	rules := repoFile(t, "z-nile/skills/zz-rules/SKILL.md")
	start := strings.Index(rules, "The complete list of commands that may run there:\n")
	end := strings.Index(rules, "\n   The tracker enforces")
	if start < 0 || end < start {
		t.Fatal("zz-rules lost its list of commands allowed in the main checkout")
	}
	allowed := rules[start:end]
	dreamBullet := ""
	for _, line := range strings.Split(allowed, "\n") {
		if strings.Contains(line, "`./zn dream`") || strings.Contains(line, "`zn dream`") {
			dreamBullet = line
		}
	}
	if !strings.Contains(dreamBullet, "refs/heads/dream-log") {
		t.Errorf("Worktrees rule 1 dream bullet lacks refs/heads/dream-log:\n%s", dreamBullet)
	}
	row := ""
	for _, line := range strings.Split(rules, "\n") {
		if strings.HasPrefix(line, "| dream | ") {
			row = line
		}
	}
	for _, want := range []string{"refs/heads/dream-log", "z-nile/dream/<YYYY-MM-DD>.md", "z-nile/dream/spend.tsv", "f0725"} {
		if !strings.Contains(row, want) {
			t.Errorf("zz-rules dream row lacks %q:\n%s", want, row)
		}
	}
}
