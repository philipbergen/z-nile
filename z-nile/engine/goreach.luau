--!strict
-- Canonical Engine Luau reach, runtime-load, line-count, and command inventory analyzer (c0447).
-- Pure over file texts, parsed registry, .luaurc alias maps, and optional base-ref file set;
-- filesystem and git reads live only in goreach.load.
local fs = require("@lune/fs")
local process = require("@lune/process")
local projects = require("./projects")
local scan = require("./scan")
local serde = require("@lune/serde")

local goreach = {}

export type SpecTree = { name: string, dir: string, home: string, kind: "live" | "tracker" }
export type StringTok = { text: string, quote: string, startPos: number, endPos: number, line: number }
export type RequireRef = { spec: string, dynamic: boolean, line: number }
export type TrackerMeta = { closed: boolean, design: string, deps: { string }, touched: { string } }
export type TreeCounts = {
	name: string,
	total: number,
	reaching: number,
	naming: number,
	throughHelper: number,
	clean: number,
}
export type HelperEntry = { file: string, modules: { string } }
export type CommandEntry = { name: string, form: "Go" | "Luau", note: string? }
export type LineCount = { dir: string, files: number, lines: number }
export type AnalysisInput = {
	registry: projects.Registry,
	files: { [string]: string },
	aliasesByHome: { [string]: { [string]: string } },
	baseEngineFiles: { [string]: boolean }?,
	trackerMeta: { [string]: TrackerMeta }?,
	hasBoundedPl: boolean?,
}
export type AnalysisResult = {
	commands: { CommandEntry },
	lineCounts: { LineCount },
	trees: { TreeCounts },
	namingHelpers: { HelperEntry },
	throughHelpers: { HelperEntry },
	bothFormSpecs: { string },
	reachByFile: { [string]: { string } },
	problems: { string },
}

local ENGINE_DIRS = { "z-nile/engine", "z-nile/lib", "scripts" }
local ENGINE_ALIAS_PREFIXES = { "@znile/engine/", "@znile/lib/", "@scripts/" }

-- Documented non-parity classes excluded from bothFormSpecs (c0447 Design §1).
local PARITY_EXCLUDED: { [string]: boolean } = {
	-- 1. Bash-wrapper / harness / child-runner specs
	["z-nile/tests/acceptance/f0480/path-dispatch.spec.luau"] = true,
	["z-nile/tests/acceptance/c0191/engine-cpu.spec.luau"] = true,
	["z-nile/tests/acceptance/c0500/isolated-pins.spec.luau"] = true,
	["z-nile/tests/acceptance/c0500/tooling-specs.spec.luau"] = true,
	["z-nile/tests/acceptance/c0447/go-parity.spec.luau"] = true,
	-- 3. Legacy .git-less .trackers/ sandbox specs (refused by Go host.Locate N8)
	["z-nile/tests/tooling/audit-spec-left.spec.luau"] = true,
	["z-nile/tests/tooling/metrics-rounds.spec.luau"] = true,
	["z-nile/tests/acceptance/c0084/metrics-phases.spec.luau"] = true,
}

local LIVE_HELPER = "z-nile/tests/lib/live.luau"

local function countNewlines(s: string): number
	local _, n = string.gsub(s, "\n", "")
	return n
end

local function normalizePath(path: string): string
	local parts: { string } = {}
	for part in string.gmatch(path, "[^/]+") do
		if part == ".." then
			if #parts == 0 or parts[#parts] == ".." then
				table.insert(parts, "..")
			else
				table.remove(parts)
			end
		elseif part ~= "." then
			table.insert(parts, part)
		end
	end
	return table.concat(parts, "/")
end

local function dirname(path: string): string
	return string.match(path, "^(.*)/[^/]*$") or "."
end

local function isInit(path: string): boolean
	return path == "init.luau" or string.sub(path, -10) == "/init.luau"
end

local function underDir(path: string, dir: string): boolean
	return string.sub(path, 1, #dir + 1) == dir .. "/"
end

local function longBracketClose(src: string, at: number): (number?, number?, string?)
	local eq = string.match(src, "^%[(=*)%[", at)
	if not eq then
		return nil, nil, nil
	end
	local openEnd = at + #eq + 1
	local _, closeEnd = string.find(src, "]" .. eq .. "]", openEnd + 1, true)
	return closeEnd or #src, openEnd, eq
end

-- True iff `path` is a .luau file under z-nile/engine/, z-nile/lib/, or scripts/.
function goreach.isEngineLuau(path: string): boolean
	if string.sub(path, -5) ~= ".luau" then
		return false
	end
	return underDir(path, "z-nile/engine") or underDir(path, "z-nile/lib") or underDir(path, "scripts")
end

-- All registered live and tracker spec trees in deterministic order.
function goreach.specTrees(reg: projects.Registry): { SpecTree }
	local out: { SpecTree } = {
		{ name = "z-nile/tests/tooling", dir = "z-nile/tests/tooling", home = "z-nile", kind = "live" },
		{ name = "z-nile/tests/acceptance", dir = "z-nile/tests/acceptance", home = "z-nile", kind = "live" },
		{ name = "z-nile/tests/meta", dir = "z-nile/tests/meta", home = "z-nile", kind = "live" },
	}
	for _, p in reg.projects do
		if p.name ~= "z-nile" then
			local dir = if p.home == "." then "tests" else `{p.home}/tests`
			table.insert(out, { name = dir, dir = dir, home = p.home, kind = "live" })
		end
	end
	for _, p in reg.projects do
		table.insert(out, { name = p.root, dir = p.root, home = p.home, kind = "tracker" })
	end
	return out
end

-- All registered test helper directories.
function goreach.helperDirs(reg: projects.Registry): { { dir: string, home: string } }
	local out: { { dir: string, home: string } } = {
		{ dir = "z-nile/tests/lib", home = "z-nile" },
	}
	for _, p in reg.projects do
		if p.name ~= "z-nile" then
			local dir = if p.home == "." then "tests/lib" else `{p.home}/tests/lib`
			table.insert(out, { dir = dir, home = p.home })
		end
	end
	return out
end

-- Scans a single/double/backtick quoted string starting at `start` (pointing at opening quote `q`).
-- Returns (endPos, innerText, newlinesConsumed).
local function scanQuoted(src: string, start: number, q: string, n: number): (number, string, number)
	local j = start + 1
	local nl = 0
	local closePos = n
	while j <= n do
		local d = string.sub(src, j, j)
		if d == "\\" then
			if j < n and string.sub(src, j + 1, j + 1) == "\n" then
				nl += 1
			end
			j = scan.advance(j, j + 2)
		elseif d == q then
			closePos = j
			return closePos, string.sub(src, start + 1, closePos - 1), nl
		elseif d == "\n" then
			if q ~= "`" then
				closePos = j - 1
				return closePos, string.sub(src, start + 1, closePos), nl
			end
			nl += 1
			j = scan.advance(j, j + 1)
		else
			j = scan.advance(j, j + 1)
		end
	end
	return n, string.sub(src, start + 1, n), nl
end

-- Lexical scanner skipping `--` and `--[=[...]=]` comments and yielding all string literals.
function goreach.scanStrings(source: string): { StringTok }
	local out: { StringTok } = {}
	local i, n = 1, #source
	local line = 1
	while i <= n do
		local c = string.sub(source, i, i)
		if c == "-" and string.sub(source, i + 1, i + 1) == "-" then
			local closeEnd = longBracketClose(source, i + 2)
			if closeEnd then
				line += countNewlines(string.sub(source, i, closeEnd))
				i = scan.advance(i, closeEnd + 1)
			else
				local nl = string.find(source, "\n", i, true)
				if nl then
					line += 1
					i = scan.advance(i, nl + 1)
				else
					i = scan.advance(i, n + 1)
				end
			end
		elseif c == '"' or c == "'" or c == "`" then
			local startLine = line
			local endPos, inner, nl = scanQuoted(source, i, c, n)
			table.insert(out, {
				text = inner,
				quote = c :: string,
				startPos = i,
				endPos = endPos,
				line = startLine,
			})
			line += nl
			i = scan.advance(i, endPos + 1)
		elseif c == "[" then
			local closeEnd, openEnd, eq = longBracketClose(source, i)
			if closeEnd and openEnd and eq then
				local startLine = line
				local raw = string.sub(source, i, closeEnd)
				local innerEnd = if string.sub(raw, -(#eq + 2)) == "]" .. eq .. "]"
					then closeEnd - (#eq + 2)
					else closeEnd
				table.insert(out, {
					text = string.sub(source, openEnd + 1, innerEnd),
					quote = "[" .. eq .. "[",
					startPos = i,
					endPos = closeEnd,
					line = startLine,
				})
				line += countNewlines(raw)
				i = scan.advance(i, closeEnd + 1)
			else
				i = scan.advance(i, i + 1)
			end
		else
			if c == "\n" then
				line += 1
			end
			i = scan.advance(i, i + 1)
		end
	end
	return out
end

-- Skip horizontal/vertical whitespace starting at `pos`. Returns (nextPos, newlinesSkipped).
local function skipWs(src: string, pos: number): (number, number)
	local s, e = string.find(src, "^[%s]+", pos)
	if not s or not e then
		return pos, 0
	end
	return e + 1, countNewlines(string.sub(src, s, e))
end

-- Reads a single Luau string literal starting at `pos` if present.
-- Returns (ok, text, endPos, isInterpolated, nl).
local function readLiteralAt(src: string, pos: number, n: number): (boolean, string, number, boolean, number)
	if pos > n then
		return false, "", pos, false, 0
	end
	local c = string.sub(src, pos, pos)
	if c == '"' or c == "'" or c == "`" then
		local endPos, inner, nl = scanQuoted(src, pos, c, n)
		local interp = c == "`" and string.find(inner, "{", 1, true) ~= nil
		return true, inner, endPos, interp, nl
	elseif c == "[" then
		local closeEnd, openEnd, eq = longBracketClose(src, pos)
		if closeEnd and openEnd and eq then
			local raw = string.sub(src, pos, closeEnd)
			local innerEnd = if string.sub(raw, -(#eq + 2)) == "]" .. eq .. "]"
				then closeEnd - (#eq + 2)
				else closeEnd
			return true, string.sub(src, openEnd + 1, innerEnd), closeEnd, false, countNewlines(raw)
		end
	end
	return false, "", pos, false, 0
end

-- Finds the matching closing `)` for an opening `(` at `openPos`, skipping comments and strings.
local function findMatchingParen(src: string, openPos: number, n: number): number
	local depth = 1
	local j = openPos + 1
	while j <= n do
		local c = string.sub(src, j, j)
		if c == "-" and string.sub(src, j + 1, j + 1) == "-" then
			local closeEnd = longBracketClose(src, j + 2)
			if closeEnd then
				j = scan.advance(j, closeEnd + 1)
			else
				local nl = string.find(src, "\n", j, true)
				j = scan.advance(j, if nl then nl + 1 else n + 1)
			end
		elseif c == '"' or c == "'" or c == "`" then
			local endPos = scanQuoted(src, j, c, n)
			j = scan.advance(j, endPos + 1)
		elseif c == "[" then
			local closeEnd = longBracketClose(src, j)
			if closeEnd then
				j = scan.advance(j, closeEnd + 1)
			else
				j = scan.advance(j, j + 1)
			end
		elseif c == "(" then
			depth += 1
			j = scan.advance(j, j + 1)
		elseif c == ")" then
			depth -= 1
			if depth == 0 then
				return j
			end
			j = scan.advance(j, j + 1)
		else
			j = scan.advance(j, j + 1)
		end
	end
	return n
end

-- Scans Luau code outside comments and string literals for `require(...)`, `require "..."`,
-- `require '...'`, and `pcall(require, ...)`.
function goreach.scanRequires(source: string): { RequireRef }
	local out: { RequireRef } = {}
	local i, n = 1, #source
	local line = 1
	while i <= n do
		local c = string.sub(source, i, i)
		if c == "-" and string.sub(source, i + 1, i + 1) == "-" then
			local closeEnd = longBracketClose(source, i + 2)
			if closeEnd then
				line += countNewlines(string.sub(source, i, closeEnd))
				i = scan.advance(i, closeEnd + 1)
			else
				local nl = string.find(source, "\n", i, true)
				if nl then
					line += 1
					i = scan.advance(i, nl + 1)
				else
					i = scan.advance(i, n + 1)
				end
			end
		elseif c == '"' or c == "'" or c == "`" then
			local endPos, _, nl = scanQuoted(source, i, c, n)
			line += nl
			i = scan.advance(i, endPos + 1)
		elseif c == "[" then
			local closeEnd = longBracketClose(source, i)
			if closeEnd then
				line += countNewlines(string.sub(source, i, closeEnd))
				i = scan.advance(i, closeEnd + 1)
			else
				i = scan.advance(i, i + 1)
			end
		elseif string.match(c, "[%a_]") then
			local _, wordEnd = string.find(source, "^[%a_][%w_]*", i)
			local wEnd = wordEnd or i
			local word = string.sub(source, i, wEnd)
			local prevByte = if i > 1 then string.byte(source, i - 1) else 0
			local isField = prevByte == 46 or prevByte == 58 -- '.' or ':'
			if not isField and word == "pcall" then
				local p1 = skipWs(source, wEnd + 1)
				if string.sub(source, p1, p1) == "(" then
					local p2 = skipWs(source, p1 + 1)
					local reqEnd = p2 + 6
					if
						string.sub(source, p2, reqEnd) == "require"
						and not string.match(string.sub(source, reqEnd + 1, reqEnd + 1), "[%w_]")
					then
						local p3 = skipWs(source, reqEnd + 1)
						if string.byte(source, p3) == 44 then -- ','
							local argStart = skipWs(source, p3 + 1)
							local closeParen = findMatchingParen(source, p1, n)
							local isLit, text, litEnd, interp = readLiteralAt(source, argStart, n)
							local afterLit = if isLit then skipWs(source, litEnd + 1) else argStart
							local afterByte = string.byte(source, afterLit) or 0
							if isLit and not interp and (afterLit == closeParen or afterByte == 44) then
								table.insert(out, { spec = text, dynamic = false, line = line })
							else
								table.insert(out, { spec = "", dynamic = true, line = line })
							end
							line += countNewlines(string.sub(source, i, closeParen))
							i = scan.advance(i, closeParen + 1)
							continue
						end
					end
				end
			elseif not isField and word == "require" then
				local p1 = skipWs(source, wEnd + 1)
				local ch = string.sub(source, p1, p1)
				if ch == "(" then
					local closeParen = findMatchingParen(source, p1, n)
					local argStart = skipWs(source, p1 + 1)
					local isLit, text, litEnd, interp = readLiteralAt(source, argStart, n)
					local afterLit = if isLit then skipWs(source, litEnd + 1) else argStart
					if isLit and not interp and afterLit == closeParen then
						table.insert(out, { spec = text, dynamic = false, line = line })
					else
						table.insert(out, { spec = "", dynamic = true, line = line })
					end
					line += countNewlines(string.sub(source, i, closeParen))
					i = scan.advance(i, closeParen + 1)
					continue
				elseif ch == '"' or ch == "'" or ch == "`" or ch == "[" then
					local isLit, text, litEnd, interp = readLiteralAt(source, p1, n)
					if isLit then
						table.insert(out, {
							spec = if interp then "" else text,
							dynamic = interp,
							line = line,
						})
						line += countNewlines(string.sub(source, i, litEnd))
						i = scan.advance(i, litEnd + 1)
						continue
					end
				end
			end
			i = scan.advance(i, wEnd + 1)
		else
			if c == "\n" then
				line += 1
			end
			i = scan.advance(i, i + 1)
		end
	end
	return out
end

-- Replaces comments with spaces and string literal bodies with spaces (keeping delimiters and newlines)
-- so identifier/operator pattern checks see only code at original byte offsets.
local function maskCode(source: string): string
	local parts: { string } = {}
	local i, n = 1, #source
	while i <= n do
		local c = string.sub(source, i, i)
		if c == "-" and string.sub(source, i + 1, i + 1) == "-" then
			local closeEnd = longBracketClose(source, i + 2)
			local stop = closeEnd or ((string.find(source, "\n", i, true) or (n + 1)) - 1)
			local seg = string.sub(source, i, stop)
			table.insert(parts, (string.gsub(seg, "[^\n]", " ")))
			i = scan.advance(i, stop + 1)
		elseif c == '"' or c == "'" or c == "`" then
			local endPos = scanQuoted(source, i, c, n)
			local seg = string.sub(source, i, endPos)
			local inner = string.sub(seg, 2, #seg - 1)
			if #seg >= 2 and string.sub(seg, #seg, #seg) == c then
				table.insert(parts, c .. (string.gsub(inner, "[^\n]", " ")) .. c)
			else
				table.insert(parts, (string.gsub(seg, "[^\n]", " ")))
			end
			i = scan.advance(i, endPos + 1)
		elseif c == "[" then
			local closeEnd = longBracketClose(source, i)
			if closeEnd then
				local seg = string.sub(source, i, closeEnd)
				table.insert(parts, '"' .. (string.gsub(string.sub(seg, 2, #seg - 1), "[^\n]", " ")) .. '"')
				i = scan.advance(i, closeEnd + 1)
			else
				table.insert(parts, c)
				i = scan.advance(i, i + 1)
			end
		else
			table.insert(parts, c)
			i = scan.advance(i, i + 1)
		end
	end
	return table.concat(parts)
end

-- Reports untraceable run-time loads in any spec or helper (c0447 Design §1).
function goreach.scanRuntimeLoads(source: string, isHostileHelper: boolean?): { string }
	local out: { string } = {}
	for _, ref in goreach.scanRequires(source) do
		if ref.dynamic then
			table.insert(out, `line {ref.line}: untraceable dynamic require`)
		end
	end
	local toks = goreach.scanStrings(source)
	for _, tok in toks do
		for _, pref in ENGINE_ALIAS_PREFIXES do
			if string.sub(tok.text, -#pref) == pref then
				local after = skipWs(source, tok.endPos + 1)
				if string.sub(source, after, after + 1) == ".." then
					table.insert(
						out,
						`line {tok.line}: runtime-constructed engine alias via concatenation ({tok.text})`
					)
				end
			end
			if tok.quote == "`" and string.find(tok.text, pref .. "{", 1, true) ~= nil then
				table.insert(
					out,
					`line {tok.line}: runtime-constructed engine alias via interpolation ({pref})`
				)
			end
			local fmtNeedle = pref .. string.char(37) -- '%'
			if string.find(tok.text, fmtNeedle, 1, true) ~= nil then
				local before = string.sub(source, math.max(1, tok.startPos - 120), tok.startPos - 1)
				local after = string.sub(source, tok.endPos + 1, math.min(#source, tok.endPos + 40))
				if
					string.find(before, "string%.format%s*%(%s*$") ~= nil
					or string.find(after, "^%s*%)?%s*:format%s*%(") ~= nil
				then
					table.insert(
						out,
						`line {tok.line}: runtime-constructed engine alias via string.format ({pref})`
					)
				end
			end
		end
	end
	if not isHostileHelper then
		local masked = maskCode(source)
		if string.find(masked, "%f[%w_]hostile%f[^%w_]") ~= nil then
			local pos = 1
			local n = #masked
			while pos <= n do
				local s, e = string.find(masked, "%f[%w_]module%s*=", pos)
				if not s or not e then
					break
				end
				-- Skip `==` comparison
				if string.sub(masked, e + 1, e + 1) ~= "=" then
					local beforeStart = math.max(1, s - 32)
					local before = string.sub(masked, beforeStart, s - 1)
					local isLocal = string.find(before, "%f[%w_]local%s+$") ~= nil
					local isDotted = string.find(before, "%.%s*$") ~= nil
					if not isLocal and not isDotted then
						local valPos = skipWs(masked, e + 1)
						local vc = string.sub(masked, valPos, valPos)
						local isNil = string.sub(masked, valPos, valPos + 2) == "nil"
							and not string.match(string.sub(masked, valPos + 3, valPos + 3), "[%w_]")
						local isStringLit = vc == '"' or vc == "'"
						local bad = false
						if isNil then
							bad = false
						elseif isStringLit then
							local endPos = scanQuoted(masked, valPos, vc, n)
							local afterLit = skipWs(masked, endPos + 1)
							if string.sub(masked, afterLit, afterLit + 1) == ".." then
								bad = true
							end
						else
							bad = true
						end
						if bad then
							local ln = countNewlines(string.sub(masked, 1, s)) + 1
							table.insert(
								out,
								`line {ln}: untraceable non-literal module field in hostile caller`
							)
						end
					end
				end
				pos = scan.advance(pos, e + 1)
			end
		end
	end
	return out
end

-- Extracts only @znile/engine/<path>, @znile/lib/<path>, @scripts/<path> aliases and exact
-- `z-nile/engine/main[.luau]` appearing in any string literal outside comments.
function goreach.namedAliases(source: string): { string }
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	local function add(s: string)
		if not seen[s] then
			seen[s] = true
			table.insert(out, s)
		end
	end
	for _, tok in goreach.scanStrings(source) do
		local text = tok.text
		local tlen = #text
		for _, pref in ENGINE_ALIAS_PREFIXES do
			local pos = 1
			while pos <= tlen do
				local s, e = string.find(text, pref, pos, true)
				if not s or not e then
					break
				end
				-- Ensure `@` is not preceded by an identifier/path char like `foo@scripts/`
				local before = if s > 1 then string.sub(text, s - 1, s - 1) else ""
				local bodyStart = e + 1
				local _, bodyEnd = string.find(text, "^[A-Za-z0-9_/%-]+", bodyStart)
				if bodyEnd and not string.match(before, "[%w_]") then
					local raw = string.sub(text, s, bodyEnd)
					local nextPos = bodyEnd + 1
					local skip = false
					if string.sub(text, nextPos, nextPos) == "." then
						if
							string.sub(text, nextPos, nextPos + 4) == ".luau"
							and not string.match(
								string.sub(text, nextPos + 5, nextPos + 5),
								"[A-Za-z0-9_%.%-]"
							)
						then
							raw = raw .. ".luau"
							nextPos += 5
						else
							-- Non-.luau extension (.sh, .pl, .json, .txt, etc.)
							local extChar = string.sub(text, nextPos + 1, nextPos + 1)
							if string.match(extChar, "[A-Za-z0-9]") then
								skip = true
							end
						end
					end
					if not skip then
						raw = (string.gsub(raw, "/+$", ""))
						if #raw > #pref then
							add(raw)
						end
					end
					pos = scan.advance(pos, nextPos)
				else
					pos = scan.advance(pos, e + 1)
				end
			end
		end
		-- Exact `z-nile/engine/main` (optional `.luau`)
		local mpos = 1
		local needle = "z-nile/engine/main"
		while mpos <= tlen do
			local s, e = string.find(text, needle, mpos, true)
			if not s or not e then
				break
			end
			local prev = if s > 1 then string.sub(text, s - 1, s - 1) else ""
			local prevOk = s == 1
				or prev == " "
				or prev == "\t"
				or prev == "\n"
				or prev == '"'
				or prev == "'"
				or prev == "`"
				or prev == "/"
				or string.byte(text, s - 1) == 13
			local stop = e
			if string.sub(text, stop + 1, stop + 5) == ".luau" then
				stop += 5
			end
			local after = string.sub(text, stop + 1, stop + 1)
			local afterOk = after == "" or not string.match(after, "[A-Za-z0-9_%.%-]")
			if prevOk and afterOk then
				add(needle)
			end
			mpos = scan.advance(mpos, stop + 1)
		end
	end
	table.sort(out)
	return out
end

-- Computes the normalized repo-relative base path (without .luau) for a require/alias spec.
local function computeTargetBase(specStr: string, fromFile: string, aliases: { [string]: string }): string?
	if string.sub(specStr, 1, 6) == "@lune/" or string.sub(specStr, 1, 6) == "@game/" then
		return nil
	end
	if specStr == "z-nile/engine/main" or specStr == "z-nile/engine/main.luau" then
		return "z-nile/engine/main"
	end
	local clean = string.gsub(specStr, "%.luau$", "")
	local base: string
	if string.sub(clean, 1, 6) == "@self/" or clean == "@self" then
		local selfDir = if isInit(fromFile) then dirname(fromFile) else string.gsub(fromFile, "%.luau$", "")
		base = selfDir .. string.sub(clean, 6)
	elseif string.sub(clean, 1, 1) == "@" then
		local alias, rest = string.match(clean, "^@([^/]+)(.*)$")
		local target = alias and aliases[string.lower(alias)]
		if not target then
			return nil
		end
		base = target .. (rest or "")
	elseif string.sub(clean, 1, 2) == "./" or string.sub(clean, 1, 3) == "../" then
		local dir = dirname(fromFile)
		if isInit(fromFile) then
			dir = dirname(dir)
		end
		base = `{dir}/{clean}`
	else
		return nil
	end
	return normalizePath(base)
end

-- Resolves `./`, `../`, and `.luaurc` `@alias/...` targets to an existing repo-relative `.luau` file.
function goreach.resolveModule(
	specStr: string,
	fromFile: string,
	aliases: { [string]: string },
	exists: (string) -> boolean
): string?
	local base = computeTargetBase(specStr, fromFile, aliases)
	if not base then
		return nil
	end
	if exists(base .. ".luau") then
		return base .. ".luau"
	elseif exists(base .. "/init.luau") then
		return base .. "/init.luau"
	end
	return nil
end

-- Parses both pre-c0441 (`cmd.<name>` / `cmd["<name>"]`) and post-c0441 (`DISPATCH` `require("./cmd/<name>")`)
-- command registrations in `z-nile/engine/main.luau`, plus `"run"` when `hasBoundedPl` is true.
function goreach.parseLuauCommands(mainSource: string, hasBoundedPl: boolean): { string }
	local seen: { [string]: boolean } = {}
	local masked = maskCode(mainSource)
	-- Match pre-c0441 handlers
	for name in string.gmatch(masked, "function%s+cmd%.([%a_][%w_%-]*)%s*%(") do
		seen[name] = true
	end
	for name in string.gmatch(masked, "cmd%.([%a_][%w_%-]*)%s*=%s*function") do
		seen[name] = true
	end
	-- Quoted keys like cmd["go-status"] = function or cmd['go-status'] = function
	-- Match structure in masked code (comments and string bodies blanked at original offsets),
	-- then read the literal key from mainSource.
	for s, e in string.gmatch(masked, '()cmd%[%s*"[^"]+"%s*%]%s*=%s*function()') do
		local name = string.match(string.sub(mainSource, s :: number, (e :: number) - 1), '"([%a_][%w_%-]*)"')
		if name then
			seen[name] = true
		end
	end
	for s, e in string.gmatch(masked, "()cmd%[%s*'[^']+'%s*%]%s*=%s*function()") do
		local name = string.match(string.sub(mainSource, s :: number, (e :: number) - 1), "'([%a_][%w_%-]*)'")
		if name then
			seen[name] = true
		end
	end
	-- Post-c0441 DISPATCH entries: require("./cmd/<name>")
	for _, ref in goreach.scanRequires(mainSource) do
		if not ref.dynamic then
			local name = string.match(ref.spec, "^%./cmd/([%a_][%w_%-]*)$")
			if name then
				seen[name] = true
			end
		end
	end
	if hasBoundedPl then
		seen["run"] = true
	end
	local out: { string } = {}
	for name in seen do
		table.insert(out, name)
	end
	table.sort(out)
	return out
end

-- Parses every string literal inside `nativeGoCommands` in `z-nile/go/cmd/zn/commands.go`.
function goreach.parseGoCommands(commandsGoSource: string): { string }
	local block = string.match(commandsGoSource, "nativeGoCommands%s*=%s*%[%]string%s*(%b{})")
	if not block then
		return {}
	end
	local uncommented = (string.gsub((string.gsub(block, "/%*.-%*/", "")), "//[^\n]*", ""))
	local seen: { [string]: boolean } = {}
	local out: { string } = {}
	for name in string.gmatch(uncommented, '"([^"]+)"') do
		if not seen[name] then
			seen[name] = true
			table.insert(out, name)
		end
	end
	table.sort(out)
	return out
end

-- Parses status, design, depends_on from leading YAML frontmatter, and paths from ### Touched modules.
function goreach.parseTrackerDocMeta(doc: string): TrackerMeta
	local closed = false
	local design = ""
	local deps: { string } = {}
	local touched: { string } = {}
	local fm = string.match(doc, "^%-%-%-\r?\n(.-)\r?\n%-%-%-")
	if fm then
		local inDeps = false
		for line in string.gmatch(fm .. "\n", "([^\n]*)\n") do
			local clean = (string.gsub(line, "\r$", ""))
			if inDeps then
				local item = string.match(clean, "^%s*%-%s*([fdcR]%d%d%d%d)")
				if item then
					table.insert(deps, item)
					continue
				elseif not string.match(clean, "^%s*$") then
					inDeps = false
				end
			end
			local statusVal = string.match(clean, "^status:%s*(.-)%s*$")
			if statusVal and string.sub(statusVal, 1, 6) == "closed" then
				closed = true
			end
			local designVal = string.match(clean, "^design:%s*(.-)%s*$")
			if designVal then
				design = designVal
			end
			local depInline = string.match(clean, "^depends_on:%s*(.-)%s*$")
			if depInline then
				if depInline == "" then
					inDeps = true
				else
					for id in string.gmatch(depInline, "[fdcR]%d%d%d%d") do
						table.insert(deps, id)
					end
				end
			end
		end
	end
	-- Extract ### Touched modules section
	local body = "\n" .. doc .. "\n"
	local secStart = string.find(body, "\n### Touched modules%s*\n")
	if secStart then
		local _, lineEnd = string.find(body, "\n### Touched modules[^\n]*\n", secStart)
		if lineEnd then
			local nextHead = string.find(body, "\n##", lineEnd + 1)
			local sec = string.sub(body, lineEnd + 1, if nextHead then nextHead - 1 else #body)
			sec = (string.gsub(sec, "<!%-%-.-%-%->", ""))
			local seenTouched: { [string]: boolean } = {}
			for line in string.gmatch(sec .. "\n", "([^\n]*)\n") do
				for code in string.gmatch(line, "`([^`]+)`") do
					local trimmed = (string.gsub(string.gsub(code, "^%s+", ""), "%s+$", ""))
					if
						trimmed ~= ""
						and string.find(trimmed, "%s") == nil
						and (
							string.find(trimmed, "/", 1, true) ~= nil
							or trimmed == "zn"
							or trimmed == ".luaurc"
						)
					then
						if not seenTouched[trimmed] then
							seenTouched[trimmed] = true
							table.insert(touched, trimmed)
						end
					end
				end
			end
		end
	end
	return { closed = closed, design = design, deps = deps, touched = touched }
end

-- True iff a non-comment code line directly executes `./zn`, `"zn"`, `<var>/zn`, or `scripts/tracker.sh`
-- via `fixture.exec` or `process.exec`.
function goreach.executesZn(source: string): boolean
	local toks = goreach.scanStrings(source)
	local znStrings: { { startPos: number, endPos: number } } = {}
	for _, tok in toks do
		local txt = tok.text
		if
			txt == "./zn"
			or txt == "zn"
			or string.sub(txt, -3) == "/zn"
			or txt == "scripts/tracker.sh"
			or string.sub(txt, -19) == "/scripts/tracker.sh"
		then
			table.insert(znStrings, { startPos = tok.startPos, endPos = tok.endPos })
		end
	end
	if #znStrings == 0 then
		return false
	end
	local masked = maskCode(source)
	local n = #masked
	local pos = 1
	while pos <= n do
		local s, e = string.find(masked, "exec%s*%(", pos)
		if not s or not e then
			break
		end
		local before = string.sub(masked, math.max(1, s - 12), s - 1)
		if string.find(before, "fixture%.$") ~= nil or string.find(before, "process%.$") ~= nil then
			local closeParen = findMatchingParen(source, e, #source)
			for _, z in znStrings do
				if z.startPos > e and z.endPos < closeParen then
					return true
				end
			end
		end
		pos = scan.advance(pos, e + 1)
	end
	return false
end

local function isEngineAlias(specStr: string): boolean
	if specStr == "z-nile/engine/main" or specStr == "z-nile/engine/main.luau" then
		return true
	end
	for _, pref in ENGINE_ALIAS_PREFIXES do
		if string.sub(specStr, 1, #pref) == pref then
			return true
		end
	end
	return false
end

local function homeForFile(path: string, reg: projects.Registry): string
	for _, p in reg.projects do
		if underDir(path, p.root) then
			return p.home
		end
	end
	for _, p in reg.projects do
		if p.home ~= "." and underDir(path, p.home) then
			return p.home
		end
	end
	return "."
end

local function aliasesForFile(
	path: string,
	reg: projects.Registry,
	aliasesByHome: { [string]: { [string]: string } }
): { [string]: string }
	local home = homeForFile(path, reg)
	return aliasesByHome[home] or aliasesByHome["."] or {}
end

local function trackerItemDir(path: string, reg: projects.Registry): (string?, boolean)
	for _, p in reg.projects do
		if underDir(path, p.root) then
			local rest = string.sub(path, #p.root + 2)
			local kind, sub, id = string.match(rest, "^([^/]+)/([^/]+)/([fdcR]%d%d%d%d)/")
			if (kind == "issues" or kind == "rafts") and (sub == "active" or sub == "done") and id then
				return `{p.root}/{kind}/{sub}/{id}`, sub == "done"
			end
			local kind2, id2 = string.match(rest, "^([^/]+)/([fdcR]%d%d%d%d)/")
			if (kind2 == "issues" or kind2 == "rafts") and id2 then
				return `{p.root}/{kind2}/{id2}`, false
			end
		end
	end
	return nil, false
end

local function matchesTouched(target: string, rawAlias: string, home: string, touched: { string }): boolean
	local luaurc = if home == "." then ".luaurc" else `{home}/.luaurc`
	local isScripts = string.sub(rawAlias, 1, 9) == "@scripts/"
	for _, entry in touched do
		local clean = (string.gsub(entry, "/+$", ""))
		if target == clean or target == entry then
			return true
		end
		if string.sub(entry, -1) == "/" and string.sub(target, 1, #entry) == entry then
			return true
		end
		if string.sub(target, 1, #clean + 1) == clean .. "/" then
			return true
		end
		if isScripts and (entry == luaurc or clean == luaurc) then
			return true
		end
	end
	return false
end

-- Computes reach closure, spec tree counts, helper inventory, line counts, commands, bothFormSpecs,
-- and reach-check problems purely from `input`.
function goreach.analyze(input: AnalysisInput): AnalysisResult
	local reg = input.registry
	local files = input.files
	local aliasesByHome = input.aliasesByHome
	local baseEngine: { [string]: boolean } = input.baseEngineFiles or {}
	local trackerMeta: { [string]: TrackerMeta } = input.trackerMeta or {}
	local hasBoundedPl = input.hasBoundedPl == true

	local function fileExists(p: string): boolean
		return files[p] ~= nil
	end

	-- Index item id -> itemDir for transitive depends_on lookup
	local idToDir: { [string]: string } = {}
	for itemDir in trackerMeta do
		local id = string.match(itemDir, "([fdcR]%d%d%d%d)$")
		if id then
			idToDir[id] = itemDir
		end
	end

	local function transitiveTouched(itemDir: string): { string }
		local out: { string } = {}
		local seen: { [string]: boolean } = {}
		local stack = { itemDir }
		while #stack > 0 do
			local cur = table.remove(stack) :: string
			if not seen[cur] then
				seen[cur] = true
				local meta = trackerMeta[cur]
				if meta then
					for _, tpath in meta.touched do
						table.insert(out, tpath)
					end
					for _, depId in meta.deps do
						local depDir = idToDir[depId]
						if depDir and not seen[depDir] then
							table.insert(stack, depDir)
						end
					end
				end
			end
		end
		return out
	end

	local trees = goreach.specTrees(reg)
	local hDirs = goreach.helperDirs(reg)

	-- Identify every Luau file's static requires, direct engine targets (existing + missing),
	-- and runtime-load violations.
	local reqEdges: { [string]: { string } } = {}
	local directTargets: { [string]: { { path: string, raw: string, missing: boolean } } } = {}
	local directMap: { [string]: { [string]: boolean } } = {}

	local sortedFiles: { string } = {}
	for path in files do
		table.insert(sortedFiles, path)
	end
	table.sort(sortedFiles)

	for _, path in sortedFiles do
		if string.sub(path, -5) ~= ".luau" then
			continue
		end
		local src = files[path]
		local aliases = aliasesForFile(path, reg, aliasesByHome)
		local edges: { string } = {}
		local edgeSeen: { [string]: boolean } = {}
		local targets: { { path: string, raw: string, missing: boolean } } = {}
		local targetSeen: { [string]: boolean } = {}

		local function addTarget(resolved: string, raw: string, missing: boolean)
			if not targetSeen[resolved] then
				targetSeen[resolved] = true
				table.insert(targets, { path = resolved, raw = raw, missing = missing })
			end
		end

		for _, ref in goreach.scanRequires(src) do
			if not ref.dynamic and ref.spec ~= "" then
				local resolved = goreach.resolveModule(ref.spec, path, aliases, fileExists)
				if resolved then
					if not edgeSeen[resolved] then
						edgeSeen[resolved] = true
						table.insert(edges, resolved)
					end
					if goreach.isEngineLuau(resolved) or isEngineAlias(ref.spec) then
						addTarget(resolved, ref.spec, false)
					end
				elseif isEngineAlias(ref.spec) then
					local base = computeTargetBase(ref.spec, path, aliases)
					local expected = if base then base .. ".luau" else ref.spec
					addTarget(expected, ref.spec, true)
				elseif string.sub(ref.spec, 1, 2) == "./" or string.sub(ref.spec, 1, 3) == "../" then
					local base = computeTargetBase(ref.spec, path, aliases)
					if base and goreach.isEngineLuau(base .. ".luau") then
						addTarget(base .. ".luau", ref.spec, true)
					end
				end
			end
		end

		for _, rawAlias in goreach.namedAliases(src) do
			local resolved = goreach.resolveModule(rawAlias, path, aliases, fileExists)
			if resolved then
				addTarget(resolved, rawAlias, false)
				if not edgeSeen[resolved] then
					edgeSeen[resolved] = true
					table.insert(edges, resolved)
				end
			else
				local base = computeTargetBase(rawAlias, path, aliases)
				local expected = if base then base .. ".luau" else rawAlias
				addTarget(expected, rawAlias, true)
			end
		end

		reqEdges[path] = edges
		directTargets[path] = targets
		directMap[path] = targetSeen
	end

	-- Compute transitive require closure and reached engine Luau per file.
	local closureCache: { [string]: { [string]: boolean } } = {}
	local function requireClosure(start: string): { [string]: boolean }
		local hit = closureCache[start]
		if hit then
			return hit
		end
		local seen: { [string]: boolean } = {}
		local stack = { start }
		while #stack > 0 do
			local cur = table.remove(stack) :: string
			if not seen[cur] then
				seen[cur] = true
				local edges = reqEdges[cur]
				if edges then
					for _, nxt in edges do
						if not seen[nxt] then
							table.insert(stack, nxt)
						end
					end
				end
			end
		end
		closureCache[start] = seen
		return seen
	end

	local reachByFile: { [string]: { string } } = {}
	local missingByFile: { [string]: { { path: string, raw: string, via: string } } } = {}

	local function computeReach(file: string): ({ string }, { { path: string, raw: string, via: string } })
		local hit = reachByFile[file]
		if hit then
			return hit, missingByFile[file]
		end
		local cls = requireClosure(file)
		local modSet: { [string]: boolean } = {}
		local mods: { string } = {}
		local miss: { { path: string, raw: string, via: string } } = {}
		local missSeen: { [string]: boolean } = {}
		local nodes: { string } = {}
		for node in cls do
			table.insert(nodes, node)
		end
		table.sort(nodes)
		for _, node in nodes do
			local dts = directTargets[node]
			if dts then
				for _, dt in dts do
					if not modSet[dt.path] then
						modSet[dt.path] = true
						table.insert(mods, dt.path)
					end
					if dt.missing then
						local key = `{dt.path}\0{node}`
						if not missSeen[key] then
							missSeen[key] = true
							table.insert(miss, { path = dt.path, raw = dt.raw, via = node })
						end
					end
				end
			end
		end
		table.sort(mods)
		reachByFile[file] = mods
		missingByFile[file] = miss
		return mods, miss
	end

	-- Categorize specs into spec trees and track all reached non-spec test helpers.
	local treeSpecs: { [string]: { string } } = {}
	for _, tr in trees do
		treeSpecs[tr.name] = {}
	end
	local isHelperDirFile: { [string]: boolean } = {}
	for _, f in sortedFiles do
		if string.sub(f, -5) ~= ".luau" then
			continue
		end
		for _, hd in hDirs do
			if underDir(f, hd.dir) and string.sub(f, -10) ~= ".spec.luau" then
				isHelperDirFile[f] = true
				break
			end
		end
	end

	local specKindByFile: { [string]: SpecTree } = {}
	for _, f in sortedFiles do
		if string.sub(f, -10) ~= ".spec.luau" then
			continue
		end
		for _, tr in trees do
			if underDir(f, tr.dir) then
				table.insert(treeSpecs[tr.name], f)
				specKindByFile[f] = tr
				break
			end
		end
	end

	local reachedHelpers: { [string]: boolean } = {}
	for f in isHelperDirFile do
		reachedHelpers[f] = true
	end

	local problems: { string } = {}
	local problemSeen: { [string]: boolean } = {}
	local function addProblem(msg: string)
		if not problemSeen[msg] then
			problemSeen[msg] = true
			table.insert(problems, msg)
		end
	end

	local function isProjectScript(path: string): boolean
		for _, p in reg.projects do
			if p.home ~= "." and p.home ~= "z-nile" and underDir(path, `{p.home}/scripts`) then
				return true
			end
		end
		return false
	end

	local function checkMissing(
		file: string,
		isLive: boolean,
		home: string,
		miss: { { path: string, raw: string, via: string } }
	)
		if #miss == 0 then
			return
		end
		if isLive then
			for _, m in miss do
				local chain = if m.via == file then "" else ` (via {m.via})`
				addProblem(`{file}: reaches missing engine Luau {m.path}{chain}`)
			end
			return
		end
		local itemDir, isDone = trackerItemDir(file, reg)
		local meta = if itemDir then trackerMeta[itemDir] else nil
		local planned = if itemDir
				and meta
				and not meta.closed
				and meta.design == "ready"
			then transitiveTouched(itemDir)
			else {}
		for _, m in miss do
			local chain = if m.via == file then "" else ` (via {m.via})`
			if isDone or not meta then
				addProblem(`{file}: reaches missing engine Luau {m.path}{chain}`)
			elseif baseEngine[m.path] then
				addProblem(`{file}: reaches deleted engine Luau {m.path} (existed at base){chain}`)
			elseif not meta.closed and meta.design == "ready" then
				if not matchesTouched(m.path, m.raw, home, planned) then
					addProblem(`{file}: reaches undeclared missing engine Luau {m.path}{chain}`)
				end
			end
		end
	end

	local treeCounts: { TreeCounts } = {}
	local bothFormSpecs: { string } = {}

	for _, tr in trees do
		local specs = treeSpecs[tr.name]
		local naming, throughHelper, clean = 0, 0, 0
		for _, specFile in specs do
			local mods, miss = computeReach(specFile)
			local cls = requireClosure(specFile)
			for node in cls do
				if
					node ~= specFile
					and string.sub(node, -5) == ".luau"
					and string.sub(node, -10) ~= ".spec.luau"
					and not goreach.isEngineLuau(node)
					and not isProjectScript(node)
					and node ~= "z-nile/tests/run.luau"
					and files[node] ~= nil
				then
					reachedHelpers[node] = true
				end
			end

			local directCount = #(directTargets[specFile] or {})
			if directCount > 0 then
				naming += 1
			elseif #mods > 0 then
				throughHelper += 1
			else
				clean += 1
				if
					tr.kind == "live"
					and not PARITY_EXCLUDED[specFile]
					and not cls[LIVE_HELPER]
					and goreach.executesZn(files[specFile])
				then
					table.insert(bothFormSpecs, specFile)
				end
			end

			-- Runtime load check on spec
			for _, err in goreach.scanRuntimeLoads(files[specFile], false) do
				addProblem(`{specFile}: {err}`)
			end

			-- Missing engine Luau target check on spec
			checkMissing(specFile, tr.kind == "live", tr.home, miss)
		end
		table.insert(treeCounts, {
			name = tr.name,
			total = #specs,
			reaching = naming + throughHelper,
			naming = naming,
			throughHelper = throughHelper,
			clean = clean,
		})
	end

	-- Helpers inventory and checks
	local helperList: { string } = {}
	for h in reachedHelpers do
		table.insert(helperList, h)
	end
	table.sort(helperList)

	local namingHelpers: { HelperEntry } = {}
	local throughHelpers: { HelperEntry } = {}
	for _, h in helperList do
		local mods, miss = computeReach(h)
		local isHostile = h == "z-nile/tests/lib/hostile.luau"
		for _, err in goreach.scanRuntimeLoads(files[h], isHostile) do
			addProblem(`{h}: {err}`)
		end
		local hItemDir = trackerItemDir(h, reg)
		checkMissing(h, hItemDir == nil, homeForFile(h, reg), miss)
		local direct: { { path: string, raw: string, missing: boolean } } = directTargets[h] or {}
		if #direct > 0 then
			local dmods: { string } = {}
			for _, dt in direct do
				table.insert(dmods, dt.path)
			end
			table.sort(dmods)
			table.insert(namingHelpers, { file = h, modules = dmods })
		elseif #mods > 0 then
			table.insert(throughHelpers, { file = h, modules = mods })
		end
	end

	-- Engine Luau line counts
	local lineCounts: { LineCount } = {}
	for _, dir in ENGINE_DIRS do
		local fileCount, lineCount = 0, 0
		for _, f in sortedFiles do
			if underDir(f, dir) and string.sub(f, -5) == ".luau" then
				fileCount += 1
				lineCount += countNewlines(files[f])
			end
		end
		table.insert(lineCounts, { dir = dir, files = fileCount, lines = lineCount })
	end

	-- Command inventory + dual Luau/Go check
	local mainSrc = files["z-nile/engine/main.luau"] or ""
	local goCmdSrc = files["z-nile/go/cmd/zn/commands.go"] or ""
	local luauCmds = goreach.parseLuauCommands(mainSrc, hasBoundedPl)
	local goCmds = goreach.parseGoCommands(goCmdSrc)
	local goSet: { [string]: boolean } = {}
	local luauSet: { [string]: boolean } = {}
	for _, c in goCmds do
		goSet[c] = true
	end
	for _, c in luauCmds do
		luauSet[c] = true
	end
	local allCmdNames: { string } = {}
	local cmdSeen: { [string]: boolean } = {}
	for _, c in goCmds do
		if not cmdSeen[c] then
			cmdSeen[c] = true
			table.insert(allCmdNames, c)
		end
	end
	for _, c in luauCmds do
		if not cmdSeen[c] then
			cmdSeen[c] = true
			table.insert(allCmdNames, c)
		end
	end
	table.sort(allCmdNames)
	local commands: { CommandEntry } = {}
	for _, c in allCmdNames do
		if goSet[c] and luauSet[c] then
			addProblem(
				`dual live command "{c}": present in both z-nile/go/cmd/zn/commands.go and z-nile/engine/main.luau`
			)
		end
		if goSet[c] then
			table.insert(commands, { name = c, form = "Go" })
		else
			local note: string? = if c == "run" and hasBoundedPl then "perl: bounded.pl" else nil
			table.insert(commands, { name = c, form = "Luau", note = note })
		end
	end

	table.sort(bothFormSpecs)
	table.sort(problems)

	return {
		commands = commands,
		lineCounts = lineCounts,
		trees = treeCounts,
		namingHelpers = namingHelpers,
		throughHelpers = throughHelpers,
		bothFormSpecs = bothFormSpecs,
		reachByFile = reachByFile,
		problems = problems,
	}
end

-- ================================================================================================
-- Edge I/O layer: reads working tree files, .luaurc hierarchy, tracker docs, and baseEngineFiles
-- ================================================================================================

local function readLuaurcAliases(
	root: string,
	dirRel: string,
	base: { [string]: string }
): { [string]: string }
	local out = table.clone(base)
	local rcPath = if dirRel == "." then `{root}/.luaurc` else `{root}/{dirRel}/.luaurc`
	if not fs.isFile(rcPath) then
		return out
	end
	local ok, cfg = pcall(serde.decode, "json" :: "json", fs.readFile(rcPath))
	if not ok or type(cfg) ~= "table" or type((cfg :: any).aliases) ~= "table" then
		return out
	end
	for k, v in (cfg :: any).aliases do
		if type(k) == "string" and type(v) == "string" and string.sub(v, 1, 1) ~= "~" then
			local target = if dirRel == "." then normalizePath(v) else normalizePath(`{dirRel}/{v}`)
			out[string.lower(k)] = target
		end
	end
	return out
end

local function walkLuau(root: string, relDir: string, out: { [string]: string })
	local full = if relDir == "." then root else `{root}/{relDir}`
	if not fs.isDir(full) then
		return
	end
	for _, name in fs.readDir(full) do
		if name == ".cache" or name == ".git" or name == ".worktree" then
			continue
		end
		local childRel = if relDir == "." then name else `{relDir}/{name}`
		local childFull = `{root}/{childRel}`
		if fs.isDir(childFull) then
			walkLuau(root, childRel, out)
		elseif string.sub(name, -5) == ".luau" then
			out[childRel] = fs.readFile(childFull)
		end
	end
end

local function loadTrackerMetas(root: string, reg: projects.Registry): { [string]: TrackerMeta }
	local metas: { [string]: TrackerMeta } = {}
	local function scanKind(baseRel: string)
		local full = `{root}/{baseRel}`
		if not fs.isDir(full) then
			return
		end
		for _, name in fs.readDir(full) do
			local subRel = `{baseRel}/{name}`
			local subFull = `{root}/{subRel}`
			if not fs.isDir(subFull) then
				continue
			end
			if name == "active" or name == "done" then
				scanKind(subRel)
			elseif string.match(name, "^[fdcR]%d%d%d%d$") then
				local docPath = `{subFull}/{name}.md`
				if fs.isFile(docPath) then
					metas[subRel] = goreach.parseTrackerDocMeta(fs.readFile(docPath))
				end
			end
		end
	end
	for _, p in reg.projects do
		scanKind(`{p.root}/issues`)
		scanKind(`{p.root}/rafts`)
	end
	return metas
end

local function loadBaseEngineFiles(
	root: string,
	reg: projects.Registry,
	baseRef: string?
): { [string]: boolean }
	local out: { [string]: boolean } = {}
	if not fs.isDir(`{root}/.git`) and not fs.isFile(`{root}/.git`) then
		return out
	end
	local ref = baseRef
	if not ref then
		local rOrigin = process.exec("git", { "-C", root, "rev-parse", "--verify", "--quiet", "origin/main" })
		if rOrigin.ok then
			ref = "origin/main"
		else
			local rHead = process.exec("git", { "-C", root, "rev-parse", "--verify", "--quiet", "HEAD" })
			if rHead.ok then
				ref = "HEAD"
			end
		end
	end
	if not ref then
		return out
	end
	local args = {
		"-C",
		root,
		"ls-tree",
		"-r",
		"--name-only",
		ref :: string,
		"--",
		"z-nile/engine",
		"z-nile/lib",
		"scripts",
	}
	for _, p in reg.projects do
		if p.home ~= "." and p.home ~= "z-nile" then
			table.insert(args, `{p.home}/scripts`)
		end
	end
	local listed = process.exec("git", args)
	if not listed.ok then
		return out
	end
	for line in string.gmatch(listed.stdout, "[^\n]+") do
		if string.sub(line, -5) == ".luau" then
			out[line] = true
		end
	end
	return out
end

-- Loads and analyzes the repository at `root` (default ".") against optional `baseRef`.
function goreach.load(root: string?, baseRef: string?): AnalysisResult
	local dir = (string.gsub(root or ".", "/+$", ""))
	if dir == "" then
		dir = "."
	end
	local reg = projects.load(dir, true)
	local rootAliases = readLuaurcAliases(dir, ".", {})
	local aliasesByHome: { [string]: { [string]: string } } = {
		["."] = rootAliases,
	}
	for _, p in reg.projects do
		if p.home ~= "." then
			aliasesByHome[p.home] = readLuaurcAliases(dir, p.home, rootAliases)
		end
	end

	local files: { [string]: string } = {}
	walkLuau(dir, "z-nile", files)
	walkLuau(dir, "scripts", files)
	for _, p in reg.projects do
		if p.home == "." then
			walkLuau(dir, "tests", files)
		elseif p.home ~= "z-nile" then
			walkLuau(dir, `{p.home}/tests`, files)
			walkLuau(dir, `{p.home}/scripts`, files)
		end
		walkLuau(dir, p.root, files)
	end

	local goCmdPath = `{dir}/z-nile/go/cmd/zn/commands.go`
	if fs.isFile(goCmdPath) then
		files["z-nile/go/cmd/zn/commands.go"] = fs.readFile(goCmdPath)
	end

	return goreach.analyze({
		registry = reg,
		files = files,
		aliasesByHome = aliasesByHome,
		baseEngineFiles = loadBaseEngineFiles(dir, reg, baseRef),
		trackerMeta = loadTrackerMetas(dir, reg),
		hasBoundedPl = fs.isFile(`{dir}/z-nile/lib/bounded.pl`),
	})
end

return goreach
