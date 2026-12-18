package query_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func TestParseGuessesRules(t *testing.T) {
	t.Parallel()
	valid := "# guesses\n- G1 (design, 2026-12-07): Open Q. Chose: Choice A. Why: Evidence.\n- G2 (build, 2026-12-08): Open 2. Chose: Choice B. Why: Reason 2.\n"
	gs, err := query.ParseGuesses(valid)
	if err != nil || len(gs) != 2 || gs[0].ID != "G1" || gs[0].Step != "design" || gs[1].ID != "G2" || gs[1].Step != "build" {
		t.Fatalf("ParseGuesses valid = (%v, %v)", gs, err)
	}
	if _, err := query.ParseGuesses("bad header\n"); err == nil || !strings.Contains(err.Error(), `the first line must be "# guesses"`) {
		t.Fatalf("bad header err = %v", err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G2 (design, 2026-12-07): o Chose: c Why: w\n"); err == nil || !strings.Contains(err.Error(), "expected G1") {
		t.Fatalf("gap err = %v", err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G01 (design, 2026-12-07): o Chose: c Why: w\n"); err == nil || !strings.Contains(err.Error(), "expected G1") {
		t.Fatalf("leading zero err = %v", err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G1 (review, 2026-12-07): o Chose: c Why: w\n"); err == nil || !strings.Contains(err.Error(), "unknown step") {
		t.Fatalf("bad step err = %v", err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G1 (design, 2026-12-7): o Chose: c Why: w\n"); err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Fatalf("bad date err = %v", err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G1 (design, 2026-12-07): o Chose: c Why: x Chose: y\n"); err == nil || !strings.Contains(err.Error(), "holds a mark") {
		t.Fatalf("mark in field err = %v", err)
	}
}

func TestOrderMembersAndContractHashing(t *testing.T) {
	t.Parallel()
	ord, err := query.OrderMembers("R0010", "1. c0020\n2. c0010\n", []query.OrderMember{
		{ID: "c0010", DependsOn: []string{"c0020"}},
		{ID: "c0020"},
	})
	if err != nil || !slices.Equal(ord, []string{"c0020", "c0010"}) {
		t.Fatalf("OrderMembers valid = (%v, %v)", ord, err)
	}
	if _, err := query.OrderMembers("R0010", "1. c0010\n2. c0010\n", []query.OrderMember{{ID: "c0010"}}); err == nil || !strings.Contains(err.Error(), "listed twice") {
		t.Fatalf("OrderMembers duplicate = %v", err)
	}
	if _, err := query.OrderMembers("R0010", "1. c9999\n", []query.OrderMember{{ID: "c0010"}}); err == nil || !strings.Contains(err.Error(), "not a member") {
		t.Fatalf("OrderMembers non-member = %v", err)
	}
	if _, err := query.OrderMembers("R0010", "1. c0010\n2. c0020\n", []query.OrderMember{
		{ID: "c0010", DependsOn: []string{"c0020"}},
		{ID: "c0020"},
	}); err == nil || !strings.Contains(err.Error(), "c0010 is listed before c0020") {
		t.Fatalf("OrderMembers dep order = %v", err)
	}
	// Fallback topo order when Order section names none
	ordFallback, err := query.OrderMembers("R0010", "(no ## Order & dependencies section)", []query.OrderMember{
		{ID: "c0030", DependsOn: []string{"c0020"}},
		{ID: "c0010"},
		{ID: "c0020"},
	})
	if err != nil || !slices.Equal(ordFallback, []string{"c0010", "c0020", "c0030"}) {
		t.Fatalf("OrderMembers fallback = (%v, %v)", ordFallback, err)
	}

	// Contract hashing & canonicalization
	if got := query.CanonCheckSh("# /issues/active/c0010\r\n# /rafts/done/R0010"); got != "# /issues/c0010\n# /rafts/R0010\n" {
		t.Fatalf("CanonCheckSh = %q", got)
	}
	if _, err := query.BuildContract("", "", map[string]string{"design": "x"}, ""); err == nil || !strings.Contains(err.Error(), "cannot be hashed") {
		t.Fatalf("BuildContract reserved spec name err = %v", err)
	}
	parts, err := query.BuildContract(
		"---\nrisk: risky\n---\n\n## Problem\nP\n\n## Solution\nS\n\n## Design\nD\n\n## Acceptance criteria\nAC\n\n## Test plan\nTP\n",
		"check \"AC1\" true\n",
		map[string]string{"sub/a.spec.luau": "--!strict\nreturn true\n"},
		"# guesses\n- G1 (design, 2026-12-07): O Chose: C Why: W\n",
	)
	if err != nil {
		t.Fatalf("BuildContract: %v", err)
	}
	if parts["risk"] != "risky" || parts["guesses"] == "" || parts["sub/a.spec.luau"] == "" {
		t.Fatalf("BuildContract parts = %v", parts)
	}
	h := query.HashContract(parts)
	ph := query.PartHashes(parts)
	row := query.ApprovalRow{When: "2026-12-07T00:00:00Z", Who: "tester", Hash: h, Parts: ph}
	if changed := query.ChangedParts(row, parts); len(changed) != 0 {
		t.Fatalf("ChangedParts unchanged = %v", changed)
	}
	parts["design"] += "changed\n"
	if changed := query.ChangedParts(row, parts); !slices.Equal(changed, []string{"design"}) {
		t.Fatalf("ChangedParts design = %v", changed)
	}
}

func TestGuessesCommand(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	physDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFileQ(t, filepath.Join(physDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0010", "c0010.md"),
		"---\nid: c0010\ntype: chore\ntitle: Good\nslug: good\nraft:\ndepends_on: []\nrisk: normal\n---\n\n## Problem\nP\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0010", "guesses.md"),
		"# guesses\n- G1 (design, 2026-12-07): Open? Chose: A. Why: B.\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Bad guesses\nslug: bad-guesses\nraft:\ndepends_on: []\n---\n")
	writeFileQ(t, filepath.Join(physDir, ".trackers", "z-nile", "issues", "c0020", "guesses.md"),
		"not a header\n")

	c, o, e, _ := execQueryQ(physDir, nil, "guesses", "c0010")
	if c != 0 || !strings.Contains(o, "c0010: 1 guesses, not approved") || !strings.Contains(o, "- G1 (design, 2026-12-07):") || e != "" {
		t.Fatalf("guesses c0010 = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(physDir, nil, "guesses", "c0010", "--check")
	if c != 0 || o != "" || e != "" {
		t.Fatalf("guesses --check valid = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(physDir, nil, "guesses", "c0020", "--check")
	if c != 1 || o != "" || !strings.Contains(e, ".trackers/z-nile/issues/c0020/guesses.md: the first line must be \"# guesses\"") {
		t.Fatalf("guesses --check bad = (%d, %q, %q)", c, o, e)
	}
	c, o, e, _ = execQueryQ(physDir, nil, "guesses", "c0020")
	if c != 0 || !strings.Contains(o, "c0020: 0 guesses, unreadable (the first line must be \"# guesses\")") {
		t.Fatalf("guesses unreadable = (%d, %q, %q)", c, o, e)
	}
	c, _, e, _ = execQueryQ(physDir, nil, "guesses", "--", "c0010")
	if c != 1 || strings.TrimSpace(e) != "usage: guesses <issue-id|R-id> [--check] (unknown option --)" {
		t.Fatalf("guesses -- = (%d, %q)", c, e)
	}
}
