--!strict
-- c0441 AC1: main.luau is split into one lazy-loaded command module per dispatched command under
-- z-nile/engine/cmd/<name>.luau and acyclic shared helper modules under z-nile/engine/.
-- Requires only @tests/lib/* and @lune/* (z-design rule for z-nile acceptance specs).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local REQ = "require"

local function countTopLocals(text: string): number
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if string.match(line, "^local%s") ~= nil then
			n += 1
		end
	end
	return n
end

local function stripStrings(text: string): string
	local s = string.gsub(text, "%[=*%[.-%]=*%]", '""')
	s = string.gsub(s, '"[^"\n]*"', '""')
	s = string.gsub(s, "'[^'\n]*'", "''")
	s = string.gsub(s, "`[^`\n]*`", "``")
	return s
end

local function stripLineComments(text: string): string
	local out: { string } = {}
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		local stripped = string.gsub(line, "%-%-.*$", "")
		table.insert(out, stripped)
	end
	return table.concat(out, "\n")
end

local function walkLuau(dir: string, out: { string })
	local entries = fs.readDir(dir)
	table.sort(entries)
	for _, name in entries do
		local p = `{dir}/{name}`
		if fs.isDir(p) then
			walkLuau(p, out)
		elseif string.sub(name, -5) == ".luau" then
			table.insert(out, p)
		end
	end
end

local function resolveRelative(fromFile: string, spec: string): string?
	if string.sub(spec, 1, 6) == "@lune/" then
		return nil
	end
	local dir = string.match(fromFile, "^(.*)/[^/]+$") or "."
	local raw = `{dir}/{spec}`
	local parts: { string } = {}
	for seg in string.gmatch(raw, "[^/]+") do
		if seg == ".." then
			table.remove(parts)
		elseif seg ~= "." then
			table.insert(parts, seg)
		end
	end
	local base = table.concat(parts, "/")
	if fs.isFile(`{TOP}/{base}.luau`) then
		return `{base}.luau`
	elseif fs.isFile(`{TOP}/{base}/init.luau`) then
		return `{base}/init.luau`
	end
	return nil
end

return t.spec("c0441 split main.luau layout, lazy dispatch, and command parity", function(it)
	it("main.luau has <= 100 ^local lines and keeps all non-dispatch requires at the top", function()
		local mainText = fs.readFile(`{TOP}/z-nile/engine/main.luau`)
		local count = countTopLocals(mainText)
		t.expect(count <= 100).toBe(true)
		t.expect(string.find(mainText, "local USAGE = [[", 1, true) ~= nil).toBe(true)
		t.expect(string.find(mainText, "local READ_ONLY: { [string]: boolean } = {", 1, true) ~= nil)
			.toBe(true)
		t.expect(string.find(mainText, "local function flags(", 1, true) ~= nil).toBe(true)
		t.expect(string.find(mainText, "local DISPATCH:", 1, true) ~= nil).toBe(true)

		-- Walk main.luau lines: outside DISPATCH, every require(...) must appear before the first non-require code line
		local inDispatch = false
		local pastTopRequires = false
		local lateRequires: { string } = {}
		local reqPat = REQ .. "%s*%("
		local lineNo = 0
		for line in string.gmatch(mainText .. "\n", "([^\n]*)\n") do
			lineNo += 1
			local trimmed = string.match(line, "^%s*(.-)%s*$") or ""
			if string.sub(trimmed, 1, 15) == "local DISPATCH:" then
				inDispatch = true
			elseif inDispatch and line == "}" then
				inDispatch = false
			elseif not inDispatch then
				local code = string.gsub(trimmed, "%-%-.*$", "")
				code = string.match(code, "^%s*(.-)%s*$") or ""
				if code ~= "" then
					local isTopReq = string.match(code, `^local%s+[%w_]+%s*=%s*{REQ}%s*%(`) ~= nil
					if not pastTopRequires then
						if not isTopReq then
							pastTopRequires = true
						end
					elseif string.find(code, reqPat) ~= nil then
						table.insert(lateRequires, `line {lineNo}: {trimmed}`)
					end
				end
			end
		end
		t.expect(table.concat(lateRequires, "\n")).toBe("")
	end)

	it(
		"DISPATCH maps 1-to-1 to z-nile/engine/cmd/<name>.luau with literal requires and no usage cmd",
		function()
			local mainText = fs.readFile(`{TOP}/z-nile/engine/main.luau`)
			local dispatchBlock = string.match(mainText, "local DISPATCH:[^\n]*=%s*{\n(.-)\n}\n")
			t.expect(dispatchBlock ~= nil).toBe(true)
			local dispatched: { [string]: boolean } = {}
			local reqLiteralPat = REQ .. '%("%./cmd/([%w%-]+)"%)'
			for name in string.gmatch(dispatchBlock or "", reqLiteralPat) do
				dispatched[name] = true
			end
			local cmdDir = `{TOP}/z-nile/engine/cmd`
			t.expect(fs.isDir(cmdDir)).toBe(true)
			local onDisk: { [string]: boolean } = {}
			local diskCount = 0
			for _, entry in fs.readDir(cmdDir) do
				if string.sub(entry, -5) == ".luau" then
					local stem = string.sub(entry, 1, -6)
					onDisk[stem] = true
					diskCount += 1
				end
			end
			t.expect(diskCount >= 55).toBe(true)
			t.expect(dispatched["usage"]).toBe(nil)
			t.expect(onDisk["usage"]).toBe(nil)
			local missing: { string } = {}
			for name in dispatched do
				if not onDisk[name] then
					table.insert(missing, `dispatched but missing file: cmd/{name}.luau`)
				end
			end
			for name in onDisk do
				if not dispatched[name] then
					table.insert(missing, `file on disk not in DISPATCH: cmd/{name}.luau`)
				end
			end
			table.sort(missing)
			t.expect(table.concat(missing, "\n")).toBe("")
		end
	)

	it(
		"engine require graph is acyclic, resolves cleanly, never requires main.luau, and keeps <= 150 ^local",
		function()
			local absFiles: { string } = {}
			walkLuau(`{TOP}/z-nile/engine`, absFiles)
			t.expect(#absFiles > 60).toBe(true)
			local deps: { [string]: { string } } = {}
			local problems: { string } = {}
			local reqPat = REQ .. '%s*%(%s*"([^"]+)"%s*%)'
			local dynPat = REQ .. "%s*%(%s*([^%)\"'%s][^%)]*)%)"
			for _, abs in absFiles do
				local rel = string.sub(abs, #TOP + 2)
				local text = fs.readFile(abs)
				local locals = countTopLocals(text)
				if locals > 150 then
					table.insert(problems, `{rel}: {locals} ^local lines > 150`)
				end
				if string.sub(rel, 1, 18) == "z-nile/engine/cmd/" then
					if
						string.find(text, "function cmd.", 1, true) ~= nil
						or string.find(text, "cmd[", 1, true) ~= nil
					then
						table.insert(problems, `{rel}: still defines cmd.<name>`)
					end
				end
				local code = stripLineComments(text)
				local list: { string } = {}
				for spec in string.gmatch(code, reqPat) do
					if string.sub(spec, 1, 6) ~= "@lune/" and not string.find(spec, "{", 1, true) then
						local target = resolveRelative(rel, spec)
						if not target then
							table.insert(problems, `{rel}: unresolved {REQ}("{spec}")`)
						else
							if target == "z-nile/engine/main.luau" then
								table.insert(problems, `{rel}: requires main.luau`)
							end
							if
								string.sub(target, 1, 18) == "z-nile/engine/cmd/"
								and rel ~= "z-nile/engine/main.luau"
								and not (rel == "z-nile/engine/cmd/sync.luau" and target == "z-nile/engine/cmd/reap.luau")
								and not (
									rel == "z-nile/engine/cmd/rework.luau"
									and target == "z-nile/engine/cmd/stop.luau"
								)
							then
								table.insert(problems, `{rel}: unexpected require of command module {target}`)
							end
							table.insert(list, target)
						end
					end
				end
				for arg in string.gmatch(stripStrings(code), dynPat) do
					if arg ~= "" then
						table.insert(problems, `{rel}: dynamic {REQ}({arg})`)
					end
				end
				deps[rel] = list
			end
			-- Cycle detection across z-nile/engine/
			local state: { [string]: number } = {}
			local function dfs(node: string, stack: { string })
				state[node] = 1
				local nexts: { string } = deps[node] or {}
				for _, nxt in nexts do
					if state[nxt] == 1 then
						table.insert(problems, `cycle: {table.concat(stack, " -> ")} -> {nxt}`)
					elseif state[nxt] == nil and deps[nxt] ~= nil then
						local nextStack = table.clone(stack)
						table.insert(nextStack, nxt)
						dfs(nxt, nextStack)
					end
				end
				state[node] = 2
			end
			for rel in deps do
				if state[rel] == nil then
					dfs(rel, { rel })
				end
			end
			table.sort(problems)
			t.expect(table.concat(problems, "\n")).toBe("")
		end
	)

	it("lazy loading isolates command modules and preserves command stdout and exit codes", function()
		local f = trackerfix.new("c0441-split", {
			[".trackers/next"] = "issue 1000 alpha-bravo-charlie\nraft 1000 delta-echo-foxtrot\n",
		})
		-- Parity smoke on standard commands
		local help = fixture.exec(f.main, "bash", { "./zn", "--help" })
		t.expect(help.ok).toBe(true)
		t.expect(string.find(help.stdout, "usage: ./zn <command>", 1, true) ~= nil).toBe(true)

		local bogus = fixture.exec(f.main, "bash", { "./zn", "no-such-command" })
		t.expect(bogus.ok).toBe(false)
		t.expect(bogus.code).toBe(1)
		t.expect(string.find(bogus.stdout, "usage: ./zn <command>", 1, true) ~= nil).toBe(true)

		local stamp = fixture.exec(f.main, "bash", { "./zn", "stamp", "new" })
		t.expect(stamp.ok).toBe(true)
		t.expect(string.match(stamp.stdout, "^new%-[a-z]+%-[a-z]+%-[a-z]+\n$") ~= nil).toBe(true)

		local audit = fixture.exec(f.main, "bash", { "./zn", "audit" })
		t.expect(audit.ok).toBe(true)

		local badFind = fixture.exec(f.main, "bash", { "./zn", "find", "c9999" })
		t.expect(badFind.ok).toBe(false)
		t.expect(badFind.code).toBe(1)

		-- Lazy loading proof: break cmd/metrics.luau at load time; list and stamp still pass, metrics fails
		local metricsPath = `{f.main}/z-nile/engine/cmd/metrics.luau`
		t.expect(fs.isFile(metricsPath)).toBe(true)
		fs.writeFile(metricsPath, '--!strict\nerror("c0441-lazy-boom")\n')

		local listAfter = fixture.exec(f.main, "bash", { "./zn", "list" })
		t.expect(listAfter.ok).toBe(true)

		local metricsAfter = fixture.exec(f.main, "bash", { "./zn", "metrics" })
		t.expect(metricsAfter.ok).toBe(false)
		t.expect(string.find(metricsAfter.stderr .. metricsAfter.stdout, "c0441-lazy-boom", 1, true) ~= nil)
			.toBe(true)
	end)
end)
