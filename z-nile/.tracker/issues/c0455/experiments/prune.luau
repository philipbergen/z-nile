--!strict
-- c0455: the one-time prune, run once by the executor at the checkout's top (bounded, as every probe is):
--   ./zn run --time 120 -- lune run z-nile/.tracker/issues/c0455/experiments/prune.luau --dry
--   ./zn run --time 120 -- lune run z-nile/.tracker/issues/c0455/experiments/prune.luau --write
-- (the issue's folder is under `issues/active/` once readied: use the path `./zn find c0455` prints). `--dry` prints the
-- counts and the lessons it would prune, newcomers since the ledger's last row only, and writes nothing. `--write` appends
-- those rows to z-nile/skills/graduated.tsv (a pruned row whose lesson gained a second citing item is revived: its file
-- comes back from the merge base and its row goes), writes legacy-lessons.txt (the frozen ids of legacy-ids.txt, nothing else)
-- and deletes the pruned lesson files; it may be run again after a rebase brought new lessons, and it keeps every row the
-- first run wrote. A newcomer it cannot decide, or a frozen id that lost its file, stops it with the reason.
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")
local prune = require("./prune-lib")

local here = string.match(debug.info(1, "s") :: string, "^(.*)/[^/]+$") or "."
local mode = process.args[1]
if mode ~= "--dry" and mode ~= "--write" then
	error("usage: prune.luau --dry|--write")
end
local frozen: { string } = {}
for line in string.gmatch(fs.readFile(`{here}/legacy-ids.txt`), "[^\n]+") do
	table.insert(frozen, line)
end
local tree = lessons.load(".")
local plan = prune.plan(tree, frozen)
print(
	`prune {#plan.prune}, revive {#plan.revive}, redelete {#plan.redelete}, legacy {#plan.legacy}, stop {#plan.stop}`
)
for _, id in plan.revive do
	print(`revive {id}`)
end
for _, id in plan.redelete do
	print(`redelete {id}`)
end
for _, why in plan.stop do
	print(`stop: {why}`)
end
if mode == "--dry" then
	for _, p in plan.prune do
		print(`prune {p.id} {table.concat(p.items, ",")}`)
	end
	return
end
local base = string.gsub(process.exec("git", { "merge-base", "origin/main", "HEAD" }).stdout, "%s+$", "")
local folders = tree.folders :: { [string]: string }
prune.apply(".", tree, plan, function(id: string): string
	local skill, slug = string.match(id, "^([^/]+)/(.+)$")
	local shown = process.exec("git", { "show", `{base}:{folders[skill :: string]}/lessons/{slug}.md` })
	if not shown.ok then
		error(`prune: cannot restore {id} from {base}: {shown.stderr}`, 0)
	end
	return shown.stdout
end)
print("written")
