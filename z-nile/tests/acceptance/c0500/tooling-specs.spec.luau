--!strict
-- c0500 AC2: the 6 tests/tooling/ specs (models-pin, models-review-table, work-can, model-cmd,
-- models-activities, review-record) pass on the real root .models.toml, pass when every configured
-- model string in root .models.toml is swapped to another valid non-xhigh lineup, and still fail
-- when their structural invariants are violated (while c0474/review-table-checks stays green).
-- c0524 override: the six were white-box Luau over the engine's models code and were deleted with it. Each now runs
-- in its Go form: a check of the c0500 lineup driver (./lineup) holding the spec's cases that read the root
-- .models.toml (for model-cmd, review-record and work-can, the cases this spec once picked by name); their cases on
-- synthetic tables are Go unit tests of guardutil and model.
-- c0474/review-table-checks still runs as Luau.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local lineup = require("./lineup")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0500-tooling`
local ACC = "tests/" .. "acceptance"

local TOOL_SPECS: { string } = {
	"tests/tooling/models-pin.spec.luau",
	"tests/tooling/models-review-table.spec.luau",
	"tests/tooling/work-can.spec.luau",
	"tests/tooling/model-cmd.spec.luau",
	"tests/tooling/models-activities.spec.luau",
	"tests/tooling/review-record.spec.luau",
}
-- the lineup driver's check that is each tooling spec's Go form
local CHECK: { [string]: string } = {
	["tests/tooling/models-pin.spec.luau"] = "models-pin",
	["tests/tooling/models-review-table.spec.luau"] = "models-review-table",
	["tests/tooling/work-can.spec.luau"] = "work-can",
	["tests/tooling/model-cmd.spec.luau"] = "model-cmd",
	["tests/tooling/models-activities.spec.luau"] = "models-activities",
	["tests/tooling/review-record.spec.luau"] = "review-record",
}
local DRIVER = `{BASE}-go/driver`

local REVIEW_TABLE_CHECKS = `{ACC}/{renamed.id("c0474")}/review-table-checks.spec.luau`

local function makeRunnerScript(): string
	local req = "req" .. "uire"
	return table.concat({
		"--!strict",
		`local process = {req}("@lune/process")`,
		`local stdio = {req}("@lune/stdio")`,
		"local idx = if process.args[1] == '--' then 2 else 1",
		"local raw = process.args[idx]",
		"local failFast = false",
		"local filters: { string } = {}",
		"local i = idx + 1",
		"while i <= #process.args do",
		"  if process.args[i] == '--fail-fast' then",
		"    failFast = true",
		"  elseif process.args[i] == '--match' and process.args[i + 1] then",
		"    table.insert(filters, process.args[i + 1])",
		"    i += 1",
		"  end",
		"  i += 1",
		"end",
		'local target = (string.gsub(raw, "%.luau$", ""))',
		`local spec = {req}(target)`,
		"local matched, failed = 0, 0",
		"for _, c in spec.cases do",
		"  local want = #filters == 0",
		"  for _, pat in filters do",
		"    if string.find(c.name, pat, 1, true) ~= nil then want = true break end",
		"  end",
		"  if not want then continue end",
		"  matched += 1",
		"  local ok, err = pcall(c.fn)",
		"  if not ok then",
		"    failed += 1",
		'    stdio.ewrite("FAIL " .. c.name .. ": " .. tostring(err) .. "\\n")',
		"    if failFast then break end",
		"  end",
		"end",
		"if matched == 0 then",
		'  stdio.ewrite("FAIL: 0 cases matched filter\\n")',
		"  process.exit(1)",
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
	fixture.git(repo, { "config", "user.name", "c0500-tooling" })
	fixture.git(repo, { "config", "user.email", "c0500-tooling@example.invalid" })
	engine.copy(TOP, repo)
	fs.writeFile(`{repo}/.luaurc`, fs.readFile(`{TOP}/.luaurc`))
	fs.writeFile(`{repo}/.gitignore`, fs.readFile(`{TOP}/.gitignore`))
	if fs.isFile(`{TOP}/.cache/bin/znlive`) then
		fs.writeDir(`{repo}/.cache/bin`)
		cp(`{TOP}/.cache/bin/znlive`, `{repo}/.cache/bin/znlive`)
	end
	fs.writeDir(`{repo}/z-nile/tests/fixtures`)
	cp(`{TOP}/z-nile/tests/lib`, `{repo}/z-nile/tests/lib`)
	cp(`{TOP}/z-nile/tests/fixtures/models`, `{repo}/z-nile/tests/fixtures/models`)
	fs.writeFile(`{repo}/z-nile/run_spec.luau`, makeRunnerScript())
	lineup.build(TOP, HERE, `{BASE}-go`)
	-- review-table-checks reads the lineup driver's source (c0524)
	for _, rel in { REVIEW_TABLE_CHECKS, `{ACC}/c0500/lineup.luau` } do
		local dir = string.match(`{repo}/z-nile/{rel}`, "^(.*)/[^/]+$") :: string
		fs.writeDir(dir)
		fs.writeFile(`{repo}/z-nile/{rel}`, fs.readFile(`{TOP}/z-nile/{rel}`))
	end
	fs.writeFile(`{repo}/.models.toml`, fs.readFile(`{TOP}/.models.toml`))
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed c0500 tooling fixture" })
	fixture.git(repo, { "update-ref", "refs/remotes/origin/main", "HEAD" })
	return repo
end

local function commitModels(repo: string, content: string)
	fs.writeFile(`{repo}/.models.toml`, content)
	fixture.git(repo, { "add", ".models.toml" })
	fixture.git(repo, { "commit", "-q", "--allow-empty", "-m", "update models" })
	fixture.git(repo, { "update-ref", "refs/remotes/origin/main", "HEAD" })
end

local function runSpec(repo: string, rel: string, failFast: boolean?): fixture.Result
	local check = CHECK[rel]
	if check then
		local d = process.exec(DRIVER, { check, repo, `{BASE}/scratch` }, { cwd = repo })
		return { ok = d.ok, code = d.code, stdout = d.stdout, stderr = d.stderr }
	end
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

return t.spec("c0500 AC2: tooling specs are invariant to root model swaps", function(it)
	local repo = buildFixtureRepo()
	local realModels = fs.readFile(`{TOP}/.models.toml`)
	local realFrozenToml = fs.readFile(`{TOP}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`)

	it(
		"AC2: all 6 tooling specs and c0474/review-table-checks pass on real .models.toml and still pass after swapping every model string in .models.toml",
		function()
			-- 1. Real repository .models.toml passes all 6 tooling specs + review-table-checks
			commitModels(repo, realModels)
			for _, rel in TOOL_SPECS do
				local r = runSpec(repo, rel)
				if not r.ok then
					error(`{rel} failed on real .models.toml:\n{r.stderr}{r.stdout}`)
				end
			end
			local rtc = runSpec(repo, REVIEW_TABLE_CHECKS)
			if not rtc.ok then
				error(`{REVIEW_TABLE_CHECKS} failed:\n{rtc.stderr}{rtc.stdout}`)
			end

			-- 2. Swapping EVERY model string in .models.toml alone keeps all 6 tooling specs green
			commitModels(repo, swapAllModels(realModels))
			for _, rel in TOOL_SPECS do
				local r = runSpec(repo, rel)
				if not r.ok then
					error(`{rel} failed after swapping .models.toml:\n{r.stderr}{r.stdout}`)
				end
			end

			commitModels(repo, realModels)
		end
	)

	it("AC2: tooling specs still fail when their structural invariants are violated", function()
		-- 1. Invalid TOML fails all 6 tooling specs
		commitModels(repo, "[clis.agy\nbroken = ==\n")
		for _, rel in TOOL_SPECS do
			local r = runSpec(repo, rel, true)
			t.expect(`invalid-toml:{rel}:{r.ok}`).toBe(`invalid-toml:{rel}:false`)
		end

		-- 2. xhigh introduced into [clis.agy] is now allowed for plain aliases (owner ruling 2026-12-20 / f0661),
		--    while model-cmd still fails on xhigh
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
		for _, idx in { 1, 2, 4, 5 } do
			local rel = TOOL_SPECS[idx]
			local r = runSpec(repo, rel, true)
			local want = idx ~= 4
			t.expect(`xhigh:{rel}:{r.ok}`).toBe(`xhigh:{rel}:{want}`)
		end

		-- 3. Reviewer family equals writer family on agy fails models-review-table and models-activities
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
				'heavy = { model = "gemini-4-neon-medium" }',
				"",
			}, "\n")
		)
		commitModels(repo, sameFamily)
		t.expect(runSpec(repo, TOOL_SPECS[2], true).ok).toBe(false)
		t.expect(runSpec(repo, TOOL_SPECS[5], true).ok).toBe(false)

		-- 4. Missing agy ultra fails models-pin, models-review-table, models-activities, and work-can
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
		commitModels(repo, missingUltra)
		for _, idx in { 1, 2, 3, 5 } do
			local rel = TOOL_SPECS[idx]
			local r = runSpec(repo, rel, true)
			t.expect(`missing-ultra:{rel}:{r.ok}`).toBe(`missing-ultra:{rel}:false`)
		end

		-- 5. Tampering with a model in frozen root-5e8f5eaa4.models.toml fails models-pin
		commitModels(repo, realModels)
		fs.writeFile(
			`{repo}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`,
			(string.gsub(realFrozenToml, "grok%-4%.7", "grok-9.9"))
		)
		t.expect(runSpec(repo, TOOL_SPECS[1], true).ok).toBe(false)
		fs.writeFile(`{repo}/z-nile/tests/fixtures/models/root-5e8f5eaa4.models.toml`, realFrozenToml)
	end)
end)
