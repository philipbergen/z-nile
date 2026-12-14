--!strict
-- Tracker CLI command `metrics`, split from z-nile/engine/main.luau (c0441).
local approval = require("../approval")
local boardview = require("../boardview")
local cliLib = require("../cli")
local costrow = require("../costrow")
local dispatcherLib = require("../dispatcher")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local historyLib = require("../history")
local ledger = require("../ledger")
local lessonsLib = require("../lessons")
local originLib = require("../origin")
local process = require("@lune/process")
local raftplan = require("../raftplan")
local reworkLib = require("../rework")
local sh = require("../../lib/sh")
local stamps = require("../stamps")
local stdio = require("@lune/stdio")
local store = require("../store")

-- origin/main's issue spend.md blobs, keyed by id, loaded once. nil means this checkout has no
-- origin/main of its own (a sandbox under .cache, or a cwd that is not the git toplevel): metrics
-- then reads only the working tree, and it never fetches.
local originSpend: { [string]: { string } }? = nil

local originBody: { [string]: string } = {}

local originChecked = false

-- One git process for every origin spend.md. A process per issue is what made metrics take half a minute.
local function readBatch(paths: { string })
	if #paths == 0 then
		return
	end
	local names: { string } = {}
	for _, p in paths do
		table.insert(names, `origin/main:{p}`)
	end
	local shown = process.exec("git", { "cat-file", "--batch" }, {
		stdio = { stdin = table.concat(names, "\n") .. "\n" },
	})
	if not shown.ok then
		return
	end
	local text = shown.stdout
	local i, n = 1, 1
	while n <= #paths do
		local nl = string.find(text, "\n", i, true)
		if not nl then
			break
		end
		local header = string.sub(text, i, nl - 1)
		local size = tonumber(string.match(header, " (%d+)$"))
		if not size then
			i = nl + 1
		else
			local startAt = nl + 1
			originBody[paths[n]] = string.sub(text, startAt, startAt + size - 1)
			i = startAt + size + 1
		end
		n += 1
	end
end

local function originBlobs(id: string): { string }?
	if not originChecked then
		originChecked = true
		-- the same pair guardRepoRoot uses: process.cwd keeps a trailing slash, so it never
		-- equals git's toplevel and the origin read would never run
		local here = sh.run("pwd", { "-P" })
		local top = sh.run("git", { "rev-parse", "--show-toplevel" })
		if here.ok and top.ok and sh.trim(here.stdout) == sh.trim(top.stdout) then
			local roots = originLib.originRoots()
			local args = { "ls-tree", "-r", "--name-only", "origin/main", "--" }
			local within: { string } = roots or {}
			for _, r in within do
				table.insert(args, `{r}/issues`)
			end
			local listed = if roots then sh.run("git", args) else { ok = false, stdout = "" }
			if listed.ok then
				originSpend = {}
				local all: { string } = {}
				for path in string.gmatch(listed.stdout, "[^\n]+") do
					local found = string.match(path, "/([fdc]%d%d%d%d)/spend%.md$")
					if found and originSpend then
						local list = originSpend[found]
						if not list then
							list = {}
							originSpend[found] = list
						end
						table.insert(list, path)
						table.insert(all, path)
					end
				end
				readBatch(all)
			end
		end
	end
	if not originSpend then
		return nil
	end
	return originSpend[id] or {}
end

-- The longer of the working-tree ledger and origin/main's, when one is a prefix of the other.
-- nil means the issue is skipped. A checkout with no origin/main keeps the local read.
local function ledgerRows(issue: store.Item): { ledger.Row }?
	local function attach(rows: { ledger.Row }?): { ledger.Row }?
		if not rows then
			return nil
		end
		for _, row in costrow.readMeasured(issue.dir) do
			table.insert(rows, row)
		end
		return rows
	end
	local path = `{issue.dir}/spend.md`
	local localRows: { ledger.Row }? = nil
	local localErr: string? = nil
	if not fs.isFile(path) then
		localRows = {}
	else
		local parsed, err = ledger.parse(fs.readFile(path))
		if parsed then
			localRows = parsed.rows
		else
			localErr = err
		end
	end
	local blobs = originBlobs(issue.id)
	if not blobs then
		if localErr then
			stdio.ewrite(`metrics: {path} does not parse ({localErr}); skipped\n`)
			return nil
		end
		return attach(localRows)
	end
	if #blobs > 1 then
		stdio.ewrite(`metrics: {issue.id} spend.md appears twice on origin/main; skipped\n`)
		return nil
	end
	local originRows: { ledger.Row }? = nil
	local originErr: string? = nil
	local absent = #blobs == 0
	if not absent then
		local blob = blobs[1]
		local body = originBody[blob]
		if body == nil then
			local shown = sh.run("git", { "show", `origin/main:{blob}` })
			if not shown.ok then
				stdio.ewrite(`metrics: origin/main:{blob} could not be read; using the working tree\n`)
				absent = true
			else
				body = shown.stdout
			end
		end
		if body ~= nil then
			local parsed, err = ledger.parse(body)
			if parsed then
				originRows = parsed.rows
			else
				originErr = err
			end
		end
	end
	if localErr and (absent or originErr) then
		stdio.ewrite(`metrics: {path} does not parse ({localErr}); skipped\n`)
		if originErr then
			stdio.ewrite(`metrics: origin/main:{blobs[1]} does not parse ({originErr}); skipped\n`)
		end
		return nil
	end
	if localErr and originRows then
		stdio.ewrite(`metrics: {path} does not parse ({localErr}); using origin/main\n`)
		return attach(originRows)
	end
	if originErr then
		stdio.ewrite(`metrics: origin/main:{blobs[1]} does not parse ({originErr}); using the working tree\n`)
		return attach(localRows)
	end
	if absent or not originRows then
		return attach(localRows)
	end
	local here = localRows :: { ledger.Row }
	if ledger.extends(here, originRows) or ledger.extends(originRows, here) then
		return attach(if #originRows > #here then originRows else here)
	end
	stdio.ewrite(
		`metrics: {issue.id} spend.md on origin/main and in the working tree have diverged; skipped\n`
	)
	return nil
end

-- the earliest commit time (unix seconds) that added any of `paths` (a file's homes before and after a move); nil
-- without git history
local function addedAt(paths: { string }): number?
	local args = { "log", "--diff-filter=A", "--format=%ct", "--" }
	for _, p in paths do
		table.insert(args, p)
	end
	local r = process.exec("git", args)
	if not r.ok then
		return nil
	end
	local first: number? = nil
	for line in string.gmatch(r.stdout, "[^\n]+") do
		local n = tonumber(line)
		if n and (not first or n < first) then
			first = n
		end
	end
	return first
end

-- metrics over lessons (c0111): findings per lesson tag, and design rounds before and after lessons existed
-- c0116: the design-review-NNN.md files in one item's folder.
local function designRoundsIn(dir: string): number
	-- c0118: counted by boardview.rounds, the one rule the board's chart uses too
	local paths: { string } = {}
	for _, name in fs.readDir(dir) do
		table.insert(paths, `{dir}/{name}`)
	end
	local design = boardview.rounds(paths)
	return design
end

-- metrics asks for every raft's members several times. store.members scans every issue on each call,
-- which is what made `./zn metrics` take half a minute. Filled once at the start of that command.
local memberCache: { [string]: { store.Item } }? = nil

local function metricsMembers(raftId: string): { store.Item }
	if not memberCache then
		local built: { [string]: { store.Item } } = {}
		for _, issue in store.all("issue") do
			local rid = store.readFront(issue.doc).raft
			if rid and rid ~= "" then
				local list = built[rid]
				if not list then
					list = {}
					built[rid] = list
				end
				table.insert(list, issue)
			end
		end
		memberCache = built
	end
	local cache = memberCache :: { [string]: { store.Item } }
	local found = cache[raftId]
	if found then
		return found
	end
	local empty: { store.Item } = {}
	return empty
end

-- A raft's design rounds: z-design's reviews live on each issue and z-raft's coherence review on the raft, so they
-- roll up to the raft through its members' `raft:` lines (c0116).
local function raftDesignRounds(raft: store.Item): number
	local n = designRoundsIn(raft.dir)
	for _, m in metricsMembers(raft.id) do
		n += designRoundsIn(m.dir)
	end
	return n
end

-- c0116 (review 001 F2): every retired raft's folder and document (`<root>/rafts/retired/<R-id>`), by id.
local function retiredRafts(): { { id: string, dir: string, doc: string } }
	local out: { { id: string, dir: string, doc: string } } = {}
	for _, root in store.roots() do
		local base = `{root}/rafts/{stamps.RETIRED}`
		if fs.isDir(base) then
			for _, name in fs.readDir(base) do
				local doc = `{base}/{name}/{name}.md`
				if store.isRaftId(name) and fs.isFile(doc) then
					table.insert(out, { id = name, dir = `{base}/{name}`, doc = doc })
				end
			end
		end
	end
	table.sort(out, function(a, b)
		return a.id < b.id
	end)
	return out
end

local function metricsLessons()
	local tree = lessonsLib.load(".")
	local all: { lessonsLib.Lesson } = {}
	for id, text in tree.lessons do
		local l = lessonsLib.parse(id, text)
		if l then
			table.insert(all, l)
		end
	end
	print("\nFindings per lesson tag (harvested review findings; a finding counts once per tag).")
	print("| tag | findings | items |\n|---|---|---|")
	for _, c in lessonsLib.tagCounts(all, tree.items) do
		print(string.format("| %s | %d | %d |", c.tag, c.findings, c.items))
	end
	local rafts: { lessonsLib.RaftRounds } = {}
	for _, raft in store.all("raft") do
		local n = raftDesignRounds(raft)
		if n > 0 then
			-- a raft is dated by its `created:` day, which no compaction or renumber rewrites
			local created = store.readFront(raft.doc).created
			table.insert(
				rafts,
				{ id = raft.id, rounds = n, start = if created then lessonsLib.day(created) else nil }
			)
		end
	end
	for _, r in retiredRafts() do
		local n = designRoundsIn(r.dir)
		if n > 0 then
			local created = store.readFront(r.doc).created
			table.insert(
				rafts,
				{ id = r.id, rounds = n, start = if created then lessonsLib.day(created) else nil }
			)
		end
	end
	-- the cutoff keeps the original add: c0114 moved the file to z-nile/engine/lessons.luau
	local added = addedAt({ "scripts/tracker/lessons.luau", "z-nile/engine/lessons.luau" })
	-- `created:` is written as the local calendar day, so the cutoff is the local day of that commit too
	local split =
		lessonsLib.roundsSplit(rafts, if added then lessonsLib.day(os.date("%Y-%m-%d", added)) else nil)
	print(
		"\nDesign rounds before and after lessons (a raft's created day against the day scripts/tracker/lessons.luau was added)."
	)
	print("| | rafts | design rounds | rounds/raft |\n|---|---|---|---|")
	print(
		string.format(
			"| before | %d | %d | %.1f |",
			split.before.rafts,
			split.before.rounds,
			split.before.mean
		)
	)
	print(
		string.format("| after | %d | %d | %.1f |", split.after.rafts, split.after.rounds, split.after.mean)
	)
end

local function showSeconds(n: number, open: boolean): string
	if open and n == 0 then
		return "unmeasured"
	end
	return string.format("%.3f", n)
end

local function showTokens(n: number, open: boolean): string
	if open and n == 0 then
		return "unmeasured"
	end
	return tostring(n)
end

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	type Counted = {
		id: string,
		type: string,
		raft: string,
		added: number,
		removed: number,
		minutes: number,
		tokens: number,
		rows: { ledger.Row },
	}
	memberCache = nil
	local rows: { Counted } = {}
	local byType: { [string]: { added: number, minutes: number, count: number } } = {}
	local seenRows: { [string]: boolean } = {}
	local cachedRows: { [string]: { ledger.Row }? } = {}
	local function rowsOf(issue: store.Item): { ledger.Row }?
		if seenRows[issue.id] then
			return cachedRows[issue.id]
		end
		seenRows[issue.id] = true
		local parsed = ledgerRows(issue)
		cachedRows[issue.id] = parsed
		return parsed
	end
	for _, issue in store.all("issue") do
		if issue.state == "done" or (issue.state == "active" and opts["--include-active"]) then
			local parsed = rowsOf(issue)
			if not parsed then
				continue
			end
			local t = ledger.sum(parsed)
			local cost = ledger.cost(parsed)
			local ty = store.typeOf(issue)
			table.insert(rows, {
				id = issue.id,
				type = ty,
				raft = store.readFront(issue.doc).raft or "",
				added = t.added,
				removed = t.removed,
				minutes = cost.reported,
				tokens = cost.tokens,
				rows = parsed,
			})
			local b = byType[ty] or { added = 0, minutes = 0, count = 0 }
			b.added += t.added
			b.minutes += cost.reported
			b.count += 1
			byType[ty] = b
		end
	end
	print(
		"\nCost per issue (done, plus active with --include-active). Reported is typed minutes; wall, cpu, ai and test are measured seconds."
	)
	print(
		"| issue | type | raft | +lines | -lines | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|---|---|---|---|"
	)
	for _, r in rows do
		local cost = ledger.cost(r.rows)
		print(
			string.format(
				"| %s | %s | %s | %d | %d | %.1f | %s | %s | %s | %s | %s | %d |",
				r.id,
				r.type,
				r.raft,
				r.added,
				r.removed,
				cost.reported,
				showSeconds(cost.wall, false),
				showSeconds(cost.cpu, false),
				showTokens(cost.tokens, cost.tokensOpen),
				showSeconds(cost.ai, cost.aiOpen),
				showSeconds(cost.test, false),
				cost.n
			)
		)
	end
	print("\nTotals by type (reported minutes).")
	print("| type | issues | +lines | reported | minutes/issue |\n|---|---|---|---|---|")
	for _, ty in { "feature", "defect", "chore" } do
		local b = byType[ty] or { added = 0, minutes = 0, count = 0 }
		local per = if b.count > 0 then b.minutes / b.count else 0
		print(string.format("| %s | %d | %d | %.1f | %.1f |", ty, b.count, b.added, b.minutes, per))
	end
	local phaseMin: { [string]: { [string]: number } } = {}
	local phaseTok: { [string]: number } = {}
	for _, p in ledger.PHASES do
		phaseMin[p] = { feature = 0, defect = 0, chore = 0 }
		phaseTok[p] = 0
	end
	for _, p in ledger.EXTRA do
		phaseMin[p] = { feature = 0, defect = 0, chore = 0 }
		phaseTok[p] = 0
	end
	local unlisted: { string } = {}
	for _, r in rows do
		for _, row in r.rows do
			local tenths = math.floor(row.minutes * 10 + 0.5)
			if not phaseMin[row.phase] then
				phaseMin[row.phase] = { feature = 0, defect = 0, chore = 0 }
				phaseTok[row.phase] = 0
				table.insert(unlisted, row.phase)
			end
			phaseMin[row.phase][r.type] += tenths
			phaseTok[row.phase] += row.tokens or 0
		end
	end
	print("\nSpend by phase (agent-minutes).")
	print("| phase | feature | defect | chore | all | tokens |\n|---|---|---|---|---|---|")
	local phaseOrder = table.clone(ledger.PHASES)
	for _, p in ledger.EXTRA do
		table.insert(phaseOrder, p)
	end
	table.sort(unlisted)
	for _, p in unlisted do
		table.insert(phaseOrder, p)
	end
	for _, p in phaseOrder do
		local m = phaseMin[p]
		local all = m.feature + m.defect + m.chore
		if not table.find(ledger.PHASES, p) and all == 0 and phaseTok[p] == 0 then
			continue
		end
		print(
			string.format(
				"| %s | %.1f | %.1f | %.1f | %.1f | %d |",
				p,
				m.feature / 10,
				m.defect / 10,
				m.chore / 10,
				all / 10,
				phaseTok[p]
			)
		)
	end
	print("\nSpend per raft by phase (rafts with at least one counted issue).")
	print(
		"| raft | type | capture | prep | design-review | build | code-review | deliver | all | tokens |\n|---|---|---|---|---|---|---|---|---|---|"
	)
	local byRaft: { [string]: { Counted } } = {}
	local raftIds: { string } = {}
	for _, r in rows do
		if r.raft ~= "" then
			if not byRaft[r.raft] then
				byRaft[r.raft] = {}
				table.insert(raftIds, r.raft)
			end
			table.insert(byRaft[r.raft], r)
		end
	end
	table.sort(raftIds)
	for _, rid in raftIds do
		local raft = store.find(rid)
		local ty = if raft then store.typeOf(raft) else "?"
		local tenths: { [string]: number } = {}
		local tokens, allTenths = 0, 0
		for _, p in ledger.PHASES do
			tenths[p] = 0
		end
		for _, p in ledger.EXTRA do
			tenths[p] = 0
		end
		for _, r in byRaft[rid] do
			for _, row in r.rows do
				local n = math.floor(row.minutes * 10 + 0.5)
				tenths[row.phase] = (tenths[row.phase] or 0) + n
				allTenths += n
				tokens += row.tokens or 0
			end
		end
		print(
			string.format(
				"| %s | %s | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f | %.1f | %d |",
				rid,
				ty,
				tenths.capture / 10,
				tenths.prep / 10,
				tenths["design-review"] / 10,
				tenths.build / 10,
				tenths["code-review"] / 10,
				tenths.deliver / 10,
				allTenths / 10,
				tokens
			)
		)
	end
	print("\nDesign-review cost per round (every raft with a design-review file, members in any state).")
	print(
		"| raft | design rounds | design-review minutes | minutes/round | tokens/round |\n|---|---|---|---|---|"
	)
	for _, raft in store.all("raft") do
		local rounds = raftDesignRounds(raft)
		if rounds == 0 then
			continue
		end
		local tenths, tokens = 0, 0
		for _, issue in metricsMembers(raft.id) do
			local parsed = rowsOf(issue)
			if parsed then
				for _, row in parsed do
					if row.phase == "design-review" then
						tenths += math.floor(row.minutes * 10 + 0.5)
						tokens += row.tokens or 0
					end
				end
			end
		end
		local mins = tenths / 10
		print(
			string.format(
				"| %s | %d | %.1f | %.1f | %d |",
				raft.id,
				rounds,
				mins,
				mins / rounds,
				math.floor(tokens / rounds + 0.5)
			)
		)
	end
	-- a retired raft keeps its rounds; its spend went with its members (c0116, review 001 F2)
	for _, r in retiredRafts() do
		local rounds = designRoundsIn(r.dir)
		if rounds > 0 then
			print(string.format("| %s | %d | %.1f | %.1f | %d |", r.id, rounds, 0, 0, 0))
		end
	end
	print("\nMeasured per raft (sums of its counted issues).")
	print("| raft | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|")
	for _, rid in raftIds do
		local all: { ledger.Row } = {}
		for _, r in byRaft[rid] do
			for _, row in r.rows do
				table.insert(all, row)
			end
		end
		local cost = ledger.cost(all)
		print(
			string.format(
				"| %s | %.1f | %s | %s | %s | %s | %s | %d |",
				rid,
				cost.reported,
				showSeconds(cost.wall, false),
				showSeconds(cost.cpu, false),
				showTokens(cost.tokens, cost.tokensOpen),
				showSeconds(cost.ai, cost.aiOpen),
				showSeconds(cost.test, false),
				cost.n
			)
		)
	end
	if pos[1] then
		local item = store.find(pos[1])
		local parsed: { ledger.Row }? = nil
		if item and item.kind == "issue" then
			parsed = rowsOf(item) or {}
		elseif item and item.kind == "raft" then
			local stageRows: { ledger.Row } = {}
			for _, member in metricsMembers(item.id) do
				local part = rowsOf(member)
				if part then
					for _, row in part do
						table.insert(stageRows, row)
					end
				end
			end
			parsed = stageRows
		end
		if parsed then
			print(`\nStages for {pos[1]}.`)
			print(
				"| stage | reported | wall | cpu | tokens | ai | test | n |\n|---|---|---|---|---|---|---|---|"
			)
			local stageOrder = table.clone(ledger.PHASES)
			for _, p in ledger.EXTRA do
				table.insert(stageOrder, p)
			end
			-- a phase no list holds is a stage too, after the listed ones (d0406)
			local unlistedStages: { string } = {}
			for _, row in parsed do
				if not table.find(stageOrder, row.phase) and not table.find(unlistedStages, row.phase) then
					table.insert(unlistedStages, row.phase)
				end
			end
			table.sort(unlistedStages)
			for _, p in unlistedStages do
				table.insert(stageOrder, p)
			end
			for _, p in stageOrder do
				local group: { ledger.Row } = {}
				for _, row in parsed do
					if row.phase == p then
						table.insert(group, row)
					end
				end
				if #group == 0 then
					continue
				end
				local cost = ledger.cost(group)
				print(
					string.format(
						"| %s | %.1f | %s | %s | %s | %s | %s | %d |",
						p,
						cost.reported,
						showSeconds(cost.wall, false),
						showSeconds(cost.cpu, false),
						showTokens(cost.tokens, cost.tokensOpen),
						showSeconds(cost.ai, cost.aiOpen),
						showSeconds(cost.test, false),
						cost.n
					)
				)
			end
		end
		if item and item.kind == "issue" then
			print(approval.summary(item))
		elseif item and item.kind == "raft" then
			for _, member in store.members(item.id) do
				print(approval.summary(member))
			end
		end
	end
	print("\nReview rounds per raft (design-review-NNN.md and review-NNN.md files).")
	print("| raft | design rounds | code rounds | format |\n|---|---|---|---|")
	-- one id-sorted list: the rafts store finds, and (c0116, review 001 F2) the retired ones, whose review files stay in
	-- rafts/retired/<R-id>
	local roundRows: { { id: string, line: string } } = {}
	local function formatOf(first: string): string
		if not fs.isFile(first) then
			return "none"
		end
		return if string.find("\n" .. fs.readFile(first), "\nConsequences:", 1, true)
			then "second-order"
			else "classic"
	end
	local function codeRounds(dir: string): number
		-- c0118: counted by boardview.rounds, the one rule the board's chart uses too
		local paths: { string } = {}
		for _, name in fs.readDir(dir) do
			table.insert(paths, `{dir}/{name}`)
		end
		local _, code = boardview.rounds(paths)
		return code
	end
	for _, raft in store.all("raft") do
		local first = `{raft.dir}/design-review-001.md`
		if not fs.isFile(first) then
			for _, m in metricsMembers(raft.id) do
				if fs.isFile(`{m.dir}/design-review-001.md`) then
					first = `{m.dir}/design-review-001.md`
					break
				end
			end
		end
		table.insert(roundRows, {
			id = raft.id,
			line = string.format(
				"| %s | %d | %d | %s |",
				raft.id,
				raftDesignRounds(raft),
				codeRounds(raft.dir),
				formatOf(first)
			),
		})
	end
	for _, r in retiredRafts() do
		table.insert(roundRows, {
			id = r.id,
			line = string.format(
				"| %s | %d | %d | %s |",
				r.id,
				designRoundsIn(r.dir),
				codeRounds(r.dir),
				formatOf(`{r.dir}/design-review-001.md`)
			),
		})
	end
	table.sort(roundRows, function(a, b)
		return a.id < b.id
	end)
	for _, row in roundRows do
		print(row.line)
	end
	print("\nDesign rounds per issue (design-review-NNN.md in the issue's own folder, from z-design; c0116).")
	print("| issue | raft | design rounds |\n|---|---|---|")
	for _, issue in store.all("issue") do
		local n = designRoundsIn(issue.dir)
		if n > 0 then
			print(string.format("| %s | %s | %d |", issue.id, store.readFront(issue.doc).raft or "", n))
		end
	end
	print(
		"\nSize estimates (z-design's size: against the changed lines counted, for counted issues with one)."
	)
	print("| issue | size | changed lines | ratio |\n|---|---|---|---|")
	for _, r in rows do
		local issue = store.find(r.id)
		local size = issue and raftplan.parseSize(store.readFront(issue.doc).size)
		if size then
			local changed = r.added + r.removed
			print(string.format("| %s | %d | %d | %.2f |", r.id, size, changed, changed / size))
		end
	end
	metricsLessons()
	-- f0453: a defect counts when what it fixes (`fixes:`) was done when it was captured; the facts are read here
	print("")
	local defects: { reworkLib.Defect } = {}
	local reworkRows: { reworkLib.Row } = {}
	for _, r in rows do
		table.insert(reworkRows, { id = r.id, type = r.type, added = r.added, minutes = r.minutes })
		if r.type == "defect" then
			local issue = store.find(r.id)
			local front: { [string]: string } = if issue then store.readFront(issue.doc) else {}
			table.insert(defects, {
				id = r.id,
				created = front.created,
				fixes = reworkLib.fixesOf(front),
				ruled = issue ~= nil and reworkLib.isRuled(front, fs.readFile(issue.doc)),
			})
		end
	end
	local doneDay = historyLib.doneDays(process.env.ZN_TOP or ".") -- the day each item reached main
	for _, line in
		reworkLib.lines(
			reworkRows,
			reworkLib.classify(defects, doneDay, function(id: string): boolean
				local fixed = store.find(id)
				return fixed ~= nil and fixed.state == "done"
			end),
			doneDay ~= nil
		)
	do
		print(line)
	end
	-- d0415: spend a dispatcher run could not put on a ledger, kept on this machine (outside every total above)
	local found, root = pcall(gitroot.mainRoot) -- outside a repository there is no dispatcher home
	local unrecorded: { string } = {}
	if found then
		unrecorded = dispatcherLib.pendingReport(dispatcherLib.homeAt(root :: string), nil, nil)
	end
	if #unrecorded > 0 then
		print(
			"\nUnrecorded dispatcher spend (this machine only, not yet on a ledger and in no total above; `./zn dispatch status <id>` says what becomes of each)."
		)
		for _, line in unrecorded do
			print(`  {line}`)
		end
	end
end
