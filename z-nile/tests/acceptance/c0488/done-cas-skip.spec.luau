--!strict
-- c0488: done skips re-gating when origin/main advances without changing the raft's blast-radius tree hash,
-- runs check.sh --affected --base <forkBase> when blast-radius code changed (and plain --affected when only
-- non-blast-radius commits landed since forkBase), refuses conflicts before runCheck (preserving --on),
-- and workread.stacked detects main conflicts only on finished main stacks while trace --check stays fork-based.
-- Fixture: .cache/c0488-done-cas-skip-github.com (its own origin and clones).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local seal = require("@tests/lib/seal")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local PREPARED = "prepared-quiet-copper-falcon"
local CHECK = 'source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/scripts/lib/ac.sh"\n'
	.. 'check "AC1: ok" true\nfinish\n'
local CAPTURED =
	"## Problem\nThe marker is missing.\n\n## Solution\nStore the marker.\n\n## Acceptance criteria\n- AC1: the marker is stored\n"

local function issue(id: string, title: string, raft: string, deps: string?): string
	return `---\nid: {id}\ntype: chore\ntitle: {title}\nslug: {id}\nraft: {raft}\ndepends_on: [{deps or ""}]\nemergent: false\ndesign: ready\ncreated: 2026-11-30\nstatus: {PREPARED}\n---\n\n# {id}\n\n{CAPTURED}`
end

local function raftDoc(id: string, slug: string, issues: string, order: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {slug}\nslug: {slug}\nsingle: false\nissues: [{issues}]\ndesign: ready\ncreated: 2026-11-30\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{order}\n`
end

-- Stub gate: records args, records 1 spend row, and on GATE_MOVES > 0 pushes one commit from GATE_OTHER
-- according to GATE_KIND ("tracker", "unrelated", "code", "downstream", or "pin").
local STUB_GATE = table.concat({
	"#!/usr/bin/env bash",
	'echo "gate: $*" >> "$GATE_LOG"',
	'bash scripts/tracker.sh record --phase test --wall 1 --subject "stub gate"',
	'run=$(grep -c "^gate:" "$GATE_LOG" || echo 1)',
	'left=0; [[ -s "$GATE_MOVES" ]] && left="$(cat "$GATE_MOVES")"',
	"if (( left > 0 )); then",
	'  echo $((left - 1)) > "$GATE_MOVES"',
	'  git -C "$GATE_OTHER" pull -q origin main',
	'  case "${GATE_KIND:-tracker}" in',
	"    tracker)",
	'      mkdir -p "$GATE_OTHER/z-nile/.tracker/issues/c9001"',
	'      printf "%s\\n" "---" "id: c9001" "type: chore" "title: tracker note" "slug: tracker-note" "raft:" "depends_on: []" "emergent: false" "design: draft" "created: 2026-11-30" "status: open" "---" "" "# c9001 $left-$RANDOM" > "$GATE_OTHER/z-nile/.tracker/issues/c9001/c9001.md"',
	'      echo "$((900 + left))" > "$GATE_OTHER/z-nile/next"',
	'      echo "pass-$left" > "$GATE_OTHER/z-nile/watch-passed"',
	"      ;;",
	"    unrelated)",
	'      mkdir -p "$GATE_OTHER/snake/src"',
	'      echo "s-$left-$RANDOM" > "$GATE_OTHER/snake/src/unrelated-$left.luau"',
	"      ;;",
	"    code)",
	'      mkdir -p "$GATE_OTHER/pickman/src"',
	'      echo "p-$left-$RANDOM" > "$GATE_OTHER/pickman/src/blast-$left.luau"',
	"      ;;",
	"    downstream)",
	'      mkdir -p "$GATE_OTHER/pickman/src"',
	'      echo "d-$left-$RANDOM" > "$GATE_OTHER/pickman/src/arcade-dep-$left.luau"',
	"      ;;",
	"    pin)",
	'      echo "# pin $left-$RANDOM" >> "$GATE_OTHER/rokit.toml"',
	"      ;;",
	"  esac",
	'  git -C "$GATE_OTHER" add -A',
	'  git -C "$GATE_OTHER" commit -q -m "elsewhere: ${GATE_KIND:-tracker} move"',
	'  git -C "$GATE_OTHER" push -q origin HEAD:main',
	"fi",
	'if [[ -n "${GATE_FAIL_ON:-}" && "$run" == "$GATE_FAIL_ON" ]]; then exit 1; fi',
	'exit "${GATE_EXIT:-0}"',
	"",
}, "\n")

local f: trackerfix.Fixture
local env: { [string]: string } = {}
local ghLog, gateLog, moves, checkMarker, ghMoveOnce = "", "", "", "", ""

local function must(r: fixture.Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function git(dir: string, args: { string }): string
	return fixture.git(dir, args)
end

local function zn(dir: string, args: { string }): string
	return must(trackerfix.tr(f, dir, args, env), "./zn " .. table.concat(args, " "))
end

local function write(dir: string, path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(`{dir}/{parent}`)
	end
	fs.writeFile(`{dir}/{path}`, text)
end

local function has(s: string, part: string): boolean
	return string.find(s, part, 1, true) ~= nil
end

local function done(
	dir: string,
	raft: string,
	n: number,
	kind: string,
	code: number?,
	failOn: number?
): fixture.Result
	fs.writeFile(gateLog, "")
	fs.writeFile(moves, tostring(n))
	local e = table.clone(env)
	e.PICKMAN_DONE_GATE = "1"
	e.GATE_LOG = gateLog
	e.GATE_MOVES = moves
	e.GATE_KIND = kind
	e.GATE_OTHER = f.other
	e.GATE_EXIT = tostring(code or 0)
	e.GATE_FAIL_ON = if failOn then tostring(failOn) else ""
	e.CHECK_MARKER = checkMarker
	e.GH_MOVE_ONCE = ghMoveOnce
	return trackerfix.tr(f, dir, { "done", raft }, e)
end

local function gateLogText(): string
	return if fs.isFile(gateLog) then fs.readFile(gateLog) else ""
end

local function gateRuns(): number
	local _, n = string.gsub(gateLogText(), "gate: %-%-affected", "")
	return n
end

local function built(rootDir: string, raft: string, id: string, file: string, text: string): string
	local wt = trackerfix.trOk(f, f.main, { "worktree", raft })
	zn(wt, { "start", raft })
	write(wt, file, text)
	write(wt, `{rootDir}/rafts/active/{raft}/final-review-001.md`, "# Final Review 001\n\nVerdict: approve\n")
	git(wt, { "add", "-A" })
	git(wt, { "commit", "-qm", `{id} work` })
	zn(wt, { "finish", id })
	seal.trace(wt, raft)
	return wt
end

return t.spec("c0488 done blast-radius CAS skip and conflict checks", function(it)
	it("sets up pickman and arcade rafts behind a local github-shaped origin", function()
		local markerCheck = 'echo "ran" >> "$CHECK_MARKER"\n' .. CHECK
		local registry = table.concat({
			'retired = ["tracker"]',
			"",
			"[[project]]",
			'name = "pickman"',
			'root = "pickman/.tracker"',
			"",
			"[[project]]",
			'name = "z-nile"',
			'root = "z-nile/.tracker"',
			"",
			"[[project]]",
			'name = "arcade"',
			'root = "arcade/.tracker"',
			"",
			"[[project]]",
			'name = "snake"',
			'root = "snake/.tracker"',
			"",
		}, "\n")
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			["rokit.toml"] = "[tools]\n",
			["z-nile/projects.toml"] = registry,
			["pickman/.tracker/architecture.md"] = fs.readFile(`{TOP}/pickman/.tracker/architecture.md`),
			["arcade/.tracker/architecture.md"] = fs.readFile(`{TOP}/arcade/.tracker/architecture.md`),
			["arcade/.tracker/issues/done/.gitkeep"] = "",
			["arcade/.tracker/rafts/done/.gitkeep"] = "",
			["snake/.tracker/architecture.md"] = fs.readFile(`{TOP}/snake/.tracker/architecture.md`),
			["snake/.tracker/issues/done/.gitkeep"] = "",
			["snake/.tracker/rafts/done/.gitkeep"] = "",
			["z-nile/check.sh"] = STUB_GATE,
		}
		-- R0010 (pickman): 2 consecutive tracker-only moves -> lands on Attempt 3 with 1 gate run & 1 spend row
		-- R0020 (pickman): unrelated-project move before done (plain --affected) and mid-done (skip)
		-- R0030 (arcade): downstream pickman code move re-gates with --base forkBase and catches break
		-- R0031 (pickman): same-project code move re-gates with --base forkBase
		-- R0032 (pickman): shared-pin (rokit.toml) move re-gates with --base forkBase
		-- R0040 (pickman): push rejected while main stands still (stops attempt 1)
		-- R0050 (pickman): conflict refuses before runCheck(raft)
		-- R0060 (pickman, 2 layers): workread.stacked conflict check vs trace --check
		-- R0070 + R0071 (pickman, --on): preOntoPr ~= "main" and onMain == false guards
		local singles: { { root: string, raft: string, id: string, check: string, deps: string? } } = {
			{ root = "pickman/.tracker", raft = "R0010", id = "c0010", check = CHECK, deps = nil },
			{ root = "pickman/.tracker", raft = "R0020", id = "c0020", check = CHECK, deps = nil },
			{ root = "arcade/.tracker", raft = "R0030", id = "c0030", check = CHECK, deps = nil },
			{ root = "pickman/.tracker", raft = "R0031", id = "c0031", check = CHECK, deps = nil },
			{ root = "pickman/.tracker", raft = "R0032", id = "c0032", check = CHECK, deps = nil },
			{ root = "pickman/.tracker", raft = "R0040", id = "c0040", check = CHECK, deps = nil },
			{ root = "pickman/.tracker", raft = "R0050", id = "c0050", check = markerCheck, deps = nil },
			{ root = "pickman/.tracker", raft = "R0070", id = "c0070", check = CHECK, deps = nil },
			{ root = "pickman/.tracker", raft = "R0071", id = "c0071", check = CHECK, deps = "c0070" },
		}
		for _, s in singles do
			seed[`{s.root}/rafts/{s.raft}/{s.raft}.md`] = raftDoc(s.raft, s.id, s.id, s.id)
			seed[`{s.root}/issues/{s.id}/{s.id}.md`] = issue(s.id, `title {s.id}`, s.raft, s.deps)
			seed[`{s.root}/rafts/{s.raft}/check.sh`] = s.check
			seed[`{s.root}/issues/{s.id}/check.sh`] = CHECK
			seed[`{s.root}/issues/{s.id}/acceptance/.gitkeep`] = ""
		end
		seed["pickman/.tracker/rafts/R0060/R0060.md"] =
			raftDoc("R0060", "two", "c0060, c0061", "c0060\nc0061")
		seed["pickman/.tracker/issues/c0060/c0060.md"] = issue("c0060", "layer one", "R0060")
		seed["pickman/.tracker/issues/c0061/c0061.md"] = issue("c0061", "layer two", "R0060")
		seed["pickman/.tracker/rafts/R0060/check.sh"] = CHECK
		seed["pickman/.tracker/issues/c0060/check.sh"] = CHECK
		seed["pickman/.tracker/issues/c0061/check.sh"] = CHECK
		seed["pickman/.tracker/issues/c0060/acceptance/.gitkeep"] = ""
		seed["pickman/.tracker/issues/c0061/acceptance/.gitkeep"] = ""

		f = trackerfix.new("c0488-done-cas-skip-github.com", seed)
		local bin = `{f.base}/bin`
		ghLog, gateLog, moves, checkMarker, ghMoveOnce =
			`{f.base}/gh.log`,
			`{f.base}/gate.log`,
			`{f.base}/moves`,
			`{f.base}/check-marker`,
			`{f.base}/gh-move-once`
		fs.writeDir(bin)
		-- When GH_MOVE_ONCE holds a count > 0 and gh sees `pr edit ... --base main`, on the 2nd retarget (Attempt 2's
		-- skipped-gate push) it lands a second tracker-only commit on origin/main so Attempt 2 loses and Attempt 3 lands.
		fs.writeFile(
			`{bin}/gh`,
			table.concat({
				"#!/bin/sh",
				`echo "$*" >> "{ghLog}"`,
				'case "$1 $2" in',
				'  "pr list") case "$*" in *number*) echo 1 ;; esac; exit 0 ;;',
				'  "pr create") echo https://github.com/x/y/pull/1; exit 0 ;;',
				'  "pr view") echo layerbase; exit 0 ;;',
				'  "pr edit")',
				'    case "$*" in',
				'      *"--base main"*)',
				'        if [ -n "${GH_MOVE_ONCE:-}" ] && [ -s "$GH_MOVE_ONCE" ]; then',
				'          n=$(cat "$GH_MOVE_ONCE")',
				'          if [ "$n" = "2" ]; then',
				'            echo "1" > "$GH_MOVE_ONCE"',
				'          elif [ "$n" = "1" ]; then',
				'            rm -f "$GH_MOVE_ONCE"',
				'            git -C "$GATE_OTHER" pull -q origin main',
				'            echo "pass-gh-attempt2" > "$GATE_OTHER/z-nile/watch-passed"',
				'            git -C "$GATE_OTHER" add -A',
				'            git -C "$GATE_OTHER" commit -q -m "elsewhere: tracker move during attempt 2"',
				'            git -C "$GATE_OTHER" push -q origin HEAD:main',
				"          fi",
				"        fi",
				"        ;;",
				"    esac",
				"    exit 0 ;;",
				"esac",
				"exit 0",
				"",
			}, "\n")
		)
		process.exec("chmod", { "+x", `{bin}/gh` })
		env = { PATH = `{bin}:{process.env.PATH or ""}` }
		fs.writeFile(
			`{f.origin}/hooks/update`,
			'#!/bin/sh\nif [ "$1" = refs/heads/main ] && [ -f "'
				.. f.base
				.. '/reject-bind" ]; then\n  case "$(git log -1 --format=%s "$3")" in "R0040: bind"*) echo "bind rejected on purpose" >&2; exit 1 ;; esac\nfi\nexit 0\n'
		)
		process.exec("chmod", { "+x", `{f.origin}/hooks/update` })
		for _, raft in { "R0010", "R0020", "R0030", "R0031", "R0032", "R0040", "R0050", "R0060", "R0070" } do
			trackerfix.trOk(f, f.main, { "ready", raft })
		end
	end)

	it(
		"AC3: consecutive tracker-only main advances skip re-gating through attempt 3 and carry Attempt 1 spend row",
		function()
			local wt = built("pickman/.tracker", "R0010", "c0010", "pickman/src/one.luau", "one\n")
			local top = git(wt, { "rev-parse", "HEAD" })
			-- Trigger 1 tracker move during Attempt 1's gate AND a 2nd tracker move during Attempt 2's skipped-gate push
			fs.writeFile(ghMoveOnce, "2")
			local r = done(wt, "R0010", 1, "tracker", 0)
			local out = must(r, "done R0010")
			t.expect(has(out, "landed R0010")).toBe(true)
			t.expect(has(out, "skipping the gate (attempt 2 of 9)")).toBe(true)
			t.expect(has(out, "blast-radius tree hash unchanged; skipping gate on attempt 2")).toBe(true)
			t.expect(has(out, "skipping the gate (attempt 3 of 9)")).toBe(true)
			t.expect(has(out, "blast-radius tree hash unchanged; skipping gate on attempt 3")).toBe(true)
			t.expect(gateRuns()).toBe(1)
			git(f.main, { "fetch", "-q", "origin" })
			t.expect(git(f.main, { "log", "-1", "--format=%s", "origin/main" })).toBe("R0010: bind c0010")
			t.expect(git(f.main, { "log", "-1", "--format=%s", "origin/main^1" }))
				.toBe("elsewhere: tracker move during attempt 2")
			t.expect(git(f.main, { "rev-parse", "origin/main^2" })).toBe(top)
			-- Attempt 1's spend row is carried across Attempt 2 into Attempt 3's single binding commit
			local dir = "pickman/.tracker/issues/done/c0010/spend.d"
			local rows = ""
			for name in
				string.gmatch(git(f.main, { "ls-tree", "--name-only", "origin/main", dir .. "/" }), "[^\n]+")
			do
				rows ..= git(f.main, { "show", `origin/main:{name}` }) .. "\n"
			end
			local _, gates = string.gsub(rows, "stub gate", "")
			t.expect(gates).toBe(1)
		end
	)

	it(
		"AC3: unrelated-project main advance before and during done runs plain --affected and skips second gate",
		function()
			local wt = built("pickman/.tracker", "R0020", "c0020", "pickman/src/two.luau", "two\n")
			-- Advance origin/main with an unrelated snake commit BEFORE done starts (forkBase ~= mergedOnto,
			-- curSurface == forkSurface): pins doneNeedsBase's forkSurface/curSurface wiring at the call site!
			trackerfix.elsewhere(
				f,
				{ ["snake/src/before-done.luau"] = "before\n" },
				"elsewhere: snake before done"
			)
			local r = done(wt, "R0020", 1, "unrelated", 0)
			local out = must(r, "done R0020")
			t.expect(has(out, "landed R0020")).toBe(true)
			t.expect(has(out, "skipping the gate (attempt 2 of 9)")).toBe(true)
			t.expect(gateRuns()).toBe(1)
			-- Attempt 1 ran plain `--affected` WITHOUT `--base` despite forkBase ~= mergedOnto
			t.expect(has(gateLogText(), "gate: --affected\n")).toBe(true)
			t.expect(has(gateLogText(), "--base")).toBe(false)
		end
	)

	it(
		"AC4: blast-radius advances (same project, arcade downstream, shared pin) re-gate with --base forkBase and catch break",
		function()
			-- 1. Arcade downstream dependent (pickman/src) re-gates with --base <forkBase> and catches break
			local wt = built("arcade/.tracker", "R0030", "c0030", "arcade/src/shared/Three.luau", "three\n")
			local forkBase = git(wt, { "merge-base", "origin/main", "HEAD" })
			local bad = done(wt, "R0030", 1, "downstream", 0, 2)
			t.expect(bad.ok).toBe(false)
			t.expect(has(bad.stdout, "running the gate again (attempt 2 of 9)")).toBe(true)
			t.expect(has(bad.stderr, "the affected gate fails on the done tree (rolled back)")).toBe(true)
			t.expect(has(bad.stderr, "./zn restack R0030")).toBe(true)
			t.expect(gateRuns()).toBe(2)
			t.expect(has(gateLogText(), `--affected --base {forkBase}`)).toBe(true)
			local ok = done(wt, "R0030", 0, "downstream", 0)
			t.expect(has(must(ok, "done R0030"), "landed R0030")).toBe(true)
			t.expect(has(gateLogText(), `--affected --base {forkBase}`)).toBe(true)

			-- 2. Same-project code advance (pickman/src) re-gates with --base <forkBase>
			local wt1 = built("pickman/.tracker", "R0031", "c0031", "pickman/src/three1.luau", "three1\n")
			local fb1 = git(wt1, { "merge-base", "origin/main", "HEAD" })
			local out1 = must(done(wt1, "R0031", 1, "code", 0), "done R0031")
			t.expect(has(out1, "running the gate again (attempt 2 of 9)")).toBe(true)
			t.expect(gateRuns()).toBe(2)
			t.expect(has(gateLogText(), `--affected --base {fb1}`)).toBe(true)

			-- 3. Shared-pin advance (rokit.toml) re-gates with --base <forkBase>
			local wt2 = built("pickman/.tracker", "R0032", "c0032", "pickman/src/three2.luau", "three2\n")
			local fb2 = git(wt2, { "merge-base", "origin/main", "HEAD" })
			local out2 = must(done(wt2, "R0032", 1, "pin", 0), "done R0032")
			t.expect(has(out2, "running the gate again (attempt 2 of 9)")).toBe(true)
			t.expect(gateRuns()).toBe(2)
			t.expect(has(gateLogText(), `--affected --base {fb2}`)).toBe(true)
		end
	)

	it(
		"AC4: push rejected while main stands still stops on attempt 1 without skipping or retrying",
		function()
			local wt = built("pickman/.tracker", "R0040", "c0040", "pickman/src/four.luau", "four\n")
			fs.writeFile(`{f.base}/reject-bind`, "")
			fs.writeFile(ghLog, "")
			local r = done(wt, "R0040", 0, "tracker", 0)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "could not push the binding commit to main (rolled back)")).toBe(true)
			t.expect(has(r.stdout, "skipping")).toBe(false)
			t.expect(gateRuns()).toBe(1)
			local _, back = string.gsub(fs.readFile(ghLog), "pr edit 1 %-%-base layerbase", "")
			t.expect(back).toBe(1)
			fs.removeFile(`{f.base}/reject-bind`)
		end
	)

	it(
		"AC5: conflicting origin/main refuses before runCheck(raft) while --on keeps base-not-landed refusal",
		function()
			local wt = built("pickman/.tracker", "R0050", "c0050", "pickman/src/clash.luau", "layer\n")
			trackerfix.elsewhere(f, { ["pickman/src/clash.luau"] = "main\n" }, "elsewhere: clash")
			if fs.isFile(checkMarker) then
				fs.removeFile(checkMarker)
			end
			local r = done(wt, "R0050", 0, "tracker", 0)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "R0050/1/c0050 does not merge onto main: ./zn restack R0050")).toBe(true)
			t.expect(fs.isFile(checkMarker)).toBe(false)
			t.expect(gateRuns()).toBe(0)

			-- Raft readied --on an unlanded base raft R0070: even if R0071 conflicts with origin/main,
			-- done MUST refuse with "is built on R0070, which has not landed" (never "does not merge onto main"),
			-- and work next --one MUST wait on R0070 (never report restack).
			local wtBase =
				built("pickman/.tracker", "R0070", "c0070", "pickman/src/on-shared.luau", "from-base\n")
			t.expect(wtBase ~= "").toBe(true)
			trackerfix.trOk(f, f.main, { "ready", "R0071", "--on", "R0070" })
			local wtOn = built("pickman/.tracker", "R0071", "c0071", "pickman/src/on-top.luau", "from-top\n")
			trackerfix.elsewhere(
				f,
				{ ["pickman/src/on-top.luau"] = "from-main\n" },
				"elsewhere: conflict on-top"
			)
			local rOn = done(wtOn, "R0071", 0, "tracker", 0)
			t.expect(rOn.ok).toBe(false)
			t.expect(has(rOn.stderr, "R0071 is built on R0070, which has not landed")).toBe(true)
			t.expect(has(rOn.stderr, "does not merge onto main")).toBe(false)
			git(f.main, { "fetch", "-q", "origin" })
			local nextOn = zn(f.main, { "work", "next", "R0071", "--one" })
			t.expect(has(nextOn, "is built on R0070, which has not landed")).toBe(true)
			t.expect(has(nextOn, "restack")).toBe(false)
		end
	)

	it(
		"AC6: workread.stacked detects conflict only on finished main stacks while trace --check stays green",
		function()
			local wt = trackerfix.trOk(f, f.main, { "worktree", "R0060" })
			zn(wt, { "start", "R0060" })
			write(wt, "pickman/src/two-layer.luau", "layer1\n")
			git(wt, { "add", "-A" })
			git(wt, { "commit", "-qm", "c0060 work" })
			zn(wt, { "finish", "c0060" })
			trackerfix.elsewhere(
				f,
				{ ["pickman/src/two-layer.luau"] = "main\n" },
				"elsewhere: conflict R0060"
			)
			git(f.main, { "fetch", "-q", "origin" })
			local mid = zn(f.main, { "work", "next", "R0060" })
			t.expect(has(mid, "c0061")).toBe(true)
			t.expect(has(mid, "restack")).toBe(false)
			zn(wt, { "start", "R0060" })
			write(wt, "pickman/src/two-layer-b.luau", "layer2\n")
			write(
				wt,
				"pickman/.tracker/rafts/active/R0060/final-review-001.md",
				"# Final Review 001\n\nVerdict: approve\n"
			)
			git(wt, { "add", "-A" })
			git(wt, { "commit", "-qm", "c0061 work" })
			zn(wt, { "finish", "c0061" })
			seal.trace(wt, "R0060")
			local trc = trackerfix.tr(f, wt, { "trace", "R0060", "--check" }, env)
			if not trc.ok then
				error(`trace --check unexpectedly failed on conflicting main: {trc.stderr}{trc.stdout}`)
			end
			git(f.main, { "fetch", "-q", "origin" })
			local after = zn(f.main, { "work", "next", "R0060" })
			t.expect(has(after, "restack R0060")).toBe(true)
		end
	)

	it(
		"AC7: zz-execute skill documents skip and pre-check conflict while preserving prior Phase 5 text",
		function()
			local text = fs.readFile(`{TOP}/z-nile/skills/zz-execute/SKILL.md`)
			t.expect(
				has(
					text,
					"after a fix on a lower layer, or when `./zn trace` or `done` asks for it on a raft readied `--on` another raft once that raft has landed."
				)
			).toBe(true)
			t.expect(
				has(
					text,
					"When main advances without changing the raft's blast-radius tree hash, done skips re-running the gate on the retry; when it conflicts with main, done refuses before running check.sh."
				)
			).toBe(true)
		end
	)
end)
