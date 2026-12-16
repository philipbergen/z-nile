--!strict
-- d0634 AC6: Go `gitx`, `host`, `gittest`, `cli`, `stateutil`, `guardutil`, `projects`, `cmd/zn`,
-- and test helpers prefer the real Mach-O developer-dir `git` ahead of `/usr/bin/git` on Darwin
-- whenever `/usr/bin/git` is Apple's `xcrun` shim and a real developer-dir `git` binary exists,
-- without overriding earlier PATH entries, breaking `host.CleanPath`, breaking `cmd/zn` when
-- `d.env` omits `PATH`, or injecting `git` when `/usr/bin` is absent.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0634-go-gitpath.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = process.env.TMPDIR or tmp,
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

local GITX_TEST_GO = [==[
package gitx_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/gitx"
)

func expectedDarwinGit() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	for _, c := range gitx.DarwinRealGitCandidates {
		if st, err := os.Stat(c); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 && !gitx.IsXcrunGitShim(c) {
			return c
		}
	}
	return ""
}

func TestD0634GitxDarwinGitResolution(t *testing.T) {
	// 1. IsXcrunGitShim distinguishes synthetic shim (both markers) from non-shim and > 1 MiB binaries on every OS.
	tmp := t.TempDir()
	fakeShim := filepath.Join(tmp, "shim-git")
	fakeShimMarker2 := filepath.Join(tmp, "shim-git-marker2")
	fakeOversize := filepath.Join(tmp, "oversize-git")
	fakeReal := filepath.Join(tmp, "real-git")
	if err := os.WriteFile(fakeShim, []byte("#!/bin/sh\n# /usr/lib/libxcselect.dylib\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeShimMarker2, []byte("#!/bin/sh\n# com.apple.dt.xcode_select.tool-shim\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	oversizeHead := "#!/bin/sh\n# libxcselect.dylib\n"
	oversizeBody := append([]byte(oversizeHead), make([]byte, 1048577-len(oversizeHead))...)
	if err := os.WriteFile(fakeOversize, oversizeBody, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fakeReal, []byte("#!/bin/sh\necho real\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !gitx.IsXcrunGitShim(fakeShim) {
		t.Fatal("IsXcrunGitShim(fakeShim) = false, want true")
	}
	if !gitx.IsXcrunGitShim(fakeShimMarker2) {
		t.Fatal("IsXcrunGitShim(fakeShimMarker2) = false, want true")
	}
	if gitx.IsXcrunGitShim(fakeOversize) {
		t.Fatal("IsXcrunGitShim(1048577-byte file) = true, want false (1 MiB size cap)")
	}
	if gitx.IsXcrunGitShim(fakeReal) {
		t.Fatal("IsXcrunGitShim(fakeReal) = true, want false")
	}

	// 2. LookGitInEnv with empty PATH fails closed (ErrNotFound).
	if _, err := gitx.LookGitInEnv(tmp, []string{"PATH="}); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("LookGitInEnv(PATH='') = %v, want ErrNotFound", err)
	}

	// 3. Earlier custom git on PATH always wins over developer-dir git.
	customDir := t.TempDir()
	customGit := filepath.Join(customDir, "git")
	if err := os.WriteFile(customGit, []byte("#!/bin/sh\necho custom\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gotCustom, err := gitx.LookGitInEnv(tmp, []string{"PATH=" + customDir + ":/usr/bin:/bin"})
	if err != nil || gotCustom != customGit {
		t.Fatalf("LookGitInEnv(custom:/usr/bin) = (%q, %v), want %q", gotCustom, err, customGit)
	}

	// 4. PreferRealGitPath leaves PATH untouched when /usr/bin is absent.
	if got := gitx.PreferRealGitPath("/tmp/only:/bin"); got != "/tmp/only:/bin" {
		t.Fatalf("PreferRealGitPath without /usr/bin = %q, want unchanged", got)
	}

	// 5. On Darwin with real xcrun /usr/bin/git and developer-dir git: upgrade /usr/bin/git.
	want := expectedDarwinGit()
	if want == "" || !gitx.IsXcrunGitShim("/usr/bin/git") {
		return
	}
	if got := gitx.PreferRealGit("/usr/bin/git"); got != want {
		t.Fatalf("PreferRealGit(/usr/bin/git) = %q, want %q", got, want)
	}
	if got := gitx.PreferRealGit(customGit); got != customGit {
		t.Fatalf("PreferRealGit(customGit) = %q, want unchanged %q", got, customGit)
	}
	gotLook, err := gitx.LookGitInEnv(tmp, []string{"PATH=/usr/bin:/bin"})
	if err != nil || gotLook != want {
		t.Fatalf("LookGitInEnv(PATH=/usr/bin:/bin) = (%q, %v), want %q", gotLook, err, want)
	}
	gotDefault, err := gitx.LookGitInEnv(tmp, []string{"HOME=" + tmp})
	if err != nil || gotDefault != want {
		t.Fatalf("LookGitInEnv(no PATH key) = (%q, %v), want %q", gotDefault, err, want)
	}
	wantDir := filepath.Dir(want)
	if got := gitx.PreferRealGitPath(customDir + ":/usr/bin:/bin"); got != customDir+":"+wantDir+":/usr/bin:/bin" {
		t.Fatalf("PreferRealGitPath(custom:/usr/bin:/bin) = %q", got)
	}
	if got := gitx.PreferRealGitPath(wantDir + ":/usr/bin:/bin"); got != wantDir+":/usr/bin:/bin" {
		t.Fatalf("PreferRealGitPath idempotent = %q", got)
	}
	if got := gitx.PreferRealGitPath("/usr/bin:" + wantDir + ":/bin"); !strings.HasPrefix(got, wantDir+":/usr/bin") {
		t.Fatalf("PreferRealGitPath(after /usr/bin) = %q", got)
	}
}
]==]

local HOST_TEST_GO = [==[
package host

import (
	"os"
	"runtime"
	"testing"

	"znile/internal/gitx"
)

func TestD0634HostLookGitPrefersDarwinMachOGit(t *testing.T) {
	if runtime.GOOS != "darwin" || !gitx.IsXcrunGitShim("/usr/bin/git") {
		t.Skip("darwin xcrun shim only")
	}
	want := gitx.PreferRealGit("/usr/bin/git")
	if want == "/usr/bin/git" {
		t.Skip("no developer-dir git on host")
	}
	got, err := lookGit([]string{"PATH=/usr/bin:/bin"})
	if err != nil || got != want {
		t.Fatalf("host.lookGit(PATH=/usr/bin:/bin) = (%q, %v), want %q", got, err, want)
	}
	// CleanPath exact behavior must remain unchanged.
	if cp := CleanPath("./bin:/usr/bin:/bin", "/r/host"); cp != "/usr/bin:/bin" {
		t.Fatalf("host.CleanPath changed unexpectedly: %q", cp)
	}
	// Missing /usr/bin still fails closed.
	empty := t.TempDir()
	if _, err := lookGit([]string{"PATH=" + empty}); err == nil {
		t.Fatal("host.lookGit with empty dir on PATH should fail")
	}
	_ = os.Getenv("HOME")
}
]==]

local GITTEST_TEST_GO = [==[
package gittest_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/gittest"
	"znile/internal/gitx"
)

func TestD0634GittestAndHelpersPreferDarwinMachOGit(t *testing.T) {
	if runtime.GOOS != "darwin" || !gitx.IsXcrunGitShim("/usr/bin/git") {
		t.Skip("darwin xcrun shim only")
	}
	want := gitx.PreferRealGit("/usr/bin/git")
	if want == "/usr/bin/git" {
		t.Skip("no developer-dir git on host")
	}
	wantDir := filepath.Dir(want)

	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("ZN_REAL_GIT", "")
	if got := gittest.RealGit(t); got != want {
		t.Fatalf("gittest.RealGit = %q, want %q", got, want)
	}
	if cp := gittest.CleanPath(); !strings.HasPrefix(cp, wantDir+":/usr/bin") {
		t.Fatalf("gittest.CleanPath() = %q, want %s ahead of /usr/bin", cp, wantDir)
	}
	t.Setenv("ZN_REAL_GIT", "/usr/bin/git")
	if got := gittest.RealGit(t); got != want {
		t.Fatalf("gittest.RealGit with ZN_REAL_GIT=/usr/bin/git = %q, want %q", got, want)
	}

	if got, err := stateutil.LookPathInEnv("git", t.TempDir(), []string{"PATH=/usr/bin:/bin"}); err != nil || got != want {
		t.Fatalf("stateutil.LookPathInEnv(git) = (%q, %v), want %q", got, err, want)
	}
	if got := guardutil.ResolveBinInDir("", "git", "/usr/bin:/bin"); got != want {
		t.Fatalf("guardutil.ResolveBinInDir(git) = %q, want %q", got, want)
	}
}
]==]

local CMDZN_TEST_GO = [==[
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"znile/internal/gitx"
)

func TestD0634CmdZnSubdirWithoutPATHAndInitLookPath(t *testing.T) {
	// 1. appendRokitBin + gitRepoTop must still find the repo root from a subdirectory when d.env omits PATH (F7).
	home := t.TempDir()
	rokit := filepath.Join(home, ".rokit", "bin")
	if err := os.MkdirAll(rokit, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	sub := filepath.Join(repo, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	initCmd := exec.Command("git", "-C", repo, "init", "-q", "-b", "main")
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, string(out))
	}
	noPathEnv := []string{"HOME=" + home, "ZN_LIVE=off"}
	withRokit := appendRokitBin(noPathEnv, noPathEnv)
	top, rel, ok := gitRepoTop(sub, withRokit)
	wantTop, _ := filepath.EvalSymlinks(repo)
	if !ok || top != wantTop || rel != "sub" {
		t.Fatalf("gitRepoTop(sub, appendRokitBin(noPATH)) = (%q, %q, %v), want (%q, %q, true)", top, rel, ok, wantTop, "sub")
	}

	// 2. cmd/zn/init.go lookPathInEnv("git") prefers real Mach-O git on Darwin (F7).
	if runtime.GOOS == "darwin" && gitx.IsXcrunGitShim("/usr/bin/git") {
		want := gitx.PreferRealGit("/usr/bin/git")
		if want != "/usr/bin/git" {
			got, err := lookPathInEnv([]string{"PATH=/usr/bin:/bin"}, "git")
			if err != nil || got != want {
				t.Fatalf("cmd/zn lookPathInEnv(PATH=/usr/bin:/bin, git) = (%q, %v), want %q", got, err, want)
			}
		}
	}
}
]==]

return t.spec("d0634 AC6: Go gitx, host, gittest, and helpers prefer real Mach-O git on Darwin", function(it)
	it(
		"AC6: gitx, host, gittest, stateutil, and guardutil resolve real Mach-O git ahead of /usr/bin/git on Darwin without breaking earlier PATH or CleanPath",
		function()
			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0634-go-gitpath`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
			t.expect(cp.ok).toBe(true)

			fs.writeFile(`{godir}/internal/gitx/d0634_acceptance_test.go`, GITX_TEST_GO)
			fs.writeFile(`{godir}/internal/host/d0634_acceptance_test.go`, HOST_TEST_GO)
			fs.writeFile(`{godir}/internal/gittest/d0634_acceptance_test.go`, GITTEST_TEST_GO)
			fs.writeFile(`{godir}/cmd/zn/d0634_acceptance_test.go`, CMDZN_TEST_GO)

			local res = runGoTest(godir, goEnv(base), {
				"-v",
				"-count=1",
				"-run",
				"^TestD0634",
				"./internal/gitx",
				"./internal/host",
				"./internal/gittest",
				"./cmd/zn",
			})
			if not res.ok then
				error(`Go gitpath acceptance failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(string.find(res.stdout, "--- PASS: TestD0634GitxDarwinGitResolution ", 1, true) ~= nil)
				.toBe(true)
			t.expect(
				string.find(res.stdout, "--- PASS: TestD0634HostLookGitPrefersDarwinMachOGit ", 1, true)
						~= nil
					or string.find(
							res.stdout,
							"--- SKIP: TestD0634HostLookGitPrefersDarwinMachOGit ",
							1,
							true
						)
						~= nil
			).toBe(true)
			t.expect(
				string.find(res.stdout, "--- PASS: TestD0634GittestAndHelpersPreferDarwinMachOGit ", 1, true)
						~= nil
					or string.find(
							res.stdout,
							"--- SKIP: TestD0634GittestAndHelpersPreferDarwinMachOGit ",
							1,
							true
						)
						~= nil
			).toBe(true)
			t.expect(
				string.find(res.stdout, "--- PASS: TestD0634CmdZnSubdirWithoutPATHAndInitLookPath ", 1, true)
					~= nil
			).toBe(true)
		end
	)
end)
