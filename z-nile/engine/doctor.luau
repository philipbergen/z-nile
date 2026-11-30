--!strict
-- Host and repository diagnostics (`./zn doctor`, f0475): pure evaluation over collected inputs with thin read-only
-- probes at the edge (`zz-arch` rule 4). Verifies git, gh, rokit.toml tools, optional Go >= 1.24, .claude/ and .agents/
-- skills/hooks/verifier parity, and .models.toml CLI binary coverage in < 1s without network or live model calls.
local fs = require("@lune/fs")
local models = require("./models")
local process = require("@lune/process")
local rounds = require("./rounds")
local serde = require("@lune/serde")
local skills = require("./skills")

local doctor = {}

export type Status = "ok" | "warn" | "fail"
export type CheckResult = { name: string, status: Status, detail: string }
export type Report = { ok: boolean, checks: { CheckResult }, failures: number, warnings: number }
export type Input = {
	bins: { [string]: string? },
	goVersion: string?,
	rokitToml: string?,
	projectsTomlErr: string?,
	skillsProblems: { string },
	skillCount: number,
	claudeSettings: string?,
	agentsHooks: string?,
	hookScriptsPresent: { [string]: boolean },
	verifierDoc: string?,
	modelsLayers: { models.Layer }?,
	modelsErr: string?,
}

doctor.GO_MIN_MINOR = 24
doctor.ALLOWED_VERIFIER_TOOLS = {
	view_file = true,
	list_dir = true,
	find_by_name = true,
	grep_search = true,
	run_command = true,
} :: { [string]: boolean }
local INSPECTION_TOOLS: { [string]: boolean } = {
	view_file = true,
	list_dir = true,
	find_by_name = true,
	grep_search = true,
}
doctor.REQUIRED_HOOK_SCRIPTS = {
	"scripts/hooks/pre-bash.sh",
	"scripts/hooks/post-edit.sh",
	"scripts/hooks/session-end.sh",
}
local ONE_SETTING_ACTIVITIES: { [string]: boolean } = {
	idea = true,
	["idea-challenge"] = true,
	approve = true,
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

-- Parses `go<major>.<minor>...` (e.g. `go1.24.2` -> 1, 24). Pure.
function doctor.parseGoMinor(version: string): (number?, number?)
	local majStr, minStr = string.match(version, "go(%d+)%.(%d+)")
	if not majStr or not minStr then
		return nil, nil
	end
	return tonumber(majStr), tonumber(minStr)
end

local function stripQuotes(s: string): string
	local dq = string.match(s, '^"(.*)"$')
	if dq then
		return dq
	end
	local sq = string.match(s, "^'(.*)'$")
	if sq then
		return sq
	end
	return s
end

-- Validates `.agents/agents/verifier.md` YAML frontmatter for read-only sandboxed execution. Pure.
function doctor.checkVerifier(text: string?): { string }
	local file = ".agents/agents/verifier.md"
	if text == nil then
		return { `{file}: missing` }
	end
	local norm = (string.gsub(text :: string, "\r\n", "\n"))
	local front = string.match(norm, "^%-%-%-\n(.-)\n%-%-%-")
	if not front then
		return { `{file}: missing YAML frontmatter` }
	end
	local problems: { string } = {}
	local fields: { [string]: string } = {}
	local tools: { string } = {}
	local inTools = false
	for rawLine in string.gmatch((front :: string) .. "\n", "([^\n]*)\n") do
		local line = string.gsub(rawLine, "#.*$", "")
		if trim(line) == "" then
			continue
		end
		if inTools then
			local item = string.match(line, "^%s+%-%s*(.-)%s*$") or string.match(line, "^%-%s*(.-)%s*$")
			if item then
				local tool = trim(stripQuotes(item))
				if tool ~= "" then
					table.insert(tools, tool)
				end
				continue
			end
			inTools = false
		end
		local k, v = string.match(line, "^([%w_%-]+):%s*(.-)%s*$")
		if not k then
			table.insert(problems, `{file}: malformed frontmatter line "{trim(rawLine)}"`)
			continue
		end
		if fields[k] ~= nil then
			table.insert(problems, `{file}: repeated frontmatter key {k}`)
			continue
		end
		fields[k] = v :: string
		if k == "tools" then
			local inline = string.match(v :: string, "^%[(.*)%]$")
			if inline then
				for part in string.gmatch(inline, "[^,]+") do
					local tool = trim(stripQuotes(part))
					if tool ~= "" then
						table.insert(tools, tool)
					end
				end
			elseif v == "" then
				inTools = true
			else
				table.insert(problems, `{file}: tools must be a YAML list`)
			end
		end
	end
	if fields.name ~= "verifier" then
		table.insert(problems, `{file}: name must be verifier`)
	end
	if not fields.description or trim(stripQuotes(fields.description)) == "" then
		table.insert(problems, `{file}: missing description`)
	end
	if fields.subagent ~= "true" then
		table.insert(problems, `{file}: subagent must be true`)
	end
	if fields.mainAgent ~= nil and fields.mainAgent ~= "false" then
		table.insert(problems, `{file}: mainAgent must be false`)
	end
	if fields.commandExecutionPolicy ~= "sandbox" then
		table.insert(problems, `{file}: commandExecutionPolicy must be sandbox`)
	end
	if fields.tools == nil or #tools == 0 then
		table.insert(problems, `{file}: tools must be a non-empty list`)
	else
		local seenTools: { [string]: boolean } = {}
		local hasRunCommand = false
		local hasInspection = false
		for _, tool in tools do
			if seenTools[tool] then
				table.insert(problems, `{file}: duplicate tool {tool}`)
				continue
			end
			seenTools[tool] = true
			if not doctor.ALLOWED_VERIFIER_TOOLS[tool] then
				table.insert(problems, `{file}: disallowed tool {tool} (read-only sandboxed verifier only)`)
			else
				if tool == "run_command" then
					hasRunCommand = true
				end
				if INSPECTION_TOOLS[tool] then
					hasInspection = true
				end
			end
		end
		if not hasRunCommand then
			table.insert(problems, `{file}: tools must include run_command`)
		end
		if not hasInspection then
			table.insert(problems, `{file}: tools must include at least one inspection tool`)
		end
	end
	return problems
end

local function claudeHasHook(groups: any, needle: string): boolean
	if type(groups) ~= "table" then
		return false
	end
	for _, group in groups :: { any } do
		if type(group) == "table" and type(group.hooks) == "table" then
			for _, h in group.hooks :: { any } do
				if type(h) == "table" and type(h.command) == "string" and has(h.command, needle) then
					return true
				end
			end
		end
	end
	return false
end

-- Validates `.claude/settings.json`, `.agents/hooks.json`, and executability of required hook scripts. Pure.
function doctor.checkHooksParity(
	claudeSettings: string?,
	agentsHooks: string?,
	scriptsPresent: { [string]: boolean }
): { string }
	local problems: { string } = {}
	for _, rel in doctor.REQUIRED_HOOK_SCRIPTS do
		if not scriptsPresent[rel] then
			table.insert(problems, `{rel}: missing or not executable`)
		end
	end
	if claudeSettings == nil then
		table.insert(problems, ".claude/settings.json: missing")
	else
		local okC, cCfg = pcall(function(): any
			return serde.decode("json", claudeSettings :: string)
		end)
		if not okC or type(cCfg) ~= "table" or type((cCfg :: any).hooks) ~= "table" then
			table.insert(problems, ".claude/settings.json: missing or invalid hooks")
		else
			local hooks = (cCfg :: any).hooks
			if not claudeHasHook(hooks.PreToolUse, "pre-bash.sh") then
				table.insert(problems, ".claude/settings.json: missing PreToolUse hook for pre-bash.sh")
			end
			if not claudeHasHook(hooks.PostToolUse, "post-edit.sh") then
				table.insert(problems, ".claude/settings.json: missing PostToolUse hook for post-edit.sh")
			end
			if not claudeHasHook(hooks.SessionEnd, "session-end.sh") then
				table.insert(problems, ".claude/settings.json: missing SessionEnd hook for session-end.sh")
			end
		end
	end
	if agentsHooks == nil then
		table.insert(problems, ".agents/hooks.json: missing")
	else
		local okA, aCfg = pcall(function(): any
			return serde.decode("json", agentsHooks :: string)
		end)
		if not okA or type(aCfg) ~= "table" then
			table.insert(problems, ".agents/hooks.json: invalid JSON")
		else
			local foundPre, foundPost, foundStop = false, false, false
			for _, spec in aCfg :: { [any]: any } do
				if type(spec) ~= "table" or spec.enabled == false then
					continue
				end
				if type(spec.PreToolUse) == "table" then
					for _, group in spec.PreToolUse do
						if
							type(group) == "table"
							and type(group.matcher) == "string"
							and has(group.matcher, "run_command")
							and type(group.hooks) == "table"
						then
							for _, h in group.hooks do
								if
									type(h) == "table"
									and type(h.command) == "string"
									and has(h.command, "pre-bash.sh")
								then
									foundPre = true
								end
							end
						end
					end
				end
				if type(spec.PostToolUse) == "table" then
					for _, group in spec.PostToolUse do
						if
							type(group) == "table"
							and type(group.matcher) == "string"
							and has(group.matcher, "write_to_file")
							and has(group.matcher, "replace_file_content")
							and type(group.hooks) == "table"
						then
							for _, h in group.hooks do
								if
									type(h) == "table"
									and type(h.command) == "string"
									and has(h.command, "post-edit.sh")
								then
									foundPost = true
								end
							end
						end
					end
				end
				if type(spec.Stop) == "table" then
					for _, h in spec.Stop do
						if type(h) == "table" then
							if h.matcher ~= nil or h.hooks ~= nil then
								table.insert(
									problems,
									".agents/hooks.json: Stop must be a flat handler list, not matcher/hooks"
								)
							elseif type(h.command) == "string" and has(h.command, "session-end.sh") then
								foundStop = true
							end
						end
					end
				end
			end
			if not foundPre then
				table.insert(problems, ".agents/hooks.json: missing PreToolUse hook for pre-bash.sh")
			end
			if not foundPost then
				table.insert(problems, ".agents/hooks.json: missing PostToolUse hook for post-edit.sh")
			end
			if not foundStop then
				table.insert(problems, ".agents/hooks.json: missing Stop hook for session-end.sh")
			end
		end
	end
	return problems
end

local function rokitToolsFromToml(rokitToml: string?): ({ string }?, string?)
	if rokitToml == nil then
		return nil, "rokit.toml: missing"
	end
	local ok, decoded = pcall(function(): any
		return serde.decode("toml", rokitToml :: string)
	end)
	if not ok or type(decoded) ~= "table" or type((decoded :: any).tools) ~= "table" then
		return nil, "rokit.toml: missing or invalid [tools] table"
	end
	local names: { string } = {}
	for k in (decoded :: any).tools do
		if type(k) == "string" then
			table.insert(names, k)
		end
	end
	table.sort(names)
	if #names == 0 then
		return nil, "rokit.toml: [tools] is empty"
	end
	return names, nil
end

-- Purely evaluates all 8 host/repository diagnostic checks from collected inputs.
function doctor.evaluate(input: Input): Report
	local checks: { CheckResult } = {}
	local function add(name: string, status: Status, detail: string)
		table.insert(checks, { name = name, status = status, detail = detail })
	end

	-- 1. prereq:git
	if input.bins.git then
		add("prereq:git", "ok", input.bins.git :: string)
	else
		add("prereq:git", "fail", "git not found on PATH")
	end

	-- 2. prereq:gh
	if input.bins.gh then
		add("prereq:gh", "ok", input.bins.gh :: string)
	else
		add("prereq:gh", "fail", "gh not found on PATH (presence check only)")
	end

	-- 3. rokit:tools
	local rokitNames, rokitErr = rokitToolsFromToml(input.rokitToml)
	if rokitErr then
		add("rokit:tools", "fail", rokitErr)
	else
		local missing: { string } = {}
		if not input.bins.rokit then
			table.insert(missing, "rokit")
		end
		for _, tool in rokitNames :: { string } do
			if not input.bins[tool] then
				table.insert(missing, tool)
			end
		end
		if #missing > 0 then
			add("rokit:tools", "fail", `missing on PATH: {table.concat(missing, ", ")}`)
		else
			add("rokit:tools", "ok", `rokit + {#(rokitNames :: { string })} rokit.toml tools present`)
		end
	end

	-- 4. optional:go
	if not input.bins.go then
		add("optional:go", "warn", "go not found on PATH (optional; live layer unavailable)")
	elseif not input.goVersion then
		add("optional:go", "warn", "go version unreadable (optional; Go 1.24+ needed for live layer)")
	else
		local maj, min = doctor.parseGoMinor(input.goVersion :: string)
		if maj == nil or min == nil then
			add("optional:go", "warn", `unrecognized go version {input.goVersion}`)
		elseif (maj :: number) > 1 or ((maj :: number) == 1 and (min :: number) >= doctor.GO_MIN_MINOR) then
			add("optional:go", "ok", input.goVersion :: string)
		else
			add("optional:go", "warn", `{input.goVersion} < 1.24 (optional; live layer needs Go 1.24+)`)
		end
	end

	-- 5. parity:skills
	if input.projectsTomlErr then
		add("parity:skills", "fail", input.projectsTomlErr :: string)
	elseif #input.skillsProblems > 0 then
		add("parity:skills", "fail", table.concat(input.skillsProblems, "; "))
	else
		add("parity:skills", "ok", `{input.skillCount} skills, .claude/skills/* + .agents/skills.json ok`)
	end

	-- 6. parity:hooks
	local hookProblems =
		doctor.checkHooksParity(input.claudeSettings, input.agentsHooks, input.hookScriptsPresent)
	if #hookProblems > 0 then
		add("parity:hooks", "fail", table.concat(hookProblems, "; "))
	else
		add("parity:hooks", "ok", ".claude/settings.json + .agents/hooks.json + hook scripts ok")
	end

	-- 7. parity:verifier
	local verifierProblems = doctor.checkVerifier(input.verifierDoc)
	if #verifierProblems > 0 then
		add("parity:verifier", "fail", table.concat(verifierProblems, "; "))
	else
		add("parity:verifier", "ok", ".agents/agents/verifier.md read-only sandboxed ok")
	end

	-- 8. models:aliases
	if input.modelsErr then
		add("models:aliases", "fail", input.modelsErr :: string)
	elseif input.modelsLayers == nil then
		add("models:aliases", "fail", "no .models.toml loaded")
	else
		local layers = input.modelsLayers :: { models.Layer }
		local okCfg, cfgErr = pcall(models.config, layers)
		if not okCfg then
			add("models:aliases", "fail", tostring(cfgErr))
		else
			local uncovered: { string } = {}
			local coveredCount = 0
			for _, act in models.ACTIVITIES do
				local levels: { { label: string, level: rounds.Level } } = if ONE_SETTING_ACTIVITIES[act]
					then { { label = `{act}/all`, level = "normal" } }
					else {
						{ label = `{act}/easy`, level = "easy" },
						{ label = `{act}/normal`, level = "normal" },
						{ label = `{act}/risky`, level = "risky" },
					}
				for _, item in levels do
					local okDel, clisOrErr = pcall(models.deliverers, layers, act, item.level)
					if not okDel then
						table.insert(uncovered, `{item.label} ({tostring(clisOrErr)})`)
						continue
					end
					local clis = clisOrErr :: { string }
					local hasBin = false
					for _, cli in clis do
						if input.bins[cli] then
							hasBin = true
							break
						end
					end
					if hasBin then
						coveredCount += 1
					else
						local need = if #clis > 0 then table.concat(clis, ", ") else "none configured"
						table.insert(uncovered, `{item.label} (missing CLI: {need})`)
					end
				end
			end
			if #uncovered > 0 then
				add("models:aliases", "fail", `uncovered tiers: {table.concat(uncovered, "; ")}`)
			else
				add("models:aliases", "ok", `all {coveredCount} activity/level tiers have a local CLI`)
			end
		end
	end

	local failures, warnings = 0, 0
	for _, c in checks do
		if c.status == "fail" then
			failures += 1
		elseif c.status == "warn" then
			warnings += 1
		end
	end
	return {
		ok = failures == 0,
		checks = checks,
		failures = failures,
		warnings = warnings,
	}
end

local TAG: { [Status]: string } = {
	ok = "OK  ",
	warn = "WARN",
	fail = "FAIL",
}

-- Formats a diagnostic Report into aligned status lines and a summary line. Pure.
function doctor.format(report: Report): string
	local lines: { string } = {}
	for _, c in report.checks do
		table.insert(lines, `{TAG[c.status]} {c.name}: {c.detail}`)
	end
	if report.ok then
		table.insert(lines, `doctor: ok ({#report.checks} checks, {report.warnings} warnings)`)
	else
		table.insert(lines, `doctor: failed ({report.failures} failed, {report.warnings} warnings)`)
	end
	return table.concat(lines, "\n") .. "\n"
end

local function readOptional(path: string): string?
	return if fs.isFile(path) then fs.readFile(path) else nil
end

-- Edge collector: reads config files and runs O(1) batched read-only PATH/executable probes without network or live CLIs.
function doctor.collect(root: string): Input
	local rokitToml = readOptional(`{root}/rokit.toml`)
	local binNames: { string } = { "git", "gh", "rokit", "go" }
	local seenBins: { [string]: boolean } = { git = true, gh = true, rokit = true, go = true }
	local function addBin(name: string)
		if not seenBins[name] and string.match(name, "^[%w%-_]+$") then
			seenBins[name] = true
			table.insert(binNames, name)
		end
	end
	for _, cli in models.CLIS do
		addBin(cli)
	end
	local rokitTools = rokitToolsFromToml(rokitToml)
	if rokitTools then
		for _, tool in rokitTools do
			addBin(tool)
		end
	end

	local bins: { [string]: string? } = {}
	local hookScriptsPresent: { [string]: boolean } = {}
	local scriptArgv: { string } = {
		"-c",
		[[mode=bin
for item in "$@"; do
  if [ "$item" = "--" ]; then mode=script; continue; fi
  if [ "$mode" = bin ]; then
    p=$(command -v "$item" 2>/dev/null || true)
    printf 'B\t%s\t%s\n' "$item" "$p"
  else
    if [ -x "$item" ]; then printf 'S\t%s\t1\n' "$item"; else printf 'S\t%s\t0\n' "$item"; fi
  fi
done]],
		"_",
	}
	for _, name in binNames do
		table.insert(scriptArgv, name)
	end
	table.insert(scriptArgv, "--")
	local scriptIdxByFull: { [string]: string } = {}
	for _, rel in doctor.REQUIRED_HOOK_SCRIPTS do
		local full = `{root}/{rel}`
		scriptIdxByFull[full] = rel
		table.insert(scriptArgv, full)
	end
	local probe = process.exec("sh", scriptArgv)
	if probe.ok then
		for line in string.gmatch(probe.stdout, "[^\n]+") do
			local kind, key, val = string.match(line, "^([BS])\t([^\t]+)\t(.*)$")
			if kind == "B" and key then
				bins[key] = if val ~= "" then val else nil
			elseif kind == "S" and key then
				local rel = scriptIdxByFull[key]
				if rel then
					hookScriptsPresent[rel] = val == "1"
				end
			end
		end
	end

	local goVersion: string? = nil
	if bins.go then
		local gr = process.exec(
			bins.go :: string,
			{ "env", "GOVERSION" },
			{ env = { GOTOOLCHAIN = "local" } }
		)
		if gr.ok then
			local v = trim(gr.stdout)
			if v ~= "" then
				goVersion = v
			end
		end
	end

	local projectsTomlErr: string? = nil
	local skillsProblems: { string } = {}
	local skillCount = 0
	local okLoad, foundOrErr, present = pcall(skills.load, root)
	if not okLoad then
		projectsTomlErr = tostring(foundOrErr)
	else
		local found = foundOrErr :: { skills.Found }
		local list, planProblems = skills.plan(found)
		skillCount = #list
		for _, p in planProblems do
			table.insert(skillsProblems, p)
		end
		local parents = skills.linkedParents(root)
		for _, p in parents do
			table.insert(skillsProblems, p)
		end
		if #parents == 0 then
			for _, p in skills.diff(list, present :: skills.Present) do
				table.insert(skillsProblems, p)
			end
		end
		for _, p in skills.trackedNonLinks(root) do
			table.insert(skillsProblems, p)
		end
		local folders: { skills.Folder } = {}
		for _, f in found do
			table.insert(folders, f.folder)
		end
		local manifestText, manifestErr = skills.readAgentsManifest(root)
		if manifestErr then
			table.insert(skillsProblems, manifestErr)
		else
			for _, p in skills.diffAgentsManifest(folders, manifestText) do
				table.insert(skillsProblems, p)
			end
		end
	end

	local modelsLayers: { models.Layer }? = nil
	local modelsErr: string? = nil
	local okModels, layersOrErr = pcall(models.walk, root, ".")
	if okModels then
		modelsLayers = layersOrErr :: { models.Layer }
	else
		modelsErr = tostring(layersOrErr)
	end

	return {
		bins = bins,
		goVersion = goVersion,
		rokitToml = rokitToml,
		projectsTomlErr = projectsTomlErr,
		skillsProblems = skillsProblems,
		skillCount = skillCount,
		claudeSettings = readOptional(`{root}/.claude/settings.json`),
		agentsHooks = readOptional(`{root}/.agents/hooks.json`),
		hookScriptsPresent = hookScriptsPresent,
		verifierDoc = readOptional(`{root}/.agents/agents/verifier.md`),
		modelsLayers = modelsLayers,
		modelsErr = modelsErr,
	}
end

return doctor
