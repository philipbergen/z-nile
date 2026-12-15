package f0530_acceptance_test

// AC2: `./zn land` refuses a capture (a "tracker: new <ids>" commit) of an issue whose risk is not easy until its "## Steelman" holds a
// "Premise:" line with evidence or "none found", before the gate runs and before anything is pushed; every other land is untouched.

import (
	"path/filepath"
	"strings"
	"testing"
)

const premiseNeed = `a capture whose risk is not easy needs a "Premise:" line under "## Steelman"`

// capture seeds a stub of each doc on main (its id and risk, no Steelman) and captures the docs over them.
func capture(t *testing.T, subject string, docs ...docSpec) (string, int, bool) {
	t.Helper()
	stubs := make([]docSpec, 0, len(docs))
	for _, d := range docs {
		stubs = append(stubs, docSpec{id: d.id, risk: d.risk})
	}
	return captureOver(t, subject, stubs, docs)
}

// captureOver seeds stubs on main, then in a capture-x worktree rewrites them as docs, commits with subject and runs land with a gate
// that only says it ran. It returns land's output, its exit code, and whether main moved.
func captureOver(t *testing.T, subject string, stubs, docs []docSpec) (string, int, bool) {
	t.Helper()
	f := newFixture(t)
	for _, stub := range stubs {
		f.seedIssue(f.main, stub)
		raw := strings.Replace(stub.render(), "- The demo is missing.", "- (stub)", 1)
		f.write(f.main, ".trackers/z-nile/issues/"+stub.id+"/"+stub.id+".md", raw, 0o644)
	}
	f.must(f.main, "git", "add", "-A")
	f.must(f.main, "git", "commit", "-q", "-m", "tracker: stubs")
	f.must(f.main, "git", "push", "-q", "origin", "main")
	before := f.must(f.main, "git", "rev-parse", "origin/main")
	wt := filepath.Join(f.main, ".worktree", "capture-x")
	f.must(f.main, "git", "worktree", "add", "-q", "-b", "capture-x", wt, "origin/main")
	for _, d := range docs {
		f.write(wt, ".trackers/z-nile/issues/"+d.id+"/"+d.id+".md", d.render(), 0o644)
	}
	f.must(wt, "git", "add", "-A")
	f.must(wt, "git", "commit", "-q", "-m", subject)
	out, errOut, code := f.run(wt, []string{"PICKMAN_LAND_GATE=echo GATE-RAN"}, "zn", "land")
	f.must(f.main, "git", "fetch", "-q", "origin")
	after := f.must(f.main, "git", "rev-parse", "origin/main")
	return out + errOut, code, after != before
}

func refused(t *testing.T, name, out string, code int, moved bool, want string) {
	t.Helper()
	if code == 0 || moved || !strings.Contains(out, want) || strings.Contains(out, "GATE-RAN") {
		t.Errorf("%s: want a refusal %q before the gate with main unmoved; exit %d, moved %v:\n%s", name, want, code, moved, out)
	}
}

func landed(t *testing.T, name, out string, code int, moved bool) {
	t.Helper()
	if code != 0 || !moved || strings.Contains(out, premiseNeed) {
		t.Errorf("%s: want it landed; exit %d, moved %v:\n%s", name, code, moved, out)
	}
}

func TestAC2_CaptureWithoutPremiseIsRefusedBeforeTheGate(t *testing.T) {
	for _, risk := range []string{"normal", "risky", ""} {
		out, code, moved := capture(t, "tracker: new f0001 Demo", docSpec{id: "f0001", risk: risk})
		refused(t, "risk "+risk, out, code, moved, "f0001: "+premiseNeed)
	}
}

func TestAC2_PremiseNeedsEvidenceOrNoneFound(t *testing.T) {
	bad := map[string]string{
		"no evidence":     "Premise: the ask may assume the wrong file.",
		"empty":           "Premise:",
		"only in comment": "<!-- Premise: none found: checked. -->",
		"only in a fence": "```\nPremise: none found: checked.\n```",
		"as a bullet":     "- Premise: none found: checked.",
		"simpler only":    "Simpler: a flag would do.",
	}
	for name, body := range bad {
		out, code, moved := capture(t, "tracker: new f0001 Demo", docSpec{id: "f0001", risk: "normal", steelman: body})
		refused(t, name, out, code, moved, "f0001: "+premiseNeed)
	}
	good := map[string]string{
		"none found":   "Premise: none found: the ask names `z-nile/demo.txt` and it exists.",
		"None found":   "Premise: None found, the ask and the file agree.",
		"backticks":    "Premise: the ask assumes `z-nile/demo.txt` is read by the gate; it is not.",
		"double quote": "Premise: the ask says \"every project\" but only z-nile has the file.",
		"continued":    "Premise: the ask assumes the demo is new,\nbut `z-nile/demo.txt` already exists.",
	}
	for name, body := range good {
		out, code, moved := capture(t, "tracker: new f0001 Demo", docSpec{id: "f0001", risk: "normal", steelman: body})
		landed(t, name, out, code, moved)
	}
}

func TestAC2_EasyAgentFiledAndNonCapturesAreUntouched(t *testing.T) {
	out, code, moved := capture(t, "tracker: new f0001 Demo", docSpec{id: "f0001", risk: "easy"})
	landed(t, "easy capture", out, code, moved)
	out, code, moved = capture(t, "tracker: reword f0001", docSpec{id: "f0001", risk: "normal"})
	landed(t, "a land that is not a capture", out, code, moved)
	agent := docSpec{id: "f0001", risk: "normal", extra: "## Filed by (agent)\nSource: review:f0002/design-review-001 F1\n\n"}
	out, code, moved = captureOver(t, "tracker: new f0001 Demo", []docSpec{agent}, []docSpec{agent})
	landed(t, "agent-filed capture (c0260's marker, already on main)", out, code, moved)
}

func TestAC2_TheCaptureCannotExemptItself(t *testing.T) {
	agent := docSpec{id: "f0001", risk: "normal", extra: "## Filed by (agent)\nSource: review:f0002/design-review-001 F1\n\n"}
	out, code, moved := capture(t, "tracker: new f0001 Demo", agent)
	refused(t, "a marker the capture itself adds", out, code, moved, "f0001: "+premiseNeed)
	out, code, moved = captureOver(t, "tracker: new f0001 Demo", []docSpec{{id: "f0001", risk: "easy"}},
		[]docSpec{{id: "f0001", risk: "easy", extra: "## Filed by (agent)\nSource: x\n\n"}})
	landed(t, "an easy capture with a new marker still needs nothing", out, code, moved)
}

func TestAC2_EveryNamedIssueIsChecked(t *testing.T) {
	ok := docSpec{id: "f0001", risk: "normal", steelman: "Premise: none found: checked the ask."}
	missing := docSpec{id: "f0002", risk: "normal"}
	out, code, moved := capture(t, "tracker: new f0001, f0002 Demo pair", ok, missing)
	refused(t, "second named issue", out, code, moved, "f0002: "+premiseNeed)
	if strings.Contains(out, "f0001: "+premiseNeed) {
		t.Errorf("f0001 has its Premise and must not be named:\n%s", out)
	}
	twice := docSpec{id: "f0001", risk: "normal", steelman: "Premise: none found: one.", extra: "## Steelman\nPremise: none found: two.\n\n"}
	out, code, moved = capture(t, "tracker: new f0001 Demo", twice)
	refused(t, "two Steelman sections", out, code, moved, `f0001: the document has 2 "## Steelman" sections`)
}
