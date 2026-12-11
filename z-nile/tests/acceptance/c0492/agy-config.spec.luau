--!strict
-- c0492 AC1 (c0494 override): root .models.toml satisfies structural invariants (valid TOML,
-- all five CLIs and nine activities configured, [clis.agy] defines xlight/light/heavy/ultra and
-- review.{light,heavy} without effort, zero xhigh anywhere in [clis.*] and [roles.*], all
-- activities resolve on agy, and reviewer family differs from writer family), while exact-string
-- pins run only on a synthetic fixture TOML.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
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

local SYNTHETIC = [[
[dispatch]
auto_merge = ["prep", "raft"]
stall_seconds = 300
tool_seconds = 900

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }

[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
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

return t.spec("c0492 agy config and scope", function(it)
	it(
		"AC1: root .models.toml is valid TOML with all five CLIs, nine activities, agy tiers/review, distinct writer/review families, and zero xhigh",
		function()
			local raw = fs.readFile(`{TOP}/.models.toml`)
			local cfg: any = serde.decode("toml", raw)
			local layers = { models.parse(raw, ".models.toml") }
			models.config(layers)

			t.expect(keysOf(cfg.clis)).toEqual({ "agent", "agy", "claude", "grok", "kimi" })
			local agy = cfg.clis.agy
			t.expect(keysOf(agy)).toEqual({ "heavy", "light", "review", "ultra", "xlight" })
			for _, alias in models.ALIASES do
				t.expect(
					type(agy[alias]) == "table"
						and type(agy[alias].model) == "string"
						and agy[alias].model ~= ""
				).toBe(true)
				t.expect(agy[alias].effort).toBe(nil)
			end
			local validAliases: { [string]: boolean } = {}
			for _, alias in models.ALIASES do
				validAliases[alias] = true
			end
			for _, alias in { "light", "heavy" } do
				t.expect(agy.review[alias] ~= nil).toBe(true)
			end
			for _, alias in keysOf(agy.review) do
				t.expect(validAliases[alias]).toBe(true)
				t.expect(
					type(agy.review[alias]) == "table"
						and type(agy.review[alias].model) == "string"
						and agy.review[alias].model ~= ""
				).toBe(true)
				t.expect(agy.review[alias].effort).toBe(nil)
			end

			t.expect(keysOf(cfg.activities)).toEqual({
				"approve",
				"code",
				"design",
				"design-review",
				"final-review",
				"idea",
				"idea-challenge",
				"raft",
				"raft-review",
			})
			for _, act in models.ACTIVITIES do
				t.expect(
					type(cfg.activities[act].max_tokens) == "number" and cfg.activities[act].max_tokens > 0
				)
					.toBe(true)
				for _, lvl in rounds.LEVELS do
					local resolved = models.resolveActivity(layers, "agy", act, lvl :: any)
					t.expect(resolved ~= nil and resolved.model ~= "").toBe(true)
				end
			end

			for _, pair in models.PAIRS do
				for _, lvl in rounds.LEVELS do
					local w = models.resolveActivity(layers, "agy", pair[1], lvl :: any) :: models.Spec
					local r = models.resolveActivity(layers, "agy", pair[2], lvl :: any) :: models.Spec
					t.expect(models.sameModel(w.model, r.model)).toBe(false)
				end
			end

			t.expect(type(cfg.dispatch) == "table").toBe(true)
			t.expect(type(cfg.dispatch.stall_seconds) == "number" and cfg.dispatch.stall_seconds > 0)
				.toBe(true)
			t.expect(type(cfg.dispatch.tool_seconds) == "number" and cfg.dispatch.tool_seconds > 0).toBe(true)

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

	it("AC1: synthetic fixture TOML pins exact [clis.agy] parsing and xhigh detection", function()
		local cfg: any = serde.decode("toml", SYNTHETIC)
		local agy = cfg.clis.agy
		t.expect(agy.xlight).toEqual({ model = "gemini-4-hydrogen-medium" })
		t.expect(agy.light).toEqual({ model = "gemini-4-hydrogen-high" })
		t.expect(agy.heavy).toEqual({ model = "gemini-4-neon-high" })
		t.expect(agy.ultra).toEqual({ model = "gemini-4-carbon-high" })
		t.expect(agy.review.light).toEqual({ model = "gemini-4-neon-medium" })
		t.expect(agy.review.heavy).toEqual({ model = "gemini-4-carbon-medium" })
		t.expect(hasXhigh("gemini-4-hydrogen-xhigh")).toBe(true)
		t.expect(hasXhigh("gemini-4-hydrogen-high")).toBe(false)
	end)
end)
