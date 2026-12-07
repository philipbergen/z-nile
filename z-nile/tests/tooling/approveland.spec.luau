--!strict
-- Unit specs for f0512: approveland.decide and work.forRaft / unnamed work.decide stage transitions.
local approveland = require("@znile/engine/approveland")
local t = require("@tests/lib/t")
local work = require("@znile/engine/work")

local function readyFact(): approveland.LandFact
	return {
		active = true,
		raftId = "R0010",
		allApproved = true,
		hasOpenRework = false,
		cleanTree = true,
		onTopLayer = true,
		reviewOk = true,
		traceOk = true,
		layersFinished = true,
		onUnlanded = false,
		deferDone = false,
	}
end

local function reviewedRaft(overrides: { [string]: any }?): work.RaftFact
	local base: { [string]: any } = {
		id = "R0010",
		title = "Demo",
		where = "active",
		status = "active",
		designReady = true,
		depsMet = true,
		questions = false,
		issues = { "c0010" },
		layers = {
			{
				position = 1,
				issue = "c0010",
				name = "R0010/1/c0010",
				commits = 1,
				onlyStart = false,
				finished = true,
			},
		},
		holder = "alice",
		since = "2026-12-06",
		stacked = true,
		finalReview = "approved",
		trace = true,
		traceOk = true,
		root = ".trackers/z-nile",
		lands = true,
		unapproved = { "c0010 (no approval)" },
		staged = false,
		dispatched = false,
	}
	if overrides then
		for k, v in overrides do
			base[k] = v
		end
	end
	return base :: any
end

return t.spec("f0512 approveland and work stage transitions", function(it)
	it(
		"approveland.decide returns land=true only when every precondition holds and names the first unmet precondition otherwise",
		function()
			local ok = approveland.decide(readyFact())
			t.expect(ok.land).toBe(true)
			t.expect(ok.why).toBe(nil)

			local cases: { { patch: { [string]: any }, needle: string } } = {
				{ patch = { active = false }, needle = "active" },
				{ patch = { raftId = "" }, needle = "raft" },
				{ patch = { deferDone = true }, needle = "defer" },
				{ patch = { allApproved = false }, needle = "approv" },
				{ patch = { hasOpenRework = true }, needle = "rework" },
				{ patch = { cleanTree = false }, needle = "clean" },
				{ patch = { onTopLayer = false }, needle = "top layer" },
				{ patch = { reviewOk = false }, needle = "review" },
				{ patch = { traceOk = false }, needle = "trace" },
				{ patch = { layersFinished = false }, needle = "finish" },
				{ patch = { onUnlanded = true }, needle = "unlanded" },
			}
			for _, c in cases do
				local f: { [string]: any } = readyFact() :: any
				for k, v in c.patch do
					f[k] = v
				end
				local d = approveland.decide(f :: any)
				t.expect(d.land).toBe(false)
				t.expect(
					d.why ~= nil and string.find(string.lower(d.why :: string), c.needle, 1, true) ~= nil
				)
					.toBe(true)
			end
		end
	)

	it(
		"work.forRaft and unnamed work.decide resume held unstaged rafts with stage before wait and emit wait under ZN_DISPATCH when staged",
		function()
			-- 1. Unstaged reviewed raft with unapproved member -> stage before wait
			local rUnstaged = reviewedRaft({ staged = false, unapproved = { "c0010 (no approval)" } })
			local dStage = work.forRaft(rUnstaged)
			t.expect(dStage.action).toBe("stage")
			t.expect(string.find(dStage.why, "./zn done R0010 --stage", 1, true) ~= nil).toBe(true)

			-- 2. Staged reviewed raft with unapproved member -> wait asking for ./zn approve
			local rStaged = reviewedRaft({ staged = true, unapproved = { "c0010 (no approval)" } })
			local dWait = work.forRaft(rStaged)
			t.expect(dWait.action).toBe("wait")
			t.expect(string.find(dWait.why, "./zn approve c0010", 1, true) ~= nil).toBe(true)

			-- 3. Dispatched worker on an already-approved raft: unstaged -> stage; staged -> wait (no done under ZN_DISPATCH)
			local rDispUnstaged = reviewedRaft({ staged = false, dispatched = true, unapproved = {} })
			t.expect(work.forRaft(rDispUnstaged).action).toBe("stage")
			local rDispStaged = reviewedRaft({ staged = true, dispatched = true, unapproved = {} })
			local dDispWait = work.forRaft(rDispStaged)
			t.expect(dDispWait.action).toBe("wait")
			t.expect(string.find(dDispWait.why, "./zn done R0010", 1, true) ~= nil).toBe(true)

			-- 4. Interactive (non-dispatched) on an approved raft still returns done regardless of staged
			local rInteractive = reviewedRaft({ staged = false, dispatched = false, unapproved = {} })
			t.expect(work.forRaft(rInteractive).action).toBe("done")

			-- 5. Built on an unlanded raft -> waits on dependency rather than staging prematurely
			local rOnUnlanded =
				reviewedRaft({ staged = false, on = "R0009", onLanded = false, unapproved = {} })
			t.expect(work.forRaft(rOnUnlanded).action).toBe("wait")

			-- 6. Backward compatibility: nil staged preserves existing wait behavior for legacy unit specs
			local rLegacy = reviewedRaft({ unapproved = { "c0010 (no approval)" } })
			rLegacy.staged = nil
			rLegacy.dispatched = nil
			t.expect(work.forRaft(rLegacy).action).toBe("wait")

			-- 7. Unnamed Tier 1 work.decide resumes a held unstaged active raft with action "stage"
			local picked = work.decide({
				author = "alice",
				session = "sess-1",
				held = "R0010",
				rafts = { rUnstaged },
				issues = {},
			})
			t.expect(picked.raft).toBe("R0010")
			t.expect(picked.action).toBe("stage")
		end
	)
end)
