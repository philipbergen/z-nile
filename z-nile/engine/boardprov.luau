--!strict
-- c0284: the provenance the board shows on each item, the same entries `./zn who` prints for it. The board reads the
-- history ONCE per build, not once per item: one `git log --first-parent` over every item folder (parsed once by
-- `trail.parse`, the commits bucketed by item folder, each life cut by `trail.lifeOf` with c0138 per-id `resets` as
-- `trail.read` cuts it), the compaction cuts (`trail.cutFiles`), one `git log` of the authors' emails, one streamed
-- `git cat-file --batch` for every document change and every compaction map blob, and one `git log --no-walk --stdin`
-- for every merge's second parent: five git processes for any number of items and merges. The entries come from
-- `who.entries`, the one function `who` calls too.
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("./projects")
local provenance = require("./provenance")
local trail = require("./trail")
local who = require("./who")

local boardprov = {}

export type Entry = provenance.Entry
-- An item to read: its id, its kind ("issue" or "raft"), its folder as the board reads it, and its spend rows (an
-- issue's ledger + spend.d/*.tsv via `who.spendOf`; a raft's roll-up names no worker, so a raft has none).
export type Item = { id: string, kind: string, dir: string, spend: { provenance.Spend } }

-- The commits of a log of many items by the item folder they changed (the folder's name is the id). Pure.
function boardprov.bucket(commits: { trail.Commit }): { [string]: { trail.Commit } }
	local out: { [string]: { trail.Commit } } = {}
	for _, c in commits do
		local id = string.match(c.path, "([^/]+)/[^/]+$")
		if id then
			local list = out[id] or {}
			out[id] = list
			table.insert(list, c)
		end
	end
	return out
end

type Read = {
	lives: { [string]: { trail.Commit } },
	marks: { [string]: provenance.Mark },
	people: { [string]: boolean },
	fronts: { [string]: provenance.Front },
}

-- The lives of `items` on the mainline of the checkout `dir`: nil without a registry or a log. An item with no commit
-- there gets none (`who` refuses it as "no history"; the board shows its stored rows alone).
local function readLives(items: { Item }, dir: string): Read?
	local head = who.head(dir)
	local reg = projects.at(head, dir)
	if not reg then
		return nil
	end
	local roots = projects.allRoots(reg)
	local specs: { string } = {}
	for _, r in roots do
		table.insert(specs, `{r}/issues`)
		table.insert(specs, `{r}/rafts`)
	end
	local dirs: { string } = {}
	for _, item in items do
		for _, d in trail.dirs(if item.kind == "raft" then "rafts" else "issues", item.id, roots) do
			table.insert(dirs, d)
		end
	end
	local log = process.exec("git", trail.logArgs(head, specs, true), { cwd = dir })
	if not log.ok then
		return nil
	end
	local commits = trail.parse(log.stdout, dirs, who.want)
	who.sideTrailers(commits, dir, true)
	local cuts, cutFiles = trail.cutFiles(head, dir)
	-- One streamed `git cat-file --batch` reads both document fronts and compaction map files.
	local batchSpecs: { string } = {}
	local seenSpec: { [string]: boolean } = {}
	local function addSpec(key: string)
		if not seenSpec[key] then
			seenSpec[key] = true
			table.insert(batchSpecs, key)
		end
	end
	for _, c in commits do
		if c.doc and c.status ~= "D" and string.match(c.path, "/provenance%.md$") == nil then
			addSpec(`{c.sha}:{c.path}`)
		end
	end
	for sha, mapPaths in cutFiles do
		for _, mp in mapPaths do
			addSpec(`{sha}:{mp}`)
		end
	end
	local blobs = who.batchBlobs(batchSpecs, dir)
	local renamedBySha: { [string]: { names: { [string]: boolean }? } } = {}
	for sha, mapPaths in cutFiles do
		local maps: { string } = {}
		local complete = #mapPaths > 0
		for _, mp in mapPaths do
			local body = blobs[`{sha}:{mp}`]
			if body == nil then
				complete = false
				break
			end
			table.insert(maps, body)
		end
		renamedBySha[sha] = { names = if complete then trail.renamed(maps) else nil }
	end
	local byId = boardprov.bucket(commits)
	local out: Read = { lives = {}, marks = {}, people = {}, fronts = {} }
	local all: { trail.Commit } = {}
	for _, item in items do
		local life, notes = trail.lifeOf(
			byId[item.id] or {},
			item.id,
			cuts,
			who.want,
			function(sha: string): boolean
				local entry = renamedBySha[sha]
				return entry ~= nil and trail.resets(entry.names, item.id)
			end
		)
		if #life > 0 then
			out.lives[item.id] = life
			out.marks[item.id] = who.mark(notes, trail.ambiguous(life))
			for _, c in life do
				table.insert(all, c)
			end
		end
	end
	out.fronts = who.fronts(all, dir, blobs)
	out.people = who.people(head, dir)
	return out
end

-- The entries of every item that has any, keyed by id. `dir` is the checkout whose history is read whenever `history.atTop`
-- holds (shallow clones included, matching `./zn who`); nil (a tree with no git of its own) leaves the stored rows alone.
-- An item whose `provenance.md` does not parse is named in `problems` and has no entry list; a git read error is named in
-- `problems` and falls back to stored rows alone; an item with neither history nor a row has no key.
function boardprov.read(items: { Item }, dir: string?, problems: { string }): { [string]: { Entry } }
	local read: Read = { lives = {}, marks = {}, people = {}, fronts = {} }
	if dir then
		local okRead, res = pcall(readLives, items, dir)
		if okRead then
			read = (res :: Read?) or read
		else
			table.insert(problems, `board provenance git read failed: {res}`)
		end
	end
	local none: provenance.Mark = { note = "", cut = false }
	local out: { [string]: { Entry } } = {}
	for _, item in items do
		local path = `{item.dir}/provenance.md`
		local rows: { provenance.Row } = {}
		local ok = true
		if fs.isFile(path) then
			local parsed, err = provenance.parse(fs.readFile(path))
			if parsed then
				rows = parsed
			else
				ok = false
				table.insert(problems, `{path} does not parse: {err}`)
			end
		end
		if ok then
			local entries = who.entries(
				read.lives[item.id] or {},
				read.people,
				rows,
				item.spend,
				read.fronts,
				read.marks[item.id] or none
			)
			if #entries > 0 then
				out[item.id] = entries
			end
		end
	end
	return out
end

return boardprov
