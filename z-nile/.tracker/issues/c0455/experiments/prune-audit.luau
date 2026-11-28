--!strict
-- c0455 AC11 (check.sh only, read-only on the repository): every lesson file this branch deletes had a ledger row, no
-- `from:` key and exactly one citing item at the base, and no lesson file is modified.
--   lune run prune-audit.luau <base>        (run from the checkout's top or a project home; <base> is a commit)
-- It writes only .cache/c0455-base (a `git archive` of the base's tracker and skills folders). Exit 1 and the reasons
-- on stderr when a deletion breaks a rule.
local fs = require("@lune/fs")
local lessons = require("@znile/engine/lessons")
local process = require("@lune/process")

local function run(cmd: string, args: { string }, cwd: string?): string
	local r = process.exec(cmd, args, { cwd = cwd })
	if not r.ok then
		error(`{cmd} {table.concat(args, " ")} failed: {r.stderr}`, 0)
	end
	return r.stdout
end

local base = process.args[1]
if not base then
	error("usage: prune-audit.luau <base>")
end
local top = string.gsub(run("git", { "rev-parse", "--show-toplevel" }), "%s+$", "")
local dest = `{top}/.cache/c0455-base`
if fs.isDir(dest) then
	fs.removeDir(dest)
end
fs.writeDir(dest)
-- the base's tracker and skills folders, and the registry
local paths: { string } = { "z-nile/projects.toml" }
for _, dir in string.split(run("git", { "ls-tree", "-d", "--name-only", base }, top), "\n") do
	for _, sub in { ".tracker", "skills" } do
		if dir ~= "" and run("git", { "ls-tree", "-d", "--name-only", base, `{dir}/{sub}` }, top) ~= "" then
			table.insert(paths, `{dir}/{sub}`)
		end
	end
end
local archive = process.exec("sh", {
	"-c",
	`git -C '{top}' archive '{base}' -- {table.concat(paths, " ")} | tar -x -C '{dest}'`,
})
if not archive.ok then
	error(`git archive failed: {archive.stderr}`, 0)
end

local tree = lessons.load(dest)
local sources = lessons.sources(tree.items)
local now = lessons.load(top)
local rows = lessons.parseLedger(now.ledger or "")
local ledger: { [string]: lessons.LedgerRow } = {}
for _, row in rows do
	ledger[row.id] = row
end
local legacy: { [string]: boolean } = {}
for _, id in (lessons.parseLegacy(now.legacy or "")) do
	legacy[id] = true
end

local bad: { string } = {}
local deleted = run("git", { "diff", "--name-only", "--no-renames", "--diff-filter=D", `{base}...HEAD` }, top)
local count = 0
for path in string.gmatch(deleted, "[^\n]+") do
	local skillDir, slug = string.match(path, "^(.-)/lessons/([^/]+)%.md$")
	if not skillDir or not slug then
		continue
	end
	local skill = string.match(skillDir, "([^/]+)$") :: string
	local id = `{skill}/{slug}`
	count += 1
	local text = tree.lessons[id]
	local parsed = if text then lessons.parse(id, text) else nil
	local items: { string } = {}
	for _, s in sources[id] or {} do
		local item = string.match(s, "^(%S+)") :: string
		if not table.find(items, item) then
			table.insert(items, item)
		end
	end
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
-- a lesson file edited in place, or one moved: the prune only deletes
local modified = run("git", { "diff", "--name-only", "--no-renames", "--diff-filter=MA", `{base}...HEAD` }, top)
for path in string.gmatch(modified, "[^\n]+") do
	if string.match(path, "/lessons/[^/]+%.md$") and not string.match(path, "%.tracker/") then
		table.insert(bad, `{path}: a lesson file is added or edited`)
	end
end
if #bad > 0 then
	print(table.concat(bad, "\n"))
	process.exit(1)
end
print(`prune audit: {count} deletions, each a ledger row, no from:, one item at the base`)
