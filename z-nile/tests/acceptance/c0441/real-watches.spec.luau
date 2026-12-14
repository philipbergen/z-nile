--!strict
-- c0441 AC6: real repository watch files pass watch-check, every cmd/<name>.luau watch entry exists,
-- whole-engine scanners and text-reading specs stay connected to their engine modules, and editing a
-- single command module selects only specs exercising or reading it (by rule, not hard-coded count caps).
-- Requires only @tests/lib/* and @lune/* (z-design rule for z-nile acceptance specs).
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ACC = "z-nile/tests/" .. "acceptance/"

local function affectedFor(path: string): { string }
	local r = process.exec("lune", { "run", "z-nile/affected", "--", path }, { cwd = TOP })
	if not r.ok then
		error(`affected failed for {path}: {r.stderr}`)
	end
	local out: { string } = {}
	for line in string.gmatch(r.stdout, "[^\n]+") do
		if line ~= "" then
			table.insert(out, line)
		end
	end
	return out
end

local function contains(list: { string }, value: string): boolean
	return table.find(list, value) ~= nil
end

return t.spec("c0441 real repository watch map selectivity after main.luau split", function(it)
	it("watch-check passes cleanly on the repository", function()
		local r = process.exec("lune", { "run", "z-nile/watch-check" }, { cwd = TOP })
		t.expect(r.ok).toBe(true)
		t.expect(r.stderr).toBe("")
	end)

	it(
		"editing one command module selects its own specs and whole-engine guards while excluding unrelated commands",
		function()
			local c0067 = renamed.id("c0067")
			local c0074 = renamed.id("c0074")
			local c0077 = renamed.id("c0077")
			local c0081 = renamed.id("c0081")
			local c0111 = renamed.id("c0111")
			local c0115 = renamed.id("c0115")
			local c0118 = renamed.id("c0118")
			local c0322 = renamed.id("c0322")
			local c0466 = renamed.id("c0466")
			local f0472 = renamed.id("f0472")

			local lessonsSpec = `{ACC}{c0111}/lessons-cli.spec.luau`
			local readySpec = `{ACC}{c0067}/ready.spec.luau`
			local doneSpec = `{ACC}{c0074}/done-gate.spec.luau`
			local freezeSpec = `{ACC}{c0115}/freeze.spec.luau`
			local metricsSpec = `{ACC}{c0118}/metrics.spec.luau`
			local c0322Wiring = `{ACC}{c0322}/wiring.spec.luau`
			local c0466Wiring = `{ACC}{c0466}/wiring.spec.luau`
			local salvageSpec = `{ACC}{f0472}/happy.spec.luau`
			local cachePathsSpec = `{ACC}{c0077}/cache-paths.spec.luau`
			local publishGuardSpec = `{ACC}{c0081}/publish-guard.spec.luau`
			local boardSpec = "z-nile/tests/tooling/board.spec.luau"
			local trackerGuarded = "z-nile/tests/tooling/tracker-guarded.spec.luau"
			local repoFence = "z-nile/tests/tooling/repo-fence.spec.luau"
			local reworkShipped = "z-nile/tests/tooling/rework-shipped.spec.luau"
			local localLimitSpec = "z-nile/tests/tooling/locallimit.spec.luau"
			local gateQueueSpec = "z-nile/tests/tooling/gatequeue.spec.luau"

			-- Backtick text-reading spec stays connected to main.luau (F1)
			local forMain = affectedFor("z-nile/engine/main.luau")
			t.expect(contains(forMain, trackerGuarded)).toBe(true)

			-- Single-command edits select their own specs + whole-engine guards, exclude unrelated commands,
			-- and stay strictly narrower than main.luau by more than 2x (F1 + F2)
			local forLessons = affectedFor("z-nile/engine/cmd/lessons.luau")
			t.expect(contains(forLessons, lessonsSpec)).toBe(true)
			t.expect(contains(forLessons, repoFence)).toBe(true)
			t.expect(contains(forLessons, cachePathsSpec)).toBe(true)
			t.expect(contains(forLessons, publishGuardSpec)).toBe(true)
			t.expect(contains(forLessons, readySpec)).toBe(false)
			t.expect(contains(forLessons, boardSpec)).toBe(false)
			t.expect(contains(forLessons, salvageSpec)).toBe(false)
			t.expect(contains(forLessons, reworkShipped)).toBe(false)
			t.expect(contains(forLessons, localLimitSpec)).toBe(false)
			t.expect(contains(forLessons, gateQueueSpec)).toBe(false)
			t.expect(#forLessons * 2 < #forMain).toBe(true)

			local forBoard = affectedFor("z-nile/engine/cmd/board.luau")
			t.expect(contains(forBoard, boardSpec)).toBe(true)
			-- c0067/ready.spec.luau invokes `./zn board -O --out ...` via tr(...)
			t.expect(contains(forBoard, readySpec)).toBe(true)
			t.expect(contains(forBoard, lessonsSpec)).toBe(false)
			t.expect(contains(forBoard, doneSpec)).toBe(false)
			t.expect(contains(forBoard, salvageSpec)).toBe(false)
			t.expect(#forBoard * 2 < #forMain).toBe(true)

			local forDone = affectedFor("z-nile/engine/cmd/done.luau")
			t.expect(contains(forDone, doneSpec)).toBe(true)
			t.expect(contains(forDone, lessonsSpec)).toBe(false)
			t.expect(contains(forDone, boardSpec)).toBe(false)

			local forBusy = affectedFor("z-nile/engine/cmd/busy.luau")
			t.expect(contains(forBusy, freezeSpec)).toBe(true)
			t.expect(contains(forBusy, boardSpec)).toBe(false)
			t.expect(contains(forBusy, salvageSpec)).toBe(false)

			-- Overridden text-reading specs stay connected to their moved cmd/<name>.luau targets (F1)
			local forMetrics = affectedFor("z-nile/engine/cmd/metrics.luau")
			t.expect(contains(forMetrics, metricsSpec)).toBe(true)

			local forFinish = affectedFor("z-nile/engine/cmd/finish.luau")
			t.expect(contains(forFinish, c0322Wiring)).toBe(true)
			t.expect(contains(forFinish, c0466Wiring)).toBe(true)
		end
	)

	it(
		"at least 50 watch files reference z-nile/engine/cmd/<name>.luau and every referenced cmd module exists",
		function()
			local watchFilesWithCmd = 0
			local missing: { string } = {}
			local function walk(dir: string)
				for _, name in fs.readDir(dir) do
					local p = `{dir}/{name}`
					if fs.isDir(p) then
						walk(p)
					elseif name == "watch.txt" or string.sub(name, -10) == ".watch.txt" then
						local sawCmd = false
						for line in string.gmatch(fs.readFile(p), "[^\n]+") do
							if string.sub(line, 1, 18) == "z-nile/engine/cmd/" then
								sawCmd = true
								if not fs.isFile(`{TOP}/{line}`) then
									table.insert(missing, `{p}: missing {line}`)
								end
							end
						end
						if sawCmd then
							watchFilesWithCmd += 1
						end
					end
				end
			end
			walk(`{TOP}/z-nile/tests`)
			t.expect(watchFilesWithCmd >= 50).toBe(true)
			t.expect(table.concat(missing, "\n")).toBe("")
		end
	)
end)
