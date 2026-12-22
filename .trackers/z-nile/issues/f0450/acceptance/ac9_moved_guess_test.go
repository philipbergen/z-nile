package f0450_acceptance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestF0450AC9_MovedGuessWalkAndAudit(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	origDoc := issueDoc("f0010", "feature", "Orig", "", "normal", "pre-code", "- Orig.", "")
	targetDoc := issueDoc("f0011", "feature", "Target", "", "normal", "pre-code", "- Target.", "")
	f.write(".trackers/z-nile/issues/f0010/f0010.md", origDoc)
	f.writeExec(".trackers/z-nile/issues/f0010/check.sh", simpleACSh)
	f.write(".trackers/z-nile/issues/f0010/guesses.md", "# guesses\n- G1 (design, 2026-12-21): Kept choice? Chose: Keep A. Why: Needed here.\n- G2 (design, 2026-12-21): Moved choice? Chose: Move B. Why: Belongs on f0011.\nG2 moved to f0011\n")
	f.write(".trackers/z-nile/issues/f0011/f0011.md", targetDoc)
	f.writeExec(".trackers/z-nile/issues/f0011/check.sh", simpleACSh)
	f.commitAll("seed moved guess without matching guess on target")
	f.pushMain()

	// Audit must fail while f0011 lacks matching Open and Chose.
	if out, errOut, code := f.runZn(nil, "audit"); code == 0 || !strings.Contains(strings.ToLower(out+errOut), "moved") {
		t.Fatalf("expected audit to reject moved guess missing on target, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Add matching Open and Chose on target (different Why is allowed).
	f.write(".trackers/z-nile/issues/f0011/guesses.md", "# guesses\n- G1 (design, 2026-12-21): Moved choice? Chose: Move B. Why: Recorded after split.\n")
	f.commitAll("add matching moved guess on f0011")
	f.pushMain()

	if out, errOut, code := f.runZn(nil, "audit"); code != 0 {
		t.Fatalf("expected audit to accept moved guess matching on target, got code=%d out=%q err=%q", code, out, errOut)
	}

	// Original's approval walk brief must omit G2 and keep G1.
	out, errOut, code := f.runZn(nil, "approve", "--queue", "--walk", "f0010")
	if code != 0 {
		t.Fatalf("approve --queue --walk f0010 failed (%d): %s %s", code, out, errOut)
	}
	approveDir := filepath.Join(f.root, ".cache", "approve")
	entries, err := os.ReadDir(approveDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected approve run directory under %s, got entries=%v err=%v", approveDir, entries, err)
	}
	briefBytes, err := os.ReadFile(filepath.Join(approveDir, entries[0].Name(), "brief.md"))
	if err != nil {
		t.Fatalf("read brief.md: %v", err)
	}
	brief := string(briefBytes)
	if !strings.Contains(brief, "Kept choice?") {
		t.Fatalf("expected approval walk brief to keep unmoved G1, got:\n%s", brief)
	}
	if strings.Contains(brief, "Moved choice?") {
		t.Fatalf("expected approval walk brief to omit moved G2, got:\n%s", brief)
	}

	// Appending a new guess in a worktree must preserve the G2 moved to f0011 line verbatim.
	wt, wErr, wCode := f.runZn(nil, "worktree", "test-append")
	if wCode != 0 {
		t.Fatalf("worktree failed (%d): %s", wCode, wErr)
	}
	wt = strings.TrimSpace(wt)
	gOut, gErr, gCode := f.runZnIn(wt, nil, "guess", "f0010", "--step", "design", "--open", "Third?", "--chose", "C.", "--why", "Later.")
	if gCode != 0 {
		t.Fatalf("guess append failed (%d): %s %s", gCode, gOut, gErr)
	}
	updated, err := os.ReadFile(filepath.Join(wt, ".trackers/z-nile/issues/f0010/guesses.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "G2 moved to f0011") {
		t.Fatalf("expected AppendGuess to preserve moved line, got:\n%s", string(updated))
	}
}
