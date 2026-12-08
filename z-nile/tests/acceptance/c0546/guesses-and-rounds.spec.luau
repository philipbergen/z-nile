--!strict
-- c0546 AC3: z-nile/go/internal/cmd/query implements guesses, approval contract hashing, stack.order,
-- openlist, rounds, and .models.toml [rounds] walking with exact Luau parity.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
	}
end

local function runGoTest(godir: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = godir, env = env })
end

local GUESS_ROUNDS_ACCEPTANCE_GO = [==[
package query_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

func runGitGR(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=c0546",
		"GIT_AUTHOR_EMAIL=c0546@example.invalid",
		"GIT_COMMITTER_NAME=c0546",
		"GIT_COMMITTER_EMAIL=c0546@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFileGR(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runQueryGR(dir string, env []string, name string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code, handled := query.Run(context.Background(), name, args, query.Options{
		Dir:    dir,
		Env:    env,
		Stdout: &out,
		Stderr: &errOut,
	})
	if !handled {
		return -1, out.String(), errOut.String()
	}
	return code, out.String(), errOut.String()
}

func TestC0546GuessesContractAndRounds(t *testing.T) {
	// Guesses parser rules
	gText := "# guesses\n- G1 (design, 2026-12-07): Open Q. Chose: Choice A. Why: Evidence.\n"
	gs, err := query.ParseGuesses(gText)
	if err != nil || len(gs) != 1 || gs[0].ID != "G1" || gs[0].Step != "design" {
		t.Fatalf("ParseGuesses valid = (%v, %v)", gs, err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G2 (design, 2026-12-07): o Chose: c Why: w\n"); err == nil || !strings.Contains(err.Error(), "expected G1") {
		t.Fatalf("ParseGuesses gap err = %v", err)
	}
	if _, err := query.ParseGuesses("# guesses\n- G1 (review, 2026-12-07): o Chose: c Why: w\n"); err == nil || !strings.Contains(err.Error(), "unknown step") {
		t.Fatalf("ParseGuesses bad step err = %v", err)
	}

	// OrderMembers rules
	ord, err := query.OrderMembers("R0010", "1. c0020\n2. c0010\n", []query.OrderMember{
		{ID: "c0010", DependsOn: []string{"c0020"}},
		{ID: "c0020"},
	})
	if err != nil || strings.Join(ord, ",") != "c0020,c0010" {
		t.Fatalf("OrderMembers valid = (%v, %v)", ord, err)
	}
	if _, err := query.OrderMembers("R0010", "1. c0010\n2. c0020\n", []query.OrderMember{
		{ID: "c0010", DependsOn: []string{"c0020"}},
		{ID: "c0020"},
	}); err == nil || !strings.Contains(err.Error(), "c0010 is listed before c0020") {
		t.Fatalf("OrderMembers dep violation = %v", err)
	}

	// .models.toml [rounds] parser & refusals (including [order], [rounds.design]/[rounds.code], [catalog] inline-table arrays, literal strings, underscored ints, and real repo .models.toml)
	if _, err := query.ParseModelsRounds("[order]\na = 1\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "order is gone; a role names its cli, then its fallbacks") {
		t.Fatalf("ParseModelsRounds [order] = %v", err)
	}
	if _, err := query.ParseModelsRounds("[nope]\nx = 1\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "is not read") {
		t.Fatalf("ParseModelsRounds unknown table = %v", err)
	}
	if _, err := query.ParseModelsRounds("[rounds]\nidea = 0\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "1 to 99") {
		t.Fatalf("ParseModelsRounds idea=0 = %v", err)
	}
	if _, err := query.ParseModelsRounds("[rounds]\ndesign = { huge = 2 }\n", ".models.toml"); err == nil || !strings.Contains(err.Error(), "is not a level") {
		t.Fatalf("ParseModelsRounds bad level = %v", err)
	}
	leaves, err := query.ParseModelsRounds(
		"[catalog]\nxlight = [\n  { model = 'claude-haiku-5-5', context = 1_000_000, effort = \"low\" },\n]\n[clis.agy.review]\nlight = { model = \"gemini-4-neon-medium\" }\n[rounds]\nidea = 4\n[rounds.design]\neasy = 3\nnormal = 5\n[rounds.code]\nrisky = 7\n",
		".models.toml",
	)
	if err != nil || leaves["idea"] != 4 || leaves["design.easy"] != 3 || leaves["design.normal"] != 5 || leaves["code.risky"] != 7 {
		t.Fatalf("ParseModelsRounds sub-tables/catalog = (%v, %v)", leaves, err)
	}
	if realPath := os.Getenv("C0546_MODELS_TOML"); realPath != "" {
		raw, err := os.ReadFile(realPath)
		if err != nil {
			t.Fatalf("read real .models.toml: %v", err)
		}
		if _, err := query.ParseModelsRounds(string(raw), ".models.toml"); err != nil {
			t.Fatalf("ParseModelsRounds on real repo .models.toml failed: %v", err)
		}
	}

	// End-to-end git repo for guesses approval contract (independent Luau-computed SHA-256 digests) & rounds with origin/main .models.toml
	base := t.TempDir()
	physBase, _ := filepath.EvalSymlinks(base)
	bare := filepath.Join(physBase, "origin.git")
	repo := filepath.Join(physBase, "main")
	runGitGR(t, physBase, "init", "--bare", "-q", "-b", "main", bare)
	runGitGR(t, physBase, "clone", "-q", bare, repo)

	writeFileGR(t, filepath.Join(repo, "z-nile", "projects.toml"),
		"retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	writeFileGR(t, filepath.Join(repo, ".models.toml"),
		"[rounds]\ndesign = { normal = 4 }\ncode = { risky = 5 }\n")

	// c0010 (normal, unapproved in R0010), c0011 (risky, approved with nested acceptance/sub/a.spec.luau),
	// c0050 (done, approved with promoted z-nile/tests/acceptance/c0050/sub/p.spec.luau),
	// c0051 (drifted after approval: design + guesses changed)
	doc10 := "---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: R0010\ndepends_on: []\nrisk: normal\ndesign: ready\n---\n\n# c0010\n\n## Problem\nP1\n\n## Solution\nS1\n\n## Design\nD1\n\n## Acceptance criteria\nAC1\n\n## Test plan\nTP1\n\n## Open to the human\nnone\n"
	doc11 := "---\nid: c0011\ntype: chore\ntitle: Approved risky\nslug: approved-risky\nraft:\ndepends_on: []\nrisk: risky\nemergent: false\ndesign: reviewed\ncreated: 2026-12-07\nstatus: preparing-amber-otter-lynx\n---\n\n# c0011: Approved risky\n\n## Problem\nP11\n\n## Solution\nS11\n\n## Design\nD11\n\n## Acceptance criteria\n- AC1: works\n\n## Test plan\n- acceptance/sub/a.spec.luau :: works -> AC1\n"
	check11 := "#!/usr/bin/env bash\ncheck \"AC1: works\" true\nfinish\n"
	guess11 := "# guesses\n- G1 (design, 2026-12-07): Choice? Chose: A. Why: B.\n"
	approval11 := "# approval\nwhen\twho\thash\tparts\n2026-12-07T00:00:00Z\ttester\t272579fe0f23542fb0ae9f0a5fbf2af2fd435d5f09fb3088a13494214d083d02\tdesign=78f79d41a351e9208ec811673ba51e420c86c61818ce6eea209f90ce6e420319;check.sh=a9c5ad77cf6d465e6fb1fad471b50ebc95a3267da2f574dd7a359217ece51fa9;guesses=611499cc85e4d6940d919d429b8475af3d2f7cda7276ac3b67291cf7a1ffb544;risk=4dc53ebcd4e75d41371ac349e56c185371732524411d5bc2d4c8ea5b7af48d49;sub/a.spec.luau=a47f90985980df742cc3c7f21ea9fb5e7fd928aae053b71e0afa2957da32c5a4\n"

	doc50 := "---\nid: c0050\ntype: chore\ntitle: Promoted done\nslug: promoted-done\nraft:\ndepends_on: []\nrisk: normal\nemergent: false\ndesign: ready\ncreated: 2026-12-07\nstatus: done-amber-otter-lynx\n---\n\n# c0050: Promoted done\n\n## Problem\nP50\n\n## Solution\nS50\n\n## Design\nD50\n\n## Acceptance criteria\n- AC1: done\n\n## Test plan\n- sub/p.spec.luau :: done -> AC1\n"
	check50 := "#!/usr/bin/env bash\n# .trackers/z-nile/issues/done/c0050\ncheck \"AC1: done\" true\nfinish\n"
	approval50 := "# approval\nwhen\twho\thash\tparts\n2026-12-07T00:00:00Z\ttester\t560256e8abf92e5ad506e240285a9a254de1aeef52eea3cfd45f35ca0ea3737f\tdesign=f37d50d80bc8364379a5bd533203732e1c5588ef196ff01b73fd4e45e0eb55fe;check.sh=4d7840b0d8a64c8785079df757a2ff0a420dd611f454044e16932e08bc49bca3;sub/p.spec.luau=f6a8d058806cabb82802be7af43b4513824e4c2ce5c03ca0ecdb5d4ce980bdc1\n"

	doc51Edited := "---\nid: c0051\ntype: chore\ntitle: Drifted item\nslug: drifted-item\nraft:\ndepends_on: []\nrisk: normal\nemergent: false\ndesign: reviewed\ncreated: 2026-12-07\nstatus: preparing-amber-otter-lynx\n---\n\n# c0051: Drifted item\n\n## Problem\nP51\n\n## Solution\nS51\n\n## Design\nD51 edited\n\n## Acceptance criteria\n- AC1: old\n\n## Test plan\n- a.spec.luau :: old -> AC1\n"
	check51 := "#!/usr/bin/env bash\ncheck \"AC1: old\" true\nfinish\n"
	guess51Edited := "# guesses\n- G1 (design, 2026-12-07): Old? Chose: X2. Why: Y.\n"
	approval51 := "# approval\nwhen\twho\thash\tparts\n2026-12-07T00:00:00Z\ttester\tc7587202e2f968ea53ea463a84a108d0448d076bd86fe314edc0deed4db8c0b5\tdesign=806d0396c992e481057b5584ac376268ddb831ec17fefb010767e68a9ce6be26;check.sh=f32d99cc97a83fb11205229c6d98531ec5f7e48b32270c71b4055606e0a2b979;guesses=a1bf7cfe34b9d3694d336dab30ee8ea177ab1b24dac9a83dd2a7a4ca54946356\n"

	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "c0010.md"), doc10)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "guesses.md"), gText)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0011", "c0011.md"), doc11)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0011", "check.sh"), check11)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0011", "guesses.md"), guess11)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0011", "acceptance", "sub", "a.spec.luau"), "--!strict\nreturn true\n")
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0011", "approval.md"), approval11)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "c0050", "c0050.md"), doc50)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "c0050", "check.sh"), check50)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "done", "c0050", "approval.md"), approval50)
	writeFileGR(t, filepath.Join(repo, "z-nile", "tests", "acceptance", "c0050", "sub", "p.spec.luau"), "--!strict\nreturn 50\n")
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0051", "c0051.md"), doc51Edited)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0051", "check.sh"), check51)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0051", "guesses.md"), guess51Edited)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0051", "approval.md"), approval51)
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0020", "c0020.md"),
		"---\nid: c0020\ntype: chore\ntitle: Risky\nslug: risky\nraft: R0010\ndepends_on: []\nrisk: risky\ndesign: ready\n---\n\n# c0020\n")
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "rafts", "R0010", "R0010.md"),
		"---\nid: R0010\ntype: chore\ntitle: Raft\nslug: raft\nissues: [c0010, c0020]\ndesign: ready\n---\n\n# R0010\n\n## Order & dependencies\n1. c0020\n2. c0010\n")
	runGitGR(t, repo, "add", "-A")
	runGitGR(t, repo, "commit", "-qm", "seed")
	runGitGR(t, repo, "push", "-q", "origin", "main")

	// Uncommitted working-tree .models.toml must be ignored by rounds
	writeFileGR(t, filepath.Join(repo, ".models.toml"), "[rounds]\ndesign = { normal = 99 }\n")

	// guesses against independent Luau-computed SHA-256 approvals: risky+nested, done+promoted, drifted (design, guesses), and raft ordering
	code, out, errOut := runQueryGR(repo, nil, "guesses", "c0011")
	if code != 0 || !strings.Contains(out, "c0011: 1 guesses, approved") || !strings.Contains(out, "- G1 (design, 2026-12-07):") {
		t.Fatalf("guesses c0011 (risky+nested) = (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runQueryGR(repo, nil, "guesses", "c0050")
	if code != 0 || strings.TrimSpace(out) != "c0050: 0 guesses, approved" {
		t.Fatalf("guesses c0050 (done+promoted) = (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runQueryGR(repo, nil, "guesses", "c0051")
	if code != 0 || !strings.Contains(out, "c0051: 1 guesses, changed since approval (design, guesses)") {
		t.Fatalf("guesses c0051 (drifted) = (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runQueryGR(repo, nil, "guesses", "R0010")
	if code != 0 || strings.Index(out, "c0020:") >= strings.Index(out, "c0010:") {
		t.Fatalf("guesses R0010 ordering = (%d, %q, %q)", code, out, errOut)
	}
	if c, o, e := runQueryGR(repo, nil, "guesses", "R0010", "--check"); c != 0 || o != "" || e != "" {
		t.Fatalf("guesses --check clean = (%d, %q, %q)", c, o, e)
	}
	if c, _, e := runQueryGR(repo, nil, "guesses", "c0010", "--bogus"); c != 1 || !strings.Contains(e, "unknown option --bogus") {
		t.Fatalf("guesses unknown opt = (%d, %q)", c, e)
	}

	// rounds picks up origin/main .models.toml (normal=4, ignoring working-tree 99) and raft highest risk (risky -> code=5)
	code, out, errOut = runQueryGR(repo, nil, "rounds", "c0010")
	if code != 0 || strings.TrimSpace(out) != "c0010 design: no review yet; run design review round 1 of at most 4" {
		t.Fatalf("rounds c0010 = (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runQueryGR(repo, nil, "rounds", "R0010")
	if code != 0 || strings.TrimSpace(out) != "R0010 final: no review yet; run final review round 1 of at most 5" {
		t.Fatalf("rounds R0010 = (%d, %q, %q)", code, out, errOut)
	}
	code, out, errOut = runQueryGR(repo, nil, "rounds", "R0010", "--kind", "code")
	if code != 0 || !strings.Contains(out, "no per-layer code review was filed") {
		t.Fatalf("rounds R0010 --kind code = (%d, %q, %q)", code, out, errOut)
	}

	// Unanswered design-review-001.md -> answer prompt; after refute -> round 2 of 4
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "design-review-001.md"),
		"# Design review 001\n\n### F1 [high] Missing edge case\nDetails.\n\nVerdict: revise\n")
	code, out, _ = runQueryGR(repo, nil, "rounds", "c0010")
	if code != 0 || strings.TrimSpace(out) != "c0010 design: answer design-review-001.md in design-refute-001.md (every finding gets a line)" {
		t.Fatalf("rounds unanswered = (%d, %q)", code, out)
	}
	writeFileGR(t, filepath.Join(repo, ".trackers", "z-nile", "issues", "c0010", "design-refute-001.md"),
		"# Refute 001\n- F1: fixed in doc; consequences: none\n")
	code, out, _ = runQueryGR(repo, nil, "rounds", "c0010")
	if code != 0 || strings.TrimSpace(out) != "c0010 design: round 1 answered; run design review round 2 of at most 4" {
		t.Fatalf("rounds next = (%d, %q)", code, out)
	}
}
]==]

return t.spec("c0546 AC3: Go internal/cmd/query guesses and rounds", function(it)
	it(
		"z-nile/go/internal/cmd/query guesses, contract/approval hashing, stack ordering, openlist, rounds, and .models.toml [rounds] walker pass unit tests and black-box parity checks",
		function()
			local top = checkout()
			local queryDir = `{top}/z-nile/go/internal/cmd/query`
			t.expect(fs.isDir(queryDir)).toBe(true)

			local base = `{fixture.physical(".") or "."}/.cache/c0546-guess-rounds`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			fs.writeFile(
				`{godir}/internal/cmd/query/c0546_guess_rounds_acceptance_test.go`,
				GUESS_ROUNDS_ACCEPTANCE_GO
			)

			local env = goEnv(base)
			env.C0546_MODELS_TOML = `{top}/.models.toml`
			local res = runGoTest(godir, env, { "-v", "-count=1", "./internal/cmd/query" })
			if not res.ok then
				error(`go test failed ({res.code}):\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(string.find(res.stdout, "TestC0546GuessesContractAndRounds", 1, true) ~= nil).toBe(true)
		end
	)
end)
