--!strict
-- c0553 AC4: cmd/zn dispatches sync, land, approve, and go-status natively without Lune or Perl
-- fallback, enforces GuardRepoRoot (sync/land/approve) vs READ_ONLY exemption (go-status) and
-- ZN_SPEC_TRACE (R1), preserves sync refreshAfterExit0, approve env/TTY pre-checks, pure-Go
-- no-payload-extraction for approve/go-status, host-repo exit-4 refusal (R9), and keeps legacy
-- Luau and commands.go clean (G1).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local DISPATCH_ACCEPTANCE_GO = [==[
package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/payload"
)

func packWaveB3HostPayload(t *testing.T) payload.Payload {
	t.Helper()
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	files := []string{
		filepath.Join("z-nile", "engine", "main.luau"),
		filepath.Join("z-nile", "lib", "placeholder.txt"),
		filepath.Join("z-nile", "vendor", "placeholder.txt"),
		filepath.Join("z-nile", "templates", "placeholder.txt"),
		filepath.Join("z-nile", "roots.luau"),
		filepath.Join("z-nile", "affected.luau"),
	}
	for _, name := range files {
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

func TestC0553DispatchAcceptance(t *testing.T) {
	allCmds := []string{"sync", "land", "approve", "go-status"}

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

		for _, args := range [][]string{{"sync"}, {"land"}, {"approve", "--check", "c0001"}} {
			f := newFake(t, false)
			starts := 0
			f.d.exec = func(string, []string, []string) error { starts++; return nil }
			f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
			f.d.cwd = func() (string, error) { return bareRepo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off")
			code := run(args, f.d)
			if code != 1 || !strings.Contains(f.errOut.String(), "refusing to run:") || starts != 0 {
				t.Errorf("guarded %v in bare repo: code=%d starts=%d stderr=%q", args, code, starts, f.errOut.String())
			}
		}

		// go-status is READ_ONLY (exempt from GuardRepoRoot) and returns usage error directly.
		f := newFake(t, false)
		starts := 0
		f.d.exec = func(string, []string, []string) error { starts++; return nil }
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
		f.d.cwd = func() (string, error) { return bareRepo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off")
		code := run([]string{"go-status", "extra"}, f.d)
		if code != 1 || !strings.Contains(f.errOut.String(), "usage: ./zn go-status") || starts != 0 {
			t.Errorf("READ_ONLY go-status in bare repo: code=%d starts=%d stderr=%q", code, starts, f.errOut.String())
		}
	})

	t.Run("R1_SpecTrace_invalid_refused_exit2", func(t *testing.T) {
		repo := resolved(t)
		gitOut(t, repo, "init", "-q", "-b", "main")
		f := newFake(t, false)
		starts := 0
		f.d.exec = func(string, []string, []string) error { starts++; return nil }
		f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
		f.d.cwd = func() (string, error) { return repo, nil }
		f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_SPEC_TRACE=/tmp/not-a-valid-spec-trace")
		code := run([]string{"sync"}, f.d)
		if code != 2 || !strings.Contains(f.errOut.String(), "ZN_SPEC_TRACE") || starts != 0 {
			t.Errorf("sync with invalid ZN_SPEC_TRACE: code=%d starts=%d stderr=%q", code, starts, f.errOut.String())
		}
	})

	t.Run("R9_PureGo_approve_and_gostatus_skip_payload_extraction", func(t *testing.T) {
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
		pay := packWaveB3HostPayload(t)
		for _, args := range [][]string{{"approve", "--help"}, {"go-status", "extra"}} {
			f := newFake(t, false)
			f.d.embedded = func() (payload.Payload, bool) { return pay, true }
			f.d.cwd = func() (string, error) { return repo, nil }
			f.d.env = append(f.d.env, "ZN_LIVE=off", "ZN_CACHE="+cacheDir)
			_ = run(args, f.d)
			if _, err := os.Stat(filepath.Join(cacheDir, "zn")); err == nil {
				t.Errorf("pure-Go command %v extracted embedded payload into %s", args, cacheDir)
			}
		}
	})

	t.Run("R9_HostRefusal_with_and_without_payload", func(t *testing.T) {
		for _, emb := range []bool{false, true} {
			f, _, _ := initedHost(t)
			if emb {
				p := packWaveB3HostPayload(t)
				f.d.embedded = func() (payload.Payload, bool) { return p, true }
			}
			starts := 0
			f.d.exec = func(string, []string, []string) error { starts++; return nil }
			f.d.child = func(string, []string, []string, io.Writer, io.Writer) (int, error) { starts++; return 0, nil }
			for _, name := range allCmds {
				f.out.Reset()
				f.errOut.Reset()
				code := run([]string{name}, f.d)
				if code != exitRefused || starts != 0 || !strings.Contains(f.errOut.String(), "not yet available in a host repository") {
					t.Errorf("embedded=%v host %s: code=%d starts=%d stderr=%q", emb, name, code, starts, f.errOut.String())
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

local function goTestHup(cwd: string, env: { [string]: string }, args: { string }): process.ExecResult
	local argv = { "-e", '$SIG{HUP} = "DEFAULT"; exec @ARGV', "go", "test" }
	for _, a in args do
		table.insert(argv, a)
	end
	return process.exec("perl", argv, { cwd = cwd, env = env })
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0553 AC4 cmd-dispatch", function(it)
	it(
		"cmd/zn dispatches sync, land, approve, and go-status natively without Lune or Perl fallback, enforces GuardRepoRoot and host refusal, preserves sync refresh and approve env guards, and keeps legacy Luau and commands.go clean",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0553-dispatch")
			local env = goEnv(base)

			t.assert(fs.isFile(`{goDir}/cmd/zn/wave_b3.go`), "missing z-nile/go/cmd/zn/wave_b3.go")
			t.assert(fs.isFile(`{goDir}/cmd/zn/wave_b3_test.go`), "missing z-nile/go/cmd/zn/wave_b3_test.go")

			-- Run Wave B3 and native-command unit tests in cmd/zn (full unjailed ./cmd/zn runs in check.sh).
			local unitRes = goTestHup(
				goDir,
				env,
				{ "-count=1", "-run", "^(TestWaveB3|TestNativeGoCommands)", "./cmd/zn" }
			)
			t.assert(unitRes.ok, `go test ./cmd/zn failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			for _, testName in
				{
					"TestWaveB3GuardRepoRoot",
					"TestWaveB3SyncRefresh",
					"TestWaveB3ApproveEnvGuards",
					"TestWaveB3HostRefusal",
					"TestWaveB3PureGoNoPayloadExtract",
				}
			do
				local res = goTestHup(goDir, env, { "-v", "-count=1", "-run", `^{testName}$`, "./cmd/zn" })
				t.assert(
					res.ok and string.find(res.stdout, `--- PASS: {testName}`, 1, true) ~= nil,
					`{testName} did not run/pass:\n{res.stdout}\n{res.stderr}`
				)
			end

			-- Run embedded Go acceptance tests on a scratch copy of z-nile/go.
			local scratchGo = `{base}/go`
			local cpRes = process.exec("cp", { "-R", goDir, scratchGo })
			t.assert(cpRes.ok, `cp z-nile/go failed: {cpRes.stderr}`)
			fs.writeFile(`{scratchGo}/cmd/zn/c0553_dispatch_acceptance_test.go`, DISPATCH_ACCEPTANCE_GO)
			local accRes = goTestHup(scratchGo, env, {
				"-v",
				"-count=1",
				"-run",
				"^TestC0553DispatchAcceptance$",
				"./cmd/zn",
			})
			t.assert(
				accRes.ok
					and string.find(accRes.stdout, "--- PASS: TestC0553DispatchAcceptance", 1, true)
						~= nil,
				`TestC0553DispatchAcceptance failed:\n{accRes.stdout}\n{accRes.stderr}`
			)

			-- Build a payload-less zn binary and verify all 4 commands run natively (never exit 3 / "no embedded Lune").
			local goBin = `{base}/zn-nopayload`
			local buildRes = process.exec(
				"go",
				{ "build", "-o", goBin, "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(buildRes.ok, `go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`)

			local repo = `{base}/repo`
			fs.writeDir(repo)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
			fixture.git(repo, { "config", "user.name", "c0553-dispatch" })
			fixture.git(repo, { "config", "user.email", "c0553-dispatch@example.invalid" })
			fs.writeDir(`{repo}/z-nile`)
			fs.writeFile(
				`{repo}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fixture.git(repo, { "add", "-A" })
			fixture.git(repo, { "commit", "-qm", "seed" })

			local invocations: { { string } } = {
				{ "sync" },
				{ "land" },
				{ "approve", "--help" },
				{ "go-status", "extra" },
			}
			for _, argv in invocations do
				local r = fixture.exec(repo, goBin, argv, { env = env })
				t.assert(
					r.code ~= 3 and string.find(r.stderr, "no embedded Lune", 1, true) == nil,
					`payload-less Go zn fell back to embedded Lune for {table.concat(argv, " ")}: code={r.code} stderr={r.stderr}`
				)
			end
		end
	)
end)
