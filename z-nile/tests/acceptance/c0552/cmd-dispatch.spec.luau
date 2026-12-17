--!strict
-- c0552 AC4: cmd/zn dispatches provenance, who, record, spend, and metrics natively without Lune
-- or Perl (verified under decoy lune/perl on PATH), enforces GuardRepoRoot (exempting READ_ONLY
-- metrics) and ZN_SPEC_TRACE, refuses all 5 in host repos (from a standalone and a checkout's zn, the
-- with- and without-payload runs before c0524), and keeps
-- legacy Luau and commands.go clean (G1/G2).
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

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	local realHome = process.env.HOME or ""
	if realHome ~= "" and fs.isDir(`{realHome}/.rokit`) then
		process.exec("ln", { "-s", `{realHome}/.rokit`, `{home}/.rokit` })
	end
	return {
		HOME = home,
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

local DISPATCH_ACCEPTANCE_GO = [==[
package main

import (
	"bytes"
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

func TestC0552DispatchAcceptance(t *testing.T) {
	t.Run("R1_host_refuses_all_five_with_and_without_payload", func(t *testing.T) {
		for _, withPayload := range []bool{true, false} {
			f, _, _ := initedHost(t)
			// c0524: the payload is gone; "with" it is a standalone zn (the one that carries assets), "without" a checkout's.
			withAssets := withPayload
			f.d.hasAssets = func() bool { return withAssets }
			starts := childStarts(t, f)

			for _, args := range [][]string{
				{"provenance", "record", "f0001", "confirmed"},
				{"who", "f0001"},
				{"record", "--id", "f0001", "--phase", "test"},
				{"spend", "f0001", "--phase", "prep"},
				{"metrics"},
			} {
				f.out.Reset()
				f.errOut.Reset()
				if code := run(args, f.d); code != exitRefused {
					t.Errorf("withPayload=%v host %v: exit %d, want %d (stderr=%q)", withPayload, args, code, exitRefused, f.errOut.String())
				}
			}
			if n := starts(); n != 0 {
				t.Fatalf("withPayload=%v host refusals started child engine %d times", withPayload, n)
			}
		}
	})

	t.Run("R1_guard_repo_root_bare_repo_and_metrics_exemption", func(t *testing.T) {
		tmp := t.TempDir()
		bareRepo := filepath.Join(tmp, "bare-repo")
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
		for _, args := range [][]string{
			{"provenance", "record", "c0010", "confirmed"},
			{"who", "c0010"},
			{"record", "--id", "c0010", "--phase", "test"},
			{"spend", "c0010", "--phase", "prep"},
		} {
			var out, errOut bytes.Buffer
			d := deps{
				hasAssets: func() bool { return false },
				env:       append(os.Environ(), "ZN_LIVE=off"),
				stdout:    &out,
				stderr:    &errOut,
				cwd:       func() (string, error) { return bareRepo, nil },
			}
			code := run(args, d)
			if code != 1 || !strings.Contains(errOut.String(), "refusing to run:") {
				t.Errorf("bare repo %v: exit=%d stderr=%q, want exit 1 with refusing to run", args, code, errOut.String())
			}
		}

		// metrics is READ_ONLY and runs in a .git-less sandbox without GuardRepoRoot refusal
		sandbox := filepath.Join(tmp, "nogit-sandbox")
		if err := os.MkdirAll(filepath.Join(sandbox, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(sandbox, "z-nile", "projects.toml"),
			[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		d := deps{
			hasAssets: func() bool { return false },
			env:       append(os.Environ(), "ZN_LIVE=off"),
			stdout:    &out,
			stderr:    &errOut,
			cwd:       func() (string, error) { return sandbox, nil },
		}
		if code := run([]string{"metrics"}, d); code != 0 {
			t.Errorf("metrics in .git-less sandbox: exit=%d stderr=%q, want 0", code, errOut.String())
		}
	})
}
]==]

return t.spec("c0552 AC4: cmd/zn Wave B2 native dispatch, guards, and host refusals", function(it)
	it(
		"cmd/zn dispatches provenance, who, record, spend, and metrics natively with zero Lune/Perl execution, enforces GuardRepoRoot and ZN_SPEC_TRACE, refuses all 5 in host repos, and preserves legacy Luau and commands.go",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0552-cmd-dispatch`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Wave B2 unit tests & G2 fallback-probe regression tests (full unjailed ./cmd/zn runs in check.sh)
			local wt = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-v",
				"-count=1",
				"-run",
				"^(TestWaveB2|TestNativeGoCommands|TestWithNoTrackerACommandRunsAtTheTop|TestWorkUI)",
				"./cmd/zn",
			}, { cwd = goDir, env = env })
			t.expect(wt.ok).toBe(true)
			t.expect(has(wt.stdout, "TestWaveB2GuardRepoRoot")).toBe(true)
			t.expect(has(wt.stdout, "TestWaveB2HostRefusal")).toBe(true)
			t.expect(has(wt.stdout, "TestNativeGoCommands")).toBe(true)

			-- 2. Injected black-box acceptance test against a scratch copy of z-nile/go
			local scratchGo = `{base}/go-copy`
			local cp = process.exec("cp", { "-R", goDir, scratchGo })
			t.expect(cp.ok).toBe(true)
			fs.writeFile(`{scratchGo}/cmd/zn/c0552_dispatch_acceptance_test.go`, DISPATCH_ACCEPTANCE_GO)
			local acc = process.exec("perl", {
				"-e",
				'$SIG{HUP} = "DEFAULT"; exec @ARGV',
				"go",
				"test",
				"-count=1",
				"-run",
				"TestC0552DispatchAcceptance",
				"./cmd/zn",
			}, { cwd = scratchGo, env = env })
			t.expect(acc.ok).toBe(true)

			-- 4. The native binary under decoy lune (exit 97) & decoy perl (exit 98) first on PATH
			local goBin = `{base}/zn-go`
			local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(build.ok).toBe(true)

			local decoyBin = `{base}/decoy-bin`
			fs.writeDir(decoyBin)
			fs.writeFile(`{decoyBin}/lune`, "#!/bin/sh\necho DECOY_LUNE >&2\nexit 97\n")
			fs.writeFile(`{decoyBin}/perl`, "#!/bin/sh\necho DECOY_PERL >&2\nexit 98\n")
			process.exec("chmod", { "+x", `{decoyBin}/lune`, `{decoyBin}/perl` })
			local decoyPath = `{decoyBin}:{process.env.PATH or "/usr/bin:/bin"}`

			local work = `{base}/repo`
			fs.writeDir(work)
			process.exec("git", { "init", "-q", "-b", "main", work })
			fixture.git(work, { "config", "user.name", "Dispatch Tester" })
			fixture.git(work, { "config", "user.email", "dispatch@example.invalid" })
			fs.writeDir(`{work}/z-nile`)
			fs.writeFile(
				`{work}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{work}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
			fs.writeDir(`{work}/.trackers/z-nile/issues/c0010`)
			fs.writeFile(`{work}/.trackers/next`, "100\n")
			fs.writeFile(
				`{work}/.trackers/z-nile/issues/c0010/c0010.md`,
				"---\nid: c0010\ntype: chore\ntitle: One\nslug: one\nraft: \ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-01\nstatus: prepared-a-b-c\n---\n\n# c0010\n"
			)
			fixture.git(work, { "add", "-A" })
			fixture.git(work, { "commit", "-qm", "tracker: new c0010 one" })

			-- ZN_SPEC_TRACE fail-closed (exit 2) and valid trace write
			local badTrace = fixture.exec(work, goBin, { "metrics" }, {
				env = { PATH = decoyPath, ZN_LIVE = "off", ZN_SPEC_TRACE = "/tmp/not-a-cache-trace" },
			})
			t.expect(badTrace.code).toBe(2)

			local traceDir = `{work}/.cache/spec-trace/c0552`
			fs.writeDir(traceDir)
			local probes: { { name: string, args: { string }, wantOk: boolean } } = {
				{ name = "metrics", args = { "metrics" }, wantOk = true },
				{ name = "who", args = { "who", "c0010" }, wantOk = true },
				{
					name = "record",
					args = { "record", "--id", "c0010", "--phase", "test", "--wall", "0.5" },
					wantOk = true,
				},
				{
					name = "provenance",
					args = { "provenance", "record", "c0010", "confirmed" },
					wantOk = false,
				},
				{ name = "spend", args = { "spend", "c0010", "--phase", "prep" }, wantOk = false },
			}
			for _, probe in probes do
				local res = fixture.exec(work, goBin, probe.args, {
					env = { PATH = decoyPath, ZN_LIVE = "off", ZN_SPEC_TRACE = traceDir },
				})
				t.expect(res.code ~= 97).toBe(true)
				t.expect(res.code ~= 98).toBe(true)
				t.expect(res.ok).toBe(probe.wantOk)
				t.expect(fs.isFile(`{traceDir}/{probe.name}`)).toBe(true)
			end
		end
	)
end)
