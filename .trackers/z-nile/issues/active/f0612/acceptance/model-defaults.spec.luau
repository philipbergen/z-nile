--!strict
-- f0612 AC4: Structural routing invariants on root .models.toml (pinning rules, not today's exact model IDs;
-- today's exact model ID checks run in f0612/check.sh) and restated Dispatch docs.
-- Requires only @lune/* and @tests/lib/* (z-design rule).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/f0612-model-defaults`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local modelRepo: string? = nil

local function ensureModelRepo(): string
	if modelRepo ~= nil then
		return modelRepo
	end
	local f = trackerfix.new("f0612-model-cmd")
	fs.writeFile(`{f.main}/.models.toml`, fs.readFile(`{TOP}/.models.toml`))
	fixture.git(f.main, { "add", ".models.toml" })
	fixture.git(f.main, { "commit", "-q", "-m", "seed candidate .models.toml" })
	fixture.git(f.main, { "push", "-q", "origin", "main" })
	modelRepo = f.main
	return f.main
end

local function znModel(args: { string }, extra: { [string]: string }?): (boolean, string, string)
	local repo = ensureModelRepo()
	local argv = { "model" }
	for _, a in args do
		table.insert(argv, a)
	end
	local env: { [string]: string } = {
		PATH = process.env.PATH or "/usr/bin:/bin",
		ZN_LIVE = "off",
		ANTIGRAVITY_AGENT = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
		ANTIGRAVITY_APP_DATA_DIR = "",
		CLAUDECODE = "",
		CLAUDE_CODE_SESSION_ID = "",
		CURSOR_AGENT = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ZN_CLI = "",
		ZN_DISPATCH = "",
	}
	if extra then
		for k, v in extra do
			env[k] = v
		end
	end
	local r = process.exec(`{repo}/zn`, argv, {
		cwd = repo,
		env = env,
	})
	return r.ok, r.stdout, r.stderr
end

local function agyEnv(model: string): { [string]: string }
	local conv = "f0612-model-defaults"
	local dir = `{BASE}/agy-{model}`
	local logs = `{dir}/brain/{conv}/.system_generated/logs`
	fs.writeDir(logs)
	fs.writeFile(
		`{logs}/transcript.jsonl`,
		`\{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-15T10:00:00Z","model":"{model}","input_tokens":10,"output_tokens":2,"cache_read_tokens":0}\n`
	)
	return {
		ANTIGRAVITY_APP_DATA_DIR = dir,
		ANTIGRAVITY_CONVERSATION_ID = conv,
	}
end

local function agentEnv(model: string): { [string]: string }
	local sid = "f0612-agent-session"
	local home = `{BASE}/home-{model}`
	local sdir = `{home}/.grok/agent-host/sessions/{sid}`
	fs.writeDir(sdir)
	fs.writeFile(`{sdir}/grok-session-model`, model .. "\n")
	local env: { [string]: string } = {
		HOME = home,
		GROK_SESSION_ID = sid,
	}
	local realHome = process.env.HOME or ""
	local luneStore = `{realHome}/.rokit/tool-storage/lune-org/lune`
	if realHome ~= "" and fs.isDir(luneStore) then
		for _, ver in fs.readDir(luneStore) do
			if fs.isFile(`{luneStore}/{ver}/lune`) then
				env.PATH = `{luneStore}/{ver}:{process.env.PATH or "/usr/bin:/bin"}`
				break
			end
		end
	end
	return env
end

local function family(id: string): string
	return (string.gsub(string.lower(id), "%-%a+$", ""))
end

return t.spec("f0612 AC4: fast-completion .models.toml structural invariants and docs", function(it)
	it("root .models.toml preserves activity tiers, non-empty aliases, and zero xhigh", function()
		local raw = fs.readFile(`{TOP}/.models.toml`)
		local cfg: any = serde.decode("toml", raw)
		t.expect(cfg.activities.code.normal).toBe("light")
		t.expect(cfg.activities.design.normal).toBe("heavy")
		t.expect(cfg.activities.code.risky).toBe("heavy")
		t.expect(cfg.activities.design.risky).toBe("heavy")
		-- agy light must not fall back to the same family as xlight (must be a stronger tier family or effort)
		t.expect(cfg.clis.agy.light.model ~= "").toBe(true)
		t.expect(cfg.clis.agy.heavy.model ~= "").toBe(true)
		t.expect(family(cfg.clis.agy.light.model) == family(cfg.clis.agy.xlight.model)).toBe(false)
		t.expect(cfg.clis.agent.light.model ~= "").toBe(true)
		t.expect(cfg.clis.agent.light.model == cfg.clis.agent.xlight.model).toBe(false)
		for _, cli in { "claude", "grok", "agent", "kimi", "agy" } do
			local def = cfg.clis[cli]
			for k, v in def do
				if type(v) == "table" and k ~= "review" then
					t.expect(v.effort == "xhigh").toBe(false)
					t.expect(hasXhigh(tostring(v.model or ""))).toBe(false)
				elseif k == "review" and type(v) == "table" then
					for _, rv in v do
						t.expect(rv.effort == "xhigh").toBe(false)
						t.expect(hasXhigh(tostring(rv.model or ""))).toBe(false)
					end
				end
			end
		end
	end)

	it(
		"zn model resolves configured normal defaults and preserves same-model=no across all agy writer-review pairs",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local cfg: any = serde.decode("toml", raw)
			local agy = cfg.clis.agy

			local ok1, out1, err1 =
				znModel({ "code", "--risk", "normal", "--cli", "agy" }, agyEnv(agy.light.model))
			t.assert(ok1, `zn model code normal agy failed: {err1}`)
			t.expect(has(out1, `model={agy.light.model}`)).toBe(true)

			local ok2, out2, err2 = znModel({ "code", "--risk", "normal", "--cli", "claude" })
			t.assert(ok2, `zn model code normal claude failed: {err2}`)
			t.expect(has(out2, `model={cfg.clis.claude.light.model}`)).toBe(true)

			local ok3, out3, err3 = znModel(
				{ "code", "--risk", "normal", "--cli", "agent" },
				agentEnv(cfg.clis.agent.light.model)
			)
			t.assert(ok3, `zn model code normal agent failed: {err3}`)
			t.expect(has(out3, `model={cfg.clis.agent.light.model}`)).toBe(true)

			local ok4, out4, err4 =
				znModel({ "design", "--risk", "normal", "--cli", "agy" }, agyEnv(agy.heavy.model))
			t.assert(ok4, `zn model design normal agy failed: {err4}`)
			t.expect(has(out4, `model={agy.heavy.model}`)).toBe(true)

			local ok5, out5, err5 = znModel({ "design", "--risk", "normal", "--cli", "claude" })
			t.assert(ok5, `zn model design normal claude failed: {err5}`)
			t.expect(has(out5, `model={cfg.clis.claude.heavy.model}`)).toBe(true)

			-- Every configured CLI passes `./zn model --can`
			for _, cli in { "claude", "grok", "agent", "kimi", "agy" } do
				local extra: { [string]: string }? = nil
				if cli == "agy" then
					extra = agyEnv(agy.light.model)
				elseif cli == "agent" then
					extra = agentEnv(cfg.clis.agent.light.model)
				end
				local okc, _, errc = znModel({ "--can", "--cli", cli }, extra)
				t.assert(okc, `zn model --can --cli {cli} failed: {errc}`)
			end

			-- Verify same-model=no on agy for every writer/review pair across easy, normal, risky
			local function agyModel(act: string, lvl: string, isRev: boolean): string
				local a = cfg.activities[act]
				local alias = a[lvl] or a.all
				if isRev and agy.review and agy.review[alias] then
					return agy.review[alias].model
				end
				return agy[alias].model
			end
			for _, pair in
				{
					{ "idea", "idea-challenge" },
					{ "design", "design-review" },
					{ "raft", "raft-review" },
					{ "code", "final-review" },
				}
			do
				for _, lvl in { "easy", "normal", "risky" } do
					local wm = agyModel(pair[1], lvl, false)
					local rm = agyModel(pair[2], lvl, true)
					t.expect(family(wm) == family(rm)).toBe(false)
				end
			end
		end
	)

	it(
		"zz-rules SKILL.md documents automatic quota fallback and sibling bind vetting while preserving docs pins",
		function()
			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			t.expect(has(rules, "One CLI runs the step (`--cli`, then `ZN_CLI`")).toBe(true)
			t.expect(has(rules, "f0612")).toBe(true)
			t.expect(has(rules, "bind")).toBe(true)
			t.expect(has(rules, "fallback")).toBe(true)
		end
	)
end)
