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
-- (two citations from that item count as one). A newcomer with a `from:` key, or a frozen id with no file, stops the
-- write: the owner rules on it.
function prune.plan(tree: lessons.Tree, frozen: { string }): Plan
	local plan: Plan = { prune = {}, legacy = frozen, stop = {} }
	local sources = lessons.sources(tree.items)
	local retired: { [string]: boolean } = {}
	for _, row in (lessons.parseLedger(tree.ledger or "")) do
		retired[row.id] = true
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
			table.insert(plan.stop, `{id} is in the ledger and still a file`)
		elseif table.find(frozen, id) then
			continue
		elseif l.from then
			table.insert(plan.stop, `{id} has a from: key and is not on the frozen list: the owner rules on it`)
		else
			local items = itemsOf(sources[id])
			if #items == 1 then
				table.insert(plan.prune, { id = id, title = l.title, items = items })
			end
		end
	end
	return plan
end

-- Appends the plan's rows to the ledger (keeping every row already there), writes the legacy list when it is absent,
-- and deletes each pruned lesson's file. Refuses a plan with a stop, a repeated ledger id or a legacy file that is not
-- the frozen list.
function prune.apply(root: string, tree: lessons.Tree, plan: Plan)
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
	local add: { string } = {}
	for _, p in plan.prune do
		if have[p.id] then
			error(`prune: refused: {p.id} is already in the ledger`, 0)
		end
		table.insert(add, `{p.id}\t{p.title}\tpruned\t{table.concat(p.items, ",")}`)
	end
	local text = existing .. (if #add > 0 then table.concat(add, "\n") .. "\n" else "")
	fs.writeFile(ledgerPath, text)
	fs.writeFile(legacyPath, legacyText)
	for _, p in plan.prune do
		local skill, slug = string.match(p.id, "^([^/]+)/(.+)$")
		local folders = tree.folders :: { [string]: string }
		fs.removeFile(`{root}/{folders[skill :: string]}/lessons/{slug}.md`)
	end
end

return prune
