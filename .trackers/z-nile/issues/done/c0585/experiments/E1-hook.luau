--!strict
-- c0585 E1: does the real PreToolUse hook (z-nile/guard-bash) accept the proposed approval-monitor arm (a deadline
-- argument computed by `$(( $(date +%s) + 129600 ))`, `--time 7200`, Bash `timeout` 7200000) for Claude Code
-- background Bash, Antigravity background run_command and Claude Code Monitor, and the re-arm with a literal deadline?
-- Run: ./zn run --time 60 -- lune run .trackers/z-nile/issues/c0585/experiments/E1-hook.luau
local process = require("@lune/process")
local serde = require("@lune/serde")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local BODY =
	[[case "$1" in ""|*[!0-9]*) exit 2;; esac; u=$1; shift; [ "$#" -gt 0 ] || exit 2; echo "approval monitor: until $u"; while [ "$(date +%s)" -lt "$u" ]; do git fetch -q origin 2>/dev/null || true; om=$(git rev-parse -q --verify origin/main 2>/dev/null) && [ "$(git branch --show-current)" = main ] && [ "$(git rev-parse HEAD)" != "$om" ] && ./zn sync >/dev/null 2>&1; ok=1; for id in "$@"; do ./zn approve "$id" --check >/dev/null 2>&1 || ok=0; done; [ "$ok" = 1 ] && exit 0; sleep 20; done; exit 3]]
local FIRST = `./zn run --time 7200 -- bash -c '{BODY}' _ "$(( $(date +%s) + 129600 ))" c0560 c0561`
local REARM = `./zn run --time 7200 -- bash -c '{BODY}' _ 1765500000 c0560 c0561`
local MON = (string.gsub(string.gsub(BODY, '"%$@"', "c0560"), '%[ "%$#" %-gt 0 %] || exit 2; ', ""))

local function hook(payload: { [string]: any }): process.ExecResult
	return process.exec("lune", { "run", `{TOP}/z-nile/guard-bash` }, {
		cwd = TOP,
		env = { ZN_CHECKOUT = TOP },
		stdio = { stdin = serde.encode("json", payload) },
	})
end

local function report(name: string, r: process.ExecResult)
	print(`{name}: code={r.code} denied={string.find(r.stdout, '"deny"', 1, true) ~= nil} stderr={r.stderr}`)
end

for _, pair in { { "first", FIRST }, { "rearm", REARM } } do
	report(
		`{pair[1]} claude-bg`,
		hook({
			tool_name = "Bash",
			cwd = TOP,
			tool_input = { command = pair[2], run_in_background = true, timeout = 7200000 },
		})
	)
	report(
		`{pair[1]} agy-bg`,
		hook({
			hookEventName = "PreToolUse",
			cwd = TOP,
			toolCall = { args = { CommandLine = pair[2], WaitMsBeforeAsync = 500 } },
		})
	)
end
report("monitor", hook({ tool_name = "Monitor", cwd = TOP, tool_input = { command = MON } }))
report(
	"bare-loop",
	hook({
		tool_name = "Bash",
		cwd = TOP,
		tool_input = { command = "while true; do sleep 20; done", run_in_background = true },
	})
)
