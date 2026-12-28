package dispatch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/plumbing"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/trackerstate"
)

func TestRecordSubstitutionGuessRefusesMainAndRestoresSnapshot(t *testing.T) {
	t.Parallel()
	mainDir := t.TempDir()
	spec := &guardutil.Spec{CLI: "grok", Model: "grok-4.7", Effort: "high", Substituted: true, SubstitutedFrom: "heavy", StandInAlias: "light"}
	d := &dispatcher{main: mainDir, root: mainDir, deps: Deps{Now: func() time.Time { return time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC) }}}
	r := &modelRun{dispatcher: d, id: "f0010", pick: pick{activity: "raft"}}
	if err := r.recordSubstitutionGuess(mainDir, "z-raft", "f0010", spec); err == nil || !strings.Contains(err.Error(), "main checkout") {
		t.Fatalf("expected refusal writing into main checkout, got %v", err)
	}

	// Stage snapshot/restore rolls back a primary substitution guess when an attempt fails or falls back.
	stageDir := t.TempDir()
	issueDir := filepath.Join(stageDir, ".trackers", "z-nile", "issues", "f0010")
	if err := os.MkdirAll(issueDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stageDir, "z-nile"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageDir, "z-nile", "projects.toml"), []byte("[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(issueDir, "f0010.md"), []byte("---\nid: f0010\ntype: feature\ntitle: Demo\nslug: demo\n---\n# f0010\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d.root = stageDir
	r.stageDir = stageDir
	snap := r.snapshotGuesses(stageDir, "f0010")
	if err := r.recordSubstitutionGuess(stageDir, "z-design", "f0010", spec); err != nil {
		t.Fatalf("recordSubstitutionGuess into stage failed: %v", err)
	}
	gPath := filepath.Join(issueDir, "guesses.md")
	if _, err := os.Stat(gPath); err != nil {
		t.Fatalf("expected guesses.md written in stage: %v", err)
	}
	r.restoreGuesses(snap)
	if _, err := os.Stat(gPath); !os.IsNotExist(err) {
		t.Fatalf("expected restoreGuesses to remove newly created guesses.md, got err=%v", err)
	}
}

func TestDispatchTributaryConsentGating(t *testing.T) {
	t.Parallel()
	tomlText := `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.grok]
xlight = { model = "grok-4.7" }
light = { model = "grok-4.7", effort = "high" }
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
all = "light"
[activities.raft]
max_tokens = 3000000
all = "light"
[activities.raft-review]
max_tokens = 3000000
all = "light"
[activities.code]
max_tokens = 12000000
all = "light"
[activities.final-review]
max_tokens = 3000000
all = "light"
[activities.approve]
max_tokens = 3000000
all = "light"
`
	r := newRig(t, map[string]string{
		".trackers/z-nile/tributaries.toml":                "[[tributary]]\nname = \"core\"\npurpose = \"core\"\n",
		".models.toml":                                     tomlText,
		guardutil.ConsentFile:                              "bad ledger\n",
		".trackers/z-nile/issues/f0010/f0010.md":           "---\nid: f0010\ntype: feature\ntitle: Need heavy\nslug: need-heavy\ntributary: core\nrisk: normal\ndesign: draft\nidea: challenged\nstatus: new-a-b-c\n---\n# f0010\n",
		".trackers/z-nile/issues/f0010/idea-review-001.md": "# Idea review 001\n\n## Findings\n\nnone\n\n## Verdict\n\napprove\n",
	})
	var out, errBuf bytes.Buffer
	d := &dispatcher{
		ctx:  context.Background(),
		env:  guardutil.Env{RepoRoot: r.main, Environ: []string{"ZN_LIVE=off", "PATH=/usr/bin:/bin"}, Stdout: &out, Stderr: &errBuf},
		main: r.main,
		root: r.main,
		deps: r.deps(),
	}
	if _, err := d.pickInTributary("core", ".trackers/z-nile", options{dryRun: true, cli: "grok", cliGiven: true}); err == nil || !strings.Contains(err.Error(), "model-consent.md") {
		t.Fatalf("expected malformed consent error from pickInTributary, got %v", err)
	}

	validConsent := "# model consent\nwhen\twho\tcli\tkind\tneeded\tstand-in\tanswer\n2026-12-27T09:00:00Z\tT\tgrok\twriting\theavy\tgrok-4.7-high\tyes\n"
	r.push(map[string]string{guardutil.ConsentFile: validConsent})
	r.git(r.main, "fetch", "-q", "origin", "main")
	out.Reset()
	errBuf.Reset()
	d2 := &dispatcher{
		ctx:  context.Background(),
		env:  guardutil.Env{RepoRoot: r.main, Environ: []string{"ZN_LIVE=off", "PATH=/usr/bin:/bin"}, Stdout: &out, Stderr: &errBuf},
		main: r.main,
		root: r.main,
		deps: r.deps(),
	}
	code, err := d2.pickInTributary("core", ".trackers/z-nile", options{dryRun: true, cli: "grok", cliGiven: true})
	if err != nil || code != 0 || !strings.Contains(out.String(), "f0010") {
		t.Fatalf("expected consented grok pickInTributary to pick f0010, got code=%d err=%v out=%q", code, err, out.String())
	}
}

func TestRaftStageSubstitutionGuessesAndBrokerLand(t *testing.T) {
	t.Parallel()
	const checkSh = "#!/usr/bin/env bash\nsource \"$(git -C \"$(dirname \"${BASH_SOURCE[0]}\")\" rev-parse --show-toplevel)/z-nile/lib/ac.sh\"\ncheck \"RC1: ok\" true\nfinish\n"
	r := newRig(t, map[string]string{
		"z-nile/templates/raft/check.sh":           checkSh,
		"z-nile/lib/ac.sh":                         "#!/usr/bin/env bash\n",
		".trackers/z-nile/rafts/R0010/R0010.md":    "---\nid: R0010\ntype: chore\ntitle: Demo\nslug: demo\nsingle: false\nissues: [c0010]\ntributary: core\ndesign: draft\ncreated: 2026-12-27\nstatus: preparing-a-b-c\ngrouped: []\n---\n\n# R0010\n\n## Theme\nDemo theme.\n\n## Order & dependencies\nc0010.\n",
		".trackers/z-nile/rafts/R0010/check.sh":    checkSh,
		".trackers/z-nile/issues/c0010/c0010.md":   "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndesign: ready\ncreated: 2026-12-27\nstatus: prepared-a-b-c\n---\n\n# c0010\n",
		".trackers/z-nile/issues/c0010/check.sh":   checkSh,
		".trackers/z-nile/issues/c0010/guesses.md": "# guesses\n- G1 (design, 2026-12-20): prior. Chose: a. Why: b.\n",
		".models.toml":                             strings.Replace(modelsText, `auto_merge = ["prep"]`, `auto_merge = ["prep", "raft"]`, 1),
	})
	realGit := gittest.RealGit(t)
	env := []string{
		"ZN_LIVE=off",
		"PATH=" + filepath.Dir(realGit) + ":/usr/bin:/bin",
		"GIT_AUTHOR_NAME=Tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=Tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
	}
	r.git(r.main, "fetch", "-q", "origin", "main")
	ctx := context.Background()
	meta, stageDir, err := plumbing.OpenStage(ctx, r.main, env, plumbing.KindRaft, "R0010")
	if err != nil {
		t.Fatalf("OpenStage: %v", err)
	}
	d := &dispatcher{
		ctx:  ctx,
		env:  guardutil.Env{RepoRoot: r.main, Environ: env, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}},
		main: r.main,
		root: r.main,
		deps: r.deps(),
	}
	d.deps.Now = func() time.Time { return time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC) }
	subSpec := &guardutil.Spec{CLI: "grok", Model: "grok-4.7", Effort: "high", Substituted: true, SubstitutedFrom: "heavy", StandInAlias: "light"}
	mr := &modelRun{dispatcher: d, id: "R0010", stageDir: stageDir, pick: pick{activity: "raft"}}

	// 1. Append writes onto refs/zn/stage/R0010 (not disk outside meta.ItemDir), and CAS rollback restores it.
	prevSHA, newSHA, err := mr.appendRaftStageSubGuesses(stageDir, "R0010", subSpec)
	if err != nil || newSHA == "" {
		t.Fatalf("appendRaftStageSubGuesses: prev=%s new=%s err=%v", prevSHA, newSHA, err)
	}
	if _, statErr := os.Stat(filepath.Join(stageDir, ".trackers/z-nile/issues/c0010/guesses.md")); !os.IsNotExist(statErr) {
		t.Fatalf("appendRaftStageSubGuesses must not write member guesses.md on stage disk, statErr=%v", statErr)
	}
	mr.restoreRaftStageRef(meta.StageRef, prevSHA, newSHA)
	if got := r.git(r.main, "rev-parse", meta.StageRef); got != prevSHA {
		t.Fatalf("restoreRaftStageRef left %s, want %s", got, prevSHA)
	}

	// 2. Re-apply, update raft doc to design: ready, PackStageCommit succeeds, and brokerLand passes stagegate.Gate.Raft() + trackerstate.IsValidStagedRaft.
	prevSHA, newSHA, err = mr.appendRaftStageSubGuesses(stageDir, "R0010", subSpec)
	if err != nil || newSHA == "" {
		t.Fatalf("re-apply appendRaftStageSubGuesses: prev=%s new=%s err=%v", prevSHA, newSHA, err)
	}
	raftDocPath := filepath.Join(stageDir, ".trackers/z-nile/rafts/R0010/R0010.md")
	rawRaft, err := os.ReadFile(raftDocPath)
	if err != nil {
		t.Fatal(err)
	}
	readyRaft := strings.Replace(string(rawRaft), "design: draft", "design: ready", 1)
	readyRaft = strings.Replace(readyRaft, "status: preparing-a-b-c", "status: prepared-a-b-c", 1)
	if err := os.WriteFile(raftDocPath, []byte(readyRaft), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(raftDocPath, 0o644); err != nil {
		t.Fatal(err)
	}
	// Mark Rafted via brokerLand candidate commit.
	commitSHA, baseSHA, _, err := plumbing.PackStageCommit(ctx, r.main, env, stageDir, "tracker: raft R0010", "Tester", "tester@example.invalid")
	if err != nil {
		t.Fatalf("PackStageCommit: %v", err)
	}
	mergedSHA, _, conflicts, err := plumbing.MergeOntoMain(ctx, r.main, env, baseSHA, baseSHA, commitSHA, "tracker: raft R0010", "Tester", "tester@example.invalid")
	if err != nil || len(conflicts) > 0 {
		t.Fatalf("MergeOntoMain: merged=%s conflicts=%v err=%v", mergedSHA, conflicts, err)
	}
	d.guard.subSpec = subSpec
	d.guard.subActivity = "raft"
	d.guard.subStep = "z-raft"
	res := d.brokerLand("R0010", publish.BrokerRequest{Kind: "raft", ID: "R0010", SHA: mergedSHA, Base: baseSHA})
	if !res.OK {
		t.Fatalf("brokerLand refused substituted raft landing: %+v", res)
	}
	gShow := r.git(r.main, "show", res.SHA+":.trackers/z-nile/issues/c0010/guesses.md")
	if !strings.Contains(gShow, "G1 (design, 2026-12-20)") || !strings.Contains(gShow, "G2 (raft, 2026-12-27)") || strings.Contains(gShow, "G3 (") {
		t.Fatalf("unexpected landed member guesses.md:\n%s", gShow)
	}
	gitFn := func(args ...string) (string, bool) {
		out, _, ok := d.gitRaw(r.main, args...)
		return strings.TrimSpace(out), ok
	}
	regAt := func(string) (projects.Registry, bool) {
		return projects.Registry{Projects: []projects.Project{{Name: "z-nile", Root: ".trackers/z-nile"}}}, true
	}
	if _, _, ok := trackerstate.IsValidStagedRaft(gitFn, baseSHA, res.SHA, regAt); !ok {
		t.Fatalf("trackerstate.IsValidStagedRaft rejected landed substituted raft %s", res.SHA)
	}
}
