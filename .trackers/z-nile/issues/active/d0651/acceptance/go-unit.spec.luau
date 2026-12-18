--!strict
-- d0651 AC3: guard_test.go contains no legacy wrap marker and the exported Go wrapper
-- predicates, guardutil wrapper helpers, and wrap.Run refusals satisfy the contract.
-- Requires only @tests/lib/* and @lune/* (c0460). Fixture under .cache/d0651-go-unit.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

local GUARDUTIL_CONTRACT_GO = [==[
package guardutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/wrapper"
)

func TestWrapperContractPredicatesAndHelpers(t *testing.T) {
	if !wrapper.IsWrapperDirPath("/repo/z-nile/bin") || !wrapper.IsWrapperDirPath("/repo/Z-Nile/Bin/") || !wrapper.IsWrapperDirPath("z-nile/bin") {
		t.Fatal("IsWrapperDirPath must match z-nile/bin case-insensitively")
	}
	if wrapper.IsWrapperDirPath("/usr/bin") || wrapper.IsWrapperDirPath("/repo/z-nile/bin/extra") {
		t.Fatal("IsWrapperDirPath false positive")
	}
	if !wrapper.IsWrapperToolPath("/repo/z-nile/bin/git") || !wrapper.IsWrapperToolPath("/repo/Z-Nile/Bin/GH") || !wrapper.IsWrapperToolPath("z-nile/bin/git") {
		t.Fatal("IsWrapperToolPath must match z-nile/bin/{git,gh} case-insensitively")
	}
	if !wrapper.IsBareCommand("git") || wrapper.IsBareCommand("./git") || wrapper.IsBareCommand("/usr/bin/git") {
		t.Fatal("IsBareCommand mismatch")
	}
	if !wrapper.HasWrapperMarker([]byte("#!/usr/bin/env bash\n# git (z-nile wrapper)\n")) {
		t.Fatal("HasWrapperMarker must detect #! script with marker")
	}
	if wrapper.HasWrapperMarker([]byte("\xcf\xfa\xed\xfe(z-nile wrapper)")) {
		t.Fatal("HasWrapperMarker must ignore non-script binary")
	}

	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "z-nile", "bin")
	sharedBin := filepath.Join(tmp, "shared-bin")
	realBin := filepath.Join(tmp, "real-bin")
	for _, d := range []string{znBin, sharedBin, realBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	wrapGit := filepath.Join(znBin, "git")
	if err := os.WriteFile(wrapGit, []byte("#!/usr/bin/env bash\necho 'git (z-nile wrapper)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	realGit := filepath.Join(realBin, "git")
	if err := os.WriteFile(realGit, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	symWrapGit := filepath.Join(sharedBin, "git")
	if err := os.Symlink(wrapGit, symWrapGit); err != nil {
		t.Fatal(err)
	}
	loopA := filepath.Join(tmp, "loop-a")
	loopB := filepath.Join(tmp, "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}

	if !IsWrapperBinDir(znBin) {
		t.Fatal("IsWrapperBinDir must match z-nile/bin")
	}
	if IsWrapperBinDir(sharedBin) {
		t.Fatal("IsWrapperBinDir must NOT drop shared bin dir containing symlinked wrapper")
	}
	for _, bad := range []string{"git", wrapGit, symWrapGit, loopA, "./z-nile/bin/git", filepath.Join(tmp, "missing", "Z-Nile", "Bin", "GIT")} {
		why := CheckWrapperTool(tmp, bad)
		if !strings.Contains(why, "refusing to recurse") {
			t.Fatalf("CheckWrapperTool(%q, %q) = %q, want refusal", tmp, bad, why)
		}
	}
	if !IsWrapperTool(wrapGit) || IsWrapperTool(realGit) {
		t.Fatal("IsWrapperTool mismatch on wrapper vs real binary")
	}
	pathEnv := strings.Join([]string{znBin, sharedBin, realBin}, string(os.PathListSeparator))
	got := ResolveRealBinInDir(tmp, "git", pathEnv)
	wantReal, err := filepath.EvalSymlinks(realGit)
	if err != nil {
		wantReal = realGit
	}
	if got != wantReal {
		t.Fatalf("ResolveRealBinInDir = %q, want %q", got, wantReal)
	}
	if empty := ResolveRealBinInDir(tmp, "git", strings.Join([]string{znBin, sharedBin}, string(os.PathListSeparator))); empty != "" {
		t.Fatalf("ResolveRealBinInDir with only wrappers = %q, want empty", empty)
	}
}
]==]

local WRAP_CONTRACT_GO = [==[
package wrap

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestWrapperContractWrapRunRefusals(t *testing.T) {
	tmp := t.TempDir()
	znBin := filepath.Join(tmp, "z-nile", "bin")
	if err := os.MkdirAll(znBin, 0o755); err != nil {
		t.Fatal(err)
	}
	wrapGit := filepath.Join(znBin, "git")
	if err := os.WriteFile(wrapGit, []byte("#!/usr/bin/env bash\necho 'git (z-nile wrapper)'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	loopA := filepath.Join(tmp, "loop-a")
	loopB := filepath.Join(tmp, "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"git", wrapGit, "./z-nile/bin/git", loopA} {
		var errb bytes.Buffer
		code := Run(context.Background(), guardutil.Env{
			RepoRoot: tmp,
			Environ:  []string{"ZN_REAL_GIT=" + bad},
			Stdin:    strings.NewReader(""),
			Stdout:   &bytes.Buffer{},
			Stderr:   &errb,
		}, []string{"--", "git", "--version"})
		if code != 2 || !strings.Contains(errb.String(), "ZN_REAL_GIT") || !strings.Contains(errb.String(), "refusing to recurse") {
			t.Fatalf("wrap.Run(git, %q) = code %d stderr %q", bad, code, errb.String())
		}
	}
}
]==]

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

return t.spec("d0651 AC3: Go wrapper contract and guard_test hygiene", function(it)
	it(
		"guard_test has no legacy wrap marker and sequestered Go contract tests pass for wrapper, guardutil, and wrap",
		function()
			local guardTest = fs.readFile(`{TOP}/z-nile/go/internal/cmd/dispatch/guard_test.go`)
			t.expect(has(guardTest, "wrap." .. "luau")).toBe(false)

			local home = fixture.physical(".") :: string
			local base = `{home}/.cache/d0651-go-unit`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local godir = `{base}/go`
			t.expect(process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir }).ok).toBe(true)
			fs.writeFile(`{godir}/internal/cmd/guardutil/wrapper_contract_test.go`, GUARDUTIL_CONTRACT_GO)
			fs.writeFile(`{godir}/internal/cmd/wrap/wrapper_contract_test.go`, WRAP_CONTRACT_GO)

			local res = process.exec("bash", {
				"-c",
				'source "$1" && pickman_signal_jail -- go test -v -count=1 -run "^TestWrapperContract" ./internal/cmd/guardutil ./internal/cmd/wrap',
				"_",
				`{TOP}/z-nile/lib/fence.sh`,
			}, {
				cwd = godir,
				env = goEnv(base),
			})
			if not res.ok then
				error(`Go wrapper contract tests failed:\n{res.stdout}\n{res.stderr}`, 2)
			end
			t.expect(has(res.stdout, "--- PASS: TestWrapperContractPredicatesAndHelpers ")).toBe(true)
			t.expect(has(res.stdout, "--- PASS: TestWrapperContractWrapRunRefusals ")).toBe(true)
		end
	)
end)
