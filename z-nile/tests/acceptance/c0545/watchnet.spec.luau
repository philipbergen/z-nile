--!strict
-- c0545 AC1 (R3): with the gate queue gone, exit 75 is no longer "the gate did not start" for the watch net: a fast suite
-- that exits 75 and names no failing spec is read like any other red suite that names none (the net fails, says so, and
-- pushes nothing), never as "not run". The fixture's stub suite (tests/lib/netfix) exits with the code the spec writes to
-- hold/exit-code; it replaces the deleted tests/tooling/gatequeue-net.spec.luau.
-- Requires only @lune/* and @tests/lib/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local netfix = require("@tests/lib/netfix")
local t = require("@tests/lib/t")

local has, read = netfix.has, netfix.read

return t.spec("c0545 the watch net reads exit 75 as a failure", function(it)
	it("a fast suite that exits 75 is a red suite that named no spec, and nothing is pushed", function()
		local w = netfix.world("c0545-net-75", { standing = true })
		fs.writeFile(`{w.hold}/exit-code`, "75\n")
		local before = fixture.git(w.f.main, { "ls-remote", w.f.origin, "refs/heads/main" })
		local r = netfix.kick(w, w.raft)
		t.expect(r.code).toBe(0)
		local log = netfix.logOf(r.stdout) :: string
		t.expect(netfix.settle(log)).toBe("1")
		local text = read(log)
		t.expect(has(text, "the suite failed and named no spec")).toBe(true)
		t.expect(has(text, "did not start")).toBe(false)
		t.expect(fixture.git(w.f.main, { "ls-remote", w.f.origin, "refs/heads/main" })).toBe(before)
	end)
end)
