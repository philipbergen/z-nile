--!strict
-- `tracker.sh renumber <old>` with no <new> (c0500): the next free number is ONE above the highest number
-- of that kind in the local tree and on origin/main. Each case builds a throwaway git repo outside this
-- one: origin/main is a commit holding the "origin" items, the working tree holds the "local" ones.
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local root = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local made: { string } = {}

-- Fixture steps must succeed: a broken fixture would otherwise show up as a misleading refusal.
local function git(cwd: string, args: { string })
	local all = { "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false" }
	for _, a in args do
		table.insert(all, a)
	end
	local r = process.exec("git", all, { cwd = cwd })
	t.expect(r.ok).toBe(true)
end

-- c0120 override: pickman's items live in pickman/.tracker (tracker/ is retired), here, in `has` and below
-- An item path is relative to .trackers/pickman/ and ends in the id: "issues/c0100", "issues/done/c0300", "rafts/R0120".
local function put(base: string, path: string, body: string?)
	local id = string.match(path, "[^/]+$") :: string
	-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
	fs.writeDir(`{base}/.trackers/pickman/{path}`)
	fs.writeFile(
		`{base}/.trackers/pickman/{path}/{id}.md`,
		`---\nid: {id}\ntitle: T\nslug: s\n---\n\n{body or ""}\n`
	)
end

-- Starts an unrelated root commit on `branch` holding exactly `items`, so that commit differs from every
-- other commit in the fixture.
local function commitItems(base: string, branch: string, items: { string }, bodies: { [string]: string }?)
	git(base, { "checkout", "-q", "--orphan", branch })
	git(base, { "rm", "-rfq", "--ignore-unmatch", "." })
	for _, path in items do
		put(base, path, bodies and bodies[path])
	end
	engine.registry(base) -- c0114: every commit has the registry; a tree without one refuses
	-- c0524 override: the Go zn takes a repository for an in-repo z-nile checkout (and not a host of an external
	-- .trackers clone) when it holds the engine's entry point beside the registry, as the Luau engine's tree did
	fs.writeDir(`{base}/z-nile/go/cmd/zn`)
	fs.writeFile(`{base}/z-nile/go/cmd/zn/main.go`, fs.readFile(`{root}/z-nile/go/cmd/zn/main.go`))
	git(base, { "add", "-A" })
	git(base, { "commit", "-q", "-m", branch })
end

-- Three different commits: origin/main holds `origin`; an optional local branch `main` holds `localMain`;
-- HEAD (branch `local`) holds only the local items. So an implementation that reads HEAD or a local
-- `main` instead of origin/main is caught. `origin` = nil: no origin/main ref at all. The repo has no
-- remote, so tracker.sh's main-checkout guard is off.
local function fixture(
	origin: { string }?,
	localItems: { string },
	bodies: { [string]: string }?,
	localMain: { string }?
): string
	local base = trim(process.exec("mktemp", { "-d" }).stdout)
	table.insert(made, base)
	git(base, { "init", "-q", "-b", "scratch" })
	if origin then
		commitItems(base, "origin", origin)
		git(base, { "update-ref", "refs/remotes/origin/main", "HEAD" })
	end
	if localMain then
		commitItems(base, "main", localMain)
	end
	commitItems(base, "local", localItems, bodies)
	-- written last and never committed: `commitItems` clears the tree. The tool shim finds lune through it.
	fs.writeFile(`{base}/rokit.toml`, fs.readFile(`{root}/rokit.toml`))
	return base
end

-- c0524 override: the engine is the Go zn (z-nile/engine/main.luau is deleted). The binary runs itself, with no
-- launcher, so it resolves the fixture as its checkout from the folder it runs in (the ./zn shim would name its own):
-- ZN_GO_BIN, else the runner's ZN_PREBUILT_ZN, else this checkout's .cache/bin/zn, which its ./zn builds.
local function znBin(): string
	for _, name in { "ZN_GO_BIN", "ZN_PREBUILT_ZN" } do
		local v = process.env[name]
		if v ~= nil and v ~= "" then
			return v
		end
	end
	local bin = `{root}/.cache/bin/zn`
	if not fs.isFile(bin) then
		process.exec("bash", { `{root}/zn`, "version" }, { cwd = root })
	end
	return bin
end

local function tracker(base: string, args: { string }): process.ExecResult
	return process.exec(znBin(), args, { cwd = base, env = { ZN_LAUNCHER_TOP = "" } })
end

local function has(base: string, path: string): boolean
	-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
	return fs.isFile(`{base}/.trackers/pickman/{path}`)
end

local function say(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

return t.spec("renumber without <new>", function(it)
	it("origin/main ahead of the local tree: one above origin's highest", function()
		local base = fixture({ "issues/c0100", "issues/c0150" }, { "issues/f0100" })
		local r = tracker(base, { "renumber", "f0100" })
		t.expect(r.ok).toBe(true)
		t.expect(say(r.stdout, "f0100 -> f0151")).toBe(true)
		t.expect(has(base, "issues/f0151/f0151.md")).toBe(true)
		t.expect(has(base, "issues/f0100/f0100.md")).toBe(false)
	end)

	it("local tree ahead of origin/main: one above the local highest", function()
		local base = fixture({ "issues/c0100" }, { "issues/f0100", "issues/c0130" })
		local r = tracker(base, { "renumber", "f0100" })
		t.expect(r.ok).toBe(true)
		t.expect(has(base, "issues/f0131/f0131.md")).toBe(true)
	end)

	it("the old id alone is the highest: it advances by exactly one", function()
		local base = fixture({ "issues/c0020" }, { "issues/f0100" })
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		t.expect(has(base, "issues/f0101/f0101.md")).toBe(true)
	end)

	it("f, d and c share one number space and the prefix is kept", function()
		local base = fixture({ "issues/d0200" }, { "issues/c0100" })
		t.expect(tracker(base, { "renumber", "c0100" }).ok).toBe(true)
		t.expect(has(base, "issues/c0201/c0201.md")).toBe(true)
	end)

	it("rafts have their own space: issue numbers on origin/main do not count", function()
		local base = fixture({ "rafts/R0120", "issues/c0900" }, { "rafts/R0100" })
		t.expect(tracker(base, { "renumber", "R0100" }).ok).toBe(true)
		t.expect(has(base, "rafts/R0121/R0121.md")).toBe(true)
	end)

	it("issue renumbering ignores raft numbers", function()
		local base = fixture({ "rafts/R0900", "issues/c0120" }, { "issues/f0100" })
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		t.expect(has(base, "issues/f0121/f0121.md")).toBe(true)
	end)

	it("origin items in active/ and done/ count", function()
		local base = fixture(
			{ "issues/done/c0300", "issues/active/c0350", "issues/c0100" },
			{ "issues/f0100" }
		)
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		t.expect(has(base, "issues/f0351/f0351.md")).toBe(true)
	end)

	it("origin raft items in active/ and done/ count", function()
		local base = fixture({ "rafts/done/R0400", "rafts/active/R0450" }, { "rafts/R0100" })
		t.expect(tracker(base, { "renumber", "R0100" }).ok).toBe(true)
		t.expect(has(base, "rafts/R0451/R0451.md")).toBe(true)
	end)

	it("local active and done items count too", function()
		local base = fixture(
			{ "issues/c0020" },
			{ "issues/f0100", "issues/done/c0600", "issues/active/c0650" }
		)
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		t.expect(has(base, "issues/f0651/f0651.md")).toBe(true)
	end)

	it("references to the old id are rewritten", function()
		local base = fixture(
			{ "issues/c0150" },
			{ "issues/f0100", "issues/c0120" },
			{ ["issues/c0120"] = "blocked by f0100 (not f01000)" }
		)
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		local doc = fs.readFile(`{base}/.trackers/pickman/issues/c0120/c0120.md`)
		t.expect(say(doc, "blocked by f0151 (not f01000)")).toBe(true)
	end)

	it("an explicit <new> is used exactly as given, whatever origin/main holds", function()
		local base = fixture({ "issues/c0900" }, { "issues/f0100" })
		local r = tracker(base, { "renumber", "f0100", "f0500" })
		t.expect(r.ok).toBe(true)
		t.expect(has(base, "issues/f0500/f0500.md")).toBe(true)
	end)

	it("an explicit <new> that exists, or has another prefix, is still refused", function()
		local base = fixture({ "issues/c0900" }, { "issues/f0100", "issues/f0110" })
		t.expect(tracker(base, { "renumber", "f0100", "f0110" }).ok).toBe(false)
		t.expect(tracker(base, { "renumber", "f0100", "c0500" }).ok).toBe(false)
		t.expect(has(base, "issues/f0100/f0100.md")).toBe(true)
	end)

	it("origin/main unknown: refuses, names origin/main, and moves nothing", function()
		local base = fixture(nil, { "issues/f0100" })
		local r = tracker(base, { "renumber", "f0100" })
		t.expect(r.ok).toBe(false)
		t.expect(r.code).toBe(1)
		t.expect(say(r.stderr, "origin/main")).toBe(true)
		t.expect(has(base, "issues/f0100/f0100.md")).toBe(true)
	end)

	it("an id that does not exist is refused", function()
		local base = fixture({ "issues/c0100" }, { "issues/f0100" })
		t.expect(tracker(base, { "renumber", "f0999" }).ok).toBe(false)
	end)

	it("no room above 9999: refuses and moves nothing", function()
		local base = fixture({ "issues/c9999" }, { "issues/f0100" })
		local r = tracker(base, { "renumber", "f0100" })
		t.expect(r.ok).toBe(false)
		t.expect(say(r.stderr, "9999")).toBe(true)
		t.expect(has(base, "issues/f0100/f0100.md")).toBe(true)
	end)

	it("a stale local main does not count: only origin/main is read", function()
		local base = fixture({ "issues/c0150" }, { "issues/f0100" }, nil, { "issues/c0020" })
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		t.expect(has(base, "issues/f0151/f0151.md")).toBe(true)
	end)

	it("a local main ahead of origin/main does not count either", function()
		local base = fixture({ "issues/c0150" }, { "issues/f0100" }, nil, { "issues/c0900" })
		t.expect(tracker(base, { "renumber", "f0100" }).ok).toBe(true)
		t.expect(has(base, "issues/f0151/f0151.md")).toBe(true)
	end)

	it("9999 itself is still free: origin at 9998 gives f9999", function()
		local base = fixture({ "issues/c9998" }, { "issues/f0100" })
		local r = tracker(base, { "renumber", "f0100" })
		t.expect(r.ok).toBe(true)
		t.expect(has(base, "issues/f9999/f9999.md")).toBe(true)
	end)

	it("the usage text shows <new> as optional", function()
		local base = fixture({ "issues/c0100" }, { "issues/f0100" })
		local r = tracker(base, { "renumber" })
		t.expect(r.ok).toBe(false)
		t.expect(say(r.stderr, "renumber <old> [<new>]")).toBe(true)
	end)

	it("cleanup", function()
		for _, base in made do
			fs.removeDir(base)
		end
	end)
end)
