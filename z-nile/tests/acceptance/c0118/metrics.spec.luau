--!strict
-- c0118 AC8 (design review 006 F3): metrics counts review rounds by the board's rule, `boardview.rounds`, not by a copy of
-- its patterns. c0116's metrics counts rounds in two functions of z-nile/engine/main.luau, `designRoundsIn(dir)` (a
-- folder's design rounds: the per-issue table, the per-raft roll-up, retired rafts) and `codeRounds(dir)` (a raft's
-- code rounds). Their outputs can't tell a copy from the shared rule (the patterns are the same), so this pins the
-- source, comments left out: each function's body calls `boardview.rounds`, and no string literal in it names review files
-- in any spelling (design review 007 F2). Other places in
-- main.luau that name review files for other purposes (z-raft's coherence review) are not metrics and are not read.
-- c0524 override: the engine is the Go zn (z-nile/engine is deleted). The counters are the methods `designRoundsIn` and
-- `codeRoundsIn` of z-nile/go/internal/cmd/metrics/metrics.go, and the shared rule is `spendutil.CountReviewRounds`, which
-- the board counts through too. The finder and the reading below take Go as well (`func`, `}`, `//` and `/* */`).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

-- The body of the function `name` declared in `text` (`local function <name>(` at any indent), up to the first line
-- that is that indent followed by `end`; nil when there is no such function.
-- c0524 override: or a Go `func <name>(` or `func (<receiver>) <name>(`, up to the line that is that indent and `}`
local function body(text: string, name: string): string?
	local lines = string.split(text, "\n")
	for i, line in lines do
		local indent = string.match(line, `^(%s*)local function {name}%(`)
		local close = `{indent}end`
		if not indent then
			indent = string.match(line, `^(%s*)func {name}%(`)
				or string.match(line, `^(%s*)func %b() {name}%(`)
			close = `{indent}}`
		end
		if indent then
			local out = { line }
			for j = i + 1, #lines do
				table.insert(out, lines[j])
				if lines[j] == close then
					return table.concat(out, "\n")
				end
			end
			return nil
		end
	end
	return nil
end

-- `src` read as Luau, without its comments: the code with every comment removed (line `--` and long `--[[ ]]`,
-- `--[=[ ]=]`) and every string literal's text replaced by `""`, and every string literal's contents (quoted '…', "…",
-- `…` and long [[ ]] / [=[ ]=] brackets). Neither a comment nor a string naming `boardview.rounds(` counts as the call
-- (design review 007 F2, 008 F2), and a comment's `review` is not a pattern.
-- c0524 override: `go` also drops Go's comments (`//` to the line's end, `/* */`); a Go rune literal ('x') reads as a
-- string, which only adds a literal that never names review files.
local function scan(src: string, go: boolean?): (string, { string })
	local code: { string } = {}
	local strings: { string } = {}
	local i, n = 1, #src
	local function longClose(at: number): (number?, number?)
		local eq = string.match(src, "^%[(=*)%[", at)
		if not eq then
			return nil, nil
		end
		local close = "]" .. eq .. "]"
		local e = string.find(src, close, at + #eq + 2, true)
		return at + #eq + 2, e and (e + #close - 1) or n
	end
	while i <= n do
		local c = string.sub(src, i, i)
		if go and c == "/" and string.sub(src, i + 1, i + 1) == "/" then
			local nl = string.find(src, "\n", i, true)
			i = nl or (n + 1)
		elseif go and c == "/" and string.sub(src, i + 1, i + 1) == "*" then
			local e = string.find(src, "*/", i + 2, true)
			i = if e then e + 2 else n + 1
		elseif not go and c == "-" and string.sub(src, i + 1, i + 1) == "-" then
			local first, last = longClose(i + 2)
			if first then
				i = (last :: number) + 1
			else
				local nl = string.find(src, "\n", i, true)
				i = nl or (n + 1)
			end
		elseif not go and c == "[" and string.match(src, "^%[=*%[", i) then
			local first, last = longClose(i)
			local e = last :: number
			local closeLen = #(string.match(src, "^%[(=*)%[", i) :: string) + 2
			table.insert(strings, string.sub(src, first :: number, e - closeLen))
			table.insert(code, '""') -- a string's text is never code (design review 008 F2)
			i = e + 1
		elseif c == '"' or c == "'" or c == "`" then
			local j = i + 1
			while j <= n do
				local d = string.sub(src, j, j)
				if d == "\\" then
					j += 2
				elseif d == c or (d == "\n" and c ~= "`") then
					break
				else
					j += 1
				end
			end
			table.insert(strings, string.sub(src, i + 1, j - 1))
			table.insert(code, '""') -- a string's text is never code (design review 008 F2)
			i = j + 1
		else
			table.insert(code, c)
			i += 1
		end
	end
	return table.concat(code), strings
end

-- what a counter's body does, read without comments: whether it calls `boardview.rounds(`, and the string literals
-- that name review files in any spelling (any literal containing `review`: `review%-%d`, `^design%-review%-(%d+)%.md$`,
-- a `string.format` template), which only a counter of its own needs
-- c0524 override: `go` reads a Go body, whose call to the shared rule is `spendutil.CountReviewRounds(`
local function reads(b: string, go: boolean?): (boolean, { string })
	local code, strings = scan(b, go)
	local own: { string } = {}
	for _, s in strings do
		if string.find(string.lower(s), "review", 1, true) then
			table.insert(own, s)
		end
	end
	local call = if go then "spendutil.CountReviewRounds(" else "boardview.rounds("
	return string.find(code, call, 1, true) ~= nil, own
end

return t.spec("c0118 metrics rounds", function(it)
	-- c0441 override: metrics moved to z-nile/engine/cmd/metrics.luau
	-- c0524 override: metrics is the Go zn's
	local text = fs.readFile(`{TOP}/z-nile/go/internal/cmd/metrics/metrics.go`)
	-- c0524 override: the Go name of each counter (codeRounds became the method codeRoundsIn)
	local GO_NAME: { [string]: string } = { designRoundsIn = "designRoundsIn", codeRounds = "codeRoundsIn" }

	it("the body finder reads a nested function to its own end", function()
		local sample =
			"local function a(x)\n\tlocal function codeRounds(dir)\n\t\tlocal _, c = boardview.rounds(paths)\n\tend\n\treturn 1\nend\n"
		local b = body(sample, "codeRounds")
		t.expect(b ~= nil).toBe(true)
		t.expect((string.find(b :: string, "return 1", 1, true))).toBe(nil)
		t.expect(body(sample, "missing")).toBe(nil)
	end)

	it(
		"the reading sees through comments and every spelling of a round-file pattern (design review 007 F2)",
		function()
			-- the intended counter: the call, no literal of its own (a "--note" string is not a comment)
			local calls, own = reads('local d = boardview.rounds(paths)\nlocal s = "--note review"')
			t.expect(calls).toBe(true)
			t.expect(#own).toBe(1) -- a literal naming review counts, even beside the call
			calls, own = reads("local d = boardview.rounds(paths)\nreturn d")
			t.expect(calls).toBe(true)
			t.expect(#own).toBe(0)
			-- evasion 1: a comment naming the call, with the counter's own pattern in the capture form
			calls, own = reads(
				'-- the same rule as boardview.rounds(paths)\nif string.match(n, "^design%-review%-(%d+)%.md$") then c += 1 end'
			)
			t.expect(calls).toBe(false)
			t.expect(#own).toBe(1)
			-- evasion 2: the call only inside a long comment; the short pattern spelling
			calls, own =
				reads('--[[ boardview.rounds(paths) ]]\nif string.find(n, "review%-%d") then c += 1 end')
			t.expect(calls).toBe(false)
			t.expect(#own).toBe(1)
			-- evasion 3: a long-bracket string and a format template
			calls, own =
				reads('local p = [[^review%-(%d+)%.md$]]\nlocal f = string.format("%s-review-%03d.md", k, i)')
			t.expect(#own).toBe(2)
			-- a call written only inside a string is no call (design review 008 F2)
			calls, own = reads('local s = "boardview.rounds(paths)"\nreturn s')
			t.expect(calls).toBe(false)
			calls, own = reads("local s = [[boardview.rounds(paths)]]\nreturn s")
			t.expect(calls).toBe(false)
			-- a comment that says "review" is no literal
			calls, own = reads("-- count the review rounds\nlocal d = boardview.rounds(paths)")
			t.expect(calls).toBe(true)
			t.expect(#own).toBe(0)
		end
	)

	for _, name in { "designRoundsIn", "codeRounds" } do
		it(`metrics' {name} counts through boardview.rounds and keeps no pattern of its own`, function()
			local b = body(text, GO_NAME[name])
			if not b then
				error(
					`z-nile/go/internal/cmd/metrics/metrics.go has no func {GO_NAME[name]} (c0116's metrics counter)`
				)
			end
			local calls, own = reads(b :: string, true)
			t.expect(calls).toBe(true)
			if #own > 0 then
				error(`{name} names round files itself: {table.concat(own, ", ")}`)
			end
		end)
	end
end)
