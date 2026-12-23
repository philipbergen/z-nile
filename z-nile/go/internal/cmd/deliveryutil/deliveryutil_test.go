package deliveryutil

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
	"znile/internal/store"
)

func TestReadyCheckReasonEasyGuessesVsDispatch(t *testing.T) {
	t.Parallel()
	doc := `---
id: c0001
type: chore
title: Demo
slug: demo
raft: R0001
depends_on: []
emergent: false
design: ready
risk: easy
created: 2026-01-01
status: prepared-alpha-beta-gamma
---

## Problem
p

## Solution
s

## Design
d

## Acceptance criteria
- AC1: ok

## Test plan
t
`
	chk := "check \"AC1: ok\" true\n"
	partsBefore, err := query.BuildContract(doc, chk, map[string]string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	partHashes := query.PartHashes(partsBefore)
	approvalText := "# approval\nwhen\twho\thash\tparts\n2026-01-01T00:00:00Z\tuser\t" + query.HashContract(partsBefore) + "\tdesign=" + partHashes["design"] + ";check.sh=" + partHashes["check.sh"] + ";risk=" + partHashes["risk"] + "\n"
	guessText := "# guesses\n- G1 (design, 2026-01-01): Open? Chose: Yes. Why: Simple.\n"

	mkRaft := func(requireApproval bool) ReadyRaft {
		return ReadyRaft{
			ID:     "R0001",
			Where:  "backlog",
			Status: "prepared",
			Dir:    ".trackers/z-nile/rafts/R0001",
			Design: "ready",
			Doc:    "---\nid: R0001\nissues: [c0001]\ndesign: ready\n---\n",
			Listed: []string{"c0001"},
			Files:  map[string]string{"check.sh": "check \"RC1: ok\" true\n"},
			Members: []ReadyMember{{
				ID:           "c0001",
				Design:       "ready",
				Doc:          doc,
				Files:        map[string]string{"c0001.md": doc, "check.sh": chk, "guesses.md": guessText, "approval.md": approvalText},
				Specs:        map[string]string{},
				Approval:     approvalText,
				HasApproval:  true,
				ApprovalFile: ".trackers/z-nile/issues/c0001/approval.md",
			}},
			Loaded:          true,
			RequireApproval: requireApproval,
		}
	}

	// Outside dispatch, easy member with only guesses changed after approval is accepted (done asks).
	if why, done := ReadyCheckReason(mkRaft(false)); !done || why != "" {
		t.Fatalf("expected easy member with guesses-only change to pass outside dispatch, got %q (done=%v)", why, done)
	}
	// Under dispatch (requireApproval=true), easy member MUST have approval holding on all parts including guesses.
	if why, done := ReadyCheckReason(mkRaft(true)); !done || why == "" {
		t.Fatalf("expected easy member with guesses change to be refused under dispatch")
	}
}

func TestCheckPathsLint(t *testing.T) {
	t.Parallel()
	probs := ZNFindProblems(`d=$(./zn find c0001)
cat "$ZN_ROOT/$d/c0001.md"
`)
	if len(probs) == 0 || !strings.Contains(probs[0], "zn-find-prefix") {
		t.Fatalf("expected zn-find-prefix problem, got %v", probs)
	}
	seq := SequestrationProblems(`cat "$HERE/notes.txt"`, "c0001")
	if len(seq) == 0 || !strings.Contains(seq[0], "branch-editable read") {
		t.Fatalf("expected branch-editable read problem, got %v", seq)
	}
	// Done items are exempt in LintCheckItem.
	out, err := LintCheckItem(t.TempDir(), CheckLintTarget{Dir: "x", ID: "c0001", Kind: store.KindIssue, State: store.StateDone}, nil)
	if err != nil || len(out) != 0 {
		t.Fatalf("expected done item exempt, got out=%v err=%v", out, err)
	}
}

func TestRefuseListMode(t *testing.T) {
	t.Parallel()
	if err := RefuseListMode([]string{"AC_LIST=1"}); err == nil {
		t.Fatal("expected refusal when AC_LIST=1")
	}
	if err := RefuseListMode([]string{"AC_LIST="}); err != nil {
		t.Fatalf("expected no refusal when AC_LIST empty, got %v", err)
	}
}

func TestCommandInEnvResolvesChildPATH(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "my-child-tool")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho from-child-path\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	ok, code := StreamCommand(context.Background(), tmp, []string{"PATH=" + tmp + ":/bin:/usr/bin"}, &out, &errBuf, "my-child-tool")
	if !ok || code != 0 || strings.TrimSpace(out.String()) != "from-child-path" {
		t.Fatalf("expected child PATH resolution to succeed, ok=%v code=%d out=%q err=%q", ok, code, out.String(), errBuf.String())
	}
}

func TestMutantsOwedAndCarries(t *testing.T) {
	t.Parallel()
	mText := "| rule | case | mutant | result |\n|---|---|---|---|\n| R1 | TestFoo | a.go:1 flip | killed |\n"
	rows := MutantsRows(mText)
	if len(rows) != 1 || rows[0].Result != "killed" {
		t.Fatalf("unexpected mutants parse: rows=%v", rows)
	}
	ok, hint := MutantsCarries("- Mutants: mutants.md\n")
	if !ok || hint != "" {
		t.Fatalf("expected MutantsCarries true, got ok=%v hint=%q", ok, hint)
	}
	ok2, hint2 := MutantsCarries("- `Mutants: mutants.md`\n")
	if ok2 || hint2 == "" {
		t.Fatalf("expected near-miss hint, got ok=%v hint=%q", ok2, hint2)
	}
}

func TestPreflightStepsOmitsGatequeue(t *testing.T) {
	t.Parallel()
	steps := PreflightSteps()
	if len(steps) != 7 {
		t.Fatalf("PreflightSteps len = %d, want 7 (c0545 deleted gatequeue.spec.luau): %v", len(steps), steps)
	}
	for _, s := range steps {
		if s.Name == "gatequeue" || strings.Contains(s.Path, "gatequeue") {
			t.Fatalf("PreflightSteps must omit deleted gatequeue step, got %+v", s)
		}
	}
}

// TestLightProtectsTheSuspensionSwitch pins that the light path treats the gate's suspension switch and its reader as
// protected files, as light.luau's PROTECTED.files did before c0524 retired it.
func TestLightProtectsTheSuspensionSwitch(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"z-nile/settings.toml", "z-nile/tests/lib/suspend.luau", "z-nile/check.sh"} {
		if !lightProtectedFile(path, nil) {
			t.Errorf("lightProtectedFile(%q) = false, want true", path)
		}
	}
	if lightProtectedFile("z-nile/README.md", nil) {
		t.Error("lightProtectedFile(z-nile/README.md) = true, want false")
	}
}

// The scripts that build the engine every ./zn call runs are protected too (R0319 final-review-001 F7).
func TestLightProtectsTheEngineBuild(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"z-nile/lib/gobuild.sh", "z-nile/lib/znbuild.sh", "z-nile/lib/goenv.sh"} {
		if !lightProtectedFile(path, nil) {
			t.Errorf("lightProtectedFile(%q) = false, want true", path)
		}
	}
}

func TestDoneGateArgs(t *testing.T) {
	t.Parallel()
	const fork, main, spec = "f0rk", "ma1n", "spec"
	for _, c := range []struct {
		name                       string
		mergedOnto, origin, fs, cs string
		want                       string
	}{
		{"on main, radius unmoved", main, main, "s1", "s1", "--affected"},
		{"on the fork itself", fork, fork, "s1", "s2", "--affected"},
		{"on main, radius moved", main, main, "s1", "s2", "--affected --base f0rk"},
		{"on main, a digest unknown", main, main, "", "s1", "--affected --base f0rk"},
		{"a train slot behind another, radius unmoved", spec, main, "s1", "s1", "--affected --base spec"},
		{"a train slot behind another, radius moved", spec, main, "s1", "s2", "--affected --base f0rk"},
		{"origin's main unread", spec, "", "s1", "s1", "--affected"},
	} {
		got := strings.Join(DoneGateArgs(fork, c.mergedOnto, c.origin, c.fs, c.cs)[1:], " ")
		if got != c.want {
			t.Errorf("%s: gate args %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRebaseUpstream(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		raftID       string
		finishParent string
		rows         []CommitRow
		want         string
	}{
		{
			name:         "start marker wins over issue prefix commits",
			raftID:       "R0010",
			finishParent: "fp0",
			rows: []CommitRow{
				{Subject: "c0010: wip 1", Parent: "p1"},
				{Subject: "tracker: start R0010 demo", Parent: "pStart"},
				{Subject: "c0010: wip 2", Parent: "p2"},
			},
			want: "pStart",
		},
		{
			name:         "start marker returns parent of first matching row",
			raftID:       "R0010",
			finishParent: "",
			rows: []CommitRow{
				{Subject: "tracker: start R0010 first", Parent: "pFirst"},
				{Subject: "tracker: start R0010 second", Parent: "pSecond"},
			},
			want: "pFirst",
		},
		{
			name:         "no start and empty finishParent ignores issue prefix",
			raftID:       "R0010",
			finishParent: "",
			rows: []CommitRow{
				{Subject: "wip 1", Parent: "p1"},
				{Subject: "c0010: wip 2", Parent: "p2"},
			},
			want: "",
		},
		{
			name:         "no start returns verified finishParent unchanged",
			raftID:       "R0010",
			finishParent: "pFinish",
			rows: []CommitRow{
				{Subject: "wip 1", Parent: "p1"},
				{Subject: "c0010: Demo title", Parent: "pFinish"},
			},
			want: "pFinish",
		},
		{
			name:         "empty rows with empty finishParent returns empty",
			raftID:       "R0010",
			finishParent: "",
			rows:         nil,
			want:         "",
		},
		{
			name:         "different raft start marker is ignored",
			raftID:       "R0010",
			finishParent: "",
			rows: []CommitRow{
				{Subject: "tracker: start R0099 other", Parent: "pOther"},
				{Subject: "c0010: wip", Parent: "pWip"},
			},
			want: "",
		},
	}
	for _, tc := range cases {
		if got := RebaseUpstream(tc.raftID, tc.finishParent, tc.rows); got != tc.want {
			t.Errorf("%s: RebaseUpstream(%q, %q, %v) = %q, want %q", tc.name, tc.raftID, tc.finishParent, tc.rows, got, tc.want)
		}
	}
}
