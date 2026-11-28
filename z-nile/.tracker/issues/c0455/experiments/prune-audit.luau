--!strict
-- c0455 AC12 (check.sh only, read-only on the repository): every lesson file this branch deletes had a ledger row, no
-- `from:` key and exactly one citing item at the base, and no retired lesson file is added or edited.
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

local prune = require("./prune-lib")
local base_ = lessons.load(dest)
local now = lessons.load(top)
local function ids(rawPaths: string): { string }
	local out: { string } = {}
	for path in string.gmatch(rawPaths, "[^\n]+") do
		local skillDir, slug = string.match(path, "^(.-)/lessons/([^/]+)%.md$")
		if skillDir and slug and not string.match(path, "%.tracker/") then
			table.insert(out, `{string.match(skillDir, "([^/]+)$")}/{slug}`)
		end
	end
	return out
end
local deleted =
	ids(run("git", { "diff", "--name-only", "--no-renames", "--diff-filter=D", `{base}...HEAD` }, top))
local touched =
	ids(run("git", { "diff", "--name-only", "--no-renames", "--diff-filter=MA", `{base}...HEAD` }, top))
local bad = prune.audit(base_, now, deleted, touched)
if #bad > 0 then
	print(table.concat(bad, "\n"))
	process.exit(1)
end
print(`prune audit: {#deleted} deletions, each a ledger row, no from:, one item at the base`)
