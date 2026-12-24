package c0570acc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AC2: ./zn guesses and ./zn approve surface acceptance adaptation summaries and the reviewer's audit confirmation,
// read origin-layer refs from main, and emit exact baseline output when no adaptation or audit line exists.
func TestC0570AC2_GuessesAndApproveSurfaceAdaptations(t *testing.T) {
	t.Run("no adaptation prints exact baseline output", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.finalize("# Review 001\n\nVerdict: approve\n")
		code, out, errOut := r.zn("guesses", fxIssue)
		if code != 0 {
			t.Fatalf("guesses failed: code=%d stdout=%s stderr=%s", code, out, errOut)
		}
		if got, want := strings.TrimSpace(out), fxIssue+": 0 guesses, not approved"; got != want {
			t.Fatalf("guesses baseline mismatch:\ngot:  %q\nwant: %q", got, want)
		}
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		code, out, errOut = r.zn("approve", fxIssue, "--check")
		if code != 0 {
			t.Fatalf("approve --check failed: code=%d stdout=%s stderr=%s", code, out, errOut)
		}
		trimmed := strings.TrimSpace(out)
		if !strings.HasPrefix(trimmed, fxIssue+" approved ") || strings.Contains(trimmed, "\n") {
			t.Fatalf("expected exact single-line approve --check baseline output, got:\n%q", out)
		}
	})

	t.Run("adaptation surfaced in guesses, approve --check, and approve --queue brief from main", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.writeGuess(fxSpecRel, "real git lookup under dispatch")
		r.finalize("# Review 001\n\nAcceptance audit: " + fxIssue + " pass — " + fxSpecRel + ": ZN_REAL_GIT lookup preserves AC1\n\nVerdict: approve\n")
		r.writeApproval()
		r.commit("tracker: approve " + fxIssue)
		r.git(r.main, "push", "-q", "origin", fxLayer)

		// ./zn guesses <issue>
		code, out, errOut := r.zn("guesses", fxIssue)
		if code != 0 {
			t.Fatalf("guesses %s failed: code=%d stdout=%s stderr=%s", fxIssue, code, out, errOut)
		}
		for _, want := range []string{fxSpecRel, "G1", "pass", "final-review-001.md"} {
			if !strings.Contains(out, want) {
				t.Fatalf("guesses %s output missing %q:\n%s", fxIssue, want, out)
			}
		}

		// ./zn guesses <raft>
		code, out, errOut = r.zn("guesses", fxRaft)
		if code != 0 {
			t.Fatalf("guesses %s failed: code=%d stdout=%s stderr=%s", fxRaft, code, out, errOut)
		}
		for _, want := range []string{fxSpecRel, "G1", "pass", "final-review-001.md"} {
			if !strings.Contains(out, want) {
				t.Fatalf("guesses %s output missing %q:\n%s", fxRaft, want, out)
			}
		}

		// ./zn approve <issue> --check
		code, out, errOut = r.zn("approve", fxIssue, "--check")
		if code != 0 {
			t.Fatalf("approve %s --check failed: code=%d stdout=%s stderr=%s", fxIssue, code, out, errOut)
		}
		for _, want := range []string{fxSpecRel, "G1", "pass", "final-review-001.md"} {
			if !strings.Contains(out, want) {
				t.Fatalf("approve --check output missing %q:\n%s", want, out)
			}
		}

		// Add G2 so ticket waits, push layer, then switch back to main to verify origin-layer reads from main (F4).
		r.write(fxIssueDir+"/guesses.md",
			"# guesses\n"+
				"- G1 (build, 2026-12-21): "+fxSpecRel+" sandbox quirk Chose: minimal fixture adaptation preserving AC1 Why: real git lookup\n"+
				"- G2 (build, 2026-12-21): second note Chose: keep strict assertion Why: clarity\n")
		r.commit(fxRaft + ": add G2 so ticket waits for queue brief")
		r.git(r.main, "push", "-q", "origin", fxLayer)
		r.git(r.main, "switch", "-q", "main")

		code, out, errOut = r.zn("approve", "--queue", fxRaft)
		if code != 0 {
			t.Fatalf("approve --queue %s from main failed: code=%d stdout=%s stderr=%s", fxRaft, code, out, errOut)
		}
		approveDir := filepath.Join(r.main, ".cache", "approve")
		entries, err := os.ReadDir(approveDir)
		if err != nil || len(entries) == 0 {
			t.Fatalf("expected approve run directory under %s: entries=%v err=%v", approveDir, entries, err)
		}
		briefPath := filepath.Join(approveDir, entries[len(entries)-1].Name(), "brief.md")
		briefBytes, err := os.ReadFile(briefPath)
		if err != nil {
			t.Fatalf("read brief.md: %v", err)
		}
		brief := string(briefBytes)
		for _, want := range []string{fxSpecRel, "G1", "pass", "final-review-001.md"} {
			if !strings.Contains(brief, want) {
				t.Fatalf("brief.md missing %q:\n%s", want, brief)
			}
		}
	})

	t.Run("missing guess and audit reported as MISSING in guesses", func(t *testing.T) {
		r := newFxRepo(t, true, fxSpecRel)
		r.startLayer()
		r.write(fxIssueDir+"/"+fxSpecRel, fxSpecEdit)
		r.finalize("# Review 001\n\nVerdict: approve\n")
		code, out, errOut := r.zn("guesses", fxIssue)
		if code != 0 {
			t.Fatalf("guesses failed: code=%d stdout=%s stderr=%s", code, out, errOut)
		}
		if !strings.Contains(out, fxSpecRel) || !strings.Contains(out, "MISSING") {
			t.Fatalf("expected MISSING guess/audit status for %s, got:\n%s", fxSpecRel, out)
		}
	})
}
