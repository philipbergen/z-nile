--!strict
-- c0496 acceptance spec: root .models.toml sets [clis.agy.review] to Claude Sonnet 5.5 / Opus 5.5
-- while keeping [clis.agy] Gemini writers and non-agy CLIs unchanged, and docs + fakecli catalog match.
local fakecli = require("@tests/lib/fakecli")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function agyEnv(base: string, model: string): { [string]: string }
	local id = `c0496-session-{string.gsub(model, "[^%w%-]", "_")}`
	local appDir = `{base}/agy-app`
	local logDir = `{appDir}/brain/{id}/.system_generated/logs`
	fs.writeDir(logDir)
	fs.writeFile(
		`{logDir}/transcript.jsonl`,
		string.format(
			'{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-06T10:00:00Z","model":"%s","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n',
			model
		)
	)
	return {
		ANTIGRAVITY_CONVERSATION_ID = id,
		ANTIGRAVITY_APP_DATA_DIR = appDir,
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		ZN_CLI = "",
	}
end

return t.spec("c0496 agy opus sonnet review lineup", function(it)
	it(
		"root .models.toml sets agy.review to Claude Sonnet 5.5 and Opus 5.5 while preserving Gemini writers and non-agy CLIs, and ./zn model resolves every tier",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local cfg: any = serde.decode("toml", raw)
			local agy = cfg.clis.agy
			t.expect(agy ~= nil and agy.review ~= nil).toBe(true)

			-- Writers remain Gemini
			t.expect(agy.xlight).toEqual({ model = "gemini-4-hydrogen-medium" })
			t.expect(agy.light).toEqual({ model = "gemini-4-hydrogen-high" })
			t.expect(agy.heavy).toEqual({ model = "gemini-4-neon-high" })
			t.expect(agy.ultra).toEqual({ model = "gemini-4-carbon-high" })

			-- Reviewers use Claude Sonnet 5.5 and Opus 5.5 without effort
			t.expect(agy.review.light).toEqual({ model = "claude-sonnet-5-5-medium" })
			t.expect(agy.review.heavy).toEqual({ model = "claude-opus-5-5-medium" })
			t.expect(agy.review.ultra).toEqual({ model = "claude-opus-5-5-high" })
			t.expect(agy.review.xlight).toBe(nil)

			-- Non-agy CLIs stay configured
			t.expect(
				cfg.clis.claude ~= nil
					and cfg.clis.grok ~= nil
					and cfg.clis.agent ~= nil
					and cfg.clis.kimi ~= nil
			).toBe(true)

			-- Behavioral ./zn model resolution in an isolated fixture carrying root .models.toml
			local h = fakecli.new("c0496-model-lineup", {
				[".models.toml"] = raw,
			})
			local function modelOut(args: { string }, sessionModel: string): string
				local r = fakecli.zn(h, args, agyEnv(h.f.base, sessionModel))
				if not r.ok then
					error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`)
				end
				return (string.gsub(r.stdout, "%s+$", ""))
			end

			t.expect(
				has(
					modelOut({ "model", "idea-challenge", "--risk", "normal" }, "claude-sonnet-5-5-medium"),
					"model=claude-sonnet-5-5-medium "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "design-review", "--risk", "easy" }, "claude-sonnet-5-5-medium"),
					"model=claude-sonnet-5-5-medium "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "design-review", "--risk", "normal" }, "claude-opus-5-5-medium"),
					"model=claude-opus-5-5-medium "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "final-review", "--risk", "normal" }, "claude-opus-5-5-medium"),
					"model=claude-opus-5-5-medium "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "design-review", "--risk", "risky" }, "claude-opus-5-5-high"),
					"model=claude-opus-5-5-high "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "final-review", "--risk", "risky" }, "claude-opus-5-5-high"),
					"model=claude-opus-5-5-high "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "code", "--risk", "normal" }, "gemini-4-hydrogen-high"),
					"model=gemini-4-hydrogen-high "
				)
			).toBe(true)
			t.expect(
				has(
					modelOut({ "model", "code", "--risk", "risky" }, "gemini-4-neon-high"),
					"model=gemini-4-neon-high "
				)
			).toBe(true)
			-- c0496 G3: once review.ultra is set no activity resolves to the writer ultra, so it is not one of agy's
			-- models and a session on it is refused
			local carbon = fakecli.zn(h, { "model", "ultra" }, agyEnv(h.f.base, "gemini-4-carbon-high"))
			t.expect(carbon.code).toBe(2)
			t.expect(has(carbon.stderr, "gemini-4-carbon-high is not a model of agy")).toBe(true)
		end
	)

	it(
		".models.toml comments, zz-rules/SKILL.md, and fakecli default agy catalog match the Claude review lineup",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			t.expect(has(raw, "Claude Sonnet 5.5")).toBe(true)
			t.expect(has(raw, "Claude Opus 5.5")).toBe(true)
			t.expect(has(raw, "(review.light)")).toBe(true)
			t.expect(has(raw, "(review.heavy)")).toBe(true)
			t.expect(has(raw, "(review.ultra)")).toBe(true)

			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, "(agy reviews with Claude Sonnet 5.5 and Claude Opus 5.5)")).toBe(true)
			t.expect(has(rules, "(agy reviews with Gemini 4 Neon and Gemini 4 Carbon)")).toBe(false)

			-- fakecli's default agy catalog lists all three Claude review models so preflight passes in tests
			local h = fakecli.new("c0496-fake-agy-catalog", {
				[".models.toml"] = raw,
			})
			local r = process.exec(`{h.bin}/agy`, { "models" }, {
				cwd = h.f.base,
				env = { FAKE_DIR = h.fakes },
			})
			t.expect(r.ok).toBe(true)
			t.expect(has(r.stdout, "claude-sonnet-5-5-medium\t")).toBe(true)
			t.expect(has(r.stdout, "claude-opus-5-5-medium\t")).toBe(true)
			t.expect(has(r.stdout, "claude-opus-5-5-high\t")).toBe(true)
		end
	)
end)
