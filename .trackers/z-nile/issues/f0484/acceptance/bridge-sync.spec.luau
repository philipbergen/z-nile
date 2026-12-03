--!strict
-- f0484 AC4: `zn bridge sync` re-reads non-done imported sources in bridged projects, updates bridge-drift.json,
-- approvals.json, and units.json without modifying ticket files or contract.hash, skips done tickets and unbridged
-- projects, and clears drift when the source reverts to its snapshot.
local contract = require("@znile/engine/contract")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local net = require("@lune/net")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'

local function makeDoc(id: string, raft: string, origin: string, status: string, design: string): string
	return table.concat({
		"---",
		`id: {id}`,
		"type: feature",
		`title: Sync {id}`,
		`slug: sync-{id}`,
		`raft: {raft}`,
		"depends_on: []",
		"emergent: false",
		`design: {design}`,
		"created: 2026-11-29",
		`origin: {origin}`,
		`status: {status}`,
		"---",
		"",
		`# {id}`,
		"",
		"## Problem",
		"Original problem.",
		"",
		"## Solution",
		"Original solution.",
		"",
		"## Design",
		"Original design.",
		"",
		"## Acceptance criteria",
		"- AC1: holds",
		"",
		"## Test plan",
		"- spec",
		"",
	}, "\n")
end

local function trOkEnv(
	f: trackerfix.Fixture,
	cwd: string,
	args: { string },
	env: { [string]: string }
): string
	local r = trackerfix.tr(f, cwd, args, env)
	if not r.ok then
		error(`zn {table.concat(args, " ")} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

return t.spec("f0484 zn bridge sync drift detection and approval/unit fact refresh", function(it)
	it(
		"skips unbridged projects and re-reads non-done imported sources without altering ticket files or contract.hash",
		function()
			local state = {
				linBody = "Original linear line.",
				doneHits = 0,
				unbridgedHits = 0,
			}
			local port = 0
			local stopApi = function() end
			for _ = 1, 25 do
				local candidate = math.random(35000, 59000)
				local ok, handle = pcall(net.serve, candidate, function(req: any): any
					if req.path == "/linear/graphql" then
						local raw = req.body or ""
						if string.find(raw, "ENG-DONE", 1, true) then
							state.doneHits += 1
						elseif string.find(raw, "ENG-OFF", 1, true) then
							state.unbridgedHits += 1
						end
						return {
							status = 200,
							headers = { ["Content-Type"] = "application/json" },
							body = serde.encode("json", {
								data = {
									issue = {
										id = "lin-sync-1",
										identifier = "ENG-50",
										title = "Linear Sync",
										description = state.linBody,
										labels = { nodes = {} },
										team = { key = "ENG" },
									},
								},
							}),
						}
					end
					return { status = 404, body = "not found" }
				end)
				if ok then
					local srv = handle :: net.ServeHandle
					port = candidate
					stopApi = function()
						srv.stop()
					end
					break
				end
			end
			t.expect(port > 0).toBe(true)

			local okRun, errRun = pcall(function()
				local f = trackerfix.new("f0484-bridge-sync")
				local notePath = `{f.base}/obs-sync.md`
				fs.writeFile(notePath, "# Local Sync\n\nOriginal note line.\n")

				-- Enable bridges ONLY on pickman; leave z-nile unbridged
				fs.writeFile(
					`{f.main}/pickman/.tracker/bridges.toml`,
					"[linear]\nenabled = true\n[obsidian]\nenabled = true\n"
				)

				local f1Doc = makeDoc("f0010", "", "ENG-50", "prepared-quiet-copper-falcon", "ready")
				local f1Snap = "# Linear Sync\n\nOriginal linear line.\n"
				local f2Doc = makeDoc("f0020", "", notePath, "new-quiet-copper-falcon", "draft")
				local f2Snap = "# Local Sync\n\nOriginal note line.\n"
				local f3Doc = makeDoc("f0030", "", "ENG-DONE", "done", "ready")
				local f4Doc = makeDoc("f0040", "", "ENG-OFF", "new-quiet-copper-falcon", "draft")

				local function put(rel: string, text: string)
					local parent = string.match(rel, "^(.*)/[^/]+$") :: string
					fs.writeDir(`{f.main}/{parent}`)
					fs.writeFile(`{f.main}/{rel}`, text)
				end
				put("pickman/.tracker/issues/f0010/f0010.md", f1Doc)
				put("pickman/.tracker/issues/f0010/check.sh", CHECK)
				put("pickman/.tracker/issues/f0010/origin-snapshot.md", f1Snap)
				put(
					"pickman/.tracker/issues/f0010/guesses.md",
					"# guesses\n- G1 (design, 2026-11-29): q Chose: a Why: w\n"
				)
				put("pickman/.tracker/issues/f0020/f0020.md", f2Doc)
				put("pickman/.tracker/issues/f0020/check.sh", CHECK)
				put("pickman/.tracker/issues/f0020/origin-snapshot.md", f2Snap)
				put(
					"pickman/.tracker/issues/f0020/questions.md",
					"## Q1: Scope\nKeep it?\n\n- **Yes** (cost: 0): keep\n"
				)
				put("pickman/.tracker/issues/done/f0030/f0030.md", f3Doc)
				put("pickman/.tracker/issues/done/f0030/origin-snapshot.md", "# Done\n\nBody\n")
				put("z-nile/.tracker/issues/f0040/f0040.md", f4Doc)
				put("z-nile/.tracker/issues/f0040/check.sh", CHECK)
				put("z-nile/.tracker/issues/f0040/origin-snapshot.md", "# Off\n\nBody\n")

				fixture.git(f.main, { "add", "-A" })
				fixture.git(f.main, { "commit", "-q", "-m", "seed bridge sync tickets" })
				fixture.git(f.main, { "push", "-q", "origin", "HEAD:main" })

				local hashBefore = contract.hash(
					contract.build(
						f1Doc,
						CHECK,
						{},
						"# guesses\n- G1 (design, 2026-11-29): q Chose: a Why: w\n"
					) :: contract.Parts
				)
				local liveDir = `{f.base}/live-state`
				fs.writeDir(liveDir)
				local env = {
					ZN_LINEAR_API_URL = `http://127.0.0.1:{port}/linear/graphql`,
					LINEAR_API_KEY = "lin-token",
					ZN_LIVE_DIR = liveDir,
					ZN_LIVE = "",
				}

				-- 1. Mutate Linear ENG-50 and local Obsidian note
				state.linBody = "Updated linear scope line."
				fs.writeFile(notePath, "# Local Sync\n\nUpdated note line.\n")

				trOkEnv(f, f.main, { "bridge", "sync" }, env)

				-- Unbridged project (z-nile) and done ticket (f0030) were never read
				t.expect(state.unbridgedHits).toBe(0)
				t.expect(state.doneHits).toBe(0)

				-- Ticket files and contract hash are byte-for-byte unchanged
				t.expect(fs.readFile(`{f.main}/pickman/.tracker/issues/f0010/f0010.md`)).toBe(f1Doc)
				t.expect(fs.readFile(`{f.main}/pickman/.tracker/issues/f0010/origin-snapshot.md`))
					.toBe(f1Snap)
				t.expect(fixture.git(f.main, { "status", "--porcelain" })).toBe("")
				local hashAfter = contract.hash(
					contract.build(
						fs.readFile(`{f.main}/pickman/.tracker/issues/f0010/f0010.md`),
						fs.readFile(`{f.main}/pickman/.tracker/issues/f0010/check.sh`),
						{},
						fs.readFile(`{f.main}/pickman/.tracker/issues/f0010/guesses.md`)
					) :: contract.Parts
				)
				t.expect(hashAfter).toBe(hashBefore)

				-- Drift cache recorded f0010 & f0020 diffs, not f0030 or f0040
				local driftPath = `{f.main}/` .. "." .. "cache/bridge/bridge-drift.json"
				t.expect(fs.isFile(driftPath)).toBe(true)
				local drift = serde.decode("json", fs.readFile(driftPath))
				t.expect(
					drift.f0010 ~= nil
						and string.find(drift.f0010.diff, "+Updated linear scope line.", 1, true) ~= nil
				).toBe(true)
				t.expect(
					drift.f0020 ~= nil
						and string.find(drift.f0020.diff, "+Updated note line.", 1, true) ~= nil
				)
					.toBe(true)
				t.expect(drift.f0030).toBe(nil)
				t.expect(drift.f0040).toBe(nil)

				-- approvals.json and units.json both carry source_change even though contract.hash did not change
				t.expect(fs.isFile(`{liveDir}/approvals.json`)).toBe(true)
				local ap = serde.decode("json", fs.readFile(`{liveDir}/approvals.json`))
				local foundF1, foundF2 = false, false
				for _, th in (ap.themes or {}) do
					for _, rf in (th.rafts or {}) do
						for _, tk in (rf.tickets or {}) do
							if
								tk.id == "f0010"
								and tk.source_change
								and tk.source_change.origin == "ENG-50"
							then
								foundF1 = string.find(
									tk.source_change.diff,
									"+Updated linear scope line.",
									1,
									true
								) ~= nil
							end
						end
					end
				end
				for _, q in (ap.questions or {}) do
					if q.id == "f0020" and q.source_change and q.source_change.origin == notePath then
						foundF2 = string.find(q.source_change.diff, "+Updated note line.", 1, true) ~= nil
					end
				end
				t.expect(foundF1).toBe(true)
				t.expect(foundF2).toBe(true)

				t.expect(fs.isFile(`{liveDir}/units.json`)).toBe(true)
				local un = serde.decode("json", fs.readFile(`{liveDir}/units.json`))
				local unitF1 = false
				for _, u in (un.units or {}) do
					if u.id == "f0010" and u.source_change and u.source_change.origin == "ENG-50" then
						unitF1 = true
					end
				end
				t.expect(unitF1).toBe(true)

				-- 2. Revert local note back to snapshot and sync: clears f0020 drift
				fs.writeFile(notePath, "# Local Sync\n\nOriginal note line.\n")
				trOkEnv(f, f.main, { "bridge", "sync" }, env)
				local driftAfter = serde.decode("json", fs.readFile(driftPath))
				t.expect(driftAfter.f0020).toBe(nil)
				t.expect(driftAfter.f0010 ~= nil).toBe(true)
			end)
			stopApi()
			if not okRun then
				error(errRun, 0)
			end
		end
	)
end)
