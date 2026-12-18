--!strict
-- d0297: no gate, hook or forwarder passes `--own-acceptance` (the flag that lets the selector print a layer's own
-- sequestered acceptance specs; only `./zn finish` passes it, and `./zn salvage`, which finishes salvaged layers). Its
-- watch file names the files that run the selector, so a change to one of them reruns this scan; the scan itself reads
-- every file a gate or hook runs from. Since c0524 the selector and every command are Go: the scan reads the non-test
-- Go of z-nile/go too, where the flag is named only by the selector (`zn affected`) and by the one in-process call of it
-- (deliveryutil.OwnAcceptanceSpecs), which only finish and salvage call.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

-- the files allowed to name the flag in code: the selector, which defines it, and its in-process form
local ALLOWED: { [string]: boolean } = {
	["z-nile/go/internal/cmd/affected/affected.go"] = true,
	["z-nile/go/internal/cmd/deliveryutil/stages.go"] = true,
}
-- the commands allowed to call the in-process form: finish, and salvage, which finishes the layers it salvages
local IN_PROCESS_CALLERS: { [string]: boolean } = {
	["z-nile/go/internal/cmd/finish/finish.go"] = true,
	["z-nile/go/internal/cmd/salvage/salvage.go"] = true,
}

-- The code part of one line: the line up to its comment. A comment starts at the marker (`--` in a .luau file, `//` in
-- a .go file, `#` in any other) when only whitespace comes before it on the line, or when whitespace comes on both
-- sides of it, and in either case only outside a string literal (`"`, `'` or a backtick; a backslash escapes in Luau,
-- inside a shell's double quotes and inside Go's `"` and `'`, never in a Go raw string), so
-- `"./zn run --time 60 -- ./zn affected --own-acceptance"` stays code (review 001 F1). A Luau long string (`[[...]]`)
-- and a Go raw string over several lines are not tracked: this is a guard over one line at a time.
local function codeOf(line: string, luau: boolean, go: boolean?): string
	local marker = if go then "//" elseif luau then "--" else "#"
	local quote: string? = nil
	local escaped = false
	local leading = true
	for i = 1, #line do
		local c = string.sub(line, i, i)
		if quote then
			if escaped then
				escaped = false
			elseif c == "\\" and (luau or quote == '"' or (go and quote == "'")) then
				escaped = true
			elseif c == quote then
				quote = nil
			end
		else
			if string.sub(line, i, i + #marker - 1) == marker then
				if leading then
					return ""
				end
				local before = string.sub(line, i - 1, i - 1)
				local after = string.sub(line, i + #marker, i + #marker)
				if string.match(before, "^%s$") and string.match(after, "^%s$") then
					return string.sub(line, 1, i - 1)
				end
			end
			if c == '"' or c == "'" or c == "`" then
				quote = c
			end
			if not string.match(c, "^%s$") then
				leading = false
			end
		end
	end
	return line
end

-- uses of the flag in code: a comment that names it is not a use
local function uses(text: string, luau: boolean, go: boolean?): number
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		for _ in string.gmatch(codeOf(line, luau, go), "%-%-own%-acceptance") do
			n += 1
		end
	end
	return n
end

return t.spec("d0297 no gate, hook or forwarder passes --own-acceptance", function(it)
	it("the files a gate, hook or forwarder runs from never use the flag", function()
		local listed = process.exec("git", {
			"ls-files",
			"--",
			"zn",
			"scripts",
			":(glob)z-nile/*.sh",
			":(glob)z-nile/*.luau",
			"z-nile/bin",
			"z-nile/lib",
			"z-nile/scripts",
			".claude",
			":(glob)z-nile/go/**/*.go",
			":(exclude,glob)z-nile/go/**/*_test.go",
			":(exclude,glob)z-nile/go/**/testdata/**",
			":(exclude,glob)**/.tracker/**",
		}, { cwd = TOP })
		t.expect(listed.ok).toBe(true)
		local seen, seenGo = 0, 0
		local holders: { string } = {}
		-- the callers of the selector's in-process form, outside the file that defines it
		local inProcess: { string } = {}
		for path in string.gmatch(listed.stdout, "[^\n]+") do
			-- the selector defines the flag and its in-process form passes it: the two files allowed to name it in code
			if not ALLOWED[path] and fs.isFile(`{TOP}/{path}`) then
				seen += 1
				local go = string.sub(path, -3) == ".go"
				if go then
					seenGo += 1
				end
				local text = fs.readFile(`{TOP}/{path}`)
				if uses(text, string.sub(path, -5) == ".luau", go) > 0 then
					table.insert(holders, path)
				end
				if
					go
					and string.find(text, "OwnAcceptanceSpecs(", 1, true)
					and not IN_PROCESS_CALLERS[path]
				then
					table.insert(inProcess, path)
				end
			end
		end
		t.expect(seen > 0).toBe(true)
		t.expect(seenGo > 0).toBe(true)
		t.expect(holders).toEqual({})
		t.expect(inProcess).toEqual({})
		for path in ALLOWED do
			t.expect(`{path} {fs.isFile(`{TOP}/{path}`)}`).toBe(`{path} true`)
		end
		t.expect(fs.isFile(`{TOP}/z-nile/check.sh`)).toBe(true)
	end)

	it("the scan counts the flag in code and in strings, and not in comments", function()
		local FLAG = "--own" .. "-acceptance"
		-- Luau: an argv, a shell string holding ` -- ` before the flag, an escaped quote; comments are not uses
		t.expect(uses(`local argv = \{ "affected", "--project", "z-nile", "{FLAG}" }`, true)).toBe(1)
		t.expect(
			uses(
				`sh.run("bash", \{ "-c", "./zn run --time 60 -- ./zn affected --project z-nile {FLAG}" })`,
				true
			)
		).toBe(1)
		t.expect(uses(`local s = './zn run --time 60 -- ./zn affected {FLAG}' -- the shell form`, true))
			.toBe(1)
		t.expect(uses(`local s = "a \\" -- {FLAG}"`, true)).toBe(1)
		t.expect(uses(`x() -- names {FLAG}`, true)).toBe(0)
		t.expect(uses(`  -- {FLAG}`, true)).toBe(0)
		t.expect(uses(`--{FLAG}`, true)).toBe(0)
		-- shell: a command, a quoted `#`; comments are not uses
		t.expect(uses(`./zn run --time 60 -- ./zn affected {FLAG}`, false)).toBe(1)
		t.expect(uses(`echo "a # {FLAG}"`, false)).toBe(1)
		t.expect(uses(`# {FLAG}`, false)).toBe(0)
		t.expect(uses(`echo hi # {FLAG}`, false)).toBe(0)
		-- Go: an argv, a string holding ` // ` before the flag, a raw string, an escaped quote; comments are not uses
		t.expect(uses(`code := affected.Run(ctx, env, []string\{"{FLAG}"})`, false, true)).toBe(1)
		t.expect(uses(`s := "sh -c 'x' // {FLAG}"`, false, true)).toBe(1)
		t.expect(uses(`s := \`a // {FLAG}\``, false, true)).toBe(1)
		t.expect(uses(`s := "a \\" // {FLAG}"`, false, true)).toBe(1)
		t.expect(uses(`x() // names {FLAG}`, false, true)).toBe(0)
		t.expect(uses(`\t// {FLAG}`, false, true)).toBe(0)
		t.expect(uses(`x() -- {FLAG}`, false, true)).toBe(1)
		-- every line counts
		t.expect(uses(`a {FLAG}\nb {FLAG}\n# {FLAG}`, false)).toBe(2)
	end)
end)
