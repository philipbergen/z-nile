--!strict
-- c0278 AC10, AC13: the rules restate closing an issue as won't do wherever the statuses, the published changes and the
-- commands are listed (zz-rules and the usage text), and close joins neither the read-only set nor the main checkout's
-- allowed list.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

-- specs run from z-nile's home: the checkout's files are read from the top
local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end
local function rules(): string
	return read("z-nile/skills/zz-rules/SKILL.md")
end
local function bullet(text: string, prefix: string): string
	for line in string.gmatch(text, "[^\n]+") do
		if string.sub(line, 1, #prefix) == prefix then
			return line
		end
	end
	error(`no line starting {prefix}`, 2)
end
local function says(s: string?, needle: string): boolean
	return s ~= nil and string.find(s, needle, 1, true) ~= nil
end

return t.spec("c0278 docs", function(it)
	it("zz-rules' Statuses, Published or carried, direct-push and Paths bullets name closed", function()
		local text = rules()
		local statuses = bullet(text, "- **Statuses**")
		t.expect(says(statuses, "`new -> preparing -> prepared -> active -> done`")).toBe(true)
		t.expect(says(statuses, "`closed` (won't do)")).toBe(true)
		t.expect(says(statuses, "set only by `./zn close`")).toBe(true)
		t.expect(says(statuses, "nothing moves a closed issue")).toBe(true)
		local published = bullet(text, "- **Published or carried.**")
		t.expect(says(published, "`close`")).toBe(true)
		t.expect(says(published, "`close --carry`")).toBe(true)
		local push = bullet(text, "- **The direct-push exception.**")
		t.expect(says(push, "one added `wont_do:` line (what `close` publishes)")).toBe(true)
		t.expect(says(push, "never again once closed")).toBe(true)
		-- what c0081 pins stays
		t.expect(says(push, "`.trackers/next`")).toBe(true)
		t.expect(says(push, "only go up")).toBe(true)
		local paths = bullet(text, "- **Paths**")
		t.expect(says(paths, "a closed issue stays in its backlog folder with status `closed`")).toBe(true)
	end)

	it("zz-rules' commands table has a close row and Other commands lists close and list closed", function()
		local text = rules()
		local row = bullet(text, '| close | `./zn close <issue> --reason "<why>" [--carry]` |')
		for _, needle in
			{
				"`wont_do: <why>`",
				"`closed-…`",
				"in a worktree",
				"`--carry`",
				"`./zn list closed`",
				"`./zn find`",
				"preparing",
				"`depends_on`",
				"`./zn unfold",
			}
		do
			if not says(row, needle) then
				error(`the close row lacks {needle}: {row}`)
			end
		end
		local other = string.match(text, "## Other commands\n(.-)\n## ") :: string
		t.expect(other ~= nil).toBe(true)
		t.expect(says(other, '- `./zn close <issue> --reason "<why>" [--carry]`')).toBe(true)
		t.expect(says(other, "- `./zn list [backlog|active|done|closed]`")).toBe(true)
		t.expect(says(other, "- `./zn list [backlog|active|done]`\n")).toBe(false)
	end)

	it(
		"zz-rules' land sentences say a capture never edits a closed issue or adds one to a depends_on",
		function()
			local text = rules()
			local push = bullet(text, "- **The direct-push exception.**")
			t.expect(
				says(
					push,
					"never a closed issue's document, and never adding a closed issue to a `depends_on`"
				)
			)
				.toBe(true)
			local land = bullet(text, "2. **Push and open the PR**")
			t.expect(
				says(land, "refuses a closed issue's document and a `depends_on` that adds a closed issue")
			)
				.toBe(true)
		end
	)

	it(
		"usage names close and list closed, and close is neither read-only nor allowed in the main checkout",
		function()
			-- c0524 override: the usage and the command tables are the Go zn's (z-nile/engine/main.luau is deleted)
			local main = read("z-nile/go/cmd/zn/main.go")
			local usage = string.match(main, "const usage = `(.-)`") :: string
			t.expect(usage ~= nil).toBe(true)
			t.expect(says(usage, '\n  close <issue> --reason "<why>" [--carry]')).toBe(true)
			t.expect(says(usage, "\n  list [backlog|active|done|closed]")).toBe(true)
			-- c0524 override: read-only is a Go command table's `readOnly: true`; no table registers close so
			local readOnly = ""
			for _, name in fs.readDir(`{TOP}/z-nile/go/cmd/zn`) do
				if string.match(name, "%.go$") and not string.match(name, "_test%.go$") then
					readOnly ..= read(`z-nile/go/cmd/zn/{name}`) .. "\n"
				end
			end
			t.expect(readOnly ~= "").toBe(true)
			t.expect(string.match(readOnly, '"close":%s*{[^\n]*readOnly: true') ~= nil).toBe(false)
			local allowed = string.match(
				rules(),
				"The complete list of commands that may run there:\n(.-)\n   The tracker enforces"
			) :: string
			t.expect(allowed ~= nil).toBe(true)
			t.expect(says(allowed, "`close`")).toBe(false)
			-- --carry is a flag that takes no value
			-- c0524 override: the Go flag reader's flags without a value (internal/cmd/cli/flags.go)
			local flags = read("z-nile/go/internal/cmd/cli/flags.go")
			t.expect(string.match(flags, '\n\t"%-%-carry":%s+true,') ~= nil).toBe(true)
		end
	)
end)
