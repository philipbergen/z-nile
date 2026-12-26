package trackerindex

import (
	"testing"

	"znile/internal/trackerfmt"
)

func TestBuildIndexedItemOmitsMovedGuessesAndKeepsFullHash(t *testing.T) {
	t.Parallel()

	doc := "---\nid: f0010\ntype: feature\ntitle: Orig\nslug: orig\ndesign: ready\nrisk: normal\napproval: pre-code\n---\n\n## Problem\nP.\n\n## Solution\nS.\n\n## Design\nD.\n\n## Acceptance criteria\n- AC1: works.\n\n## Test plan\ncheck.sh\n"
	chk := "check \"AC1\" true\n"
	guessesFull := "# guesses\n" +
		"- G1 (design, 2026-12-21): Keep? Chose: A. Why: Here.\n" +
		"- G2 (design, 2026-12-21): Move? Chose: B. Why: There.\n" +
		"G2 moved to f0011\n"
	guessesUnmoved := "# guesses\n" +
		"- G1 (design, 2026-12-21): Keep? Chose: A. Why: Here.\n" +
		"- G2 (design, 2026-12-21): Move? Chose: B. Why: There.\n"

	it := buildIndexedItem(".trackers/z-nile", "z-nile", "issue", "backlog", "f0010", ".trackers/z-nile/issues/f0010",
		map[string]string{"f0010.md": doc, "check.sh": chk, "guesses.md": guessesFull},
		map[string]string{"f0010.md": "a", "check.sh": "b", "guesses.md": "c"},
		"", nil, nil, true)

	if it.GuessesCount != 1 || len(it.Guesses) != 1 || it.Guesses[0].ID != "G1" {
		t.Fatalf("expected only active G1 in Guesses/GuessesCount, got count=%d guesses=%+v", it.GuessesCount, it.Guesses)
	}
	partsFull, err := trackerfmt.BuildContract(doc, chk, nil, guessesFull)
	if err != nil {
		t.Fatal(err)
	}
	partsUnmoved, err := trackerfmt.BuildContract(doc, chk, nil, guessesUnmoved)
	if err != nil {
		t.Fatal(err)
	}
	wantHash := trackerfmt.HashContract(partsFull)
	unmovedHash := trackerfmt.HashContract(partsUnmoved)
	if it.ApprovalHash != wantHash || it.ApprovalHash == unmovedHash {
		t.Fatalf("ApprovalHash = %s, want full-file hash %s (distinct from unmoved %s)", it.ApprovalHash, wantHash, unmovedHash)
	}
}
