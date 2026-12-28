-- Acceptance spec for c0830: non-install Go CLI user-facing messages emit bare `zn`.
local describe = require("@tests/lib/runner").describe
local it = require("@tests/lib/runner").it
local expect = require("@tests/lib/runner").expect
local fs = require("@lune/fs")

local targets = {
	"go/internal/stageproof/status.go",
	"go/internal/cmd/guardutil/modelconsent.go",
	"go/internal/cmd/trace/trace.go",
	"go/internal/cmd/deliveryutil/readycheck.go",
	"go/internal/cmd/deliveryutil/layergit_ext.go",
	"go/internal/cmd/rebalance/rebalance.go",
	"go/internal/cmd/approve/owner.go",
	"go/internal/cmd/approve/walk.go",
	"go/internal/cmd/done/done.go",
	"go/internal/cmd/hooks/hooks.go",
	"go/internal/cmd/hooks/plan.go",
	"go/internal/cmd/tributarydesc/tributarydesc.go",
	"go/internal/cmd/work/work.go",
	"go/internal/cmd/lessons/lessons.go",
	"go/internal/cmd/restack/restack.go",
	"go/internal/boundcmd/boundcmd.go",
	"go/internal/trackerfmt/designrecord.go",
	"go/internal/livecmd/engine.go",
}

local function nonCommentLines(text: string): { string }
	local out = {}
	for _, line in string.split(text, "\n") do
		local trimmed = string.gsub(line, "^%s+", "")
		if not string.match(trimmed, "^//") and not string.match(trimmed, "^%*") then
			table.insert(out, line)
		end
	end
	return out
end

describe("c0830 bare zn on PATH messages", function()
	it("non-install Go CLI user-facing messages emit bare zn", function()
		local hits = {}
		for _, rel in targets do
			local text = fs.readFile(rel)
			for i, line in nonCommentLines(text) do
				if string.find(line, "./zn", 1, true) ~= nil then
					table.insert(hits, string.format("%s:%d: %s", rel, i, line))
				end
			end
		end
		expect(#hits).toBe(0)
	end)
end)
