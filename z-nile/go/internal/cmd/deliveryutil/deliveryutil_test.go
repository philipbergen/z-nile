package deliveryutil

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
	"znile/internal/projects"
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
		name               string
		mergedOnto, origin string
		want               string
	}{
		{"on main", main, main, "--affected"},
		{"on the fork itself", fork, fork, "--affected"},
		{"a train slot behind another", spec, main, "--affected --base spec"},
		{"origin's main unread", spec, "", "--affected"},
		{"mergedOnto empty", "", main, "--affected"},
	} {
		if got := strings.Join(DoneGateArgs(c.mergedOnto, c.origin)[1:], " "); got != c.want {
			t.Errorf("%s: gate args %q, want %q", c.name, got, c.want)
		}
	}
}

func TestLintCheckSnapshot(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"z-nile/tests/tooling/existing.spec.luau",
		"z-nile/tests/sub/one.spec.luau",
	}
	files := map[string]string{
		".trackers/z-nile/issues/c0010/c0010.md": "\n### Touched modules\n- `z-nile/tests/planned.spec.luau`\n",
		".trackers/z-nile/issues/c0010/check.sh": strings.Join([]string{
			"test -f tests/tooling/existing.spec.luau",
			"test -f tests/sub",
			"test -f tests/sub/*.spec.luau",
			"test -f tests/planned.spec.luau",
			"test -f tests/missing.spec.luau",
			"test -f z-nile/tests/tooling/existing.spec.luau",
		}, "\n"),
	}
	read := func(p string) (string, bool, error) {
		v, ok := files[p]
		return v, ok, nil
	}
	probs, err := LintCheckSnapshot(base, paths, read, CheckLintTarget{
		Dir:   ".trackers/z-nile/issues/c0010",
		ID:    "c0010",
		Kind:  store.KindIssue,
		State: store.StateBacklog,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(probs) != 2 {
		t.Fatalf("got %d problems %v, want 2 (missing + non-home-relative)", len(probs), probs)
	}
	if !strings.Contains(probs[0], "tests/missing.spec.luau") || !strings.Contains(probs[1], "z-nile/tests/tooling/existing.spec.luau") {
		t.Fatalf("unexpected problems: %v", probs)
	}

	// Done items are exempt.
	doneProbs, err := LintCheckSnapshot(base, paths, read, CheckLintTarget{
		Dir:   ".trackers/z-nile/issues/c0010",
		ID:    "c0010",
		Kind:  store.KindIssue,
		State: store.StateDone,
	}, nil)
	if err != nil || len(doneProbs) != 0 {
		t.Fatalf("expected done item exempt, got probs=%v err=%v", doneProbs, err)
	}

	// Raft skips done members and lints unfinished members.
	files[".trackers/z-nile/rafts/R0010/R0010.md"] = ""
	files[".trackers/z-nile/rafts/R0010/check.sh"] = "true\n"
	files[".trackers/z-nile/issues/c0011/c0011.md"] = ""
	files[".trackers/z-nile/issues/c0011/check.sh"] = "test -f tests/done-member-missing.spec.luau\n"
	raftProbs, err := LintCheckSnapshot(base, paths, read, CheckLintTarget{
		Dir:   ".trackers/z-nile/rafts/R0010",
		ID:    "R0010",
		Kind:  store.KindRaft,
		State: store.StateBacklog,
	}, []CheckLintTarget{
		{Dir: ".trackers/z-nile/issues/c0010", ID: "c0010", Kind: store.KindIssue, State: store.StateBacklog},
		{Dir: ".trackers/z-nile/issues/c0011", ID: "c0011", Kind: store.KindIssue, State: store.StateDone},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(raftProbs) != 2 || strings.Contains(strings.Join(raftProbs, "\n"), "done-member-missing") {
		t.Fatalf("unexpected raft problems: %v", raftProbs)
	}
}

func TestCheckDesignLintRaftMemberUnion(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	write := func(rel, body string) {
		full := filepath.Join(base, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nissues: [c0010]\nstatus: prepared-a-b-c\n---\n\n# R0010\n")
	write(".trackers/z-nile/rafts/R0010/check.sh", "#!/usr/bin/env bash\ntrue\n")
	// c0010 listed only in raft's issues: frontmatter
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft:\nstatus: prepared-a-b-c\n---\n\n# c0010\n")
	write(".trackers/z-nile/issues/c0010/check.sh", "test -f tests/missing-frontmatter-member.spec.luau\n")
	// c0011 linked only via tracker.Members (member's raft: R0010)
	write(".trackers/z-nile/issues/c0011/c0011.md", "---\nid: c0011\ntype: chore\ntitle: Two\nslug: two\nraft: R0010\nstatus: prepared-a-b-c\n---\n\n# c0011\n")
	write(".trackers/z-nile/issues/c0011/check.sh", "test -f tests/missing-backlink-member.spec.luau\n")
	// c0012 done member must be skipped
	write(".trackers/z-nile/issues/done/c0012/c0012.md", "---\nid: c0012\ntype: chore\ntitle: Three\nslug: three\nraft: R0010\nstatus: done-a-b-c\n---\n\n# c0012\n")
	write(".trackers/z-nile/issues/done/c0012/check.sh", "test -f tests/missing-done-member.spec.luau\n")

	probs, err := CheckDesignLint(context.Background(), base, nil, "R0010")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(probs, "\n")
	if !strings.Contains(joined, "missing-frontmatter-member.spec.luau") ||
		!strings.Contains(joined, "missing-backlink-member.spec.luau") ||
		strings.Contains(joined, "missing-done-member.spec.luau") {
		t.Fatalf("unexpected CheckDesignLint problems: %v", probs)
	}
}

func TestGitPushRecordsLayerTipAndGuards(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	peer := filepath.Join(tmp, "peer")
	env := gittest.Env(t, "ZN_LIVE=off")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)
	gittest.Run(t, repo, env, "config", "user.name", gittest.Name)
	gittest.Run(t, repo, env, "config", "user.email", gittest.Email)
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	// Layer branch tracking origin/<branch>: success records refs/zn/pushed/<branch>.
	const layer = "R0010/1/c0010"
	gittest.Run(t, repo, env, "checkout", "-q", "-b", layer)
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "one")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", layer)
	firstSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	genv := guardutil.Env{RepoRoot: repo, Environ: env}
	NotePushed(ctx, genv, layer, firstSHA)

	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "two")
	secondSHA := strings.TrimSpace(gittest.Run(t, repo, env, "rev-parse", "HEAD"))
	if err := GitPush(ctx, repo, env); err != nil {
		t.Fatalf("GitPush(layer): %v", err)
	}
	if got := PushedTip(ctx, genv, layer); got != secondSHA {
		t.Errorf("after GitPush success: refs/zn/pushed/%s = %q, want %q", layer, got, secondSHA)
	}

	// Rejected push leaves refs/zn/pushed/<layer> unchanged.
	gittest.Run(t, tmp, env, "clone", "-q", "-b", layer, origin, peer)
	gittest.Run(t, peer, env, "config", "user.name", gittest.Name)
	gittest.Run(t, peer, env, "config", "user.email", gittest.Email)
	if err := os.WriteFile(filepath.Join(peer, "peer.txt"), []byte("peer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, peer, env, "add", "-A")
	gittest.Run(t, peer, env, "commit", "-qm", "peer")
	gittest.Run(t, peer, env, "push", "-q", "origin", layer)

	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("three\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "three")
	if err := GitPush(ctx, repo, env); err == nil {
		t.Fatal("expected rejected GitPush to return error")
	}
	if got := PushedTip(ctx, genv, layer); got != secondSHA {
		t.Errorf("after rejected GitPush: refs/zn/pushed/%s = %q, want %q", layer, got, secondSHA)
	}

	// Non-layer branch does not write refs/zn/pushed.
	gittest.Run(t, repo, env, "checkout", "-q", "main")
	if err := os.WriteFile(filepath.Join(repo, "m.txt"), []byte("m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "main commit")
	if err := GitPush(ctx, repo, env); err != nil {
		t.Fatalf("GitPush(main): %v", err)
	}
	if got := PushedTip(ctx, genv, "main"); got != "" {
		t.Errorf("main should not write refs/zn/pushed/main, got %q", got)
	}

	// Layer branch whose upstream is not origin/<branch> does not write refs/zn/pushed/<branch>.
	const otherLayer = "R0020/1/c0020"
	gittest.Run(t, repo, env, "remote", "add", "other", origin)
	gittest.Run(t, repo, env, "checkout", "-q", "-b", otherLayer, "origin/main")
	if err := os.WriteFile(filepath.Join(repo, "o.txt"), []byte("o\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "other")
	gittest.Run(t, repo, env, "push", "-q", "-u", "other", otherLayer)
	if err := os.WriteFile(filepath.Join(repo, "o.txt"), []byte("o2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "other2")
	if err := GitPush(ctx, repo, env); err != nil {
		t.Fatalf("GitPush(other remote): %v", err)
	}
	if got := PushedTip(ctx, genv, otherLayer); got != "" {
		t.Errorf("upstream other/%s should not write refs/zn/pushed/%s, got %q", otherLayer, otherLayer, got)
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

func TestBacklogReworkAtIgnoresNonSpecPromotedFiles(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	env := gittest.Env(t, "ZN_LIVE=off")
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	gittest.Run(t, repo, env, "config", "user.name", gittest.Name)
	gittest.Run(t, repo, env, "config", "user.email", gittest.Email)

	doc := "---\nid: c0010\ntype: chore\ntitle: Demo\nslug: demo\nraft:\ndepends_on: []\nrisk: normal\ndesign: ready\nstatus: prepared-amber-otter-lynx\n---\n\n## Problem\nP\n\n## Solution\nS\n\n## Design\nD1\n\n## Acceptance criteria\n- AC1: ok\n\n## Test plan\nTP1\n"
	checkSh := "check \"AC1: ok\" true\n"
	spec := "--!strict\nreturn true\n"
	designParts, err := query.BuildDesignReworkContract(doc, checkSh, map[string]string{"ok.spec.luau": spec}, "")
	if err != nil {
		t.Fatal(err)
	}
	rwText, _, err := stateutil.AppendRework("", stateutil.NewReworkEntry{
		Stage:    "design",
		When:     "2026-12-25T00:00:00Z",
		Guess:    "none",
		Rejected: query.HashContract(designParts),
		Owner:    "tighten design",
	})
	if err != nil {
		t.Fatal(err)
	}

	write := func(rel, content string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", doc)
	write(".trackers/z-nile/issues/c0010/check.sh", checkSh)
	write(".trackers/z-nile/issues/c0010/rework.md", rwText)
	write("z-nile/tests/acceptance/c0010/ok.spec.luau", spec)
	write("z-nile/tests/acceptance/c0010/watch.txt", "z-nile/go/internal/trackerfmt/contract.go\n")
	write("z-nile/tests/acceptance/c0010/contract_test.go", "package c0010_test\n")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")

	reg, err := projects.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	st, err := BacklogReworkAt(context.Background(), guardutil.Env{RepoRoot: repo, Environ: env}, reg, "c0010", "HEAD", ".trackers/z-nile")
	if err != nil {
		t.Fatalf("BacklogReworkAt: %v", err)
	}
	if st == nil || !st.Open {
		t.Fatalf("expected no-op design rework with promoted watch.txt/*_test.go to stay Open, got %+v", st)
	}
}

func TestReviewNoteForDelegatesToSpendutil(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	env := append(os.Environ(),
		"GIT_AUTHOR_NAME="+gittest.Name,
		"GIT_AUTHOR_EMAIL="+gittest.Email,
		"GIT_COMMITTER_NAME="+gittest.Name,
		"GIT_COMMITTER_EMAIL="+gittest.Email,
	)
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/rafts/R0010/R0010.md", "---\nid: R0010\ntype: chore\ntitle: Sample\nslug: sample\nissues: [c0010]\nstatus: prepared-a-b-c\n---\n# R0010\n")
	write(".trackers/z-nile/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nstatus: prepared-a-b-c\n---\n# c0010\n")
	write(".trackers/z-nile/issues/c0010/spend.d/host-00000001.tsv",
		"when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n"+
			"2026-12-21 10:00\tprep\t12\t2\tprep\t500\tclaude-opus-4-6\t\t\t\t\twall,cpu,ai\n")
	write(".trackers/z-nile/rafts/R0030/R0030.md", "---\nid: R0030\ntype: chore\ntitle: Broken\nslug: broken\nissues: [c9999]\nstatus: prepared-a-b-c\n---\n# R0030\n")
	gittest.Run(t, repo, env, "init", "-q", "-b", "main")
	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed")

	reg, err := projects.Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	tr := store.NewTracker(repo, reg)
	r10, err := tr.Get("R0010")
	if err != nil {
		t.Fatal(err)
	}
	want := "(same-model: reviewed on claude-opus-4-6's model, which wrote the text)"
	if got := ReviewNoteFor(repo, tr, *r10, "prep", "claude-opus-4-6"); got != want {
		t.Fatalf("ReviewNoteFor(R0010, prep, match) = %q, want %q", got, want)
	}
	if got := ReviewNoteFor(repo, tr, *r10, "prep", "claude-sonnet-4-6"); got != "" {
		t.Fatalf("ReviewNoteFor(R0010, prep, nomatch) = %q, want empty", got)
	}
	badRepo := t.TempDir()
	badWrite := func(rel, content string) {
		t.Helper()
		p := filepath.Join(badRepo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	badWrite("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	badWrite(".trackers/z-nile/rafts/R0030/R0030.md", "---\nid: R0030\ntype: chore\ntitle: Broken\nslug: broken\nissues: [c0030]\nstatus: prepared-a-b-c\n---\n# R0030\n")
	badWrite(".trackers/z-nile/issues/c0030/c0030.md", "---\nid: c0030\nbroken frontmatter without closing fence\n")
	badReg, err := projects.Load(badRepo)
	if err != nil {
		t.Fatal(err)
	}
	badTr := store.NewTracker(badRepo, badReg)
	r30, err := badTr.Get("R0030")
	if err != nil {
		t.Fatal(err)
	}
	if got := ReviewNoteFor(badRepo, badTr, *r30, "prep", "claude-opus-4-6"); got != "" {
		t.Fatalf("ReviewNoteFor(R0030, prep, error) = %q, want empty", got)
	}
}

func TestIsModelIDMatchesGuardutil(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id   string
		want bool
	}{
		{"claude-opus-4-6", true},
		{"claude-opus-4-6[1m]", true},
		{"claude-opus-4-6[200k]", true},
		{"claude-opus-4-6-high[1m]", true},
		{"claude-opus-4-6[1.5m]", true},
		{"gpt-5.4[ctx_1m]", true},
		{"", false},
		{"[1m]", false},
		{"claude-opus-4-6[]", false},
		{"claude-opus-4-6[1m][2m]", false},
		{"claude-opus-4-6[1m]-high", false},
		{"claude-opus-4-6[[1m]]", false},
		{"claude-opus-4-6[1m", false},
		{"claude-opus-4-6[1 m]", false},
		{"claude-opus-4-6[1/m]", false},
		{"claude-opus-4-6[1m]]", false},
	}
	for _, tc := range cases {
		want := guardutil.IsModelID(tc.id)
		if want != tc.want {
			t.Errorf("guardutil.IsModelID(%q) = %v, want %v", tc.id, want, tc.want)
		}
		if got := IsModelID(tc.id); got != want {
			t.Errorf("deliveryutil.IsModelID(%q) = %v, want %v", tc.id, got, want)
		}
	}
}
