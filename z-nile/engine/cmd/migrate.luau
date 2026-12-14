--!strict
-- Tracker CLI command `migrate`, split from z-nile/engine/main.luau (c0441).
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local process = require("@lune/process")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local store = require("../store")

-- Converts documents that still carry their slug in the filename (legacy layout) to `<ID>.md` with
-- `slug:` in the frontmatter. It scans directories itself and never goes through `store.find`,
-- which rejects the legacy layout, so it runs against either version of the store.
return function(_pos: { string }, _opts: cliLib.Opts, _usage: string)
	gitroot.refuseInMainCheckout("migrate")
	local ambiguous = false
	-- every project root's three folders of each kind (c0114)
	local folders: { { root: string, kind: string, state: string } } = {}
	for _, r in store.roots() do
		for _, k in { "issues", "rafts" } do
			for _, st in { "", "active/", "done/" } do
				table.insert(folders, { root = r, kind = k, state = st })
			end
		end
	end
	for _, folder in folders do
		local kind, state = folder.kind, folder.state
		do
			local base = `{folder.root}/{kind}/{state}`
			if fs.isDir(base) then
				local names = fs.readDir(base)
				table.sort(names)
				for _, id in names do
					local isId = if kind == "rafts" then store.isRaftId(id) else store.isIssueId(id)
					local dir = base .. id
					if isId and fs.isDir(dir) then
						local files: { string } = {}
						local hasNew = false
						for _, name in fs.readDir(dir) do
							if name == `{id}.md` then
								hasNew = true
							elseif string.match(name, `^{id}%-.+%.md$`) then
								table.insert(files, name)
							end
						end
						if #files > 0 and (hasNew or #files > 1) then
							stdio.ewrite(`{dir}: ambiguous documents: {table.concat(files, ", ")}\n`)
							ambiguous = true
						elseif #files == 1 then
							local old, new = `{dir}/{files[1]}`, `{dir}/{id}.md`
							local slug = string.match(files[1], `^{id}%-(.+)%.md$`) :: string
							if not string.match(fs.readFile(old), "^%-%-%-\n") then
								-- nothing to add the slug to: report it and leave the document alone
								stdio.ewrite(`{old}: no frontmatter; add one (id, title, slug) by hand\n`)
								ambiguous = true
								continue
							end
							if sh.run("git", { "ls-files", "--error-unmatch", old }).ok then
								sh.git({ "mv", old, new })
							else
								fs.move(old, new)
							end
							local current = store.readFront(new).slug
							if not current or current == "" then
								store.setFront(new, "slug", slug)
							end
							print(`{old} -> {new}`)
						end
					end
				end
			end
		end
	end
	if ambiguous then
		process.exit(1)
	end
end
