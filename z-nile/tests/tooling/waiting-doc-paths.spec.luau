--!strict
-- c0571: the not-done tickets of the six game trackers (pickman, portal, arcade, snake, invaders, asteroids) read their
-- docs where they are now. c0489 moved architecture.md and game-design.md out of each home's `.tracker/` folder, so an
-- acceptance file or check.sh still naming `.tracker/architecture.md` or `.tracker/game-design.md` fails on a missing
-- file. Reads only: it never changes a file. It fails with every offending `file:line`, and it must look at files
-- (a walk that finds none passes nothing).
local engine = require("@tests/lib/engine")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local PROJECTS = { "pickman", "portal", "arcade", "snake", "invaders", "asteroids" }
local STALE = { ".tracker/architecture.md", ".tracker/game-design.md" }

-- every file under a folder, as paths relative to the checkout's top
local function walk(path: string, out: { string })
	for _, name in fs.readDir(path) do
		local full = `{path}/{name}`
		if fs.isDir(full) then
			walk(full, out)
		else
			table.insert(out, full)
		end
	end
end

-- the files of every not-done ticket: issues/<id>/ and issues/active/<id>/ (done/ is skipped)
local function waitingFiles(): { string }
	local files: { string } = {}
	for _, project in PROJECTS do
		local issues = `{engine.TOP}/.trackers/{project}/issues`
		for _, name in fs.readDir(issues) do
			local full = `{issues}/{name}`
			if name == "done" or not fs.isDir(full) then
				continue
			end
			if name == "active" then
				for _, id in fs.readDir(full) do
					local ticket = `{full}/{id}`
					if fs.isDir(ticket) then
						local found: { string } = {}
						walk(ticket, found)
						for _, file in found do
							local rel = string.sub(file, #engine.TOP + 2)
							if
								string.find(rel, "/acceptance/", 1, true)
								or string.sub(rel, -9) == "/check.sh"
							then
								table.insert(files, file)
							end
						end
					end
				end
			else
				local found: { string } = {}
				walk(full, found)
				for _, file in found do
					local rel = string.sub(file, #engine.TOP + 2)
					if string.find(rel, "/acceptance/", 1, true) or string.sub(rel, -9) == "/check.sh" then
						table.insert(files, file)
					end
				end
			end
		end
	end
	table.sort(files)
	return files
end

return t.spec("waiting tickets' acceptance files and check.sh read the docs where they are", function(it)
	it("no not-done ticket names a .tracker/ architecture.md or game-design.md", function()
		local files = waitingFiles()
		t.assert(#files > 0, "the walk found no acceptance file or check.sh of a not-done ticket")
		local offenders: { string } = {}
		for _, file in files do
			local text = fs.readFile(file)
			local lineNo = 0
			for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
				lineNo += 1
				for _, stale in STALE do
					if string.find(line, stale, 1, true) then
						table.insert(offenders, `{string.sub(file, #engine.TOP + 2)}:{lineNo}`)
						break
					end
				end
			end
		end
		t.assert(
			#offenders == 0,
			`{#offenders} line(s) name a .tracker/ doc that c0489 moved (of {#files} files):\n{table.concat(
				offenders,
				"\n"
			)}`
		)
	end)
end)
