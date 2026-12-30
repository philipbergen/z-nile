--!strict
-- c0547 AC4: cmd/zn dispatches all 10 Wave A3 commands natively without Lune or Perl,
-- enforces GuardRepoRoot & ZN_SPEC_TRACE (R1), preserves host allowlist and native host audit (G2/R12),
-- and keeps legacy Luau and commands.go clean (G1).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SELF_MODELS_TOML = table.concat({
	"[clis.claude]",
	'xlight = { model = "claude-haiku-5-5", effort = "low" }',
	'light = { model = "claude-sonnet-5-5", effort = "medium" }',
	'heavy = { model = "claude-opus-5-5", effort = "high" }',
	'ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }',
	"",
	"[activities.idea]",
	"max_tokens = 500000",
	'all = "xlight"',
	"",
	"[activities.idea-challenge]",
	"max_tokens = 500000",
	'all = "light"',
	"",
	"[activities.design]",
	"max_tokens = 3000000",
	'easy = "xlight"',
	'normal = "heavy"',
	'risky = "heavy"',
	"",
	"[activities.design-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.raft]",
	"max_tokens = 3000000",
	'easy = "xlight"',
	'normal = "light"',
	'risky = "heavy"',
	"",
	"[activities.raft-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.code]",
	"max_tokens = 12000000",
	'easy = "xlight"',
	'normal = "light"',
	'risky = "heavy"',
	"",
	"[activities.final-review]",
	"max_tokens = 3000000",
	'easy = "light"',
	'normal = "heavy"',
	'risky = "ultra"',
	"",
	"[activities.approve]",
	"max_tokens = 3000000",
	'all = "heavy"',
	"",
}, "\n")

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

func TestC0547DispatchAcceptance(t *testing.T) {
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
			[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \"tracker-data\"\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(bareRepo, "tracker-data", "issues", "c0010"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(bareRepo, "tracker-data", "issues", "c0010", "c0010.md"),
			[]byte("---\nid: c0010\ntype: chore\ntitle: A\nslug: a\nraft:\ndepends_on: []\nemergent: false\ndesign: draft\ncreated: 2026-12-01\nstatus: new-a-b-c\n---\n\n# c0010\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}

		guardedCmds := [][]string{
			{"skills", "--check"},
			{"model", "--can", "--cli", "claude"},
			{"capture", "c0010"},
			{"busy"},
			{"check-design", "c0010"},
			{"lessons", "--check"},
			{"stack", "R0001"},
		}
		for _, args := range guardedCmds {
			f := newFake(t, false)
			f.d.cwd = func() (string, error) { return bareRepo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_LAUNCHER_TOP="+bareRepo)
			starts := childStarts(t, f)
			code := run(args, f.d)
			if n := starts(); code != 1 || !strings.Contains(f.errOut.String(), "refusing to run:") || n != 0 {
				t.Errorf("guarded %v in bare repo: code=%d starts=%d stderr=%q", args, code, n, f.errOut.String())
			}
		}

		readOnlyCmds := [][]string{
			{"audit"},
			{"doctor", "--parity"},
			{"trace", "R0001"},
		}
		for _, args := range readOnlyCmds {
			f := newFake(t, false)
			f.d.cwd = func() (string, error) { return bareRepo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_LAUNCHER_TOP="+bareRepo)
			starts := childStarts(t, f)
			_ = run(args, f.d)
			if n := starts(); strings.Contains(f.errOut.String(), "refusing to run:") || n != 0 {
				t.Errorf("READ_ONLY %v should skip GuardRepoRoot and child engine: starts=%d stderr=%q", args, n, f.errOut.String())
			}
		}
	})

	// c0835 override: keep only commands remaining refused after f0427 widens allowedInAHost
	t.Run("Host_front_door_refuses_8_disallowed_commands", func(t *testing.T) {
		disallowed := [][]string{
			{"skills", "--check"},
			{"model", "--can"},
			{"capture", "f0001"},
			{"stack", "R0001"},
			{"busy"},
			{"check-design", "f0001"},
			{"lessons", "--check"},
			{"trace", "R0001"},
		}
		// c0524: the payload is gone; the pass "with" it is a standalone zn, the one that carries assets.
		for _, emb := range []bool{false, true} {
			f, _, _ := initedHost(t)
			if emb {
				f.d.hasAssets = func() bool { return true }
			}
			starts := childStarts(t, f)
			for _, args := range disallowed {
				f.out.Reset()
				f.errOut.Reset()
				code := run(args, f.d)
				if n := starts(); code != exitRefused || !strings.Contains(f.errOut.String(), "not yet available in a host repository") || n != 0 {
					t.Errorf("standalone=%v host %v: code=%d starts=%d stderr=%q", emb, args, code, n, f.errOut.String())
				}
			}
		}
	})

	t.Run("Host_front_door_native_audit", func(t *testing.T) {
		// A checkout's zn (no assets; c0524: once "without embedded payload", which fell through to exit 3 for want of an
		// engine): host audit runs natively in Go too, with zero child engine starts.
		fNo, _, _ := initedHost(t)
		startsNo := childStarts(t, fNo)
		if code := run([]string{"audit"}, fNo.d); code != 0 || !strings.Contains(fNo.out.String(), "audit: 0 errors") || startsNo() != 0 {
			t.Fatalf("host audit from a checkout's zn: code=%d starts=%d stdout=%q stderr=%q", code, startsNo(), fNo.out.String(), fNo.errOut.String())
		}

		// A standalone zn (c0524: once "with embedded payload"): host audit executes natively in Go with zero child
		// engine starts.
		f, hostDir, bare := initedHost(t)
		f.d.hasAssets = func() bool { return true }
		starts := childStarts(t, f)

		f.out.Reset()
		f.errOut.Reset()
		if code, n := run([]string{"audit"}, f.d), starts(); code != 0 || !strings.Contains(f.out.String(), "audit: 0 errors") || n != 0 {
			t.Fatalf("clean host audit: code=%d starts=%d stdout=%q stderr=%q", code, n, f.out.String(), f.errOut.String())
		}

		// Push a broken ticket and verify native Go host audit exits 1 with absolute path in tracker worktree.
		other := filepath.Join(resolved(t), "other")
		gitOut(t, filepath.Dir(other), "clone", "-q", bare, other)
		if err := os.MkdirAll(filepath.Join(other, ".trackers", "up", "issues", "f0009"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(other, ".trackers", "up", "issues", "f0009", "f0009.md"), []byte("no front matter\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		gitOut(t, other, "add", "-A")
		gitOut(t, other, "commit", "-q", "-m", "broken ticket")
		gitOut(t, other, "push", "-q", "origin", "main")

		f.out.Reset()
		f.errOut.Reset()
		if code, n := run([]string{"audit"}, f.d), starts(); code != 1 || n != 0 {
			t.Fatalf("broken host audit: code=%d starts=%d stdout=%q stderr=%q", code, n, f.out.String(), f.errOut.String())
		}
		wantPath := filepath.Join(hostDir, ".trackers", ".worktree", "zn", ".trackers", "up", "issues", "f0009")
		if !strings.Contains(f.out.String(), wantPath) {
			t.Fatalf("broken host audit stdout lacks absolute worktree path %q:\n%s", wantPath, f.out.String())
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

local function seedLocalFixture(base: string): string
	local origin = `{base}/origin.git`
	local repo = `{base}/repo`
	process.exec("git", { "init", "-q", "--bare", origin })
	fs.writeDir(repo)
	process.exec("git", { "init", "-q", "-b", "main", repo })
	assert(fs.isDir(`{repo}/.git`), `expected fixture git dir at {repo}/.git`)
	fixture.git(repo, { "config", "--file", `{repo}/.git/config`, "user.name", "c0547-ac4" })
	fixture.git(repo, { "config", "--file", `{repo}/.git/config`, "user.email", "c0547-ac4@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })

	fs.writeDir(`{repo}/z-nile`)
	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeFile(`{repo}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
	fs.writeFile(`{repo}/.models.toml`, SELF_MODELS_TOML)
	fs.writeDir(`{repo}/.trackers`)
	fs.writeFile(`{repo}/.trackers/next`, "issue 12 a-b-c\nraft 2 d-e-f\n")

	-- Skills, hooks, verifier, lessons
	fs.writeDir(`{repo}/z-nile/skills/z-design/lessons`)
	fs.writeFile(
		`{repo}/z-nile/skills/z-design/SKILL.md`,
		"---\nname: z-design\ndescription: Design\n---\n\n# Design\n"
	)
	fs.writeFile(`{repo}/z-nile/skills/graduated.tsv`, "")
	fs.writeFile(`{repo}/z-nile/skills/legacy-lessons.txt`, "z-design/sample-rule\n")
	fs.writeFile(
		`{repo}/z-nile/skills/z-design/lessons/sample-rule.md`,
		"---\ntitle: Sample rule\nwhen: design\ntags: [guard]\ncheck: Does sample rule hold?\n---\n\nBody.\n"
	)
	fs.writeDir(`{repo}/.claude/skills`)
	process.exec("ln", { "-s", "../../z-nile/skills/z-design", `{repo}/.claude/skills/z-design` })
	fs.writeDir(`{repo}/.agents/agents`)
	fs.writeFile(`{repo}/.agents/skills.json`, '{\n  "entries": [\n    { "path": "z-nile/skills" }\n  ]\n}\n')
	fs.writeFile(
		`{repo}/.claude/settings.json`,
		'{"hooks":{"PreToolUse":[{"matcher":"Bash|Monitor","hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"Edit|Write|MultiEdit","hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh"}]}],"SessionEnd":[{"hooks":[{"type":"command","command":"$CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh"}]}]}}\n'
	)
	fs.writeFile(
		`{repo}/.agents/hooks.json`,
		'{"default":{"PreToolUse":[{"matcher":"run_command","hooks":[{"type":"command","command":"../scripts/hooks/pre-bash.sh"}]}],"PostToolUse":[{"matcher":"write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file","hooks":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}]}],"PreInvocation":[{"type":"command","command":"../scripts/hooks/post-edit.sh"}],"Stop":[{"type":"command","command":"../scripts/hooks/session-end.sh"}]}}\n'
	)
	fs.writeFile(
		`{repo}/.agents/agents/verifier.md`,
		"---\nname: verifier\ndescription: Verifier\nsubagent: true\nmainAgent: false\ncommandExecutionPolicy: sandbox\ntools:\n  - read_file\n  - run_command\n---\n\n# Verifier\n"
	)
	fs.writeDir(`{repo}/scripts/hooks`)
	for _, script in { "pre-bash.sh", "post-edit.sh", "session-end.sh" } do
		local p = `{repo}/scripts/hooks/{script}`
		fs.writeFile(p, "#!/usr/bin/env bash\nexit 0\n")
		process.exec("chmod", { "+x", p })
	end

	-- Active issue c0010 + raft R0001 + finished layer R0001/1/c0010
	fs.writeDir(`{repo}/.trackers/z-nile/issues/active/c0010/acceptance`)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0010/c0010.md`,
		"---\nid: c0010\ntype: chore\ntitle: Demo layer\nslug: demo-layer\nraft: R0001\ndepends_on: []\nemergent: false\nrisk: normal\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# c0010: Demo layer\n\n## Problem\n- Must pass.\n\n## Solution\n- Pass it.\n\n## Design\nDetails.\n\n## Unknowns & experiments\n- E1 (read): read repo.\n\n## Regression guard\nOverrides: none\n\n## Test plan\n- acceptance/demo.spec.luau :: works -> AC1\nMutants: mutants.md\n\n## Acceptance criteria\n\n### Checked\n- AC1: works\n\n## Steelman\nSimpler: none simpler.\n"
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0010/check.sh`,
		'#!/usr/bin/env bash\ncheck "AC1: works" true\nfinish\n'
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau`,
		'--!strict\nit("works", function() end)\n'
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0010/design-review-001.md`,
		"# Review 001: c0010 (design mode)\n\n### F1 [low] Minor wording.\nErred: z-design\nUpstream: none\n\nVerdict: approve\n"
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0010/harvest.md`,
		"- design-review-001 F1 (erred z-design): z-design/sample-rule\n"
	)
	fs.writeDir(`{repo}/.trackers/z-nile/rafts/active/R0001`)
	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/active/R0001/R0001.md`,
		"---\nid: R0001\ntype: chore\ntitle: Demo raft\nslug: demo-raft\nissues: [c0010]\ndesign: ready\ncreated: 2026-12-01\nstatus: active-a-b-c\n---\n\n# R0001: Demo raft\n\n## Order & dependencies\n1. c0010\n"
	)
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "tracker: new c0010 demo-layer" })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })

	fixture.git(repo, { "checkout", "-q", "-b", "R0001/1/c0010" })
	fs.writeFile(`{repo}/z-nile/file.txt`, "x\n")
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/active/c0010/results.txt`,
		".trackers/z-nile/issues/active/c0010/acceptance/demo.spec.luau\n\tworks\n"
	)
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "c0010: Demo layer" })
	fixture.git(repo, { "push", "-q", "origin", "R0001/1/c0010" })
	fixture.git(repo, { "checkout", "-q", "main" })
	return repo
end

return t.spec(
	"c0547 AC4 cmd/zn native dispatch, host front-door, and Luau/commands.go preservation",
	function(it)
		it(
			"cmd/zn dispatches all 10 Wave A3 commands natively without Lune or Perl, preserves host allowlist and native host audit, and keeps legacy Luau and commands.go clean",
			function()
				local top = checkout()

				-- 1. Wiring files exist
				t.expect(fs.isFile(`{top}/z-nile/go/cmd/zn/wave_a3.go`)).toBe(true)
				t.expect(fs.isFile(`{top}/z-nile/go/cmd/zn/wave_a3_test.go`)).toBe(true)

				-- 2. Run cmd/zn Go tests + sequestered host/GuardRepoRoot acceptance test in a copy under .cache
				local home = fixture.physical(".") :: string
				local base = `{home}/.cache/c0547-cmd-dispatch`
				if fs.isDir(base) then
					fs.removeDir(base)
				end
				fs.writeDir(base)
				local godir = `{base}/go`
				local cp = process.exec("cp", { "-R", `{top}/z-nile/go`, godir })
				t.expect(cp.ok).toBe(true)
				local env = goEnv(base)

				local testRes = process.exec("perl", {
					"-e",
					'$SIG{HUP} = "DEFAULT"; exec @ARGV',
					"go",
					"test",
					"-v",
					"-count=1",
					"-run",
					"^(TestWaveA3|TestOnlyWhatIsBuiltRunsInAHost|TestAuditPrintsAbsolutePaths)",
					"./cmd/zn",
				}, { cwd = godir, env = env })
				if not testRes.ok then
					error(`go test ./cmd/zn failed ({testRes.code}):\n{testRes.stdout}\n{testRes.stderr}`, 2)
				end
				t.expect(string.find(testRes.stdout, "--- PASS: TestWaveA3", 1, true) ~= nil).toBe(true)
				t.expect(string.find(testRes.stdout, "--- PASS: TestWaveA3GuardRepoRoot", 1, true) ~= nil)
					.toBe(true)
				t.expect(
					string.find(testRes.stdout, "--- PASS: TestOnlyWhatIsBuiltRunsInAHost", 1, true) ~= nil
				)
					.toBe(true)
				t.expect(
					string.find(testRes.stdout, "--- PASS: TestAuditPrintsAbsolutePaths", 1, true) ~= nil
				)
					.toBe(true)

				-- 2b. Sequestered Go acceptance test for R1 GuardRepoRoot, host 9-command refusal, and native host audit
				fs.writeFile(`{godir}/cmd/zn/c0547_dispatch_acceptance_test.go`, DISPATCH_ACCEPTANCE_GO)
				local accRes = process.exec("perl", {
					"-e",
					'$SIG{HUP} = "DEFAULT"; exec @ARGV',
					"go",
					"test",
					"-v",
					"-count=1",
					"-run",
					"^TestC0547DispatchAcceptance$",
					"./cmd/zn",
				}, { cwd = godir, env = env })
				if not accRes.ok then
					error(
						`TestC0547DispatchAcceptance failed ({accRes.code}):\n{accRes.stdout}\n{accRes.stderr}`,
						2
					)
				end
				t.expect(string.find(accRes.stdout, "--- PASS: TestC0547DispatchAcceptance ", 1, true) ~= nil)
					.toBe(true)

				-- 3. Build the native Go zn and prove all 10 Wave A3 commands execute with decoy lune/perl (exit 97) on PATH
				local goBin = `{base}/zn-native`
				local buildRes = process.exec(
					"go",
					{ "build", "-buildvcs=false", "-o", goBin, "./cmd/zn" },
					{ cwd = godir, env = env }
				)
				if not buildRes.ok then
					error(`go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`, 2)
				end

				local decoyBin = `{base}/decoybin`
				fs.writeDir(decoyBin)
				for _, tool in { "lune", "perl" } do
					local p = `{decoyBin}/{tool}`
					fs.writeFile(p, "#!/usr/bin/env bash\nexit 97\n")
					process.exec("chmod", { "+x", p })
				end
				local origPath = process.env.PATH or "/usr/bin:/bin"
				local decoyEnv: { [string]: string } = {
					PATH = `{decoyBin}:{origPath}`,
					ZN_LIVE = "off",
					ZN_CLI = "",
					CLAUDE_CODE_SESSION_ID = "",
					GROK_SESSION_ID = "",
					KIMI_SESSION_ID = "",
					ANTIGRAVITY_CONVERSATION_ID = "",
				}

				local repo = seedLocalFixture(base)
				fixture.git(repo, { "checkout", "-q", "-b", "R0001-own" })
				local zeroChecks: { { string } } = {
					{ "audit" },
					{ "skills", "--check" },
					{ "doctor", "--parity" },
					{ "model", "--can", "--cli", "claude" },
					{ "capture", "c0010" },
					{ "stack", "R0001" },
					{ "busy", "z-nile/clean-guard-path" },
					{ "check-design", "c0010" },
					{ "lessons", "--check" },
					{ "trace", "R0001" },
				}
				for _, cmdArgs in zeroChecks do
					local res = fixture.exec(repo, goBin, cmdArgs, { env = decoyEnv })
					if res.code ~= 0 then
						error(
							`native goBin {table.concat(cmdArgs, " ")} with decoy lune/perl exited {res.code}:\n{res.stdout}\n{res.stderr}`,
							2
						)
					end
					t.expect(res.code).toBe(0)
				end
				fixture.git(repo, { "checkout", "-q", "main" })
				local busyActive = fixture.exec(repo, goBin, { "busy" }, { env = decoyEnv })
				t.expect(busyActive.code).toBe(1)
				t.expect(string.find(busyActive.stdout, "raft R0001 is active", 1, true) ~= nil).toBe(true)

				-- 4. R1 black-box ZN_SPEC_TRACE recording & fail-closed invalid entry refusal (exit 2, zero writes)
				local dotCache = "." .. "cache"
				local traceOk = `{base}/tr/{dotCache}/spec-trace/ok`
				local traceFail = `{base}/tr/{dotCache}/spec-trace/fail`
				fs.writeDir(traceOk)
				fs.writeDir(traceFail)
				local okEnv = table.clone(decoyEnv)
				okEnv.ZN_SPEC_TRACE = traceOk
				local trAud = fixture.exec(repo, goBin, { "audit" }, { env = okEnv })
				t.expect(trAud.code).toBe(0)
				t.expect(fs.isFile(`{traceOk}/audit`)).toBe(true)
				local trSk = fixture.exec(repo, goBin, { "skills", "--check" }, { env = okEnv })
				t.expect(trSk.code).toBe(0)
				t.expect(fs.isFile(`{traceOk}/skills`)).toBe(true)

				local badEnv = table.clone(decoyEnv)
				badEnv.ZN_SPEC_TRACE = `{traceFail}:relative/dir`
				local trBad = fixture.exec(repo, goBin, { "audit" }, { env = badEnv })
				t.expect(trBad.code).toBe(2)
				t.expect(string.find(trBad.stderr, "ZN_SPEC_TRACE", 1, true) ~= nil).toBe(true)
				t.expect(fs.isFile(`{traceFail}/audit`)).toBe(false)
			end
		)
	end
)
