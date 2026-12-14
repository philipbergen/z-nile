--!strict
-- d0518 unit/contract spec: single watch-passed path definition in trackerstate.luau,
-- reused by watchcmd.luau and dispatcher.vetMain without widening trackerstate.under or bare judge.
local fs = require("@lune/fs")
local graph = require("@znile/lib/graph")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerstate = require("@znile/engine/trackerstate")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local ROOTS = { ".trackers/z-nile", ".trackers/pickman" }

local function scanCode(src: string, start: number, stopAtBrace: boolean): (string, number)
	local out: { string } = {}
	local i, n = start, #src
	local depth = 0
	while i <= n do
		local c = string.sub(src, i, i)
		if stopAtBrace then
			if c == "{" then
				depth += 1
				table.insert(out, c)
				i += 1
				continue
			elseif c == "}" then
				if depth == 0 then
					return table.concat(out), i
				end
				depth -= 1
				table.insert(out, c)
				i += 1
				continue
			end
		end
		if c == '"' or c == "'" then
			local j = i + 1
			while j <= n do
				local d = string.sub(src, j, j)
				if d == "\\" then
					j += 2
				elseif d == c or d == "\n" then
					break
				else
					j += 1
				end
			end
			table.insert(out, '""')
			i = j + 1
		elseif c == "`" then
			table.insert(out, '""')
			local j = i + 1
			while j <= n do
				local d = string.sub(src, j, j)
				if d == "\\" then
					j += 2
				elseif d == "`" then
					j += 1
					break
				elseif d == "{" then
					local inner, nextPos = scanCode(src, j + 1, true)
					table.insert(out, "{" .. inner .. "}")
					j = if string.sub(src, nextPos, nextPos) == "}" then nextPos + 1 else nextPos
				else
					j += 1
				end
			end
			i = j
		elseif c == "[" then
			local eq = string.match(src, "^%[(=*)%[", i)
			if eq then
				local openEnd = i + #(eq :: string) + 1
				local _, closeEnd = string.find(src, "]" .. (eq :: string) .. "]", openEnd + 1, true)
				table.insert(out, '""')
				i = (closeEnd or n) + 1
			else
				table.insert(out, c)
				i += 1
			end
		else
			table.insert(out, c)
			i += 1
		end
	end
	return table.concat(out), i
end

local function watchcmdReusesConstants(src: string): boolean
	local noComments = graph.stripComments(src)
	if string.find(string.lower(noComments), "watch-passed", 1, true) ~= nil then
		return false
	end
	local code = scanCode(noComments, 1, false)
	return string.find(code, "trackerstate.WATCH_PASSED", 1, true) ~= nil
		and string.find(code, "trackerstate.OLD_WATCH_PASSED", 1, true) ~= nil
		and string.find(code, "trackerstate.isWatchPassed(", 1, true) ~= nil
end

local function entry(status: string, path: string, mode: string?): trackerstate.Entry
	local m = mode or "100644"
	return {
		oldMode = if status == "A" then "000000" else m,
		newMode = if status == "D" then "000000" else m,
		oldBlob = if status == "A" then "0" else "a1",
		newBlob = if status == "D" then "0" else "b2",
		status = status,
		path = path,
	}
end

return t.spec("d0518 watch-passed single definition", function(it)
	it("trackerstate.isWatchPassed matches only watch-passed paths", function()
		t.expect(trackerstate.WATCH_PASSED).toBe(".trackers/watch-passed")
		t.expect(trackerstate.OLD_WATCH_PASSED).toBe("z-nile/watch-passed")
		local isWP = trackerstate.isWatchPassed
		t.expect(type(isWP)).toBe("function")
		t.expect(isWP(".trackers/watch-passed")).toBe(true)
		t.expect(isWP("z-nile/watch-passed")).toBe(true)
		t.expect(isWP(".trackers/watch-passed-extra")).toBe(false)
		t.expect(isWP(".trackers/watch-passed/sub")).toBe(false)
		t.expect(isWP("z-nile/watch-passed.bak")).toBe(false)
		t.expect(isWP("src/watch-passed")).toBe(false)
		t.expect(isWP(".trackers/next")).toBe(false)
		t.expect(isWP("")).toBe(false)
	end)

	it("trackerstate.judge respects allow without widening bare check", function()
		local isWP = trackerstate.isWatchPassed
		-- trackerstate.under and bare judge(true) must stay closed for broker.luau / wrap.luau
		t.expect(trackerstate.under(".trackers/watch-passed", ROOTS)).toBe(false)
		t.expect(trackerstate.under("z-nile/watch-passed", ROOTS)).toBe(false)
		t.expect(trackerstate.judge({ entry("M", ".trackers/watch-passed") }, ROOTS, true) ~= nil).toBe(true)
		t.expect(trackerstate.judge({ entry("M", "z-nile/watch-passed") }, ROOTS, true) ~= nil).toBe(true)
		-- With allow = trackerstate.isWatchPassed, regular watch-passed files pass
		local opts: trackerstate.Options = { sequestered = true, allow = isWP }
		t.expect(trackerstate.judge({ entry("M", ".trackers/watch-passed") }, ROOTS, opts)).toBe(nil)
		t.expect(trackerstate.judge({ entry("A", "z-nile/watch-passed") }, ROOTS, opts)).toBe(nil)
		-- Symlinks, siblings, and mixed commits still fail closed
		t.expect(trackerstate.judge({ entry("A", ".trackers/watch-passed", "120000") }, ROOTS, opts) ~= nil)
			.toBe(true)
		t.expect(trackerstate.judge({ entry("M", ".trackers/watch-passed-extra") }, ROOTS, opts) ~= nil)
			.toBe(true)
		t.expect(
			trackerstate.judge(
				{ entry("M", ".trackers/watch-passed"), entry("M", "src/code.lua") },
				ROOTS,
				opts
			) ~= nil
		).toBe(true)
	end)

	it("watchcmd reuses trackerstate watch-passed constants", function()
		local src = fs.readFile(`{TOP}/z-nile/engine/watchcmd.luau`)
		t.expect(watchcmdReusesConstants(src)).toBe(true)

		-- Self-tests: reject comments/strings faking trackerstate.* and any quote spelling of watch-passed
		local validWithCommentAndNestedBacktick = [[
			-- comment naming ".trackers/watch-passed" and trackerstate.isWatchPassed(p)
			local a = trackerstate.WATCH_PASSED
			local b = trackerstate.OLD_WATCH_PASSED
			local c = `{last or `nested {code}`}`
			return trackerstate.isWatchPassed(p)
		]]
		t.expect(watchcmdReusesConstants(validWithCommentAndNestedBacktick)).toBe(true)

		local onlyInLineComment = [[
			-- trackerstate.WATCH_PASSED trackerstate.OLD_WATCH_PASSED trackerstate.isWatchPassed(p)
			local a = "x"
		]]
		t.expect(watchcmdReusesConstants(onlyInLineComment)).toBe(false)

		local onlyInBlockComment = [=[
			--[[ trackerstate.WATCH_PASSED trackerstate.OLD_WATCH_PASSED trackerstate.isWatchPassed(p) ]]
			local a = "x"
		]=]
		t.expect(watchcmdReusesConstants(onlyInBlockComment)).toBe(false)

		local onlyInStrings = [[
			local a = "trackerstate.WATCH_PASSED"
			local b = 'trackerstate.OLD_WATCH_PASSED'
			local c = `trackerstate.isWatchPassed(p)`
		]]
		t.expect(watchcmdReusesConstants(onlyInStrings)).toBe(false)

		local singleQuotedBypass = [[
			local a = trackerstate.WATCH_PASSED
			local b = 'z-nile/watch-passed'
			local c = trackerstate.OLD_WATCH_PASSED
			return trackerstate.isWatchPassed(p)
		]]
		t.expect(watchcmdReusesConstants(singleQuotedBypass)).toBe(false)

		local backtickBypass = [[
			local a = trackerstate.WATCH_PASSED
			local b = trackerstate.OLD_WATCH_PASSED
			local c = `.trackers/watch-passed`
			return trackerstate.isWatchPassed(p)
		]]
		t.expect(watchcmdReusesConstants(backtickBypass)).toBe(false)

		local longBracketBypass = [==[
			local a = trackerstate.WATCH_PASSED
			local b = trackerstate.OLD_WATCH_PASSED
			local c = [[.trackers/watch-passed]]
			local d = [=[z-nile/watch-passed]=]
			return trackerstate.isWatchPassed(p)
		]==]
		t.expect(watchcmdReusesConstants(longBracketBypass)).toBe(false)
	end)
end)
