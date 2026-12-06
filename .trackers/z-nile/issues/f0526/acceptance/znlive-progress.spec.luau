--!strict
-- f0526 AC5-AC7: Go znlive ANTIGRAVITY_CONVERSATION_ID session registration, progress op
-- (validation, snapshot persistence, gone pruning), non-autostarting session op, and term renderer.
-- Requires only @lune/* and @tests/lib/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function ownPid(): string
	local r = process.exec("sh", { "-c", "echo $PPID" })
	t.assert(r.ok, "could not read pid")
	return trim(r.stdout)
end

return t.spec("f0526: znlive ANTIGRAVITY_CONVERSATION_ID, progress, session, and term", function(it)
	it(
		"register records ANTIGRAVITY_CONVERSATION_ID and session joins worker, claim, and progress",
		function()
			live.with("f0526-live-join", nil, function(l)
				local pid = ownPid()
				local reg = l:znRaw({
					"register",
					"--cli",
					"agy",
					"--pid",
					pid,
					"--mode",
					"session",
					"--idle-exit",
					"20",
					"--tick-every",
					"0.3",
				}, nil, { ANTIGRAVITY_CONVERSATION_ID = "conv-join-1" })
				t.assert(reg.ok, `register failed: {reg.stderr}`)
				local wid = (serde.decode("json", reg.stdout) :: any).worker :: string

				local cl = l:zn({
					"claim",
					"--worker",
					wid,
					"--unit",
					"R0243",
					"--activity",
					"implement",
					"--step",
					"R0243/1/f0526",
				})
				t.assert(cl.ok, `claim failed: {cl.stderr}`)

				local pr = l:zn({
					"progress",
					"--session",
					"conv-join-1",
					"--skill",
					"z-work",
					"--unit",
					"R0243",
					"--status",
					"working",
					"--done",
					"Claim R0243",
					"--now",
					"Implement f0526",
					"--next",
					"Run final review",
					"--done-count",
					"1",
					"--total",
					"4",
				})
				t.assert(pr.ok, `progress failed: {pr.stderr}`)

				local sess = l:zn({ "session", "--session", "conv-join-1" })
				t.assert(sess.ok, `session failed: {sess.stderr}`)
				local data = serde.decode("json", sess.stdout) :: any
				t.expect(data.ok).toBe(true)
				t.expect(data.worker.session).toBe("conv-join-1")
				t.expect(data.claim.unit).toBe("R0243")
				t.expect(data.progress.now).toBe("Implement f0526")
				t.expect(data.progress.done_count).toBe(1)
				t.expect(data.progress.total).toBe(4)

				-- Another session sees neither this worker nor this progress.
				local other = l:zn({ "session", "--session", "conv-other-2" })
				t.assert(other.ok, `other session failed: {other.stderr}`)
				local otherData = serde.decode("json", other.stdout) :: any
				t.expect(otherData.worker).toBe(nil)
				t.expect(otherData.progress).toBe(nil)
			end)
		end
	)

	it("progress validates inputs, persists across Snapshot restore, and prunes on worker gone", function()
		live.with("f0526-live-persist", nil, function(l)
			local pid = ownPid()
			local reg = l:znRaw({
				"register",
				"--cli",
				"agy",
				"--pid",
				pid,
				"--mode",
				"session",
				"--idle-exit",
				"20",
				"--tick-every",
				"0.3",
			}, nil, { ANTIGRAVITY_CONVERSATION_ID = "conv-persist-1" })
			t.assert(reg.ok, `register failed: {reg.stderr}`)
			local wid = (serde.decode("json", reg.stdout) :: any).worker :: string

			-- Invalid inputs refused.
			local badStatus = l:zn({
				"progress",
				"--session",
				"conv-persist-1",
				"--status",
				"bogus",
			})
			t.expect(badStatus.ok).toBe(false)

			local badCount = l:zn({
				"progress",
				"--session",
				"conv-persist-1",
				"--done-count",
				"5",
				"--total",
				"3",
			})
			t.expect(badCount.ok).toBe(false)

			local okProg = l:zn({
				"progress",
				"--session",
				"conv-persist-1",
				"--status",
				"waiting",
				"--done",
				"Write design",
				"--now",
				"Await approval",
				"--next",
				"Land PR",
				"--done-count",
				"3",
				"--total",
				"4",
			})
			t.assert(okProg.ok, `progress failed: {okProg.stderr}`)

			-- Shutdown writes snapshot; restart restores progress.
			local shut = l:znRaw({ "shutdown" })
			t.assert(shut.ok, `shutdown failed: {shut.stderr}`)
			local beat = l:zn({ "beat", "--worker", wid })
			t.assert(beat.ok, `restart beat failed: {beat.stderr}`)
			local after = l:zn({ "session", "--session", "conv-persist-1" })
			t.assert(after.ok, `session after restart failed: {after.stderr}`)
			local data = serde.decode("json", after.stdout) :: any
			t.expect(data.progress.now).toBe("Await approval")
			t.expect(data.progress.status).toBe("waiting")

			-- Worker gone prunes its session progress.
			local gone = l:zn({ "gone", "--worker", wid })
			t.assert(gone.ok, `gone failed: {gone.stderr}`)
			local pruned = l:zn({ "session", "--session", "conv-persist-1" })
			t.assert(pruned.ok, `session after gone failed: {pruned.stderr}`)
			local prunedData = serde.decode("json", pruned.stdout) :: any
			t.expect(prunedData.progress).toBe(nil)
		end)
	end)

	it(
		"session and term never start a stopped daemon and term renders title, statusline, and fallbacks",
		function()
			live.with("f0526-live-term", nil, function(l)
				-- With daemon not started, session exits 3 and starts no daemon.
				local stopped = l:znRaw({ "session", "--session", "conv-term-1" })
				t.expect(stopped.code).toBe(3)
				t.expect(#l:pids()).toBe(0)

				-- term with daemon stopped exits 0 with one-line fallback and starts no daemon.
				local payload = serde.encode("json", {
					conversation_id = "conv-term-1",
					agent_state = "working",
					workspace = { current_dir = l.repo },
				})
				local fb = fixture.exec(
					l.repo,
					l.bin,
					{ "term", "--mode", "statusline" },
					{ env = l.env, stdin = payload }
				)
				t.expect(fb.code).toBe(0)
				t.assert(
					has(trim(fb.stdout), "repo") and has(trim(fb.stdout), "working"),
					`bad fallback: {fb.stdout}`
				)
				t.expect(#l:pids()).toBe(0)

				-- Start daemon via progress and verify title + statusline rendering.
				local pr = l:zn({
					"progress",
					"--session",
					"conv-term-1",
					"--unit",
					"R0243",
					"--status",
					"working",
					"--done",
					"Claim R0243",
					"--now",
					"Implement f0526",
					"--next",
					"Final review",
					"--done-count",
					"2",
					"--total",
					"5",
				})
				t.assert(pr.ok, `progress failed: {pr.stderr}`)

				local titleRes = fixture.exec(
					l.repo,
					l.bin,
					{ "term", "--mode", "title" },
					{ env = l.env, stdin = payload }
				)
				t.expect(titleRes.code).toBe(0)
				local titleOut = trim(titleRes.stdout)
				t.assert(
					has(titleOut, "R0243") and has(titleOut, "2/5") and has(titleOut, "Implement f0526"),
					`bad title: {titleOut}`
				)

				local barRes = fixture.exec(
					l.repo,
					l.bin,
					{ "term", "--mode", "statusline" },
					{ env = l.env, stdin = payload }
				)
				t.expect(barRes.code).toBe(0)
				local barOut = trim(barRes.stdout)
				t.assert(
					has(barOut, "R0243")
						and has(barOut, "Done: Claim R0243")
						and has(barOut, "Now: Implement f0526")
						and has(barOut, "Next: Final review"),
					`bad statusline: {barOut}`
				)
			end)
		end
	)
end)
