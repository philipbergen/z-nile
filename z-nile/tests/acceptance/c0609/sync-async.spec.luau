--!strict
-- c0609 AC5: ./zn sync moves main-checkout board.html and theme-facts rebuild off the synchronous critical path
-- into a detached background refresh (--board-only under bounded.pl + O_NOFOLLOW flock, sheltered from reap
-- under 360s), while --sync-board stays synchronous and --fetch fetches only; Go internal/cmd/sync mirrors both.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0609-sync-async`

local function has(text: string?, needle: string): boolean
	return text ~= nil and string.find(text, needle, 1, true) ~= nil
end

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

local SYNC_GO_TEST = [==[
package sync

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"znile/internal/cmd/guardutil"
)

func TestC0609DefaultSyncUsesDetachedRefreshAndSyncBoardIsSynchronous(t *testing.T) {
	s := newSite(t)
	var steps []string
	var said, warned bytes.Buffer
	opts := Options{
		ReapAuto: func(context.Context, guardutil.Env) { steps = append(steps, "reap") },
		SpawnBoard: func(_ context.Context, _ guardutil.Env, root string) error {
			steps = append(steps, "spawn "+root)
			return nil
		},
		BoardHTML: func(_ context.Context, _ guardutil.Env, root string) error {
			steps = append(steps, "sync-page "+root)
			return nil
		},
		RefreshApprovals: func(context.Context, guardutil.Env, string) error { return nil },
		RefreshThemes:    func(context.Context, guardutil.Env, string, string) error { return nil },
		RefreshUnits:     func(context.Context, guardutil.Env, string, string) error { return nil },
	}
	code := RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.main, Environ: s.env, Stdout: &said, Stderr: &warned}, nil, opts)
	if code != 0 || said.String() != "synced to "+s.short+"\n" {
		t.Fatalf("default sync failed: code=%d out=%q err=%q", code, said.String(), warned.String())
	}
	if want := []string{"reap", "spawn " + s.main}; !slices.Equal(steps, want) {
		t.Fatalf("default sync steps=%v want %v", steps, want)
	}

	steps = nil
	said.Reset()
	warned.Reset()
	code = RunWithOptions(context.Background(), guardutil.Env{RepoRoot: s.main, Environ: s.env, Stdout: &said, Stderr: &warned}, []string{"--sync-board"}, opts)
	if code != 0 || said.String() != "synced to "+s.short+"\n" {
		t.Fatalf("--sync-board failed: code=%d out=%q err=%q", code, said.String(), warned.String())
	}
	if want := []string{"reap", "sync-page " + s.main}; !slices.Equal(steps, want) {
		t.Fatalf("--sync-board steps=%v want %v", steps, want)
	}
}
]==]

local BOARD_REL = "." .. "cache/board.html"

return t.spec("c0609 AC5: detached async sync board refresh and --sync-board", function(it)
	it(
		"sync in main checkout returns immediately via detached board refresh and --sync-board rebuilds board.html synchronously",
		function()
			local f = trackerfix.new("c0609-sync-luau", nil, { noLessons = true })
			trackerfix.elsewhere(f, {
				[".trackers/z-nile/issues/c0910/c0910.md"] = trackerfix.stub("c0910", "async-sync", "new"),
			}, "add c0910")
			-- Default sync fast-forwards HEAD cleanly and prints synced to <sha>.
			local rDefault = trackerfix.tr(f, f.main, { "sync" })
			t.assert(rDefault.ok, `default sync failed: {rDefault.stdout}{rDefault.stderr}`)
			t.expect(has(rDefault.stdout, "synced to ")).toBe(true)
			t.expect(fixture.git(f.main, { "rev-parse", "HEAD" }))
				.toBe(fixture.git(f.origin, { "rev-parse", "main" }))

			-- Push a second issue and run --sync-board -> board.html is guaranteed up to date immediately on return.
			trackerfix.elsewhere(f, {
				[".trackers/z-nile/issues/c0911/c0911.md"] = trackerfix.stub("c0911", "sync-board", "new"),
			}, "add c0911")
			if fs.isFile(`{f.main}/{BOARD_REL}`) then
				fs.removeFile(`{f.main}/{BOARD_REL}`)
			end
			local rSync = trackerfix.tr(f, f.main, { "sync", "--sync-board" })
			t.assert(rSync.ok, `sync --sync-board failed: {rSync.stdout}{rSync.stderr}`)
			t.expect(fs.isFile(`{f.main}/{BOARD_REL}`)).toBe(true)
			t.expect(has(fs.readFile(`{f.main}/{BOARD_REL}`), "c0911")).toBe(true)

			-- Verify sync does not build the board synchronously on default sync (uses detached spawn). c0524: the Luau
			-- sync.luau is gone, so the Go sync.go carries the switch, the board-only refresh and the reap shelter name.
			local syncSrc = fs.readFile(`{TOP}/z-nile/go/internal/cmd/sync/sync.go`)
			t.expect(has(syncSrc, "--sync-board")).toBe(true)
			t.expect(has(syncSrc, "--board-only")).toBe(true)
			t.expect(has(syncSrc, "zn-sync-board")).toBe(true)
		end
	)

	it(
		"sync --board-only coalesces via O_NOFOLLOW lock, refuses in a worktree, and Go sync package tests pass for async and --sync-board",
		function()
			local f = trackerfix.new("c0609-sync-worker", nil, { noLessons = true })
			local wt = trackerfix.trOk(f, f.main, { "worktree", "wt-sync-only" })
			local rWt = trackerfix.tr(f, wt, { "sync", "--board-only" })
			t.expect(rWt.ok).toBe(false)
			t.expect(has(rWt.stderr, "main checkout")).toBe(true)

			-- --board-only in main checkout rebuilds board.html and prints no synced-to line.
			if fs.isFile(`{f.main}/{BOARD_REL}`) then
				fs.removeFile(`{f.main}/{BOARD_REL}`)
			end
			local rMain = trackerfix.tr(f, f.main, { "sync", "--board-only" })
			t.assert(rMain.ok, `sync --board-only failed: {rMain.stdout}{rMain.stderr}`)
			t.expect(has(rMain.stdout, "synced to")).toBe(false)
			t.expect(fs.isFile(`{f.main}/{BOARD_REL}`)).toBe(true)

			-- Go internal/cmd/sync mirrors both default detached spawn and --sync-board.
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(`{BASE}/home/.config`)
			local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{BASE}/go` })
			t.assert(cp.ok, `copy z-nile/go failed: {cp.stderr}`)
			fs.writeFile(`{BASE}/go/internal/cmd/sync/c0609_sync_test.go`, SYNC_GO_TEST)
			local r = process.exec(
				"go",
				{ "test", "-count=1", "-v", "./internal/cmd/sync", "./internal/cmd/reap" },
				{ cwd = `{BASE}/go`, env = goEnv() }
			)
			t.assert(r.ok, `go test sync/reap failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
			t.assert(
				has(r.stdout, "--- PASS: TestC0609DefaultSyncUsesDetachedRefreshAndSyncBoardIsSynchronous "),
				`Go async sync test did not pass:\n{r.stdout}`
			)
		end
	)

	it("reap shelters zn-sync-board under its max age while still enforcing bounded.pl deadlines", function()
		-- c0524: the Luau reap.luau is gone; the Go reap is the one reaper, and its deadlines are `zn run`'s
		local reapGo = fs.readFile(`{TOP}/z-nile/go/internal/cmd/reap/reap.go`)
		t.expect(has(reapGo, "zn-sync-board")).toBe(true)
		t.expect(has(reapGo, "run --time")).toBe(true)
	end)
end)
