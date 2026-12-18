--!strict
-- c0210 AC7: the deploy lives in portal/scripts/ (pickman/scripts keeps no Luau, f0169's live scripts included once they
-- exist), every require of a script there resolves, the aliases reach it from portal's and pickman's homes, and the
-- documents that say where it runs say portal/, the two places and --place in the same words.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function json(rel: string): any
	return serde.decode("json" :: "json", read(rel))
end

-- the entry points the deploy, the runtime runner and the merge run, and the libraries they share
local ENTRY = {
	"deploy-beta.luau",
	"runtime-test.luau",
	"cicd.luau",
	"lib/beta.luau",
	"lib/experience.luau",
	"lib/opencloud.luau",
}

local function walk(dir: string, prefix: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	for _, name in fs.readDir(dir) do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			walk(p, `{prefix}{name}/`, out)
		else
			table.insert(out, `{prefix}{name}`)
		end
	end
end

local function luauUnder(dir: string): { string }
	local all: { string } = {}
	walk(dir, "", all)
	local out: { string } = {}
	for _, rel in all do
		if string.sub(rel, -5) == ".luau" then
			table.insert(out, rel)
		end
	end
	table.sort(out)
	return out
end

-- a module path (no extension) is a file `<p>.luau` or a folder `<p>/init.luau`
local function resolves(path: string): boolean
	return fs.isFile(`{path}.luau`) or fs.isFile(`{path}/init.luau`)
end

local function normalise(path: string): string
	local parts: { string } = {}
	for part in string.gmatch(path, "[^/]+") do
		if part == ".." and #parts > 0 and parts[#parts] ~= ".." then
			table.remove(parts)
		elseif part ~= "." then
			table.insert(parts, part)
		end
	end
	return (if string.sub(path, 1, 1) == "/" then "/" else "") .. table.concat(parts, "/")
end

-- every static require of a Luau file under portal/scripts, `@lune/` aside, and whether it resolves: a relative one from
-- the file's folder, an alias through portal/.luaurc
local function unresolved(): { string }
	local aliases = json("portal/.luaurc").aliases
	local bad: { string } = {}
	for _, rel in luauUnder(`{TOP}/portal/scripts`) do
		local file = `{TOP}/portal/scripts/{rel}`
		local dir = string.match(file, "^(.*)/[^/]+$") :: string
		for spec in string.gmatch(fs.readFile(file), 'require%(%s*"([^"]+)"%s*%)') do
			local target: string? = nil
			if string.sub(spec, 1, 2) == "./" or string.sub(spec, 1, 3) == "../" then
				target = normalise(`{dir}/{spec}`)
			elseif string.sub(spec, 1, 1) == "@" and string.sub(spec, 1, 6) ~= "@lune/" then
				local name, rest = string.match(spec, "^@([^/]+)/?(.*)$")
				local base = if name then aliases[name] else nil
				if base == nil then
					table.insert(bad, `{rel}: {spec} names no alias of portal/.luaurc`)
					continue
				end
				target = normalise(`{TOP}/portal/{base}` .. (if rest ~= "" then `/{rest}` else ""))
			end
			if target and not resolves(target) then
				table.insert(bad, `{rel}: {spec} does not resolve`)
			end
		end
	end
	return bad
end

return t.spec("c0210 the deploy lives in portal/", function(it)
	it(
		"the deploy's entry points and libraries are in portal/scripts, and pickman/scripts keeps no Luau",
		function()
			for _, rel in ENTRY do
				t.expect(`{rel}: {fs.isFile(`{TOP}/portal/scripts/{rel}`)}`).toBe(`{rel}: true`)
			end
			-- a rule, not today's list: f0169's live scripts, once they exist, move with the deploy
			t.expect(luauUnder(`{TOP}/pickman/scripts`)).toEqual({})
		end
	)

	it("every require of a script in portal/scripts resolves from there", function()
		t.expect(#luauUnder(`{TOP}/portal/scripts`) >= #ENTRY).toBe(true)
		t.expect(table.concat(unresolved(), "\n")).toBe("")
	end)

	it("the resolver sees a broken require (self-check)", function()
		local dir = `{TOP}/portal/.cache/c0210-layout`
		pcall(fs.removeDir, dir)
		fs.writeDir(dir)
		fs.writeFile(`{dir}/ok.luau`, "return 1\n")
		t.expect(resolves(`{dir}/ok`)).toBe(true)
		t.expect(resolves(`{dir}/gone`)).toBe(false)
		t.expect(normalise("/a/b/../c/./d")).toBe("/a/c/d")
		fs.removeDir(dir)
	end)

	it(
		"portal reaches its scripts as @portal_scripts, pickman as @pickman_scripts, and each tracker mirrors its home",
		function()
			t.expect(json("portal/.luaurc").aliases.portal_scripts).toBe("./scripts")
			t.expect(json(".trackers/portal/.luaurc").aliases.portal_scripts).toBe("../../portal/scripts")
			local pickman = json("pickman/.luaurc").aliases
			t.expect(pickman.pickman_scripts).toBe("../portal/scripts")
			t.expect(pickman.scripts).toBe("./scripts")
			local tracker = json(".trackers/pickman/.luaurc").aliases
			t.expect(tracker.pickman_scripts).toBe("../../portal/scripts")
			t.expect(tracker.scripts).toBe("../../pickman/scripts")
		end
	)

	it("the merge's cicd runs from portal/", function()
		local rules = read("z-nile/skills/zz-rules/SKILL.md")
		t.expect(
			has(
				rules,
				"In `$dir/portal`, on the detached head from step 2 (`git checkout --detach`), `lune run scripts/cicd` passes. Run it as `../zn run --time 1800 -- lune run scripts/cicd` from `$dir/portal`"
			)
		).toBe(true)
		t.expect(has(rules, "`$dir/pickman`")).toBe(false)
	end)

	it("SETUP.md names the manifest, the two places, their variables, portal/ and --place", function()
		local setup = read("SETUP.md")
		for _, needle in
			{
				"by running `lune run scripts/deploy-beta` from `portal/`",
				"`portal/experience.json` lists the experience's two places",
				"`ROBLOX_BETA_PLACE_ID` the start place",
				"`ROBLOX_BETA_GAME_PLACE_ID` the shared game place",
				"`ROBLOX_BETA_GAMES_PLACE_ID` is read too",
				"A place whose variable is unset or empty is not published",
				"(`PortalPlaceId`, `GamesPlaceId`; 0 for a place not published)",
				"`GamesHosted`",
				"paid play's test mode (`PaidPlay` = `test`, each product id 0)",
				"the game place is published first, then the start place",
				"A new game needs no new place",
				"run `lune run scripts/deploy-beta` in `portal/`",
				"runs `lune run scripts/cicd` from `portal/`",
				"`lune run scripts/runtime-test -- --place Games <version>`",
				"`lune run scripts/runtime-test -- --place Portal <lobby version>`",
			}
		do
			t.expect(`{needle}: {has(setup, needle)}`).toBe(`{needle}: true`)
		end
		-- the Beta section no longer runs anything from pickman/, nor names a per-game variable
		local beta = string.sub(setup, string.find(setup, "## Beta publishing", 1, true) :: number)
		for _, gone in
			{
				"--lobby",
				"from `pickman/`",
				"in `pickman/`",
				"ROBLOX_BETA_PICKMAN_PLACE_ID",
				"ROBLOX_BETA_SNAKE_PLACE_ID",
			}
		do
			t.expect(`{gone}: {has(beta, gone)}`).toBe(`{gone}: false`)
		end
	end)

	it("zz-test and pickman-test say @pickman_scripts is portal's scripts/", function()
		t.expect(
			has(
				read("z-nile/skills/zz-test/SKILL.md"),
				"(and pickman's `@logic`, `@shared` and `@scripts` at pickman's folders, and `@pickman_scripts` at portal's `scripts/` (c0210), where the deploy lives)"
			)
		).toBe(true)
		t.expect(
			has(
				read("pickman/skills/pickman-test/SKILL.md"),
				"where `pickman/.luaurc` points `@tests`, `@logic`, `@shared` and `@scripts` at pickman's own folders, and `@pickman_scripts` at portal's `scripts/` (c0210), where the deploy lives."
			)
		).toBe(true)
	end)

	it("pickman-test's runtime row runs the runner from portal/ with --place", function()
		local testing = read("pickman/skills/pickman-test/SKILL.md")
		t.expect(has(testing, "lune run scripts/runtime-test -- --place <name> <version>")).toBe(true)
		t.expect(has(testing, "run with `--place Portal <version>`")).toBe(true)
		t.expect(has(testing, "portal's `tests/runtime/games/`, run with `--place Games <version>`"))
			.toBe(true)
		t.expect(has(testing, "A merge runs `lune run scripts/cicd` from `portal/`")).toBe(true)
		t.expect(has(testing, "--lobby")).toBe(false)
	end)

	it(
		"portal-test names @portal_scripts and the scripts/ home, and the architecture the two places",
		function()
			local portal = read("portal/skills/portal-test/SKILL.md")
			t.expect(
				has(portal, "`@tests`, `@logic`, `@shared` and `@portal_scripts` at portal's own folders")
			)
				.toBe(true)
			t.expect(has(portal, "`scripts/` is the experience's Beta publish (c0210)")).toBe(true)
			local arch = read("arcade/architecture.md")
			t.expect(
				has(arch, "One manifest, `portal/experience.json` (c0210), lists the experience's two places")
			)
				.toBe(true)
			t.expect(has(arch, "The shared game place uses `ROBLOX_BETA_GAME_PLACE_ID` (its name kept"))
				.toBe(true)
			t.expect(has(arch, "live in `portal/scripts/` (c0210)")).toBe(true)
			t.expect(has(arch, "handle exactly two places today")).toBe(false)
		end
	)
end)
