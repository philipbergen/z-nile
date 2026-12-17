--!strict
-- c0609 AC1: origin/main:z-nile/settings.toml reader, first in Luau (`lune run z-nile/settings`), since c0524 the Go
-- `./zn settings --gate <key>` the gate calls (the Luau reader and its script are gone; the fixture gets the checkout's
-- ./zn shim, which runs the outer runner's prebuilt Go zn).
-- Tests all five [gate] switches strictly from origin/main, fail-closed parsing on bad TOML/keys/values,
-- and immunity to working-tree edits.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0609-settings-luau`
local GO_SETTINGS = "z-nile/go/internal/cmd/settings/settings.go"

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function writeFile(path: string, text: string)
	local dir = string.match(path, "^(.*)/[^/]+$")
	if dir and not fs.isDir(dir) then
		fs.writeDir(dir)
	end
	fs.writeFile(path, text)
end

local function makeRepo(name: string): (string, string)
	local dir = `{BASE}/{name}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	local origin = `{dir}/origin.git`
	local repo = `{dir}/repo`
	fs.writeDir(dir)
	local initBare = process.exec("git", { "init", "-q", "--bare", "-b", "main", origin })
	t.assert(initBare.ok, `init bare failed: {initBare.stderr}`)
	local initRepo = process.exec("git", { "init", "-q", "-b", "main", repo })
	t.assert(initRepo.ok, `init repo failed: {initRepo.stderr}`)
	fixture.git(repo, { "config", "user.name", "c0609-settings" })
	fixture.git(repo, { "config", "user.email", "c0609-settings@example.invalid" })
	fixture.git(repo, { "remote", "add", "origin", origin })
	writeFile(`{repo}/zn`, fs.readFile(`{TOP}/zn`))
	t.assert(process.exec("chmod", { "+x", `{repo}/zn` }).ok, "chmod the fixture's ./zn")
	writeFile(`{repo}/README.md`, "seed\n")
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed" })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	return repo, origin
end

local function commitOriginSettings(repo: string, text: string?)
	local p = `{repo}/z-nile/settings.toml`
	if text == nil then
		if fs.isFile(p) then
			fs.removeFile(p)
		end
	else
		writeFile(p, text)
	end
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "--allow-empty", "-m", "update settings" })
	fixture.git(repo, { "push", "-q", "origin", "main" })
end

local function queryGate(repo: string, key: string, env: { [string]: string }?): (boolean, string, string)
	local r =
		fixture.exec(repo, `{repo}/zn`, { "settings", "--gate", key }, if env then { env = env } else nil)
	return r.ok, trim(r.stdout), r.stderr
end

return t.spec("c0609 AC1: Luau origin/main settings.toml reader", function(it)
	it("reads all five [gate] switches from origin/main and ignores working-tree edits", function()
		t.assert(fs.isFile(`{TOP}/{GO_SETTINGS}`), `missing {GO_SETTINGS}`)
		local repo = makeRepo("all-five")
		local allOn = table.concat({
			"[tracker]",
			'mode = "in-repo"',
			"",
			"[gate]",
			'luau_specs = "suspended"',
			'go_test_cache = "on"',
			'mutants = "suspended"',
			'lessons_harvest = "suspended"',
			'pre_code_approval = "off"',
			"",
		}, "\n")
		-- Working-tree only: origin/main has no settings.toml -> every switch must stay guarded.
		writeFile(`{repo}/z-nile/settings.toml`, allOn)
		local expectedDefault: { [string]: string } = {
			luau_specs = "on",
			go_test_cache = "off",
			mutants = "on",
			lessons_harvest = "on",
			pre_code_approval = "on",
		}
		for key, want in expectedDefault do
			local ok, out, err = queryGate(repo, key)
			t.assert(ok, `query {key} failed: {err}`)
			t.expect({ key = key, val = out }).toEqual({ key = key, val = want })
		end

		-- Commit and push to origin/main -> every switch activates.
		commitOriginSettings(repo, allOn)
		local expectedActive: { [string]: string } = {
			luau_specs = "suspended",
			go_test_cache = "on",
			mutants = "suspended",
			lessons_harvest = "suspended",
			pre_code_approval = "off",
		}
		for key, want in expectedActive do
			local ok, out, err = queryGate(repo, key)
			t.assert(ok, `query {key} active failed: {err}`)
			t.expect({ key = key, val = out }).toEqual({ key = key, val = want })
		end

		-- Deleting or editing working-tree settings.toml does not override origin/main.
		fs.removeFile(`{repo}/z-nile/settings.toml`)
		local ok, out = queryGate(repo, "go_test_cache")
		t.expect(ok).toBe(true)
		t.expect(out).toBe("on")
	end)

	it(
		"fails closed on invalid value, type, unknown key, or malformed TOML naming z-nile/settings.toml",
		function()
			t.assert(fs.isFile(`{TOP}/{GO_SETTINGS}`), `missing {GO_SETTINGS}`)
			local repo = makeRepo("invalid")
			local badCases = {
				'[tracker]\nmode = "in-repo"\n[gate]\ngo_test_cache = "yes"\n',
				'[tracker]\nmode = "in-repo"\n[gate]\nmutants = "off"\n',
				'[tracker]\nmode = "in-repo"\n[gate]\nlessons_harvest = true\n',
				'[tracker]\nmode = "in-repo"\n[gate]\npre_code_approval = "suspended"\n',
				'[tracker]\nmode = "in-repo"\n[gate]\nunknown_switch = "on"\n',
				"not toml [",
			}
			for i, bad in badCases do
				commitOriginSettings(repo, bad)
				local ok, out, err = queryGate(repo, "go_test_cache")
				t.expect(ok).toBe(true)
				t.expect({ case = i, val = out }).toEqual({ case = i, val = "off" })
				t.assert(
					string.find(err, "z-nile/settings.toml", 1, true) ~= nil,
					`case {i}: stderr missing z-nile/settings.toml: {err}`
				)
			end
		end
	)

	it("defaults every switch to guarded when settings.toml or [gate] is absent", function()
		t.assert(fs.isFile(`{TOP}/{GO_SETTINGS}`), `missing {GO_SETTINGS}`)
		local repo = makeRepo("absent")
		commitOriginSettings(repo, '[tracker]\nmode = "in-repo"\n')
		local defaults: { [string]: string } = {
			luau_specs = "on",
			go_test_cache = "off",
			mutants = "on",
			lessons_harvest = "on",
			pre_code_approval = "on",
		}
		for key, want in defaults do
			local ok, out, err = queryGate(repo, key)
			t.expect(ok).toBe(true)
			t.expect({ key = key, val = out, err = trim(err) }).toEqual({ key = key, val = want, err = "" })
		end
		-- Unknown --gate key is a usage error (exit 2).
		local badFlag = fixture.exec(repo, `{repo}/zn`, { "settings", "--gate", "bogus" })
		t.expect(badFlag.code).toBe(2)
	end)
end)
