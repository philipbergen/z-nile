package c0570acc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC1: ./zn done enforces acceptance adaptation rules (guess, unfenced Acceptance audit pass per file,
// negative audit blocks landing, check.sh/add/delete/Overrides refused, watch.txt exempted, unapproved and
// post-approval non-.spec.luau edits refused, and pre-code-approved -> finish -> review -> approve -> done lands).
func TestC0570AC1_DoneEnforcesAcceptanceAuditRules(t *testing.T) {
	t.Run("missing guess refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.commit("adapt fixture")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": preserves AC1\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, fxSpecRel) || !strings.Contains(strings.ToLower(errOut), "guess") {
			t.Fatalf("expected refusal naming %s and missing guess, got code=%d\nstdout=%s\nstderr=%s", fxSpecRel, code, out, errOut)
		}
	})

	t.Run("missing audit line refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup")
		r.commit("adapt fixture")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, fxSpecRel) || !strings.Contains(errOut, "Acceptance audit") {
			t.Fatalf("expected refusal naming %s and Acceptance audit, got code=%d\nstdout=%s\nstderr=%s", fxSpecRel, code, out, errOut)
		}
	})

	t.Run("fenced audit line ignored", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup")
		r.commit("adapt fixture")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\n```\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": preserves AC1\n```\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, "Acceptance audit") {
			t.Fatalf("expected fenced audit line to be ignored, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("negative audit blocks even with approve verdict", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup")
		r.commit("adapt fixture")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " fail — " + fxSpecRel + ": weakened assertion\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(strings.ToLower(errOut), "fail") {
			t.Fatalf("expected negative audit to block landing, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("audit naming wrong file refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup")
		r.commit("adapt fixture")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — acceptance/other_test.go: wrong file\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, fxSpecRel) {
			t.Fatalf("expected audit naming wrong file to refuse %s, got code=%d\nstdout=%s\nstderr=%s", fxSpecRel, code, out, errOut)
		}
	})

	t.Run("check.sh edit refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.writeExec(fxIssueDir+"/check.sh", "#!/usr/bin/env bash\n# edited\nexit 0\n")
		r.writeGuess("check.sh", "should never be allowed")
		r.commit("edit check.sh")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — check.sh: nope\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, "check.sh") {
			t.Fatalf("expected check.sh edit to be refused, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("added acceptance file refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/acceptance/extra_test.go", "package acc\n")
		r.writeGuess("acceptance/extra_test.go", "added file")
		r.commit("add extra spec")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — acceptance/extra_test.go: added\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, "acceptance/extra_test.go") {
			t.Fatalf("expected added acceptance file to be refused, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("deleted acceptance file refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		if err := os.Remove(filepath.Join(r.main, filepath.FromSlash(fxIssueDir+"/"+fxSpecRel))); err != nil {
			t.Fatal(err)
		}
		r.writeGuess(fxSpecRel, "deleted file")
		r.commit("delete spec")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": deleted\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, fxSpecRel) {
			t.Fatalf("expected deleted acceptance file to be refused, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("Overrides change alongside adaptation refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxIssue+".md", issueDoc("z-nile/tests/acceptance/c0001/foo.spec.luau"))
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup")
		r.commit("adapt with Overrides edit")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": preserves AC1\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, "Overrides") {
			t.Fatalf("expected Overrides change to be refused, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("unapproved adaptation with no approval.md refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup under dispatch")
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": ZN_REAL_GIT lookup preserves all AC invariants\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(strings.ToLower(errOut), "approv") {
			t.Fatalf("expected unapproved adaptation to be refused, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("post-approval edit to non-.spec.luau acceptance file refuses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup under dispatch")
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": preserves AC1\n\nVerdict: approve\n")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		// Edit the adapted *_test.go file again AFTER approval.md without re-approving, and re-finish.
		r.write(fxIssueDir+"/"+fxSpecRel, "package acc\n// second unapproved edit\n")
		r.commit("second edit after approval")
		code, out, errOut := r.zn("finish", fxIssue)
		if code != 0 {
			t.Fatalf("expected re-finish after second edit to succeed, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
		r.writeTrace(r.git(r.main, "rev-parse", "HEAD"))
		r.writeReview("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": preserves AC1\n\nVerdict: approve\n")
		r.commit(fxRaft + ": update trace")
		r.git(r.main, "push", "-q", "origin", fxLayer)
		code, out, errOut = r.zn("done", fxRaft)
		if code == 0 || !strings.Contains(errOut, fxSpecRel) || !strings.Contains(strings.ToLower(errOut), "approv") {
			t.Fatalf("expected post-approval edit to %s to be refused until re-approved, got code=%d\nstdout=%s\nstderr=%s", fxSpecRel, code, out, errOut)
		}
	})

	t.Run("valid recorded audited approved adaptation lands via real lifecycle", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		// Real pre-code approval on origin/main before startLayer().
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.git(r.main, "push", "-q", "origin", "main")

		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup under dispatch")
		r.write("work.txt", "updated\n")
		r.commit("adapt fixture and implement")

		// finish must succeed on a pre-code-approved layer despite the build guess (F1).
		code, out, errOut := r.zn("finish", fxIssue)
		if code != 0 {
			t.Fatalf("expected finish to succeed with build-guess adaptation drift, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
		finishSHA := r.git(r.main, "rev-parse", "HEAD")
		r.writeTrace(finishSHA)
		r.writeReview("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": ZN_REAL_GIT lookup preserves all AC invariants\n\nVerdict: approve\n")
		r.commit(fxRaft + ": final review and trace")
		r.git(r.main, "push", "-q", "origin", fxLayer)

		// done must still refuse before re-approval.
		code, out, errOut = r.zn("done", fxRaft)
		if code == 0 {
			t.Fatalf("expected done to refuse before re-approval, got code=0\nstdout=%s\nstderr=%s", out, errOut)
		}

		// After human re-approval is committed on top of the finished layer, done lands.
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.git(r.main, "push", "-q", "origin", fxLayer)
		code, out, errOut = r.zn("done", fxRaft)
		if code != 0 || !strings.Contains(out, "landed "+fxRaft) {
			t.Fatalf("expected valid adaptation to land after re-approval, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})

	t.Run("watch.txt addition alone is exempted", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/acceptance/watch.txt", "work.txt\n")
		r.finalize("# Review 001\n\nVerdict: approve\n")
		code, out, errOut := r.zn("done", fxRaft)
		if code != 0 || !strings.Contains(out, "landed "+fxRaft) {
			t.Fatalf("expected watch.txt addition alone to land, got code=%d\nstdout=%s\nstderr=%s", code, out, errOut)
		}
	})
}
