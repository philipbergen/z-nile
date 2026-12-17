--!strict
-- c0585 (R0278 final review F2): every refusal of the PreToolUse hook that quotes the wrapper's time cap quotes the
-- runner's own, so a cap changed in one place and not the other fails here.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local WORK = `{trim(process.exec("pwd", { "-P" }).stdout)}/.cache/boundcmd-cap`

-- the largest --time the runner takes, as its own refusal names it
local function runnerCap(): string
	if not fs.isDir(WORK) then
		fs.writeDir(WORK)
	end
	local r = process.exec(`{TOP}/zn`, { "run", "--time", "0", "--", "true" }, { cwd = WORK })
	t.expect(r.code).toBe(2)
	local cap = string.match(r.stderr, "%-%-time must be 1%.%.(%d+) seconds")
	t.assert(cap ~= nil, r.stderr)
	return cap :: string
end

local CASES: { { name: string, command: string, background: boolean } } = {
	{ name = "a while loop", command = "while true; do sleep 20; done", background = false },
	{ name = "a follower", command = "tail -f x.log", background = false },
	{ name = "a for ((;;)) loop", command = "for ((;;)); do :; done", background = false },
	{ name = "an unbounded background call", command = "npm start", background = true },
	{ name = "a job started with &", command = "sleep 1 &", background = false },
}

return t.spec("the hook's refusals quote the runner's time cap", function(it)
	for _, case in CASES do
		it(case.name, function()
			local payload = serde.encode("json", {
				tool_name = "Bash",
				cwd = TOP,
				tool_input = { command = case.command, run_in_background = case.background },
			})
			-- the hook's judge, Go `zn guard-bash` (c0524), fed the tool call as the hook feeds it
			local r = process.exec(`{TOP}/zn`, { "guard-bash" }, {
				cwd = TOP,
				env = { ZN_CHECKOUT = TOP },
				stdio = { stdin = payload },
			})
			t.expect(r.code).toBe(2)
			t.assert(string.find(r.stderr, `(up to {runnerCap()}`, 1, true) ~= nil, r.stderr)
		end)
	end
end)
