--!strict
-- c0506: the repository's root README.md onboards developers who already use AI agents: the owner's hook word for word,
-- then exactly four sections (what it is, what it does, how it works, how to get started), no proof numbers, the seven
-- stages and where the person acts, a getting-started path in this repository, and nothing it names that is not there.
-- Reads the checkout's README.md as text and asks `./zn --help` which commands exist; writes nothing.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local ROOT = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PATH = `{ROOT}/README.md`

-- The owner's hook (guess G3, ruled 2026-12-05): three blocks, word for word.
local HOOK = {
	"# z-nile",
	"**You bring ideas and approve designs. AI agents carry everything in between.**",
	"Stop babysitting five terminals. Workers pick up tickets, design, build, review and follow dependencies from the bottom. When they need a decision they record a guess and keep going. Nothing lands until you say yes.",
}
local SECTIONS = { "What it is", "What it does", "How it works", "How to get started" }
local STAGES = { "idea", "design", "bundle", "code", "review", "approval", "landed" }

local function has(text: string, part: string): boolean
	return string.find(text, part, 1, true) ~= nil
end

local function readme(): string
	if not fs.isFile(PATH) then
		error("the repository has no README.md at its root", 0)
	end
	return fs.readFile(PATH)
end

-- The lines of a text, without the fenced code blocks (``` or ~~~), each fence line dropped too.
local function prose(text: string): { string }
	local out: { string } = {}
	local fenced = false
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if string.match(line, "^%s*```") or string.match(line, "^%s*~~~") then
			fenced = not fenced
		elseif not fenced then
			table.insert(out, line)
		end
	end
	return out
end

-- Splits a README into the block before its first "## " heading (outside fences) and each "## " section in order.
type Section = { title: string, body: string }
local function split(text: string): (string, { Section })
	local head: { string } = {}
	local sections: { Section } = {}
	local fenced = false
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		if string.match(line, "^%s*```") or string.match(line, "^%s*~~~") then
			fenced = not fenced
		end
		local title = if fenced then nil else string.match(line, "^## (.-)%s*$")
		if title then
			table.insert(sections, { title = title, body = "" })
		elseif #sections > 0 then
			sections[#sections].body ..= line .. "\n"
		else
			table.insert(head, line)
		end
	end
	return table.concat(head, "\n"), sections
end

local function section(text: string, title: string): string
	local _, sections = split(text)
	for _, s in sections do
		if s.title == title then
			return s.body
		end
	end
	error(`README has no "## {title}" section`, 0)
end

-- Asserts that every part occurs in text, each after the one before it.
local function inOrder(text: string, parts: { string })
	local at = 0
	for _, part in parts do
		local found = string.find(text, part, at + 1, true)
		if found == nil then
			error(`missing, or not after the part before it: {part}`, 0)
		end
		t.expect(found > at).toBe(true)
		at = found
	end
end

return t.spec("c0506 the root README onboards developers who already use AI agents", function(it)
	it(
		"AC1: the README opens with the owner's hook, word for word: the heading, the bold line and the paragraph",
		function()
			local head = split(readme())
			local blocks: { string } = {}
			for block in string.gmatch(head .. "\n\n", "(.-)\n%s*\n") do
				local trimmed = (string.gsub(string.gsub(block, "^%s+", ""), "%s+$", ""))
				if trimmed ~= "" then
					table.insert(blocks, trimmed)
				end
			end
			t.expect(blocks).toEqual(HOOK)
		end
	)

	it(
		"AC2: after the hook come exactly four sections, in order, and no other heading of that level",
		function()
			local _, sections = split(readme())
			local titles: { string } = {}
			for _, s in sections do
				table.insert(titles, s.title)
			end
			t.expect(titles).toEqual(SECTIONS)
			for _, s in sections do
				local words = string.gsub(s.body, "%s+", "")
				t.expect(#words > 0).toBe(true)
			end
		end
	)

	it(
		"AC3: the README carries no proof numbers: no digit outside code, link targets and list numbering",
		function()
			local found: { string } = {}
			for _, line in prose(readme()) do
				local plain = string.gsub(line, "^%s*%d+[.)]%s", "")
				plain = string.gsub(plain, "`[^`]*`", "")
				plain = string.gsub(plain, "%]%([^)]*%)", "]")
				plain = string.gsub(plain, "<[^>]*>", "")
				if string.find(plain, "%d") then
					table.insert(found, line)
				end
			end
			t.expect(table.concat(found, "\n")).toBe("")
		end
	)

	it(
		"AC4: How it works names the seven stages in order and where the person acts, and says dispatch never guesses",
		function()
			local body = section(readme(), "How it works")
			local bold: { string } = {}
			for _, stage in STAGES do
				table.insert(bold, `**{stage}**`)
			end
			inOrder(body, bold)
			t.expect(has(body, "`/z-idea`")).toBe(true)
			t.expect(has(body, "`./zn approve <id>`")).toBe(true)
			t.expect(has(body, "`./zn done`")).toBe(true)
			local said = false
			for paragraph in string.gmatch(body .. "\n\n", "(.-)\n%s*\n") do
				if has(paragraph, "`./zn dispatch") and has(paragraph, "never guesses") then
					said = true
				end
			end
			t.expect(said).toBe(true)
		end
	)

	it(
		"AC5: How to get started runs from a fork and setup to a first ticket, in this repository only",
		function()
			local body = section(readme(), "How to get started")
			t.expect(has(string.lower(body), "fork")).toBe(true)
			t.expect(has(body, "[SETUP.md](SETUP.md)")).toBe(true)
			t.expect(has(body, "Using it in another repository is not supported yet.")).toBe(true)
			inOrder(body, {
				"z-nile/setup.sh",
				"`/z-idea`",
				"`/z-design <id>`",
				"`./zn approve <id>`",
				"`./zn ready <id>`",
				"`/z-code <R-id>`",
			})
		end
	)

	it(
		"AC6: every ./zn command the README names is one ./zn --help lists, and every /z- skill it names exists",
		function()
			local help = process.exec(`{ROOT}/zn`, { "--help" }, { cwd = ROOT })
			local listed: { [string]: boolean } = {}
			for word in string.gmatch(help.stdout .. "\n" .. help.stderr, "\n  ([%w%-]+)") do
				listed[word] = true
			end
			t.expect(listed["approve"] == true and listed["ready"] == true).toBe(true)
			local text = readme()
			local missing: { string } = {}
			local commands = 0
			for word in string.gmatch(text, "%./zn ([%w%-]+)") do
				commands += 1
				if not listed[word] then
					table.insert(missing, `./zn {word}`)
				end
			end
			local skills = 0
			for name in string.gmatch(" " .. text, "[%s`(]/(zz?%-[%a%-]+)") do
				skills += 1
				if not fs.isFile(`{ROOT}/z-nile/skills/{name}/SKILL.md`) then
					table.insert(missing, `/{name}`)
				end
			end
			t.expect(table.concat(missing, ", ")).toBe("")
			t.expect(commands >= 4 and skills >= 3).toBe(true)
		end
	)

	it("AC7: every relative link in the README resolves to a file or folder of the checkout", function()
		local broken: { string } = {}
		local relative = 0
		for target in string.gmatch(readme(), "%]%(([^)%s]+)%)") do
			if not (string.match(target, "^%a[%w+.-]*:") or string.sub(target, 1, 1) == "#") then
				relative += 1
				local path = string.gsub(target, "#.*$", "")
				if not (fs.isFile(`{ROOT}/{path}`) or fs.isDir(`{ROOT}/{path}`)) then
					table.insert(broken, target)
				end
			end
		end
		t.expect(table.concat(broken, ", ")).toBe("")
		t.expect(relative >= 2).toBe(true)
	end)
end)
