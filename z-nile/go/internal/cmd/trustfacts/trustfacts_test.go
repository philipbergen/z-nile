package trustfacts_test

import (
	"testing"

	"znile/internal/cmd/trustfacts"
	"znile/internal/fsx"
	"znile/internal/trackerfmt"
)

func TestCoveredWithMovedGuesses(t *testing.T) {
	t.Parallel()

	p1 := "# guesses\n- G1 (design, 2026-12-21): Q1? Chose: A. Why: W1.\n"
	p2 := p1 + "- G2 (design, 2026-12-21): Q2? Chose: B. Why: W2.\n"
	p2Moved := p2 + "G2 moved to f0500\n"
	p3 := p2Moved + "- G3 (build, 2026-12-22): Q3? Chose: C. Why: W3.\n"

	h1 := fsx.SHA256Bytes([]byte(trackerfmt.NormalizeContractText(p1)))
	h2 := fsx.SHA256Bytes([]byte(trackerfmt.NormalizeContractText(p2)))
	h2m := fsx.SHA256Bytes([]byte(trackerfmt.NormalizeContractText(p2Moved)))
	h3 := fsx.SHA256Bytes([]byte(trackerfmt.NormalizeContractText(p3)))

	for name, tc := range map[string]struct {
		hash string
		want int
	}{
		"empty":      {"", 0},
		"before_g2":  {h1, 1},
		"at_g2":      {h2, 2},
		"after_move": {h2m, 2},
		"after_g3":   {h3, 3},
		"unknown":    {"deadbeef", -1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := trustfacts.Covered(p3, tc.hash); got != tc.want {
				t.Fatalf("Covered(%s) = %d, want %d", name, got, tc.want)
			}
		})
	}
}
