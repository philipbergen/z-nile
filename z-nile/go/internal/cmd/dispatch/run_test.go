package dispatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"znile/internal/cmd/spendutil"
	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

const (
	approved = "# Review\n\n## Findings\nnone\n\n## Verdict\napprove\n"
	finding  = "# Review\n\n## Findings\n- F1 (high): the limit is not checked.\n\n## Verdict\nrevise\n"
)

// pathWithoutClaude is /usr/bin with claude left out, so a host that installs claude there still looks uninstalled.
func pathWithoutClaude(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir("/usr/bin")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "claude" {
			continue
		}
		if err := os.Symlink(filepath.Join("/usr/bin", e.Name()), filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// author makes a worktree for an author whose item is reviewed.
func (r *rig) author(name string) string {
	r.t.Helper()
	dir := r.main + "/.worktree/" + name
	r.git(r.main, "worktree", "add", "-q", "-b", name, dir, "origin/main")
	return dir
}

// writes is a reviewer that leaves text as its review.
func (r *rig) writes(text string) {
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/review.md", text)
		return ended("ok", "done", 100)
	}
}

func TestStepOutcomes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		outcome, detail string
		code            int
		say             string
	}{
		{"ok", "done", 0, "z-design on claude: ok (done), 100 tokens"},
		{"failed", "exit 1", 1, "failed (exit 1)"},
		{"quota", "five_hour", 1, "claude is out of quota; rerun with --cli <name> to run it on another CLI"},
		{"cap", "max_tokens 5000", 1, "cap (max_tokens 5000)"},
		{"cap-unknown", "no count", 1, "cap-unknown"},
		{"stalled", "60 s", 1, "stalled (60 s)"},
		{"stopped", "asked", 1, "stopped (asked)"},
	} {
		t.Run(c.outcome, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, nil) // each outcome on its own copy of the rig (f0615 L2)
			r.drive = func(modelstep.RunRequest) modelstep.RunResult {
				return ended(modelstep.RunOutcome(c.outcome), c.detail, 100)
			}
			r.expect(r.run("z-design", "c0010", "--cli", "claude"), c.code, c.say)
			if st := r.state("c0010"); len(r.drove) != 1 || st.Outcome != c.outcome || *st.Tokens != 100 || st.Run != nil || st.Mode != modeStep {
				t.Errorf("%s: %d starts, the state %+v", c.outcome, len(r.drove), st)
			}
		})
	}

	// what stops a step before its CLI starts
	t.Run("preflight_refusals", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		r.drove, r.drive = nil, nil
		r.expect(r.in(r.main, []string{"ZN_AGENT_TOKEN_FILE=/nonexistent"}, "z-design", "c0010", "--cli", "claude"), 1, "no agent credential")
		r.expect(r.run("z-design", "c0010", "--cli", "grok"), 1, "grok")
		if st := r.state("c0010"); st.History[len(st.History)-1].Outcome != "undeliverable" {
			t.Errorf("a CLI without the model: %+v", st.History[len(st.History)-1])
		}
		if outside := t.TempDir(); !strings.Contains(outside, "/.cache/") { // a jailed run's temporary folder is in the cache itself
			r.write(outside+"/claude", "#!/bin/sh\nexit 0\n")
			r.expect(r.in(r.main, []string{"PATH=" + outside + ":/usr/bin:/bin"}, "z-design", "c0010", "--cli", "claude"), 1, "only a CLI under this checkout's .cache may start")
		}
		// /usr/bin is not "no claude": a machine with claude installed there must still take the missing-CLI path.
		r.expect(r.in(r.main, []string{"PATH=" + pathWithoutClaude(t)}, "z-design", "c0010", "--cli", "claude"), 1, "claude is not installed")
		// grok lists its models, and not the one this step needs
		r.write(r.main+"/.cache/bin/grok", "#!/bin/sh\necho '  - grok-other'\n")
		r.expect(r.run("new", "fix it", "--cli", "grok"), 1, "dispatch: live model preflight failed for grok")
		if len(r.drove) != 0 {
			t.Errorf("%d CLIs started", len(r.drove))
		}
		r.expect(r.run("z-design", "c0010", "--cli", "nothere"), 1, "--cli nothere is not a supported CLI (claude, ")
		r.expect(r.run("zz-review", "c0010", "--cli", "claude", "--mode", "code"), 1, "mode")
		// an item with no stage is reviewed in its author's worktree, never the main checkout (c0010's z-design above
		// opened its stage, which a review from the main checkout files into: R0340 final-review-001 F3)
		r.expect(r.run("zz-review", "c0011", "--cli", "claude", "--mode", "design"), 1, "not the main checkout")
		if said := r.run("zz-review", "c0010", "--cli", "claude", "--mode", "design"); strings.Contains(said.out, "not the main checkout") {
			t.Errorf("a staged item's review was refused in the main checkout:\n%s", said.out)
		}
		// Symlink and relative path pointing to the main checkout must also be refused by zz-review.
		mainLink := filepath.Join(t.TempDir(), "main-link")
		if err := os.Symlink(r.main, mainLink); err != nil {
			t.Fatal(err)
		}
		r.expect(r.in(mainLink, nil, "zz-review", "c0011", "--cli", "claude", "--mode", "design"), 1, "not the main checkout")
		// affected: local (a path relative to the rig's own checkout; nothing outside the package is read)
		if wd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(wd, r.main); err == nil {
				r.expect(r.in(rel, nil, "zz-review", "c0011", "--cli", "claude", "--mode", "design"), 1, "not the main checkout")
			}
		}
		r.expect(r.run("z-nope", "c0010"), 1, "z-nope")
		r.expect(r.run("c0999"), 1, "c0999")

		r.write(r.base+"/zn.log.no-worktree", "")
		// a design works in its stage (f0618); a code step still makes its worktree
		if got := r.run("z-run", "R0013", "--cli", "claude"); got.code != 1 || !strings.Contains(got.err, "zn worktree R0013: no worktree today") {
			t.Errorf("no worktree: %+v", got)
		}
	})
}

func TestStepScript(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	r.expect(r.run("z-ready", "R0013"), 0, "z-ready R0013: ./zn ready R0013")
	if log := r.read(r.znLog); !strings.Contains(log, "ready R0013 via=dispatch:z-ready actor=human:test") {
		t.Errorf("the command ran as:\n%s", log)
	}
	st := r.state("R0013")
	if st.Outcome != "ok" || st.Worktree != r.main || len(st.History) != 1 || st.History[0].Runtime != "script" || len(r.drove) != 0 {
		t.Errorf("the state: %+v", st)
	}
	r.write(r.znLog+".ready-fails", "")
	r.expect(r.run("z-ready", "R0013"), 1)
	if st := r.state("R0013"); st.Outcome != "failed" || st.Detail != "exit 7" {
		t.Errorf("a command that failed: %+v", st)
	}
}

func TestNestedRun(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	tree := r.author("job")
	parent := r.home("c0010")
	if err := os.MkdirAll(parent+"/zz-review-design-c0010-1", 0o755); err != nil {
		t.Fatal(err)
	}
	dir := parent + "/zz-review-design-c0010-2"
	beats := 0
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		if req.BeatFile != dir+"/beat" || req.OnTick != nil || req.StateDir != dir {
			t.Errorf("the nested request: %+v", req)
		}
		for end := time.Now().Add(30 * time.Second); time.Now().Before(end) && beats == 0; time.Sleep(10 * time.Millisecond) {
			if strings.Contains(r.read(dir+"/beat"), " process ") {
				beats++
			}
		}
		r.write(req.StateDir+"/review.md", approved)
		return ended("ok", "done", 100)
	}
	env := []string{"ZN_DISPATCH_DIR=" + parent, "ZN_DISPATCH_CLI=claude", "ZN_CLI=grok", "ZN_PUBLISH_BROKER=" + parent + "/broker", "ZN_PUBLISH_TOKEN=the-run"}
	r.expect(r.in(tree, env, "zz-review", "c0010", "--mode", "design"), 0, "design-review-001.md")
	if beats == 0 {
		t.Error("the nested run never beat")
	}
	if len(r.drove) != 1 {
		t.Fatalf("%d starts", len(r.drove))
	}
	if got := strings.Join(r.drove[0].Env, "\n"); !strings.Contains(got, "ZN_PUBLISH_BROKER="+parent+"/broker") || !strings.Contains(got, "ZN_PUBLISH_TOKEN=the-run") || !strings.Contains(got, "ZN_CLI=claude") {
		t.Error("the nested step does not use its top run's broker and CLI")
	}
	if st := loadAt("c0010", dir); st.Outcome != "ok" || st.Mode != modeStep {
		t.Errorf("its state: %+v", st)
	}
	if _, err := os.Stat(parent + "/lock"); err == nil {
		t.Error("a nested run took its author's lock")
	}

	d := r.dispatcher()
	now := time.Unix(1000, 0)
	d.deps.Now = func() time.Time { return now }
	stop := d.keepBeating(dir)
	stop()
	first := r.read(dir + "/beat")
	now = now.Add(nestedBeatSeconds * time.Second)
	d.beatUntil.Store(now.Unix()) // what a run that hangs after its CLI comes to
	if err := os.Remove(dir + "/beat"); err != nil || !strings.HasPrefix(first, "1000 process ") {
		t.Errorf("the beat %q: %v", first, err)
	}
	if d.beatUntil.Load() > now.Unix() {
		t.Error("a beat is due after its time")
	}
}

func TestReviewFiling(t *testing.T) {
	t.Parallel()
	t.Run("stale and quota reviews", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		tree := r.author("job")
		folder := tree + "/" + items + "c0010/"
		review := func(mode, id string, code int, words ...string) {
			t.Helper()
			r.expect(r.in(tree, nil, "zz-review", id, "--cli", "claude", "--mode", mode), code, words...)
		}
		r.write(r.home("c0010")+"/review.md", approved) // one an earlier run left
		review("design", "c0010", 1, "the reviewer wrote no review")
		if st := r.state("c0010"); r.read(folder+"design-review-001.md") != "" || st.Outcome != "failed" || len(st.History) != 2 {
			t.Errorf("a stale review was filed, or the state is wrong: %+v", st)
		}

		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			r.write(req.StateDir+"/review.md", "half a rev")
			return ended("quota", "five_hour", 10)
		}
		review("design", "c0010", 1, "out of quota")
		if r.read(r.home("c0010")+"/review-attempt-1.md") != "half a rev" || r.read(folder+"design-review-001.md") != "" {
			t.Error("an unfinished review was not moved aside")
		}
	})

	t.Run("finding filed and round 2 waits", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		tree := r.author("job")
		folder := tree + "/" + items + "c0010/"
		review := func(mode, id string, code int, words ...string) {
			t.Helper()
			r.expect(r.in(tree, nil, "zz-review", id, "--cli", "claude", "--mode", mode), code, words...)
		}
		r.writes(finding)
		review("design", "c0010", 0, "dispatch: the review is "+items+"c0010/design-review-001.md")
		if r.read(folder+"design-review-001.md") != finding || !strings.Contains(r.read(r.home("c0010")+"/filed.log"), "design-review-001.md") {
			t.Error("the review is not where it was said to be")
		}
		if prompt := strings.Join(r.drove[len(r.drove)-1].Argv, "\n"); !strings.Contains(prompt, "zz-review") || !strings.Contains(prompt, r.home("c0010")+"/review.md") {
			t.Errorf("the reviewer was asked: %s", prompt)
		}
		starts := len(r.drove)
		review("design", "c0010", 1, "design-review-001.md") // round 1 waits for its author's answer
		if len(r.drove) != starts {
			t.Error("a round that is not due started a CLI")
		}
	})

	t.Run("unfileable review kept", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		tree := r.author("job")
		review := func(mode, id string, code int, words ...string) {
			t.Helper()
			r.expect(r.in(tree, nil, "zz-review", id, "--cli", "claude", "--mode", mode), code, words...)
		}
		// one that cannot be filed is kept, under a number no run uses again
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			r.write(req.StateDir+"/review.md", approved)
			r.write(req.StateDir+"/review-unfiled-4.md", "older")
			if err := os.Chmod(tree+"/"+items+"c0011", 0o555); err != nil {
				t.Error(err)
			}
			return ended("ok", "done", 100)
		}
		t.Cleanup(func() { _ = os.Chmod(tree+"/"+items+"c0011", 0o755) })
		review("design", "c0011", 1, "could not be written", "the review is kept at "+r.home("c0011")+"/review-unfiled-5.md")
		if st := r.state("c0011"); st.Outcome != "failed" || r.read(r.home("c0011")+"/review-unfiled-5.md") != approved {
			t.Errorf("the state: %+v", st)
		}
	})

	t.Run("raft review approve", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		tree := r.author("job")
		r.writes("# Review\n\n## Verdict\napprove\n")
		r.expect(r.in(tree, nil, "zz-review", "R0013", "--cli", "claude", "--mode", "raft"), 0, rafts+"R0013/design-review-001.md")
	})
}

func TestQuestionsAndRetry(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	home := r.home("new")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		r.write(req.StateDir+"/questions.md", "## Q1\nWhich?\n")
		return ended("ok", "done", 100)
	}
	r.expect(r.run("new", "capture question", "--cli", "claude"), 3, "needs the user: answer "+home+"/questions.md, then zn dispatch retry new")
	if len(r.drove) != 1 {
		t.Errorf("%d starts", len(r.drove))
	}
	r.write(home+"/answered-1.md", "an earlier answer")
	r.write(home+"/questions.md", "## Q1\nWhich?\nAnswer: this.\n")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		return ended("ok", "done", 100)
	}
	r.expect(r.run("retry", "new", "--cli", "claude"), 1, "z-ticket ended failed")
	if r.read(home+"/answered-2.md") != "## Q1\nWhich?\nAnswer: this.\n" || r.read(home+"/answered-1.md") != "an earlier answer" || r.read(home+"/questions.md") != "" {
		t.Error("the answer was not kept beside the earlier one")
	}

	// a finding no person ruled on stops the chain too
	r.drive = nil
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 0, "z-design c0010 on claude")
	st := r.state("c0010")
	st.Outcome = ""
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	doc := r.main + "/.cache/plumbing/c0010/" + items + "c0010/c0010.md" // a design's text is in its stage (f0618)
	r.write(doc, strings.Replace(r.read(doc), "## Open to the human\nnone", "## Open to the human\n- F2: it is slow. Answer: no. Decision: is that fine?", 1))
	starts := len(r.drove)
	r.expect(r.run("c0010", "--cli", "claude"), 3, "F2")
	if len(r.drove) != starts {
		t.Error("the chain went on over an open finding")
	}

	// a retry of a review keeps its mode
	tree := r.author("job")
	r.drive = func(modelstep.RunRequest) modelstep.RunResult { return ended("failed", "exit 1", 5) }
	r.expect(r.in(tree, nil, "zz-review", "c0011", "--cli", "claude", "--mode", "design"), 1)
	r.writes(approved)
	r.expect(r.in(tree, nil, "retry", "c0011", "--cli", "claude"), 0, "c0011/design-review-001.md")
}

func TestLostRun(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	st := blank("c0010", r.home("c0010"))
	st.Outcome, st.Step, st.Mode, st.Run = outcomeRunning, "z-design", modeStep, &group{PGID: 4242, LockFile: "x"}
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 1, "c0010's last step was lost (its dispatcher died): zn dispatch retry c0010")
	if st := r.state("c0010"); st.Outcome != outcomeLost || st.Run != nil || len(r.drove) != 0 {
		t.Errorf("the state: %+v, %d starts", st, len(r.drove))
	}
	r.expect(r.run("c0010", "--cli", "claude"), 1) // a chain does not go past a lost step
	if len(r.drove) != 0 || len(r.killed) != 0 {
		t.Errorf("%d starts, signalled %v", len(r.drove), r.killed)
	}
}

func TestStopAndRetry(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	home := r.home("c0010")
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		// Hold real flocks for parent (PGID 4242) and nested (PGID 77) so real modelstep.SameRun runs.
		parentLockPath := filepath.Join(req.StateDir, "run.lock")
		parentHeld, ok := modelstep.HoldLock(parentLockPath)
		if !ok {
			t.Errorf("failed to hold parent lock %s", parentLockPath)
		} else {
			defer modelstep.Release(parentHeld)
		}
		// while it runs: a second run of the item is refused, and a stop kills the step and what it started
		again := r.run("z-design", "c0010", "--cli", "claude")
		r.expect(again, 1, home+" is being dispatched by another live zn dispatch")
		nestedDir := home + "/zz-review-design-c0010-1"
		if err := os.MkdirAll(nestedDir, 0o755); err != nil {
			t.Error(err)
		}
		nestedLockPath := filepath.Join(nestedDir, "run.lock")
		nestedHeld, ok := modelstep.HoldLock(nestedLockPath)
		if !ok {
			t.Errorf("failed to hold nested lock %s", nestedLockPath)
		} else {
			defer modelstep.Release(nestedHeld)
		}
		nested := blank("c0010", nestedDir)
		nested.Outcome, nested.Run = outcomeRunning, &group{PGID: 77, LockFile: nestedLockPath}
		if err := save(nested); err != nil {
			t.Error(err)
		}
		r.expect(r.run("stop", "c0010"), 0, "dispatch: c0010 ("+home+"): stopped", "zz-review-design-c0010-1): stopped")
		if r.read(home+"/"+modelstep.StopFile) == "" {
			t.Error("no stop marker")
		}
		return ended("stopped", "asked", 10)
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 1, "stopped")
	if fmt.Sprint(r.killed) != "[77 4242]" {
		t.Errorf("signalled %v: the nested run goes first", r.killed)
	}

	// Real modelstep.SameRun: unheld lock with PGID > 1, held lock with PGID <= 1 (1, 0, -1), and empty LockFile
	// all mark lost and never signal.
	r.drive = nil
	heldBadPath := filepath.Join(t.TempDir(), "held-bad.lock")
	r.hold(heldBadPath)
	unheldPath := filepath.Join(t.TempDir(), "unheld.lock")
	if err := os.WriteFile(unheldPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, g := range map[string]*group{
		"unheld pgid 4242": {PGID: 4242, LockFile: unheldPath},
		"held pgid 1":      {PGID: 1, LockFile: heldBadPath},
		"held pgid 0":      {PGID: 0, LockFile: heldBadPath},
		"held pgid -1":     {PGID: -1, LockFile: heldBadPath},
		"empty lockfile":   {PGID: 4242, LockFile: ""},
	} {
		r.killed = nil
		st := r.state("c0010")
		st.Outcome, st.Run = outcomeRunning, g
		if err := save(st); err != nil {
			t.Fatal(err)
		}
		r.expect(r.run("stop", "c0010"), 0, "dispatch: c0010 ("+home+"): lost")
		if st := r.state("c0010"); st.Outcome != outcomeLost || !strings.Contains(st.Detail, "nothing was signalled") || len(r.killed) != 0 {
			t.Errorf("%s: state=%+v signalled=%v", name, st, r.killed)
		}
	}
	r.expect(r.run("stop", "c0010"), 0, "not running")
	r.expect(r.run("retry", "c0010", "--cli", "claude"), 0, "z-design c0010 on claude") // the marker is an earlier run's
	if r.read(home+"/"+modelstep.StopFile) != "" {
		t.Error("the marker of an earlier stop stays")
	}

	// a step that is starting is asked, and its state is left to its dispatcher
	r.hold(home + "/lock")
	st := r.state("c0010")
	st.Outcome, st.Run = outcomeRunning, nil
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	r.expect(r.run("stop", "c0010"), 0, "stop requested (the step is starting)")
	if r.state("c0010").Outcome != outcomeRunning {
		t.Error("a stop changed the state of a step that is starting")
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude", "--dry-run"), 0, "step=z-design id=c0010 kind=model") // takes no lock
	for _, usage := range []string{"stop", "retry", "status"} {
		r.expect(r.run(usage), 1, "usage: zn dispatch "+usage+" <id>")
	}
}

// TestDispatchNewAdopt verifies R1/R16 for `dispatch new`: adopting 1 new issue acquires its lock before writing
// its state and clears <home>/new/state.json so a second `dispatch new` succeeds; a locked target refuses without
// modifying its state; and creating 2 issues fails cleanly.
func TestDispatchNewAdopt(t *testing.T) {
	t.Parallel()
	t.Run("adopts 1 issue and allows subsequent dispatch new", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		step := 0
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			step++
			switch step {
			case 1:
				r.push(map[string]string{
					items + "c0030/c0030.md": issueDoc("c0030", "new-quiet-lucky-otter", "", "draft"),
					items + "c0030/check.sh": checkText,
				})
				return ended(dispatch.OutcomeOK, "captured c0030", 50)
			case 2:
				// Chain continues onto z-design for c0030; stop it with a blocked escalation so the run exits cleanly.
				r.push(map[string]string{
					items + "c0030/c0030.md":      strings.Replace(issueDoc("c0030", "blocked-quiet-lucky-otter", "", "draft"), "design: draft", "blocked: design-gap\ndesign: draft", 1),
					items + "c0030/escalation.md": "# Escalation: c0030\nItem: c0030\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: api\nActor: agent:test\nWhen: 2026-12-27 10:00\n\n## Question\nDone?\n\n## What was tried\nChecked.\n\n## Open findings or error\nGap.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve c0030 retry --answer \"<your answer>\"\n",
				})
				return ended(dispatch.OutcomeOK, "blocked", 25)
			case 3:
				r.push(map[string]string{
					items + "c0031/c0031.md": issueDoc("c0031", "new-quiet-lucky-otter", "", "draft"),
					items + "c0031/check.sh": checkText,
				})
				return ended(dispatch.OutcomeOK, "captured c0031", 40)
			default:
				r.push(map[string]string{
					items + "c0031/c0031.md":      strings.Replace(issueDoc("c0031", "blocked-quiet-lucky-otter", "", "draft"), "design: draft", "blocked: design-gap\ndesign: draft", 1),
					items + "c0031/escalation.md": "# Escalation: c0031\nItem: c0031\nReason: design-gap\nFrom: preparing\nStage: design\nAvoidable: not-avoidable\nAvoidable reason: api\nActor: agent:test\nWhen: 2026-12-27 10:00\n\n## Question\nSecond?\n\n## What was tried\nChecked.\n\n## Open findings or error\nGap.\n\n## Options\n- retry: retry (recommended)\n\n## Resume\n./zn resolve c0031 retry --answer \"<your answer>\"\n",
				})
				return ended(dispatch.OutcomeOK, "blocked", 20)
			}
		}
		r.expect(r.run("new", "first feature", "--cli", "claude"), 3, "blocked")
		if st := r.state("c0030"); st.ID != "c0030" || st.Outcome != dispatch.OutcomeOK {
			t.Errorf("c0030 state = %+v", st)
		}
		if newSt := loadAt("new", r.home("new")); newSt.Outcome == outcomeRunning {
			t.Errorf("new/state.json left running: %+v", newSt)
		}
		// A second `dispatch new` immediately afterwards must not fail as `lost`.
		r.expect(r.run("new", "second feature", "--cli", "claude"), 3, "blocked")
		if st := r.state("c0031"); st.ID != "c0031" || st.Outcome != dispatch.OutcomeOK {
			t.Errorf("c0031 state = %+v", st)
		}
	})

	t.Run("refuses locked new issue without clobbering its state", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		sentinel := blank("c0032", r.home("c0032"))
		sentinel.Outcome, sentinel.Detail = "ok", "sentinel-untouched"
		if err := save(sentinel); err != nil {
			t.Fatal(err)
		}
		r.hold(r.home("c0032") + "/lock")
		r.drive = func(modelstep.RunRequest) modelstep.RunResult {
			r.push(map[string]string{
				items + "c0032/c0032.md": issueDoc("c0032", "new-quiet-lucky-otter", "", "draft"),
				items + "c0032/check.sh": checkText,
			})
			return ended(dispatch.OutcomeOK, "captured c0032", 30)
		}
		r.expect(r.run("new", "contended", "--cli", "claude"), 1, "stop: z-ticket ended failed")
		if got := r.state("c0032"); got.Detail != "sentinel-untouched" {
			t.Errorf("locked c0032 state was clobbered: %+v", got)
		}
		if newSt := loadAt("new", r.home("new")); newSt.Outcome != outcomeFailed || newSt.Run != nil || !strings.Contains(newSt.Detail, "is being dispatched by another live zn dispatch") {
			t.Errorf("new/state.json after lock refusal: %+v", newSt)
		}
	})

	t.Run("fails when z-ticket creates 2 issues", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, nil)
		r.drive = func(modelstep.RunRequest) modelstep.RunResult {
			r.push(map[string]string{
				items + "c0033/c0033.md": issueDoc("c0033", "new-quiet-lucky-otter", "", "draft"),
				items + "c0033/check.sh": checkText,
				items + "c0034/c0034.md": issueDoc("c0034", "new-quiet-lucky-otter", "", "draft"),
				items + "c0034/check.sh": checkText,
			})
			return ended(dispatch.OutcomeOK, "captured two", 30)
		}
		r.expect(r.run("new", "two issues", "--cli", "claude"), 1, "stop: z-ticket ended failed")
		if newSt := loadAt("new", r.home("new")); newSt.Outcome != outcomeFailed || newSt.Run != nil || !strings.Contains(newSt.Detail, "z-idea made 2 issues on origin/main, not one") {
			t.Errorf("new/state.json = %+v", newSt)
		}
	})
}

func TestStatusReport(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	home := r.home("c0010")
	st := blank("c0010", home)
	tokens := int64(5)
	st.Step, st.Outcome, st.Tokens = "z-design", outcomeRunning, &tokens
	st.Pending = []Row{{ID: "c0010", Phase: "deliver", Tokens: 7, Model: "claude-heavy-high", Note: "dispatch z-run"}}
	nested := blank("c0010", home+"/zz-review-design-c0010-1")
	nested.Outcome = "ok"
	for _, s := range []*State{st, nested} {
		if err := save(s); err != nil {
			t.Fatal(err)
		}
	}
	var trail strings.Builder
	for i := range 12 {
		fmt.Fprintf(&trail, "line %d\n", i+1)
	}
	r.write(home+"/trail.log", trail.String())
	r.write(home+"/live-tokens", "1234\n")
	r.hold(home + "/lock")
	before := r.read(home + "/state.json")
	got := r.run("status", "c0010")
	r.expect(got, 0, "tokens: 1234", "line 12", "line 5", `"outcome": "running"`, "zz-review-design-c0010-1", "dispatch z-run")
	if strings.Contains(got.out, "line 4\n") || strings.Contains(got.out, "tokens: 5\n") {
		t.Errorf("more than the last eight lines, or the old count:\n%s", got.out)
	}
	if r.read(home+"/state.json") != before || len(r.drove) != 0 {
		t.Error("status changed the run")
	}
	r.expect(r.run("status", "c0011"), 0, `"id": "c0011"`)
	if _, err := os.Stat(r.home("c0011")); err == nil {
		t.Error("status made a state folder")
	}
}

func TestAutoMerge(t *testing.T) {
	t.Parallel()
	folder := items + "c0010/"
	prep := map[string]string{folder + "c0010.md": issueDoc("c0010", "prepared-amber-walrus-copper", "", "ready"), folder + "acceptance/a.spec.luau": "--!strict\n"}
	open := func(t *testing.T, models string, files map[string]string) (*rig, string) {
		r := newRig(t, map[string]string{".models.toml": models, folder + "c0010.md": issueDoc("c0010", "preparing-amber-walrus-copper", "", "draft")})
		r.onGitHub()
		st := blank("c0010", r.home("c0010")) // the claim is this dispatcher's own
		st.History = []Attempt{{Step: "z-design", Outcome: "ok"}}
		if err := save(st); err != nil {
			t.Fatal(err)
		}
		head := r.change("origin/main", files)
		r.git(r.other, "push", "-q", "origin", head+":refs/pull/7/head")
		return r, head
	}
	view := func(r *rig, head, more string) {
		r.write(r.gh+"/view", `{"number":7,"state":"OPEN","headRefOid":"`+head+`",`+more+`}`)
	}
	const green = `"isDraft":false,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"SUCCESS"}]`

	t.Run("a pull request that waits", func(t *testing.T) {
		t.Parallel()
		r, head := open(t, modelsText, prep)
		for name, more := range map[string]string{
			"a draft":    `"isDraft":true,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"SUCCESS"}]`,
			"no checks":  `"isDraft":false,"mergeable":"MERGEABLE","statusCheckRollup":[]`,
			"a red one":  `"isDraft":false,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"FAILURE"}]`,
			"a conflict": `"isDraft":false,"mergeable":"CONFLICTING","statusCheckRollup":[{"conclusion":"SUCCESS"}]`,
		} {
			view(r, head, more)
			if got := r.run("c0010", "--cli", "claude"); got.code != 4 || !strings.Contains(got.out, "stop: ") {
				t.Errorf("%s: %+v", name, got)
			}
		}
		if strings.Contains(r.read(r.gh+"/log"), "pr merge") || len(r.drove) != 0 {
			t.Error("a pull request that waits was merged, or a step started")
		}
	})
	t.Run("a gate nobody opened", func(t *testing.T) {
		t.Parallel()
		r, head := open(t, strings.Replace(modelsText, `["prep"]`, `["raft"]`, 1), prep)
		view(r, head, green)
		r.expect(r.run("c0010", "--cli", "claude"), 4, "stop: ")
	})
	t.Run("more than its gate may carry", func(t *testing.T) {
		t.Parallel()
		files := map[string]string{"demo/src/m.luau": "return 2\n"}
		for path, text := range prep {
			files[path] = text
		}
		r, head := open(t, modelsText, files)
		view(r, head, green)
		r.expect(r.run("c0010", "--cli", "claude"), 4, "demo/src/m.luau")
	})
	t.Run("one that passes, whose merge fails", func(t *testing.T) {
		t.Parallel()
		r, head := open(t, modelsText, prep)
		view(r, head, green)
		r.expect(r.run("c0010", "--cli", "claude"), 1, "next: merge the prep PR #7", "cannot merge", "the prep PR #7 did not merge")
		if log := r.read(r.gh + "/log"); !strings.Contains(log, "pr merge 7 --squash --match-head-commit "+head) {
			t.Errorf("GitHub was asked:\n%s", log)
		}
	})
	t.Run("one that merges onto another main", func(t *testing.T) {
		t.Parallel()
		r, head := open(t, modelsText, prep)
		view(r, head, green)
		landed := fmt.Sprintf(`set -e
cd %s && git fetch -q origin && git checkout -q --detach origin/main
echo late > %snotes.md && git add -A && git commit -qm late
git merge-tree --write-tree HEAD %s > ../tree && new=$(git commit-tree $(head -1 ../tree) -p HEAD -m squashed)
git push -q origin $new:main
printf '{"number":7,"state":"MERGED","mergeCommit":{"oid":"%%s"}}' $new > %s/view
`, r.other, folder, head, r.gh)
		r.write(r.gh+"/merge.sh", landed)
		r.expect(r.run("c0010", "--cli", "claude"), 5, "an item the PR carries")
		st := r.state("c0010")
		if st.Step != dispatch.StepMergeCheck || st.Outcome != dispatch.OutcomeTripwire || fmt.Sprint(st.Merged) != "[7]" {
			t.Errorf("the state: %+v", st)
		}
		r.expect(r.run("c0010", "--cli", "claude"), 5) // and holds
	})
	t.Run("a run's is a person's", func(t *testing.T) {
		t.Parallel()
		r := newRig(t, map[string]string{".models.toml": strings.Replace(modelsText, `["prep"]`, `["prep", "raft"]`, 1),
			rafts + "R0013/R0013.md": "-", rafts + "R0013/check.sh": "-", items + "c0012/c0012.md": "-", items + "c0012/check.sh": "-",
			rafts + "active/R0013/R0013.md": raftDoc("R0013", "active-sunny-heron-crimson", "c0012"), items + "active/c0012/c0012.md": issueDoc("c0012", "active-jolly-indigo-mellow", "R0013", "ready")})
		r.onGitHub()
		view(r, strings.Repeat("a", 40), green)
		r.expect(r.run("R0013", "--cli", "claude"), 4, "stop: ", "human")
		if log := r.read(r.gh + "/log"); strings.Contains(log, "pr merge") || !strings.Contains(log, "pr view R0013/1/c0012 ") {
			t.Errorf("a run's pull request is its top layer's, and is never merged on GitHub:\n%s", log)
		}
	})
}

const runLayer = "R0013/1/c0012"

// runGateRig is a rig whose raft R0013 is active, delivered by z-code (state.json), with auto_merge naming run, its top
// layer pushed and held by the worktree .worktree/R0013, and GitHub reporting that layer's draft pull request #7 at its tip.
// The worktree's ./zn notes every call; a pinned done runs $ZN_LOG.bind when it is there, then fails, or outlives the limit
// when $ZN_LOG.hang is there.
func runGateRig(t *testing.T) (*rig, string) {
	t.Helper()
	const layer = runLayer
	models := strings.Replace(modelsText, `["prep"]`, `["prep", "raft", "run"]`, 1)
	r := newRig(t, map[string]string{".models.toml": models,
		rafts + "R0013/R0013.md": "-", rafts + "R0013/check.sh": "-", items + "c0012/c0012.md": "-", items + "c0012/check.sh": "-",
		rafts + "active/R0013/R0013.md": raftDoc("R0013", "active-sunny-heron-crimson", "c0012"), items + "active/c0012/c0012.md": issueDoc("c0012", "active-jolly-indigo-mellow", "R0013", "ready")})
	r.landLimit = 10 * time.Second                                                         // only a done told to hang ($ZN_LOG.hang) waits it out
	r.environ = modelstep.WithEnv(r.environ, map[string]string{"ZN_BOUNDED_DEADLINE": ""}) // the test's own ./zn run marker; the landing adds none
	wt := r.main + "/.worktree/R0013"
	r.git(r.main, "worktree", "add", "-q", "-b", layer, wt, "origin/main")
	r.git(wt, "commit", "-q", "--allow-empty", "-m", "the layer's work")
	r.git(wt, "push", "-q", "origin", layer)
	head := r.git(wt, "rev-parse", "HEAD")
	// this worktree's ./zn: a pinned done runs $ZN_LOG.bind when it is there and says its last line, then outlives the limit when
	// $ZN_LOG.hang is there and fails at once otherwise; any other call succeeds
	r.write(wt+"/zn", "#!/bin/sh\necho \"$* dispatch=${ZN_DISPATCH:-}${ZN_BOUNDED_DEADLINE:+ deadline}\" >> \"$ZN_LOG\"\n"+
		"if [ \"$1 $3\" = \"done --match-head\" ]; then\n  [ ! -f \"$ZN_LOG.bind\" ] || sh \"$ZN_LOG.bind\" || exit 9\n  echo 'train: pushing'\n"+
		"  [ ! -f \"$ZN_LOG.hang\" ] || exec sleep 60\n  exit 1\nfi\n")
	r.onGitHub()
	r.git(wt, "config", "url."+r.origin+".insteadOf", "https://github.com/someone/something.git")
	r.write(r.gh+"/view", `{"number":7,"state":"OPEN","isDraft":true,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"SUCCESS"}],"headRefOid":"`+head+`"}`)
	st := blank("R0013", r.home("R0013")) // z-code delivered the raft and stopped at Phase 5
	st.Mode, st.Step, st.Outcome = modeChain, "z-run", dispatch.OutcomeOK
	st.History = []Attempt{{Step: "z-run", Outcome: dispatch.OutcomeOK}}
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	return r, head
}

// f0619: the run PR is the top layer's that origin holds, also when that layer is an emergent member's, which the raft document's
// issues: does not list.
func TestRunGateEmergentTopLayer(t *testing.T) {
	t.Parallel()
	r, _ := runGateRig(t)
	wt := r.main + "/.worktree/R0013"
	r.git(wt, "switch", "-q", "-c", "R0013/2/d0020")
	r.git(wt, "commit", "-q", "--allow-empty", "-m", "tracker: start R0013")
	r.git(wt, "push", "-q", "origin", "R0013/2/d0020")
	head := r.git(wt, "rev-parse", "HEAD")
	r.write(r.gh+"/view", `{"number":8,"state":"OPEN","isDraft":true,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"SUCCESS"}],"headRefOid":"`+head+`"}`)
	r.expect(r.run("R0013", "--cli", "claude"), dispatch.ExitGate, "zn done R0013 --match-head "+head+" did not land")
	if log := r.read(r.gh + "/log"); !strings.Contains(log, "pr view R0013/2/d0020 ") || strings.Contains(log, "pr view "+runLayer+" ") {
		t.Errorf("the run PR is the emergent top layer's:\n%s", log)
	}
	if log := r.read(r.znLog); !strings.Contains(log, "done R0013 --match-head "+head+" ") {
		t.Errorf("the landing was not pinned to the top layer's head:\n%s", log)
	}
}

// f0619: the dispatcher judges a run PR by its top layer on origin: a layer pushed past the head GitHub reports stops the
// chain at the gate, naming the move, before any ./zn done starts.
func TestRunGateLayerMoved(t *testing.T) {
	t.Parallel()
	r, head := runGateRig(t)
	r.git(r.main+"/.worktree/R0013", "commit", "-q", "--allow-empty", "-m", "a later commit")
	r.git(r.main+"/.worktree/R0013", "push", "-q", "origin", runLayer)
	moved := r.git(r.main+"/.worktree/R0013", "rev-parse", "HEAD")
	r.expect(r.run("R0013", "--cli", "claude"), dispatch.ExitGate, "a layer moved since the PR was judged: "+runLayer+" is "+moved+", the PR head "+head)
	if log := r.read(r.znLog); strings.Contains(log, "done R0013") {
		t.Errorf("./zn done ran for a moved layer:\n%s", log)
	}
}

// f0619: a run lands at its gate only through ./zn done <R-id> --match-head <head> in the worktree on the top layer, under Deps.LandLimit.
// Done's exit is never the answer: a raft bound on main after a failed done is finished with one more ./zn done, and a done the limit
// stops with nothing bound stops at the gate, naming the limit and how to put the worktree back.
func TestRunGateLandingLimit(t *testing.T) {
	t.Parallel()
	const layer = runLayer
	t.Run("not bound: it stops at the gate", func(t *testing.T) {
		t.Parallel()
		r, head := runGateRig(t)
		r.write(r.znLog+".hang", "")
		before := r.git(r.origin, "rev-parse", "main")
		r.expect(r.run("R0013", "--cli", "claude"), dispatch.ExitGate, "zn done R0013 --match-head "+head+" did not land: ", "; main unchanged",
			"it was stopped after 10s", "git -C "+r.main+"/.worktree/R0013 switch "+layer)
		if log := r.read(r.znLog); !strings.Contains(log, "done R0013 --match-head "+head+" dispatch=\n") || strings.Contains(log, "done R0013 dispatch=") {
			t.Errorf("the landing ran once, pinned, with ZN_DISPATCH cleared and no ZN_BOUNDED_DEADLINE (final-review-001 F2), and nothing finished it:\n%s", log)
		}
		if r.git(r.origin, "rev-parse", "main") != before || strings.Contains(r.read(r.gh+"/log"), "pr merge") {
			t.Error("main moved, or the run was merged on GitHub")
		}
	})
	t.Run("bound: it is finished", func(t *testing.T) {
		t.Parallel()
		r, head := runGateRig(t)
		r.write(r.znLog+".bind", "cd '"+r.other+"' && git fetch -q origin && git checkout -q --detach origin/main && mkdir -p .trackers/z-nile/rafts/done && "+
			"git mv .trackers/z-nile/rafts/active/R0013 .trackers/z-nile/rafts/done/R0013 && git commit -q -m 'R0013: bind R0013/1/c0012' && git push -q origin HEAD:main\n")
		got := r.run("R0013", "--cli", "claude")
		bind := r.git(r.origin, "rev-parse", "main")
		r.expect(got, dispatch.ExitDone, "R0013 is bound on main as "+bind+" although zn done exited 1 (train: pushing): finishing it")
		if log := r.read(r.znLog); !strings.Contains(log, "done R0013 --match-head "+head+" dispatch=\ndone R0013 dispatch=\n") {
			t.Errorf("a bound raft is finished by one ./zn done R0013 after the pinned one:\n%s", log)
		}
		if strings.Contains(r.read(r.gh+"/log"), "pr merge") {
			t.Error("the run was merged on GitHub")
		}
	})
}

func TestSpendRows(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{items + "active/c0014/c0014.md": issueDoc("c0014", "active-quiet-lucky-otter", "", "ready"), items + "active/c0014/check.sh": checkText})
	ledger := func(id string) string {
		listed := strings.TrimSpace(r.git(r.main, "ls-tree", "-r", "--name-only", "refs/zn/state/spend", "items/"+id))
		if listed == "" {
			return ""
		}
		var all strings.Builder
		for _, p := range strings.Split(listed, "\n") {
			if p != "" {
				all.WriteString(r.git(r.main, "show", "refs/zn/state/spend:"+p))
			}
		}
		return all.String()
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 0, "spend: c0010 prep 100 tokens claude-heavy-high")
	if _, err := os.Stat(r.main + "/.worktree/zn-dispatch"); err == nil {
		t.Error("expected zero .worktree/zn-dispatch created")
	}
	if row := ledger("c0010"); !strings.Contains(row, "claude-heavy-high") || !strings.Contains(row, "dispatch z-design") || !strings.Contains(row, "2.5") {
		t.Errorf("the ledger: %q", row)
	}
	if said := r.git(r.main, "log", "-1", "--format=%s", "--name-only", "refs/zn/state/spend"); !strings.HasPrefix(said, "tracker: spend c0010 prep") || strings.Contains(said, "c0011") {
		t.Errorf("the commit: %s", said)
	}

	// a raft's row goes to its lowest member whole, and to the others empty
	row := Row{ID: "R0013", Phase: "prep", Tokens: 9, Model: "m", Members: []string{"c0012", "c0011"}}
	rows := memberRows(row)
	if len(rows) != 2 || rows[0].ID != "c0011" || rows[0].Tokens != 9 || rows[1].ID != "c0012" || rows[1].Tokens != 0 || rows[1].Wall != nil {
		t.Errorf("a raft's rows: %+v", rows)
	}

	// one its item cannot take now is said and kept
	d := r.dispatcher()
	need[string](t, "freshMain")(d.freshMain())
	st := blank("c0014", r.home("c0014"))
	attempts := []Attempt{{Step: "z-design", Tokens: 0, Model: "m"}, {Step: "z-design", Tokens: 50, Model: "m"}}
	d.record(st, "c0014", "prep", attempts, "dispatch z-design", false, r.main)
	d.record(st, "c0010", "deliver", attempts, "dispatch z-run", false, r.main)
	if said := d.env.Stderr.(*strings.Builder).String(); len(st.Pending) != 2 || !strings.Contains(said, "UNRECORDED spend: c0014 prep 50 tokens") || strings.Contains(said, "deliver") {
		t.Errorf("pending %+v, said %q", st.Pending, said)
	}

	// a final review's goes in the author's own buffer (one row per token-spending attempt)
	tree := r.author("job")
	d.record(st, "c0011", "code-review", append(attempts, Attempt{Tokens: 25, Model: "n", Outcome: "ok"}), "final-review-001", true, tree)
	if out := d.env.Stdout.(*strings.Builder).String(); !strings.Contains(out, `record: zn commit -m "c0011: final-review-001" --phase code-review --model n`) {
		t.Errorf("it said %q", out)
	}
	held := r.read(spendutil.BufferFile(tree))
	if !strings.Contains(held, "final-review-001") || !strings.Contains(held, "\t50\tm") || !strings.Contains(held, "\t25\tn") || len(st.Pending) != 2 {
		t.Errorf("the author's buffer: %q", held)
	}
}

func TestFlushPending(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	row := func(id string) Row {
		return Row{ID: id, Phase: "prep", Tokens: 40, Model: "m", Note: "dispatch z-design"}
	}
	st := blank("c0010", r.home("c0010"))
	later := Row{ID: "c0010", Phase: "deliver", Tokens: 8, Model: "m", Note: "dispatch z-run"}
	st.Pending = []Row{row("c0010"), later}
	nested := blank("c0011", r.home("c0011")+"/zz-review-design-c0010-1") // a review of c0010 another item's author started
	nested.Outcome, nested.Pending = "ok", []Row{row("c0010"), row("c0011")}
	running := blank("c0011", r.home("c0011")+"/zz-review-design-c0010-2")
	running.Outcome, running.Pending = outcomeRunning, []Row{row("c0010")}
	for _, s := range []*State{st, nested, running} {
		if err := save(s); err != nil {
			t.Fatal(err)
		}
	}

	// a publish that fails puts everything back, and the row waits
	spendLock := r.main + "/.git/refs/zn/state/spend.lock"
	r.write(spendLock, "locked\n")
	d := r.dispatcher()
	need[string](t, "freshMain")(d.freshMain())
	if err := d.flush(st); err != nil {
		t.Fatal(err)
	}
	if len(st.Pending) != 2 || !strings.Contains(d.env.Stderr.(*strings.Builder).String(), "c0010's pending prep row still can't be written") {
		t.Errorf("after a failed publish: %+v", st.Pending)
	}
	if err := os.Remove(spendLock); err != nil {
		t.Fatal(err)
	}

	for range 2 { // the second run has nothing to write again
		if err := d.flush(st); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Count(d.env.Stdout.(*strings.Builder).String(), "(pending, now written)"); got != 2 {
		t.Errorf("%d rows were written, want the item's own and the nested one's", got)
	}
	if _, err := os.Stat(r.main + "/.worktree/zn-dispatch"); err == nil {
		t.Error("expected zero .worktree/zn-dispatch created")
	}
	if listed := strings.TrimSpace(r.git(r.main, "ls-tree", "-r", "--name-only", "refs/zn/state/spend", "items/c0010")); listed == "" {
		t.Errorf("expected c0010 spend on refs/zn/state/spend")
	}
	if kept := r.state("c0010").Pending; len(kept) != 1 || kept[0].Phase != "deliver" {
		t.Errorf("the item keeps %+v", kept)
	}
	if kept := loadAt("", nested.Dir).Pending; len(kept) != 1 || kept[0].ID != "c0011" {
		t.Errorf("the nested run keeps %+v", kept)
	}
	if kept := loadAt("", running.Dir).Pending; len(kept) != 1 {
		t.Errorf("a run still going keeps %+v", kept)
	}
}

// A state that cannot be read is a new run, as in the Luau original: its steps are done again and judged again, and nothing is taken for passed.
func TestLoadAt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st := blank("c0010", dir)
	st.Outcome, st.Merged = "ok", []int{7}
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	if got := loadAt("c0010", dir); got.Outcome != "ok" || len(got.Merged) != 1 || got.Dir != dir {
		t.Errorf("a saved state: %+v", got)
	}
	file := filepath.Join(dir, "state.json")
	for _, text := range []string{"", "{", "[]", `{"outcome":"ok","merged":"7"}`} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := loadAt("c0010", dir); fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", blank("c0010", dir)) {
			t.Errorf("%q: %+v", text, got)
		}
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if got := loadAt("c0010", dir); got.Outcome != "" || got.ID != "c0010" {
		t.Errorf("no state: %+v", got)
	}
}

func TestDispatchQuotaFallback(t *testing.T) {
	t.Parallel()
	const multi = `
[dispatch]
auto_merge = []
stall_seconds = 60
tool_seconds = 60
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	setup := func(t *testing.T) *rig {
		t.Helper()
		r := newRig(t, map[string]string{".models.toml": multi})
		agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
		r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\nexit 0\n")
		if err := os.Chmod(agyBin, 0o755); err != nil {
			t.Fatal(err)
		}
		return r
	}

	t.Run("fallback to claude on quota", func(t *testing.T) {
		t.Parallel()
		r := setup(t)
		var tried []string
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			tried = append(tried, req.Argv[0])
			if req.Argv[0] == "agy" {
				return ended("quota", "rate limit", 12)
			}
			return ended("ok", "done", 99)
		}
		r.expect(r.run("z-design", "c0010", "--cli", "agy"), 0, "falling back to claude")
		if len(tried) != 2 || tried[0] != "agy" || tried[1] != "claude" {
			t.Fatalf("tried = %v, want [agy claude]", tried)
		}
		st := r.state("c0010")
		if st.Outcome != "ok" || st.CLI != "claude" || len(st.History) != 2 {
			t.Fatalf("unexpected state: %+v", st)
		}
	})

	t.Run("exhaustion across all CLIs", func(t *testing.T) {
		t.Parallel()
		r := setup(t)
		var tried []string
		r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
			tried = append(tried, req.Argv[0])
			return ended("quota", "rate limit", 5)
		}
		r.expect(r.run("z-design", "c0010", "--cli", "agy"), 1, "agy is out of quota; rerun with --cli <name> to run it on another CLI")
		if len(tried) != 2 || tried[0] != "agy" || tried[1] != "claude" {
			t.Fatalf("exhaustion tried = %v, want [agy claude]", tried)
		}
		st := r.state("c0010")
		if st.Outcome != "quota" || !strings.HasPrefix(st.Detail, "agy is out of quota") {
			t.Fatalf("exhaustion state = %+v", st)
		}
	})

	for _, nonQuota := range []modelstep.RunOutcome{"stalled", "stopped"} {
		t.Run("non-quota "+string(nonQuota)+" does not fallback", func(t *testing.T) {
			t.Parallel()
			r := setup(t)
			var tried []string
			outcome := nonQuota
			r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
				tried = append(tried, req.Argv[0])
				return ended(outcome, "halt", 5)
			}
			r.expect(r.run("z-design", "c0010", "--cli", "agy"), 1)
			if len(tried) != 1 || tried[0] != "agy" {
				t.Fatalf("%s triggered fallback: tried=%v, want [agy]", nonQuota, tried)
			}
			if got := r.state("c0010").Outcome; got != string(nonQuota) {
				t.Fatalf("%s state outcome = %q, want %q", nonQuota, got, nonQuota)
			}
		})
	}
}

func TestAwaitingStatusOutput(t *testing.T) {
	t.Parallel()
	r := newRig(t, nil)
	st := blank("R0010", r.home("R0010"))
	st.Mode, st.Step, st.Outcome, st.Detail = modeChain, "z-run", dispatch.OutcomeAwaitingApproval, "awaiting human approval for c0010"
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	r.expect(r.run("status", "R0010"), 0, "status: awaiting-approval (awaiting human approval for c0010)")

	st.Outcome, st.Detail = dispatch.OutcomeOK, "done"
	if err := save(st); err != nil {
		t.Fatal(err)
	}
	res := r.run("status", "R0010")
	r.expect(res, 0)
	if strings.Contains(res.out, "status: ") {
		t.Fatalf("ok status should not print extra status line, got %q", res.out)
	}
}

func TestDispatchSchemaRetryThenQuotaHandsOff(t *testing.T) {
	t.Parallel()
	multi := `[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agy]
xlight = { model = "gemini-helium-low" }
light = { model = "gemini-helium-medium" }
heavy = { model = "gemini-helium-high" }
ultra = { model = "gemini-helium-xhigh" }
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	r := newRig(t, map[string]string{".models.toml": multi})
	agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
	r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-helium-low\\tL\\ngemini-helium-medium\\tM\\ngemini-helium-high\\tH\\ngemini-helium-xhigh\\tX\\n'; exit 0; fi\nexit 0\n")
	if err := os.Chmod(agyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	var tried []string
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		switch len(tried) {
		case 1:
			return ended(modelstep.OutcomeSchemaEnforcementFailed, "bad schema", 10)
		case 2:
			return ended("quota", "rate limit", 12)
		default:
			return ended("ok", "done", 20)
		}
	}
	r.expect(r.run("z-design", "c0010", "--cli", "claude"), 0, "ok")
	if strings.Join(tried, ",") != "claude,claude,agy" {
		t.Fatalf("schema->quota tried %v, want [claude claude agy]", tried)
	}
	if st := r.state("c0010"); st.Outcome != "ok" || st.CLI != "agy" || len(st.History) != 3 {
		t.Fatalf("schema->quota state = %+v", st)
	}
}

func TestDispatchRefusalAndSchemaRetryMatrix(t *testing.T) {
	t.Parallel()
	multi := `[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-6", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agy]
xlight = { model = "gemini-helium-low" }
light = { model = "gemini-helium-medium" }
heavy = { model = "gemini-helium-high" }
ultra = { model = "gemini-helium-xhigh" }
[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-helium" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	installStubs := func(t *testing.T, r *rig) {
		t.Helper()
		agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
		r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-helium-low\\tL\\ngemini-helium-medium\\tM\\ngemini-helium-high\\tH\\ngemini-helium-xhigh\\tX\\n'; exit 0; fi\nexit 0\n")
		if err := os.Chmod(agyBin, 0o755); err != nil {
			t.Fatal(err)
		}
		agentBin := filepath.Join(r.main, ".cache", "bin", "agent")
		r.write(agentBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'grok-4.7 - G\\ngemini-helium - H\\ngemini-4-neon - N\\ngemini-4-carbon - C\\n'; exit 0; fi\nexit 0\n")
		if err := os.Chmod(agentBin, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name        string
		primaryCLI  string
		outcomes    []modelstep.RunOutcome
		wantCode    int
		wantOutcome string
		wantTried   string
		wantFinal   string
	}{
		{"primary claude refusal stops immediately", "claude", []modelstep.RunOutcome{modelstep.OutcomeRefusal}, 1, modelstep.OutcomeRefusal, "claude", "claude"},
		{"primary claude persistent schema caps at 2", "claude", []modelstep.RunOutcome{modelstep.OutcomeSchemaEnforcementFailed, modelstep.OutcomeSchemaEnforcementFailed, "ok"}, 1, modelstep.OutcomeSchemaEnforcementFailed, "claude,claude", "claude"},
		{"primary claude schema retries to ok", "claude", []modelstep.RunOutcome{modelstep.OutcomeSchemaEnforcementFailed, "ok"}, 0, "ok", "claude,claude", "claude"},
		{"fallback claude schema retries to ok", "agy", []modelstep.RunOutcome{"quota", modelstep.OutcomeSchemaEnforcementFailed, "ok"}, 0, "ok", "agy,claude,claude", "claude"},
		{"fallback claude refusal stops before agent", "agy", []modelstep.RunOutcome{"quota", modelstep.OutcomeRefusal, "ok"}, 1, modelstep.OutcomeRefusal, "agy,claude", "claude"},
		{"primary agy schema does not retry", "agy", []modelstep.RunOutcome{modelstep.OutcomeSchemaEnforcementFailed, "ok"}, 1, modelstep.OutcomeSchemaEnforcementFailed, "agy", "agy"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, map[string]string{".models.toml": multi})
			installStubs(t, r)
			var tried []string
			r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
				tried = append(tried, req.Argv[0])
				idx := len(tried) - 1
				if idx >= len(tc.outcomes) {
					idx = len(tc.outcomes) - 1
				}
				return ended(tc.outcomes[idx], "detail", 10)
			}
			r.expect(r.run("z-design", "c0010", "--cli", tc.primaryCLI), tc.wantCode, tc.wantOutcome)
			if got := strings.Join(tried, ","); got != tc.wantTried {
				t.Fatalf("tried = %q, want %q", got, tc.wantTried)
			}
			st := r.state("c0010")
			if st.Outcome != tc.wantOutcome || st.CLI != tc.wantFinal {
				t.Fatalf("state = %+v, want outcome=%q cli=%q", st, tc.wantOutcome, tc.wantFinal)
			}
		})
	}
}

func TestDispatchFallthroughGlobalEmpty(t *testing.T) {
	t.Parallel()
	const cfg = `
[dispatch]
auto_merge = []
stall_seconds = 60
tool_seconds = 60
fallbacks = []
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[activities.idea]
max_tokens = 5000
all = "xlight"
[activities.idea-challenge]
max_tokens = 5000
all = "light"
[activities.design]
max_tokens = 5000
all = "heavy"
[activities.design-review]
max_tokens = 5000
all = "heavy"
[activities.raft]
max_tokens = 5000
all = "heavy"
[activities.raft-review]
max_tokens = 5000
all = "heavy"
[activities.code]
max_tokens = 5000
all = "light"
[activities.final-review]
max_tokens = 5000
all = "heavy"
[activities.approve]
max_tokens = 5000
all = "heavy"
`
	r := newRig(t, map[string]string{".models.toml": cfg})
	agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
	r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\nexit 0\n")
	if err := os.Chmod(agyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	var tried []string
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		return ended("quota", "rate limit", 5)
	}
	r.expect(r.run("z-design", "c0010", "--cli", "agy"), 1, "agy is out of quota")
	if len(tried) != 1 || tried[0] != "agy" {
		t.Fatalf("global empty fallbacks tried %v, want [agy]", tried)
	}
}
