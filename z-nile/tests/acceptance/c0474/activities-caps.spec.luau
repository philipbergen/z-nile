--!strict
-- c0474 AC3: activity tiers, token budgets, deliverer changes, and no CLI gaining or losing a tier.
local fs = require("@lune/fs")
local models = require("@znile/engine/models")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function root(): { models.Layer }
	local layers = { models.parse(fs.readFile(`{TOP}/.models.toml`), ".models.toml") }
	models.config(layers)
	return layers
end

return t.spec("c0474 activities, caps and deliverers", function(it)
	it("AC3: idea, idea-challenge, design and final-review set the new tiers and token caps", function()
		local l = root()
		local acts = l[1].activities

		t.expect(acts.idea.all.alias).toBe("xlight")
		t.expect(acts.idea.max_tokens).toBe(500000)

		t.expect(acts["idea-challenge"].all.alias).toBe("light")
		t.expect(acts["idea-challenge"].max_tokens).toBe(500000)

		t.expect(acts.design.easy.alias).toBe("xlight")
		t.expect(acts.design.normal.alias).toBe("heavy")
		t.expect(acts.design.risky.alias).toBe("heavy")
		t.expect(acts.design.max_tokens).toBe(3000000)

		t.expect(acts["final-review"].easy.alias).toBe("light")
		t.expect(acts["final-review"].normal.alias).toBe("heavy")
		t.expect(acts["final-review"].risky.alias).toBe("ultra")
		t.expect(acts["final-review"].max_tokens).toBe(3000000)

		-- unchanged activities keep their tiers and caps
		t.expect(acts.raft.normal.alias).toBe("light")
		t.expect(acts.code.normal.alias).toBe("light")
		t.expect(acts.code.max_tokens).toBe(12000000)
		t.expect(acts["design-review"].normal.alias).toBe("heavy")
		t.expect(acts["raft-review"].normal.alias).toBe("heavy")
		t.expect(acts.approve.all.alias).toBe("heavy")
	end)

	it("AC3: deliverers change as specified and no CLI gains or loses a tier", function()
		local l = root()
		-- c0640: grok gains xlight, so it delivers idea (xlight) alongside claude/agent/agy
		t.expect(models.deliverers(l, "idea", "normal")).toEqual({ "claude", "grok", "agent", "agy" })
		t.expect(models.deliverers(l, "idea-challenge", "normal"))
			.toEqual({ "claude", "grok", "agent", "agy" })
		t.expect(models.deliverers(l, "design", "normal")).toEqual({ "claude", "agent", "kimi", "agy" })

		-- c0640: grok has xlight+light; kimi stays heavy-only; agent defines every alias
		local grok = l[1].clis.grok
		t.expect(grok.xlight ~= nil and grok.xlight.model ~= "").toBe(true)
		t.expect(grok.xlight.model).toBe(l[1].clis.agent.xlight.model)
		t.expect(grok.light ~= nil and grok.light.model ~= "").toBe(true)
		t.expect(models.resolveAlias(l, "grok", "light") ~= nil).toBe(true)
		t.expect(grok.heavy).toBe(nil)
		t.expect(grok.ultra).toBe(nil)

		do
			local def = l[1].clis.kimi
			t.expect(def.xlight).toBe(nil)
			t.expect(def.light).toBe(nil)
			t.expect(def.heavy ~= nil and def.heavy.model ~= "").toBe(true)
			t.expect(def.ultra).toBe(nil)
		end
		do
			local def = l[1].clis.agent
			t.expect(def.xlight ~= nil and def.xlight.model ~= "").toBe(true)
			t.expect(def.light ~= nil and def.light.model ~= "").toBe(true)
			t.expect(def.heavy ~= nil and def.heavy.model ~= "").toBe(true)
			t.expect(def.ultra ~= nil and def.ultra.model ~= "").toBe(true)
			t.expect(def.review).toBe(nil)
		end

		for _, cli in { "claude", "agy" } do
			local def = l[1].clis[cli]
			t.expect(def.xlight ~= nil and def.xlight.model ~= "").toBe(true)
			t.expect(def.light ~= nil and def.light.model ~= "").toBe(true)
			t.expect(def.heavy ~= nil and def.heavy.model ~= "").toBe(true)
			t.expect(def.ultra ~= nil and def.ultra.model ~= "").toBe(true)
		end
		t.expect(l[1].clis.agy.review ~= nil).toBe(true)
		t.expect(l[1].clis.agy.review.light ~= nil).toBe(true)
		t.expect(l[1].clis.agy.review.heavy ~= nil).toBe(true)
	end)
end)
