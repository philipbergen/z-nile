--!strict
-- c0474 AC1: zero xhigh in root .models.toml [clis.*] and [roles.*], and claude ultra + three roles set effort = "high".
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local rounds = require("@znile/engine/rounds")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function root(): (string, { models.Layer })
	local raw = fs.readFile(`{TOP}/.models.toml`)
	local layers = { models.parse(raw, ".models.toml") }
	models.config(layers)
	return raw, layers
end

local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

return t.spec("c0474 zero xhigh", function(it)
	it(
		"AC1: no [clis.*] entry (plain or review) or [roles.*] entry in root .models.toml uses xhigh",
		function()
			local raw, layers = root()
			local layer = layers[1]
			for cli, def in layer.clis do
				for _, alias in models.ALIASES do
					local s = (def :: any)[alias]
					if s ~= nil then
						t.expect(`{cli}.{alias} effort={tostring(s.effort)}`)
							.toBe(
								`{cli}.{alias} effort={if s.effort == "xhigh"
									then "bad"
									else tostring(s.effort)}`
							)
						t.expect(hasXhigh(s.model)).toBe(false)
					end
				end
				if def.models then
					for _, m in def.models do
						t.expect(hasXhigh(m)).toBe(false)
					end
				end
				if def.review then
					for alias, s in def.review do
						t.expect(s.effort == "xhigh").toBe(false)
						t.expect(hasXhigh(s.model)).toBe(false)
						t.expect(alias ~= "").toBe(true)
					end
				end
			end
			for role, def in layer.roles do
				t.expect(`roles.{role} effort={tostring(def.effort)}`)
					.toBe(`roles.{role} effort={if def.effort == "xhigh" then "bad" else tostring(def.effort)}`)
				t.expect(hasXhigh(def.model or "")).toBe(false)
			end
			-- also guard raw TOML lines in [clis.*] and [roles.*] against comments aside
			local section = ""
			for line in string.gmatch(raw, "[^\n]+") do
				local trimmed = (string.gsub(line, "^%s+", ""))
				if string.sub(trimmed, 1, 1) == "#" or trimmed == "" then
					continue
				end
				local hdr = string.match(trimmed, "^%[([^%]]+)%]")
				if hdr then
					section = hdr
				elseif string.sub(section, 1, 5) == "clis." or string.sub(section, 1, 6) == "roles." then
					t.expect(hasXhigh(trimmed)).toBe(false)
				end
			end
		end
	)

	it(
		"AC1: [clis.claude].ultra and roles idea-challenge, design-challenge, final-review set effort high and no resolved activity uses xhigh",
		function()
			local _, layers = root()
			local layer = layers[1]
			local ultra = layer.clis.claude.ultra
			t.expect(ultra.model).toBe("claude-fable-5-2")
			t.expect(ultra.effort).toBe("high")
			t.expect(ultra.context).toBe(1000000)
			for _, role in { "idea-challenge", "design-challenge", "final-review" } do
				t.expect(layer.roles[role].effort).toBe("high")
			end
			for _, cli in models.CLIS do
				for _, act in models.ACTIVITIES do
					for _, lvl in rounds.LEVELS do
						local spec = models.resolveActivity(layers, cli, act, lvl :: rounds.Level)
						if spec ~= nil then
							t.expect(spec.effort == "xhigh").toBe(false)
							t.expect(hasXhigh(spec.model)).toBe(false)
						end
					end
				end
			end
		end
	)
end)
