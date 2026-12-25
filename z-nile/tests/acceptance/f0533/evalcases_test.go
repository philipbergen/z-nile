package f0533_acceptance_test

// AC7: proposed eval cases, each as f0529's three case files with its suite folder, from a defect with fixes:, a final-review
// verdict change and a guess ruling change; not ready for one that cannot be derived; nothing written under z-nile/evals/.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type evalFixture struct {
	*fixture
	landC0101, base, head, fix, prep    string
	gone, land0121, base0121, landC0111 string
}

// defectDoc is a defect's document whose body names the file the defect is in.
func defectDoc(id, fixes, file string) string {
	return strings.Replace(itemDoc(id, "fixes: ["+fixes+"]"), "\n\n## Open to the human", "\n\n## Problem\n- The defect is in `"+file+"`.\n\n## Open to the human", 1)
}

func newEvalFixture(t *testing.T) *evalFixture {
	f := &evalFixture{fixture: newFixture(t)}
	now := f.now
	// c0101 lands five days ago under an older tracker layout, changing z-nile/a.go and the watch file every landing touches;
	// the layout moves inside the window. d0116 fixes it three days ago, d0102 within the hours; both change a.go and w.txt.
	f.write(f.main, "z-nile/.tracker/issues/c0101/c0101.md", itemDoc("c0101", ""), 0o644)
	f.write(f.main, itemDir("d0102", false)+"/d0102.md", defectDoc("d0102", "c0101", "z-nile/a.go"), 0o644)
	f.write(f.main, itemDir("d0116", false)+"/d0116.md", defectDoc("d0116", "c0101", "z-nile/a.go"), 0o644)
	f.seedItem("d0105", false, "", nil)
	f.seedItem("c0099", false, "", nil)
	f.seedItem("c0098", false, "", nil)
	// c0111 (done four days ago) and c0112 (in the backlog): the compaction renames c0111 to c0113 and gives c0112 the freed id
	f.seedItem("c0111", false, "", nil)
	f.seedItem("c0112", false, "", nil)
	// R0126 and R0128, in the backlog: the compaction renames R0126 to the unused R0127 and gives R0128 R0108's freed id
	f.seedItem("R0126", false, "issues: [c0122]", nil)
	f.seedItem("R0128", false, "issues: [c0122]", nil)
	f.write(f.main, itemDir("d0114", false)+"/d0114.md", defectDoc("d0114", "c0111", "z-nile/k.go"), 0o644)
	f.write(f.main, itemDir("d0106", false)+"/d0106.md", defectDoc("d0106", "c0107", "z-nile/a.go"), 0o644)
	f.write(f.main, itemDir("d0119", false)+"/d0119.md", defectDoc("d0119", "c0099", "z-nile/a.go"), 0o644)
	f.commitPushAt("backlog", now.Add(-6*24*time.Hour))
	f.moveTree("z-nile/.tracker/issues/c0101", "z-nile/.tracker/issues/done/c0101")
	f.write(f.main, "z-nile/a.go", "package a\n\n// v2\n", 0o644)
	f.write(f.main, "z-nile/w.txt", "v2\n", 0o644)
	f.landC0101 = f.commitPushAt("c0101: land", now.Add(-5*24*time.Hour))
	f.moveToDone("c0099")
	f.moveToDone("c0098")
	f.moveToDone("c0111")
	f.write(f.main, itemDir("c0111", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: renamed before it landed\n", 0o644)
	f.write(f.main, "z-nile/a.go", "package a\n\n// v2b\n", 0o644)
	f.write(f.main, "z-nile/k.go", "package k\n\n// old\n", 0o644)
	f.commitPushAt("c0099, c0098 and c0111: land", now.Add(-4*24*time.Hour))
	// R0108: a raft whose changes round is answered by approve four days ago, reviewing c0101's landing; the compaction renames
	// it to R0109 while it is done, so the commits that add its rounds under the new id are the compaction's: its history is cut
	f.seedItem("R0108", true, "issues: [c0101]", map[string]string{
		"final-review-001.md": "# final review 001\nInputs: HEAD " + f.landC0101[:12] + "\n\n### F1 [high] x\nWhere: `z-nile/a.go:1`\n\nVerdict: changes\n",
		"final-review-002.md": "# final review 002\n\nVerdict: approve\n",
	})
	f.commitPushAt("R0108: final reviews, done", now.Add(-4*24*time.Hour+time.Minute))
	f.moveToDone("d0116")
	f.write(f.main, "z-nile/a.go", "package a\n\n// v2c\n", 0o644)
	f.write(f.main, "z-nile/w.txt", "v2c\n", 0o644)
	f.commitPushAt("d0116: land", now.Add(-3*24*time.Hour))
	// R0117: a changes round answered by approve three days ago (its Inputs: line names no commit, so it is not ready, but it is a case
	// of the 7d window and not of the 1d one)
	f.seedItem("R0117", false, "issues: [c0118]", map[string]string{
		"final-review-001.md": "# final review 001\nInputs: the branch head, after sync\n\n### F1 [high] x\nWhere: `z-nile/a.go:1`\n\nVerdict: changes\n",
		"final-review-002.md": "# final review 002\n\nVerdict: approve\n",
	})
	f.commitPushAt("R0117: final reviews", now.Add(-3*24*time.Hour+time.Minute))
	// R0125: a changes round answered by approve three days ago; its folder moves in the last hours, which adds its rounds
	// again: a case of the 7d window, never of the 1d one
	f.seedItem("R0125", false, "issues: [c0101]", map[string]string{
		"final-review-001.md": "# final review 001\nInputs: HEAD " + f.landC0101[:12] + "\n\n### F1 [high] x\nWhere: `z-nile/a.go:1`\n\nVerdict: changes\n",
		"final-review-002.md": "# final review 002\n\nVerdict: approve\n",
	})
	f.commitPushAt("R0125: final reviews", now.Add(-3*24*time.Hour+2*time.Minute))
	f.moveTree("z-nile/.tracker/issues/done/c0101", itemDir("c0101", true))
	f.commitPushAt("tracker: move the root", now.Add(-100*time.Minute))
	f.moveTree(itemDir("R0125", false), ".trackers/z-nile/rafts/active/R0125")
	f.commitPushAt("tracker: move R0125", now.Add(-99*time.Minute))
	// a compaction inside the window, by its map: c0099 becomes c0107, and c0098 takes the freed id c0099 (both done, so the
	// histories of c0107 and of today's c0099 are both cut); c0111 (done) becomes c0113 (cut) and c0112, in the backlog, takes
	// c0111, so today's c0111 lands at its own later add, not at the older item's; R0108 (done) becomes R0109 (cut)
	f.moveTree(itemDir("c0099", true), itemDir("c0107", true))
	f.must(f.main, "git", "mv", itemDir("c0107", true)+"/c0099.md", itemDir("c0107", true)+"/c0107.md")
	f.moveTree(itemDir("c0098", true), itemDir("c0099", true))
	f.must(f.main, "git", "mv", itemDir("c0099", true)+"/c0098.md", itemDir("c0099", true)+"/c0099.md")
	f.moveTree(itemDir("c0111", true), itemDir("c0113", true))
	f.must(f.main, "git", "mv", itemDir("c0113", true)+"/c0111.md", itemDir("c0113", true)+"/c0113.md")
	f.moveTree(itemDir("c0112", false), itemDir("c0111", false))
	f.must(f.main, "git", "mv", itemDir("c0111", false)+"/c0112.md", itemDir("c0111", false)+"/c0111.md")
	f.moveTree(itemDir("R0108", true), itemDir("R0109", true))
	f.must(f.main, "git", "mv", itemDir("R0109", true)+"/R0108.md", itemDir("R0109", true)+"/R0109.md")
	f.moveTree(itemDir("R0126", false), itemDir("R0127", false))
	f.must(f.main, "git", "mv", itemDir("R0127", false)+"/R0126.md", itemDir("R0127", false)+"/R0127.md")
	f.moveTree(itemDir("R0128", false), itemDir("R0108", false))
	f.must(f.main, "git", "mv", itemDir("R0108", false)+"/R0128.md", itemDir("R0108", false)+"/R0108.md")
	f.write(f.main, ".trackers/compaction.txt", "# compact, demo\nc0098 c0099\nc0099 c0107\nc0111 c0113\nc0112 c0111\nR0108 R0109\nR0126 R0127\nR0128 R0108\n", 0o644)
	f.commitPushAt("tracker: compact ids", now.Add(-95*time.Minute))
	// c0107's folder moves out and back after the compaction: two more adds, neither a landing of a history that is cut
	f.moveTree(itemDir("c0107", true), "z-nile/.tracker/issues/done/c0107")
	f.commitPushAt("tracker: move c0107 out", now.Add(-94*time.Minute))
	f.moveTree("z-nile/.tracker/issues/done/c0107", itemDir("c0107", true))
	f.commitPushAt("tracker: move c0107 back", now.Add(-93*time.Minute))
	f.moveToDone("d0102")
	f.write(f.main, "z-nile/a.go", "package a\n\n// v3\n", 0o644)
	f.write(f.main, "z-nile/w.txt", "v3\n", 0o644)
	f.write(f.main, "z-nile/c.go", "package c\n", 0o644)
	f.commitPushAt("d0102: land", now.Add(-90*time.Minute))
	// today's c0111 lands after the compaction, changing k.go; d0114 fixes it
	f.moveToDone("c0111")
	f.write(f.main, itemDir("c0111", true)+"/harvest.md", "- review-001 F1 (erred zz-demo): one-off: renamed before it landed\n", 0o644)
	f.write(f.main, "z-nile/k.go", "package k\n\n// new\n", 0o644)
	f.landC0111 = f.commitPushAt("c0111: land", now.Add(-88*time.Minute))
	f.moveToDone("d0114")
	f.write(f.main, "z-nile/k.go", "package k\n\n// fixed\n", 0o644)
	f.commitPushAt("d0114: land", now.Add(-87*time.Minute))
	f.moveToDone("d0105")
	f.moveToDone("d0106")
	f.moveToDone("d0119")
	f.commitPushAt("d0105, d0106 and d0119: land", now.Add(-85*time.Minute))

	// R0103: a layer changes b.go, d.go and low.go; its first final review, of that commit, asks for changes (a high, two
	// medium and a low finding); a fix commit then adds e.go, and trace.md names the fix when the round is added; the second
	// round approves; it lands by a merge
	f.base = f.must(f.main, "git", "rev-parse", "HEAD")
	f.must(f.main, "git", "checkout", "-q", "-b", "layer")
	for _, n := range []string{"b", "d", "low"} {
		f.write(f.main, "z-nile/"+n+".go", "package "+n+"\n\n// changed\n", 0o644)
	}
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(now.Add(-80*time.Minute)), "git", "commit", "-q", "-m", "c0104: the change")
	f.head = f.must(f.main, "git", "rev-parse", "HEAD")
	f.write(f.main, "z-nile/e.go", "package e\n", 0o644)
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(now.Add(-77*time.Minute)), "git", "commit", "-q", "-m", "c0104: the fix")
	f.fix = f.must(f.main, "git", "rev-parse", "HEAD")
	f.seedItem("R0103", false, "issues: [c0104]", map[string]string{
		"trace.md": "# trace\nCommit: " + f.fix + "\n",
		"final-review-001.md": "# final review 001\nInputs: HEAD " + f.head[:12] + " (fix " + f.fix[:9] + ", base " + f.base[:9] + "); `git diff origin/main...HEAD`\n\n" +
			"### F1 [high] b is wrong\nWhere: `z-nile/not-in-diff.go:2`; `z-nile/b.go:1`\n\n" +
			"### F2 [low] a nit in low\nWhere: `z-nile/low.go:3`\n\n" +
			"### F3 [medium] d drops a case\nWhere: z-nile/d.go:4, z-nile/gone.go:9\n\n" +
			"### F4 [medium] e is missing\nWhere: `z-nile/e.go:1`\n\nVerdict: changes\n",
	})
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(now.Add(-75*time.Minute)), "git", "commit", "-q", "-m", "R0103: final review 001")
	f.write(f.main, itemDir("R0103", false)+"/final-review-002.md", "# final review 002\n\nVerdict: approve\n", 0o644)
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(now.Add(-70*time.Minute)), "git", "commit", "-q", "-m", "R0103: final review 002")
	f.moveToDone("R0103")
	f.mustEnv(f.main, gitDate(now.Add(-65*time.Minute)), "git", "commit", "-q", "-m", "R0103: done")
	f.must(f.main, "git", "checkout", "-q", "main")
	f.mustEnv(f.main, gitDate(now.Add(-60*time.Minute)), "git", "merge", "-q", "--no-ff", "-m", "R0103: bind c0104", "layer")
	f.must(f.main, "git", "push", "-q", "origin", "HEAD:main")

	// R0121: its round 1 reviewed a commit of a branch since deleted (no ref holds it); R0123's round 1 names first a commit this
	// repository does not hold, then one it holds
	f.base0121 = f.must(f.main, "git", "rev-parse", "HEAD")
	f.must(f.main, "git", "checkout", "-q", "-b", "gone")
	f.write(f.main, "z-nile/g.go", "package g\n", 0o644)
	f.must(f.main, "git", "add", "-A")
	f.mustEnv(f.main, gitDate(now.Add(-58*time.Minute)), "git", "commit", "-q", "-m", "c0122: the change")
	f.gone = f.must(f.main, "git", "rev-parse", "HEAD")
	f.must(f.main, "git", "checkout", "-q", "main")
	f.must(f.main, "git", "branch", "-q", "-D", "gone")
	f.seedItem("R0121", false, "issues: [c0122]", map[string]string{
		"final-review-001.md": "# final review 001\nInputs: HEAD " + f.gone + "\n\n### F1 [high] g breaks\nWhere: `z-nile/g.go:1`\n\nVerdict: changes\n",
		"final-review-002.md": "# final review 002\n\nVerdict: approve\n",
	})
	f.seedItem("R0123", false, "issues: [c0124]", map[string]string{
		"final-review-001.md": "# final review 001\nInputs: HEAD 0123abc45678 (origin/main " + f.base0121[:9] + ")\n\n### F1 [high] h breaks\nWhere: `z-nile/a.go:1`\n\nVerdict: changes\n",
		"final-review-002.md": "# final review 002\n\nVerdict: approve\n",
	})
	f.commitPushAt("R0121 and R0123: final reviews", now.Add(-57*time.Minute))
	f.moveToDone("R0121")
	f.moveToDone("R0123")
	f.land0121 = f.commitPushAt("R0121 and R0123: done", now.Add(-56*time.Minute))
	// R0127 and today's R0108, renamed in the backlog, are reviewed after the compaction: each a ready case of its own rounds
	for _, id := range []string{"R0127", "R0108"} {
		f.write(f.main, itemDir(id, false)+"/final-review-001.md", "# final review 001\nInputs: HEAD "+f.gone+"\n\n### F1 [high] g breaks\nWhere: `z-nile/g.go:1`\n\nVerdict: changes\n", 0o644)
		f.write(f.main, itemDir(id, false)+"/final-review-002.md", "# final review 002\n\nVerdict: approve\n", 0o644)
	}
	f.commitPushAt("R0127 and R0108: final reviews", now.Add(-54*time.Minute))
	f.moveToDone("R0127")
	f.moveToDone("R0108")
	f.commitPushAt("R0127 and R0108: done", now.Add(-53*time.Minute))

	// f0120: its design merged three hours ago; the owner changed guess G2 an hour ago
	f.seedItem("f0120", false, "", map[string]string{"guesses.md": "# guesses\n- G1 (design, 2026-12-01): first Chose: a Why: b\n- G2 (design, 2026-12-01): which folder Chose: c Why: d\n"})
	f.prep = f.commitPushAt("tracker: prep f0120 Demo f0120 (#7)", now.Add(-3*time.Hour+time.Minute))
	// W1 ruled G1 three days ago, before the prep (not ready, but in the 7d window); W2 ruled G2 an hour ago
	f.write(f.main, itemDir("f0120", false)+"/rework.md", reworkText([3]string{isoUTC(now.Add(-3 * 24 * time.Hour)), "G1", "no, first"},
		[3]string{isoUTC(now.Add(-time.Hour)), "G2", "no, the guess is wrong"}), 0o644)
	f.commitPushAt("tracker: rework f0120 design W1", now.Add(-55*time.Minute))
	// the ruling sent f0120 back to design: its next prep, after the ruling, holds the corrected guess
	f.write(f.main, itemDir("f0120", false)+"/guesses.md", "# guesses\n- G1 (design, 2026-12-01): first Chose: a Why: b\n- G2 (design, 2026-12-15): which directory Chose: e Why: f\n", 0o644)
	f.commitPushAt("tracker: prep f0120 Demo f0120 (#8)", now.Add(-30*time.Minute))
	return f
}

// evalCase is the text under the report's "### <id> (" heading, up to the next "### ".
func evalCase(report, id string) string {
	sec := section(report, "Eval cases")
	i := strings.Index(sec, "### "+id+" (")
	if i < 0 {
		return ""
	}
	rest := sec[i+4:]
	if j := strings.Index(rest, "\n### "); j >= 0 {
		rest = rest[:j+1]
	}
	return rest
}

func wantAll(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	if text == "" {
		t.Fatalf("no %s in the report", what)
	}
	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, text)
		}
	}
}

var caseHeadRe = regexp.MustCompile(`(?m)^### (\S+) \(`)

func TestF0533EvalCaseFromDefect(t *testing.T) {
	f := newEvalFixture(t)
	before := f.treeOutsideCache()
	report := f.mustDream(nil)
	c := evalCase(report, "d0102-demo-d0102")
	dir := "z-nile/evals/zz-review/cases/d0102-demo-d0102/"
	wantAll(t, "the defect's case", c,
		"#### `"+dir+"input.md`", "#### `"+dir+"gold.md`", "#### `"+dir+"notes.md`",
		"    id: d0102-demo-d0102\n", "    title: Demo d0102 (missed in c0101)\n", "    kind: catch\n", "    mode: final\n",
		"    commit: "+f.landC0101+"\n", "    capture: c0101\n", "    verdict: changes\n", "    expect: [\"a.go\"]\n",
		"Review the finished change of c0101 in final mode", "Expected verdict: changes", "Must catch: ", "d0102")
	for _, never := range []string{"c.go", "w.txt", "check.sh"} {
		if strings.Contains(c, "expect: [") && strings.Contains(c[strings.Index(c, "expect: ["):], never+"\"") {
			t.Errorf("expect names %s, which the defect's document does not name or only one landing changed:\n%s", never, c)
		}
	}
	for _, m := range caseHeadRe.FindAllStringSubmatch(section(report, "Eval cases"), -1) {
		if !regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`).MatchString(m[1]) {
			t.Errorf("case id %q does not match f0529's ^[a-z0-9][a-z0-9-]*$", m[1])
		}
	}
	if f.treeOutsideCache() != before {
		t.Error("zn dream changed a tracked file")
	}
	if _, err := os.Stat(filepath.Join(f.main, "z-nile", "evals")); err == nil {
		t.Error("zn dream wrote under z-nile/evals/")
	}
}

func TestF0533EvalCaseFromVerdictChange(t *testing.T) {
	f := newEvalFixture(t)
	c := evalCase(f.mustDream(nil), "r0103-r1-demo-r0103")
	wantAll(t, "the verdict change's case", c,
		"z-nile/evals/zz-review/cases/r0103-r1-demo-r0103/input.md", "    kind: catch\n", "    mode: final\n",
		"    base: "+f.base+"\n", "    head: "+f.head+"\n", "    verdict: changes\n", "    expect: [\"b.go\", \"d.go\"]\n",
		"Must catch: ", "b is wrong", "d drops a case")
	for _, never := range []string{"not-in-diff.go", "low.go", "gone.go", "a nit in low", "e.go", f.fix, "Keep: "} {
		if strings.Contains(c, never) {
			t.Errorf("the case names %s (outside the replayed change, a low finding's, the fix trace.md names, or a keep line "+
				"for a head a ref holds):\n%s", never, c)
		}
	}
}

// The head is the commit round k's Inputs: line names first; a head no ref holds gets a keep line; a first commit the
// repository lacks, a line naming no commit and a raft a compaction renamed are not ready.
func TestF0533EvalCaseHeadFromTheRound(t *testing.T) {
	stripDreamLogRefs := func(s string) string {
		lines := strings.Split(s, "\n")
		out := make([]string, 0, len(lines))
		for _, line := range lines {
			if strings.HasSuffix(line, "\trefs/heads/dream-log") || strings.HasSuffix(line, "\trefs/remotes/origin/dream-log") {
				continue
			}
			out = append(out, line)
		}
		return strings.Join(out, "\n")
	}
	f := newEvalFixture(t)
	refsBefore := f.refs()
	sec := section(f.mustDream(nil), "Eval cases")
	c := evalCase("\n## Eval cases\n"+sec, "r0121-r1-demo-r0121")
	wantAll(t, "the case of a head no ref holds", c,
		"    head: "+f.gone+"\n", "    base: "+f.base0121+"\n", "    expect: [\"g.go\"]\n",
		"Keep: no ref holds "+f.gone+"; before filing the case run `git update-ref refs/z-nile/evals/r0121-r1-demo-r0121 "+f.gone+"`")
	for id, why := range map[string]string{
		"r0123-r1-demo-r0123": "not ready: 0123abc45678 is not in this repository",
		"r0117-r1-demo-r0117": "not ready: round 001 of R0117 names no commit",
		"r0109-r1-demo-r0108": "not ready: R0109's history is cut at ",
	} {
		e := evalCase("\n## Eval cases\n"+sec, id)
		if !strings.Contains(e, why) || strings.Contains(e, "kind: catch") {
			t.Errorf("%s is not %q:\n%s", id, why, sec)
		}
	}
	// renamed in the backlog and reviewed after the compaction: each a ready case of its own rounds, neither cut nor dropped
	for _, id := range []string{"r0127-r1-demo-r0126", "r0108-r1-demo-r0128"} {
		wantAll(t, "the case of a raft renamed in the backlog", evalCase("\n## Eval cases\n"+sec, id),
			"    head: "+f.gone+"\n", "    expect: [\"g.go\"]\n")
	}
	if stripDreamLogRefs(f.refs()) != stripDreamLogRefs(refsBefore) {
		t.Error("zn dream wrote a ref outside dream-log")
	}
}

// An id a compaction gave to an item still in the backlog lands at its own add after the compaction: a ready defect case
// with that commit, and a lesson candidate new by that date (the older item under the same id was done and is cut).
func TestF0533RenamedInTheBacklogLandsLater(t *testing.T) {
	f := newEvalFixture(t)
	report := f.mustDream(nil, "--since", "1d")
	wantAll(t, "the defect of an item renamed in the backlog", evalCase(report, "d0114-demo-d0114"),
		"    commit: "+f.landC0111+"\n", "    capture: c0111\n", "    expect: [\"k.go\"]\n")
	// a raft given R0108's freed id in the backlog and reviewed in the last hour: its rounds' add is its own, after the
	// compaction, never the former R0108's of four days ago
	wantAll(t, "the case of a raft that took a freed id in the backlog, under --since 1d", evalCase(report, "r0108-r1-demo-r0128"),
		"    kind: catch\n", "    head: "+f.gone+"\n")
	if lessons := section(report, "Lesson candidates"); !strings.Contains(lessons, "zz-demo/renamed-before-it-landed (2 items, new)") {
		t.Errorf("an item renamed in the backlog and landed inside the window is not new:\n%s", lessons)
	}
}

func TestF0533EvalCaseFromGuessChange(t *testing.T) {
	f := newEvalFixture(t)
	c := evalCase(f.mustDream(nil), "f0120-g2-demo-f0120")
	wantAll(t, "the guess change's case", c,
		"z-nile/evals/zz-review-design/cases/f0120-g2-demo-f0120/input.md", "    kind: catch\n", "    mode: design\n",
		"    commit: "+f.prep+"\n", "    capture: f0120\n", "    verdict: changes\n", "    expect: [\"G2\"]\n",
		"Review the design of f0120 in design mode", "Must catch: ", "which folder", "no, the guess is wrong")
	if strings.Contains(c, "which directory") {
		t.Errorf("the case quotes the guess as the prep after the ruling words it:\n%s", c)
	}
	// W1 was ruled before any prep commit of f0120: the prep after it holds the corrected design, so W1 is not ready
	w1 := evalCase(f.mustDream(nil), "f0120-g1-demo-f0120")
	if !strings.Contains(w1, "not ready: no prep commit of f0120 before the ruling") || strings.Contains(w1, "kind: catch") {
		t.Errorf("W1, ruled before any prep, is not reported as not ready:\n%s", w1)
	}
}

func TestF0533EvalCaseNotReady(t *testing.T) {
	f := newEvalFixture(t)
	sec := section(f.mustDream(nil), "Eval cases")
	// d0105 names no fixes:; d0106 fixes c0107, renamed by the compaction; d0119 fixes c0099, an id the compaction reused (its
	// oldest done add is the old c0099's landing, which must not be taken for it)
	for id, why := range map[string]string{"d0105": "not ready: ", "d0106": "history is cut", "d0119": "history is cut"} {
		i := strings.Index(sec, "### "+id)
		if i < 0 {
			t.Errorf("%s has no entry:\n%s", id, sec)
			continue
		}
		entry := sec[i:]
		if j := strings.Index(entry[4:], "\n### "); j >= 0 {
			entry = entry[:j+5]
		}
		if !strings.Contains(entry, "not ready: ") || !strings.Contains(entry, why) || strings.Contains(entry, "kind: catch") {
			t.Errorf("%s is not reported as not ready (%s):\n%s", id, why, entry)
		}
	}
	if strings.Contains(sec, "### c0101") || strings.Contains(sec, "### c0098") || strings.Contains(sec, "### c0099") || strings.Contains(sec, "### c0107") {
		t.Errorf("a chore that entered done/ became a case:\n%s", sec)
	}
}

func TestF0533EvalCasesKeepToTheWindow(t *testing.T) {
	f := newEvalFixture(t)
	week := section(f.mustDream(nil), "Eval cases")
	day := section(f.mustDream(nil, "--since", "1d"), "Eval cases")
	for _, old := range []string{"### d0116-demo-d0116 (", "### r0117-r1-demo-r0117 (", "### f0120-g1-demo-f0120 (", "### r0125-r1-demo-r0125 ("} {
		if !strings.Contains(week, old) {
			t.Errorf("a source of three days ago (%s) is not a case under the default 7d:\n%s", old, week)
		}
		if strings.Contains(day, old) {
			t.Errorf("a source of three days ago (%s) is a case under --since 1d (a round's later add, by a move, is not its add):\n%s", old, day)
		}
	}
	if !strings.Contains(day, "### d0102-demo-d0102 (") || !strings.Contains(day, "### r0103-r1-demo-r0103 (") {
		t.Errorf("the cases of the last hours are missing under --since 1d:\n%s", day)
	}
}
