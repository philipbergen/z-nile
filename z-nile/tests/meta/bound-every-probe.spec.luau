--!strict
-- c0192, c0455: the check that holds the rule of the retired lesson zz-review/bound-every-probe (c0455 pruned it: its
-- row in z-nile/skills/graduated.tsv says where it went). It holds in the gate what the lesson said: the hook's logic
-- refuses a bare probe and names the wrapper, lets the wrapped one through, AGENTS.md still carries the rule sentence,
-- every file that enforces it exists, and the lesson is retired through the ledger, not deleted without a trace.
-- Run from z-nile/, as every spec in tests/ is. c0557: it runs the hook itself (scripts/hooks/pre-bash.sh, which
-- names the wrapper by the checkout's path) and reads the ledger as the tab-separated file it is, so it needs no engine
-- module and holds under the Go engine as it does under the Luau one.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
-- the retired lessons' ledger: one tab-separated row per lesson, its id first
local LEDGER_PATH = "z-nile/skills/graduated.tsv"
-- the files that enforce the rule (the retired lesson's Enforced by line named them; c0524: the Go files that took
-- the roles of the bounded runner, the reaper and the hook's scanner when the Luau and Perl engine was retired)
local ENFORCING = {
	"AGENTS.md",
	"z-nile/go/internal/cmd/run/run.go",
	"scripts/hooks/pre-bash.sh",
	"z-nile/go/internal/cmd/reap/reap.go",
	"z-nile/go/internal/boundcmd/boundcmd.go",
	"z-nile/tests/acceptance/c0191/docs.spec.luau",
}

local AGENTS_PATH = "AGENTS.md"

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(s: string, needle: string): boolean
	return string.find(s, needle, 1, true) ~= nil
end

-- the sentence from "Run every probe" to the first "when you do." after it, or nil when AGENTS.md has none
local function sentence(agents: string): string?
	local from = string.find(agents, "Run every probe", 1, true)
	if not from then
		return nil
	end
	local _, to = string.find(agents, "when you do.", from, true)
	return if to then string.sub(agents, from, to) else nil
end

-- the hook as Claude Code calls it: the tool call's JSON on stdin, exit 2 refuses with the reason on stderr
local function hook(command: string): process.ExecResult
	return process.exec("bash", { `{TOP}/scripts/hooks/pre-bash.sh` }, {
		cwd = TOP,
		stdio = { stdin = `\{"tool_input":\{"command":"{command}"\}\}` },
	})
end

return t.spec("zz-review/bound-every-probe", function(it)
	it(
		"[zz-review/bound-every-probe] a bare probe is refused and the wrapped one passes, AGENTS.md carries the rule, the enforcing files exist, and the lesson is retired through the ledger",
		function()
			local bare = hook("lune run probe.luau")
			t.expect(bare.code).toBe(2)
			t.expect(has(bare.stderr, `{TOP}/zn run --time`)).toBe(true)
			local wrapped = hook("./zn run --time 60 -- lune run probe.luau")
			t.expect(wrapped.code).toBe(0)

			local rule = sentence(read("AGENTS.md"))
			t.expect(rule ~= nil).toBe(true) -- AGENTS.md without the rule is a failure, never a pass
			t.expect(has(read(AGENTS_PATH), "Run every probe")).toBe(true)
			for _, path in ENFORCING do
				t.expect(`{path} {fs.isFile(`{TOP}/{path}`)}`).toBe(`{path} true`)
			end
			-- the lesson is retired through the ledger and its file is gone
			local retired = false
			for line in string.gmatch(read(LEDGER_PATH), "[^\n]+") do
				retired = retired or string.sub(line, 1, 28) == "zz-review/bound-every-probe\t"
			end
			t.expect(retired).toBe(true)
			t.expect(fs.isFile(`{TOP}/z-nile/skills/zz-review/lessons/bound-every-probe.md`)).toBe(false)
		end
	)
end)
