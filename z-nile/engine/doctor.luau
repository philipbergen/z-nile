--!strict
-- Fast, offline, read-only diagnostics for a host and repository (`./zn doctor [--parity]`, f0475).
-- Pure checks take texts and collected facts (`parseGoMinor`, `checkVerifier`, `checkHooksParity`, `evaluateParity`,
-- `evaluate`, `format`); thin edge collectors (`collectParity`, `collect`, `run`) probe binaries, files, symlinks,
-- and executable hook scripts without mutating anything or executing network/AI CLI binaries.
local fs = require("@lune/fs")
local modelpreflight = require("./modelpreflight")
local models = require("./models")
local process = require("@lune/process")
local rounds = require("./rounds")
local serde = require("@lune/serde")
local skills = require("./skills")
local stdio = require("@lune/stdio")

local doctor = {}

export type Status = "ok" | "warn" | "fail"
export type CheckResult = { name: string, status: Status, detail: string }
export type Report = { ok: boolean, checks: { CheckResult }, failures: number, warnings: number }
export type ParityInput = {
	projectsTomlErr: string?,
	skillsProblems: { string },
	skillCount: number,
	claudeSettings: string?,
	agentsHooks: string?,
	hookScriptsPresent: { [string]: boolean },
	hookLinkProblems: { string }?,
	verifierDoc: string?,
	verifierLinkProblems: { string }?,
}
export type Input = ParityInput & {
	bins: { [string]: any },
	goVersion: string?,
	rokitToml: string?,
	modelsLayers: { models.Layer }?,
	modelsErr: string?,
}

doctor.GO_MIN_MINOR = 24
doctor.ALLOWED_VERIFIER_TOOLS = {
	read_file = true,
	view_file = true,
	list_dir = true,
	find_by_name = true,
	grep_search = true,
	run_command = true,
} :: { [string]: boolean }
doctor.ALLOWED_VERIFIER_KEYS = {
	name = true,
	description = true,
	subagent = true,
	mainAgent = true,
	model = true,
	commandExecutionPolicy = true,
	tools = true,
} :: { [string]: boolean }
doctor.REQUIRED_HOOK_SCRIPTS = {
	"scripts/hooks/pre-bash.sh",
	"scripts/hooks/post-edit.sh",
	"scripts/hooks/session-end.sh",
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

-- Parses `go<major>.<minor>...` into `(major, minor)`, or `(nil, nil)`. Pure.
function doctor.parseGoMinor(version: string): (number?, number?)
	local maj, min = string.match(version, "go(%d+)%.(%d+)")
	if maj and min then
		return tonumber(maj), tonumber(min)
	end
	return nil, nil
end

-- Strict fail-closed validator for `.agents/agents/verifier.md` YAML frontmatter. Pure.
function doctor.checkVerifier(text: string?): { string }
	local path = ".agents/agents/verifier.md"
	if text == nil then
		return { `{path}: missing` }
	end
	local norm = (string.gsub(text, "\r\n", "\n"))
	local front = string.match(norm, "^%-%-%-\n(.-)\n%-%-%-\n")
		or string.match(norm, "^%-%-%-\n(.-)\n%-%-%-$")
	if front == nil then
		return { `{path}: missing YAML frontmatter` }
	end
	local problems: { string } = {}
	local fields: { [string]: string } = {}
	local seenKeys: { [string]: boolean } = {}
	local tools: { string } = {}
	local inTools = false
	local toolsInlineBad = false
	for line in string.gmatch(front .. "\n", "([^\n]*)\n") do
		local stripped = trim(line)
		if stripped == "" or string.sub(stripped, 1, 1) == "#" then
			continue
		end
		if string.match(line, "^[ \t]+") then
			if inTools then
				local item = string.match(line, "^[ \t]+%-%s+(.-)%s*$")
				if item ~= nil and item ~= "" then
					table.insert(tools, item)
				else
					table.insert(problems, `{path}: invalid tools list entry: {stripped}`)
				end
			else
				table.insert(problems, `{path}: unexpected indented frontmatter line: {stripped}`)
			end
		else
			inTools = false
			local k, v = string.match(line, "^([A-Za-z0-9_%-]+):%s*(.-)%s*$")
			if k == nil then
				table.insert(problems, `{path}: unreadable frontmatter line: {stripped}`)
				continue
			end
			if seenKeys[k] then
				table.insert(problems, `{path}: duplicate frontmatter key {k}`)
			end
			seenKeys[k] = true
			if not doctor.ALLOWED_VERIFIER_KEYS[k] then
				table.insert(problems, `{path}: unexpected frontmatter key {k}`)
				continue
			end
			if k == "tools" then
				if (v :: string) ~= "" then
					toolsInlineBad = true
					table.insert(
						problems,
						`{path}: tools: must be a YAML block list (one "  - <tool>" entry per line)`
					)
				else
					inTools = true
				end
			else
				fields[k] = v :: string
			end
		end
	end
	if fields.name ~= "verifier" then
		table.insert(problems, `{path}: name must be verifier`)
	end
	if fields.description == nil or fields.description == "" then
		table.insert(problems, `{path}: description is required`)
	end
	if fields.subagent ~= "true" then
		table.insert(problems, `{path}: subagent must be true`)
	end
	if fields.mainAgent ~= "false" then
		table.insert(problems, `{path}: mainAgent must be false`)
	end
	if fields.commandExecutionPolicy ~= "sandbox" then
		table.insert(problems, `{path}: commandExecutionPolicy must be sandbox`)
	end
	if not seenKeys.tools then
		table.insert(problems, `{path}: tools: is required (YAML block list)`)
	elseif not toolsInlineBad then
		local seenTools: { [string]: boolean } = {}
		local hasRun = false
		local hasInspect = false
		for _, tool in tools do
			if not doctor.ALLOWED_VERIFIER_TOOLS[tool] then
				table.insert(problems, `{path}: forbidden or unknown tool {tool}`)
			else
				if seenTools[tool] then
					table.insert(problems, `{path}: duplicate tool {tool}`)
				end
				seenTools[tool] = true
				if tool == "run_command" then
					hasRun = true
				else
					hasInspect = true
				end
			end
		end
		if not hasRun then
			table.insert(problems, `{path}: tools must include run_command`)
		end
		if not hasInspect then
			table.insert(problems, `{path}: tools must include at least one read-only inspection tool`)
		end
	end
	return problems
end

local function normClaudeCmd(cmd: string): string
	local s = trim(cmd)
	if string.sub(s, 1, 1) == '"' and string.sub(s, -1) == '"' and #s >= 2 then
		s = string.sub(s, 2, -2)
	end
	return (string.gsub(s, '^"%$CLAUDE_PROJECT_DIR"', "$CLAUDE_PROJECT_DIR"))
end

local function matcherTokens(matcher: any): { [string]: boolean }
	local out: { [string]: boolean } = {}
	if type(matcher) ~= "string" then
		return out
	end
	for part in string.gmatch(matcher, "[^|]+") do
		local tok = trim(part)
		if tok ~= "" then
			out[tok] = true
		end
	end
	return out
end

local function hasAllTokens(tokens: { [string]: boolean }, required: { string }): boolean
	for _, req in required do
		if not tokens[req] then
			return false
		end
	end
	return true
end

local function claudeGroupHasCommand(groups: any, requiredMatcher: { string }?, expectedCmd: string): boolean
	if type(groups) ~= "table" then
		return false
	end
	for _, group in groups :: { any } do
		if type(group) ~= "table" then
			continue
		end
		if requiredMatcher ~= nil and not hasAllTokens(matcherTokens(group.matcher), requiredMatcher) then
			continue
		end
		if type(group.hooks) == "table" then
			for _, h in group.hooks :: { any } do
				if
					type(h) == "table"
					and type(h.command) == "string"
					and normClaudeCmd(h.command) == expectedCmd
				then
					return true
				end
			end
		end
	end
	return false
end

-- Strict parity validation of `.claude/settings.json`, `.agents/hooks.json`, and hook script executability. Pure.
function doctor.checkHooksParity(
	claudeSettings: string?,
	agentsHooks: string?,
	scriptsPresent: { [string]: boolean }
): { string }
	local problems: { string } = {}
	for _, script in doctor.REQUIRED_HOOK_SCRIPTS do
		if not scriptsPresent[script] then
			table.insert(problems, `{script}: missing or not executable`)
		end
	end

	if claudeSettings == nil then
		table.insert(problems, ".claude/settings.json: missing")
	else
		local ok, decoded = pcall(function(): any
			return serde.decode("json", claudeSettings)
		end)
		if not ok or type(decoded) ~= "table" or type((decoded :: { [string]: any }).hooks) ~= "table" then
			table.insert(problems, ".claude/settings.json: invalid JSON or missing hooks")
		else
			local hooks = (decoded :: { [string]: any }).hooks :: { [string]: any }
			if
				not claudeGroupHasCommand(
					hooks.PreToolUse,
					{ "Bash", "Monitor" },
					"$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"
				)
			then
				table.insert(
					problems,
					".claude/settings.json: missing PreToolUse hook for Bash|Monitor -> $CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"
				)
			end
			if
				not claudeGroupHasCommand(
					hooks.PostToolUse,
					{ "Edit", "Write", "MultiEdit" },
					"$CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh"
				)
			then
				table.insert(
					problems,
					".claude/settings.json: missing PostToolUse hook for Edit|Write|MultiEdit -> $CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh"
				)
			end
			if
				not claudeGroupHasCommand(
					hooks.SessionEnd,
					nil,
					"$CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh"
				)
			then
				table.insert(
					problems,
					".claude/settings.json: missing SessionEnd hook -> $CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh"
				)
			end
		end
	end

	if agentsHooks == nil then
		table.insert(problems, ".agents/hooks.json: missing")
	else
		local ok, decoded = pcall(function(): any
			return serde.decode("json", agentsHooks)
		end)
		if not ok or type(decoded) ~= "table" or (decoded :: { [any]: any })[1] ~= nil then
			table.insert(problems, ".agents/hooks.json: invalid JSON")
		else
			local foundPre, foundPost, foundPreInv, foundStop = false, false, false, false
			local names: { string } = {}
			for k in decoded :: { [string]: any } do
				table.insert(names, tostring(k))
			end
			table.sort(names)
			for _, name in names do
				local spec = (decoded :: { [string]: any })[name]
				if type(spec) ~= "table" or spec.enabled == false then
					continue
				end
				if type(spec.PreToolUse) == "table" then
					for _, group in spec.PreToolUse :: { any } do
						if
							type(group) == "table"
							and hasAllTokens(matcherTokens(group.matcher), { "run_command" })
							and type(group.hooks) == "table"
						then
							for _, h in group.hooks :: { any } do
								if
									type(h) == "table"
									and type(h.command) == "string"
									and trim(h.command) == "../scripts/hooks/pre-bash.sh"
								then
									foundPre = true
								end
							end
						end
					end
				end
				if type(spec.PostToolUse) == "table" then
					for _, group in spec.PostToolUse :: { any } do
						if
							type(group) == "table"
							and hasAllTokens(matcherTokens(group.matcher), {
								"write_to_file",
								"replace_file_content",
								"multi_replace_file_content",
								"edit_file",
								"write_file",
							})
							and type(group.hooks) == "table"
						then
							for _, h in group.hooks :: { any } do
								if
									type(h) == "table"
									and type(h.command) == "string"
									and trim(h.command) == "../scripts/hooks/post-edit.sh"
								then
									foundPost = true
								end
							end
						end
					end
				end
				if type(spec.PreInvocation) == "table" then
					for _, h in spec.PreInvocation :: { any } do
						if type(h) == "table" then
							if h.matcher ~= nil or h.hooks ~= nil then
								table.insert(
									problems,
									`.agents/hooks.json: {name}.PreInvocation must be a flat handler array (no matcher/hooks wrapper)`
								)
							elseif
								type(h.command) == "string"
								and trim(h.command) == "../scripts/hooks/post-edit.sh"
							then
								foundPreInv = true
							end
						end
					end
				end
				if type(spec.Stop) == "table" then
					for _, h in spec.Stop :: { any } do
						if type(h) == "table" then
							if h.matcher ~= nil or h.hooks ~= nil then
								table.insert(
									problems,
									`.agents/hooks.json: {name}.Stop must be a flat handler array (no matcher/hooks wrapper)`
								)
							elseif
								type(h.command) == "string"
								and trim(h.command) == "../scripts/hooks/session-end.sh"
							then
								foundStop = true
							end
						end
					end
				end
			end
			if not foundPre then
				table.insert(
					problems,
					".agents/hooks.json: missing PreToolUse hook for run_command -> ../scripts/hooks/pre-bash.sh"
				)
			end
			if not foundPost then
				table.insert(
					problems,
					".agents/hooks.json: missing PostToolUse hook for edit/write tools -> ../scripts/hooks/post-edit.sh"
				)
			end
			if not foundPreInv then
				table.insert(
					problems,
					".agents/hooks.json: missing flat PreInvocation hook -> ../scripts/hooks/post-edit.sh"
				)
			end
			if not foundStop then
				table.insert(
					problems,
					".agents/hooks.json: missing flat Stop hook -> ../scripts/hooks/session-end.sh"
				)
			end
		end
	end
	return problems
end

local function makeReport(checks: { CheckResult }): Report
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

local function parityChecksOf(input: ParityInput): { CheckResult }
	local checks: { CheckResult } = {}

	-- parity:skills
	if input.projectsTomlErr ~= nil then
		table.insert(checks, { name = "parity:skills", status = "fail", detail = input.projectsTomlErr })
	elseif #input.skillsProblems > 0 then
		table.insert(
			checks,
			{ name = "parity:skills", status = "fail", detail = table.concat(input.skillsProblems, "; ") }
		)
	else
		table.insert(checks, {
			name = "parity:skills",
			status = "ok",
			detail = `{input.skillCount} skills, .claude/skills/* and .agents/skills.json ok`,
		})
	end

	-- parity:hooks
	local hookLinks: { string } = input.hookLinkProblems or {}
	if #hookLinks > 0 then
		table.insert(
			checks,
			{ name = "parity:hooks", status = "fail", detail = table.concat(hookLinks, "; ") }
		)
	else
		local hookProbs =
			doctor.checkHooksParity(input.claudeSettings, input.agentsHooks, input.hookScriptsPresent)
		if #hookProbs > 0 then
			table.insert(
				checks,
				{ name = "parity:hooks", status = "fail", detail = table.concat(hookProbs, "; ") }
			)
		else
			table.insert(checks, {
				name = "parity:hooks",
				status = "ok",
				detail = ".claude/settings.json, .agents/hooks.json, and hook scripts in parity",
			})
		end
	end

	-- parity:verifier
	local verLinks: { string } = input.verifierLinkProblems or {}
	if #verLinks > 0 then
		table.insert(
			checks,
			{ name = "parity:verifier", status = "fail", detail = table.concat(verLinks, "; ") }
		)
	else
		local verProbs = doctor.checkVerifier(input.verifierDoc)
		if #verProbs > 0 then
			table.insert(
				checks,
				{ name = "parity:verifier", status = "fail", detail = table.concat(verProbs, "; ") }
			)
		else
			table.insert(checks, {
				name = "parity:verifier",
				status = "ok",
				detail = ".agents/agents/verifier.md read-only and sandboxed",
			})
		end
	end

	return checks
end

-- Evaluates only the 3 repository parity checks (`parity:skills`, `parity:hooks`, `parity:verifier`). Pure.
function doctor.evaluateParity(input: ParityInput): Report
	return makeReport(parityChecksOf(input))
end

local function binPath(bins: { [string]: any }, name: string): string?
	local v = bins[name]
	if type(v) == "string" and v ~= "" then
		return v
	end
	return nil
end

-- Evaluates all 8 host and repository checks without throwing on missing or malformed config inputs. Pure.
function doctor.evaluate(input: Input): Report
	local checks: { CheckResult } = {}

	-- 1. prereq:git
	local gitBin = binPath(input.bins, "git")
	if gitBin ~= nil then
		table.insert(checks, { name = "prereq:git", status = "ok", detail = gitBin })
	else
		table.insert(checks, { name = "prereq:git", status = "fail", detail = "git not found on PATH" })
	end

	-- 2. prereq:gh
	local ghBin = binPath(input.bins, "gh")
	if ghBin ~= nil then
		table.insert(checks, { name = "prereq:gh", status = "ok", detail = ghBin })
	else
		table.insert(checks, { name = "prereq:gh", status = "fail", detail = "gh not found on PATH" })
	end

	-- 3. rokit:tools
	if input.rokitToml == nil then
		table.insert(checks, { name = "rokit:tools", status = "fail", detail = "rokit.toml: missing" })
	else
		local okToml, decoded = pcall(function(): any
			return serde.decode("toml", input.rokitToml :: string)
		end)
		if
			not okToml
			or type(decoded) ~= "table"
			or type((decoded :: { [string]: any }).tools) ~= "table"
		then
			table.insert(checks, {
				name = "rokit:tools",
				status = "fail",
				detail = "rokit.toml: invalid TOML or missing [tools]",
			})
		else
			local toolsTbl = (decoded :: { [string]: any }).tools :: { [string]: any }
			local names: { string } = {}
			for k in toolsTbl do
				table.insert(names, tostring(k))
			end
			table.sort(names)
			local missing: { string } = {}
			if binPath(input.bins, "rokit") == nil then
				table.insert(missing, "rokit")
			end
			for _, name in names do
				if binPath(input.bins, name) == nil then
					table.insert(missing, name)
				end
			end
			if #missing > 0 then
				table.insert(checks, {
					name = "rokit:tools",
					status = "fail",
					detail = `missing on PATH: {table.concat(missing, ", ")}`,
				})
			else
				table.insert(checks, {
					name = "rokit:tools",
					status = "ok",
					detail = `rokit and {#names} pinned tools on PATH`,
				})
			end
		end
	end

	-- 4. optional:go (warn-only)
	local goBin = binPath(input.bins, "go")
	if goBin == nil then
		table.insert(checks, {
			name = "optional:go",
			status = "warn",
			detail = `go not found (optional; install Go 1.{doctor.GO_MIN_MINOR}+ for live layer)`,
		})
	else
		local ver = input.goVersion or ""
		local maj, min = doctor.parseGoMinor(ver)
		if maj == nil or min == nil then
			table.insert(checks, {
				name = "optional:go",
				status = "warn",
				detail = `could not read Go version (optional; need Go 1.{doctor.GO_MIN_MINOR}+)`,
			})
		elseif (maj :: number) < 1 or ((maj :: number) == 1 and (min :: number) < doctor.GO_MIN_MINOR) then
			table.insert(checks, {
				name = "optional:go",
				status = "warn",
				detail = `{ver} is older than Go 1.{doctor.GO_MIN_MINOR} (optional; upgrade for live layer)`,
			})
		else
			table.insert(checks, { name = "optional:go", status = "ok", detail = `{ver} ({goBin})` })
		end
	end

	-- 5, 6, 7. parity checks
	for _, c in parityChecksOf(input) do
		table.insert(checks, c)
	end

	-- 8. models:aliases
	if input.modelsErr ~= nil then
		table.insert(checks, { name = "models:aliases", status = "fail", detail = input.modelsErr })
	elseif input.modelsLayers == nil or #(input.modelsLayers :: { models.Layer }) == 0 then
		table.insert(
			checks,
			{ name = "models:aliases", status = "fail", detail = "no .models.toml layer found" }
		)
	else
		local layers = input.modelsLayers :: { models.Layer }
		local okCfg, cfgErr = pcall(models.config, layers)
		if not okCfg then
			table.insert(checks, { name = "models:aliases", status = "fail", detail = tostring(cfgErr) })
		else
			local uncovered: { string } = {}
			local deliverErr: string? = nil
			local total = 0
			for _, act in models.ACTIVITIES do
				for _, lvl in models.levelsOf(act) do
					total += 1
					local deliverLevel: rounds.Level? = if lvl == "all" then nil else lvl :: rounds.Level
					local okDel, res = pcall(models.deliverers, layers, act, deliverLevel)
					if not okDel then
						deliverErr = tostring(res)
						break
					end
					local clis = res :: { string }
					local covered = false
					for _, cli in clis do
						if binPath(input.bins, cli) ~= nil then
							covered = true
							break
						end
					end
					if not covered then
						local label = if lvl == "all" then act else `{act}/{lvl}`
						local need = if #clis > 0 then table.concat(clis, "|") else "none"
						table.insert(uncovered, `{label} (missing {need})`)
					end
				end
				if deliverErr ~= nil then
					break
				end
			end
			if deliverErr ~= nil then
				table.insert(checks, { name = "models:aliases", status = "fail", detail = deliverErr })
			elseif #uncovered > 0 then
				table.insert(checks, {
					name = "models:aliases",
					status = "fail",
					detail = `uncovered activities: {table.concat(uncovered, ", ")}`,
				})
			else
				table.insert(checks, {
					name = "models:aliases",
					status = "ok",
					detail = `all {total} activity levels covered by locally installed CLIs`,
				})
			end
		end
	end

	return makeReport(checks)
end

-- Formats a Report into human-readable lines (`OK  `, `WARN`, `FAIL` + summary). Pure.
function doctor.format(report: Report): string
	local lines: { string } = {}
	for _, c in report.checks do
		local tag = if c.status == "ok" then "OK  " elseif c.status == "warn" then "WARN" else "FAIL"
		table.insert(lines, `{tag} {c.name}: {c.detail}`)
	end
	local summary = if report.ok
		then `doctor: ok ({#report.checks} checks, {report.warnings} warnings)`
		else `doctor: failed ({report.failures} failures, {report.warnings} warnings)`
	table.insert(lines, summary)
	return table.concat(lines, "\n") .. "\n"
end

local function collectParityWithScripts(root: string, hookScriptsPresent: { [string]: boolean }): ParityInput
	local projectsTomlErr: string? = nil
	local skillsProblems: { string } = {}
	local skillCount = 0
	local okSkills, countOrErr, planProbs, parityProbs = pcall(skills.checkRoot, root)
	if not okSkills then
		projectsTomlErr = tostring(countOrErr)
	else
		skillCount = countOrErr :: number
		for _, p in planProbs :: { string } do
			table.insert(skillsProblems, p)
		end
		for _, p in parityProbs :: { string } do
			table.insert(skillsProblems, p)
		end
	end

	local linkRels = {
		".claude",
		".claude/settings.json",
		".agents",
		".agents/hooks.json",
		".agents/agents",
		".agents/agents/verifier.md",
	}
	local linkFulls: { string } = {}
	for _, rel in linkRels do
		table.insert(linkFulls, `{root}/{rel}`)
	end
	local linked = skills.readlinkMany(linkFulls)
	local isLinked: { [string]: string | false } = {}
	for i, rel in linkRels do
		isLinked[rel] = linked[linkFulls[i]]
	end

	local hookLinkProblems: { string } = {}
	for _, rel in { ".claude", ".claude/settings.json", ".agents", ".agents/hooks.json" } do
		local tgt = isLinked[rel]
		if tgt then
			table.insert(hookLinkProblems, `{rel}: a link (to {tgt}), not a regular repository path`)
		end
	end
	local verifierLinkProblems: { string } = {}
	for _, rel in { ".agents", ".agents/agents", ".agents/agents/verifier.md" } do
		local tgt = isLinked[rel]
		if tgt then
			table.insert(verifierLinkProblems, `{rel}: a link (to {tgt}), not a regular repository path`)
		end
	end

	local claudeSettings: string? = nil
	if not isLinked[".claude"] and not isLinked[".claude/settings.json"] then
		local p = `{root}/.claude/settings.json`
		if fs.isFile(p) then
			claudeSettings = fs.readFile(p)
		end
	end
	local agentsHooks: string? = nil
	if not isLinked[".agents"] and not isLinked[".agents/hooks.json"] then
		local p = `{root}/.agents/hooks.json`
		if fs.isFile(p) then
			agentsHooks = fs.readFile(p)
		end
	end
	local verifierDoc: string? = nil
	if
		not isLinked[".agents"]
		and not isLinked[".agents/agents"]
		and not isLinked[".agents/agents/verifier.md"]
	then
		local p = `{root}/.agents/agents/verifier.md`
		if fs.isFile(p) then
			verifierDoc = fs.readFile(p)
		end
	end

	return {
		projectsTomlErr = projectsTomlErr,
		skillsProblems = skillsProblems,
		skillCount = skillCount,
		claudeSettings = claudeSettings,
		agentsHooks = agentsHooks,
		hookScriptsPresent = hookScriptsPresent,
		hookLinkProblems = hookLinkProblems,
		verifierDoc = verifierDoc,
		verifierLinkProblems = verifierLinkProblems,
	}
end

-- Thin read-only collector for `--parity` (no `command -v` or `go env` calls).
function doctor.collectParity(root: string): ParityInput
	local args: { string } = {
		"-c",
		'for s in "$@"; do if [ -x "$s" ]; then printf "1\\n"; else printf "0\\n"; fi; done',
		"_",
	}
	for _, rel in doctor.REQUIRED_HOOK_SCRIPTS do
		table.insert(args, `{root}/{rel}`)
	end
	local r = process.exec("sh", args)
	local lines = string.split(r.stdout, "\n")
	local hookScriptsPresent: { [string]: boolean } = {}
	for i, rel in doctor.REQUIRED_HOOK_SCRIPTS do
		hookScriptsPresent[rel] = lines[i] == "1"
	end
	return collectParityWithScripts(root, hookScriptsPresent)
end

-- Thin read-only collector for `./zn doctor`: one batched `sh -c` for `command -v` + `test -x`, at most one
-- `GOTOOLCHAIN=local go env GOVERSION` when `go` is found, zero network calls, zero AI CLI or `gh` executions.
function doctor.collect(root: string): Input
	local rokitPath = `{root}/rokit.toml`
	local rokitToml: string? = if fs.isFile(rokitPath) then fs.readFile(rokitPath) else nil

	local binList: { string } = {}
	local binSeen: { [string]: boolean } = {}
	local function addBin(name: string)
		if not binSeen[name] then
			binSeen[name] = true
			table.insert(binList, name)
		end
	end
	for _, name in { "git", "gh", "rokit", "go" } do
		addBin(name)
	end
	if rokitToml ~= nil then
		local okToml, decoded = pcall(function(): any
			return serde.decode("toml", rokitToml :: string)
		end)
		if okToml and type(decoded) == "table" and type((decoded :: { [string]: any }).tools) == "table" then
			for k in (decoded :: { [string]: any }).tools do
				addBin(tostring(k))
			end
		end
	end
	for _, cli in models.CLIS do
		addBin(cli)
	end

	local probeArgs: { string } = {
		"-c",
		'mode=bin\nfor item in "$@"; do\n  if [ "$item" = --scripts ]; then mode=script; continue; fi\n  if [ "$mode" = bin ]; then\n    p=$(command -v "$item" 2>/dev/null) || p=""\n    printf "B\\t%s\\t%s\\n" "$item" "$p"\n  else\n    if [ -x "$item" ]; then printf "S\\t%s\\t1\\n" "$item"; else printf "S\\t%s\\t0\\n" "$item"; fi\n  fi\ndone',
		"_",
	}
	for _, name in binList do
		table.insert(probeArgs, name)
	end
	table.insert(probeArgs, "--scripts")
	for _, rel in doctor.REQUIRED_HOOK_SCRIPTS do
		table.insert(probeArgs, `{root}/{rel}`)
	end

	local bins: { [string]: any } = {}
	local hookScriptsPresent: { [string]: boolean } = {}
	local probe = process.exec("sh", probeArgs)
	for line in string.gmatch(probe.stdout, "[^\n]+") do
		local kind, key, val = string.match(line, "^([BS])\t([^\t]+)\t(.*)$")
		if kind == "B" and key ~= nil then
			if val ~= nil and val ~= "" then
				bins[key] = val
			end
		elseif kind == "S" and key ~= nil then
			for _, rel in doctor.REQUIRED_HOOK_SCRIPTS do
				if key == `{root}/{rel}` then
					hookScriptsPresent[rel] = val == "1"
				end
			end
		end
	end

	local goVersion: string? = nil
	if bins.go ~= nil then
		local gr = process.exec("go", { "env", "GOVERSION" }, { env = { GOTOOLCHAIN = "local" } })
		if gr.ok then
			local v = trim(gr.stdout)
			if v ~= "" then
				goVersion = v
			end
		end
	end

	local parity = collectParityWithScripts(root, hookScriptsPresent)
	local modelsLayers: { models.Layer }? = nil
	local modelsErr: string? = nil
	local okMod, modRes = pcall(models.walk, root, ".")
	if okMod then
		modelsLayers = modRes :: { models.Layer }
	else
		modelsErr = tostring(modRes)
	end

	return {
		projectsTomlErr = parity.projectsTomlErr,
		skillsProblems = parity.skillsProblems,
		skillCount = parity.skillCount,
		claudeSettings = parity.claudeSettings,
		agentsHooks = parity.agentsHooks,
		hookScriptsPresent = parity.hookScriptsPresent,
		hookLinkProblems = parity.hookLinkProblems,
		verifierDoc = parity.verifierDoc,
		verifierLinkProblems = parity.verifierLinkProblems,
		bins = bins,
		goVersion = goVersion,
		rokitToml = rokitToml,
		modelsLayers = modelsLayers,
		modelsErr = modelsErr,
	}
end

-- Pure evaluation for `./zn doctor --models`: validates every configured CLI's `.models.toml`
-- entries against its live catalog probe result without throwing on malformed configs.
function doctor.evaluateModels(
	layers: { models.Layer }?,
	modelsErr: string?,
	bins: { [string]: string },
	probes: { [string]: modelpreflight.ProbeResult }
): Report
	if modelsErr ~= nil then
		return makeReport({ { name = "models:live", status = "fail", detail = modelsErr } })
	end
	if layers == nil or #(layers :: { models.Layer }) == 0 then
		return makeReport({
			{ name = "models:live", status = "fail", detail = "no .models.toml layer found" },
		})
	end
	local okEntries, entriesOrErr = pcall(modelpreflight.configuredEntries, layers :: { models.Layer }, nil)
	if not okEntries then
		return makeReport({ { name = "models:live", status = "fail", detail = tostring(entriesOrErr) } })
	end
	local allEntries = entriesOrErr :: { modelpreflight.ConfiguredEntry }
	local byCli: { [string]: { modelpreflight.ConfiguredEntry } } = {}
	for _, e in allEntries do
		byCli[e.cli] = byCli[e.cli] or {}
		table.insert(byCli[e.cli], e)
	end
	local configuredClis: { string } = {}
	local anyInstalled = false
	for _, cli in models.CLIS do
		if byCli[cli] ~= nil and #byCli[cli] > 0 then
			table.insert(configuredClis, cli)
			if bins[cli] ~= nil and bins[cli] ~= "" then
				anyInstalled = true
			end
		end
	end
	if #configuredClis == 0 then
		return makeReport({
			{ name = "models:live", status = "fail", detail = "no CLI models configured in .models.toml" },
		})
	end
	if not anyInstalled then
		return makeReport({
			{ name = "models:live", status = "fail", detail = "no configured CLI installed on PATH" },
		})
	end
	local checks: { CheckResult } = {}
	for _, cli in configuredClis do
		local installed = bins[cli] ~= nil and bins[cli] ~= ""
		local res = modelpreflight.evaluateCli(cli, byCli[cli], installed, probes[cli])
		table.insert(checks, {
			name = `models:live:{cli}`,
			status = res.status,
			detail = res.detail,
		})
	end
	return makeReport(checks)
end

-- Thin read-only collector for `./zn doctor --models`: walks `.models.toml`, resolves configured
-- CLIs on PATH, and queries each installed catalog-capable CLI live with zero caching.
function doctor.collectModels(root: string, guard: ((string) -> string?)?): Report
	local layers: { models.Layer }? = nil
	local modelsErr: string? = nil
	local okMod, modRes = pcall(models.walk, root, ".")
	if okMod then
		layers = modRes :: { models.Layer }
	else
		modelsErr = tostring(modRes)
	end
	local path = process.env.PATH or "/usr/bin:/bin"
	local bins: { [string]: string } = {}
	local probes: { [string]: modelpreflight.ProbeResult } = {}
	if modelsErr == nil and layers ~= nil and #(layers :: { models.Layer }) > 0 then
		local okEntries, entriesOrErr =
			pcall(modelpreflight.configuredEntries, layers :: { models.Layer }, nil)
		if okEntries then
			local seen: { [string]: boolean } = {}
			for _, e in entriesOrErr :: { modelpreflight.ConfiguredEntry } do
				seen[e.cli] = true
			end
			for _, cli in models.CLIS do
				if seen[cli] then
					local bin = modelpreflight.resolveBin(cli, path)
					if bin ~= nil then
						bins[cli] = bin
						if modelpreflight.CATALOG_COMMANDS[cli] ~= nil then
							probes[cli] = modelpreflight.probeCli(cli, bin, path, guard)
						end
					end
				end
			end
		end
	end
	return doctor.evaluateModels(layers, modelsErr, bins, probes)
end

-- CLI entry called by `cmd.doctor` in `main.luau`.
function doctor.run(pos: { string }, opts: { [string]: { string } }, guard: ((string) -> string?)?)
	for k in opts do
		if k ~= "--parity" and k ~= "--models" then
			stdio.ewrite("usage: ./zn doctor [--parity] [--models]\n")
			process.exit(1)
		end
	end
	if #pos > 0 or (opts["--parity"] ~= nil and opts["--models"] ~= nil) then
		stdio.ewrite("usage: ./zn doctor [--parity] [--models]\n")
		process.exit(1)
	end
	local report = if opts["--parity"] ~= nil
		then doctor.evaluateParity(doctor.collectParity("."))
		elseif opts["--models"] ~= nil then doctor.collectModels(".", guard)
		else doctor.evaluate(doctor.collect("."))
	stdio.write(doctor.format(report))
	if not report.ok then
		process.exit(1)
	end
end

return doctor
