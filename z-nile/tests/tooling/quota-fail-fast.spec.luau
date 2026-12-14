--!strict
-- d0519 unit & process spec: runner.QUOTA_WAIT_SECONDS == 60, fast quota kill under open tools and
-- repeated WAITING lines/stderr, all-adapter progress clearing vs non-progress preservation,
-- and removal of stale measure.txt before spawning.
-- Fixture under .cache/d0519-runner-unit.
local adapters = require("@znile/engine/adapters")
local fs = require("@lune/fs")
local process = require("@lune/process")
local runner = require("@znile/engine/runner")
local t = require("@tests/lib/t")

local HOME_DIR = process.cwd
local BASE = `{HOME_DIR}/.cache/d0519-runner-unit`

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

local function baseReq(
	stateDir: string,
	scriptPath: string,
	adapterName: string,
	over: { [string]: any }?
): runner.Request
	local req: any = {
		argv = { scriptPath },
		cwd = BASE,
		env = { PATH = process.env.PATH or "/usr/bin:/bin" },
		adapter = adapters.get(adapterName),
		cap = 100000,
		stallSeconds = 12,
		toolSeconds = 20,
		quotaWaitSeconds = 0.5,
		stateDir = stateDir,
	}
	if over then
		for k, v in over do
			req[k] = v
		end
	end
	return req :: runner.Request
end

return t.spec("d0519 quota fail-fast and measure.txt clear", function(it)
	it("runner.QUOTA_WAIT_SECONDS is 60 and kills on WAITING before stallSeconds or toolSeconds", function()
		t.expect(runner.QUOTA_WAIT_SECONDS).toBe(60)
		cleanDir(BASE)
		-- Open a tool call in agy-cli so limit == toolSeconds (20s), then emit a WAITING line and sleep.
		-- With quotaWaitSeconds = 0.5s, runner.run must kill with outcome="quota" well before 20s.
		local stateDir = `{BASE}/s-fast`
		local script = makeScript(
			"fast-quota.sh",
			[[
printf '%s\n' '{"event":"step_update","step_update":{"step_index":1,"step_type":"tool","state":"ACTIVE","tool_name":"run_command"}}'
sleep 0.1
echo "waiting for quota" >&2
sleep 15
]]
		)
		local t0 = os.clock()
		local res = runner.run(baseReq(stateDir, script, "agy-cli"))
		local dt = os.clock() - t0
		t.expect(res.outcome).toBe("quota")
		t.expect(string.find(res.detail, "waiting for", 1, true) ~= nil).toBe(true)
		t.expect(dt < 6).toBe(true)
	end)

	it("repeated WAITING lines or stderr chunks do not reset the quota-wait timer", function()
		cleanDir(BASE)
		local stateDir = `{BASE}/s-repeat`
		-- Emits a WAITING line every 0.15s on stdout + stderr (resetting quiet), never emitting JSON progress.
		-- Must still kill with outcome="quota" around quotaWaitSeconds (0.6s), well under stallSeconds (12s).
		local script = makeScript(
			"repeat-wait.sh",
			[[
for i in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30; do
  echo "waiting for quota attempt $i"
  echo "retrying in 5s" >&2
  sleep 0.15
done
]]
		)
		local t0 = os.clock()
		local res = runner.run(baseReq(stateDir, script, "agy-cli", { quotaWaitSeconds = 0.6 }))
		local dt = os.clock() - t0
		t.expect(res.outcome).toBe("quota")
		t.expect(dt < 6).toBe(true)
	end)

	it("real JSON progress clears cliText and stderrTail while non-progress keeps WAITING", function()
		local cases = {
			{
				name = "claude-cli",
				progress = '{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":5,"output_tokens":3},"content":[{"type":"text","text":"ok"}]}}',
				nonProgress = {
					"59s remaining",
					'{"type":"system","message":"API 529 overloaded"}',
					'{"event":"system","message":"connection busy"}',
					'{"type":"rate_limit_event","rate_limit_info":{"status":"allowed_warning"}}',
					'{"type":"rate_limit_event"}',
					'{"event":"rate_limit_event","status":"warning"}',
					'{"type":"result","is_error":true,"subtype":"error","result":""}',
					'{"type":"result","is_error":true,"result":"temporary failure"}',
				},
			},
			{
				name = "agy-cli",
				progress = '{"event":"step_update","step_update":{"step_index":2,"step_type":"agent_response","state":"DONE","usage":{"input_tokens":5,"output_tokens":3}}}',
				nonProgress = {
					"59s remaining",
					'{"type":"system","message":"API 529 overloaded"}',
					'{"event":"system","message":"connection busy"}',
					'{"event":"rate_limit_event","status":"warning"}',
					'{"event":"result","result":{"status":"ERROR","error":"failed"}}',
					'{"event":"error","message":"temporary"}',
				},
			},
			{
				name = "grok-cli",
				progress = '{"type":"usage","usage":{"input_tokens":5,"output_tokens":3}}',
				nonProgress = {
					"59s remaining",
					'{"type":"system","message":"API 529 overloaded"}',
					'{"type":"rate_limit_event"}',
					'{"type":"error","message":"temporary"}',
				},
			},
			{
				name = "kimi-cli",
				progress = '{"type":"usage.record","usage":{"inputOther":5,"inputCacheCreation":0,"output":3}}',
				nonProgress = {
					"59s remaining",
					'{"type":"system","message":"API 529 overloaded"}',
					'{"type":"rate_limit_event"}',
					'{"type":"error","message":"temporary"}',
				},
			},
			{
				name = "cursor-cli",
				progress = '{"type":"assistant","model_call_id":"c1","message":{"content":[{"type":"text","text":"ok"}]}}',
				nonProgress = {
					"59s remaining",
					'{"type":"system","message":"API 529 overloaded"}',
					'{"type":"rate_limit_event"}',
					'{"type":"result","is_error":true,"result":"temporary"}',
					'{"type":"result","subtype":"error"}',
				},
			},
		}
		for _, c in cases do
			local ad = adapters.get(c.name)
			local acc: any = adapters.newAcc()
			t.expect(acc.progress).toBe(0)
			ad.feed(acc, "waiting for quota")
			t.expect(acc.cliText).toBe("waiting for quota")
			t.expect(acc.progress).toBe(0)
			-- Non-progress lines/events must NOT advance acc.progress or lose prior WAITING cliText
			for _, np in c.nonProgress do
				ad.feed(acc, np)
				t.expect(acc.progress).toBe(0)
				t.expect(adapters.mentions(acc.cliText, adapters.WAITING)).toBe("waiting for")
			end
			-- Real progress JSON event clears cliText and increments acc.progress
			ad.feed(acc, c.progress)
			t.expect(acc.cliText).toBe("")
			t.expect(acc.progress).toBe(1)
		end
		-- End-to-end in runner.run: WAITING on stderr followed by progress JSON clears stderrTail
		-- so a subsequent quiet pause past stallSeconds classifies as "stalled", not "quota".
		cleanDir(BASE)
		local stateDir = `{BASE}/s-clear`
		local script = makeScript(
			"clear-stderr.sh",
			[[
echo "retrying in 10s" >&2
sleep 0.1
printf '%s\n' '{"event":"step_update","step_update":{"step_index":1,"step_type":"agent_response","state":"DONE","usage":{"input_tokens":5,"output_tokens":2}}}'
sleep 10
]]
		)
		local res =
			runner.run(baseReq(stateDir, script, "agy-cli", { stallSeconds = 1.5, quotaWaitSeconds = 0.5 }))
		t.expect(res.outcome).toBe("stalled")
	end)

	it("an empty claude error result without a subtype keeps the plain failure reason", function()
		local acc: any = adapters.newAcc()
		adapters.get("claude-cli").feed(acc, '{"type":"result","is_error":true,"result":""}')
		local _, reason = adapters.finish(acc, false, "", "claude-cli")
		t.expect(reason).toBe("claude-cli failed")
	end)

	it("non-WAITING stdout lines system notices and >4KB stderr do not reset quota timer", function()
		cleanDir(BASE)
		local stdoutNonJson = makeScript(
			"nonjson-followup.sh",
			[[
printf 'waiting for quota\n59s remaining\n'
sleep 0.15
echo "58s remaining"
sleep 10
]]
		)
		local r1 = runner.run(
			baseReq(
				`{BASE}/s-nonjson`,
				stdoutNonJson,
				"agy-cli",
				{ stallSeconds = 12, quotaWaitSeconds = 0.4 }
			)
		)
		t.expect(r1.outcome).toBe("quota")

		local systemNotice = makeScript(
			"system-followup.sh",
			[[
echo "waiting for quota"
sleep 0.15
printf '%s\n' '{"type":"system","message":"API 529 overloaded"}'
sleep 10
]]
		)
		local r2 = runner.run(
			baseReq(`{BASE}/s-system`, systemNotice, "agy-cli", { stallSeconds = 12, quotaWaitSeconds = 0.4 })
		)
		t.expect(r2.outcome).toBe("quota")

		local stderrFlood = makeScript(
			"stderr-flood.sh",
			[[
echo "waiting for quota" >&2
sleep 0.15
head -c 4200 /dev/zero | tr '\0' '.' >&2
echo "" >&2
sleep 10
]]
		)
		local r3 = runner.run(
			baseReq(
				`{BASE}/s-stderr-flood`,
				stderrFlood,
				"agy-cli",
				{ stallSeconds = 12, quotaWaitSeconds = 0.4 }
			)
		)
		t.expect(r3.outcome).toBe("quota")
	end)

	it("progress in feedLine resets quotaWait across back-to-back WAITING pauses", function()
		cleanDir(BASE)
		local stateDir = `{BASE}/s-reset-wait`
		-- Two 0.65s WAITING windows separated by progress+WAITING in one stdout write.
		-- With quotaWaitSeconds = 1.0s: without quotaWait=0 in feedLine, 0.65+0.65=1.30s kills as "quota".
		-- With quotaWait=0 in feedLine, each window stays under 1.0s and the run finishes "ok".
		local script = makeScript(
			"reset-wait.sh",
			[[
echo "waiting for quota"
sleep 0.65
printf '%s\n%s\n' '{"event":"step_update","step_update":{"step_index":1,"step_type":"agent_response","state":"DONE","usage":{"input_tokens":5,"output_tokens":2}}}' 'waiting for quota'
sleep 0.65
printf '%s\n' '{"event":"result","result":{"status":"SUCCESS","usage":{"input_tokens":5,"output_tokens":2}}}'
]]
		)
		local res = runner.run(
			baseReq(
				stateDir,
				script,
				"agy-cli",
				{ stallSeconds = 12, toolSeconds = 20, quotaWaitSeconds = 1.0 }
			)
		)
		t.expect(res.outcome).toBe("ok")
	end)

	it("runner.run removes stale measure.txt before spawning", function()
		cleanDir(BASE)
		local stateDir = `{BASE}/s-measure`
		fs.writeDir(stateDir)
		fs.writeFile(`{stateDir}/measure.txt`, "wall=9999.123\ncpu=8888.456\n")
		local script = makeScript(
			"stale-measure.sh",
			[[
echo "waiting for quota" >&2
sleep 15
]]
		)
		local res = runner.run(baseReq(stateDir, script, "agy-cli", { quotaWaitSeconds = 0.4 }))
		t.expect(res.outcome).toBe("quota")
		t.expect(res.wall).toBe(nil)
		t.expect(res.cpu).toBe(nil)
	end)

	it("d0544: agy-cli background-task idle followed by >4096 bytes of stderr still completes ok", function()
		cleanDir(BASE)
		local stateDir = `{BASE}/s-agy-4kb`
		local script = makeScript(
			"agy-idle-4kb.sh",
			[[
printf '%s\n' '{"event":"init","conversation_id":"conv-4kb"}'
echo "root agent idle; waiting for 1 background task(s) to finish" >&2
python3 -c 'print("ordinary stderr line " * 250)' >&2
sleep 0.7
printf '%s\n' '{"event":"result","result":{"conversation_id":"conv-4kb","status":"SUCCESS","usage":{"input_tokens":5,"output_tokens":2}}}'
]]
		)
		local res = runner.run(
			baseReq(
				stateDir,
				script,
				"agy-cli",
				{ stallSeconds = 12, toolSeconds = 20, quotaWaitSeconds = 0.3 }
			)
		)
		t.expect(res.outcome).toBe("ok")
	end)

	it("d0544: agy-cli background-task idle split across stderr chunks still completes ok", function()
		cleanDir(BASE)
		local stateDir = `{BASE}/s-agy-split`
		local script = makeScript(
			"agy-idle-split.sh",
			[[
printf '%s\n' '{"event":"init","conversation_id":"conv-split"}'
printf '%s' 'root agent idle; waiting for ' >&2
sleep 0.5
printf '%s\n' '1 background task(s) to finish' >&2
sleep 0.5
printf '%s\n' '{"event":"result","result":{"conversation_id":"conv-split","status":"SUCCESS","usage":{"input_tokens":5,"output_tokens":2}}}'
]]
		)
		local res = runner.run(
			baseReq(
				stateDir,
				script,
				"agy-cli",
				{ stallSeconds = 12, toolSeconds = 20, quotaWaitSeconds = 0.25 }
			)
		)
		t.expect(res.outcome).toBe("ok")
	end)

	it("d0544: agy-cli unterminated waiting for quota on stderr still kills as quota", function()
		cleanDir(BASE)
		local stateDir = `{BASE}/s-agy-unterm`
		local script = makeScript(
			"agy-unterm-quota.sh",
			[[
printf '%s' 'waiting for quota' >&2
sleep 15
]]
		)
		local t0 = os.clock()
		local res = runner.run(
			baseReq(
				stateDir,
				script,
				"agy-cli",
				{ stallSeconds = 12, toolSeconds = 20, quotaWaitSeconds = 0.4 }
			)
		)
		local dt = os.clock() - t0
		t.expect(res.outcome).toBe("quota")
		t.expect(dt < 5).toBe(true)
	end)

	it("d0544: non-agy-cli runtimes do not strip idle phrase and near-miss phrases do not match", function()
		local acc = adapters.newAcc()
		local line = "root agent idle; waiting for 1 background task(s) to finish"
		t.expect(adapters.noteStderr(acc, "claude-cli", line)).toBe(line)
		t.expect(acc.backgroundIdle).toBe(false)

		t.expect(adapters.isAgyBackgroundIdle("root agent idle; waiting for 1 background task(s) to finish"))
			.toBe(true)
		t.expect(adapters.isAgyBackgroundIdle("root agent idle; waiting for 1 background task to finish"))
			.toBe(true)
		t.expect(adapters.isAgyBackgroundIdle("root agent idle; waiting for 3 background tasks to finish"))
			.toBe(true)
		t.expect(
			adapters.isAgyBackgroundIdle("  Root Agent Idle; Waiting For 2 Background Task(s) To Finish  ")
		)
			.toBe(true)

		t.expect(adapters.isAgyBackgroundIdle("root agent idle; waiting for quota")).toBe(false)
		t.expect(
			adapters.isAgyBackgroundIdle(
				"root agent idle; waiting for 1 background task(s) to finish; waiting for quota"
			)
		).toBe(false)

		t.expect(adapters.isAgyBackgroundIdlePrefix("root agent idle; waiting for ")).toBe(true)
		t.expect(adapters.isAgyBackgroundIdlePrefix("root agent idle; waiting for 2 background")).toBe(true)
		t.expect(adapters.isAgyBackgroundIdlePrefix("root agent idle; waiting for quota")).toBe(false)
		t.expect(adapters.isAgyBackgroundIdlePrefix("waiting for quota")).toBe(false)
	end)
end)
