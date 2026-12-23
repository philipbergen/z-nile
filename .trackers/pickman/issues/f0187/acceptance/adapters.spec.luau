--!strict
-- f0187 AC3: Returns, FlowView and Continues use PortalPlaceId, ToPortal, PortalStatus and portal wording,
-- and Returns teleports only to PortalPlaceId (refusing unconfigured 0) over the built game place.
local fake = require("@tests/lib/fakeengine")
local layout = require("@tests/lib/layout")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local gamePlace = place.load()
local PICKMAN = layout.get()

local function nodeAt(path: { string }): any
	local node: any = gamePlace
	for _, part in path do
		node = node and node:FindFirstChild(part)
	end
	assert(node, `missing {table.concat(path, ".")} in game place`)
	return node
end

local function code(src: string): string
	local s = string.gsub(src, "%-%-%[(=*)%[.-%]%1%]", "")
	s = string.gsub(s, "%-%-[^\n]*", "")
	return s
end

return t.spec("f0187 adapters return to portal", function(it)
	it("wires Returns, FlowView and Continues to Portal* and teleports to PortalPlaceId", function()
		local returnsNode = nodeAt(layout.under(PICKMAN.server, "Returns"))
		local continuesNode = nodeAt(layout.under(PICKMAN.server, "Continues"))
		local flowViewNode = nodeAt(layout.under(PICKMAN.client, "FlowView"))

		for _, entry in
			{
				{ name = "Returns", src = code(returnsNode.Source) },
				{ name = "Continues", src = code(continuesNode.Source) },
				{ name = "FlowView", src = code(flowViewNode.Source) },
			}
		do
			for _, stale in { "LobbyPlaceId", "ToLobby", "LobbyStatus", "from the lobby" } do
				t.expect(
					`{entry.name} has {stale}: {tostring(string.find(entry.src, stale, 1, true) ~= nil)}`
				)
					.toBe(`{entry.name} has {stale}: false`)
			end
		end

		t.expect((string.find(code(returnsNode.Source), '"PortalPlaceId"', 1, true)) ~= nil).toBe(true)
		t.expect((string.find(code(returnsNode.Source), '"ToPortal"', 1, true)) ~= nil).toBe(true)
		t.expect((string.find(code(returnsNode.Source), '"PortalStatus"', 1, true)) ~= nil).toBe(true)
		t.expect((string.find(code(flowViewNode.Source), '"ToPortal"', 1, true)) ~= nil).toBe(true)
		t.expect((string.find(code(flowViewNode.Source), '"PortalStatus"', 1, true)) ~= nil).toBe(true)
		t.expect((string.find(code(continuesNode.Source), '"PortalPlaceId"', 1, true)) ~= nil).toBe(true)
		t.expect((string.find(code(continuesNode.Source), '"Start a game from the portal."', 1, true)) ~= nil)
			.toBe(true)

		local remotes = nodeAt(PICKMAN.remotes)
		t.expect(remotes:FindFirstChild("ToPortal") ~= nil).toBe(true)
		t.expect(remotes:FindFirstChild("PortalStatus") ~= nil).toBe(true)

		local configured = fake.server(gamePlace, { PortalPlaceId = 4321 })
		local p = { UserId = 99, Name = "Alice", Parent = nil }
		configured.join(p)
		configured.boot(returnsNode.Source, function(): boolean
			return true
		end)
		configured.fire("ToPortal", p)
		t.expect(#configured.engine.calls).toBe(1)
		t.expect(configured.engine.calls[1].destination).toBe(4321)
		t.expect(configured.engine.calls[1].players).toEqual({ p })
		local sent = configured.reports("PortalStatus", p)
		t.expect(sent[#sent]).toEqual({ "going", true } :: { any })

		local unset = fake.server(gamePlace, { PortalPlaceId = 0 })
		local q = { UserId = 100, Name = "Bob", Parent = nil }
		unset.join(q)
		unset.boot(returnsNode.Source, function(): boolean
			return true
		end)
		unset.fire("ToPortal", q)
		t.expect(#unset.engine.calls).toBe(0)
		local qSent = unset.reports("PortalStatus", q)
		t.expect(qSent[#qSent]).toEqual({ "idle", false } :: { any })
	end)
end)
