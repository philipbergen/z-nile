--!strict
-- c0456 AC2/AC3 (check.sh only, read-only on the repository):
--   lune run fold-audit.luau -- --lessons <base>   (AC2: exact 20 folded lessons & graduated.tsv rows vs merge-base)
--   lune run fold-audit.luau -- --diff <base>      (AC3: add-only skill diffs, bullet counts, untouched harvest.md)
-- Writes only z-nile/.cache/c0456-audit (removed before exit).
local fold = require("./fold-lib")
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

local argIndex = if process.args[1] == "--" then 2 else 1
local mode = process.args[argIndex]
local base = process.args[argIndex + 1]
if (mode ~= "--lessons" and mode ~= "--diff") or not base or base == "" then
	print("usage: fold-audit.luau --lessons|--diff <base>")
	process.exit(2)
end

local top = string.gsub(run("git", { "rev-parse", "--show-toplevel" }), "%s+$", "")

local function readAtBase(rel: string): string?
	local r = process.exec("git", { "show", `{base}:{rel}` }, { cwd = top })
	if not r.ok then
		return nil
	end
	return r.stdout
end

local function readHeadSkillFiles(): { [string]: string }
	local out: { [string]: string } = {}
	for _, p in fold.SKILL_FILES do
		local full = `{top}/{p}`
		if fs.isFile(full) then
			out[p] = fs.readFile(full)
		end
	end
	return out
end

local function readBaseSkillFiles(): { [string]: string }
	local out: { [string]: string } = {}
	for _, p in fold.SKILL_FILES do
		local text = readAtBase(p)
		if text then
			out[p] = text
		end
	end
	return out
end

local headLedgerPath = `{top}/{fold.LEDGER_PATH}`
if not fs.isFile(headLedgerPath) then
	print(`{fold.LEDGER_PATH} does not exist`)
	process.exit(1)
end
local headLedgerText = fs.readFile(headLedgerPath)
local baseLedgerText = readAtBase(fold.LEDGER_PATH)
if not baseLedgerText then
	print(`{fold.LEDGER_PATH} does not exist at merge base {base} (c0455 must land first)`)
	process.exit(1)
end

if mode == "--lessons" then
	local dest = `{top}/z-nile/.cache/c0456-audit`
	if fs.isDir(dest) then
		fs.removeDir(dest)
	end
	fs.writeDir(dest)
	local paths: { string } = { "z-nile/projects.toml" }
	if run("git", { "ls-tree", "-d", "--name-only", base, ".trackers" }, top) ~= "" then
		table.insert(paths, ".trackers")
	end
	for _, dir in string.split(run("git", { "ls-tree", "-d", "--name-only", base }, top), "\n") do
		for _, sub in { ".tracker", "skills" } do
			if
				dir ~= ""
				and run("git", { "ls-tree", "-d", "--name-only", base, `{dir}/{sub}` }, top) ~= ""
			then
				table.insert(paths, `{dir}/{sub}`)
			end
		end
	end
	local archive = process.exec("sh", {
		"-c",
		`git -C '{top}' archive '{base}' -- {table.concat(paths, " ")} | tar -x -C '{dest}'`,
	})
	if not archive.ok then
		if fs.isDir(dest) then
			fs.removeDir(dest)
		end
		error(`git archive failed: {archive.stderr}`, 0)
	end

	local baseTree = lessons.load(dest)
	if fs.isDir(dest) then
		fs.removeDir(dest)
	end
	local headTree = lessons.load(top)

	local deletedIds: { string } = {}
	local rawDeleted = run("git", { "diff", "--name-only", "--no-renames", "--diff-filter=D", base }, top)
	for path in string.gmatch(rawDeleted, "[^\n]+") do
		local skillDir, slug = string.match(path, "^(.-)/lessons/([^/]+)%.md$")
		if skillDir and slug and not string.match(path, "%.trackers?/") then
			table.insert(deletedIds, `{string.match(skillDir, "([^/]+)$")}/{slug}`)
		end
	end

	local bad = fold.auditLessons(
		baseTree,
		headTree,
		baseLedgerText,
		headLedgerText,
		deletedIds,
		readHeadSkillFiles()
	)
	if #bad > 0 then
		print(table.concat(bad, "\n"))
		process.exit(1)
	end
	print(`fold lessons audit: {#deletedIds} lessons folded, exact match against merge base`)
else
	local baseRows, baseErr = fold.parseLedger(baseLedgerText)
	local headRows, headErr = fold.parseLedger(headLedgerText)
	if #baseErr > 0 or #headErr > 0 then
		for _, e in baseErr do
			print(`base {e}`)
		end
		for _, e in headErr do
			print(`head {e}`)
		end
		process.exit(1)
	end
	local baseIds: { [string]: boolean } = {}
	for _, r in baseRows do
		baseIds[r.id] = true
	end
	local addedRows: { fold.LedgerRow } = {}
	for _, r in headRows do
		if not baseIds[r.id] then
			table.insert(addedRows, r)
		end
	end
	if #addedRows == 0 then
		print("no new rows added to graduated.tsv")
		process.exit(1)
	end

	local changedHarvests: { string } = {}
	local rawChanged = run("git", { "diff", "--name-only", "--no-renames", "--diff-filter=MD", base }, top)
	for path in string.gmatch(rawChanged, "[^\n]+") do
		if string.match(path, "^harvest%.md$") or string.match(path, "/harvest%.md$") then
			table.insert(changedHarvests, path)
		end
	end

	local exemptItems = { "c0456" }
	for _, rel in
		{
			".trackers/z-nile/issues/c0456/c0456.md",
			".trackers/z-nile/issues/active/c0456/c0456.md",
			".trackers/z-nile/issues/done/c0456/c0456.md",
			"z-nile/.tracker/issues/c0456/c0456.md",
			"z-nile/.tracker/issues/active/c0456/c0456.md",
			"z-nile/.tracker/issues/done/c0456/c0456.md",
		}
	do
		local p = `{top}/{rel}`
		if fs.isFile(p) then
			local raft = string.match(fs.readFile(p), "\nraft:%s*(R%d+)")
			if raft then
				table.insert(exemptItems, raft)
			end
			break
		end
	end

	local bad = fold.auditSkillDiff(
		readBaseSkillFiles(),
		readHeadSkillFiles(),
		addedRows,
		changedHarvests,
		exemptItems
	)
	if #bad > 0 then
		print(table.concat(bad, "\n"))
		process.exit(1)
	end
	print(`fold diff audit: add-only skill bullets ok for {#addedRows} folded lessons`)
end
