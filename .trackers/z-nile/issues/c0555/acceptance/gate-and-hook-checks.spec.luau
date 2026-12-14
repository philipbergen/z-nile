--!strict
-- c0555 AC3: Go internal/boundcmd and the five gate/hook check packages (guardbash, watchcheck,
-- preflight, reachcheck, vacuousexempt) pass unit tests and black-box behavioral checks, and
-- checkdesign/deliveryutil delegate to the single canonical packages (zz-arch Rule 5).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local GUARDBASH_ACCEPTANCE_GO = [==[
package guardbash_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardbash"
	"znile/internal/cmd/guardutil"
)

func TestC0555GuardBashAcceptance(t *testing.T) {
	// Claude unsafe command exits 2 with stderr reason.
	var out, errOut bytes.Buffer
	env := guardutil.Env{
		Stdin:  strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"python3 foo.py"}}`),
		Stdout: &out,
		Stderr: &errOut,
	}
	if code := guardbash.Run(context.Background(), env, nil); code != 2 || !strings.Contains(errOut.String(), "refused by z-nile") {
		t.Fatalf("claude deny: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// Antigravity unsafe command exits 0 with JSON deny on stdout.
	out.Reset()
	errOut.Reset()
	env.Stdin = strings.NewReader(`{"hookEventName":"PreToolUse","toolCall":{"args":{"CommandLine":"python3 foo.py"}}}`)
	if code := guardbash.Run(context.Background(), env, nil); code != 0 || !strings.Contains(out.String(), `"decision":"deny"`) {
		t.Fatalf("agy deny: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// Invalid JSON fails open with exit 0 and empty output.
	out.Reset()
	errOut.Reset()
	env.Stdin = strings.NewReader("not-json")
	if code := guardbash.Run(context.Background(), env, nil); code != 0 || out.Len() != 0 || errOut.Len() != 0 {
		t.Fatalf("invalid json must fail open: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}

	// Bounded command and post-c0441 z-nile/local-limit tooling target both pass with exit 0 (F4).
	for _, cmd := range []string{"./zn run --time 60 -- python3 foo.py", "lune run z-nile/local-limit"} {
		out.Reset()
		errOut.Reset()
		env.Stdin = strings.NewReader(`{"tool_name":"Bash","tool_input":{"command":"` + cmd + `"}}`)
		if code := guardbash.Run(context.Background(), env, nil); code != 0 || out.Len() != 0 || errOut.Len() != 0 {
			t.Fatalf("allowed command %q failed: code=%d out=%q err=%q", cmd, code, out.String(), errOut.String())
		}
	}
}
]==]

local PREFLIGHT_WATCHCHECK_ACCEPTANCE_GO = [==[
package preflight_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/preflight"
	"znile/internal/cmd/watchcheck"
)

func TestC0555PreflightAndWatchCheckAcceptance(t *testing.T) {
	steps := preflight.Steps()
	if len(steps) != 8 {
		t.Fatalf("expected 8 ordered preflight steps, got %d", len(steps))
	}
	if steps[0].Name != "static" || steps[1].Name != "watch-check" || steps[2].Name != "zn-help" {
		t.Fatalf("unexpected leading preflight steps: %+v", steps[:3])
	}
	rem, sat := preflight.Split(
		[]string{"tests/meta/scanning-loops.spec.luau", "tests/tooling/other.spec.luau"},
		[]string{"scanning-loops"},
		"z-nile/",
	)
	if len(sat) != 1 || sat[0] != "z-nile/tests/meta/scanning-loops.spec.luau" || len(rem) != 1 {
		t.Fatalf("Split mismatch: rem=%v sat=%v", rem, sat)
	}
	if !preflight.Skip("promoted") || preflight.Skip("affected") {
		t.Fatal("Skip predicate mismatch")
	}

	var out, errOut bytes.Buffer
	env := guardutil.Env{Stdout: &out, Stderr: &errOut}
	if code := preflight.Run(context.Background(), env, []string{"--list"}); code != 0 || !strings.Contains(out.String(), "watch-check") {
		t.Fatalf("preflight --list failed (%d): out=%q err=%q", code, out.String(), errOut.String())
	}
	if code := preflight.Run(context.Background(), env, []string{"--unknown"}); code != 2 {
		t.Fatalf("expected exit 2 on unknown flag, got %d", code)
	}

	// watch-check fails closed with exit 1 and stderr message when projects.toml is missing (F6).
	emptyDir := t.TempDir()
	out.Reset()
	errOut.Reset()
	wcEnv := guardutil.Env{RepoRoot: emptyDir, Stdout: &out, Stderr: &errOut}
	if code := watchcheck.Run(context.Background(), wcEnv, nil); code != 1 || errOut.Len() == 0 {
		t.Fatalf("watch-check on missing projects.toml must exit 1 with stderr, got code=%d err=%q", code, errOut.String())
	}
}
]==]

local REACH_VACUOUS_ACCEPTANCE_GO = [==[
package vacuousexempt_test

import (
	"bytes"
	"context"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/reachcheck"
	"znile/internal/cmd/vacuousexempt"
	"znile/internal/watchmap"
)

func TestC0555ReachAndVacuousAcceptance(t *testing.T) {
	if !watchmap.VacuousGateNeeded([]string{"pickman/tests/unit/a.luau"}) {
		t.Fatal("expected tests/ path to trigger vacuous gate")
	}
	if watchmap.VacuousGateNeeded([]string{"README.md"}) {
		t.Fatal("expected README.md not to trigger vacuous gate")
	}
	if _, ok := watchmap.ParseExempt("c0020\nc0010\n"); ok {
		t.Fatal("expected unsorted exempt list to fail closed")
	}
	if id, ok := watchmap.VacuousItemOf("z-nile/tests/acceptance/c0120/foo.spec.luau"); !ok || id != "c0120" {
		t.Fatalf("VacuousItemOf mismatch: %q %v", id, ok)
	}

	var out, errOut bytes.Buffer
	env := guardutil.Env{Stdout: &out, Stderr: &errOut}
	if code := vacuousexempt.Run(context.Background(), env, []string{"--bogus"}); code != 2 {
		t.Fatalf("vacuous-exempt --bogus: expected exit 2, got %d", code)
	}
	if code := reachcheck.Run(context.Background(), env, []string{"--bogus"}); code != 2 {
		t.Fatalf("reach-check --bogus: expected exit 2, got %d", code)
	}
}
]==]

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
		ZN_LIVE = "off",
	}
end

return t.spec("c0555 AC3: Go boundcmd and the five gate/hook check packages", function(it)
	it(
		"Go boundcmd, guardbash, watchcheck, preflight, reachcheck, and vacuousexempt pass unit tests and black-box gate/hook checks",
		function()
			local here = checkout()
			local base = `{fixture.physical(".")}/.cache/c0555-gate-hooks`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{here}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			for _, pkg in
				{
					"internal/boundcmd",
					"internal/cmd/guardbash",
					"internal/cmd/watchcheck",
					"internal/cmd/preflight",
					"internal/cmd/reachcheck",
					"internal/cmd/vacuousexempt",
				}
			do
				t.expect(fs.isDir(`{godir}/{pkg}`)).toBe(true)
			end

			fs.writeFile(`{godir}/internal/cmd/guardbash/c0555_acceptance_test.go`, GUARDBASH_ACCEPTANCE_GO)
			fs.writeFile(
				`{godir}/internal/cmd/preflight/c0555_acceptance_test.go`,
				PREFLIGHT_WATCHCHECK_ACCEPTANCE_GO
			)
			fs.writeFile(
				`{godir}/internal/cmd/vacuousexempt/c0555_acceptance_test.go`,
				REACH_VACUOUS_ACCEPTANCE_GO
			)

			local env = goEnv(base)
			local r = process.exec("go", {
				"test",
				"-count=1",
				"./internal/boundcmd",
				"./internal/cmd/guardbash",
				"./internal/cmd/watchcheck",
				"./internal/cmd/preflight",
				"./internal/cmd/reachcheck",
				"./internal/cmd/vacuousexempt",
				"./internal/cmd/checkdesign",
				"./internal/cmd/deliveryutil",
			}, { cwd = godir, env = env })
			if not r.ok then
				error(`go test AC3 failed ({r.code}):\n{r.stdout}\n{r.stderr}`, 0)
			end
			t.expect(string.find(r.stdout, "FAIL", 1, true) == nil).toBe(true)
			t.expect(string.find(r.stdout, "ok", 1, true) ~= nil).toBe(true)
		end
	)
end)
