--!strict
-- c0522 AC4: cmd/zn dispatches all 9 Wave B commands natively without Lune or Perl,
-- enforces GuardRepoRoot & ZN_SPEC_TRACE (R1), preserves GitHub vs tracker release routing,
-- runs host new issue & status natively while refusing new raft, status prepared, and the other 7 (G2/R12),
-- and keeps legacy Luau and commands.go clean (G1).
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
	if realHome ~= "" and fs.isDir(`{realHome}/.rokit`) and not fs.isDir(`{home}/.rokit`) then
		local ln = process.exec("ln", { "-s", `{realHome}/.rokit`, `{home}/.rokit` })
		if not ln.ok then
			error(`symlink .rokit failed: {ln.stderr}`, 2)
		end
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

local function runGoTest(cwd: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = cwd, env = env })
end

local DISPATCH_ACCEPTANCE_GO = [==[
package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/host"
	"znile/internal/payload"
)

func packWaveBHostPayload(t *testing.T) payload.Payload {
	t.Helper()
	root := engineRoot(t)
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	realFiles := []struct {
		rel  string
		mode int64
	}{
		{"z-nile/lib/fence.sh", 0o755},
		{"z-nile/templates/issue/doc.md", 0o644},
		{"z-nile/templates/issue/check.sh", 0o755},
	}
	for _, rf := range realFiles {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rf.rel)))
		if err != nil {
			t.Fatalf("read %s: %v", rf.rel, err)
		}
		if err := tw.WriteHeader(&tar.Header{
			Name:     rf.rel,
			Mode:     rf.mode,
			Size:     int64(len(data)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	placeholders := []string{
		"z-nile/engine/main.luau",
		"z-nile/vendor/placeholder.txt",
		"z-nile/roots.luau",
		"z-nile/affected.luau",
	}
	for _, name := range placeholders {
		body := "-- placeholder\n"
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	lune := []byte("#!/bin/sh\nexit 97\n")
	tarBytes := b.Bytes()
	return payload.Payload{Lune: lune, Tar: tarBytes, ID: payload.ID(lune, tarBytes)}
}

func waveBHost(t *testing.T) (f *fake, hostDir, bare string) {
	t.Helper()
	f, hostDir, bare = initedHost(t)
	src := filepath.Join(hostDir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	f.d.cwd = func() (string, error) { return src, nil }
	f.out.Reset()
	f.errOut.Reset()
	return f, hostDir, bare
}

func TestC0522DispatchAcceptance(t *testing.T) {
	t.Run("R12_host_allows_native_new_issue_and_status_refuses_others", func(t *testing.T) {
		f, hostDir, _ := waveBHost(t)
		p := packWaveBHostPayload(t)
		f.d.embedded = func() (payload.Payload, bool) { return p, true }
		starts := 0
		f.d.exec = func(string, []string, []string) error { starts++; return nil }
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }

		for _, args := range [][]string{
			{"new", "raft", "chore", "x", "c0001"},
			{"status", "f0001", "prepared"},
			{"close", "f0001", "--reason", "x"},
			{"fold", "R0001", "f0001"},
			{"unfold", "R0001", "f0001"},
			{"recombine", "R0001", "R0002"},
			{"release", "R0001"},
			{"guess", "f0001", "--step", "design", "--open", "a", "--chose", "b", "--why", "c"},
			{"rework", "f0001", "--stage", "design", "--note", "x"},
		} {
			f.out.Reset()
			f.errOut.Reset()
			if code := run(args, f.d); code != exitRefused {
				t.Errorf("host %v: exit %d, want %d (stderr=%q)", args, code, exitRefused, f.errOut.String())
			}
		}
		if starts != 0 {
			t.Fatalf("refused host commands started child engine %d times", starts)
		}

		// Native host new issue + status with zero child engine starts
		f.out.Reset()
		f.errOut.Reset()
		if code := run([]string{"new", "issue", "f", "native-host", "--desc", "created in Go"}, f.d); code != 0 {
			t.Fatalf("host new issue: exit %d stdout=%q stderr=%q", code, f.out.String(), f.errOut.String())
		}
		work := filepath.Join(hostDir, ".trackers", ".worktree", "zn")
		if !strings.HasPrefix(strings.TrimSpace(f.out.String()), work+"/") {
			t.Errorf("host new issue printed %q, want prefix %q", f.out.String(), work+"/")
		}

		f.out.Reset()
		f.errOut.Reset()
		if code := run([]string{"status", "f0001"}, f.d); code != 0 {
			t.Fatalf("host status f0001: exit %d stderr=%q", code, f.errOut.String())
		}
		if got := strings.TrimSpace(f.out.String()); got != "new" {
			t.Errorf("host status f0001 = %q, want %q", got, "new")
		}
		if starts != 0 {
			t.Fatalf("native host new issue/status started child engine %d times", starts)
		}
	})

	t.Run("R12_host_native_ignores_process_git_and_broker_env", func(t *testing.T) {
		f, hostDir, bare := waveBHost(t)
		p := packWaveBHostPayload(t)
		f.d.embedded = func() (payload.Payload, bool) { return p, true }
		starts := 0
		f.d.exec = func(string, []string, []string) error { starts++; return nil }
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }

		hostSnap, err := openHost(t, hostDir).Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		hostRefs := gitOut(t, hostDir, "for-each-ref")
		hostHead := gitOut(t, hostDir, "symbolic-ref", "HEAD")

		t.Run("with_hostile_process_env", func(t *testing.T) {
			t.Setenv("GIT_"+"DIR", filepath.Join(hostDir, ".git"))
			t.Setenv("GIT_"+"WORK_TREE", hostDir)
			t.Setenv("ZN_PUBLISH_BROKER", "/nonexistent/broker")

			f.out.Reset()
			f.errOut.Reset()
			if code := run([]string{"new", "issue", "f", "proc-env-isolated", "--desc", "isolated"}, f.d); code != 0 {
				t.Fatalf("host new issue with hostile process env: exit %d stdout=%q stderr=%q", code, f.out.String(), f.errOut.String())
			}

			// Mark f0001 idea: challenged with idea-review-001.md on bare main (matching real idea flow before status preparing)
			{
				work := t.TempDir()
				cleanGit := func(dir string, args ...string) {
					t.Helper()
					c := exec.Command("git", args...)
					c.Dir = dir
					for _, kv := range os.Environ() {
						if !strings.HasPrefix(kv, "GIT_"+"DIR=") && !strings.HasPrefix(kv, "GIT_"+"WORK_TREE=") {
							c.Env = append(c.Env, kv)
						}
					}
					if out, err := c.CombinedOutput(); err != nil {
						t.Fatalf("git %v: %v\n%s", args, err, out)
					}
				}
				cleanGit(work, "clone", "-q", bare, "wc")
				wc := filepath.Join(work, "wc")
				cleanGit(wc, "config", "user.name", "test")
				cleanGit(wc, "config", "user.email", "test@example.invalid")
				p := filepath.Join(wc, ".trackers", "up", "issues", "f0001", "f0001.md")
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				updated := strings.Replace(string(raw), "idea: unchallenged", "idea: challenged", 1)
				if err := os.WriteFile(p, []byte(updated), 0o644); err != nil {
					t.Fatal(err)
				}
				rev := filepath.Join(wc, ".trackers", "up", "issues", "f0001", "idea-review-001.md")
				if err := os.WriteFile(rev, []byte("Verdict: approve\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				cleanGit(wc, "add", "-A")
				cleanGit(wc, "commit", "-q", "-m", "challenge f0001")
				cleanGit(wc, "push", "-q", "origin", "main")
			}

			f.out.Reset()
			f.errOut.Reset()
			if code := run([]string{"status", "f0001", "preparing"}, f.d); code != 0 {
				t.Fatalf("host status preparing with hostile process env: exit %d stdout=%q stderr=%q", code, f.out.String(), f.errOut.String())
			}
		})

		if starts != 0 {
			t.Fatalf("native host commands started child engine %d times", starts)
		}
		after, err := openHost(t, hostDir).Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if d := host.Diff(hostSnap, after); len(d) != 0 {
			t.Errorf("host tree changed under hostile process env: %v", d)
		}
		if gitOut(t, hostDir, "for-each-ref") != hostRefs || gitOut(t, hostDir, "symbolic-ref", "HEAD") != hostHead || gitOut(t, hostDir, "status", "--porcelain") != "" {
			t.Error("host git history or worktree changed under hostile process env")
		}
		doc := gitOut(t, bare, "show", "main:.trackers/up/issues/f0001/f0001.md")
		if !strings.Contains(doc, "status: preparing-") {
			t.Errorf("tracker bare main missing preparing status on f0001:\n%s", doc)
		}
	})

	t.Run("R1_guard_repo_root_all_9_commands", func(t *testing.T) {
		base := resolved(t)
		repoDir := filepath.Join(base, "repo")
		subDir := filepath.Join(repoDir, "sub")
		otherDir := filepath.Join(base, "other")
		if err := os.MkdirAll(subDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(repoDir, "z-nile"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(otherDir, 0o755); err != nil {
			t.Fatal(err)
		}
		gitOut(t, repoDir, "init", "-q", "-b", "main")
		if err := os.WriteFile(
			filepath.Join(repoDir, "z-nile", "projects.toml"),
			[]byte("retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n"),
			0o644,
		); err != nil {
			t.Fatal(err)
		}
		gitOut(t, repoDir, "add", "-A")
		gitOut(t, repoDir, "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-qm", "seed")
		gitOut(t, otherDir, "init", "-q", "-b", "main")

		all9 := [][]string{
			{"new", "issue", "f", "x"},
			{"status", "f0001"},
			{"close", "f0001", "--reason", "x"},
			{"fold", "R0001", "f0001"},
			{"unfold", "R0001", "f0001"},
			{"recombine", "R0001", "R0002"},
			{"release", "R0001"},
			{"guess", "f0001", "--step", "design", "--open", "a", "--chose", "b", "--why", "c"},
			{"rework", "--help"},
		}
		foreignGit := "GIT_" + "DIR=" + filepath.Join(otherDir, ".git")
		for _, args := range all9 {
			f := newFake(t, false)
			starts := 0
			f.d.exec = func(string, []string, []string) error { starts++; return nil }
			f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
			f.d.cwd = func() (string, error) { return subDir, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off", foreignGit)
			code := run(args, f.d)
			if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run: git's repository") || starts != 0 {
				t.Errorf("GuardRepoRoot %v: code=%d starts=%d stderr=%q", args, code, starts, f.errOut.String())
			}
		}
	})

	t.Run("R1_release_classification_preserves_github_vs_tracker", func(t *testing.T) {
		if !ClassifyReleaseArgs([]string{"--dry-run"}) {
			t.Error("release --dry-run must stay GitHub release")
		}
		if ClassifyReleaseArgs([]string{"R0001"}) {
			t.Error("release R0001 must route to tracker release")
		}
		if ClassifyReleaseArgs([]string{"R0001", "--force"}) {
			t.Error("release R0001 --force must route to tracker release")
		}
	})
}
]==]

return t.spec("c0522 AC4: cmd/zn Wave B native dispatch and host front-door", function(it)
	it(
		"cmd/zn dispatches all 9 Wave B commands natively without Lune or Perl, preserves host allowlist and native host new/status, and keeps legacy Luau and commands.go clean",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/c0522-cmd-dispatch`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Jailed ./cmd/zn unit test suite (including TestWaveB, TestWaveBGuardRepoRoot, and updated host security tests;
			-- skipping only the 7 setuid /bin/ps tests — full unskipped suite runs in check.sh outside the jail)
			local allZn = runGoTest(goDir, env, {
				"-v",
				"-count=1",
				"-skip",
				"^(TestStopAndContinueTogether|TestCtrlZWithATerminal|TestBgAfterCtrlZLeavesTheTerminalWithTheShell|TestASignalAfterTheEngineEndedIsPassedOn|TestZnInTheBackgroundLeavesTheTerminal|TestOutputToAPipeKeepsTheTerminal|TestATerminalThatIsNotZnsOwnRunsTheEngine)$",
				"./cmd/zn",
			})
			t.expect(allZn.ok).toBe(true)
			t.expect(has(allZn.stdout, "--- PASS: TestWaveBGuardRepoRoot")).toBe(true)

			-- 3. Run injected black-box acceptance test against a scratch copy of z-nile/go
			local scratchGo = `{base}/go-copy`
			local cp = process.exec("cp", { "-R", goDir, scratchGo })
			t.expect(cp.ok).toBe(true)
			fs.writeFile(`{scratchGo}/cmd/zn/c0522_dispatch_acceptance_test.go`, DISPATCH_ACCEPTANCE_GO)
			local acc = runGoTest(scratchGo, env, {
				"-count=1",
				"-run",
				"TestC0522DispatchAcceptance",
				"./cmd/zn",
			})
			t.expect(acc.ok).toBe(true)

			-- 4. Payload-less native binary enforces ZN_SPEC_TRACE fail-closed (exit 2) and writes valid trace
			local goBin = `{base}/zn-go`
			local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(build.ok).toBe(true)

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
			fixture.git(work, { "add", "-A" })
			fixture.git(work, { "commit", "-qm", "seed" })

			local badTrace = fixture.exec(work, goBin, { "rework", "--help" }, {
				env = { ZN_LIVE = "off", ZN_SPEC_TRACE = "/tmp/not-a-cache-trace" },
			})
			t.expect(badTrace.code).toBe(2)

			local traceDir = `{work}/.cache/spec-trace/c0522`
			fs.writeDir(traceDir)
			local okTrace = fixture.exec(work, goBin, { "rework", "--help" }, {
				env = { ZN_LIVE = "off", ZN_SPEC_TRACE = traceDir },
			})
			t.expect(okTrace.code).toBe(0)
			t.expect(fs.isFile(`{traceDir}/rework`)).toBe(true)

			-- 5. Decoy lune (exit 97) and perl (exit 98) first on PATH: all 9 commands run natively in Go
			local decoyBin = `{base}/decoy-bin`
			fs.writeDir(decoyBin)
			fs.writeFile(`{decoyBin}/lune`, '#!/bin/sh\necho "DECOY_LUNE_INVOKED" >&2\nexit 97\n')
			fs.writeFile(`{decoyBin}/perl`, '#!/bin/sh\necho "DECOY_PERL_INVOKED" >&2\nexit 98\n')
			process.exec("chmod", { "+x", `{decoyBin}/lune`, `{decoyBin}/perl` })
			local decoyPath = `{decoyBin}:{process.env.PATH or "/usr/bin:/bin"}`

			local decoyRoot = `{base}/decoy-repo`
			local bare = `{decoyRoot}/origin.git`
			local mainDir = `{decoyRoot}/main`
			local wtDir = `{decoyRoot}/wt`
			fs.writeDir(bare)
			fs.writeDir(mainDir)
			process.exec("git", { "init", "-q", "--bare", "-b", "main", bare })
			process.exec("git", { "init", "-q", "-b", "main", mainDir })
			fixture.git(mainDir, { "config", "user.name", "Decoy Tester" })
			fixture.git(mainDir, { "config", "user.email", "decoy@example.invalid" })
			fixture.git(mainDir, { "remote", "add", "origin", bare })
			fs.writeDir(`{mainDir}/z-nile`)
			for _, sub in { "lib", "templates" } do
				local cpSub = process.exec("cp", { "-R", `{top}/z-nile/{sub}`, `{mainDir}/z-nile/{sub}` })
				t.expect(cpSub.ok).toBe(true)
			end
			fs.writeFile(`{mainDir}/.gitignore`, ".cache/\n")
			fs.writeFile(
				`{mainDir}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{mainDir}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues`)
			fs.writeDir(`{mainDir}/.trackers/z-nile/rafts`)
			fs.writeFile(`{mainDir}/.trackers/next`, "issue 50 seed-alpha-beta\nraft 50 seed-gamma-delta\n")
			local checkSh =
				'#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'
			local function seedIssue(id: string, raft: string)
				local d = `{mainDir}/.trackers/z-nile/issues/{id}`
				fs.writeDir(d)
				fs.writeFile(
					`{d}/{id}.md`,
					table.concat({
						"---",
						`id: {id}`,
						"type: chore",
						`title: Item {id}`,
						`slug: item-{id}`,
						`raft: {raft}`,
						"depends_on: []",
						"risk: normal",
						"size: 20",
						"emergent: false",
						"design: ready",
						"created: 2026-12-01",
						"idea: challenged",
						"status: prepared-amber-otter-lynx",
						"---",
						"",
						`# {id}: Item {id}`,
						"",
						"## Problem",
						"Problem.",
						"",
						"## Solution",
						"Solution.",
						"",
						"## Design",
						"Design.",
						"",
						"## Regression guard",
						"Overrides: none",
						"",
						"## Test plan",
						"- check.sh :: AC1 -> AC1",
						"Mutants: mutants.md",
						"",
						"## Acceptance criteria",
						"- AC1: ok",
						"",
					}, "\n")
				)
				fs.writeFile(`{d}/check.sh`, checkSh)
				process.exec("chmod", { "+x", `{d}/check.sh` })
			end
			local function seedRaft(id: string, issues: string)
				local d = `{mainDir}/.trackers/z-nile/rafts/{id}`
				fs.writeDir(d)
				fs.writeFile(
					`{d}/{id}.md`,
					table.concat({
						"---",
						`id: {id}`,
						"type: chore",
						`title: Raft {id}`,
						`slug: raft-{id}`,
						"single: false",
						`issues: [{issues}]`,
						"design: ready",
						"created: 2026-12-01",
						"status: prepared-amber-otter-lynx",
						"---",
						"",
						`# {id}: Raft {id}`,
						"",
						"## Theme",
						"Theme.",
						"",
						"## Order & dependencies",
						issues,
						"",
					}, "\n")
				)
				fs.writeFile(`{d}/check.sh`, checkSh)
				process.exec("chmod", { "+x", `{d}/check.sh` })
			end
			seedIssue("c0010", "R0010")
			seedIssue("c0011", "R0020")
			seedIssue("c0012", "")
			seedIssue("c0013", "")
			seedRaft("R0010", "c0010")
			seedRaft("R0020", "c0011")
			fixture.git(mainDir, { "add", "-A" })
			fixture.git(mainDir, { "commit", "-qm", "seed" })
			fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "work", wtDir, "origin/main" })
			fixture.git(wtDir, { "config", "user.name", "Decoy Tester" })
			fixture.git(wtDir, { "config", "user.email", "decoy@example.invalid" })

			local decoyEnv: { [string]: string } = {
				PATH = decoyPath,
				ZN_LIVE = "off",
				ZN_CLI = "",
				ZN_DISPATCH = "",
				ZN_APPROVE_SESSION = "",
				ZN_APPROVE_RUN = "",
				ZN_HEADLESS = "",
				ZN_ACTOR = "",
				ZN_VIA = "",
				CLAUDECODE = "",
				AI_AGENT = "",
				CURSOR_AGENT = "",
				CLAUDE_CODE_SESSION_ID = "",
				GROK_SESSION_ID = "",
				KIMI_SESSION_ID = "",
				KIMI_CODE_SESSION_ID = "",
				ANTIGRAVITY_AGENT = "",
				ANTIGRAVITY_CONVERSATION_ID = "",
			}
			local function assertNoDecoy(label: string, r: fixture.Result)
				if
					r.code == 97
					or r.code == 98
					or has(r.stderr, "DECOY_LUNE_INVOKED")
					or has(r.stderr, "DECOY_PERL_INVOKED")
				then
					error(`{label} invoked decoy lune/perl (code={r.code}): {r.stderr}`, 2)
				end
				if r.code ~= 0 then
					error(`{label} failed (code={r.code}): stdout={r.stdout} stderr={r.stderr}`, 2)
				end
				t.expect(r.code).toBe(0)
			end

			assertNoDecoy(
				"new",
				fixture.exec(
					wtDir,
					goBin,
					{ "new", "issue", "f", "decoy-created", "--desc", "native", "--project", "z-nile" },
					{ env = decoyEnv }
				)
			)
			assertNoDecoy("status", fixture.exec(wtDir, goBin, { "status", "c0010" }, { env = decoyEnv }))
			assertNoDecoy(
				"fold",
				fixture.exec(wtDir, goBin, { "fold", "R0010", "c0012" }, { env = decoyEnv })
			)
			assertNoDecoy(
				"unfold",
				fixture.exec(wtDir, goBin, { "unfold", "R0010", "c0012" }, { env = decoyEnv })
			)
			assertNoDecoy("release", fixture.exec(wtDir, goBin, { "release", "R0010" }, { env = decoyEnv }))
			fixture.git(wtDir, { "fetch", "-q", "origin", "main" })
			fixture.git(wtDir, { "reset", "--hard", "-q", "origin/main" })
			assertNoDecoy(
				"recombine",
				fixture.exec(wtDir, goBin, { "recombine", "R0010", "R0020" }, { env = decoyEnv })
			)
			assertNoDecoy(
				"close",
				fixture.exec(
					wtDir,
					goBin,
					{ "close", "c0013", "--reason", "decoy test", "--carry" },
					{ env = decoyEnv }
				)
			)
			assertNoDecoy(
				"guess",
				fixture.exec(wtDir, goBin, {
					"guess",
					"c0012",
					"--step",
					"design",
					"--open",
					"Choice",
					"--chose",
					"A",
					"--why",
					"Fast",
				}, { env = decoyEnv })
			)
			assertNoDecoy(
				"rework --help",
				fixture.exec(mainDir, goBin, { "rework", "--help" }, { env = decoyEnv })
			)
			assertNoDecoy(
				"rework pty",
				fixture.exec(mainDir, "script", {
					"-q",
					"/dev/null",
					goBin,
					"rework",
					"c0012",
					"--stage",
					"design",
					"--note",
					"decoy pty",
				}, { env = decoyEnv })
			)
		end
	)
end)
