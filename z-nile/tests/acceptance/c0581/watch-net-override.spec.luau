--!strict
-- c0581 AC4: watch-net ignores the suspension. Both of its suite runs (`z-nile/check.sh --full`, then `--slow` after a
-- green full run) start with ZN_LUAU_SPECS=run, which every runner under them inherits. The world is d0383's (netfix): a
-- tracker fixture whose z-nile/check.sh is a stub that dumps its environment.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local netfix = require("@tests/lib/netfix")
local t = require("@tests/lib/t")

local has, read = netfix.has, netfix.read

local function envHas(path: string, line: string): boolean
	for l in string.gmatch(read(path), "[^\n]+") do
		if l == line then
			return true
		end
	end
	return false
end

-- a passing stub suite: dumps its environment per mode (env-full, env-slow) and passes
local function passingGate(hold: string): string
	return "#!/usr/bin/env bash\n" .. `H='{hold}'\n` .. 'm=${1#--}\nenv > "$H/env-$m"\nexit 0\n'
end

return t.spec("c0581: watch-net runs the z-nile Luau suite while it is suspended", function(it)
	it("AC4: the net's full run starts with ZN_LUAU_SPECS=run", function()
		local w = netfix.world("c0581-net-full", { standing = true })
		local r = netfix.kick(w, w.raft)
		t.assert(r.ok, `kick failed: {r.stdout}{r.stderr}`)
		local log = netfix.logOf(r.stdout) :: string
		t.expect(log ~= nil).toBe(true)
		netfix.settle(log)
		t.assert(fs.isFile(`{w.hold}/env`), `the stub suite did not run: {read(log)}`)
		t.expect(envHas(`{w.hold}/env`, "ZN_LUAU_SPECS=run")).toBe(true)
	end)

	it("AC4: after a green full run, the net's slow run starts with ZN_LUAU_SPECS=run too", function()
		local w = netfix.world("c0581-net-slow", { standing = true })
		fs.writeFile(`{w.main}/z-nile/check.sh`, passingGate(w.hold))
		fixture.git(w.f.main, { "add", "z-nile/check.sh" })
		fixture.git(w.f.main, { "commit", "-q", "-m", "a passing stub suite" })
		fixture.git(w.f.main, { "push", "-q", "origin", "HEAD:main" })
		local r = netfix.kick(w, w.raft)
		t.assert(r.ok, `kick failed: {r.stdout}{r.stderr}`)
		local log = netfix.logOf(r.stdout) :: string
		t.expect(log ~= nil).toBe(true)
		netfix.settle(log)
		t.assert(fs.isFile(`{w.hold}/env-full`), `the full run did not run: {read(log)}`)
		t.assert(fs.isFile(`{w.hold}/env-slow`), `the slow run did not run: {read(log)}`)
		t.expect(envHas(`{w.hold}/env-full`, "ZN_LUAU_SPECS=run")).toBe(true)
		t.expect(envHas(`{w.hold}/env-slow`, "ZN_LUAU_SPECS=run")).toBe(true)
		t.expect(has(read(log), "watch-net: slow tier passed")).toBe(true)
	end)
end)
