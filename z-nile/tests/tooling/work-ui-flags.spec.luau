--!strict
-- f0483 kill cases: cmd.work refuses --ui on work subcommands (next, queue, status, graph) with a usage error.
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

return t.spec("f0483: work --ui subcommand refusals", function(it)
	it("refuses --ui on work next, queue, status, and graph with usage text", function()
		local f = trackerfix.new("f0483-work-ui-flags", {})
		for _, args in
			{
				{ "work", "next", "--ui" },
				{ "work", "queue", "--ui" },
				{ "work", "status", "--ui" },
				{ "work", "graph", "R0010", "--ui" },
			}
		do
			local r = trackerfix.tr(f, f.main, args)
			t.expect(r.ok).toBe(false)
			t.expect(string.find(r.stderr, "usage:", 1, true) ~= nil).toBe(true)
		end
	end)
end)
