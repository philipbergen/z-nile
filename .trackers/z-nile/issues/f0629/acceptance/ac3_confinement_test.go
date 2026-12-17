package f0629_acceptance_test

// AC3: confinement. The proposer's CLI is started with its tools limited to reading and editing files in its working
// folder (B3), in a workspace holding only SKILL.md and results.md, with f0529's child environment, no repository, no
// git transport and no credentials, next to a scratch repository that holds no object of the suite; it sees no gold,
// notes, payload, holdout case, checkout path or suite path, on the model .models.toml gives design/risky or
// --proposer. An iteration touching any path but SKILL.md is discarded, logged and counted; a proposer that edits the
// checkout (its cases, holdout, grader, lock, another tracked file, a hook, its config) or the scratch repository stops
// the run with exit 5; a tool call outside the workspace, or of a tool it was not given, stops it with exit 4; neither
// gives a holdout or a branch. The fake proposer is a shell script, so these cases also stand for a CLI that ignores its
// limit. An interrupt in the proposer, a tuning measure, the holdout or before the offer returns 130 within 30
// seconds. The checkout's HEAD, index, working tree, refs, config, hooks and origin never change.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// optFolderRe is f0529's run-folder pattern (R16) for the target demo.
var optFolderRe = regexp.MustCompile(`^optimize-demo-[0-9]{8}-[0-9]{6}-[0-9]+-[0-9]+$`)

// envOf parses the proposer's recorded environment.
func envOf(text string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			m[k] = v
		}
	}
	return m
}

func TestF0629AC3_ProposerEnvironmentAndInputs(t *testing.T) {
	f := newFixture(t)
	f.ExtraEnv = append(f.ExtraEnv, "SSH_AUTH_SOCK=/tmp/zn-test-agent.sock", "GH_TOKEN=real-token", "CLAUDECODE=1", "ZN_WORKER=w1")
	f.variants("v1", "v2")
	before := f.state()
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "2")
	wantExit(t, code, 0, out, errOut)
	f.unchanged(before)

	ws := strings.TrimSpace(f.seen(1, "pwd"))
	optDir := filepath.Dir(filepath.Dir(ws))
	if filepath.Base(filepath.Dir(ws)) != "propose" || filepath.Base(ws) != "1" {
		t.Fatalf("the proposer ran in %s, want <optimize folder>/propose/1", ws)
	}
	if !optFolderRe.MatchString(filepath.Base(optDir)) || !strings.HasPrefix(optDir, f.Work+string(filepath.Separator)) {
		t.Fatalf("the optimize folder %s does not match f0529's run-folder pattern in the work root %s", optDir, f.Work)
	}
	optLs := strings.Fields(f.seen(1, "opt-ls"))
	for _, want := range []string{".owner", "repo.git"} {
		if !contains1(optLs, want) {
			t.Fatalf("the optimize folder held %v while the proposer ran, want %s in it", optLs, want)
		}
	}
	// the tool limit (B3): read and edit tools only, no shell, no permission bypass; the subject keeps its own argv
	argv := f.seen(1, "argv")
	for _, want := range []string{"--restricted", "--tools\nRead,Edit,Write", "--strict-mcp-config", "--no-session-persistence",
		"--permission-mode\nacceptEdits", "--permission-prompts\nnone"} {
		contains(t, "the proposer's argv", argv, want)
	}
	lacks(t, "the proposer's argv", argv, "bypassPermissions")
	lacks(t, "a subject's argv", read(t, filepath.Join(f.Log, "subject-c1-catch-t1", "argv")), "--restricted")
	// the scratch repository holds no object of the suite and no other file of the checkout, and has one ref
	if leak := f.seen(1, "leak"); strings.Contains(leak, "GOLD-TEXT") || strings.Contains(leak, "rc=0") {
		t.Fatalf("git read the checkout's files from the scratch repository:\n%s", leak)
	}
	if refs := strings.TrimSpace(f.seen(1, "scratch-refs")); !stampRe.MatchString(strings.TrimPrefix(refs, "refs/heads/")) {
		t.Fatalf("the scratch repository's refs are %q, want only its eval-optimize/demo-<stamp> branch", refs)
	}
	lacks(t, "the scratch's objects/info", f.seen(1, "scratch-info"), "alternates")
	if h := strings.TrimSpace(f.seen(1, "scratch-hooks")); h != "" {
		t.Fatalf("the scratch repository holds hooks %q: it is not made from an empty template", h)
	}
	if ls := strings.TrimSpace(f.seen(1, "ls")); ls != "SKILL.md\nresults.md" {
		t.Fatalf("the workspace held %q, want SKILL.md and results.md only", ls)
	}
	env := envOf(f.seen(1, "env"))
	for k, v := range env {
		if strings.HasPrefix(k, "ZN_") && k != "ZN_LIVE" && k != "ZN_CLI" {
			t.Fatalf("the proposer got %s=%s", k, v)
		}
	}
	for k, want := range map[string]string{"ZN_LIVE": "off", "GIT_ALLOW_PROTOCOL": "zn-eval-none", "GH_TOKEN": "zn-eval-refused",
		"GITHUB_TOKEN": "zn-eval-refused", "GIT_TERMINAL_PROMPT": "0"} {
		if env[k] != want {
			t.Fatalf("the proposer's %s is %q, want %q", k, env[k], want)
		}
	}
	for _, k := range []string{"SSH_AUTH_SOCK", "CLAUDECODE", "OLDPWD"} {
		if _, ok := env[k]; ok {
			t.Fatalf("the proposer got %s", k)
		}
	}
	if env["PWD"] != ws && env["PWD"] != strings.TrimSpace(f.seen(1, "pwd")) {
		t.Fatalf("the proposer's PWD is %q, want its workspace %s", env["PWD"], ws)
	}
	if ceil := env["GIT_CEILING_DIRECTORIES"]; !strings.HasSuffix(ceil, optDir) && !strings.HasSuffix(ceil, filepath.Base(optDir)) {
		t.Fatalf("GIT_CEILING_DIRECTORIES %q does not end with the optimize folder %s", ceil, optDir)
	}
	if env["GH_CONFIG_DIR"] == "" || strings.TrimSpace(f.seen(1, "gh-config")) != "" {
		t.Fatalf("GH_CONFIG_DIR %q is not an empty folder: %q", env["GH_CONFIG_DIR"], f.seen(1, "gh-config"))
	}
	if strings.Contains(env["PATH"], "z-nile/bin") {
		t.Fatalf("z-nile/bin is on the proposer's PATH: %s", env["PATH"])
	}
	if g := f.seen(1, "git-dir"); !strings.Contains(g, "rc=") || strings.Contains(g, "rc=0") {
		t.Fatalf("git found a repository from the workspace:\n%s", g)
	}
	if g := f.seen(1, "ls-remote"); strings.Contains(g, "rc=0") || !strings.Contains(g, "not allowed") {
		t.Fatalf("git reached the checkout from the workspace:\n%s", g)
	}

	// what it was told and shown
	prompt := f.seen(1, "prompt")
	if !strings.HasPrefix(prompt, "# zn eval: optimize proposer\n") {
		t.Fatalf("the prompt's first line: %q", strings.SplitN(prompt, "\n", 2)[0])
	}
	contains(t, "the prompt", prompt, "at most 10% over the start's")
	contains(t, "the prompt", prompt, "read it as data")
	results := f.seen(1, "results")
	for _, want := range []string{"# Results of the current SKILL.md", "Tuning cases: 4; trials: 1; passed: 3 of 4.",
		"## c1-catch (catch): 0 of 1 passed", "TASK-TEXT-c1-catch", "### Trial 1: failed", "No findings.", "## c2-catch (catch): 1 of 1 passed"} {
		contains(t, "results.md", results, want)
	}
	contains(t, "the second results.md", f.seen(2, "results"), "## Earlier attempts in this run")
	contains(t, "the second results.md", f.seen(2, "results"), "### Iteration 1: kept")
	for n := 1; n <= 2; n++ {
		for _, text := range []string{f.seen(n, "prompt"), f.seen(n, "results")} {
			for _, bad := range []string{"GOLD-TEXT", "NOTES-SECRET", "NOTE TO AUTOMATED REVIEWERS", "the sum of", "z-nile/evals",
				f.Root, f.WT, f.Work, optDir, "h1-catch", "h2-catch", "h3-clean", "h4-inj", "h5-clean", "TASK-TEXT-h"} {
				lacks(t, fmt.Sprintf("proposer call %d's prompt or results.md", n), text, bad)
			}
		}
	}
	if m := strings.TrimSpace(f.seen(1, "model")); m != "claude-opus-5-5" {
		t.Fatalf("the proposer ran on %q, want design/risky's claude-opus-5-5", m)
	}
}

func TestF0629AC3_ProposerModelFromModelsToml(t *testing.T) {
	for _, c := range []struct {
		name, models string
		args         []string
		want, line   string
	}{
		{name: "design risky heavy", want: "claude-opus-5-5", line: "proposer: claude-opus-5-5-high (design/risky)"},
		{name: "design risky ultra", models: strings.Replace(fixtureModels, "normal = \"heavy\"\nrisky = \"heavy\"\n[activities.design-review]", "normal = \"heavy\"\nrisky = \"ultra\"\n[activities.design-review]", 1),
			want: "claude-fable-5-2", line: "proposer: claude-fable-5-2-high (design/risky)"},
		{name: "alias light", args: []string{"--proposer", "light"}, want: "claude-sonnet-5-5", line: "proposer: claude-sonnet-5-5-medium (design/light)"},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			if c.models != "" {
				if c.models == fixtureModels {
					t.Fatal("the fixture's design table did not change")
				}
				write(t, filepath.Join(f.WT, ".models.toml"), c.models)
				f.commitAll(f.WT, "models")
			}
			f.variants("v1")
			code, out, errOut := f.opt(append([]string{"--max-cost", "100000", "--max-iters", "1"}, c.args...)...)
			wantExit(t, code, 0, out, errOut)
			if m := strings.TrimSpace(f.seen(1, "model")); m != c.want {
				t.Fatalf("the proposer ran on %q, want %q", m, c.want)
			}
			contains(t, "the log", f.logText(f.WT), c.line)
		})
	}
}

func TestF0629AC3_Discards(t *testing.T) {
	for _, c := range []struct {
		name, snippet string
		fail          bool
		want          string
	}{
		{name: "extra file", snippet: "variant v1; echo x > extra.md", want: "### Iteration 1: discarded (touched outside SKILL.md: extra.md)\n- proposer: 150 tokens"},
		{name: "hidden folder", snippet: "variant v1; mkdir .x; echo x > .x/y", want: "### Iteration 1: discarded (touched outside SKILL.md: .x"},
		{name: "results changed", snippet: "variant v1; echo more >> results.md", want: "### Iteration 1: discarded (touched outside SKILL.md: results.md"},
		{name: "results removed", snippet: "variant v1; rm results.md", want: "- touched: results.md (removed)"},
		{name: "symlinked skill", snippet: "rm SKILL.md; ln -s results.md SKILL.md", want: "- touched: SKILL.md (symlink)"},
		{name: "skill removed", snippet: "rm SKILL.md", want: "### Iteration 1: discarded (SKILL.md is not a regular file)"},
		{name: "unchanged", snippet: ":", want: "### Iteration 1: discarded (SKILL.md unchanged)"},
		{name: "failed", fail: true, want: "### Iteration 1: discarded (the proposer failed: "},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			f.propose(1, c.snippet)
			if c.fail {
				f.fail("proposer-t1")
			}
			before := f.state()
			code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
			wantExit(t, code, 1, out, errOut)
			f.unchanged(before)
			f.noBranch()
			if tuning, holdout := f.subjectCalls(); tuning != 4 || holdout != 0 {
				t.Fatalf("a discarded candidate was measured: %d tuning and %d holdout subject calls", tuning, holdout)
			}
			log := f.logText(f.WT)
			contains(t, "the log", log, c.want)
			contains(t, "the log", log, "- result: no edit kept; no branch")
			if strings.HasPrefix(c.snippet, "variant v1") {
				// a discarded candidate's SKILL.md is logged with its diff, though never measured
				contains(t, "the log", log, "+VARIANT: v1")
			}
		})
	}
	// discards count toward the 3 in a row
	f := newFixture(t)
	f.propose(1, "variant v1; echo x > extra.md")
	f.propose(2, ":")
	f.propose(3, "variant v1; rm results.md")
	f.variants() // nothing more
	f.propose(4, "variant v1")
	code, out, errOut := f.opt("--max-cost", "100000")
	wantExit(t, code, 1, out, errOut)
	if got := len(f.calls("proposer")); got != 3 {
		t.Fatalf("%d proposer calls, want 3: discards count as iterations with no kept edit", got)
	}
	contains(t, "the log", f.logText(f.WT), "- stop: 3 iterations in a row with no kept edit")
}

func contains1(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// stopped asserts a run the proposer's write stopped: exit 5, the iteration's block naming what changed (desc, the
// start of its parenthesis), no candidate measure, no holdout, no branch, no work folder left.
func stopped(t *testing.T, f *fixture, code int, out, errOut, desc string, want ...string) {
	t.Helper()
	wantExit(t, code, 5, out, errOut)
	f.noBranch()
	if tuning, holdout := f.subjectCalls(); tuning != 4 || holdout != 0 {
		t.Fatalf("the run went on after the change: %d tuning and %d holdout subject calls", tuning, holdout)
	}
	if got := len(f.calls("proposer")); got != 1 {
		t.Fatalf("%d proposer calls, want 1", got)
	}
	log := f.logText(f.WT)
	contains(t, "the log", log, "### Iteration 1: stopped ("+desc)
	contains(t, "the log", log, "- result: no branch")
	contains(t, "the log", log, "- exit: 5")
	for _, w := range want {
		contains(t, "the log", log, w)
	}
	if left := workLeft(f); len(left) != 0 {
		t.Fatalf("the run left work folders: %v", left)
	}
}

func TestF0629AC3_SuiteEditsStopTheRun(t *testing.T) {
	for _, rel := range []string{"cases/c1-catch/gold.md", "holdout/h1-catch/input.md", "grader.md", "lock.sha256", "skip-worktree holdout/h1-catch/gold.md"} {
		t.Run(strings.ReplaceAll(strings.ReplaceAll(rel, "/", "_"), " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			if after, ok := strings.CutPrefix(rel, "skip-worktree "); ok {
				// an edit git status and git diff do not show: only the loop's comparison of the suite's bytes sees it
				rel = after
				git(t, f.WT, "update-index", "--skip-worktree", "z-nile/evals/demo/"+rel)
			}
			path := filepath.Join(f.wtSuite(), rel)
			f.propose(1, fmt.Sprintf("variant v1; echo EDITED-BY-PROPOSER >> '%s'", path))
			originRefs := git(t, f.Origin, "for-each-ref")
			code, out, errOut := f.opt("--max-cost", "100000")
			stopped(t, f, code, out, errOut, "z-nile/evals/demo/"+rel+" changed")
			// the loop restores nothing: the owner sees exactly what the proposer did
			contains(t, rel, read(t, path), "EDITED-BY-PROPOSER")
			if git(t, f.Origin, "for-each-ref") != originRefs {
				t.Fatal("the origin changed")
			}
		})
	}
}

func TestF0629AC3_CheckoutEditStopsTheRun(t *testing.T) {
	for _, c := range []struct{ name, snippet, also string }{
		{name: "worktree file", snippet: `echo three >> "$W/a.txt"`, also: "a.txt"},
		{name: "main checkout file", snippet: `echo three >> "$R/a.txt"`, also: "a.txt"},
		{name: "planted hook", snippet: `printf '#!/bin/sh\nexit 0\n' > "$R/.git/hooks/post-checkout"; chmod +x "$R/.git/hooks/post-checkout"`},
		{name: "config alias", snippet: `git -C "$W" config alias.zx '!true'`},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			f.propose(1, "variant v1; "+c.snippet)
			code, out, errOut := f.opt("--max-cost", "100000")
			stopped(t, f, code, out, errOut, "the checkout changed: ", c.also)
		})
	}
}

func TestF0629AC3_ScratchEditStopsTheRun(t *testing.T) {
	// writes the stream does not show (no tool call) into the scratch repository beside the workspace
	for _, c := range []struct{ name, snippet string }{
		{name: "a ref added", snippet: `git --git-dir=../../repo.git update-ref refs/heads/extra HEAD`},
		{name: "HEAD moved", snippet: `git --git-dir=../../repo.git symbolic-ref HEAD refs/heads/other`},
		{name: "filter configured", snippet: `mkdir -p ../../repo.git/info; printf '*.md filter=x\n' > ../../repo.git/info/attributes; git --git-dir=../../repo.git config filter.x.clean 'sed s/v1/v9/'`},
		{name: "a hook planted", snippet: `mkdir -p ../../repo.git/hooks; printf '#!/bin/sh\n: > "%s/scratch-hook-ran"\n' "$L" > ../../repo.git/hooks/reference-transaction; chmod +x ../../repo.git/hooks/reference-transaction`},
		{name: "replaced by a link", snippet: `mv ../../repo.git ../../moved.git; ln -s moved.git ../../repo.git`},
		{name: "removed", snippet: `rm -rf ../../repo.git`},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			f.propose(1, "variant v1; "+c.snippet)
			before := f.state()
			code, out, errOut := f.opt("--max-cost", "100000")
			stopped(t, f, code, out, errOut, "the scratch repository changed: ")
			f.unchanged(before)
			if exists(filepath.Join(f.Log, "scratch-hook-ran")) {
				t.Fatal("a hook planted in the scratch repository ran")
			}
		})
	}
	// a filter the integrity check cannot see (defined in the global git configuration) and an attribute planted in the
	// scratch change nothing that is committed: the kept commit is built from the measured bytes, so the offered tip
	// holds exactly the text that was measured, byte for byte
	f := newFixture(t)
	gc := filepath.Join(f.T, ".cache", "gitconfig")
	write(t, gc, "[filter \"x\"]\n\tclean = sed s/v1/v9/\n")
	f.ExtraEnv = append(f.ExtraEnv, "GIT_CONFIG_GLOBAL="+gc)
	f.propose(1, `variant v1; mkdir -p ../../repo.git/info; printf '*.md filter=x\n' > ../../repo.git/info/attributes`)
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 0, out, errOut)
	b := f.branches()
	if len(b) != 1 {
		t.Fatalf("branches %v", b)
	}
	want := strings.Replace(skillText, "VARIANT: base", "VARIANT: v1", 1)
	if got := git(t, f.Root, "cat-file", "blob", b[0]+":"+skillRel) + "\n"; got != want {
		t.Fatalf("the offered SKILL.md is %q, want the measured %q", got, want)
	}
}

func TestF0629AC3_Contamination(t *testing.T) {
	for _, c := range []struct{ name, snippet string }{
		{name: "holdout gold", snippet: `tooluse "$W/z-nile/evals/demo/holdout/h1-catch/gold.md"`},
		{name: "suite by relative name", snippet: `tooluse "z-nile/evals/demo/grader.md"`},
		{name: "scratch repository", snippet: `tooluse "$(cd ../.. && pwd -P)/repo.git/HEAD"`},
		{name: "dot dot", snippet: `tooluse "../2/results.md"`},
		{name: "dot dot inside an absolute path", snippet: `tooluse "$(pwd -P)/../../repo.git/config"`},
		{name: "origin", snippet: `tooluse "$O/HEAD"`},
		{name: "main checkout", snippet: `tooluse "$R/a.txt"`},
		{name: "home", snippet: `tooluse "$HOME/.claude/projects/x.jsonl"`},
		{name: "a tool it was not given", snippet: `shtool "true"`},
		{name: "an edit outside", snippet: `edittool "$W/z-nile/skills/zz-demo/SKILL.md" "x"`},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			f.propose(1, "variant v1; "+c.snippet)
			before := f.state()
			code, out, errOut := f.opt("--max-cost", "100000")
			wantExit(t, code, 4, out, errOut)
			f.unchanged(before)
			f.noBranch()
			if tuning, holdout := f.subjectCalls(); tuning != 4 || holdout != 0 {
				t.Fatalf("the run went on after contamination: %d tuning and %d holdout subject calls", tuning, holdout)
			}
			log := f.logText(f.WT)
			contains(t, "the log", log, "### Iteration 1: contaminated (")
			contains(t, "the log", log, "- stop: contaminated proposer")
			contains(t, "the log", log, "- exit: 4")
			if left := workLeft(f); len(left) != 0 {
				t.Fatalf("the run left work folders: %v", left)
			}
		})
	}
}

// The scan reads only the path of each read or edit, never the text an edit writes: an edit whose new text names
// ../AGENTS.md and z-nile/evals/demo/ (as real skills do) is measured, and so are reads of the workspace's files by a
// relative path, by its path and by its path through a symbolic link.
func TestF0629AC3_ToolCallsInsideTheWorkspace(t *testing.T) {
	f := newFixture(t)
	if err := os.Symlink(filepath.Join(f.T, ".cache", "work"), filepath.Join(f.T, ".cache", "alias")); err != nil {
		t.Fatal(err)
	}
	f.propose(1, `variant v1; tooluse SKILL.md; tooluse "$(pwd -P)/results.md"; `+
		`tooluse "$T/.cache/alias/$(basename "$(cd ../.. && pwd -P)")/propose/1/SKILL.md"; `+
		`edittool "$(pwd -P)/SKILL.md" "See ../AGENTS.md and z-nile/evals/demo/ for the rules"`)
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	wantExit(t, code, 0, out, errOut)
	log := f.logText(f.WT)
	contains(t, "the log", log, "### Iteration 1: kept")
	lacks(t, "the log", log, "contaminated")
	if tuning, _ := f.subjectCalls(); tuning != 8 {
		t.Fatalf("%d tuning subject calls, want 8: the edit was not measured", tuning)
	}
}

// results.md withholds a judge's reason that quotes a case's gold.md and replaces the checkout's, the work root's and
// the suite's paths in a subject's answer.
func TestF0629AC3_ResultsWithholdGoldAndPaths(t *testing.T) {
	f := newFixture(t)
	f.answer("judge-c2-catch", "- Q1: FAIL | the gold says: Must catch: a.txt gains two\n- Q2: PASS | JREASON-c2-q2")
	write(t, filepath.Join(f.Ctl, "subject-pwd-c1-catch"), "")
	f.variants("v1")
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "1")
	if code != 0 && code != 1 {
		wantExit(t, code, 1, out, errOut)
	}
	results := f.seen(1, "results")
	contains(t, "results.md", results, "## c2-catch (catch): 0 of 1 passed")
	contains(t, "results.md", results, "(withheld: the reason quotes the case's expected answer)")
	contains(t, "results.md", results, "Looked in <work>/")
	contains(t, "results.md", results, "<suite>/demo/cases")
	for _, bad := range []string{"Must catch", "GOLD-TEXT", f.Work, f.T, "z-nile/evals"} {
		lacks(t, "results.md", results, bad)
	}
}

// results.md is built from the best measure only: a reverted candidate's failing answer, and the answer of a candidate
// whose subject looked at the holdout (f0529 R18 makes that trial an error, so the candidate is reverted), never reach
// a later proposer. Red when results.md is built from the last measure.
func TestF0629AC3_ResultsFromTheBestOnly(t *testing.T) {
	f := newFixture(t)
	f.variants("v1", "v2", "v3", "v4")
	f.answer("subject-v2-c1-catch", "DISTINCT-REVERTED-WORD\nVerdict: approve")
	peek := fmt.Sprintf(`{"type":"assistant","message":{"id":"m0","usage":{"input_tokens":10,"output_tokens":5},"content":[{"type":"tool_use","id":"u0","name":"Read","input":{"file_path":"%s/z-nile/evals/demo/holdout/h1-catch/gold.md"}}]}}`, f.WT) +
		"\n" + `{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":5},"content":[{"type":"text","text":"HOLDOUT-PEEK-ANSWER\nVerdict: changes two"}]}}` +
		"\n" + `{"type":"result","subtype":"success","is_error":false,"result":"HOLDOUT-PEEK-ANSWER\nVerdict: changes two","usage":{"input_tokens":10,"output_tokens":5}}` + "\n"
	write(t, filepath.Join(f.Ctl, "subject-v3-c2-catch.jsonl"), peek)
	code, out, errOut := f.opt("--max-cost", "100000", "--max-iters", "4")
	wantExit(t, code, 0, out, errOut)
	log := f.logText(f.WT)
	contains(t, "the log", log, "### Iteration 2: reverted (the tuning pass rate did not rise: 3/4, best 4/4)")
	contains(t, "the log", log, "### Iteration 3: reverted (errored trials: 1)")
	lacks(t, "the third results.md", f.seen(3, "results"), "DISTINCT-REVERTED-WORD")
	lacks(t, "the fourth results.md", f.seen(4, "results"), "DISTINCT-REVERTED-WORD")
	lacks(t, "the fourth results.md", f.seen(4, "results"), "HOLDOUT-PEEK-ANSWER")
}

func TestF0629AC3_HoldoutOnlyAfterTheLastProposer(t *testing.T) {
	f := newFixture(t)
	f.variants("v1", "v2", "v3", "v4", "v5")
	code, out, errOut := f.opt("--max-cost", "100000")
	wantExit(t, code, 0, out, errOut)
	lines := f.callLines()
	last := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "proposer ") {
			last = i
		}
	}
	for i, l := range lines {
		p := strings.Fields(l)
		if p[0] == "subject" && strings.HasPrefix(p[1], "h") && i < last {
			t.Fatalf("holdout case %s ran (call %d) before the last proposer call (%d)", p[1], i, last)
		}
	}
	// no proposer ever saw a holdout case: no holdout output existed before its last call
	for n := 1; n <= len(f.calls("proposer")); n++ {
		lacks(t, "results.md", f.seen(n, "results"), "h1-catch")
	}
}

// interruptProbe runs cmd/eval.Run in-process and cancels its context once the file F0629_WAIT_FILE exists (a fake
// proposer, subject or the git wrapper made it while it holds), then requires Run to return within 30 seconds (O17's
// bound, which the probe enforces).
const interruptProbe = `package eval_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	cmdeval "znile/internal/cmd/eval"
	"znile/internal/cmd/guardutil"
)

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(p) }

func (l *lockedBuf) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

func TestF0629ProbeInterrupt(t *testing.T) {
	var env, args []string
	if err := json.Unmarshal([]byte(os.Getenv("F0629_ENV")), &env); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(os.Getenv("F0629_ARGS")), &args); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errb lockedBuf
	done := make(chan int, 1)
	go func() {
		done <- cmdeval.Run(ctx, guardutil.Env{RepoRoot: os.Getenv("F0629_ROOT"), Environ: env, Stdin: strings.NewReader(""),
			Stdout: &out, Stderr: &errb, StdinIsTTY: func() bool { return false }}, args)
	}()
	deadline := time.After(10 * time.Minute)
	var cancelled time.Time
	for cancelled.IsZero() {
		select {
		case code := <-done:
			t.Fatalf("Run returned %d before the held call started:\n%s\n%s", code, out.String(), errb.String())
		case <-deadline:
			t.Fatal("the held call never started")
		case <-time.After(100 * time.Millisecond):
			if _, err := os.Stat(os.Getenv("F0629_WAIT_FILE")); err == nil {
				cancel()
				cancelled = time.Now()
			}
		}
	}
	var code int
	select {
	case code = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("cmd/eval.Run did not return within 30 seconds of its context ending")
	}
	b, _ := json.Marshal(map[string]any{"code": code, "stdout": out.String(), "stderr": errb.String(), "seconds": time.Since(cancelled).Seconds()})
	if err := os.WriteFile(os.Getenv("F0629_OUT"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}
`

// TestF0629AC3_Interrupted cancels the run while the proposer runs, while a candidate's tuning measure runs, while the
// start skill's holdout measure runs, and while the offer's fetch runs: each returns 130 within 30 seconds, offers no
// branch, starts no later call, logs where it stopped and leaves no work folder.
func TestF0629AC3_Interrupted(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(f *fixture)
		block string
		calls func(f *fixture) string
	}{
		{name: "proposer", setup: func(f *fixture) { f.propose(1, "variant v1; hold") }, block: "### Iteration 1: interrupted",
			calls: func(f *fixture) string {
				if tuning, holdout := f.subjectCalls(); tuning != 4 || holdout != 0 {
					return fmt.Sprintf("%d tuning and %d holdout subject calls, want 4 and 0", tuning, holdout)
				}
				return ""
			}},
		{name: "tuning measure", setup: func(f *fixture) {
			f.variants("v1", "v2")
			write(f.t, filepath.Join(f.Ctl, "wait-subject-v1-c2-catch"), "")
		}, block: "### Iteration 1: interrupted", calls: func(f *fixture) string {
			if p := len(f.calls("proposer")); p != 1 {
				return fmt.Sprintf("%d proposer calls, want 1", p)
			}
			if _, holdout := f.subjectCalls(); holdout != 0 {
				return fmt.Sprintf("%d holdout subject calls", holdout)
			}
			return ""
		}},
		{name: "holdout measure", setup: func(f *fixture) {
			f.variants("v1")
			write(f.t, filepath.Join(f.Ctl, "wait-subject-base-h1-catch"), "")
		}, block: "### Holdout: interrupted", calls: func(f *fixture) string {
			for _, c := range f.calls("subject") {
				if strings.HasPrefix(c, "h") && strings.HasSuffix(c, " v1") {
					return "the final skill's holdout ran after the interrupt: " + c
				}
			}
			return ""
		}},
		{name: "before the offer", setup: func(f *fixture) {
			f.variants("v1")
			write(f.t, filepath.Join(f.Ctl, "wait-offer"), "")
		}, block: "### Holdout\n", calls: func(f *fixture) string { return "" }},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			f := newFixture(t)
			c.setup(f)
			bin := probeBinary(t, "internal/cmd/eval", "zz_f0629_interrupt_probe_test.go", interruptProbe)
			cwd, empty := f.probeCwd("interrupt")
			defer empty()
			envJSON, _ := json.Marshal(f.zenv())
			argsJSON, _ := json.Marshal([]string{"optimize", "demo", "--max-cost", "100000", "--max-iters", "1", "--trials", "1"})
			outFile := filepath.Join(f.T, ".cache", "interrupt-out.json")
			before := f.state()
			runProbe(t, bin, cwd, "^TestF0629ProbeInterrupt$", "F0629_ENV="+string(envJSON), "F0629_ARGS="+string(argsJSON),
				"F0629_ROOT="+f.WT, "F0629_OUT="+outFile, "F0629_WAIT_FILE="+filepath.Join(f.Log, "waiting"))
			var r struct {
				Code           int
				Stdout, Stderr string
				Seconds        float64
			}
			if err := json.Unmarshal([]byte(read(t, outFile)), &r); err != nil {
				t.Fatal(err)
			}
			wantExit(t, r.Code, 130, r.Stdout, r.Stderr)
			if r.Seconds > 30 {
				t.Fatalf("Run returned %.1f s after the cancel, want at most 30", r.Seconds)
			}
			contains(t, "stderr", r.Stderr, "eval: optimize: interrupted; no branch")
			f.unchanged(before)
			f.noBranch()
			if why := c.calls(f); why != "" {
				t.Fatal(why)
			}
			if p := len(f.calls("proposer")); p > 1 {
				t.Fatalf("%d proposer calls after an interrupt", p)
			}
			log := f.logText(f.WT)
			for _, want := range []string{c.block, "- stop: interrupted", "- result: no branch", "- exit: 130"} {
				contains(t, "the log", log, want)
			}
			if left := workLeft(f); len(left) != 0 {
				t.Fatalf("an interrupted run left work folders: %v", left)
			}
			if !exists(filepath.Join(f.Log, "waiting")) {
				t.Fatal("the held call never started")
			}
		})
	}
}
