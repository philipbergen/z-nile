--!strict
-- E1: scan every unfinished and finished check.sh in the repository with the proposed static path & sequestration lint
-- rules to measure true positives and check for false positives before finalizing c0463's Design.
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("@znile/engine/projects")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")) .. "/"

local function isRootCd(s: string): boolean
	return string.find(s, 'cd%s+"?%$ZN_ROOT"?') ~= nil
		or string.find(s, 'cd%s+"?%${ZN_ROOT}"?') ~= nil
		or string.find(s, "cd%s+[\"']?%$%(%s*git%s+rev%-parse%s+%-%-show%-toplevel") ~= nil
end

local function hasHexDigest(s: string): boolean
	for hex in string.gmatch(s, "%f[%x](%x+)%f[^%x]") do
		if #hex == 40 or #hex == 64 then
			return true
		end
	end
	return false
end

local function hasHashCmd(s: string): boolean
	return string.find(s, "git%s+hash%-object") ~= nil
		or string.find(s, "%f[%w_]shasum%f[^%w_]") ~= nil
		or string.find(s, "%f[%w_]sha256sum%f[^%w_]") ~= nil
		or string.find(s, "%f[%w_]sha1sum%f[^%w_]") ~= nil
		or string.find(s, "openssl%s+dgst") ~= nil
end

local function hasMergeBasePin(s: string): boolean
	return (string.find(s, "git%s+hash%-object") ~= nil and string.find(s, "git%s+rev%-parse") ~= nil)
		or (
			string.find(s, "git%s+diff") ~= nil
			and (string.find(s, "merge%-base") ~= nil or string.find(s, "origin/main") ~= nil)
		)
end

local function stripCommentsAndLabels(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if string.find(line, "^%s*#") then
			table.insert(out, "")
		else
			local s = string.gsub(line, "%s+#%s.*$", "")
			s = string.gsub(s, '^(%s*check%s+)"[^"]*"', "%1 ")
			s = string.gsub(s, '([%s;&|(]check%s+)"[^"]*"', "%1 ")
			table.insert(out, s)
		end
	end
	return out
end

-- Extract balanced $( ... ) substitutions on a line: returns { { startPos, endPos, body } }
local function findCmdSubs(line: string): { { s: number, e: number, body: string } }
	local out = {}
	local i, n = 1, #line
	while i <= n do
		local open = string.find(line, "$(", i, true)
		if not open then
			break
		end
		local depth, j = 1, open + 2
		while j <= n and depth > 0 do
			local c = string.sub(line, j, j)
			if c == "(" then
				depth += 1
			elseif c == ")" then
				depth -= 1
			end
			j += 1
		end
		if depth == 0 then
			table.insert(out, { s = open, e = j - 1, body = string.sub(line, open + 2, j - 2) })
			i = open + 2 -- also inspect nested $(...)
		else
			break
		end
	end
	return out
end

local function znFindSubcmd(body: string): string?
	-- Ignore echo/printf/grep mentions
	local trimmed = string.match(body, "^%s*(.-)%s*$") or ""
	if string.match(trimmed, "^echo%s") or string.match(trimmed, "^printf%s") then
		return nil
	end
	local sub = string.match(body, "[\"']?[^%s;|&()\"']*[/]zn[\"']?%s+(find)%f[^%w_]")
		or string.match(body, "[\"']?[^%s;|&()\"']*[/]zn[\"']?%s+(members)%f[^%w_]")
		or string.match(body, "^%s*zn%s+(find)%f[^%w_]")
		or string.match(body, "^%s*zn%s+(members)%f[^%w_]")
		or string.match(body, "[;&|(]%s*zn%s+(find)%f[^%w_]")
		or string.match(body, "[;&|(]%s*zn%s+(members)%f[^%w_]")
		or string.match(body, "[\"']?[^%s;|&()\"']*tracker%.sh[\"']?%s+(find)%f[^%w_]")
		or string.match(body, "[\"']?[^%s;|&()\"']*tracker%.sh[\"']?%s+(members)%f[^%w_]")
	return sub
end

local function checkZnFind(text: string): { string }
	local bad: { string } = {}
	local lines = stripCommentsAndLabels(text)
	local homeFindVars: { [string]: string } = {}
	local inRoot = false
	for _, line in lines do
		if isRootCd(line) and not string.find(line, "^%s*%(") and not string.find(line, "%$%(") then
			inRoot = true
		end
		-- Track home-frame find/members variable assignments
		local assignVar, assignRhs = string.match(line, "^%s*([%a_][%w_]*)=(.+)$")
		if not assignVar then
			assignVar, assignRhs = string.match(line, "^%s*local%s+([%a_][%w_]*)=(.+)$")
		end
		if assignVar and assignRhs then
			local subs = findCmdSubs(assignRhs)
			local assignedHomeFind: string? = nil
			if string.find(assignRhs, '^"?%$%(') then
				for _, sub in subs do
					if sub.s <= 2 then
						local cmd = znFindSubcmd(sub.body)
						if cmd and not inRoot and not isRootCd(sub.body) then
							assignedHomeFind = cmd
						end
					end
				end
			end
			homeFindVars[assignVar] = assignedHomeFind
		end
		local forVar, forRest = string.match(line, "%f[%w_]for%s+([%a_][%w_]*)%s+in%s+(.+)$")
		if forVar and forRest then
			for _, sub in findCmdSubs(forRest) do
				local cmd = znFindSubcmd(sub.body)
				if cmd and not inRoot and not isRootCd(sub.body) then
					homeFindVars[forVar] = cmd
				end
			end
		end
		-- Check direct inline $ZN_ROOT/$(... zn find/members ...)
		for _, sub in findCmdSubs(line) do
			local cmd = znFindSubcmd(sub.body)
			if cmd and not inRoot and not isRootCd(sub.body) then
				local before = string.sub(line, 1, sub.s - 1)
				if
					string.find(before, '%$ZN_ROOT/"?$') ~= nil
					or string.find(before, '%${ZN_ROOT}/"?$') ~= nil
					or string.find(before, '%$ZN_ROOT"/"?$') ~= nil
				then
					table.insert(bad, `zn-find-prefix: inline $ZN_ROOT/$({cmd})`)
				end
			end
		end
		-- Check variable prefix $ZN_ROOT/$VAR
		for var, cmd in homeFindVars do
			if
				string.find(line, "%$ZN_ROOT/%$" .. var .. "%f[^%w_]") ~= nil
				or string.find(line, "%$ZN_ROOT/%${" .. var .. "}") ~= nil
				or string.find(line, "%${ZN_ROOT}/%$" .. var .. "%f[^%w_]") ~= nil
				or string.find(line, "%${ZN_ROOT}/%${" .. var .. "}") ~= nil
				or string.find(line, '%$ZN_ROOT"/"?%$' .. var .. "%f[^%w_]") ~= nil
			then
				table.insert(bad, `zn-find-prefix: $ZN_ROOT/${var} (from zn {cmd})`)
			end
		end
	end
	return bad
end

local function isSequesteredSubpath(sub: string): boolean
	return sub == "check.sh" or sub == "acceptance" or string.sub(sub, 1, 11) == "acceptance/"
end

local function checkSequestration(text: string): { string }
	local bad: { string } = {}
	local lines = stripCommentsAndLabels(text)
	-- Find variable bindings to $HERE/<subpath>
	local hereVars: { [string]: string } = {} -- var -> subpath under HERE
	local refs: { { label: string, token: string, varName: string?, line: string } } = {}
	for _, line in lines do
		-- Skip echo/printf message lines? Better: check tokens outside echo/printf messages
		-- Record VAR="$HERE/<subpath>"
		local v, sub = string.match(line, '^%s*([%a_][%w_]*)="?%$HERE/([^"%s;]+)"?')
		if not v then
			v, sub = string.match(line, '^%s*([%a_][%w_]*)="?%${HERE}/([^"%s;]+)"?')
		end
		if v and sub and not isSequesteredSubpath(sub) then
			hereVars[v] = sub
		end
		-- Direct $HERE/<subpath> references (not write redirections)
		for at, sub2 in string.gmatch(line, "()%$HERE/([^\"%s;|&<>`']+)") do
			local before = string.sub(line, 1, (at :: number) - 1)
			local isWrite = string.find(before, '[12&]?>+>?%s*"?$') ~= nil
				or string.find(before, '>|%s*"?$') ~= nil
			if not isWrite and not isSequesteredSubpath(sub2) then
				table.insert(refs, { label = sub2, token = `$HERE/{sub2}`, varName = v, line = line })
			end
		end
		-- Direct experiments/ or proofs/ references (excluding negative pathspecs :! and :(exclude) and echo/printf)
		for at, kind, rest in string.gmatch(line, "()([%w%$%{%}%._/%-]*)(experiments/[^\"%s;|&<>`']+)") do
			local full = kind .. rest
			local before = string.sub(line, 1, (at :: number) - 1)
			local isExclude = string.sub(full, 1, 2) == ":!"
				or string.find(full, ":(exclude)", 1, true) ~= nil
			local isEcho = string.find(before, "%f[%w_]echo%s+[^;|&]*$") ~= nil
				or string.find(before, "%f[%w_]printf%s+[^;|&]*$") ~= nil
			local isWrite = string.find(before, '[12&]?>+>?%s*"?$') ~= nil
			local isHereAlready = string.find(kind, "%$HERE/$") ~= nil
			if not isExclude and not isEcho and not isWrite and not isHereAlready then
				table.insert(refs, { label = rest, token = full, line = line })
			end
		end
		for at, kind, rest in string.gmatch(line, "()([%w%$%{%}%._/%-]*)(proofs/[^\"%s;|&<>`']+)") do
			local full = kind .. rest
			local before = string.sub(line, 1, (at :: number) - 1)
			local isExclude = string.sub(full, 1, 2) == ":!"
				or string.find(full, ":(exclude)", 1, true) ~= nil
			local isEcho = string.find(before, "%f[%w_]echo%s+[^;|&]*$") ~= nil
				or string.find(before, "%f[%w_]printf%s+[^;|&]*$") ~= nil
			local isWrite = string.find(before, '[12&]?>+>?%s*"?$') ~= nil
			local isHereAlready = string.find(kind, "%$HERE/$") ~= nil
			if not isExclude and not isEcho and not isWrite and not isHereAlready then
				table.insert(refs, { label = rest, token = full, line = line })
			end
		end
	end
	local seen: { [string]: boolean } = {}
	for _, r in refs do
		if not seen[r.label] then
			seen[r.label] = true
			local baseName = string.match(r.label, "([^/]+)$") or r.label
			-- Check if pinned on any line mentioning this file (or on its own bash -c line via $1)
			local pinned = false
			if hasHashCmd(r.line) and hasHexDigest(r.line) then
				-- Check that hash cmd mentions this basename or positional param
				if
					string.find(r.line, baseName, 1, true) ~= nil
					and (
						string.find(r.line, `hash%-object[^;|&]*{baseName}`) ~= nil
						or string.find(r.line, `shasum[^;|&]*%$1`) ~= nil
						or string.find(r.line, `sha256sum[^;|&]*%$1`) ~= nil
					)
				then
					pinned = true
				end
			end
			if not pinned then
				for _, l in lines do
					if
						(
							string.find(l, baseName, 1, true) ~= nil
							or (r.varName and string.find(l, "$" .. r.varName, 1, true) ~= nil)
						) and ((hasHashCmd(l) and hasHexDigest(l)) or hasMergeBasePin(l))
					then
						pinned = true
						break
					end
				end
			end
			if not pinned then
				table.insert(bad, `branch-editable: {r.token}`)
			end
		end
	end
	return bad
end

local reg = projects.load(string.sub(TOP, 1, -2), true)
local unfinishedHits, doneHits = {}, {}
local unfinishedCount, doneCount = 0, 0

for _, r in projects.roots(reg) do
	for _, kind in { "issues", "rafts" } do
		for _, state in { "", "active/", "done/" } do
			local rel = `{r}/{kind}/{state}`
			if fs.isDir(TOP .. rel) then
				for _, id in fs.readDir(TOP .. rel) do
					if string.match(id, "^[fdcR]%d%d%d%d$") then
						local file = `{rel}{id}/check.sh`
						local doc = `{rel}{id}/{id}.md`
						local closed = false
						if fs.isFile(TOP .. doc) then
							local dt = fs.readFile(TOP .. doc)
							if string.find(dt, "\nstatus:%s*closed") then
								closed = true
							end
						end
						if fs.isFile(TOP .. file) and not closed then
							local text = fs.readFile(TOP .. file)
							local probs = {}
							for _, p in checkZnFind(text) do
								table.insert(probs, p)
							end
							for _, p in checkSequestration(text) do
								table.insert(probs, p)
							end
							if state == "done/" then
								doneCount += 1
								if #probs > 0 then
									table.insert(doneHits, `{file}: {table.concat(probs, "; ")}`)
								end
							else
								unfinishedCount += 1
								if #probs > 0 then
									table.insert(unfinishedHits, `{file}: {table.concat(probs, "; ")}`)
								end
							end
						end
					end
				end
			end
		end
	end
end

table.sort(unfinishedHits)
table.sort(doneHits)
print(`Unfinished (non-closed) check.sh scanned: {unfinishedCount}, hits: {#unfinishedHits}`)
for _, h in unfinishedHits do
	print("  " .. h)
end
print(`Done check.sh scanned: {doneCount}, hits: {#doneHits}`)
for _, h in doneHits do
	print("  " .. h)
end
