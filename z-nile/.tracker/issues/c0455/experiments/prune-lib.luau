--!strict
-- c0455: the prune's plan and its one writer. `plan` is pure over a loaded tree; `apply` writes (the ledger by appending,
-- the legacy list once, and deletes the pruned lesson files) and never touches a harvest.md. Required by prune.luau
-- (the command) and prune-test.luau (its one-time test).
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")

local prune = {}

export type Pruned = { id: string, title: string, items: { string } }
export type Plan = {
	prune: { Pruned },
	legacy: { string }, -- the frozen list, exactly
	redelete: { string }, -- pruned rows with one citing item whose file is back (main edited it): the file goes again, the row stays
	revive: { string }, -- pruned rows whose lesson now has two or more citing items: the file comes back, the row goes
	stop: { string }, -- why `--write` refuses; empty when it may write
}

local function itemsOf(sources: { string }?): { string }
	local out: { string } = {}
	for _, s in sources or {} do
		local item = string.match(s, "^(%S+)") :: string
		if not table.find(out, item) then
			table.insert(out, item)
		end
	end
	table.sort(out)
	return out
end

-- `frozen` is the 170 ids of experiments/legacy-ids.txt: the list is exactly that, whatever the day's tree holds.
-- A lesson is pruned when it has no `from:` key, is not frozen, is not already retired and is cited by exactly one item
-- (two citations from that item count as one). A newcomer with a `from:` key, a frozen id with no file, or a
-- pruned file that came back with a `from:` key stops the write: the owner rules on it.
function prune.plan(tree: lessons.Tree, frozen: { string }): Plan
	local plan: Plan = { prune = {}, legacy = frozen, revive = {}, redelete = {}, stop = {} }
	local sources = lessons.sources(tree.items)
	local retired: { [string]: boolean } = {}
	local prunedRow: { [string]: boolean } = {}
	for _, row in (lessons.parseLedger(tree.ledger or "")) do
		retired[row.id] = true
		prunedRow[row.id] = row.reason == "pruned"
		if row.reason == "pruned" and #itemsOf(sources[row.id]) >= 2 then
			table.insert(plan.revive, row.id)
		end
	end
	for _, id in frozen do
		if not tree.lessons[id] then
			table.insert(plan.stop, `frozen legacy id {id} has no lesson file`)
		end
	end
	local ids: { string } = {}
	for id in tree.lessons do
		table.insert(ids, id)
	end
	table.sort(ids)
	for _, id in ids do
		local l = lessons.parse(id, tree.lessons[id])
		if not l then
			table.insert(plan.stop, `{id} does not parse`)
			continue
		end
		if retired[id] then
			if table.find(plan.revive, id) then
				continue -- the file is back and the lesson has a second item: the row goes, the file stays
			elseif prunedRow[id] and l.from then
				table.insert(
					plan.stop,
					`{id} is pruned and came back with a from: key: the owner rules on it`
				)
			elseif prunedRow[id] then
				table.insert(plan.redelete, id) -- an edit to a pruned file is dropped: the file goes again, the row stays
			else
				table.insert(plan.stop, `{id} is in the ledger and still a file`)
			end
		elseif table.find(frozen, id) then
			continue
		elseif l.from then
			table.insert(
				plan.stop,
				`{id} has a from: key and is not on the frozen list: the owner rules on it`
			)
		else
			local items = itemsOf(sources[id])
			if #items == 1 then
				table.insert(plan.prune, { id = id, title = l.title, items = items })
			end
		end
	end
	return plan
end

-- Appends the plan's rows to the ledger (keeping every row already there except a revived one), restores each revived
-- lesson's file through `restore(id)` (its text at the base), writes the legacy list when it is absent, and deletes each
-- pruned lesson's file. Refuses a plan with a stop, a repeated ledger id or a legacy file that is not the frozen list.
function prune.apply(root: string, tree: lessons.Tree, plan: Plan, restore: (string) -> string)
	if #plan.stop > 0 then
		error(`prune: refused: {table.concat(plan.stop, "; ")}`, 0)
	end
	local ledgerPath = `{root}/{lessons.LEDGER_PATH}`
	local legacyPath = `{root}/{lessons.LEGACY_PATH}`
	local existing = if fs.isFile(ledgerPath) then fs.readFile(ledgerPath) else ""
	local rows, problems = lessons.parseLedger(existing)
	if #problems > 0 then
		error(`prune: refused: the ledger does not parse: {table.concat(problems, "; ")}`, 0)
	end
	local have: { [string]: boolean } = {}
	for _, row in rows do
		have[row.id] = true
	end
	local legacyText = table.concat(plan.legacy, "\n") .. "\n"
	if fs.isFile(legacyPath) and fs.readFile(legacyPath) ~= legacyText then
		error("prune: refused: legacy-lessons.txt exists and is not the frozen list", 0)
	end
	local lines: { string } = {}
	for _, row in rows do
		if not table.find(plan.revive, row.id) then
			table.insert(lines, `{row.id}\t{row.title}\t{row.reason}\t{table.concat(row.items, ",")}`)
		end
	end
	for _, p in plan.prune do
		if have[p.id] then
			error(`prune: refused: {p.id} is already in the ledger`, 0)
		end
		table.insert(lines, `{p.id}\t{p.title}\tpruned\t{table.concat(p.items, ",")}`)
	end
	local folders = tree.folders :: { [string]: string }
	local function path(id: string): string
		local skill, slug = string.match(id, "^([^/]+)/(.+)$")
		return `{root}/{folders[skill :: string]}/lessons/{slug}.md`
	end
	for _, id in plan.revive do
		if not fs.isFile(path(id)) then -- main's own text stays when the file is already back
			fs.writeFile(path(id), restore(id))
		end
	end
	for _, id in plan.redelete do
		fs.removeFile(path(id))
	end
	fs.writeFile(ledgerPath, if #lines > 0 then table.concat(lines, "\n") .. "\n" else "")
	fs.writeFile(legacyPath, legacyText)
	for _, p in plan.prune do
		fs.removeFile(path(p.id))
	end
end

-- The audit of a finished prune, pure over two loaded trees: `base` is the merge base's, `now` the branch's. `deleted`
-- is the ids of the lesson files the branch deletes, `touched` the ids of the lesson files it adds or edits. Every
-- deletion needs a ledger row, no `from:` key and exactly one citing item at the base, and is not on the legacy list;
-- an added or edited lesson file fails only when its id is retired in the ledger (the protocol's own lesson notes
-- and new lessons, on legacy lessons too, are fine; the prune never writes a legacy lesson's file). Returns the problems.
function prune.audit(
	base: lessons.Tree,
	now: lessons.Tree,
	deleted: { string },
	touched: { string }
): { string }
	local bad: { string } = {}
	local sources = lessons.sources(base.items)
	local ledger: { [string]: boolean } = {}
	for _, row in (lessons.parseLedger(now.ledger or "")) do
		ledger[row.id] = true
	end
	local legacy: { [string]: boolean } = {}
	for _, id in (lessons.parseLegacy(now.legacy or "")) do
		legacy[id] = true
	end
	for _, id in deleted do
		local text = base.lessons[id]
		local parsed = if text then lessons.parse(id, text) else nil
		local items = itemsOf(sources[id])
		if not ledger[id] then
			table.insert(bad, `{id}: deleted with no ledger row`)
		end
		if not parsed then
			table.insert(bad, `{id}: no lesson at the base`)
		elseif parsed.from then
			table.insert(bad, `{id}: has a from: key at the base and is not pruned`)
		end
		if #items ~= 1 then
			table.insert(bad, `{id}: cited by {#items} items at the base, not exactly one`)
		end
		if legacy[id] then
			table.insert(bad, `{id}: deleted and on the legacy list`)
		end
	end
	for _, id in touched do
		if ledger[id] then
			table.insert(bad, `{id}: a retired lesson's file is added or edited`)
		end
	end
	return bad
end

return prune
