--!strict
-- R0025 review 001 F5: the commands this raft added change a repository (ready, stop and land publish; prompt reads
-- the main checkout), so they run the repository guard: none is read-only, and the read-only set is exactly the one
-- c0053's lost-.git case exempts. c0524: the engine is Go, and its read-only commands are not one table any more
-- (each wave of cmd/zn says which of its commands skip the guard), so this asks the binary itself: in a throwaway
-- .cache fixture, every tracker command is started with git pointed at a second fixture repository (the case the guard
-- refuses), and a read-only command is one that is not refused. A bogus flag makes every command that gets past the
-- guard stop at its own usage check, so nothing runs.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/tracker-guarded`

-- the tracker commands asked: the read-only set, and commands that change a repository or read the main checkout
local READ_ONLY = {
	"audit",
	"board",
	"doctor",
	"find",
	"go-status",
	"guesses",
	"list",
	"members",
	"metrics",
	"promote-check",
	"stack",
	"stamp",
	"trace",
	"workstreams",
}
local GUARDED = {
	"ready",
	"stop",
	"land",
	"prompt",
	"sync",
	"worktree",
	"new",
	"status",
	"start",
	"commit",
	"finish",
	"done",
	"focus",
	"check",
	"busy",
	"lessons",
	"skills",
	"rounds",
	"raft-plan",
	"spend",
}

-- The Go zn binary itself, started in the fixture so that it works on the folder it runs in (not the root's ./zn
-- launcher, which names its own checkout). The runner builds it before the jail and names it in ZN_PREBUILT_ZN.
local function znBinary(): string
	local prebuilt = process.env.ZN_PREBUILT_ZN or ""
	local bin = if prebuilt ~= "" then prebuilt else `{TOP}/.cache/bin/zn`
	t.assert(fs.isFile(bin), `tracker-guarded: no Go zn binary at {bin} (run ./zn once to build it)`)
	return bin
end

-- the fixture: a z-nile checkout (the registry) and a second repository the guard must refuse to be sent to
local function fixture(): (string, string)
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local repo, other = `{BASE}/repo`, `{BASE}/other`
	fs.writeDir(`{repo}/z-nile`)
	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeDir(other)
	for _, dir in { repo, other } do
		local r = process.exec("git", { "init", "-q", "-b", "main", dir })
		t.assert(r.ok, `git init {dir}: {r.stderr}`)
	end
	return repo, other
end

-- whether `name` is refused by the repository guard when git is sent to another repository
local function refused(bin: string, repo: string, other: string, name: string): boolean
	local r = process.exec(bin, { name, "--c0524-no-such-flag" }, {
		cwd = repo,
		env = { GIT_DIR = `{other}/.git`, ZN_LAUNCHER_TOP = "", ZN_LIVE = "off" },
	})
	return string.find(r.stderr, "refusing to run:", 1, true) ~= nil
end

local function readOnly(): { string }
	local bin = znBinary()
	local repo, other = fixture()
	local out: { string } = {}
	local asked = table.clone(READ_ONLY)
	table.move(GUARDED, 1, #GUARDED, #asked + 1, asked)
	for _, name in asked do
		if not refused(bin, repo, other, name) then
			table.insert(out, name)
		end
	end
	fs.removeDir(BASE)
	table.sort(out)
	return out
end

return t.spec("tracker commands that change a repository are guarded", function(it)
	it("READ_ONLY is exactly the read-only set", function()
		t.expect(readOnly()).toEqual({
			"audit",
			"board",
			"doctor",
			"find",
			"go-status",
			"guesses",
			"list",
			"members",
			"metrics",
			"promote-check",
			"stack",
			"stamp",
			"trace",
			"workstreams",
		})
	end)

	it("ready, stop, land and prompt are not read-only", function()
		for _, name in readOnly() do
			t.expect(table.find({ "ready", "stop", "land", "prompt", "sync", "worktree" }, name)).toBe(nil)
		end
	end)
end)
