--!strict
-- c0581 AC6: what stays true whether or not the suspension is on (this spec is promoted into the suite, and the owner
-- ends the suspension by removing the line): the settings file, when present, reads cleanly; the gate keeps its static
-- and Go stages; the switch and its reader are protected files; every forced guard spec is in suspend.GUARDS; and every text that states
-- the gate's spec rule says what the suspension does and who ends it. The exact committed text is check.sh's AC7, which
-- is not promoted.
local fs = require("@lune/fs")
local process = require("@lune/process")
local suspend = require("@tests/lib/suspend")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

-- A Go file's text with its string concatenations joined, so a path it builds as "tests/" + "acceptance/..." or
-- from preflight's promoted prefix reads whole (c0524: the Luau engine files these pins read are now Go).
local function goText(rel: string): string
	local text = string.gsub(read(rel), '" %+ "', "")
	return (string.gsub(text, 'promoted %+ "', '"z-nile/tests/acceptance/'))
end

local function plan(args: { string }): string
	local argv = { `{TOP}/z-nile/check.sh` }
	for _, a in args do
		table.insert(argv, a)
	end
	local r = process.exec("bash", argv, { cwd = TOP })
	t.assert(r.ok, `check.sh {table.concat(args, " ")} failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
	return r.stdout
end

return t.spec("c0581: the switch, the gate's stages and the texts", function(it)
	it("AC6: z-nile/settings.toml, when present, reads without an error and is in-repo", function()
		if not fs.isFile(`{TOP}/z-nile/settings.toml`) then
			return
		end
		local text = read("z-nile/settings.toml")
		local _, err = suspend.parse(text)
		t.expect(err).toBe(nil)
		t.expect(has(text, 'mode = "in-repo"')).toBe(true)
	end)

	it("AC6: the gate still plans its format, lint, type, spec and Go stages for z-nile", function()
		local affected = plan({ "--project", "z-nile", "--plan" })
		for _, line in
			{ "format: ", "lint: ", "types (Lune): ", "go build: znlive", "specs: z-nile, from z-nile" }
		do
			t.assert(has(affected, line), `no "{line}" in the affected plan:\n{affected}`)
		end
		local full = plan({ "--full", "--project", "z-nile", "--plan" })
		for _, line in { "go format: ", "go vet: ", "go test: ", "go build: znlive" } do
			t.assert(has(full, line), `no "{line}" in the full plan:\n{full}`)
		end
	end)

	it("AC6: the switch and its reader are files that protect the repository", function()
		-- c0524: the light path's protected files are Go's lightProtectedFiles (light.luau's PROTECTED.files before)
		local text = read("z-nile/go/internal/cmd/deliveryutil/readycheck.go")
		local files = string.match(text, "lightProtectedFiles = map%[string%]bool(%b{})") or ""
		t.assert(
			has(files, '"z-nile/settings.toml"'),
			"lightProtectedFiles does not list z-nile/settings.toml"
		)
		t.assert(
			has(files, '"z-nile/tests/lib/suspend.luau"'),
			"lightProtectedFiles does not list z-nile/tests/lib/suspend.luau"
		)
	end)

	it(
		"AC6: every guard spec the gate, finish's preflight and promote-check force is in suspend.GUARDS",
		function()
			-- the spec paths each of the three names, read as text, so a guard added to one of them later cannot skip
			-- c0720 override: the six ported z-nile guards run natively in Go (internal/znguards and go-guard
			-- preflight steps); only c0193/tree.spec.luau stays in preflight's Lune specs and suspend.GUARDS.
			local preflightText = goText("z-nile/go/internal/cmd/preflight/preflight.go")
			t.assert(has(preflightText, 'Kind: "go-guard"'), "preflight.go has no go-guard steps")
			local named: { string } = {}
			for path in string.gmatch(preflightText, "tests/[%w_/%-%.]-%.spec%.luau") do
				table.insert(named, path)
			end
			t.assert(
				#named >= 1,
				`found only {#named} guard specs in preflight.go: {table.concat(named, " ")}`
			)
			for _, path in named do
				t.assert(table.find(suspend.GUARDS, path) ~= nil, `suspend.GUARDS does not list {path}`)
			end
		end
	)

	it("AC6: zz-test says what is skipped, what still runs, how to run it anyway and who ends it", function()
		local text = read("z-nile/skills/zz-test/SKILL.md")
		for _, phrase in
			{
				'`[gate] luau_specs = "suspended"`',
				"`origin/main`",
				"`SKIP`",
				"`.trackers/**/acceptance/`",
				"added or changed",
				"`suspend.GUARDS`",
				"a ticket's `check.sh`",
				"`ZN_LUAU_SPECS=run`",
				"watch-net",
				"`suite-red`",
				"only the owner removes",
				"`tests/acceptance/c0581/docs.spec.luau`",
			}
		do
			t.assert(has(text, phrase), `zz-test does not say {phrase}`)
		end
	end)

	it("AC6: zz-test's go-parity row says it passes without running while suspended", function()
		local text = read("z-nile/skills/zz-test/SKILL.md")
		-- c0524: the both-form parity runner is retired with the Luau engine, so there is nothing left to run while
		-- suspended: the row that names it now says it is gone, beside the Go reach-check that replaced it
		local row = ""
		for line in string.gmatch(text, "[^\n]+") do
			if has(line, "`z-nile/go-parity`") and has(line, "are gone") then
				row = line
			end
		end
		t.assert(row ~= "", "no zz-test line names go-parity as retired")
		t.assert(has(row, "`./zn reach-check"), `the go-parity line does not name the Go reach-check: {row}`)
	end)

	it("AC6: adding or removing the switch is a Tier 3 stop in the Autonomy Matrix", function()
		local text = read("z-nile/skills/zz-rules/SKILL.md")
		local row = string.match(text, "\n(| Tier 3 |[^\n]*)") or ""
		t.assert(has(row, "`[gate] luau_specs`"), `the Tier 3 row does not name the switch: {row}`)
	end)

	it("AC6: the gate's and the runner's headers name the switch", function()
		t.expect(has(read("z-nile/check.sh"), "z-nile/settings.toml")).toBe(true)
		local runner = read("z-nile/tests/run.luau")
		t.expect(has(runner, "z-nile/settings.toml")).toBe(true)
		t.expect(has(runner, "ZN_LUAU_SPECS")).toBe(true)
	end)
end)
