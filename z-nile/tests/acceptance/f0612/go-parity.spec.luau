--!strict
-- f0612 AC5: Go port parity for FallbackSpecs, VetBindCommit, dispatch quota fallback + vetMain,
-- and idea quota fallback. Copies z-nile/go into .cache/f0612-go-parity and runs go test there.
-- Requires only @lune/* and @tests/lib/* (z-design rule).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0612-go-parity`

local GUARDUTIL_TEST = [==[
package guardutil_test

import (
	"testing"

	"znile/internal/cmd/guardutil"
)

const f0612ModelsTOML = `
[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high" }

[clis.grok]
light = { model = "grok-4.7", effort = "high" }

[clis.agent]
xlight = { model = "grok-4.7" }
light = { model = "gemini-4-neon" }
heavy = { model = "gemini-4-neon" }
ultra = { model = "gemini-4-carbon" }
max_calls = 200
max_minutes = 240

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 5000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 5000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 5000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 5000
all = "heavy"
`

func TestF0612GuardutilFallbackSpecs(t *testing.T) {
	layer, err := guardutil.Parse(f0612ModelsTOML, ".models.toml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	layers := []guardutil.ModelsLayer{layer}

	// agy design/normal (heavy): siblings delivering heavy in CLIs order are claude, agent (grok lacks heavy).
	got, err := guardutil.FallbackSpecs(layers, "agy", "design", "normal", nil)
	if err != nil {
		t.Fatalf("FallbackSpecs design: %v", err)
	}
	if len(got) != 2 || got[0].CLI != "claude" || got[1].CLI != "agent" {
		t.Fatalf("design fallbacks = %+v, want [claude, agent]", got)
	}

	// claude design-review/normal (heavy) with writer gemini-4-neon-high: agy (carbon-medium, diff family) precedes agent (neon, same family).
	rev, err := guardutil.FallbackSpecs(layers, "claude", "design-review", "normal", []string{"gemini-4-neon-high"})
	if err != nil {
		t.Fatalf("FallbackSpecs review: %v", err)
	}
	if len(rev) != 2 || rev[0].CLI != "agy" || rev[0].SameAsAuthor || rev[1].CLI != "agent" || !rev[1].SameAsAuthor {
		t.Fatalf("review fallbacks = %+v, want [agy(same=false), agent(same=true)]", rev)
	}
}
]==]

local BINDVET_TEST = [==[
package trackerstate_test

import (
	"testing"

	"znile/internal/trackerstate"
)

func TestF0612TrackerstateParseBindMessage(t *testing.T) {
	msg := "R0302: bind c0609, c0610\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0302/trace.md\n\nIssue: c0609 +10/-2 0.1m deliver 100 tokens gemini-4-neon-medium\nSession: claude unmeasured; agy tokens=100 in=80 out=20\nCo-authored-by: Phil <phil@example.invalid>\n"
	parsed, ok := trackerstate.ParseBindMessage(msg)
	if !ok {
		t.Fatalf("expected valid bind message with trailers to parse")
	}
	if parsed.RaftID != "R0302" || len(parsed.IssueIDs) != 2 || parsed.IssueIDs[0] != "c0609" || parsed.IssueIDs[1] != "c0610" || parsed.Verdict != "approve" {
		t.Fatalf("parsed mismatch: %+v", parsed)
	}
	for _, bad := range []string{
		"R0302: bind c0609, c0609\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0302/trace.md\n",
		"R0302: bind c0609\n\nVerdict: bogus\nTrace: .trackers/z-nile/rafts/done/R0302/trace.md\n",
		"R0302: bind c0609\n\nVerdict: approve\n",
		"R0302: bind c0609\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0302/trace.md\nUnknown: junk\n",
		"regular commit\n\nVerdict: approve\nTrace: .trackers/z-nile/rafts/done/R0302/trace.md\n",
	} {
		if _, ok := trackerstate.ParseBindMessage(bad); ok {
			t.Errorf("expected rejection for %q", bad)
		}
	}
}
]==]

local DISPATCH_TEST = [==[
package dispatch

import (
	"os"
	"path/filepath"
	"testing"

	"znile/internal/modelstep"
)

const multiCLIMode = `
[dispatch]
auto_merge = []
stall_seconds = 120
tool_seconds = 240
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
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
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

func TestF0612DispatchQuotaFallback(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{".models.toml": multiCLIMode})
	agyBin := filepath.Join(r.main, ".cache", "bin", "agy")
	r.write(agyBin, "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\nexit 0\n")
	if err := os.Chmod(agyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	var tried []string
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		if req.Argv[0] == "agy" {
			return ended("quota", "rate limit", 0)
		}
		return ended("ok", "done", 120)
	}
	res := r.run("z-design", "c0010", "--cli", "agy")
	r.expect(res, 0, "falling back to claude")
	if len(tried) != 2 || tried[0] != "agy" || tried[1] != "claude" {
		t.Fatalf("tried = %v, want [agy claude]", tried)
	}
	st := r.state("c0010")
	if st.Outcome != "ok" || st.CLI != "claude" || len(st.History) != 2 {
		t.Fatalf("unexpected state: %+v", st)
	}

	tried = nil
	r.drive = func(req modelstep.RunRequest) modelstep.RunResult {
		tried = append(tried, req.Argv[0])
		return ended("failed", "boom", 10)
	}
	r.expect(r.run("z-design", "c0010", "--cli", "agy"), 1)
	if len(tried) != 1 || tried[0] != "agy" {
		t.Fatalf("non-quota fallback ran: %v", tried)
	}
}

func TestF0612DispatchVetMainBind(t *testing.T) {
	t.Parallel()
	r := newRig(t, map[string]string{
		".trackers/demo/rafts/active/R0090/R0090.md": "---\nid: R0090\ntype: chore\ntitle: bind-test\nslug: bind-test\nissues: [c0090]\nstatus: active-a-b-c\n---\n",
		".trackers/demo/issues/active/c0090/c0090.md": "---\nid: c0090\ntype: chore\ntitle: Bind test item\nslug: bind-item\nraft: R0090\nstatus: active-a-b-c\n---\n",
	})
	d := r.dispatcher()
	expectWhy(t, "initial main", need[string](t, "vetMain")(d.vetMain()), "")

	// Build a valid 2-parent R0090: bind c0090 merge commit in r.other and push to origin/main.
	r.git(r.other, "fetch", "-q", "origin", "main")
	r.git(r.other, "checkout", "-q", "-B", "layer-r0090", "FETCH_HEAD")
	r.write(filepath.Join(r.other, "demo/src/bound.luau"), "return 1\n")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0090/spend.md"), "# Spend: R0090 bind-test\n\n**Total:** 0.1m over 1 records\n<!-- totals: records=1 -->\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "c0090: Bind test item")
	finSHA := r.git(r.other, "rev-parse", "HEAD")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0090/trace.md"), "# Trace\n\nCommit: "+finSHA+"\n")
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/active/R0090/final-review-001.md"), "# Final\n\nVerdict: approve\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0090: trace and review")
	// Also test a clean post-finish sync merge of an ancestor of main on the top layer.
	r.git(r.other, "checkout", "-q", "-B", "main", "FETCH_HEAD")
	r.write(filepath.Join(r.other, ".trackers/demo/issues/c0010/sync-note.md"), "note\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "tracker: sync note")
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	r.git(r.other, "checkout", "-q", "layer-r0090")
	r.git(r.other, "merge", "-q", "--no-ff", "main", "-m", "Merge branch main into layer-r0090")
	topSHA := r.git(r.other, "rev-parse", "HEAD")

	r.git(r.other, "checkout", "-q", "main")
	r.git(r.other, "merge", "-q", "--no-ff", "--no-commit", topSHA)
	if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/issues/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(r.other, ".trackers/demo/rafts/done"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.git(r.other, "mv", ".trackers/demo/issues/active/c0090", ".trackers/demo/issues/done/c0090")
	r.git(r.other, "mv", ".trackers/demo/rafts/active/R0090", ".trackers/demo/rafts/done/R0090")
	// Real ./zn done rewrites done/<raftId>/spend.md in place (not a pure append); pin Go JudgeBindDelta on this.
	r.write(filepath.Join(r.other, ".trackers/demo/rafts/done/R0090/spend.md"), "# Spend: R0090 bind-test\n\n**Total:** 0.2m over 2 records (deliver)\n<!-- totals: records=2 -->\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0090: bind c0090\n\nVerdict: approve\nTrace: .trackers/demo/rafts/done/R0090/trace.md\n\nIssue: c0090 +1/-0 0.1m deliver 10 tokens gemini-4-neon-medium\n")
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	expectWhy(t, "valid sibling bind with sync merge", need[string](t, "vetMain")(d.vetMain()), "")

	// A 1-parent direct push with bind subject must still trip vetMain.
	r.write(filepath.Join(r.other, "demo/src/rogue.luau"), "return 2\n")
	r.git(r.other, "add", "-A")
	r.git(r.other, "commit", "-q", "-m", "R0090: bind c0090\n\nVerdict: approve\nTrace: .trackers/demo/rafts/done/R0090/trace.md\n")
	r.git(r.other, "push", "-q", "origin", "HEAD:main")
	expectWhy(t, "forged 1-parent bind", need[string](t, "vetMain")(d.vetMain()), "is not tracker state")
}
]==]

local IDEA_TEST = [==[
package idea

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/gittest"
	"znile/internal/modelstep"
)

const ideaFallbackModels = `[dispatch]
stall_seconds = 120
tool_seconds = 240
[rounds]
idea = 1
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
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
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

func TestF0612IdeaQuotaFallback(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	env := gittest.Env(t)
	origin := filepath.Join(base, "origin.git")
	main := filepath.Join(base, "main")
	wt := filepath.Join(base, "wt")
	gittest.Run(t, base, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, base, env, "init", "-q", "-b", "main", main)
	gittest.Run(t, main, env, "remote", "add", "origin", origin)
	writeFile := func(rel, body string) {
		p := filepath.Join(main, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("z-nile/projects.toml", "[[project]]\nname = \"demo\"\nroot = \".trackers/demo\"\n")
	writeFile(".models.toml", ideaFallbackModels)
	writeFile(".trackers/demo/issues/c0010/c0010.md", "---\nid: c0010\ntype: chore\ntitle: Idea fb\nslug: idea-fb\nidea: unchallenged\nstatus: new-a-b-c\n---\n\n# c0010: Idea fb\n\n## Problem\n- Old.\n\n## Solution\n- Old.\n\n## Non-goals\nnone\n\n## Open to the human\nnone\n")
	gittest.Run(t, main, env, "add", "-A")
	gittest.Run(t, main, env, "commit", "-q", "-m", "seed")
	gittest.Run(t, main, env, "push", "-q", "-u", "origin", "main")
	gittest.Run(t, main, env, "worktree", "add", "-q", "-b", "capture-idea", wt, "origin/main")

	bin := filepath.Join(wt, ".cache", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	callsFile := filepath.Join(wt, ".cache", "calls.log")
	agyBin := filepath.Join(bin, "agy")
	agyScript := "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-hydrogen-medium\\tH\\ngemini-4-neon-medium\\tN\\ngemini-4-neon-high\\tNH\\ngemini-4-carbon-high\\tCH\\n'; exit 0; fi\necho agy >> \"$CALLS\"\necho 'Error: rate limit exceeded' >&2\nexit 1\n"
	claudeBin := filepath.Join(bin, "claude")
	claudeScript := "#!/bin/sh\necho claude >> \"$CALLS\"\ncase \"$*\" in\n*\"Challenge this idea\"*)\n  printf '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"## Findings\\\\nnone\\\\n\\\\n## Verdict\\\\napprove\",\"usage\":{\"input_tokens\":10,\"output_tokens\":4}}\\n' ;;\n*)\n  printf '{\"type\":\"result\",\"subtype\":\"success\",\"result\":\"## Problem\\\\n- Slow step.\\\\n\\\\n## Solution\\\\n- Speed up step.\\\\n\\\\n## Non-goals\\\\n- Rewrite all.\",\"usage\":{\"input_tokens\":10,\"output_tokens\":4}}\\n' ;;\nesac\n"
	if err := os.WriteFile(agyBin, []byte(agyScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claudeBin, []byte(claudeScript), 0o755); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	runEnv := modelstep.WithEnv(env, map[string]string{
		"PATH":  bin + ":/usr/bin:/bin",
		"CALLS": callsFile,
	})
	code := Run(context.Background(), guardutil.Env{RepoRoot: wt, Environ: runEnv, Stdout: &out, Stderr: &errBuf}, []string{"c0010", "--text", "speed up step", "--cli", "agy"})
	if code != 0 {
		t.Fatalf("idea Run exited %d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errBuf.String())
	}
	rawCalls, _ := os.ReadFile(callsFile)
	if !strings.Contains(string(rawCalls), "agy") || !strings.Contains(string(rawCalls), "claude") {
		t.Fatalf("expected agy then claude calls, got:\n%s", string(rawCalls))
	}
}
]==]

local function goEnv(): { [string]: string }
	local cache = `{BASE}/go-cache`
	fs.writeDir(cache)
	return {
		HOME = `{BASE}/home`,
		GOCACHE = `{cache}/go-build`,
		GOPATH = `{cache}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		XDG_CONFIG_HOME = `{BASE}/home/.config`,
	}
end

return t.spec("f0612 AC5: Go port parity for fallback, bindvet, dispatch and idea", function(it)
	it(
		"Go FallbackSpecs, ParseBindMessage, dispatch quota fallback, vetMain bind, and idea quota fallback tests pass",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/cmd/guardutil/f0612_fallback_test.go`, GUARDUTIL_TEST)
			fs.writeFile(`{BASE}/go/internal/trackerstate/f0612_bindvet_test.go`, BINDVET_TEST)
			fs.writeFile(`{BASE}/go/internal/cmd/dispatch/f0612_dispatch_test.go`, DISPATCH_TEST)
			fs.writeFile(`{BASE}/go/internal/cmd/idea/f0612_idea_test.go`, IDEA_TEST)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"-run",
				"^TestF0612",
				"-v",
				"./internal/cmd/guardutil",
				"./internal/trackerstate",
				"./internal/cmd/dispatch",
				"./internal/cmd/idea",
			}, { cwd = `{BASE}/go`, env = goEnv() })
			t.assert(r.ok, `go test failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			for _, name in
				{
					"TestF0612GuardutilFallbackSpecs",
					"TestF0612TrackerstateParseBindMessage",
					"TestF0612DispatchQuotaFallback",
					"TestF0612DispatchVetMainBind",
					"TestF0612IdeaQuotaFallback",
				}
			do
				t.assert(
					string.find(r.stdout, `--- PASS: {name} `, 1, true) ~= nil,
					`{name} did not pass:\n{r.stdout}`
				)
			end
		end
	)
end)
