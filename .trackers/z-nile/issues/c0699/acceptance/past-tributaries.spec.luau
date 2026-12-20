--!strict
-- c0699 AC1: every historical done raft and loose done issue listed by c0699 carries exactly one non-empty
-- `tributary:` frontmatter value defined in its project's tributaries.toml (and never a reserved word),
-- and every done raft or loose done issue anywhere in the registry that declares `tributary:` uses a single
-- defined, non-reserved name. The one-time exact-set check (`./zn list earlier-work` empty) lives in check.sh (AC2)
-- so unrelated future rafts omitting `tributary:` never turn this promoted spec red.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local RESERVED: { [string]: boolean } = {
	backlog = true,
	active = true,
	done = true,
	closed = true,
	retired = true,
	unsorted = true,
	["earlier-work"] = true,
	all = true,
}

type ExpectedEntry = { project: string, kind: string, id: string }

local PAST_RAFTS: { ExpectedEntry } = {
	-- arcade (4)
	{ project = "arcade", kind = "raft", id = "R0110" },
	{ project = "arcade", kind = "raft", id = "R0121" },
	{ project = "arcade", kind = "raft", id = "R0126" },
	{ project = "arcade", kind = "raft", id = "R0127" },
	-- pickman (41: 39 missing key + 2 blank key R0318, R0328)
	{ project = "pickman", kind = "raft", id = "R0001" },
	{ project = "pickman", kind = "raft", id = "R0003" },
	{ project = "pickman", kind = "raft", id = "R0004" },
	{ project = "pickman", kind = "raft", id = "R0005" },
	{ project = "pickman", kind = "raft", id = "R0008" },
	{ project = "pickman", kind = "raft", id = "R0009" },
	{ project = "pickman", kind = "raft", id = "R0010" },
	{ project = "pickman", kind = "raft", id = "R0011" },
	{ project = "pickman", kind = "raft", id = "R0012" },
	{ project = "pickman", kind = "raft", id = "R0015" },
	{ project = "pickman", kind = "raft", id = "R0017" },
	{ project = "pickman", kind = "raft", id = "R0018" },
	{ project = "pickman", kind = "raft", id = "R0024" },
	{ project = "pickman", kind = "raft", id = "R0032" },
	{ project = "pickman", kind = "raft", id = "R0033" },
	{ project = "pickman", kind = "raft", id = "R0034" },
	{ project = "pickman", kind = "raft", id = "R0035" },
	{ project = "pickman", kind = "raft", id = "R0036" },
	{ project = "pickman", kind = "raft", id = "R0037" },
	{ project = "pickman", kind = "raft", id = "R0041" },
	{ project = "pickman", kind = "raft", id = "R0044" },
	{ project = "pickman", kind = "raft", id = "R0045" },
	{ project = "pickman", kind = "raft", id = "R0046" },
	{ project = "pickman", kind = "raft", id = "R0051" },
	{ project = "pickman", kind = "raft", id = "R0053" },
	{ project = "pickman", kind = "raft", id = "R0054" },
	{ project = "pickman", kind = "raft", id = "R0056" },
	{ project = "pickman", kind = "raft", id = "R0057" },
	{ project = "pickman", kind = "raft", id = "R0058" },
	{ project = "pickman", kind = "raft", id = "R0059" },
	{ project = "pickman", kind = "raft", id = "R0060" },
	{ project = "pickman", kind = "raft", id = "R0065" },
	{ project = "pickman", kind = "raft", id = "R0082" },
	{ project = "pickman", kind = "raft", id = "R0094" },
	{ project = "pickman", kind = "raft", id = "R0101" },
	{ project = "pickman", kind = "raft", id = "R0118" },
	{ project = "pickman", kind = "raft", id = "R0119" },
	{ project = "pickman", kind = "raft", id = "R0120" },
	{ project = "pickman", kind = "raft", id = "R0125" },
	{ project = "pickman", kind = "raft", id = "R0318" },
	{ project = "pickman", kind = "raft", id = "R0328" },
	-- portal (1)
	{ project = "portal", kind = "raft", id = "R0117" },
	-- z-nile (70: 60 missing key + 10 blank key R0211..R0342)
	{ project = "z-nile", kind = "raft", id = "R0002" },
	{ project = "z-nile", kind = "raft", id = "R0006" },
	{ project = "z-nile", kind = "raft", id = "R0007" },
	{ project = "z-nile", kind = "raft", id = "R0013" },
	{ project = "z-nile", kind = "raft", id = "R0014" },
	{ project = "z-nile", kind = "raft", id = "R0016" },
	{ project = "z-nile", kind = "raft", id = "R0019" },
	{ project = "z-nile", kind = "raft", id = "R0020" },
	{ project = "z-nile", kind = "raft", id = "R0021" },
	{ project = "z-nile", kind = "raft", id = "R0022" },
	{ project = "z-nile", kind = "raft", id = "R0023" },
	{ project = "z-nile", kind = "raft", id = "R0025" },
	{ project = "z-nile", kind = "raft", id = "R0026" },
	{ project = "z-nile", kind = "raft", id = "R0027" },
	{ project = "z-nile", kind = "raft", id = "R0028" },
	{ project = "z-nile", kind = "raft", id = "R0031" },
	{ project = "z-nile", kind = "raft", id = "R0038" },
	{ project = "z-nile", kind = "raft", id = "R0042" },
	{ project = "z-nile", kind = "raft", id = "R0043" },
	{ project = "z-nile", kind = "raft", id = "R0047" },
	{ project = "z-nile", kind = "raft", id = "R0048" },
	{ project = "z-nile", kind = "raft", id = "R0049" },
	{ project = "z-nile", kind = "raft", id = "R0050" },
	{ project = "z-nile", kind = "raft", id = "R0052" },
	{ project = "z-nile", kind = "raft", id = "R0055" },
	{ project = "z-nile", kind = "raft", id = "R0063" },
	{ project = "z-nile", kind = "raft", id = "R0064" },
	{ project = "z-nile", kind = "raft", id = "R0067" },
	{ project = "z-nile", kind = "raft", id = "R0068" },
	{ project = "z-nile", kind = "raft", id = "R0072" },
	{ project = "z-nile", kind = "raft", id = "R0075" },
	{ project = "z-nile", kind = "raft", id = "R0076" },
	{ project = "z-nile", kind = "raft", id = "R0078" },
	{ project = "z-nile", kind = "raft", id = "R0079" },
	{ project = "z-nile", kind = "raft", id = "R0081" },
	{ project = "z-nile", kind = "raft", id = "R0083" },
	{ project = "z-nile", kind = "raft", id = "R0085" },
	{ project = "z-nile", kind = "raft", id = "R0086" },
	{ project = "z-nile", kind = "raft", id = "R0087" },
	{ project = "z-nile", kind = "raft", id = "R0088" },
	{ project = "z-nile", kind = "raft", id = "R0089" },
	{ project = "z-nile", kind = "raft", id = "R0092" },
	{ project = "z-nile", kind = "raft", id = "R0096" },
	{ project = "z-nile", kind = "raft", id = "R0102" },
	{ project = "z-nile", kind = "raft", id = "R0103" },
	{ project = "z-nile", kind = "raft", id = "R0109" },
	{ project = "z-nile", kind = "raft", id = "R0111" },
	{ project = "z-nile", kind = "raft", id = "R0112" },
	{ project = "z-nile", kind = "raft", id = "R0113" },
	{ project = "z-nile", kind = "raft", id = "R0115" },
	{ project = "z-nile", kind = "raft", id = "R0116" },
	{ project = "z-nile", kind = "raft", id = "R0129" },
	{ project = "z-nile", kind = "raft", id = "R0130" },
	{ project = "z-nile", kind = "raft", id = "R0131" },
	{ project = "z-nile", kind = "raft", id = "R0132" },
	{ project = "z-nile", kind = "raft", id = "R0133" },
	{ project = "z-nile", kind = "raft", id = "R0134" },
	{ project = "z-nile", kind = "raft", id = "R0135" },
	{ project = "z-nile", kind = "raft", id = "R0136" },
	{ project = "z-nile", kind = "raft", id = "R0137" },
	{ project = "z-nile", kind = "raft", id = "R0211" },
	{ project = "z-nile", kind = "raft", id = "R0251" },
	{ project = "z-nile", kind = "raft", id = "R0268" },
	{ project = "z-nile", kind = "raft", id = "R0275" },
	{ project = "z-nile", kind = "raft", id = "R0277" },
	{ project = "z-nile", kind = "raft", id = "R0287" },
	{ project = "z-nile", kind = "raft", id = "R0329" },
	{ project = "z-nile", kind = "raft", id = "R0330" },
	{ project = "z-nile", kind = "raft", id = "R0331" },
	{ project = "z-nile", kind = "raft", id = "R0342" },
}

local LOOSE_ISSUES: { ExpectedEntry } = {
	{ project = "z-nile", kind = "issue", id = "c0009" },
	{ project = "z-nile", kind = "issue", id = "c0035" },
	{ project = "z-nile", kind = "issue", id = "c0036" },
	{ project = "z-nile", kind = "issue", id = "c0037" },
	{ project = "z-nile", kind = "issue", id = "c0039" },
	{ project = "z-nile", kind = "issue", id = "c0040" },
}

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

-- Reads every registered project's name -> root from z-nile/projects.toml.
local function loadProjects(): { [string]: string }
	local text = fs.readFile(`{TOP}/z-nile/projects.toml`) .. "\n[[project]]"
	local out: { [string]: string } = {}
	for block in string.gmatch(text, "%[%[project%]%](.-)%f[%[]") do
		local name = string.match(block, '\nname%s*=%s*"([^"]+)"')
		local root = string.match(block, '\nroot%s*=%s*"([^"]+)"')
		if name and root then
			out[name] = root
		end
	end
	return out
end

-- Reads the defined tributary names from <root>/tributaries.toml.
local function loadDefinedTributaries(root: string): { [string]: boolean }
	local path = `{TOP}/{root}/tributaries.toml`
	local out: { [string]: boolean } = {}
	if not fs.isFile(path) then
		return out
	end
	local text = fs.readFile(path) .. "\n[[tributary]]"
	for block in string.gmatch(text, "%[%[tributary%]%](.-)%f[%[]") do
		local name = string.match(block, '\nname%s*=%s*"([^"]+)"')
			or string.match(block, "\nname%s*=%s*'([^']+)'")
		if name then
			out[name] = true
		end
	end
	return out
end

-- Extracts all `tributary:` values and the `raft:` value from YAML frontmatter.
local function parseFrontmatter(text: string): ({ string }, string, boolean)
	local body = string.match(text, "^%-%-%-\r?\n(.-)\r?\n%-%-%-")
	if not body then
		return {}, "", false
	end
	local tribs: { string } = {}
	local raft = ""
	for line in string.gmatch(body .. "\n", "([^\n]*)\n") do
		local clean = string.gsub(line, "\r$", "")
		local k, v = string.match(clean, "^([%w_%-]+)%s*:%s*(.*)$")
		if k == "tributary" and v then
			table.insert(tribs, trim(v))
		elseif k == "raft" and v then
			raft = trim(v)
		end
	end
	return tribs, raft, true
end

local function checkEntry(
	projects: { [string]: string },
	definedByRoot: { [string]: { [string]: boolean } },
	entry: ExpectedEntry,
	requireNonEmpty: boolean
): string?
	local root = projects[entry.project]
	if not root then
		return `{entry.id}: unknown project {entry.project}`
	end
	local id = entry.id
	local sub = if entry.kind == "raft" then "rafts" else "issues"
	local rel = `{root}/{sub}/done/{id}/{id}.md`
	local abs = `{TOP}/{rel}`
	if not fs.isFile(abs) then
		return `{rel}: missing done document`
	end
	local tribs, _, ok = parseFrontmatter(fs.readFile(abs))
	if not ok then
		return `{rel}: missing YAML frontmatter`
	end
	if #tribs > 1 then
		return `{rel}: repeated tributary: key ({#tribs} entries)`
	end
	local val = tribs[1] or ""
	if val == "" then
		if requireNonEmpty then
			return `{rel}: missing or blank tributary:`
		end
		return nil
	end
	if RESERVED[val] then
		return `{rel}: tributary {val} is a reserved name`
	end
	local defined = definedByRoot[root]
	if not defined or not defined[val] then
		return `{rel}: tributary {val} is not defined in {root}/tributaries.toml`
	end
	return nil
end

local function buildContext(): ({ [string]: string }, { [string]: { [string]: boolean } })
	local projects = loadProjects()
	local definedByRoot: { [string]: { [string]: boolean } } = {}
	for _, root in projects do
		definedByRoot[root] = loadDefinedTributaries(root)
	end
	return projects, definedByRoot
end

return t.spec("c0699 past done rafts and loose issues have valid tributaries", function(it)
	it("AC1: all 116 past done rafts have a single non-empty tributary defined in their project", function()
		local projects, definedByRoot = buildContext()
		local problems: { string } = {}
		for _, entry in PAST_RAFTS do
			local err = checkEntry(projects, definedByRoot, entry, true)
			if err then
				table.insert(problems, err)
			end
		end
		t.expect(#PAST_RAFTS).toBe(116)
		t.assert(#problems == 0, `{#problems} past done raft(s) failed:\n{table.concat(problems, "\n")}`)
	end)

	it("AC1: all 6 loose done issues have a single non-empty tributary defined in their project", function()
		local projects, definedByRoot = buildContext()
		local problems: { string } = {}
		for _, entry in LOOSE_ISSUES do
			local err = checkEntry(projects, definedByRoot, entry, true)
			if err then
				table.insert(problems, err)
			end
		end
		t.expect(#LOOSE_ISSUES).toBe(6)
		t.assert(#problems == 0, `{#problems} loose done issue(s) failed:\n{table.concat(problems, "\n")}`)
	end)

	it(
		"AC1: every done raft and loose done issue that sets tributary uses a single defined non-reserved name",
		function()
			local projects, definedByRoot = buildContext()
			local problems: { string } = {}
			local checked = 0
			for projName, root in projects do
				local raftsDir = `{TOP}/{root}/rafts/done`
				if fs.isDir(raftsDir) then
					for _, entry in fs.readDir(raftsDir) do
						if string.match(entry, "^R%d+$") and fs.isFile(`{raftsDir}/{entry}/{entry}.md`) then
							checked += 1
							local err = checkEntry(
								projects,
								definedByRoot,
								{ project = projName, kind = "raft", id = entry },
								false
							)
							if err then
								table.insert(problems, err)
							end
						end
					end
				end
				local issuesDir = `{TOP}/{root}/issues/done`
				if fs.isDir(issuesDir) then
					for _, entry in fs.readDir(issuesDir) do
						if string.match(entry, "^[fdc]%d+$") then
							local path = `{issuesDir}/{entry}/{entry}.md`
							if fs.isFile(path) then
								local _, raft, ok = parseFrontmatter(fs.readFile(path))
								if ok and raft == "" then
									checked += 1
									local err = checkEntry(
										projects,
										definedByRoot,
										{ project = projName, kind = "issue", id = entry },
										false
									)
									if err then
										table.insert(problems, err)
									end
								end
							end
						end
					end
				end
			end
			t.assert(checked >= 122, `expected at least 122 done units scanned, got {checked}`)
			t.assert(
				#problems == 0,
				`{#problems} done unit(s) declared an invalid tributary:\n{table.concat(problems, "\n")}`
			)
		end
	)

	it("AC1: no listed raft or loose issue assigns a reserved tributary name", function()
		local projects = loadProjects()
		local bad: { string } = {}
		local allEntries: { ExpectedEntry } = {}
		for _, e in PAST_RAFTS do
			table.insert(allEntries, e)
		end
		for _, e in LOOSE_ISSUES do
			table.insert(allEntries, e)
		end
		for _, entry in allEntries do
			local root = projects[entry.project]
			local id = entry.id
			local sub = if entry.kind == "raft" then "rafts" else "issues"
			local abs = `{TOP}/{root}/{sub}/done/{id}/{id}.md`
			if fs.isFile(abs) then
				local tribs, _, ok = parseFrontmatter(fs.readFile(abs))
				if ok and tribs[1] and RESERVED[tribs[1]] then
					table.insert(bad, `{entry.id}: reserved tributary {tribs[1]}`)
				end
			end
		end
		t.assert(#bad == 0, `reserved tributary names found:\n{table.concat(bad, "\n")}`)
		t.expect(#allEntries).toBe(122)
	end)
end)
