--!strict
-- f0475 AC4: pure diagnostic rules of z-nile/engine/doctor.luau covering git, gh, rokit.toml tools, optional go,
-- .claude/ and .agents/ parity, and .models.toml tier alias binary coverage.
local doctor = require("@znile/engine/doctor")
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local ROKIT = [[
[tools]
rojo = "rojo-rbx/rojo@7.7.1"
selene = "kampfkarren/selene@0.31.0"
stylua = "johnnymorganz/stylua@2.5.2"
luau-lsp = "johnnymorganz/luau-lsp@1.70.1"
lune = "lune-org/lune@0.10.5"
]]

local CLAUDE_SETTINGS = [[{
  "hooks": {
    "PreToolUse": [{"matcher": "Bash|Monitor", "hooks": [{"type": "command", "command": "\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh", "timeout": 10}]}],
    "PostToolUse": [{"matcher": "Edit|Write|MultiEdit", "hooks": [{"type": "command", "command": "\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/post-edit.sh"}]}],
    "SessionEnd": [{"hooks": [{"type": "command", "command": "\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/session-end.sh", "timeout": 20}]}]
  }
}]]

local AGENTS_HOOKS = [[{
  "guard-bash": {
    "PreToolUse": [{"matcher": "run_command", "hooks": [{"type": "command", "command": "../scripts/hooks/pre-bash.sh", "timeout": 10}]}]
  },
  "post-edit-lint": {
    "PostToolUse": [{"matcher": "write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file", "hooks": [{"type": "command", "command": "../scripts/hooks/post-edit.sh", "timeout": 30}]}]
  },
  "session-reap": {
    "Stop": [{"type": "command", "command": "../scripts/hooks/session-end.sh", "timeout": 20}]
  }
}]]

local VERIFIER = [[---
name: verifier
description: Read-only sandboxed verification subagent.
subagent: true
mainAgent: false
model: inherit
commandExecutionPolicy: sandbox
tools:
  - view_file
  - list_dir
  - find_by_name
  - grep_search
  - run_command
---

Verify without editing.
]]

local REAL_MODELS = models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml")

local function healthy(): doctor.Input
	return {
		bins = {
			git = "/usr/bin/git",
			gh = "/opt/homebrew/bin/gh",
			rokit = "/home/.rokit/bin/rokit",
			rojo = "/home/.rokit/bin/rojo",
			selene = "/home/.rokit/bin/selene",
			stylua = "/home/.rokit/bin/stylua",
			["luau-lsp"] = "/home/.rokit/bin/luau-lsp",
			lune = "/home/.rokit/bin/lune",
			go = "/opt/homebrew/bin/go",
			claude = "/usr/local/bin/claude",
			agy = "/usr/local/bin/agy",
		},
		goVersion = "go1.24.2",
		rokitToml = ROKIT,
		projectsTomlErr = nil,
		skillsProblems = {},
		skillCount = 28,
		claudeSettings = CLAUDE_SETTINGS,
		agentsHooks = AGENTS_HOOKS,
		hookScriptsPresent = {
			["scripts/hooks/pre-bash.sh"] = true,
			["scripts/hooks/post-edit.sh"] = true,
			["scripts/hooks/session-end.sh"] = true,
		},
		verifierDoc = VERIFIER,
		modelsLayers = { REAL_MODELS },
		modelsErr = nil,
	}
end

local function checkOf(report: doctor.Report, name: string): doctor.CheckResult
	for _, c in report.checks do
		if c.name == name then
			return c
		end
	end
	error(`missing check {name}`, 2)
end

return t.spec("f0475 doctor pure evaluation", function(it)
	it("evaluate reports ok, optional go warnings, and targeted failures for every check", function()
		local ok = doctor.evaluate(healthy())
		t.expect(ok.ok).toBe(true)
		t.expect(ok.failures).toBe(0)
		t.expect(ok.warnings).toBe(0)
		local formatted = doctor.format(ok)
		t.expect(has(formatted, "doctor: ok")).toBe(true)

		-- optional go absent or old warns without failing
		local noGo = healthy()
		noGo.bins.go = nil
		noGo.goVersion = nil
		local rNoGo = doctor.evaluate(noGo)
		t.expect(rNoGo.ok).toBe(true)
		t.expect(rNoGo.warnings).toBe(1)
		t.expect(checkOf(rNoGo, "optional:go").status).toBe("warn")

		local oldGo = healthy()
		oldGo.goVersion = "go1.22.5"
		local rOldGo = doctor.evaluate(oldGo)
		t.expect(rOldGo.ok).toBe(true)
		t.expect(checkOf(rOldGo, "optional:go").status).toBe("warn")

		-- missing git, gh, or rokit tool fails naming it
		local noGit = healthy()
		noGit.bins.git = nil
		local rGit = doctor.evaluate(noGit)
		t.expect(rGit.ok).toBe(false)
		t.expect(checkOf(rGit, "prereq:git").status).toBe("fail")

		local noGh = healthy()
		noGh.bins.gh = nil
		local rGh = doctor.evaluate(noGh)
		t.expect(rGh.ok).toBe(false)
		t.expect(checkOf(rGh, "prereq:gh").status).toBe("fail")

		local noStylua = healthy()
		noStylua.bins.stylua = nil
		local rRokit = doctor.evaluate(noStylua)
		t.expect(rRokit.ok).toBe(false)
		t.expect(checkOf(rRokit, "rokit:tools").status).toBe("fail")
		t.expect(has(checkOf(rRokit, "rokit:tools").detail, "stylua")).toBe(true)

		-- skills, hooks, and verifier parity failures
		local badSkills = healthy()
		badSkills.skillsProblems = { ".agents/skills.json: missing" }
		local rSkills = doctor.evaluate(badSkills)
		t.expect(rSkills.ok).toBe(false)
		t.expect(checkOf(rSkills, "parity:skills").status).toBe("fail")

		local badHooks = healthy()
		badHooks.agentsHooks = '{"guard-bash":{"PreToolUse":[]}}'
		local rHooks = doctor.evaluate(badHooks)
		t.expect(rHooks.ok).toBe(false)
		t.expect(checkOf(rHooks, "parity:hooks").status).toBe("fail")

		local badVerifier = healthy()
		badVerifier.verifierDoc =
			string.gsub(VERIFIER, "  %- run_command", "  - run_command\n  - write_to_file")
		local rVer = doctor.evaluate(badVerifier)
		t.expect(rVer.ok).toBe(false)
		t.expect(checkOf(rVer, "parity:verifier").status).toBe("fail")

		-- models: only agy installed covers every activity/level in pickman's .models.toml
		local onlyAgy = healthy()
		onlyAgy.bins.claude = nil
		local rAgy = doctor.evaluate(onlyAgy)
		t.expect(rAgy.ok).toBe(true)
		t.expect(checkOf(rAgy, "models:aliases").status).toBe("ok")

		-- models: only grok installed (light only) fails naming uncovered activities
		local onlyGrok = healthy()
		onlyGrok.bins.claude = nil
		onlyGrok.bins.agy = nil
		onlyGrok.bins.grok = "/usr/local/bin/grok"
		local rGrok = doctor.evaluate(onlyGrok)
		t.expect(rGrok.ok).toBe(false)
		t.expect(checkOf(rGrok, "models:aliases").status).toBe("fail")
		t.expect(has(checkOf(rGrok, "models:aliases").detail, "design/normal")).toBe(true)
	end)
end)
