--!strict
-- c0466 AC6: the pure rules are called where the Design says (reads the engine as text, as other wiring specs do).
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end
local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end
-- the text of `function cmd.<name>` up to the next `\nfunction cmd.`
local function body(text: string, name: string): string
	local from = string.find(text, `function cmd.{name}(`, 1, true) or 1
	local to = string.find(text, "\nfunction cmd.", from + 1, true) or #text
	return string.sub(text, from, to)
end

return t.spec("c0466 wiring", function(it)
	local main = read("z-nile/engine/main.luau")
	it("AC6: finish runs the preflight after its own check and before the affected specs", function()
		local f = body(main, "finish")
		local a = string.find(f, "preflight.run", 1, true)
		local b = string.find(f, "z-nile/affected", 1, true)
		t.expect(a ~= nil and b ~= nil and (a :: number) < (b :: number)).toBe(true)
		t.expect(has(f, "finish: preflight")).toBe(true)
	end)
	it("AC6: the dispatcher appends the filed-review line to the trail beside its print", function()
		local d = read("z-nile/engine/dispatcher.luau")
		t.expect(has(d, "autospend.filedLine(")).toBe(true)
		t.expect(has(d, "filed.log")).toBe(true)
		t.expect(has(read("z-nile/engine/main.luau"), "filed.log")).toBe(true)
		local a = string.find(d, "autospend.filedLine(", 1, true)
		t.expect(a ~= nil and (string.find(d, "the review is", 1, true) :: number) < (a :: number) + 400)
			.toBe(true)
	end)
	it(
		"AC6: land, status and model call the automatic writer; the writer refuses the main checkout softly",
		function()
			t.expect(has(body(main, "land"), "autospend.row(")).toBe(true)
			t.expect(has(body(main, "status"), "autospend.row(")).toBe(true)
			t.expect(has(read("z-nile/engine/modelcmd.luau"), "autospend.row(")).toBe(true)
			t.expect(has(main, "spend: not recorded (main checkout")).toBe(true)
		end
	)
	it(
		"AC6: typed spend and the dispatcher's raft-mode row take the raft prefix from autospend.raftSubject",
		function()
			t.expect(has(body(main, "spend"), "autospend.raftSubject")).toBe(true)
			t.expect(has(read("z-nile/engine/dispatcher.luau"), "autospend.raftSubject")).toBe(true)
		end
	)
	it("AC6: new and status preparing write the first mark", function()
		t.expect(has(body(main, "new"), "autospend.mark")).toBe(true)
		t.expect(has(body(main, "status"), "autospend.mark")).toBe(true)
	end)
end)
