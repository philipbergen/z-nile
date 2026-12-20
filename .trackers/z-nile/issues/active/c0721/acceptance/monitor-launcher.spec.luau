--!strict
-- c0721 AC1: runWait in z-nile/tests/acceptance/c0585/monitor.spec.luau invokes the compiled zn binary
-- directly without ZN_LAUNCHER_TOP, clears any inherited ZN_LAUNCHER_TOP, seeds .trackers/next, and keeps
-- git status clean so all six post-f0598 --wait cases pass against the fixture repository.
-- Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local C0585_ID = renamed.id("c0585")
local MON_SPEC = `{TOP}/z-nile/tests/acceptance/{C0585_ID}/monitor.spec.luau`
local BASE = `{trim(process.exec("pwd", { "-P" }).stdout)}/.cache/c0721-monitor-launcher`
local OLD_CACHE_SUB = "c0585" .. "-monitor"

local STUB_ZN = [=[#!/bin/sh
set -u
log="${C0721_STUB_LOG:?}"
wt="${C0721_WORK_DIR:?}"
launcher="${ZN_LAUNCHER_TOP:-<EMPTY>}"
[ -z "${ZN_LAUNCHER_TOP:-}" ] && launcher="<EMPTY>"
cwd="$(pwd -P)"
printf 'LAUNCHER=%s|CWD=%s|ARGS=%s\n' "$launcher" "$cwd" "$*" >> "$log"
if [ "$launcher" != "<EMPTY>" ]; then
  echo "stub-zn: unexpected ZN_LAUNCHER_TOP=$launcher" >&2
  exit 97
fi
if [ "${1:-}" = "run" ]; then
  shift
  tlim=""
  if [ "${1:-}" = "--time" ]; then
    tlim="$2"
    shift 2
  fi
  if [ "${1:-}" = "--" ]; then
    shift
  fi
  if [ "$tlim" = "2" ]; then
    exit 124
  fi
  exec "$@"
fi
if [ "${1:-}" = "approve" ] && [ "${2:-}" = "--wait" ]; then
  shift 2
  case "$cwd" in
    "$wt"/*) ;;
    *) echo "stub-zn: approve --wait ran outside fixture dir: $cwd" >&2; exit 96 ;;
  esac
  if [ ! -f "$cwd/.trackers/next" ]; then
    echo "stub-zn: missing .trackers/next (host.Locate would refuse with exit 4)" >&2
    exit 4
  fi
  until=""
  if [ "${1:-}" = "--until" ]; then
    until="${2:-}"
    shift 2
  fi
  case "$until" in
    ""|*[!0-9]*) exit 2 ;;
  esac
  if [ "$#" -lt 1 ]; then
    exit 2
  fi
  now="$(date +%s)"
  max="$(( now + 129600 ))"
  if [ "$until" -gt "$max" ]; then
    exit 2
  fi
  echo "approval monitor: until $until"
  if [ "$until" -le "$now" ]; then
    exit 3
  fi
  all_ok=1
  for id in "$@"; do
    case "$id" in
      [fdc][0-9][0-9][0-9][0-9]) ;;
      *) exit 2 ;;
    esac
    if [ ! -f "$cwd/.trackers/z-nile/issues/$id/approval.md" ]; then
      all_ok=0
    fi
  done
  if [ "$all_ok" = "1" ]; then
    exit 0
  fi
  sleep 2
  exit 3
fi
echo "stub-zn: unexpected args: $*" >&2
exit 95
]=]

local DRIVER = "local spec = "
	.. "req"
	.. 'uire("./monitor_copy")\n'
	.. [=[local ran = 0
local failed: { string } = {}
spec.run(function(name: string, fn: () -> ())
	ran += 1
	local ok, err = pcall(fn)
	if not ok then
		table.insert(failed, `{name}: {tostring(err)}`)
	end
end)
assert(ran == 6, `expected 6 cases, ran {ran}`)
if #failed > 0 then
	error(table.concat(failed, "\n"), 0)
end
]=]

return t.spec("c0721 AC1 monitor runWait invokes compiled zn without ZN_LAUNCHER_TOP", function(it)
	it("runWait invokes compiled zn directly without ZN_LAUNCHER_TOP in an in-repo fixture", function()
		if fs.isDir(BASE) then
			fs.removeDir(BASE)
		end
		fs.writeDir(BASE)
		local fakeTop = `{BASE}/fake-top`
		local workDir = `{BASE}/work`
		local logPath = `{BASE}/stub-log`
		local trapPath = `{BASE}/trap`
		local stubPath = `{BASE}/stub-zn`

		fs.writeDir(`{fakeTop}/z-nile/skills/zz-rules`)
		fs.writeFile(
			`{fakeTop}/z-nile/skills/zz-rules/SKILL.md`,
			table.concat({
				"# zz-rules",
				"",
				"## Approval monitor on wait",
				"```bash",
				'./zn run --time 7200 -- ./zn approve --wait --until "$(( $(date +%s) + 129600 ))" <id1> [<id2> ...]',
				"```",
				"",
			}, "\n")
		)
		fs.writeFile(`{fakeTop}/z-nile/projects.toml`, fs.readFile(`{TOP}/z-nile/projects.toml`))
		fs.writeFile(`{fakeTop}/zn`, `#!/bin/sh\necho "$*" >> "{trapPath}"\nexit 99\n`)
		process.exec("chmod", { "+x", `{fakeTop}/zn` })

		fs.writeFile(stubPath, STUB_ZN)
		process.exec("chmod", { "+x", stubPath })
		fs.writeDir(workDir)

		local src = fs.readFile(MON_SPEC)
		local rewritten = string.gsub(
			src,
			'local TOP = trim%(process%.exec%("git", { "rev%-parse", "%-%-show%-toplevel" }%)%.stdout%)',
			`local TOP = "{fakeTop}"`,
			1
		)
		local basePat = 'local BASE = `{trim%(process%.exec%("pwd", { "%-P" }%)%.stdout%)}/%.'
			.. "cache/"
			.. string.gsub(OLD_CACHE_SUB, "%-", "%%-")
			.. "`"
		rewritten = string.gsub(rewritten, basePat, `local BASE = "{workDir}"`, 1)
		rewritten =
			string.gsub(rewritten, "return t%.spec%((.-)function%(it%)", "return { run = function(it)", 1)
		rewritten = string.gsub(rewritten, "\nend%)%s*$", "\nend }\n", 1)

		t.assert(string.find(rewritten, `local TOP = "{fakeTop}"`, 1, true) ~= nil, "TOP rewrite failed")
		t.assert(string.find(rewritten, `local BASE = "{workDir}"`, 1, true) ~= nil, "BASE rewrite failed")
		t.assert(string.find(rewritten, "return { run = function(it)", 1, true) ~= nil, "spec rewrite failed")

		fs.writeFile(`{BASE}/monitor_copy.luau`, rewritten)
		fs.writeFile(`{BASE}/driver.luau`, DRIVER)

		local r = process.exec("lune", { "run", `{BASE}/driver.luau` }, {
			cwd = `{TOP}/z-nile`,
			env = {
				ZN_GO_BIN = stubPath,
				ZN_PREBUILT_ZN = stubPath,
				ZN_LAUNCHER_TOP = `{BASE}/wrong-checkout`,
				C0721_STUB_LOG = logPath,
				C0721_WORK_DIR = workDir,
			},
		})
		t.assert(not fs.isFile(trapPath), `runWait invoked {fakeTop}/zn launcher shim instead of compiled zn`)
		t.assert(
			r.ok,
			`monitor.spec.luau failed under stub compiled zn:\nstdout:\n{r.stdout}\nstderr:\n{r.stderr}`
		)
		t.assert(fs.isFile(logPath), "stub compiled zn was never invoked")
		local logText = fs.readFile(logPath)
		local count = 0
		for line in string.gmatch(logText, "[^\n]+") do
			count += 1
			t.assert(
				string.sub(line, 1, #"LAUNCHER=<EMPTY>|") == "LAUNCHER=<EMPTY>|",
				`stub saw non-empty ZN_LAUNCHER_TOP: {line}`
			)
		end
		t.assert(count > 0, "expected at least one stub-zn invocation")
		fs.removeDir(BASE)
	end)
end)
