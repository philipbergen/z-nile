package f0663accept

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/board"
	"znile/internal/cmd/work"
	"znile/internal/dispatch"
)

func f0663Root(t *testing.T) string {
	t.Helper()
	root := os.Getenv("F0663_ROOT")
	if root == "" {
		t.Fatal("F0663_ROOT is not set")
	}
	return root
}

func f0663Bin(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("F0663_ZN")
	if bin == "" {
		t.Fatal("F0663_ZN is not set")
	}
	return bin
}

func TestAC1ConstantsAndPredicate(t *testing.T) {
	t.Parallel()
	if dispatch.OutcomeAwaitingApproval != "awaiting-approval" {
		t.Fatalf("OutcomeAwaitingApproval = %q, want %q", dispatch.OutcomeAwaitingApproval, "awaiting-approval")
	}
	if dispatch.OutcomeAwaitingLand != "awaiting-land" {
		t.Fatalf("OutcomeAwaitingLand = %q, want %q", dispatch.OutcomeAwaitingLand, "awaiting-land")
	}
	for _, want := range []string{dispatch.OutcomeAwaitingApproval, dispatch.OutcomeAwaitingLand} {
		if !dispatch.IsAwaitingOutcome(want) {
			t.Errorf("IsAwaitingOutcome(%q) = false, want true", want)
		}
	}
	for _, bad := range []string{"", "ok", "failed", "tripwire", "running", "lost", "stopped", "quota", "cap", "awaiting"} {
		if dispatch.IsAwaitingOutcome(bad) {
			t.Errorf("IsAwaitingOutcome(%q) = true, want false", bad)
		}
	}
}

func TestAC1DetailFormatters(t *testing.T) {
	t.Parallel()
	gotApp := dispatch.AwaitingApprovalDetail("R0010", []string{"c0011 (no approval)", "c0012"})
	for _, want := range []string{"c0011", "c0012", "zn approve", "R0010", "zn done R0010"} {
		if !strings.Contains(gotApp, want) {
			t.Errorf("AwaitingApprovalDetail = %q, missing %q", gotApp, want)
		}
	}
	if strings.Contains(gotApp, "(no approval)") {
		t.Errorf("AwaitingApprovalDetail should normalize member IDs, got %q", gotApp)
	}
	gotLand := dispatch.AwaitingLandDetail("R0010", 42)
	for _, want := range []string{"PR #42", "zn done R0010", "zn dispatch R0010"} {
		if !strings.Contains(gotLand, want) {
			t.Errorf("AwaitingLandDetail(42) = %q, missing %q", gotLand, want)
		}
	}
	gotNoPR := dispatch.AwaitingLandDetail("R0010", 0)
	if strings.Contains(gotNoPR, "PR #") || !strings.Contains(gotNoPR, "zn done R0010") {
		t.Errorf("AwaitingLandDetail(0) = %q, want no PR number and ./zn done R0010", gotNoPR)
	}
}

func TestAC1StopFirstPriority(t *testing.T) {
	t.Parallel()
	base := func() dispatch.Facts {
		return dispatch.Facts{
			ID: "R0010", Kind: "raft", Where: "active", Status: "active",
			ReadyToFinish: true, Unapproved: []string{"c0010 (no approval)"},
		}
	}
	cases := []struct {
		name     string
		mutate   func(*dispatch.Facts)
		wantCode int
		wantOut  string
		wantWhy  string
	}{
		{"questions beat awaiting", func(f *dispatch.Facts) { f.Questions = true }, dispatch.ExitUser, "", "questions.md"},
		{"open human beats awaiting", func(f *dispatch.Facts) { f.OpenHuman = []string{"F1"} }, dispatch.ExitUser, "", "F1"},
		{"staged gate beats awaiting", func(f *dispatch.Facts) { f.StagedGate, f.StagedID = dispatch.GatePrep, "c0010" }, dispatch.ExitGate, "", "c0010"},
		{"tripwire beats awaiting", func(f *dispatch.Facts) { f.Last = &dispatch.LastStep{Step: "z-run", Outcome: dispatch.OutcomeTripwire} }, dispatch.ExitTripwire, "", "tripped the wire"},
		{"failure beats awaiting", func(f *dispatch.Facts) { f.Last = &dispatch.LastStep{Step: "z-run", Outcome: "failed"} }, dispatch.ExitFailure, "", "z-run ended failed"},
		{"uncovered beats awaiting", func(f *dispatch.Facts) {
			f.Last = &dispatch.LastStep{Step: "z-run", Outcome: dispatch.OutcomeOK}
			f.Uncovered = []string{"final-review-001 F1"}
		}, dispatch.ExitFailure, "", "unharvested findings"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := base()
			tc.mutate(&f)
			got := dispatch.Next(f)
			if got.Kind != dispatch.ActionKindStop || got.Code != tc.wantCode || got.Outcome != tc.wantOut || !strings.Contains(got.Why, tc.wantWhy) {
				t.Errorf("Next() = %+v, want stop code=%d outcome=%q why~%q", got, tc.wantCode, tc.wantOut, tc.wantWhy)
			}
		})
	}
}

func TestAC1NextRaftAwaitingStates(t *testing.T) {
	t.Parallel()
	t.Run("awaiting approval wins even with auto_merge run and draft or nil PR", func(t *testing.T) {
		t.Parallel()
		for _, pr := range []*dispatch.PR{nil, {Number: 7, State: "OPEN", Draft: true, Green: true, Mergeable: true, Head: "abc"}} {
			f := dispatch.Facts{
				ID: "R0010", Kind: "raft", Where: "active", Status: "active",
				AutoMerge: []string{dispatch.GateRun}, ReadyToFinish: true,
				Unapproved: []string{"c0010 (no approval)"}, PR: pr,
			}
			got := dispatch.Next(f)
			if got.Kind != dispatch.ActionKindStop || got.Code != dispatch.ExitGate || got.Outcome != dispatch.OutcomeAwaitingApproval {
				t.Errorf("pr=%+v: got %+v, want ExitGate awaiting-approval", pr, got)
			}
		}
	})
	t.Run("awaiting land when auto_merge omits run with PR or ReadyToFinish", func(t *testing.T) {
		t.Parallel()
		fPR := dispatch.Facts{
			ID: "R0010", Kind: "raft", Where: "active", Status: "active",
			PR: &dispatch.PR{Number: 9, State: "OPEN", Green: true, Mergeable: true, Head: "abc"},
		}
		got := dispatch.Next(fPR)
		if got.Kind != dispatch.ActionKindStop || got.Code != dispatch.ExitGate || got.Outcome != dispatch.OutcomeAwaitingLand {
			t.Errorf("open PR: got %+v, want ExitGate awaiting-land", got)
		}
		fNoPR := dispatch.Facts{
			ID: "R0010", Kind: "raft", Where: "active", Status: "active",
			ReadyToFinish: true,
		}
		got = dispatch.Next(fNoPR)
		if got.Kind != dispatch.ActionKindStop || got.Code != dispatch.ExitGate || got.Outcome != dispatch.OutcomeAwaitingLand {
			t.Errorf("ReadyToFinish without PR: got %+v, want ExitGate awaiting-land", got)
		}
	})
	t.Run("awaiting last outcome is non-error and re-evaluates fresh facts", func(t *testing.T) {
		t.Parallel()
		for _, prev := range []string{dispatch.OutcomeAwaitingApproval, dispatch.OutcomeAwaitingLand} {
			fDone := dispatch.Facts{
				ID: "R0010", Kind: "raft", Where: "done", Status: "done",
				Last: &dispatch.LastStep{Step: "z-run", Outcome: prev},
			}
			got := dispatch.Next(fDone)
			if got.Code != dispatch.ExitDone || got.Step != dispatch.StepFlush {
				t.Errorf("prev=%s done: got %+v, want ExitDone StepFlush", prev, got)
			}
			fAuto := dispatch.Facts{
				ID: "R0010", Kind: "raft", Where: "active", Status: "active",
				AutoMerge: []string{dispatch.GateRun},
				Last:      &dispatch.LastStep{Step: "z-run", Outcome: prev},
				PR:        &dispatch.PR{Number: 9, State: "OPEN", Draft: true, Green: true, Mergeable: true, Head: "abc"},
			}
			got = dispatch.Next(fAuto)
			if got.Kind != dispatch.ActionKindMerge || got.Gate != dispatch.GateRun {
				t.Errorf("prev=%s auto_merge run: got %+v, want merge GateRun", prev, got)
			}
		}
	})
}

func TestAC1RanCodeAcceptsAwaiting(t *testing.T) {
	t.Parallel()
	for _, out := range []string{dispatch.OutcomeOK, dispatch.OutcomeAwaitingApproval, dispatch.OutcomeAwaitingLand} {
		f := dispatch.Facts{
			ID: "R0010", Kind: "raft", Where: "active", Status: "active",
			AutoMerge: []string{dispatch.GateRun},
			Last:      &dispatch.LastStep{Step: "z-run", Outcome: out},
			PR:        &dispatch.PR{Number: 3, State: "OPEN", Draft: true, Green: true, Mergeable: true, Head: "abc"},
		}
		got := dispatch.Next(f)
		if got.Kind != dispatch.ActionKindMerge || got.Gate != dispatch.GateRun {
			t.Errorf("outcome=%s: got %+v, want merge GateRun", out, got)
		}
	}
	fFail := dispatch.Facts{
		ID: "R0010", Kind: "raft", Where: "active", Status: "active",
		AutoMerge: []string{dispatch.GateRun},
		Last:      &dispatch.LastStep{Step: "z-run", Outcome: "failed"},
		PR:        &dispatch.PR{Number: 3, State: "OPEN", Draft: true, Green: true, Mergeable: true, Head: "abc"},
	}
	if got := dispatch.Next(fFail); got.Code != dispatch.ExitFailure {
		t.Errorf("outcome=failed: got %+v, want ExitFailure", got)
	}
}

type f0663Rig struct {
	t      *testing.T
	dir    string
	origin string
	main   string
	other  string
	bin    string
	ghDir  string
	env    []string
}

func newF0663Rig(t *testing.T, models string, lands bool, reviewVerdict string, openHuman string, withTrace bool) *f0663Rig {
	t.Helper()
	dir := t.TempDir()
	origin := filepath.Join(dir, "origin.git")
	main := filepath.Join(dir, "main")
	other := filepath.Join(dir, "other")
	fakeBin := filepath.Join(main, ".cache", "bin")
	ghDir := filepath.Join(dir, "gh")
	tokenFile := filepath.Join(dir, "agent-token")
	if err := os.MkdirAll(ghDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokenFile, []byte("fake-agent-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=" + fakeBin + ":/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin",
		"HOME=" + dir,
		"GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.invalid",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + filepath.Join(dir, ".gitconfig"),
		"ZN_TEST_POOL=off",
		"ZN_LIVE=off",
		"ZN_TRAIN=off",
		"ZN_AGENT_TOKEN_FILE=" + tokenFile,
		"GH_TOKEN=fake-gh-token",
	}
	r := &f0663Rig{t: t, dir: dir, origin: origin, main: main, other: other, bin: f0663Bin(t), ghDir: ghDir, env: env}
	r.git(dir, "init", "-q", "--bare", "-b", "main", origin)
	r.git(dir, "clone", "-q", origin, main)
	if err := os.MkdirAll(fakeBin, 0o755); err != nil {
		t.Fatal(err)
	}
	r.git(dir, "clone", "-q", origin, other)
	r.git(main, "config", "user.name", "Tester")
	r.git(main, "config", "user.email", "tester@example.invalid")
	r.git(other, "config", "user.name", "Tester")
	r.git(other, "config", "user.email", "tester@example.invalid")
	r.git(main, "config", "--global", "url."+origin+".insteadOf", "https://github.com/someone/something.git")
	r.git(main, "remote", "set-url", "origin", "https://github.com/someone/something.git")

	write := func(rel, body string) {
		full := filepath.Join(main, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".trackers/next", "issue 100 clear-sky\nraft 100 clear-sky\n")
	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".models.toml", models)
	write("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n[gate]\nluau_specs = \"suspended\"\n")
	write(".trackers/z-nile/issues/active/c0012/c0012.md", "---\nid: c0012\ntype: feature\ntitle: Demo\nslug: demo\nraft: R0013\ndepends_on: []\nemergent: false\nrisk: normal\nsize: 40\ndesign: ready\nidea: challenged\nstatus: active-sunny-heron-crimson\n---\n\n# c0012: Demo\n\n## Problem\n- Need demo.\n\n## Solution\n- Build demo.\n\n## Design\n- Simple.\n\n## Acceptance criteria\n- AC1: works.\n\n## Test plan\n- demo\n")
	write(".trackers/z-nile/issues/active/c0012/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	write(".trackers/z-nile/issues/active/c0012/guesses.md", "# guesses\n")
	raftOpen := "none"
	if openHuman != "" {
		raftOpen = openHuman
	}
	write(".trackers/z-nile/rafts/active/R0013/R0013.md", "---\nid: R0013\ntype: feature\ntitle: Demo raft\nslug: demo-raft\nissues: [c0012]\ndesign: ready\nstatus: active-sunny-heron-crimson\n---\n\n# R0013: Demo raft\n\n## Order & dependencies\n1. c0012\n\n## Open to the human\n"+raftOpen+"\n")
	write(".trackers/z-nile/rafts/active/R0013/check.sh", "#!/usr/bin/env bash\nexit 0\n")
	write("z-nile/skills/z-code/SKILL.md", "---\nname: z-code\ndescription: code\n---\n")
	r.git(main, "add", "-A")
	msg := "tracker: ready R0013 Demo raft"
	if lands {
		msg += "\n\nLands: approved"
	}
	r.git(main, "commit", "-qm", msg)
	r.git(main, "push", "-q", "origin", "main")
	// Local zn wrapper + ignored prompt.md so dispatch z-run can resolve worktree/prompt inside the fixture.
	r.writeFile(filepath.Join(main, "zn"), "#!/bin/sh\nexec \""+r.bin+"\" \"$@\"\n", 0o755)
	r.writeFile(filepath.Join(main, ".gitignore"), "zn\n.cache/\n.worktree/\n.trackers/*/rafts/active/*/prompt.md\n", 0o644)
	r.writeFile(filepath.Join(main, ".trackers/z-nile/rafts/active/R0013/prompt.md"), "# Prompt for R0013\n", 0o644)
	r.git(main, "add", ".gitignore")
	r.git(main, "commit", "-qm", "fixture: gitignore")
	r.git(main, "push", "-q", "origin", "main")

	// Top layer branch with optional trace.md and final-review-001.md.
	r.git(other, "fetch", "-q", "origin")
	r.git(other, "checkout", "-q", "-B", "R0013/1/c0012", "origin/main")
	if withTrace {
		r.writeOther(".trackers/z-nile/rafts/active/R0013/trace.md", "# Trace\n")
	}
	if reviewVerdict != "" {
		findings := "- F1: none\n"
		if reviewVerdict != "approve" {
			findings = "### F1 [med] Needs fix\nFix it.\n"
		}
		r.writeOther(".trackers/z-nile/rafts/active/R0013/final-review-001.md", "# Final review 001\n\n## Findings\n\n"+findings+"\nVerdict: "+reviewVerdict+"\n")
	}
	r.git(other, "add", "-A")
	r.git(other, "commit", "-q", "--allow-empty", "-m", "R0013/1/c0012: final")
	r.git(other, "push", "-q", "origin", "R0013/1/c0012")
	head := r.git(other, "rev-parse", "HEAD")

	// Fake gh and fake claude matching modelstep's stream-json contract.
	r.writeFile(filepath.Join(ghDir, "view"), `{"number":7,"state":"OPEN","isDraft":true,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"SUCCESS"}],"headRefOid":"`+head+`"}`, 0o644)
	r.writeFile(filepath.Join(fakeBin, "gh"), "#!/bin/sh\ncase \"$1/$2\" in\n  pr/view) cat \""+ghDir+"/view\";;\n  auth/status) exit 0;;\n  api/*) echo '[]';;\n  *) exit 1;;\nesac\n", 0o755)
	r.writeFile(filepath.Join(fakeBin, "claude"), "#!/bin/sh\nif [ \"$1\" = models ]; then exit 0; fi\necho '{\"type\":\"assistant\",\"message\":{\"id\":\"m1\",\"usage\":{\"input_tokens\":10,\"output_tokens\":5},\"content\":[{\"type\":\"text\",\"text\":\"ok\"}]}}'\necho '{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false,\"modelUsage\":{\"m\":{\"inputTokens\":10,\"outputTokens\":5}}}'\nexit 0\n", 0o755)
	return r
}

func (r *f0663Rig) writeOther(rel, body string) {
	r.t.Helper()
	r.writeFile(filepath.Join(r.other, rel), body, 0o644)
}

func (r *f0663Rig) writeFile(path, body string, mode os.FileMode) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		r.t.Fatal(err)
	}
}

func (r *f0663Rig) git(dir string, args ...string) string {
	r.t.Helper()
	gitBin := os.Getenv("ZN_REAL_GIT")
	if gitBin == "" {
		gitBin = "git"
		for _, p := range filepath.SplitList(os.Getenv("PATH")) {
			if strings.HasSuffix(filepath.ToSlash(filepath.Clean(p)), "/z-nile/bin") {
				continue
			}
			cand := filepath.Join(p, "git")
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				gitBin = cand
				break
			}
		}
	}
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = dir
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *f0663Rig) zn(args ...string) (int, string, string) {
	r.t.Helper()
	cmd := exec.Command(r.bin, args...)
	cmd.Dir = r.main
	cmd.Env = r.env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			r.t.Fatalf("zn %v failed to run: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func (r *f0663Rig) readState(id string) map[string]any {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.main, ".cache", "dispatch", id, "state.json"))
	if err != nil {
		r.t.Fatalf("read state.json for %s: %v", id, err)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		r.t.Fatalf("parse state.json: %v\n%s", err, raw)
	}
	return st
}

func (r *f0663Rig) writeState(id string, st map[string]any) {
	r.t.Helper()
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		r.t.Fatal(err)
	}
	r.writeFile(filepath.Join(r.main, ".cache", "dispatch", id, "state.json"), string(raw)+"\n", 0o644)
}

const f0663ModelsNoRun = `[dispatch]
auto_merge = ["prep", "raft"]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[activities.idea]
max_tokens = 100000
all = "light"
[activities.idea-challenge]
max_tokens = 100000
all = "light"
[activities.design]
max_tokens = 100000
all = "heavy"
[activities.design-review]
max_tokens = 100000
all = "heavy"
[activities.raft]
max_tokens = 100000
all = "heavy"
[activities.raft-review]
max_tokens = 100000
all = "heavy"
[activities.code]
max_tokens = 100000
all = "heavy"
[activities.final-review]
max_tokens = 100000
all = "heavy"
[activities.approve]
max_tokens = 100000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`

const f0663ModelsWithRun = `[dispatch]
auto_merge = ["prep", "raft", "run"]
stall_seconds = 60
tool_seconds = 60
[clis.claude]
light = { model = "claude-light", effort = "medium" }
heavy = { model = "claude-heavy", effort = "high" }
[activities.idea]
max_tokens = 100000
all = "light"
[activities.idea-challenge]
max_tokens = 100000
all = "light"
[activities.design]
max_tokens = 100000
all = "heavy"
[activities.design-review]
max_tokens = 100000
all = "heavy"
[activities.raft]
max_tokens = 100000
all = "heavy"
[activities.raft-review]
max_tokens = 100000
all = "heavy"
[activities.code]
max_tokens = 100000
all = "heavy"
[activities.final-review]
max_tokens = 100000
all = "heavy"
[activities.approve]
max_tokens = 100000
all = "heavy"
[rounds]
idea = 1
design = { easy = 1, normal = 2, risky = 3 }
code = { easy = 1, normal = 2, risky = 3 }
`

func TestAC2DispatchAwaitingApprovalAndStatus(t *testing.T) {
	t.Parallel()
	r := newF0663Rig(t, f0663ModelsWithRun, true, "approve", "", true)
	r.writeState("R0013", map[string]any{
		"id":      "R0013",
		"dir":     filepath.Join(r.main, ".cache", "dispatch", "R0013"),
		"mode":    "chain",
		"step":    "z-run",
		"outcome": "ok",
		"history": []map[string]any{{"step": "z-run", "outcome": "ok", "cli": "claude", "runtime": "claude-cli", "model": "claude-test", "detail": "done", "tokens": 15}},
		"merged":  map[string]any{},
		"pending": map[string]any{},
		"pushed":  map[string]any{},
	})
	code, out, stderr := r.zn("dispatch", "R0013", "--cli", "claude")
	if code != dispatch.ExitGate {
		t.Fatalf("dispatch R0013 exit=%d, want %d\nout=%s\nerr=%s", code, dispatch.ExitGate, out, stderr)
	}
	st := r.readState("R0013")
	if st["outcome"] != dispatch.OutcomeAwaitingApproval {
		t.Fatalf("state outcome = %v, want %q\nout=%s", st["outcome"], dispatch.OutcomeAwaitingApproval, out)
	}
	hist, _ := st["history"].([]any)
	if len(hist) == 0 || hist[0].(map[string]any)["outcome"] != "ok" {
		t.Fatalf("history attempt outcome should stay ok, got %+v", hist)
	}
	sc, sout, serr := r.zn("dispatch", "status", "R0013")
	if sc != 0 || !strings.Contains(sout, "status: awaiting-approval") || !strings.Contains(sout, "zn approve") {
		t.Fatalf("dispatch status exit=%d out=%q err=%q", sc, sout, serr)
	}
}

func TestAC2DispatchAwaitingLandAndStatus(t *testing.T) {
	t.Parallel()
	r := newF0663Rig(t, f0663ModelsNoRun, false, "approve", "", true)
	r.writeState("R0013", map[string]any{
		"id":      "R0013",
		"dir":     filepath.Join(r.main, ".cache", "dispatch", "R0013"),
		"mode":    "chain",
		"step":    "z-run",
		"outcome": "ok",
		"history": []map[string]any{{"step": "z-run", "outcome": "ok", "cli": "claude", "runtime": "claude-cli", "model": "claude-test", "detail": "done", "tokens": 15}},
		"merged":  map[string]any{},
		"pending": map[string]any{},
		"pushed":  map[string]any{},
	})
	code, out, stderr := r.zn("dispatch", "R0013", "--cli", "claude")
	if code != dispatch.ExitGate {
		t.Fatalf("dispatch R0013 exit=%d, want %d\nout=%s\nerr=%s", code, dispatch.ExitGate, out, stderr)
	}
	st := r.readState("R0013")
	if st["outcome"] != dispatch.OutcomeAwaitingLand {
		t.Fatalf("state outcome = %v, want %q\nout=%s", st["outcome"], dispatch.OutcomeAwaitingLand, out)
	}
	sc, sout, serr := r.zn("dispatch", "status", "R0013")
	if sc != 0 || !strings.Contains(sout, "status: awaiting-land") || !strings.Contains(sout, "zn done R0013") {
		t.Fatalf("dispatch status exit=%d out=%q err=%q", sc, sout, serr)
	}
}

func TestAC2RealStopsNeverMasked(t *testing.T) {
	t.Parallel()
	t.Run("questions.md stays ExitUser", func(t *testing.T) {
		t.Parallel()
		r := newF0663Rig(t, f0663ModelsNoRun, false, "approve", "", true)
		r.writeState("R0013", map[string]any{
			"id": "R0013", "dir": filepath.Join(r.main, ".cache", "dispatch", "R0013"),
			"mode": "chain", "step": "z-run", "outcome": "ok",
			"history": map[string]any{}, "merged": map[string]any{}, "pending": map[string]any{}, "pushed": map[string]any{},
		})
		r.writeFile(filepath.Join(r.main, ".cache", "dispatch", "R0013", "questions.md"), "## Q1\nReal block.\n", 0o644)
		code, out, _ := r.zn("dispatch", "R0013", "--cli", "claude")
		if code != dispatch.ExitUser || r.readState("R0013")["outcome"] == dispatch.OutcomeAwaitingLand {
			t.Fatalf("exit=%d outcome=%v out=%s", code, r.readState("R0013")["outcome"], out)
		}
	})
	t.Run("unruled Open to the human on top layer stays ExitUser", func(t *testing.T) {
		t.Parallel()
		r := newF0663Rig(t, f0663ModelsNoRun, false, "approve", "- F1: open finding. Answer: refuted. Decision: rule.", true)
		r.writeState("R0013", map[string]any{
			"id": "R0013", "dir": filepath.Join(r.main, ".cache", "dispatch", "R0013"),
			"mode": "chain", "step": "z-run", "outcome": "ok",
			"history": map[string]any{}, "merged": map[string]any{}, "pending": map[string]any{}, "pushed": map[string]any{},
		})
		code, out, _ := r.zn("dispatch", "R0013", "--cli", "claude")
		if code != dispatch.ExitUser || r.readState("R0013")["outcome"] == dispatch.OutcomeAwaitingLand {
			t.Fatalf("exit=%d outcome=%v out=%s", code, r.readState("R0013")["outcome"], out)
		}
	})
	t.Run("changes required verdict is not awaiting", func(t *testing.T) {
		t.Parallel()
		r := newF0663Rig(t, f0663ModelsWithRun, true, "changes required", "", true)
		r.writeState("R0013", map[string]any{
			"id": "R0013", "dir": filepath.Join(r.main, ".cache", "dispatch", "R0013"),
			"mode": "chain", "step": "z-run", "outcome": "ok",
			"history": map[string]any{}, "merged": map[string]any{}, "pending": map[string]any{}, "pushed": map[string]any{},
		})
		_, _, _ = r.zn("dispatch", "R0013", "--cli", "claude")
		if out := r.readState("R0013")["outcome"]; out == dispatch.OutcomeAwaitingApproval || out == dispatch.OutcomeAwaitingLand {
			t.Fatalf("changes required must not become awaiting, got %v", out)
		}
	})
}

func TestAC2DoneClearsAwaitingAndFlushes(t *testing.T) {
	t.Parallel()
	r := newF0663Rig(t, f0663ModelsNoRun, false, "approve", "", true)
	r.writeState("R0013", map[string]any{
		"id": "R0013", "dir": filepath.Join(r.main, ".cache", "dispatch", "R0013"),
		"mode": "chain", "step": "z-run", "outcome": dispatch.OutcomeAwaitingLand,
		"detail":  "ready to land",
		"history": []map[string]any{{"step": "z-run", "outcome": "ok", "cli": "claude", "runtime": "claude-cli", "model": "claude-test", "detail": "done", "tokens": 15}},
		"merged":  map[string]any{}, "pending": map[string]any{}, "pushed": map[string]any{},
	})
	r.git(r.other, "checkout", "-q", "main")
	r.git(r.other, "pull", "-q", "--ff-only")
	r.writeOther(".trackers/z-nile/issues/done/.gitkeep", "")
	r.writeOther(".trackers/z-nile/rafts/done/.gitkeep", "")
	r.git(r.other, "mv", ".trackers/z-nile/issues/active/c0012", ".trackers/z-nile/issues/done/c0012")
	r.git(r.other, "mv", ".trackers/z-nile/rafts/active/R0013", ".trackers/z-nile/rafts/done/R0013")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-qm", "tracker: done R0013")
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	r.git(r.main, "pull", "-q", "--ff-only")
	code, out, stderr := r.zn("dispatch", "R0013", "--cli", "claude")
	if code != 0 {
		t.Fatalf("dispatch R0013 on done exit=%d out=%s err=%s", code, out, stderr)
	}
	if got := r.readState("R0013")["outcome"]; got != "ok" {
		t.Fatalf("outcome after done = %v, want %q", got, "ok")
	}
}

func TestAC2OneStepAndNormalStatusUnchanged(t *testing.T) {
	t.Parallel()
	r := newF0663Rig(t, f0663ModelsNoRun, true, "approve", "", true)
	r.writeState("R0013", map[string]any{
		"id": "R0013", "dir": filepath.Join(r.main, ".cache", "dispatch", "R0013"),
		"mode": "step", "step": "z-run", "outcome": "ok",
		"history": map[string]any{}, "merged": map[string]any{}, "pending": map[string]any{}, "pushed": map[string]any{},
	})
	sc, sout, serr := r.zn("dispatch", "status", "R0013")
	if sc != 0 || strings.Contains(sout, "status: awaiting-") {
		t.Fatalf("normal status should not print awaiting line: exit=%d out=%q err=%q", sc, sout, serr)
	}
	code, out, stderr := r.zn("dispatch", "z-run", "R0013", "--cli", "claude")
	if code != dispatch.ExitGate {
		t.Fatalf("one-step z-run exit=%d, want %d\nout=%s\nerr=%s", code, dispatch.ExitGate, out, stderr)
	}
	if got := r.readState("R0013")["outcome"]; got != dispatch.OutcomeAwaitingApproval {
		t.Fatalf("one-step z-run outcome = %v, want %q", got, dispatch.OutcomeAwaitingApproval)
	}
}

func TestAC3BoardReadDispatchAndWorkStatus(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(id, body string) {
		p := filepath.Join(dir, ".cache", "dispatch", id, "state.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("R0010", `{"step":"z-run","outcome":"awaiting-approval","model":"m"}`)
	write("R0011", `{"step":"z-run","outcome":"awaiting-land","model":"m"}`)
	write("R0012", `{"step":"z-run","outcome":"awaiting-land","model":"m"}`)
	if err := os.WriteFile(filepath.Join(dir, ".cache", "dispatch", "R0012", "questions.md"), []byte("## Q1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	write("R0013", `{"step":"z-run","outcome":"ok","model":"m"}`)

	runs := board.ReadDispatch(dir)
	if runs["R0010"] == nil || runs["R0010"].Outcome != "awaiting-approval" || runs["R0010"].Questions {
		t.Fatalf("R0010 = %+v", runs["R0010"])
	}
	if runs["R0012"] == nil || !runs["R0012"].Questions {
		t.Fatalf("R0012 should report Questions=true, got %+v", runs["R0012"])
	}

	rafts := []work.RaftFact{
		{ID: "R0010", Where: "active", Issues: []string{"c0010"}, Stacked: true, FinalReview: "approved", Trace: true, TraceOK: true, Unapproved: []string{"c0010 (no approval)"}, Layers: []work.LayerFact{{Position: 1, Issue: "c0010", Finished: true}}},
		{ID: "R0011", Where: "active", Layers: []work.LayerFact{{Position: 1, Issue: "c0011", Finished: true}}},
		{ID: "R0012", Where: "active", Layers: []work.LayerFact{{Position: 1, Issue: "c0012", Finished: true}}},
		{ID: "R0013", Where: "active", Layers: []work.LayerFact{{Position: 1, Issue: "c0013", Finished: true}}},
	}
	got := work.Status(work.ApplyDispatchOutcomes(rafts, runs))
	if len(got) != 4 {
		t.Fatalf("Status len = %d: %v", len(got), got)
	}
	if !strings.Contains(got[0], "waits for approval: c0010") || !strings.Contains(got[0], "dispatch: awaiting-approval") {
		t.Errorf("R0010 line = %q", got[0])
	}
	if !strings.Contains(got[1], "dispatch: awaiting-land") {
		t.Errorf("R0011 line = %q", got[1])
	}
	if strings.Contains(got[2], "awaiting-") {
		t.Errorf("R0012 with questions.md must not display awaiting: %q", got[2])
	}
	if strings.Contains(got[3], "awaiting-") || strings.Contains(got[3], "dispatch:") {
		t.Errorf("R0013 with outcome=ok must stay unchanged: %q", got[3])
	}
}

func TestAC3WorkStatusCLIEndToEnd(t *testing.T) {
	t.Parallel()
	r := newF0663Rig(t, f0663ModelsNoRun, false, "approve", "", true)
	r.writeState("R0013", map[string]any{
		"id": "R0013", "dir": filepath.Join(r.main, ".cache", "dispatch", "R0013"),
		"mode": "chain", "step": "z-run", "outcome": dispatch.OutcomeAwaitingLand,
	})
	code, out, stderr := r.zn("work", "status")
	if code != 0 || !strings.Contains(out, "R0013") || !strings.Contains(out, "dispatch: awaiting-land") {
		t.Fatalf("work status exit=%d out=%q err=%q", code, out, stderr)
	}
	r.writeFile(filepath.Join(r.main, ".cache", "dispatch", "R0013", "questions.md"), "## Q1\n", 0o644)
	code, out, stderr = r.zn("work", "status")
	if code != 0 || strings.Contains(out, "dispatch: awaiting-land") {
		t.Fatalf("work status with questions.md must omit awaiting: exit=%d out=%q err=%q", code, out, stderr)
	}
}

func TestAC4PromptGuidanceAndC0633Span(t *testing.T) {
	t.Parallel()
	p := dispatch.Prompt(dispatch.PromptInput{
		Step: "z-run", ID: "R0010", SkillPath: "z-nile/skills/z-code/SKILL.md",
		Worktree: "/w", StateDir: "/s", PromptPath: "/p/prompt.md",
	})
	for _, want := range []string{"do not write `questions.md`", "Ready to merge", "awaiting-approval", "awaiting-land"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q:\n%s", want, p)
		}
	}
	const from = "When a decision still needs the user"
	const to = "A review that leaves a refutation"
	i := strings.Index(p, from)
	j := strings.Index(p, to)
	if i < 0 || j <= i {
		t.Fatalf("c0633 anchors missing or out of order: from=%d to=%d", i, j)
	}
	span := p[i:j]
	if strings.Contains(span, "\n") {
		t.Errorf("c0633 span must stay single-line, got:\n%q", span)
	}
	for _, must := range []string{"/questions.md`", "2 to 3 concrete alternatives", "recommendation", ", and stop."} {
		if !strings.Contains(span, must) {
			t.Errorf("c0633 span missing %q:\n%s", must, span)
		}
	}
	for _, inSpan := range []string{"awaiting-approval", "awaiting-land"} {
		if !strings.Contains(span, inSpan) {
			t.Errorf("new f0663 sentence must live inside c0633 span, missing %q:\n%s", inSpan, span)
		}
	}
}

func TestAC4ZzExecuteSkillGuidance(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(f0663Root(t), "z-nile", "skills", "zz-execute", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "Under `./zn dispatch` (headless) the run ends at Phase 5's `Ready to merge` comment") &&
		!strings.Contains(text, "Under `zn dispatch` (headless) the run ends at Phase 5's `Ready to merge` comment") {
		t.Errorf("zz-execute/SKILL.md missing dispatch Phase 5 Ready to merge guidance")
	}
	for _, want := range []string{
		"done R0010` lands the stack once the harvest is confirmed.",
		"awaiting-approval",
		"awaiting-land",
		"dispatch status <id>",
		"work status",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("zz-execute/SKILL.md missing %q", want)
		}
	}
	p5 := strings.Index(text, "\n## Phase 5: Done\n")
	p6 := strings.Index(text, "\n## Phase 6: Merge and clean up\n")
	stop := strings.Index(text, "\n## Stop conditions")
	ar := strings.Index(text, "\n## Anti-rationalization\n")
	rep := strings.Index(text, "\n## Final report format\n")
	ls := strings.Index(text, "\n## Lessons\n")
	if !(p5 > 0 && p6 > p5 && stop > p6 && ar > stop && rep > ar && ls > rep) {
		t.Fatalf("section order broken: p5=%d p6=%d stop=%d ar=%d rep=%d ls=%d", p5, p6, stop, ar, rep, ls)
	}
	for name, sec := range map[string]string{
		"Phase 5":         text[p5:p6],
		"Phase 6":         text[p6:stop],
		"Stop conditions": text[stop:ar],
	} {
		if !strings.Contains(sec, "awaiting-approval") || !strings.Contains(sec, "awaiting-land") {
			t.Errorf("%s section missing awaiting-approval / awaiting-land guidance", name)
		}
	}
}
