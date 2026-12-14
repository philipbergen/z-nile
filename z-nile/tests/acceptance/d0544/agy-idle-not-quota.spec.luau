--!strict
-- d0544 acceptance: agy-cli's background-task idle stderr notice
-- ("root agent idle; waiting for <N> background task(s) to finish")
-- never triggers quota fail-fast, uses toolSeconds until the next JSON progress
-- event clears it, and still lets genuine quota waiting phrases fail fast.
-- Fixture under .cache/d0544-agy-idle.
local adapters = require("@znile/engine/adapters")
local fs = require("@lune/fs")
local process = require("@lune/process")
local runner = require("@znile/engine/runner")
local t = require("@tests/lib/t")

local HOME_DIR = process.cwd
local BASE = `{HOME_DIR}/.cache/d0544-agy-idle`

local function cleanDir(dir: string)
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(dir)
end

local function makeScript(name: string, body: string): string
	local path = `{BASE}/{name}`
	fs.writeFile(path, "#!/usr/bin/env bash\n" .. body)
	process.exec("chmod", { "+x", path })
	return path
end

local function agyReq(stateDir: string, scriptPath: string, over: { [string]: any }?): runner.Request
	local req: any = {
		argv = { scriptPath },
		cwd = BASE,
		env = { PATH = process.env.PATH or "/usr/bin:/bin" },
		adapter = adapters.get("agy-cli"),
		cap = 100000,
		stallSeconds = 1,
		toolSeconds = 12,
		quotaWaitSeconds = 0.4,
		stateDir = stateDir,
	}
	if over then
		for k, v in over do
			req[k] = v
		end
	end
	return req :: runner.Request
end

return t.spec("d0544 agy background-task idle is not a quota wait", function(it)
	it(
		"does not kill agy-cli as quota on background-task idle and uses toolSeconds until completion",
		function()
			cleanDir(BASE)
			local script = makeScript(
				"idle-complete.sh",
				[[
printf '%s\n' '{"event":"init","conversation_id":"conv-1"}'
echo "root agent idle; waiting for 1 background task(s) to finish" >&2
sleep 1.8
printf '%s\n' '{"event":"result","result":{"conversation_id":"conv-1","status":"SUCCESS","usage":{"input_tokens":10,"output_tokens":5}}}'
]]
			)
			local res = runner.run(agyReq(`{BASE}/s-ok`, script))
			t.expect(res.outcome).toBe("ok")
		end
	)

	it("classifies a stall during agy background-task idle as stalled at toolSeconds, not quota", function()
		cleanDir(BASE)
		local script = makeScript(
			"idle-stall.sh",
			[[
printf '%s\n' '{"event":"init","conversation_id":"conv-2"}'
echo "root agent idle; waiting for 2 background task(s) to finish" >&2
sleep 15
]]
		)
		local t0 = os.clock()
		local res = runner.run(agyReq(`{BASE}/s-stall`, script, {
			stallSeconds = 0.5,
			toolSeconds = 1.6,
			quotaWaitSeconds = 0.4,
		}))
		local dt = os.clock() - t0
		t.expect(res.outcome).toBe("stalled")
		t.expect(dt >= 1.2).toBe(true)
	end)

	it("clears agy background-task idle on next JSON progress so a later pause uses stallSeconds", function()
		cleanDir(BASE)
		local script = makeScript(
			"idle-cleared.sh",
			[[
printf '%s\n' '{"event":"init","conversation_id":"conv-3"}'
echo "root agent idle; waiting for 1 background task(s) to finish" >&2
sleep 0.2
printf '%s\n' '{"event":"step_update","step_update":{"step_index":1,"step_type":"agent_response","state":"DONE","usage":{"input_tokens":5,"output_tokens":2}}}'
sleep 15
]]
		)
		local t0 = os.clock()
		local res = runner.run(agyReq(`{BASE}/s-clear`, script, {
			stallSeconds = 1,
			toolSeconds = 12,
			quotaWaitSeconds = 0.4,
		}))
		local dt = os.clock() - t0
		t.expect(res.outcome).toBe("stalled")
		t.expect(dt < 5).toBe(true)
	end)

	it(
		"still kills agy-cli as quota when a genuine quota-waiting phrase accompanies the idle notice",
		function()
			cleanDir(BASE)
			local script = makeScript(
				"idle-plus-quota.sh",
				[[
printf '%s\n' '{"event":"init","conversation_id":"conv-4"}'
echo "root agent idle; waiting for 1 background task(s) to finish" >&2
echo "waiting for quota" >&2
sleep 15
]]
			)
			local t0 = os.clock()
			local res = runner.run(agyReq(`{BASE}/s-quota`, script, {
				stallSeconds = 12,
				toolSeconds = 20,
				quotaWaitSeconds = 0.4,
			}))
			local dt = os.clock() - t0
			t.expect(res.outcome).toBe("quota")
			t.expect(dt < 5).toBe(true)
		end
	)
end)
