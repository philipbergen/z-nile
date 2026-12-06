--!strict
-- c0280: the history of one ticket, read from git and the record. The one reader of `./zn who` and of the board
-- (c0284). Git is read here: the item's life on the mainline (one `git log` through trail), every author's email (one
-- `git log --format=%ae`), the Co-Authored-By values of each merge's second parent (one `git log --no-walk --stdin`),
-- and the document's status word and `raft:` after each of its commits (one streamed `git cat-file --batch` for any
-- number of commits, so the board reads every item's in the same process). The pure functions of provenance turn it
-- into entries.
local process = require("@lune/process")
local task = require("@lune/task")

local ledger = require("./ledger")
local provenance = require("./provenance")
local spend = require("./spend")
local store = require("./store")
local trail = require("./trail")

local who = {}

-- `dir` is the checkout git runs in (c0284: the board reads the checkout it was given); nil is the current folder.
local function git(args: { string }, dir: string?): string?
	local r = if dir then process.exec("git", args, { cwd = dir }) else process.exec("git", args)
	return if r.ok then r.stdout else nil
end

-- the names `trail.read` is asked for: an item's document and its record
function who.want(name: string): boolean
	return trail.isDoc(name) or name == "provenance.md"
end

-- The history `who` reads: the published mainline (`origin/main`), else this checkout's `HEAD`. A worktree's own
-- unpublished commits are not history yet, and a branch's `done` commit is no merge.
function who.head(dir: string?): string
	return if git({ "rev-parse", "--verify", "-q", "origin/main" }, dir) ~= nil then "origin/main" else "HEAD"
end

-- Every commit author's email on `head`, lower-cased: a person is whoever commits, so a Co-Authored-By trailer with one
-- of these is a person's, not an agent's (E3). One `git log` for the whole history.
function who.people(head: string, dir: string?): { [string]: boolean }
	local out: { [string]: boolean } = {}
	for email in string.gmatch(git({ "log", "--format=%ae", head }, dir) or "", "[^\n]+") do
		out[string.lower(email)] = true
	end
	return out
end

-- Reads blobs for `<sha>:<path>` keys in one streamed `git cat-file --batch` in `dir` (c0284: shared by document fronts
-- and compaction map files so a board build runs one `cat-file --batch`). Non-blob objects advance the stream without
-- returning a body (so a gitlink/tree map entry fails closed as unreadable); non-zero exit raises.
function who.batchBlobs(specs: { string }, dir: string?): { [string]: string }
	local out: { [string]: string } = {}
	if #specs == 0 then
		return out
	end
	-- Streamed: process.exec writes all of stdin before reading stdout, which deadlocks against git's output on large
	-- requests. Write from a task, close stdin, read chunks until EOF, then reap status.
	local child = process.create("git", { "cat-file", "--batch" }, if dir then { cwd = dir } else {})
	task.spawn(function()
		pcall(function()
			child.stdin:write(table.concat(specs, "\n") .. "\n")
		end)
		pcall(function()
			child.stdin:close()
		end)
	end)
	local parts: { string } = {}
	while true do
		local chunk = child.stdout:read()
		if not chunk or chunk == "" then
			break
		end
		table.insert(parts, chunk)
	end
	local st = child:status()
	if not st.ok then
		error(`git cat-file --batch exited with code {st.code}`, 0)
	end
	local text, pos = table.concat(parts), 1
	for _, key in specs do
		local eol = string.find(text, "\n", pos, true)
		if not eol then
			break
		end
		local header = string.sub(text, pos, eol - 1)
		pos = eol + 1
		local objType, sizeStr = string.match(header, "^%x+ (%a+) (%d+)$")
		local size = if sizeStr then tonumber(sizeStr) else nil
		if size then
			local body = string.sub(text, pos, pos + size - 1)
			pos += size + 1
			if objType == "blob" then
				out[key] = body
			end
		end
	end
	return out
end

-- The document's status word and `raft:` after each of `commits`' document changes (an add or a modify; a delete has
-- none), keyed `<sha>:<path>`, from one streamed `git cat-file --batch` (or pre-read `blobs` from `who.batchBlobs`).
-- When `blobs` is nil, a git failure falls back to `{}` (c0280 contract for `cmd.who`).
function who.fronts(
	commits: { trail.Commit },
	dir: string?,
	blobs: { [string]: string }?
): { [string]: provenance.Front }
	local specs: { string } = {}
	local seen: { [string]: boolean } = {}
	for _, c in commits do
		local key = `{c.sha}:{c.path}`
		if
			c.doc
			and c.status ~= "D"
			and not seen[key]
			and string.match(c.path, "/provenance%.md$") == nil
		then
			seen[key] = true
			table.insert(specs, key)
		end
	end
	local out: { [string]: provenance.Front } = {}
	if #specs == 0 then
		return out
	end
	local read: { [string]: string }
	if blobs ~= nil then
		read = blobs
	else
		local ok, fetched = pcall(who.batchBlobs, specs, dir)
		if not ok then
			return out
		end
		read = fetched
	end
	for _, key in specs do
		local body = read[key]
		if body then
			local front = store.frontOf(body)
			out[key] = { status = front.status or "", raft = front.raft or "" }
		end
	end
	return out
end

-- Sets `sideTrailers` on every merge commit of `life`: the Co-Authored-By values of its second parent (the top layer of
-- a `--no-ff` landing, which `./zn finish` committed with the agent's trailer). One batched `git log --no-walk`.
-- Raises on non-zero exit when `strict` is true (`boardprov.luau`); otherwise leaves `sideTrailers` empty `{}` (c0280).
function who.sideTrailers(life: { trail.Commit }, dir: string?, strict: boolean?)
	local want: { string } = {}
	local seen: { [string]: boolean } = {}
	for _, c in life do
		local parents = c.parents or {}
		if #parents >= 2 and c.sideTrailers == nil and not seen[parents[2]] then
			seen[parents[2]] = true
			table.insert(want, parents[2])
		end
	end
	if #want == 0 then
		return
	end
	-- one process for every merge: `@@<sha>` then that commit's Co-Authored-By values
	local r = process.exec("git", {
		"log",
		"--no-walk=unsorted",
		"--stdin",
		"--format=@@%H%n%(trailers:key=Co-Authored-By,valueonly,unfold,separator=%x1f)",
	}, { cwd = dir, stdio = { stdin = table.concat(want, "\n") .. "\n" } })
	if not r.ok and strict then
		error(`git log --no-walk exited with code {r.code}`, 0)
	end
	local bySha: { [string]: { string } } = {}
	if r.ok then
		local current: { string }? = nil
		for line in string.gmatch(r.stdout, "[^\n]+") do
			local sha = string.match(line, "^@@(%x+)$")
			if sha then
				local fresh: { string } = {}
				bySha[sha] = fresh
				current = fresh
			elseif current then
				for value in string.gmatch(line, "[^\31]+") do
					table.insert(current, value)
				end
			end
		end
	end
	for _, c in life do
		local parents = c.parents or {}
		if #parents >= 2 and c.sideTrailers == nil then
			c.sideTrailers = bySha[parents[2]] or {}
		end
	end
end

-- Reads an issue's spend rows (`spend.md` plus `spend.d/*.tsv`) via `spend.rowsIn` without throwing, returning
-- `(rows, nil)` mapped to `provenance.Spend`, or `(nil, err)` on parse failure.
function who.spendOf(dir: string): ({ provenance.Spend }?, string?)
	local ok, result = pcall(spend.rowsIn, dir)
	if not ok then
		return nil, tostring(result)
	end
	local out: { provenance.Spend } = {}
	for _, r in result :: { ledger.Row } do
		table.insert(out, { when = r.when, phase = r.phase, model = r.model })
	end
	return out, nil
end

-- The note a cut or an ambiguous life carries, as `capture` prints it; "" for a plain life.
function who.mark(notes: { trail.Cut }, ambiguous: boolean): provenance.Mark
	local parts: { string } = {}
	for _, note in notes do
		table.insert(parts, `history before {note.sha} not followed: it changed {note.file}`)
	end
	if ambiguous then
		table.insert(parts, "ambiguous: two items held this id at once")
	end
	return { note = table.concat(parts, "; "), cut = #notes > 0 }
end

-- Reads `id`'s life on `head`, the mainline: the commits (side trailers set) and the note of a cut or ambiguous life; or
-- nil and why when the id has no history there.
function who.life(id: string, head: string): ({ trail.Commit }?, provenance.Mark, string?)
	local kind = if string.sub(id, 1, 1) == "R" then "rafts" else "issues"
	local commits, notes = trail.read(kind, id, who.want, head, nil, true)
	local hasDoc = false
	local seen: { trail.Commit } = commits or {}
	for _, c in seen do
		hasDoc = hasDoc or c.doc
	end
	if commits == nil or not hasDoc then
		return nil, { note = "", cut = false }, `no history for {id} on {head}`
	end
	who.sideTrailers(commits)
	return commits, who.mark(notes, trail.ambiguous(commits)), nil
end

-- The history of one item as entries, oldest first: the git side from `life` (`who.life`'s answer), the stored `rows`
-- and the spend rows `spendRows` (file order), `fronts` from `who.fronts` (for the board: one call for every item).
function who.entries(
	life: { trail.Commit },
	people: { [string]: boolean },
	rows: { provenance.Row },
	spendRows: { provenance.Spend },
	fronts: { [string]: provenance.Front },
	mark: provenance.Mark
): { provenance.Entry }
	local derived = provenance.select(life, people, fronts, mark)
	return provenance.merge(derived, rows, provenance.workerOf(provenance.workerRow(spendRows)))
end

return who
