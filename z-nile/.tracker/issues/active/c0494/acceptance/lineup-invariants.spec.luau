--!strict
-- c0494 AC4: the four real-repository lineup specs (`c0474/agy-lineup.spec.luau`,
-- `f0459/lineup.spec.luau`, `f0459/modelguard.spec.luau`, `c0492/agy-config.spec.luau`) assert
-- structural invariants on `.models.toml` (valid TOML, zero `xhigh`, reviewer family differs from
-- writer family, all activities resolve) so swapping retired model IDs in `.models.toml` keeps all
-- four green without spec edits, while keeping exact-string pins only on synthetic fixture TOMLs.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0494-lineup-inv`
local ACC = "tests/" .. "acceptance"

local SPECS = {
	{ id = "c0474", file = "agy-lineup.spec.luau" },
	{ id = "f0459", file = "lineup.spec.luau" },
	{ id = "f0459", file = "modelguard.spec.luau" },
	{ id = "c0492", file = "agy-config.spec.luau" },
}

local function relPath(entry: { id: string, file: string }): string
	return `{ACC}/{renamed.id(entry.id)}/{entry.file}`
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function makeRunnerScript(): string
	local req = "req" .. "uire"
	return table.concat({
		"--!strict",
		`local process = {req}("@lune/process")`,
		`local stdio = {req}("@lune/stdio")`,
		"local raw = if process.args[1] == '--' then process.args[2] else process.args[1]",
		'local target = (string.gsub(raw, "%.luau$", ""))',
		`local spec = {req}(target)`,
		"local failed = 0",
		"for _, c in spec.cases do",
		"  local ok, err = pcall(c.fn)",
		"  if not ok then",
		"    failed += 1",
		'    stdio.ewrite("FAIL " .. c.name .. ": " .. tostring(err) .. "\\n")',
		"  end",
		"end",
		"if failed > 0 then",
		"  process.exit(1)",
		"end",
		"",
	}, "\n")
end

local function buildFixtureRepo(): string
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local repo = `{BASE}/repo`
	fs.writeDir(repo)
	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	assert(init.ok, init.stderr)
	fixture.git(repo, { "config", "user.name", "c0494-lineup" })
	fixture.git(repo, { "config", "user.email", "c0494-lineup@example.invalid" })
	fs.writeDir(`{repo}/z-nile/tests`)
	fs.writeFile(`{repo}/z-nile/.luaurc`, fs.readFile(`{TOP}/z-nile/.luaurc`))
	for _, sub in { "engine", "lib" } do
		local cp = process.exec("cp", { "-R", `{TOP}/z-nile/{sub}`, `{repo}/z-nile/{sub}` })
		assert(cp.ok, cp.stderr)
	end
	local cpLib = process.exec("cp", { "-R", `{TOP}/z-nile/tests/lib`, `{repo}/z-nile/tests/lib` })
	assert(cpLib.ok, cpLib.stderr)
	fs.writeFile(`{repo}/z-nile/run_spec.luau`, makeRunnerScript())
	for _, entry in SPECS do
		local rel = relPath(entry)
		local dir = string.match(`{repo}/z-nile/{rel}`, "^(.*)/[^/]+$") :: string
		fs.writeDir(dir)
		fs.writeFile(`{repo}/z-nile/{rel}`, fs.readFile(`{TOP}/z-nile/{rel}`))
	end
	return repo
end

local function runSpec(repo: string, entry: { id: string, file: string }): fixture.Result
	local rel = relPath(entry)
	local r = process.exec("lune", { "run", "run_spec.luau", "--", `./{rel}` }, { cwd = `{repo}/z-nile` })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function swapAgyBlock(raw: string, block: string): string
	local a = string.find(raw, "\n%[clis%.agy%]\n")
	assert(a ~= nil, "missing [clis.agy] in .models.toml")
	local b = string.find(raw, "\n%[activities%.", (a :: number) + 1)
	assert(b ~= nil, "missing [activities.*] after [clis.agy] in .models.toml")
	return string.sub(raw, 1, a :: number) .. block .. string.sub(raw, b :: number)
end

return t.spec("c0494 real-repo lineup specs assert structural invariants", function(it)
	local repo = buildFixtureRepo()
	local realModels = fs.readFile(`{TOP}/.models.toml`)

	it(
		"AC4: all four lineup specs pass on the real repository and still pass when .models.toml swaps every agy model to another valid non-xhigh lineup",
		function()
			-- 1. Real repository .models.toml passes all four
			fs.writeFile(`{repo}/.models.toml`, realModels)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				if not r.ok then
					error(`{relPath(entry)} failed on real .models.toml:\n{r.stderr}{r.stdout}`)
				end
			end

			-- 2. Swapped agy lineup (every agy model string changed, still valid, non-xhigh, reviewer family != writer family)
			local swappedBlock = table.concat({
				"[clis.agy]",
				'xlight = { model = "gemini-4-hydrogen-low" }',
				'light = { model = "gemini-4-hydrogen-medium" }',
				'heavy = { model = "gemini-4-neon-low" }',
				'ultra = { model = "gemini-4-carbon-low" }',
				"[clis.agy.review]",
				'light = { model = "gemini-4-neon-medium" }',
				'heavy = { model = "gemini-4-carbon-high" }',
				"",
			}, "\n")
			local swapped = swapAgyBlock(realModels, swappedBlock)
			-- Also swap a non-agy CLI model to verify none of the four pins real non-agy model strings either
			swapped = (string.gsub(swapped, 'model = "grok%-4%.7"', 'model = "grok-4.6"', 1))
			fs.writeFile(`{repo}/.models.toml`, swapped)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				if not r.ok then
					error(`{relPath(entry)} failed after swapping .models.toml models:\n{r.stderr}{r.stdout}`)
				end
			end
		end
	)

	it(
		"AC4: the four lineup specs fail when .models.toml violates structural invariants and keep exact pins on synthetic fixtures",
		function()
			-- 1. Invalid TOML -> all four fail
			fs.writeFile(`{repo}/.models.toml`, "[clis.agy\nbroken = ==\n")
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				t.expect(`invalid-toml:{entry.file}:{r.ok}`).toBe(`invalid-toml:{entry.file}:false`)
			end

			-- 2. xhigh model ID -> agy-lineup, lineup, agy-config fail
			local withXhigh = swapAgyBlock(
				realModels,
				table.concat({
					"[clis.agy]",
					'xlight = { model = "gemini-4-hydrogen-medium" }',
					'light = { model = "gemini-4-hydrogen-xhigh" }',
					'heavy = { model = "gemini-4-neon-high" }',
					'ultra = { model = "gemini-4-carbon-high" }',
					"[clis.agy.review]",
					'light = { model = "gemini-4-neon-medium" }',
					'heavy = { model = "gemini-4-carbon-medium" }',
					"",
				}, "\n")
			)
			fs.writeFile(`{repo}/.models.toml`, withXhigh)
			for _, idx in { 1, 2, 4 } do
				local entry = SPECS[idx]
				local r = runSpec(repo, entry)
				t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:false`)
			end

			-- 3. Reviewer family equals writer family -> agy-lineup, lineup, agy-config fail
			local sameFamily = swapAgyBlock(
				realModels,
				table.concat({
					"[clis.agy]",
					'xlight = { model = "gemini-4-hydrogen-medium" }',
					'light = { model = "gemini-4-hydrogen-high" }',
					'heavy = { model = "gemini-4-neon-high" }',
					'ultra = { model = "gemini-4-carbon-high" }',
					"[clis.agy.review]",
					'light = { model = "gemini-4-hydrogen-low" }',
					'heavy = { model = "gemini-4-carbon-medium" }',
					"",
				}, "\n")
			)
			fs.writeFile(`{repo}/.models.toml`, sameFamily)
			for _, idx in { 1, 2, 4 } do
				local entry = SPECS[idx]
				local r = runSpec(repo, entry)
				t.expect(`same-family:{entry.file}:{r.ok}`).toBe(`same-family:{entry.file}:false`)
			end

			-- 4. Unresolvable activity (missing ultra on agy) -> all four fail
			local missingUltra = swapAgyBlock(
				realModels,
				table.concat({
					"[clis.agy]",
					'xlight = { model = "gemini-4-hydrogen-medium" }',
					'light = { model = "gemini-4-hydrogen-high" }',
					'heavy = { model = "gemini-4-neon-high" }',
					"[clis.agy.review]",
					'light = { model = "gemini-4-neon-medium" }',
					'heavy = { model = "gemini-4-carbon-medium" }',
					"",
				}, "\n")
			)
			fs.writeFile(`{repo}/.models.toml`, missingUltra)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				t.expect(`missing-ultra:{entry.file}:{r.ok}`).toBe(`missing-ultra:{entry.file}:false`)
			end

			-- 5. Each of the four specs retains an inline synthetic fixture TOML for exact-string pins
			for _, entry in SPECS do
				local text = fs.readFile(`{TOP}/z-nile/{relPath(entry)}`)
				t.expect(`synthetic:{entry.file}:{has(text, "[clis.agy]")}`)
					.toBe(`synthetic:{entry.file}:true`)
			end
		end
	)
end)
