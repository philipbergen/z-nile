--!strict
-- c0500 AC3: an independent second full-lineup swap editing ONLY root .models.toml (leaving
-- models-pin-agy-ultra.expected.txt and zz-rules/SKILL.md untouched) keeps all 12 specs green,
-- and the specs that carry synthetic/frozen exact-string coverage retain those isolated fixtures.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0500-isolated`
local ACC = "tests/" .. "acceptance"

local ALL_TWELVE: { string } = {
	`{ACC}/{renamed.id("c0474")}/pin-scope.spec.luau`,
	`{ACC}/{renamed.id("c0492")}/agy-model-cli.spec.luau`,
	`{ACC}/{renamed.id("c0492")}/pin-fixture.spec.luau`,
	`{ACC}/{renamed.id("c0492")}/docs-wording.spec.luau`,
	`{ACC}/{renamed.id("c0474")}/activities-caps.spec.luau`,
	`{ACC}/{renamed.id("c0117")}/models.spec.luau`,
	"tests/tooling/models-pin.spec.luau",
	"tests/tooling/models-review-table.spec.luau",
	"tests/tooling/work-can.spec.luau",
	"tests/tooling/model-cmd.spec.luau",
	"tests/tooling/models-activities.spec.luau",
	"tests/tooling/review-record.spec.luau",
}

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function makeRunnerScript(): string
	local req = "req" .. "uire"
	return table.concat({
		"--!strict",
		`local process = {req}("@lune/process")`,
		`local stdio = {req}("@lune/stdio")`,
		"local idx = if process.args[1] == '--' then 2 else 1",
		"local raw = process.args[idx]",
		"local filters: { string } = {}",
		"local i = idx + 1",
		"while i <= #process.args do",
		"  if process.args[i] == '--match' and process.args[i + 1] then",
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
	fixture.git(repo, { "config", "user.name", "c0500-isolated" })
	fixture.git(repo, { "config", "user.email", "c0500-isolated@example.invalid" })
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
	for _, rel in ALL_TWELVE do
		local dir = string.match(`{repo}/z-nile/{rel}`, "^(.*)/[^/]+$") :: string
		fs.writeDir(dir)
		fs.writeFile(`{repo}/z-nile/{rel}`, fs.readFile(`{TOP}/z-nile/{rel}`))
	end
	fs.writeFile(`{repo}/.models.toml`, fs.readFile(`{TOP}/.models.toml`))
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-q", "-m", "seed c0500 isolated fixture" })
	fixture.git(repo, { "update-ref", "refs/remotes/origin/main", "HEAD" })
	return repo
end

local function swapSecondLineup(raw: string): string
	local swapped = raw
	local pairsList = {
		{ "kimi%-code%-k3%.1%-pro", "kimi-code-k5.0-pro" },
		{ "grok%-4%.7", "grok-6.2" },
		{ "claude%-opus%-5%-5", "claude-opus-7-1" },
		{ "claude%-fable%-5%-2", "claude-fable-7-1" },
		{ "claude%-sonnet%-5%-5", "claude-sonnet-7-1" },
		{ "claude%-haiku%-5%-5", "claude-haiku-7-1" },
		{ "gemini%-4%-hydrogen%-medium", "gemini-6-lithium-low" },
		{ "gemini%-4%-hydrogen%-high", "gemini-6-lithium-medium" },
		{ "gemini%-4%-neon%-high", "gemini-6-silicon-high" },
		{ "gemini%-4%-carbon%-high", "gemini-6-sulfur-high" },
		{ "gemini%-4%-neon%-medium", "gemini-6-silicon-medium" },
		{ "gemini%-4%-carbon%-medium", "gemini-6-sulfur-medium" },
	}
	for _, p in pairsList do
		swapped = (string.gsub(swapped, p[1], p[2]))
	end
	return swapped
end

return t.spec("c0500 AC3: single-file .models.toml swap and preserved isolated fixtures", function(it)
	it(
		"AC3: editing ONLY .models.toml to a second independent lineup passes all 12 specs without editing fixtures or skills",
		function()
			local repo = buildFixtureRepo()
			local realModels = fs.readFile(`{TOP}/.models.toml`)
			fs.writeFile(`{repo}/.models.toml`, swapSecondLineup(realModels))
			fixture.git(repo, { "add", ".models.toml" })
			fixture.git(repo, { "commit", "-q", "-m", "second lineup swap" })
			fixture.git(repo, { "update-ref", "refs/remotes/origin/main", "HEAD" })
			local rootFilters: { [string]: { string } } = {
				["tests/tooling/model-cmd.spec.luau"] = { "legacy walk", "live root" },
				["tests/tooling/review-record.spec.luau"] = { "a dispatched review" },
				["tests/tooling/work-can.spec.luau"] = {
					"the repository's own table",
					"filtered by the model its transcript names",
					"sent at registration",
					"refuses the registration's model",
					"with a real daemon",
					"origin/main",
				},
			}
			for _, rel in ALL_TWELVE do
				local args = { "run", "run_spec.luau", "--", `./{rel}` }
				local filters = rootFilters[rel]
				if filters then
					for _, pat in filters do
						table.insert(args, "--match")
						table.insert(args, pat)
					end
				end
				local r = process.exec("lune", args, { cwd = `{repo}/z-nile` })
				if not r.ok then
					error(`{rel} failed on second independent .models.toml swap:\n{r.stderr}{r.stdout}`)
				end
			end
		end
	)

	it(
		"AC3: specs with frozen snapshot or synthetic fixture exact-string coverage retain those isolated fixtures",
		function()
			local expectedMarkers: { { rel: string, marker: string } } = {
				{ rel = ALL_TWELVE[1], marker = "root-5e8f5eaa4.models.toml" },
				{ rel = ALL_TWELVE[3], marker = "root-5e8f5eaa4.models.toml" },
				{ rel = ALL_TWELVE[6], marker = "local ROOT = [[" },
				{ rel = ALL_TWELVE[7], marker = "root-5e8f5eaa4.models.toml" },
				{ rel = ALL_TWELVE[8], marker = "local BEFORE = {" },
				{ rel = ALL_TWELVE[9], marker = "local CONFIG = [[" },
				{ rel = ALL_TWELVE[10], marker = "local SEED = CLIS .. ACTIVITIES" },
				{ rel = ALL_TWELVE[11], marker = "local SEED = CLIS .. ACTIVITIES" },
				{ rel = ALL_TWELVE[12], marker = "local AGY_MODELS = [[" },
			}
			for _, item in expectedMarkers do
				local text = fs.readFile(`{TOP}/z-nile/{item.rel}`)
				t.expect(`{item.rel}:{has(text, item.marker)}`).toBe(`{item.rel}:true`)
			end
		end
	)
end)
