--!strict
-- c0708 acceptance: sectionBody in z-nile/tests/tooling/headless-autonomy.spec.luau
-- matches only full heading lines ("\n" .. heading .. "\n") with after = start + #heading + 1.
-- Requires only @tests/lib/* and @lune/*.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local HEADING = "## Headless (under `./zn dispatch`)"
local FULL_HEADING = "\n" .. HEADING .. "\n"
local CACHE_BASE = ".cache/c0708-section-anchor"

local RUN_SPEC = [[
local specPath = "./z-nile/tests/tooling/headless-autonomy.spec"
local spec = require(specPath)
for _, case in spec.cases do
	local ok, err = pcall(case.fn)
	if ok then
		print("PASS\t" .. case.name)
	else
		local msg = string.gsub(tostring(err), "[\r\n]+", " ")
		print("FAIL\t" .. case.name .. "\t" .. msg)
	end
end
]]

local FIXTURE_LUAURC =
	'{\n  "languageMode": "strict",\n  "aliases": {\n    "tests": "./z-nile/tests"\n  }\n}\n'

type CaseResult = { passed: boolean, err: string }

local function runFixture(caseId: string, transformRules: (string) -> string): { [string]: CaseResult }
	local dir = `{CACHE_BASE}/{caseId}`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(`{dir}/z-nile/tests/lib`)
	fs.writeDir(`{dir}/z-nile/tests/tooling`)
	fs.writeDir(`{dir}/z-nile/skills/zz-rules`)
	fs.writeDir(`{dir}/z-nile/skills/z-design`)
	fs.writeDir(`{dir}/z-nile/skills/zz-review`)

	local ok, result = pcall(function(): { [string]: CaseResult }
		local init = process.exec("git", { "init", "-q", dir })
		t.assert(init.ok, `git init failed: {init.stderr}{init.stdout}`)
		fixture.check(dir)

		fs.writeFile(`{dir}/.luaurc`, FIXTURE_LUAURC)
		fs.writeFile(`{dir}/run_spec.luau`, RUN_SPEC)
		fs.writeFile(`{dir}/z-nile/tests/lib/t.luau`, fs.readFile("tests/lib/t.luau"))
		fs.writeFile(
			`{dir}/z-nile/tests/tooling/headless-autonomy.spec.luau`,
			fs.readFile("tests/tooling/headless-autonomy.spec.luau")
		)
		local rules = fs.readFile("skills/zz-rules/SKILL.md")
		fs.writeFile(`{dir}/z-nile/skills/zz-rules/SKILL.md`, transformRules(rules))
		fs.writeFile(`{dir}/z-nile/skills/z-design/SKILL.md`, fs.readFile("skills/z-design/SKILL.md"))
		fs.writeFile(`{dir}/z-nile/skills/zz-review/SKILL.md`, fs.readFile("skills/zz-review/SKILL.md"))

		local r = fixture.exec(dir, "lune", { "run", "run_spec.luau" })
		t.assert(r.ok, `lune run run_spec.luau failed ({r.code}): {r.stderr}{r.stdout}`)

		local results: { [string]: CaseResult } = {}
		for line in string.gmatch(r.stdout, "[^\r\n]+") do
			local parts = string.split(line, "\t")
			if parts[1] == "PASS" and parts[2] then
				results[parts[2]] = { passed = true, err = "" }
			elseif parts[1] == "FAIL" and parts[2] then
				results[parts[2]] = { passed = false, err = parts[3] or "" }
			end
		end
		return results
	end)

	pcall(fs.removeDir, dir)
	if not ok then
		error(result, 0)
	end
	return result
end

local function replaceHeadingOnce(rules: string, replacement: string): string
	local start, stop = string.find(rules, FULL_HEADING, 1, true)
	t.assert(start ~= nil and stop ~= nil, `fixture source zz-rules/SKILL.md lacks heading line: {HEADING}`)
	return string.sub(rules, 1, (start :: number) - 1)
		.. replacement
		.. string.sub(rules, (stop :: number) + 1)
end

local ALLOW_CASE =
	"zz-rules Headless section allows autonomous execution mechanics via ./zn guess without halting"
local ESCALATE_CASE =
	"zz-rules Headless section still escalates scope changes, invariant violations, and missing credentials"
local DESIGN_CASE =
	"z-design clarifies that mechanical sequencing and review tactics use ./zn guess without halting"
local REVIEW_CASE =
	"zz-review clarifies that review tactics and mechanical sequencing use ./zn guess without halting"

return t.spec("c0708: headless-autonomy sectionBody full-line heading anchor", function(it)
	it("passes when an inline cross-reference to the heading appears before the real heading", function()
		local results = runFixture("inline-ref-before-heading", function(rules: string): string
			local inlineSection = "\n## Eager parallel execution\n"
				.. "Dispatched runs stay governed by `"
				.. HEADING
				.. "` — never merge or push to `main`.\n"
			return replaceHeadingOnce(rules, inlineSection .. FULL_HEADING)
		end)

		for _, name in { ALLOW_CASE, ESCALATE_CASE, DESIGN_CASE, REVIEW_CASE } do
			local res = results[name]
			t.assert(res ~= nil, `missing case result for: {name}`)
			t.assert(res.passed, `expected pass for "{name}", got failure: {res.err}`)
		end
	end)

	it("fails with missing heading when the heading appears only inline and not on its own line", function()
		local results = runFixture("inline-only-no-heading", function(rules: string): string
			return replaceHeadingOnce(rules, "\nSee " .. HEADING .. " below.\n")
		end)

		for _, name in { ALLOW_CASE, ESCALATE_CASE } do
			local res = results[name]
			t.assert(res ~= nil, `missing case result for: {name}`)
			t.assert(not res.passed, `expected missing-heading failure for "{name}", but it passed`)
			t.assert(
				string.find(res.err, "missing heading: " .. HEADING, 1, true) ~= nil,
				`expected missing heading error for "{name}", got: {res.err}`
			)
		end
		for _, name in { DESIGN_CASE, REVIEW_CASE } do
			local res = results[name]
			t.assert(res ~= nil, `missing case result for: {name}`)
			t.assert(res.passed, `expected pass for "{name}", got failure: {res.err}`)
		end
	end)

	it("does not bleed into the following section when the heading section is empty", function()
		local results = runFixture("empty-section-before-next", function(rules: string): string
			return replaceHeadingOnce(rules, FULL_HEADING .. "## Next section\n")
		end)

		for _, name in { ALLOW_CASE, ESCALATE_CASE } do
			local res = results[name]
			t.assert(res ~= nil, `missing case result for: {name}`)
			t.assert(not res.passed, `expected empty-section failure for "{name}", but it passed`)
			t.assert(
				string.find(res.err, "zz-rules Headless lacks:", 1, true) ~= nil,
				`expected empty-section lacks error for "{name}", got: {res.err}`
			)
		end
		for _, name in { DESIGN_CASE, REVIEW_CASE } do
			local res = results[name]
			t.assert(res ~= nil, `missing case result for: {name}`)
			t.assert(res.passed, `expected pass for "{name}", got failure: {res.err}`)
		end
	end)
end)
