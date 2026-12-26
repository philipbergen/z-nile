package query_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/projects"
	"znile/internal/store"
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

	// Design and Test plan edits preserve the 3-section contract hash while changing BuildDesignReworkContract;
	// Problem, Solution, and Acceptance criteria edits change both.
	baseDoc := "---\nrisk: normal\n---\n\n## Problem\nP\n\n## Solution\nS\n\n## Design\nD1\n\n## Acceptance criteria\nAC\n\n## Test plan\nTP1\n"
	baseParts, err := query.BuildContract(baseDoc, "check \"AC1\" true\n", nil, "")
	if err != nil {
		t.Fatalf("BuildContract base: %v", err)
	}
	baseDesign, err := query.BuildDesignReworkContract(baseDoc, "check \"AC1\" true\n", nil, "")
	if err != nil {
		t.Fatalf("BuildDesignReworkContract base: %v", err)
	}
	baseH := query.HashContract(baseParts)
	baseDH := query.HashContract(baseDesign)
	if baseH == baseDH {
		t.Fatalf("expected 3-section hash to differ from 5-section design-rework hash (%s)", baseH)
	}
	proseEdited := "---\nrisk: normal\n---\n\n## Problem\nP\n\n## Solution\nS\n\n## Design\nD2\n\n## Acceptance criteria\nAC\n\n## Test plan\nTP2\n"
	p2, err := query.BuildContract(proseEdited, "check \"AC1\" true\n", nil, "")
	if err != nil {
		t.Fatalf("BuildContract proseEdited: %v", err)
	}
	d2, err := query.BuildDesignReworkContract(proseEdited, "check \"AC1\" true\n", nil, "")
	if err != nil {
		t.Fatalf("BuildDesignReworkContract proseEdited: %v", err)
	}
	if query.HashContract(p2) != baseH {
		t.Fatalf("Design/Test plan edit changed BuildContract hash: got %s want %s", query.HashContract(p2), baseH)
	}
	if query.HashContract(d2) == baseDH {
		t.Fatalf("Design/Test plan edit did not change BuildDesignReworkContract hash")
	}
	for name, edited := range map[string]string{
		"Problem":             strings.Replace(baseDoc, "\nP\n", "\nP2\n", 1),
		"Solution":            strings.Replace(baseDoc, "\nS\n", "\nS2\n", 1),
		"Acceptance criteria": strings.Replace(baseDoc, "\nAC\n", "\nAC2\n", 1),
	} {
		ep, err := query.BuildContract(edited, "check \"AC1\" true\n", nil, "")
		if err != nil {
			t.Fatalf("BuildContract %s: %v", name, err)
		}
		ed, err := query.BuildDesignReworkContract(edited, "check \"AC1\" true\n", nil, "")
		if err != nil {
			t.Fatalf("BuildDesignReworkContract %s: %v", name, err)
		}
		if query.HashContract(ep) == baseH {
			t.Fatalf("%s edit did not change BuildContract hash", name)
		}
		if query.HashContract(ed) == baseDH {
			t.Fatalf("%s edit did not change BuildDesignReworkContract hash", name)
		}
	}
	if !slices.Equal(query.ContractHeads(), []string{"Problem", "Solution", "Acceptance criteria"}) {
		t.Fatalf("ContractHeads = %v", query.ContractHeads())
	}
	if !slices.Equal(query.DisplayHeads(), []string{"Problem", "Solution", "Design", "Acceptance criteria", "Test plan"}) {
		t.Fatalf("DisplayHeads = %v", query.DisplayHeads())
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

func TestDesignReworkPartsOfAndCollectContracts(t *testing.T) {
	t.Parallel()
	doc := "---\nid: c0010\nrisk: normal\n---\n\n## Problem\nP\n\n## Solution\nS\n\n## Design\nD1\n\n## Acceptance criteria\nAC\n\n## Test plan\nTP1\n"
	checkSh := "check \"AC1\" true\n"
	spec := "--!strict\nreturn true\n"
	files := map[string]string{
		"c0010.md": doc,
		"check.sh": checkSh,
	}
	promoted := map[string]string{
		"ok.spec.luau":     spec,
		"watch.txt":        "z-nile/go/internal/trackerfmt/contract.go\n",
		"contract_test.go": "package foo_test\n",
		"design":           "should-be-ignored-not-reserved-error",
	}
	got, err := query.DesignReworkPartsOf("c0010", files, promoted)
	if err != nil {
		t.Fatalf("DesignReworkPartsOf: %v", err)
	}
	if _, ok := got["watch.txt"]; ok {
		t.Fatalf("DesignReworkPartsOf hashed promoted watch.txt: %v", got)
	}
	if _, ok := got["contract_test.go"]; ok {
		t.Fatalf("DesignReworkPartsOf hashed promoted *_test.go: %v", got)
	}
	if _, ok := got["ok.spec.luau"]; !ok {
		t.Fatalf("DesignReworkPartsOf missed promoted ok.spec.luau: %v", got)
	}
	want, err := query.BuildDesignReworkContract(doc, checkSh, map[string]string{"ok.spec.luau": spec}, "")
	if err != nil {
		t.Fatalf("BuildDesignReworkContract: %v", err)
	}
	if query.HashContract(got) != query.HashContract(want) {
		t.Fatalf("DesignReworkPartsOf hash mismatch: got %s want %s", query.HashContract(got), query.HashContract(want))
	}

	badGuesses := map[string]string{
		"c0010.md":   doc,
		"guesses.md": "bad header\n",
	}
	if _, err := query.DesignReworkPartsOf("c0010", badGuesses, nil); err == nil {
		t.Fatalf("DesignReworkPartsOf accepted invalid guesses.md")
	}

	dir := t.TempDir()
	physDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeFileQ(t, filepath.Join(physDir, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	itemDir := ".trackers/z-nile/issues/c0010"
	writeFileQ(t, filepath.Join(physDir, filepath.FromSlash(itemDir), "c0010.md"), doc)
	writeFileQ(t, filepath.Join(physDir, filepath.FromSlash(itemDir), "check.sh"), checkSh)
	writeFileQ(t, filepath.Join(physDir, "z-nile", "tests", "acceptance", "c0010", "ok.spec.luau"), spec)
	writeFileQ(t, filepath.Join(physDir, "z-nile", "tests", "acceptance", "c0010", "watch.txt"), "ignored\n")
	reg, err := projects.Load(physDir)
	if err != nil {
		t.Fatal(err)
	}
	item := store.Item{ID: "c0010", Kind: store.KindIssue, State: store.StateBacklog, Root: ".trackers/z-nile", Dir: itemDir, Doc: itemDir + "/c0010.md"}
	p3, p5, paths, err := query.CollectContracts(physDir, reg, item)
	if err != nil {
		t.Fatalf("CollectContracts: %v", err)
	}
	if query.HashContract(p5) != query.HashContract(want) {
		t.Fatalf("CollectContracts 5-section mismatch: got %s want %s", query.HashContract(p5), query.HashContract(want))
	}
	if query.HashContract(p3) == query.HashContract(p5) {
		t.Fatalf("CollectContracts expected 3-section and 5-section hashes to differ")
	}
	if !slices.Contains(paths, itemDir+"/check.sh") {
		t.Fatalf("CollectContracts missing check.sh path: %v", paths)
	}
	// Fail closed on invalid guesses.md.
	if err := os.WriteFile(filepath.Join(physDir, filepath.FromSlash(itemDir), "guesses.md"), []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := query.CollectContracts(physDir, reg, item); err == nil {
		t.Fatalf("CollectContracts accepted invalid guesses.md")
	}
}
