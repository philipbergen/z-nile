--!strict
-- c0500 AC1: the 6 promoted tests/acceptance/ specs (c0474/pin-scope, c0492/agy-model-cli,
-- c0492/pin-fixture, c0492/docs-wording, c0474/activities-caps, c0117/models) pass on the real
-- root .models.toml, pass when every configured model string in root .models.toml (and optional
-- prose comments / regenerated models-pin-agy-ultra.expected.txt) is swapped to another valid
-- non-xhigh lineup, and still fail when their structural invariants are violated.
-- c0524 override: five of the six (c0474/pin-scope, c0492/agy-model-cli, c0492/pin-fixture, c0474/activities-caps,
-- c0117/models) required the Luau engine and were retired with it. Each now runs in its Go form: a check of the Go
-- driver in ./lineup, built from z-nile/go with an -overlay (nothing is written into the module), that holds that spec's
-- invariants over the fixture's root .models.toml through Go guardutil, with modelspin's pin rendered by the same
-- queries in Go (it reproduces the frozen models-pin.expected.txt line for line). c0492/docs-wording still runs as Luau.
-- The retired specs' cases on synthetic tables alone never read the root file, so no model swap reaches them.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local lineup = require("./lineup")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0500-promoted`
local ACC = "tests/" .. "acceptance"

-- `check` names the Go driver's check that is the spec's Go form; an entry with none runs as the Luau spec it is
type Entry = { id: string, file: string, check: string? }

local SPECS: { Entry } = {
	{ id = "c0474", file = "pin-scope.spec.luau", check = "pin-scope" },
	{ id = "c0492", file = "agy-model-cli.spec.luau", check = "agy-model-cli" },
	{ id = "c0492", file = "pin-fixture.spec.luau", check = "pin-fixture" },
	{ id = "c0492", file = "docs-wording.spec.luau" },
	{ id = "c0474", file = "activities-caps.spec.luau", check = "activities-caps" },
	{ id = "c0117", file = "models.spec.luau", check = "models" },
}

local DRIVER = `{BASE}-go/driver`

local function buildDriver()
	lineup.build(TOP, HERE, `{BASE}-go`)
end

local function relPath(entry: Entry): string
	return `{ACC}/{renamed.id(entry.id)}/{entry.file}`
end

local function makeRunnerScript(): string
	local req = "req" .. "uire"
	return table.concat({
		"--!strict",
		`local process = {req}("@lune/process")`,
		`local stdio = {req}("@lune/stdio")`,
		"local idx = if process.args[1] == '--' then 2 else 1",
		"local raw = process.args[idx]",
		"local failFast = process.args[idx + 1] == '--fail-fast'",
		'local target = (string.gsub(raw, "%.luau$", ""))',
		`local spec = {req}(target)`,
		"local failed = 0",
		"for _, c in spec.cases do",
		"  local ok, err = pcall(c.fn)",
		"  if not ok then",
		"    failed += 1",
		'    stdio.ewrite("FAIL " .. c.name .. ": " .. tostring(err) .. "\\n")',
		"    if failFast then break end",
		"  end",
		"end",
		"if failed > 0 then",
		"  process.exit(1)",
		"end",
		"",
	}, "\n")
end

local function cp(from: string, to: string)
	local r = process.exec("cp", { "-R", from, to })
	assert(r.ok, r.stderr)
end

local function buildFixtureRepo(): string
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local repo = `{BASE}/repo`
	fs.writeDir(repo)
	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	assert(init.ok, init.stderr)
	fixture.git(repo, { "config", "user.name", "c0500-promoted" })
	fixture.git(repo, { "config", "user.email", "c0500-promoted@example.invalid" })
	engine.copy(TOP, repo)
	fs.writeFile(`{repo}/.luaurc`, fs.readFile(`{TOP}/.luaurc`))
	fs.writeFile(`{repo}/.gitignore`, fs.readFile(`{TOP}/.gitignore`))
	fs.writeDir(`{repo}/z-nile/tests/fixtures`)
	cp(`{TOP}/z-nile/tests/lib`, `{repo}/z-nile/tests/lib`)
	cp(`{TOP}/z-nile/tests/fixtures/models`, `{repo}/z-nile/tests/fixtures/models`)
	fs.writeFile(`{repo}/z-nile/run_spec.luau`, makeRunnerScript())
	buildDriver()
	for _, entry in SPECS do
		if entry.check then
			continue
		end
		local rel = relPath(entry)
		local dir = string.match(`{repo}/z-nile/{rel}`, "^(.*)/[^/]+$") :: string
		fs.writeDir(dir)
		fs.writeFile(`{repo}/z-nile/{rel}`, fs.readFile(`{TOP}/z-nile/{rel}`))
	end
	fs.writeFile(`{repo}/.models.toml`, fs.readFile(`{TOP}/.models.toml`))
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed c0500 promoted fixture" })
	fixture.git(repo, { "update-ref", "refs/remotes/origin/main", "HEAD" })
	return repo
end

local function commitModels(repo: string, content: string)
	fs.writeFile(`{repo}/.models.toml`, content)
	fixture.git(repo, { "add", ".models.toml" })
	fixture.git(repo, { "commit", "-q", "--allow-empty", "-m", "update models" })
	fixture.git(repo, { "update-ref", "refs/remotes/origin/main", "HEAD" })
end

local function runSpec(repo: string, entry: Entry, failFast: boolean?): fixture.Result
	if entry.check then
		local d = process.exec(DRIVER, { entry.check :: string, repo, `{BASE}/scratch` }, { cwd = repo })
		return { ok = d.ok, code = d.code, stdout = d.stdout, stderr = d.stderr }
	end
	local rel = relPath(entry)
	local args = { "run", "run_spec.luau", "--", `./{rel}` }
	if failFast then
		table.insert(args, "--fail-fast")
	end
	local r = process.exec("lune", args, { cwd = `{repo}/z-nile` })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function swapAgyBlock(raw: string, block: string): string
	local function bracketDelta(line: string): number
		local delta = 0
		local inDouble = false
		local inSingle = false
		local escaped = false
		for i = 1, #line do
			local ch = string.sub(line, i, i)
			if inDouble then
				if escaped then
					escaped = false
				elseif ch == "\\" then
					escaped = true
				elseif ch == '"' then
					inDouble = false
				end
			elseif inSingle then
				if ch == "'" then
					inSingle = false
				end
			elseif ch == "#" then
				break
			elseif ch == '"' then
				inDouble = true
			elseif ch == "'" then
				inSingle = true
			elseif ch == "[" then
				delta += 1
			elseif ch == "]" then
				delta -= 1
			end
		end
		return delta
	end

	local lines = string.split(raw, "\n")
	local kept: { string } = {}
	local section = ""
	local inCatalog = false
	local offersDepth = 0
	for _, line in lines do
		if offersDepth > 0 then
			offersDepth += bracketDelta(line)
			if offersDepth < 0 then
				offersDepth = 0
			end
			continue
		end
		local hdr = string.match(line, "^%s*%[([^%]]+)%]%s*$") or string.match(line, "^%s*%[([^%]]+)%]%s*#")
		if hdr then
			section = (string.gsub(hdr, "^%s*(.-)%s*$", "%1"))
			inCatalog = section == "catalog" or string.sub(section, 1, 8) == "catalog."
			if inCatalog then
				continue
			end
			table.insert(kept, line)
		elseif inCatalog then
			continue
		elseif
			string.sub(section, 1, 5) == "clis."
			and string.find(section, ".", 6, true) == nil
			and string.match(line, "^%s*offers%s*=") ~= nil
		then
			local d = bracketDelta(line)
			if d > 0 then
				offersDepth = d
			end
			continue
		else
			table.insert(kept, line)
		end
	end

	local padded = "\n" .. table.concat(kept, "\n")
	local a = string.find(padded, "\n%[clis%.agy%]\n")
	assert(a ~= nil, "missing [clis.agy] in .models.toml")
	local b = string.find(padded, "\n%[activities%.", (a :: number) + 1)
	assert(b ~= nil, "missing [activities.*] after [clis.agy] in .models.toml")
	return string.sub(string.sub(padded, 1, a :: number) .. block .. string.sub(padded, b :: number), 2)
end

-- Swaps EVERY model string across all 5 CLIs ([clis.*], [clis.agy.review], [roles.*], [fallback.*])
-- to a completely distinct valid non-xhigh lineup with distinct agy writer/reviewer families.
local function swapAllModels(raw: string): string
	local swapped = raw
	local pairsList = {
		{ "kimi%-code%-k3%.1%-pro", "kimi-code-k4.0-pro" },
		{ "grok%-4%.7", "grok-5.1" },
		{ "claude%-opus%-5%-5", "claude-opus-6-0" },
		{ "claude%-fable%-5%-2", "claude-fable-6-0" },
		{ "claude%-sonnet%-5%-5", "claude-sonnet-6-0" },
		{ "claude%-haiku%-5%-5", "claude-haiku-6-0" },
		{ "gemini%-4%-hydrogen%-medium", "gemini-5-helium-low" },
		{ "gemini%-4%-hydrogen%-high", "gemini-5-helium-medium" },
		{ "gemini%-4%-neon%-high", "gemini-5-boron-high" },
		{ "gemini%-4%-carbon%-high", "gemini-5-oxygen-high" },
		{ "gemini%-4%-neon%-medium", "gemini-5-boron-medium" },
		{ "gemini%-4%-carbon%-medium", "gemini-5-oxygen-medium" },
	}
	for _, p in pairsList do
		swapped = (string.gsub(swapped, p[1], p[2]))
	end
	return swapped
end

local function swapCommentLineup(raw: string): string
	local s = raw
	s = (string.gsub(s, "Gemini 4 Hydrogen %(medium%)", "Gemini 5 Helium (low)"))
	s = (string.gsub(s, "Gemini 4 Hydrogen %(high%)", "Gemini 5 Helium (medium)"))
	s = (string.gsub(s, "Gemini 4 Neon %(high%)", "Gemini 5 Boron (high)"))
	s = (string.gsub(s, "Gemini 4 Carbon %(high%)", "Gemini 5 Oxygen (high)"))
	s = (string.gsub(s, "Gemini 4 Neon medium", "Gemini 5 Boron medium"))
	s = (string.gsub(s, "Gemini 4 Carbon medium", "Gemini 5 Oxygen medium"))
	return s
end

return t.spec("c0500 AC1: promoted acceptance specs are invariant to root model swaps", function(it)
	local repo = buildFixtureRepo()
	local realModels = fs.readFile(`{TOP}/.models.toml`)
	local realZzRules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
	local realFrozenToml = fs.readFile(`{TOP}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`)
	local realUltraPin = fs.readFile(`{TOP}/z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt`)

	it(
		"AC1: all 6 promoted specs pass on real .models.toml and still pass after swapping every model string, prose comments, and regenerated pin fixture",
		function()
			-- 1. Real repository .models.toml passes all 6
			commitModels(repo, realModels)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				if not r.ok then
					error(`{relPath(entry)} failed on real .models.toml:\n{r.stderr}{r.stdout}`)
				end
			end

			-- 2. Swapping ONLY .models.toml (every model ID + header comment) passes all 6 without touching any fixture or skill
			local swapped = swapCommentLineup(swapAllModels(realModels))
			commitModels(repo, swapped)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				if not r.ok then
					error(`{relPath(entry)} failed after swapping .models.toml:\n{r.stderr}{r.stdout}`)
				end
			end

			-- 3. Updating zz-rules/SKILL.md review model names and regenerating models-pin-agy-ultra.expected.txt also stays green
			local swappedRules = (
				string.gsub(
					realZzRules,
					-- f0661 override: agy reviews with Claude and Gemini by ticket now
					"%(agy reviews with Claude and Gemini, by ticket%)",
					"(agy reviews with Gemini 5 Boron and Gemini 5 Oxygen)"
				)
			)
			fs.writeFile(`{repo}/z-nile/skills/zz-rules/SKILL.md`, swappedRules)
			local regen = process.exec(DRIVER, { "regen", repo }, { cwd = repo })
			assert(regen.ok, regen.stderr)
			for _, idx in { 1, 3, 4 } do
				local entry = SPECS[idx]
				local r = runSpec(repo, entry)
				if not r.ok then
					error(
						`{relPath(entry)} failed after updating zz-rules and regenerating pin fixture:\n{r.stderr}{r.stdout}`
					)
				end
			end

			-- Restore skill and fixture for subsequent negative tests
			fs.writeFile(`{repo}/z-nile/skills/zz-rules/SKILL.md`, realZzRules)
			fs.writeFile(
				`{repo}/z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt`,
				realUltraPin
			)
			commitModels(repo, realModels)
		end
	)

	it("AC1: all 6 promoted specs still fail when their structural invariants are violated", function()
		-- 1. Invalid TOML fails the 4 specs that parse root .models.toml (pin-scope, agy-model-cli, activities-caps, c0117/models)
		commitModels(repo, "[clis.agy\nbroken = ==\n")
		for _, idx in { 1, 2, 5, 6 } do
			local entry = SPECS[idx]
			local r = runSpec(repo, entry, true)
			t.expect(`invalid-toml:{entry.file}:{r.ok}`).toBe(`invalid-toml:{entry.file}:false`)
		end

		-- 2. xhigh introduced into [clis.agy] is now allowed (owner ruling 2026-12-20: helium xhigh allowed on agy)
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
		commitModels(repo, withXhigh)
		for _, idx in { 1, 2 } do
			local entry = SPECS[idx]
			local r = runSpec(repo, entry, true)
			t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:true`)
		end

		-- 3. Same writer/reviewer family on agy fails agy-model-cli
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
		commitModels(repo, sameFamily)
		t.expect(runSpec(repo, SPECS[2], true).ok).toBe(false)

		-- 4. Dropping grok.light fails activities-caps and pin-scope
		-- f0661 override: grok.light may be a list now, so the line dropped is whatever `light = ` line [clis.grok] holds
		local noGrokLight, dropped =
			string.gsub(realModels, "(\n%[clis%.grok%]\n.-)\nlight = [^\n]*", "%1", 1)
		t.expect(dropped).toBe(1)
		commitModels(repo, noGrokLight)
		t.expect(runSpec(repo, SPECS[5], true).ok).toBe(false)
		t.expect(runSpec(repo, SPECS[1], true).ok).toBe(false)

		-- 5. Dropping [roles.implementation] fails c0117/models
		local noImplRole = (
			string.gsub(
				realModels,
				"%[roles%.implementation%].-%[roles%.final%-review%]",
				"[roles.final-review]"
			)
		)
		commitModels(repo, noImplRole)
		t.expect(runSpec(repo, SPECS[6], true).ok).toBe(false)

		-- Restore root .models.toml
		commitModels(repo, realModels)

		-- 6. Tampering with frozen root-5e8f5eaa4.models.toml fails pin-scope and pin-fixture
		fs.writeFile(
			`{repo}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`,
			realFrozenToml .. "\n# tamper\n"
		)
		t.expect(runSpec(repo, SPECS[1], true).ok).toBe(false)
		t.expect(runSpec(repo, SPECS[3], true).ok).toBe(false)
		fs.writeFile(`{repo}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`, realFrozenToml)

		t.expect(runSpec(repo, SPECS[3], true).ok).toBe(true)
		fs.writeFile(`{repo}/z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt`, realUltraPin)

		-- 8. Reintroducing retired Gemini 4 Argon fails docs-wording (owner ruling 2026-12-20: helium xhigh allowed)
		local badSkill = (
			string.gsub(realZzRules, "%(agy reviews with [^%)]+%)", "(agy reviews with Gemini 4 Argon)")
		)
		fs.writeFile(`{repo}/z-nile/skills/zz-rules/SKILL.md`, badSkill)
		t.expect(runSpec(repo, SPECS[4], true).ok).toBe(false)
		fs.writeFile(`{repo}/z-nile/skills/zz-rules/SKILL.md`, realZzRules)
	end)
end)
