--!strict
-- E1: Prove the approval monitor command passes boundcmd (Claude background Bash, agy background run_command,
-- and Claude Monitor), while an unwrapped while-loop is refused.
local boundcmd = require("@znile/engine/boundcmd")

local POLL_BODY =
	'[ "$#" -gt 0 ] || exit 2; while true; do git fetch -q origin 2>/dev/null || true; om=$(git rev-parse -q --verify origin/main 2>/dev/null) && [ "$(git branch --show-current)" = main ] && [ "$(git rev-parse HEAD)" != "$om" ] && ./zn sync >/dev/null 2>&1; ok=1; for id in "$@"; do ./zn approve "$id" --check >/dev/null 2>&1 || ok=0; done; [ "$ok" = 1 ] && exit 0; sleep 20; done'

local WRAPPED_CMD = `./zn run --time 1800 -- bash -c '{POLL_BODY}' _ c0560 c0561`
local MONITOR_CMD =
	"while true; do git fetch -q origin 2>/dev/null || true; ./zn approve c0560 --check >/dev/null 2>&1 && exit 0; sleep 20; done"
local BARE_LOOP = "while true; do git fetch -q origin; ./zn approve c0560 --check && exit 0; sleep 20; done"

local claudeBg = boundcmd.check(WRAPPED_CMD, { background = true, monitor = false })
assert(claudeBg.ok, `Claude background refused: {claudeBg.say}`)

local agyCall = boundcmd.parseHookCall({
	hookEventName = "PreToolUse",
	toolCall = {
		args = {
			CommandLine = WRAPPED_CMD,
			WaitMsBeforeAsync = 500,
		},
	},
})
assert(agyCall.harness == "agy" and agyCall.background == true, "agy parseHookCall did not mark background")
local agyBg =
	boundcmd.check(agyCall.command :: string, { background = agyCall.background, monitor = agyCall.monitor })
assert(agyBg.ok, `Agy background refused: {agyBg.say}`)

local claudeMon = boundcmd.check(MONITOR_CMD, { background = false, monitor = true })
assert(claudeMon.ok, `Claude Monitor refused: {claudeMon.say}`)

local bareFg = boundcmd.check(BARE_LOOP, { background = false, monitor = false })
assert(not bareFg.ok and bareFg.rule == "loop", `bare loop was not refused as loop: {tostring(bareFg.rule)}`)

local bareBg = boundcmd.check(BARE_LOOP, { background = true, monitor = false })
assert(
	not bareBg.ok and bareBg.rule == "loop",
	`bare bg loop was not refused as loop: {tostring(bareBg.rule)}`
)

local directApprove = boundcmd.check("./zn run --time 1800 -- ./zn approve c0560", { background = true })
assert(
	not directApprove.ok and directApprove.rule == "approve",
	`wrapped direct approve was not refused: {tostring(directApprove.rule)}`
)

print(
	"E1 PASS: Claude bg, agy bg, and Claude Monitor all accepted; bare loops and non-check approve refused."
)
