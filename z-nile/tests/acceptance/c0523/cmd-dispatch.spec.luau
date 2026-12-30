--!strict
-- c0523 AC4: cmd/zn dispatches all 13 Wave C delivery lifecycle commands natively without Lune or Perl,
-- enforces GuardRepoRoot (12 guarded commands vs exempt promote-check) and ZN_SPEC_TRACE (R1),
-- invokes refreshAfterExit0 on done exit 0 and extracts nothing to the cache (F1/R13; c0524: the embedded Lune
-- and its payload are gone), preserves host-repo front-door refusal (exit 4 on all 13 commands, R13),
-- and keeps legacy Luau and commands.go clean (G1).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local DISPATCH_ACCEPTANCE_GO = [==[
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// childStarts counts every child engine start from here on: a replacement of zn (f.execs) and each call the decoy
// lune and perl first on the test process's PATH (TestMain) log to decoyCalls.
func childStarts(t *testing.T, f *fake) func() int {
	t.Helper()
	before, _ := os.ReadFile(decoyCalls)
	execs := len(f.execs)
	return func() int {
		after, _ := os.ReadFile(decoyCalls)
		n := len(f.execs) - execs
		if len(after) > len(before) {
			n += strings.Count(string(after[len(before):]), "\n")
		}
		return n
	}
}

func TestC0523DispatchAcceptance(t *testing.T) {
	// c0835 override: keep only commands remaining refused after f0427 widens allowedInAHost
	allCmds := []string{
		"worktree-prune", "focus", "check", "promote-check",
		"start", "finish", "restack", "salvage", "done",
	}

	t.Run("R1_GuardRepoRoot_non_readonly_refused_readonly_exempt", func(t *testing.T) {
		bareRepo := filepath.Join(resolved(t), "bareRepo")
		if err := os.MkdirAll(bareRepo, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOut(t, bareRepo, "init", "-q", "--bare", "-b", "main")
		if err := os.MkdirAll(filepath.Join(bareRepo, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(bareRepo, "z-nile", "projects.toml"),
			[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}

		guarded := []string{
			"worktree", "worktree-prune", "focus", "check",
			"ready", "stop", "start", "commit", "finish", "restack", "salvage", "done",
		}
		for _, name := range guarded {
			f := newFake(t, false)
			f.d.cwd = func() (string, error) { return bareRepo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off")
			starts := childStarts(t, f)
			code := run([]string{name}, f.d)
			if n := starts(); code != 1 || !strings.Contains(f.errOut.String(), "refusing to run:") || n != 0 {
				t.Errorf("guarded %s in bare repo: code=%d starts=%d stderr=%q", name, code, n, f.errOut.String())
			}
		}

		// promote-check is READ_ONLY (exempt from GuardRepoRoot) and returns usage error directly.
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return bareRepo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off")
		starts := childStarts(t, f)
		code := run([]string{"promote-check"}, f.d)
		if n := starts(); code != 1 || !strings.Contains(f.errOut.String(), "usage: promote-check") || n != 0 {
			t.Errorf("READ_ONLY promote-check in bare repo: code=%d starts=%d stderr=%q", code, n, f.errOut.String())
		}
	})

	t.Run("R1_SpecTrace_invalid_refused_exit2", func(t *testing.T) {
		repo := resolved(t)
		gitOut(t, repo, "init", "-q", "-b", "main")
		f := newFake(t, false)
		f.d.cwd = func() (string, error) { return repo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_SPEC_TRACE=/tmp/not-a-valid-spec-trace")
		starts := childStarts(t, f)
		code := run([]string{"focus"}, f.d)
		if n := starts(); code != 2 || !strings.Contains(f.errOut.String(), "ZN_SPEC_TRACE") || n != 0 {
			t.Errorf("focus with invalid ZN_SPEC_TRACE: code=%d starts=%d stderr=%q", code, n, f.errOut.String())
		}
	})

	t.Run("R13_PureGo_commands_extract_nothing_when_standalone", func(t *testing.T) {
		repo := resolved(t)
		gitOut(t, repo, "init", "-q", "-b", "main")
		if err := os.MkdirAll(filepath.Join(repo, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(repo, "z-nile", "projects.toml"),
			[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
		cacheDir := filepath.Join(resolved(t), "empty-cache")
		pureGoCmds := []string{"worktree", "worktree-prune", "focus", "ready", "stop", "start", "commit"}
		for _, name := range pureGoCmds {
			f := newFake(t, true) // c0524: a standalone zn, the one that carries assets (the embedded payload's successor)
			f.d.cwd = func() (string, error) { return repo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_CACHE="+cacheDir)
			_ = run([]string{name}, f.d)
			if _, err := os.Stat(filepath.Join(cacheDir, "zn")); err == nil {
				t.Errorf("pure-Go command %s extracted into %s", name, cacheDir)
			}
		}
	})

	t.Run("R13_HostRefusal_with_and_without_payload", func(t *testing.T) {
		// c0524: the payload is gone; the pass "with" it is a standalone zn, the one that carries assets.
		for _, emb := range []bool{false, true} {
			f, _, _ := initedHost(t)
			if emb {
				f.d.hasAssets = func() bool { return true }
			}
			starts := childStarts(t, f)
			for _, name := range allCmds {
				f.out.Reset()
				f.errOut.Reset()
				code := run([]string{name}, f.d)
				if n := starts(); code != exitRefused || n != 0 || !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
					t.Errorf("standalone=%v host %s: code=%d starts=%d stderr=%q", emb, name, code, n, f.errOut.String())
				}
			}
		}
	})
}
]==]

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	return {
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

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0523 cmd-dispatch", function(it)
	it(
		"cmd/zn dispatches all 13 Wave C commands natively without Lune or Perl, enforces GuardRepoRoot and ZN_SPEC_TRACE, preserves done refresh and embedded-lune PATH and host-repo refusal, and keeps legacy Luau and commands.go clean",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0523-dispatch")
			local env = goEnv(base)

			t.assert(fs.isFile(`{goDir}/cmd/zn/wave_c.go`), "missing z-nile/go/cmd/zn/wave_c.go")
			t.assert(fs.isFile(`{goDir}/cmd/zn/wave_c_test.go`), "missing z-nile/go/cmd/zn/wave_c_test.go")

			-- Run Wave C unit tests and host-allowlist regression test in cmd/zn.
			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestWaveC|TestOnlyWhatIsBuiltRunsInAHost", "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(unitRes.ok, `go test ./cmd/zn failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			-- Explicitly verify TestWaveCGuardRepoRoot, TestWaveCDoneRefresh, and TestWaveCExtractsNothing (c0524: it
			-- replaced TestWaveCEmbeddedLunePath with the embedded Lune) ran and passed.
			for _, testName in
				{
					"TestWaveCGuardRepoRoot",
					"TestWaveCDoneRefresh",
					"TestWaveCExtractsNothing",
				}
			do
				local res = process.exec(
					"go",
					{ "test", "-v", "-count=1", "-run", `^{testName}$`, "./cmd/zn" },
					{ cwd = goDir, env = env }
				)
				t.assert(
					res.ok and string.find(res.stdout, `--- PASS: {testName}`, 1, true) ~= nil,
					`{testName} did not run/pass:\n{res.stdout}\n{res.stderr}`
				)
			end

			-- Run embedded Go acceptance tests on a scratch copy of z-nile/go.
			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)
			fs.writeFile(`{scratchGo}/cmd/zn/c0523_dispatch_acceptance_test.go`, DISPATCH_ACCEPTANCE_GO)
			local accRes = process.exec(
				"go",
				{ "test", "-v", "-count=1", "-run", "^TestC0523DispatchAcceptance$", "./cmd/zn" },
				{ cwd = scratchGo, env = env }
			)
			t.assert(accRes.ok, `TestC0523DispatchAcceptance failed:\n{accRes.stdout}\n{accRes.stderr}`)

			-- Build the native zn binary and verify all 13 commands run natively via fixture.exec (never exit 3 / "no embedded Lune").
			local goBin = `{base}/zn-native`
			local buildRes = process.exec(
				"go",
				{ "build", "-o", goBin, "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(buildRes.ok, `go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`)

			local repo = `{base}/repo`
			fs.writeDir(repo)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
			fixture.git(repo, { "config", "user.name", "c0523-dispatch" })
			fixture.git(repo, { "config", "user.email", "c0523-dispatch@example.invalid" })
			fs.writeDir(`{repo}/z-nile`)
			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-qm", "seed" })

			local allCmds = {
				"worktree",
				"worktree-prune",
				"focus",
				"check",
				"promote-check",
				"ready",
				"stop",
				"start",
				"commit",
				"finish",
				"restack",
				"salvage",
				"done",
			}
			for _, name in allCmds do
				local r = fixture.exec(repo, goBin, { name }, { env = env })
				t.assert(
					r.code ~= 3 and string.find(r.stderr, "no embedded Lune", 1, true) == nil,
					`Go zn fell back to embedded Lune for {name}: code={r.code} stderr={r.stderr}`
				)
			end
		end
	)
end)
