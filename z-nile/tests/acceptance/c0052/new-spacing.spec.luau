--!strict
-- Regression guard (c0500): `tracker.sh new` keeps its multiple-of-10 spacing, which leaves room to insert
-- issues. Only `renumber` advances by one.
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local root = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
-- outside any repository's remote: the repo has no origin, so the main-checkout guard is off
local base = trim(process.exec("mktemp", { "-d" }).stdout)
fs.writeFile(`{base}/rokit.toml`, fs.readFile(`{root}/rokit.toml`))
process.exec("git", { "init", "-q" }, { cwd = base })
-- c0114 override: the templates and the engine moved to z-nile/
fs.writeDir(`{base}/z-nile`)
process.exec("cp", { "-R", `{root}/z-nile/templates`, `{base}/z-nile/templates` })
engine.registry(base) -- c0114: a tree without the registry refuses
-- c0524 override: the Go zn takes a repository for an in-repo z-nile checkout (and not a host of an external .trackers
-- clone) when it holds the engine's entry point beside the registry; a .trackers/next counter would do too, but `new`
-- spaces by 10 only with no counter
fs.writeDir(`{base}/z-nile/go/cmd/zn`)
fs.writeFile(`{base}/z-nile/go/cmd/zn/main.go`, fs.readFile(`{root}/z-nile/go/cmd/zn/main.go`))
-- c0120 override: pickman's items live in pickman/.tracker (tracker/ is retired), here and below
fs.writeDir(`{base}/pickman/.tracker`)

local function put(id: string)
	-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
	fs.writeDir(`{base}/.trackers/pickman/issues/{id}`)
	fs.writeFile(`{base}/.trackers/pickman/issues/{id}/{id}.md`, `---\nid: {id}\ntitle: T\nslug: s\n---\n`)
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

local function new(args: { string }): process.ExecResult
	local all = { "new" }
	for _, a in args do
		table.insert(all, a)
	end
	-- c0114: at a checkout's root the project is named
	table.insert(all, "--project")
	table.insert(all, "pickman")
	return process.exec(znBin(), all, { cwd = base, env = { ZN_LAUNCHER_TOP = "" } })
end

return t.spec("new keeps multiple-of-10 spacing", function(it)
	it(
		"the next issue is the next multiple of 10 above the highest, even when that is not a multiple",
		function()
			put("f0111")
			put("c0102")
			local r = new({ "issue", "c", "next-one" })
			t.expect(r.ok).toBe(true)
			-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
			t.expect(fs.isFile(`{base}/.trackers/pickman/issues/c0120/c0120.md`)).toBe(true)
		end
	)

	it("after 0120 comes 0130, not 0121", function()
		local r = new({ "issue", "d", "again" })
		t.expect(r.ok).toBe(true)
		-- c0120 override: pickman's items live in pickman/.tracker (the fixtures' final layout)
		t.expect(fs.isFile(`{base}/.trackers/pickman/issues/d0130/d0130.md`)).toBe(true)
		t.expect(fs.isFile(`{base}/.trackers/pickman/issues/d0121/d0121.md`)).toBe(false)
	end)

	it("cleanup", function()
		fs.removeDir(base)
	end)
end)
