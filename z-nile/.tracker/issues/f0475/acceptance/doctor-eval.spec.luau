--!strict
-- f0475 AC4: pure diagnostic rules of z-nile/engine/doctor.luau covering git, gh, rokit.toml tools, optional go,
-- strict .claude/ and .agents/ parity (exact commands, exact tool matchers, flat PreInvocation and Stop),
-- .models.toml tier alias binary coverage via models.levelsOf (including ONE_SETTING activities), and
-- structured FAIL reporting on missing or invalid configs.
local doctor = require("@znile/engine/doctor")
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function joined(list: { string }): string
	return table.concat(list, "\n")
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
    "PostToolUse": [{"matcher": "write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file", "hooks": [{"type": "command", "command": "../scripts/hooks/post-edit.sh", "timeout": 30}]}],
    "PreInvocation": [{"type": "command", "command": "../scripts/hooks/post-edit.sh", "timeout": 10}]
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
  - read_file
  - view_file
  - list_dir
  - find_by_name
  - grep_search
  - run_command
---

Verify without editing.
]]

local ALL_SCRIPTS = {
	["scripts/hooks/pre-bash.sh"] = true,
	["scripts/hooks/post-edit.sh"] = true,
	["scripts/hooks/session-end.sh"] = true,
}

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
		hookScriptsPresent = ALL_SCRIPTS,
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
	it("checkHooksParity strictly validates commands, tool matchers, and flat event shapes", function()
		t.expect(doctor.checkHooksParity(CLAUDE_SETTINGS, AGENTS_HOOKS, ALL_SCRIPTS)).toEqual({})

		local badClaude = [[{
  "hooks": {
    "PreToolUse": [{"matcher": "NeverMatches", "hooks": [{"type": "command", "command": "true # pre-bash.sh"}]}],
    "PostToolUse": [{"matcher": "Edit|Write|MultiEdit", "hooks": [{"type": "command", "command": "post-edit.sh.bak"}]}],
    "SessionEnd": [{"hooks": [{"type": "command", "command": "echo session-end.sh"}]}]
  }
}]]
		local cProbs = doctor.checkHooksParity(badClaude, AGENTS_HOOKS, ALL_SCRIPTS)
		t.expect(#cProbs >= 3).toBe(true)

		local noMonitor = string.gsub(CLAUDE_SETTINGS, "Bash|Monitor", "Bash")
		t.expect(#doctor.checkHooksParity(noMonitor, AGENTS_HOOKS, ALL_SCRIPTS) > 0).toBe(true)

		local badAgy = [[{
  "guard-bash": {
    "PreToolUse": [{"matcher": "not_run_command_x", "hooks": [{"type": "command", "command": "../scripts/hooks/pre-bash.sh"}]}]
  },
  "post-edit-lint": {
    "PostToolUse": [{"matcher": "write_to_file|replace_file_content|multi_replace_file_content|edit_file|write_file", "hooks": [{"type": "command", "command": "/gone/post-edit.sh.bak"}]}],
    "PreInvocation": [{"type": "command", "command": "../scripts/hooks/post-edit.sh"}]
  },
  "session-reap": {
    "Stop": [{"type": "command", "command": "../scripts/hooks/session-end.sh"}]
  }
}]]
		local aProbs = doctor.checkHooksParity(CLAUDE_SETTINGS, badAgy, ALL_SCRIPTS)
		t.expect(#aProbs >= 2).toBe(true)

		local noPreInv = string.gsub(
			AGENTS_HOOKS,
			',\n    "PreInvocation": %[{"type": "command", "command": "%.%./scripts/hooks/post%-edit%.sh", "timeout": 10}%]',
			""
		)
		local preInvProbs = doctor.checkHooksParity(CLAUDE_SETTINGS, noPreInv, ALL_SCRIPTS)
		t.expect(has(joined(preInvProbs), "PreInvocation")).toBe(true)

		local wrappedStop = string.gsub(
			AGENTS_HOOKS,
			'"Stop": %[{"type": "command", "command": "%.%./scripts/hooks/session%-end%.sh", "timeout": 20}%]',
			'"Stop": [{"matcher": "*", "hooks": [{"type": "command", "command": "../scripts/hooks/session-end.sh"}]}]'
		)
		t.expect(#doctor.checkHooksParity(CLAUDE_SETTINGS, wrappedStop, ALL_SCRIPTS) > 0).toBe(true)
	end)

	it(
		"evaluate reports ok, optional go warnings, config errors, and targeted failures for every check",
		function()
			-- models.levelsOf is exported as the single reader of activity levels (F8)
			t.expect(models.levelsOf("idea")).toEqual({ "all" })
			t.expect(models.levelsOf("design")).toEqual({ "easy", "normal", "risky" })

			local ok = doctor.evaluate(healthy())
			t.expect(ok.ok).toBe(true)
			t.expect(ok.failures).toBe(0)
			t.expect(ok.warnings).toBe(0)
			local formatted = doctor.format(ok)
			t.expect(has(formatted, "doctor: ok")).toBe(true)

			-- evaluateParity checks only skills, hooks, and verifier parity
			local parity = doctor.evaluateParity(healthy())
			t.expect(parity.ok).toBe(true)
			t.expect(#parity.checks).toBe(3)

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

			-- structured FAIL (never unhandled error) on missing/invalid rokitToml, projectsTomlErr, modelsErr, empty/bad layers (F5)
			local badRokit = healthy()
			badRokit.rokitToml = "[not valid toml =="
			local rBadRokit = doctor.evaluate(badRokit)
			t.expect(rBadRokit.ok).toBe(false)
			t.expect(checkOf(rBadRokit, "rokit:tools").status).toBe("fail")

			local nilRokit = healthy()
			nilRokit.rokitToml = nil
			t.expect(checkOf(doctor.evaluate(nilRokit), "rokit:tools").status).toBe("fail")

			local projErr = healthy()
			projErr.projectsTomlErr = "z-nile/projects.toml: missing"
			local rProjErr = doctor.evaluate(projErr)
			t.expect(rProjErr.ok).toBe(false)
			t.expect(checkOf(rProjErr, "parity:skills").status).toBe("fail")
			t.expect(has(checkOf(rProjErr, "parity:skills").detail, "projects.toml")).toBe(true)

			local modErr = healthy()
			modErr.modelsErr = ".models.toml: parse error"
			local rModErr = doctor.evaluate(modErr)
			t.expect(rModErr.ok).toBe(false)
			t.expect(checkOf(rModErr, "models:aliases").status).toBe("fail")
			t.expect(has(checkOf(rModErr, "models:aliases").detail, "parse error")).toBe(true)

			local emptyMod = healthy()
			emptyMod.modelsLayers = {}
			local rEmptyMod = doctor.evaluate(emptyMod)
			t.expect(rEmptyMod.ok).toBe(false)
			t.expect(checkOf(rEmptyMod, "models:aliases").status).toBe("fail")

			local invalidMod = healthy()
			invalidMod.modelsLayers = { models.parse("[dispatch]\nstall_seconds = 60\n", ".models.toml") }
			local rInvalidMod = doctor.evaluate(invalidMod)
			t.expect(rInvalidMod.ok).toBe(false)
			t.expect(checkOf(rInvalidMod, "models:aliases").status).toBe("fail")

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

			-- models: uncovered ONE_SETTING activity (`idea`) fails naming `idea` while all `design` levels are covered (R2 F3: self-contained inline TOML)
			local ONE_SETTING_MODELS = [[
[dispatch]
stall_seconds = 300
tool_seconds = 900

[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }

[clis.agy]
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "light"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "light"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
]]
			local customLayer = models.parse(ONE_SETTING_MODELS, ".models.toml")
			local oneSettingAgyOnly = healthy()
			oneSettingAgyOnly.bins.claude = nil
			oneSettingAgyOnly.modelsLayers = { customLayer }
			local rIdea = doctor.evaluate(oneSettingAgyOnly)
			t.expect(rIdea.ok).toBe(false)
			t.expect(checkOf(rIdea, "models:aliases").status).toBe("fail")
			t.expect(has(checkOf(rIdea, "models:aliases").detail, "idea")).toBe(true)
			t.expect(has(checkOf(rIdea, "models:aliases").detail, "design/")).toBe(false)

			-- models: only grok installed (light only) fails naming uncovered activities (incl. ONE_SETTING `idea` and `design/normal`)
			local onlyGrok = healthy()
			onlyGrok.bins.claude = nil
			onlyGrok.bins.agy = nil
			onlyGrok.bins.grok = "/usr/local/bin/grok"
			local rGrok = doctor.evaluate(onlyGrok)
			t.expect(rGrok.ok).toBe(false)
			t.expect(checkOf(rGrok, "models:aliases").status).toBe("fail")
			t.expect(has(checkOf(rGrok, "models:aliases").detail, "design/normal")).toBe(true)
			t.expect(has(checkOf(rGrok, "models:aliases").detail, "idea")).toBe(true)
		end
	)
end)
