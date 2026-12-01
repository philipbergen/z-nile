--!strict
-- c0492 AC1: root .models.toml replaces [clis.agy].xlight with gemini-4-hydrogen-medium and
-- [clis.agy.review].heavy with gemini-4-carbon-medium, leaves every other agy entry, non-agy CLI,
-- activity, role, fallback and dispatch setting unchanged, and stays xhigh-free.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local function keysOf(tbl: { [string]: any }): { string }
	local out: { string } = {}
	for k in tbl do
		table.insert(out, k)
	end
	table.sort(out)
	return out
end

return t.spec("c0492 agy config and scope", function(it)
	it(
		"AC1: [clis.agy].xlight is gemini-4-hydrogen-medium and [clis.agy.review].heavy is gemini-4-carbon-medium while other agy entries stay unchanged",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local cfg: any = serde.decode("toml", raw)
			local agy = cfg.clis.agy
			t.expect(keysOf(agy)).toEqual({ "heavy", "light", "review", "ultra", "xlight" })
			t.expect(agy.xlight).toEqual({ model = "gemini-4-hydrogen-medium" })
			t.expect(agy.light).toEqual({ model = "gemini-4-hydrogen-high" })
			t.expect(agy.heavy).toEqual({ model = "gemini-4-neon-high" })
			t.expect(agy.ultra).toEqual({ model = "gemini-4-carbon-high" })
			t.expect(keysOf(agy.review)).toEqual({ "heavy", "light" })
			t.expect(agy.review.light).toEqual({ model = "gemini-4-neon-medium" })
			t.expect(agy.review.heavy).toEqual({ model = "gemini-4-carbon-medium" })
		end
	)

	it(
		"AC1: no non-agy CLI, activity, role, fallback or dispatch entry changes and root .models.toml stays xhigh-free",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local cfg: any = serde.decode("toml", raw)

			t.expect(keysOf(cfg.clis)).toEqual({ "agent", "agy", "claude", "grok", "kimi" })
			t.expect(cfg.clis.claude).toEqual({
				xlight = { model = "claude-haiku-5-5", effort = "low" },
				light = { model = "claude-sonnet-5-5", effort = "medium" },
				heavy = { model = "claude-opus-5-5", effort = "high" },
				ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 },
			})
			t.expect(cfg.clis.grok).toEqual({
				light = { model = "grok-4.7", effort = "high" },
			})
			t.expect(cfg.clis.agent).toEqual({
				heavy = { model = "claude-opus-5-5", effort = "high" },
				max_calls = 200,
				max_minutes = 240,
			})
			t.expect(cfg.clis.kimi).toEqual({
				heavy = { model = "kimi-code-k3.1-pro" },
			})

			t.expect(cfg.activities).toEqual({
				idea = { max_tokens = 500000, all = "xlight" },
				["idea-challenge"] = { max_tokens = 500000, all = "light" },
				design = { max_tokens = 3000000, easy = "xlight", normal = "heavy", risky = "heavy" },
				["design-review"] = {
					max_tokens = 3000000,
					easy = "light",
					normal = "heavy",
					risky = "ultra",
				},
				raft = { max_tokens = 3000000, easy = "xlight", normal = "light", risky = "heavy" },
				["raft-review"] = {
					max_tokens = 3000000,
					easy = "light",
					normal = "heavy",
					risky = "ultra",
				},
				code = { max_tokens = 12000000, easy = "xlight", normal = "light", risky = "heavy" },
				["final-review"] = {
					max_tokens = 3000000,
					easy = "light",
					normal = "heavy",
					risky = "ultra",
				},
				approve = { max_tokens = 3000000, all = "heavy" },
			})

			t.expect(cfg.dispatch).toEqual({
				auto_merge = { "prep", "raft" },
				stall_seconds = 300,
				tool_seconds = 900,
			})

			-- zero xhigh anywhere in [clis.*] and [roles.*], both parsed and raw non-comment TOML
			for cli, def in cfg.clis do
				for alias, entry in def do
					if type(entry) == "table" and alias ~= "review" then
						t.expect(entry.effort == "xhigh").toBe(false)
						t.expect(hasXhigh(tostring(entry.model or ""))).toBe(false)
					elseif alias == "review" and type(entry) == "table" then
						for _, revEntry in entry do
							t.expect(revEntry.effort == "xhigh").toBe(false)
							t.expect(hasXhigh(tostring(revEntry.model or ""))).toBe(false)
						end
					end
				end
				t.expect(cli ~= "").toBe(true)
			end
			for role, def in cfg.roles do
				t.expect(def.effort == "xhigh").toBe(false)
				t.expect(hasXhigh(tostring(def.model or ""))).toBe(false)
				t.expect(role ~= "").toBe(true)
			end
			local section = ""
			for line in string.gmatch(raw, "[^\n]+") do
				local trimmed = (string.gsub(line, "^%s+", ""))
				if string.sub(trimmed, 1, 1) ~= "#" and trimmed ~= "" then
					local hdr = string.match(trimmed, "^%[([^%]]+)%]")
					if hdr then
						section = hdr
					elseif string.sub(section, 1, 5) == "clis." or string.sub(section, 1, 6) == "roles." then
						t.expect(hasXhigh(trimmed)).toBe(false)
					end
				end
			end
		end
	)
end)
