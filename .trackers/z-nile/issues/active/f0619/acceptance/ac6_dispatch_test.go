package f0619accept

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	dispatchcmd "znile/internal/cmd/dispatch"
	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/modelstep"
)

// AC6: the run gate stays a human's unless auto_merge names "run"; with "run" named it lands only a green, mergeable,
// judged pull request whose head is known, pinned to that head, and stops at the gate (exit 4) with the reason otherwise.
func TestAC6RunGateDecision(t *testing.T) {
	raft := func(autoMerge []string, change func(*dispatch.PR)) dispatch.Facts {
		pr := dispatch.PR{Number: 9, State: "OPEN", Green: true, Mergeable: true, Head: "abc"}
		if change != nil {
			change(&pr)
		}
		return dispatch.Facts{ID: "R0010", Kind: "raft", Where: "active", Status: "active", AutoMerge: autoMerge, PR: &pr}
	}
	all := []string{dispatch.GatePrep, dispatch.GateRaft, dispatch.GateRun}
	if got := dispatch.Next(raft([]string{dispatch.GatePrep, dispatch.GateRaft}, nil)); got.Kind != dispatch.ActionKindStop || got.Code != dispatch.ExitGate || got.Gate != dispatch.GateRun || !strings.Contains(got.Why, "human") {
		t.Fatalf("without run in auto_merge the run gate is a human's: %+v", got)
	}
	want := dispatch.Action{Kind: dispatch.ActionKindMerge, Gate: dispatch.GateRun, PR: 9, Target: "R0010", Head: "abc"}
	if got := dispatch.Next(raft(all, nil)); got != want {
		t.Fatalf("with run in auto_merge a green, mergeable run PR lands pinned to its head: got %+v, want %+v", got, want)
	}
	// a layer's pull request stays a draft (`./zn start` opens it so and nothing makes it ready): after z-code ended ok the
	// draft top layer is the run gate; before, the chain runs z-code
	draft := func(autoMerge []string, last *dispatch.LastStep) dispatch.Facts {
		f := raft(autoMerge, func(p *dispatch.PR) { p.Draft = true })
		f.Last = last
		return f
	}
	ran := &dispatch.LastStep{Step: "z-run", Outcome: dispatch.OutcomeOK}
	if got := dispatch.Next(draft(all, ran)); got != want {
		t.Fatalf("after z-code, a draft top-layer PR with run in auto_merge lands pinned to its head: got %+v, want %+v", got, want)
	}
	if got := dispatch.Next(draft([]string{dispatch.GatePrep, dispatch.GateRaft}, ran)); got.Kind != dispatch.ActionKindStop || got.Code != dispatch.ExitGate || !strings.Contains(got.Why, "human") {
		t.Fatalf("after z-code, a draft top-layer PR without run in auto_merge is a human's: %+v", got)
	}
	if got := dispatch.Next(draft(all, nil)); got.Kind != dispatch.ActionKindStep || got.Step != "z-run" {
		t.Fatalf("a draft top-layer PR before z-code ran gets z-code: %+v", got)
	}
	for _, c := range []struct {
		name   string
		change func(*dispatch.PR)
		why    string
	}{
		{"red", func(p *dispatch.PR) { p.Green = false }, "green CI"},
		{"unmergeable", func(p *dispatch.PR) { p.Mergeable = false }, "not mergeable"},
		{"judged", func(p *dispatch.PR) { p.Judged = "a layer moved" }, "a layer moved"},
		{"headless", func(p *dispatch.PR) { p.Head = "" }, "head commit is unknown"},
	} {
		got := dispatch.Next(raft(all, c.change))
		if got.Kind != dispatch.ActionKindStop || got.Code != dispatch.ExitGate || got.Gate != dispatch.GateRun || !strings.Contains(got.Why, c.why) {
			t.Fatalf("%s: want a stop at the run gate naming %q, got %+v", c.name, c.why, got)
		}
	}
}

// AC6: .models.toml may name "run" in auto_merge; any other gate name is refused, naming the three it may hold.
func TestAC6ModelsAcceptRun(t *testing.T) {
	layer, err := guardutil.Parse("[dispatch]\nauto_merge = [\"prep\", \"raft\", \"run\"]\n", "fixture.models.toml")
	if err != nil {
		t.Fatalf("auto_merge naming run is refused: %v", err)
	}
	if got := layer.Settings["autoMerge"]; !reflect.DeepEqual(got, []string{"prep", "raft", "run"}) {
		t.Fatalf("auto_merge read as %v", got)
	}
	_, err = guardutil.Parse("[dispatch]\nauto_merge = [\"deploy\"]\n", "fixture.models.toml")
	if err == nil || !strings.Contains(err.Error(), "prep, raft, run") {
		t.Fatalf("an unknown gate must be refused naming prep, raft, run: %v", err)
	}
}

// AC6: `zn done --match-head <sha>` lands only when the raft's top layer is that commit (the dispatcher's pin on the head
// it judged): another head is refused with nothing changed, the judged one lands.
func TestAC6MatchHeadPinsTheLanding(t *testing.T) {
	f := newFixture(t, raftSpec{K: 1})
	before := f.originMain()
	r := f.done(1, nil, "--match-head", "1111111111111111111111111111111111111111")
	if r.Code == 0 || f.originMain() != before || !contains(r.Stdout+r.Stderr, "1111111111111111111111111111111111111111") {
		t.Fatalf("a head that is not the top layer must be refused, naming it: %+v", r)
	}
	f.rolledBack(1)
	if r := f.done(1, nil, "--match-head", f.tips[1]); r.Code != 0 || !contains(r.Stdout, "landed R0001") {
		t.Fatalf("the judged head must land: %+v", r)
	}
	// a pinned landing is a landing nobody types: a member with a guess and no approval is refused on the direct path too
	// (the fixture's ZN_LIVE=off), naming the member and how to approve it
	g := newFixture(t, raftSpec{K: 2, Guesses: "# guesses\n- G1 (design, 2026-12-15): how to do it Chose: this way Why: because\n"})
	before = g.originMain()
	r = g.done(2, nil, "--match-head", g.tips[2])
	if r.Code == 0 || g.originMain() != before || !contains(r.Stdout+r.Stderr, "c0002") || !contains(r.Stdout+r.Stderr, "./zn approve c0002") {
		t.Fatalf("a pinned landing of an unapproved guess must be refused, naming the member and ./zn approve: %+v", r)
	}
	g.rolledBack(2)
}

// modelsText is a whole .models.toml the dispatcher reads (as its own tests' rig has it), with auto_merge as given.
func modelsText(autoMerge string) string {
	return "[dispatch]\nauto_merge = " + autoMerge + "\nstall_seconds = 60\ntool_seconds = 60\n" +
		"[clis.claude]\nlight = { model = \"claude-light\", effort = \"medium\" }\nheavy = { model = \"claude-heavy\", effort = \"high\" }\n" +
		"[activities.idea]\nmax_tokens = 500000\nall = \"light\"\n[activities.idea-challenge]\nmax_tokens = 500000\nall = \"light\"\n" +
		"[activities.design]\nmax_tokens = 5000\nall = \"heavy\"\n[activities.design-review]\nmax_tokens = 500000\nall = \"heavy\"\n" +
		"[activities.raft]\nmax_tokens = 500000\nall = \"heavy\"\n[activities.raft-review]\nmax_tokens = 500000\nall = \"heavy\"\n" +
		"[activities.code]\nmax_tokens = 500000\nall = \"heavy\"\n[activities.final-review]\nmax_tokens = 500000\nall = \"heavy\"\n" +
		"[activities.approve]\nmax_tokens = 500000\nall = \"heavy\"\n" +
		"[rounds]\nidea = 1\ndesign = { easy = 1, normal = 2, risky = 3 }\ncode = { easy = 1, normal = 2, risky = 3 }\n"
}

// znScript is the checkout's ./zn as far as the dispatcher calls it here: done is this test binary's real `zn done`
// (TestHelperDone, with the gate on), sync fast-forwards main, anything else succeeds; every call is in the events log.
// With $F0619_GATE_DIR/done-exits-1 present, the first `zn done` runs the real one and then exits 1 whatever it did (a
// landing whose after-steps failed, or a process killed after its push).
func znScript(t *testing.T) string {
	t.Helper()
	bin, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return "#!/usr/bin/env bash\necho \"zn $*\" >> \"$F0619_EVENTS\"\ncase \"$1\" in\n" +
		"done) shift; args=\"$(printf '%s\\t' \"$@\")\"; export F0619_HELPER_DONE=1 F0619_HELPER_ARGS=\"${args%$'\\t'}\" PICKMAN_DONE_GATE=1\n" +
		"  if [[ -f \"$F0619_GATE_DIR/done-exits-1\" && ! -f \"$F0619_GATE_DIR/done-exited-1\" ]]; then\n" +
		"    : > \"$F0619_GATE_DIR/done-exited-1\"; '" + bin + "' -test.run='^TestHelperDone$' -test.count=1; echo 'zn done: after-landing step failed (fixture)' >&2; exit 1\n" +
		"  fi\n" +
		"  exec '" + bin + "' -test.run='^TestHelperDone$' -test.count=1 ;;\n" +
		"sync) git fetch -q origin && git merge -q --ff-only origin/main ;;\n" +
		"*) exit 0 ;;\nesac\n"
}

// dispatchRun is `./zn dispatch R0001 --cli claude` in the fixture's main clone after its z-code step ended ok (the run's
// state.json says so, as a dispatcher that ran z-code leaves it), with origin on GitHub (the fake gh, whose `pr view` of
// raft 1's top layer, and of no other branch, reports pull request #9 open, green, mergeable and a draft, as `./zn start`
// leaves a layer's pull request, with head), .models.toml on origin's main naming autoMerge, and ./zn as znScript in the
// main clone and raft 1's worktree. No model step may start.
func (f *fixture) dispatchRun(autoMerge, head string) (int, string) {
	f.t.Helper()
	f.elsewhere(map[string]string{".models.toml": modelsText(autoMerge)}, "models")
	f.git(f.main, "fetch", "-q", "origin")
	f.git(f.main, "merge", "-q", "--ff-only", "origin/main")
	f.onGitHub()
	exclude := filepath.Join(f.git(f.main, "rev-parse", "--git-common-dir"), "info", "exclude")
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(f.main, exclude)
	}
	writeFile(f.t, exclude, "/zn\n/.cache/\n", 0o644)
	home := filepath.Join(f.main, ".cache", "dispatch", "R0001")
	writeFile(f.t, filepath.Join(home, "state.json"), fmt.Sprintf(`{"dir":%q,"history":[{"cli":"claude","detail":"","minutes":1,"model":"claude-heavy","outcome":"ok","runtime":"claude-cli","step":"z-run","tokens":100}],"id":"R0001","merged":[],"mode":"chain","outcome":"ok","pending":[],"pushed":[],"step":"z-run"}`+"\n", home), 0o644)
	for _, dir := range []string{f.main, f.wt[1]} {
		if _, err := os.Stat(dir); err == nil {
			writeFile(f.t, filepath.Join(dir, "zn"), znScript(f.t), 0o755)
		}
	}
	view := filepath.Join(f.base, "view.json")
	writeFile(f.t, view, fmt.Sprintf(`{"number":9,"state":"OPEN","isDraft":true,"mergeable":"MERGEABLE","statusCheckRollup":[{"conclusion":"SUCCESS"}],"headRefOid":%q}`, head), 0o644)
	writeFile(f.t, filepath.Join(f.bin, "claude"), "#!/bin/sh\nexit 0\n", 0o755)
	writeFile(f.t, filepath.Join(f.base, "token"), "agent-token\n", 0o600)
	env := f.env
	for k, v := range map[string]string{"F0619_GH_VIEW": view, "F0619_GH_VIEW_BRANCH": f.rafts[1].topLayer(), "ZN_AGENT_TOKEN_FILE": filepath.Join(f.base, "token"), "ZN_DISPATCH": "",
		"ZN_DISPATCH_DIR": "", "ZN_DISPATCH_CLI": "", "ZN_CLI": "", "ZN_PUBLISH_BROKER": "", "ZN_PUBLISH_TOKEN": ""} {
		env = setEnv(env, k, v)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	var out bytes.Buffer
	code := dispatchcmd.Run(ctx, guardutil.Env{RepoRoot: f.main, Environ: env, Stdout: &out, Stderr: &out}, []string{"R0001", "--cli", "claude"}, dispatchcmd.Deps{
		GH: filepath.Join(f.bin, "gh"),
		Drive: func(_ context.Context, req modelstep.RunRequest) (modelstep.RunResult, string) {
			f.t.Errorf("a model step was started: %v", req.Argv)
			return modelstep.RunResult{Outcome: "fail", Detail: "no model step in this case"}, ""
		},
		Kill: func(int) {},
	})
	return code, out.String()
}

// AC6: after z-code, the dispatcher finds the run pull request on the raft's top layer (a draft, as every layer's is) and
// lands it only through `./zn done <R-id> --match-head <head>` in the worktree on that layer, never through `gh pr
// merge`: a clean raft lands as its bind, also with two layers; a `zn done` that landed and then exited 1 is finished, not
// reported refused; a raft done refuses, a layer that moved past the judged head, no worktree on the top layer, or
// auto_merge without run stop at exit 4 with main unchanged.
func TestAC6DispatcherLandsTheRunThroughDone(t *testing.T) {
	cases := []struct {
		name      string
		spec      raftSpec
		autoMerge string
		prep      func(f *fixture)
		code      int
		words     []string
	}{
		{"a clean raft lands", raftSpec{K: 1}, `["prep", "raft", "run"]`, nil, dispatch.ExitDone, nil},
		{"a two-layer raft lands from its top layer", raftSpec{K: 1, TwoLayers: true}, `["prep", "raft", "run"]`, nil, dispatch.ExitDone, nil},
		{"a landing whose done then failed is finished", raftSpec{K: 1}, `["prep", "raft", "run"]`, func(f *fixture) {
			writeFile(f.t, filepath.Join(f.gateDir, "done-exits-1"), "", 0o644)
		}, dispatch.ExitDone, []string{"bound"}},
		{"done refuses", raftSpec{K: 1, RaftSh: "#!/usr/bin/env bash\nexit 1\n"}, `["prep", "raft", "run"]`, nil, dispatch.ExitGate,
			[]string{"./zn done R0001 --match-head"}},
		{"a layer moved", raftSpec{K: 1}, `["prep", "raft", "run"]`, func(f *fixture) {
			other := filepath.Join(f.base, "mover")
			f.git(f.base, "clone", "-q", "-b", f.rafts[1].topLayer(), f.origin, other)
			f.git(other, "commit", "-q", "--allow-empty", "-m", "a later commit on the layer")
			f.git(other, "push", "-q", "origin", "HEAD:"+f.rafts[1].topLayer())
		}, dispatch.ExitGate, []string{"R0001/1/c0001"}},
		{"no worktree", raftSpec{K: 1}, `["prep", "raft", "run"]`, func(f *fixture) {
			f.git(f.main, "worktree", "remove", "--force", f.wt[1])
			delete(f.wt, 1)
		}, dispatch.ExitGate, []string{"no worktree"}},
		{"run not named", raftSpec{K: 1}, `["prep", "raft"]`, nil, dispatch.ExitGate, []string{"human"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t, c.spec)
			if c.prep != nil {
				c.prep(f)
			}
			code, out := f.dispatchRun(c.autoMerge, f.tips[1])
			events := strings.Join(lines(f.events), "\n")
			if code != c.code {
				t.Fatalf("exit %d, want %d:\n%s\nevents:\n%s", code, c.code, out, events)
			}
			for _, w := range c.words {
				if !contains(out, w) {
					t.Fatalf("%q was not said:\n%s", w, out)
				}
			}
			if contains(events, "gh pr merge") {
				t.Fatalf("the dispatcher merged the run pull request on GitHub:\n%s", events)
			}
			b := f.bindOf("R0001")
			if c.code != dispatch.ExitDone {
				if b != "" {
					t.Fatalf("a stopped run landed %s", b)
				}
				return
			}
			if !contains(events, "zn done R0001 --match-head "+f.tips[1]) {
				t.Fatalf("the run was not landed by ./zn done R0001 --match-head <head>:\n%s", events)
			}
			if f.marked("done-exits-1") {
				if contains(out, "refused") || !contains(events, "zn done R0001\n") && !strings.HasSuffix(events, "zn done R0001") {
					t.Fatalf("a landing whose done exited 1 must be finished by a second ./zn done R0001, never reported refused:\n%s\nevents:\n%s", out, events)
				}
			}
			if f.originMain() != b || len(f.parents(b)) != 2 || f.parents(b)[1] != f.tips[1] {
				t.Fatalf("origin's main must be R0001's bind with the judged head as second parent: main %s bind %s parents %v", f.originMain(), b, f.parents(b))
			}
			if prov := f.git(f.origin, "show", b+":.trackers/pickman/issues/done/c0001/provenance.md"); !contains(prov, "delivered") {
				t.Fatalf("no delivered row:\n%s", prov)
			}
		})
	}
}
