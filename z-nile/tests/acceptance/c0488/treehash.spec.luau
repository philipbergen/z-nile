--!strict
-- c0488: behavioral acceptance checks for treehash blast-radius invariance and scoping through `./zn done`.
-- Requires only @tests/lib/* and @lune/* (c0460); pure unit tests live in z-nile/tests/tooling/treehash.spec.luau.
-- Fixture: .cache/c0488-treehash-github.com (its own origin and clones).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local loops = require("@tests/lib/loops")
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

local function issueDoc(id: string, title: string, raft: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {title}\nslug: {id}\nraft: {raft}\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-11-30\nstatus: {PREPARED}\n---\n\n# {id}\n\n{CAPTURED}`
end

local function raftDoc(id: string, slug: string, issues: string, order: string): string
	return `---\nid: {id}\ntype: chore\ntitle: {slug}\nslug: {slug}\nsingle: false\nissues: [{issues}]\ndesign: ready\ncreated: 2026-11-30\nstatus: {PREPARED}\n---\n\n# {id}\n\n## Order & dependencies\n{order}\n`
end

-- Stub gate: records args and on GATE_MOVES > 0 pushes one commit from GATE_OTHER according to GATE_KIND.
local STUB_GATE = table.concat({
	"#!/usr/bin/env bash",
	'echo "gate: $*" >> "$GATE_LOG"',
	'bash scripts/tracker.sh record --phase test --wall 1 --subject "stub gate"',
	'left=0; [[ -s "$GATE_MOVES" ]] && left="$(cat "$GATE_MOVES")"',
	"if (( left > 0 )); then",
	'  echo $((left - 1)) > "$GATE_MOVES"',
	'  git -C "$GATE_OTHER" pull -q origin main',
	'  case "${GATE_KIND:-tracker}" in',
	"    tracker)",
	'      mkdir -p "$GATE_OTHER/.trackers/z-nile/issues/c9101" "$GATE_OTHER/.trackers/pickman/rafts/R9101"',
	'      printf "%s\\n" "---" "id: c9101" "type: chore" "title: note" "slug: note" "raft:" "depends_on: []" "emergent: false" "design: draft" "created: 2026-11-30" "status: open" "---" "" "# c9101 $RANDOM" > "$GATE_OTHER/.trackers/z-nile/issues/c9101/c9101.md"',
	'      printf "%s\\n" "---" "id: R9101" "type: chore" "title: note" "slug: note" "single: false" "issues: []" "design: draft" "created: 2026-11-30" "status: open" "---" "" "# R9101 $RANDOM" > "$GATE_OTHER/.trackers/pickman/rafts/R9101/R9101.md"',
	'      echo "t = $RANDOM" > "$GATE_OTHER/.trackers/pickman/tributaries.toml"',
	'      echo "consent $RANDOM" > "$GATE_OTHER/.trackers/z-nile/model-consent.md"',
	'      echo "950" > "$GATE_OTHER/.trackers/next"',
	'      echo "pass-$RANDOM" > "$GATE_OTHER/.trackers/watch-passed"',
	"      ;;",
	"    arch)",
	'      echo "arch v2 $RANDOM" >> "$GATE_OTHER/pickman/architecture.md"',
	"      ;;",
	"    gamedesign)",
	'      echo "gd v2 $RANDOM" >> "$GATE_OTHER/pickman/game-design.md"',
	"      ;;",
	"    compaction)",
	'      echo "comp v2 $RANDOM" >> "$GATE_OTHER/.trackers/compaction.txt"',
	"      ;;",
	"    symlink)",
	'      rm -f "$GATE_OTHER/.trackers/pickman/tributaries.toml"',
	'      ln -s "../architecture.md" "$GATE_OTHER/.trackers/pickman/tributaries.toml"',
	"      ;;",
	"    pickman-meta)",
	'      mkdir -p "$GATE_OTHER/pickman/tests/meta"',
	'      echo "-- meta $RANDOM" >> "$GATE_OTHER/pickman/tests/meta/architecture.spec.luau"',
	"      ;;",
	"    pickman-src)",
	'      mkdir -p "$GATE_OTHER/pickman/src"',
	'      echo "-- pick $RANDOM" > "$GATE_OTHER/pickman/src/other-$RANDOM.luau"',
	"      ;;",
	"    agents-md)",
	'      echo "agents $RANDOM" >> "$GATE_OTHER/AGENTS.md"',
	"      ;;",
	"    snake-src)",
	'      mkdir -p "$GATE_OTHER/snake/src"',
	'      echo "-- snake $RANDOM" > "$GATE_OTHER/snake/src/other-$RANDOM.luau"',
	"      ;;",
	"    pong-src)",
	'      mkdir -p "$GATE_OTHER/pong/src"',
	'      echo "-- pong $RANDOM" > "$GATE_OTHER/pong/src/new-$RANDOM.luau"',
	"      ;;",
	"  esac",
	'  git -C "$GATE_OTHER" add -A',
	'  git -C "$GATE_OTHER" commit -q -m "elsewhere: ${GATE_KIND:-tracker}"',
	'  git -C "$GATE_OTHER" push -q origin HEAD:main',
	"fi",
	'exit "${GATE_EXIT:-0}"',
	"",
}, "\n")

local f: trackerfix.Fixture
local env: { [string]: string } = {}
local gateLog, moves = "", ""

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

local function gateLogText(): string
	return if fs.isFile(gateLog) then fs.readFile(gateLog) else ""
end

local function gateRuns(): number
	local _, n = string.gsub(gateLogText(), "gate: %-%-affected", "")
	return n
end

local function runDone(dir: string, raft: string, n: number, kind: string): fixture.Result
	fs.writeFile(gateLog, "")
	fs.writeFile(moves, tostring(n))
	local e = table.clone(env)
	e.PICKMAN_DONE_GATE = "1"
	e.GATE_LOG = gateLog
	e.GATE_MOVES = moves
	e.GATE_KIND = kind
	e.GATE_OTHER = f.other
	e.GATE_EXIT = "0"
	return trackerfix.tr(f, dir, { "done", raft }, e)
end

local function built(rootDir: string, raft: string, id: string, files: { [string]: string }): string
	local wt = trackerfix.trOk(f, f.main, { "worktree", raft })
	zn(wt, { "start", raft })
	for path, text in files do
		write(wt, path, text)
	end
	write(wt, `{rootDir}/rafts/active/{raft}/final-review-001.md`, "# Final Review 001\n\nVerdict: approve\n")
	git(wt, { "add", "-A" })
	git(wt, { "commit", "-qm", `{id} work` })
	zn(wt, { "finish", id })
	seal.trace(wt, raft)
	return wt
end

return t.spec("c0488 treehash behavioral blast-radius scoping", function(it)
	it("sets up multi-project fixture for treehash acceptance checks", function()
		local registry = table.concat({
			'retired = ["tracker"]',
			"",
			"[[project]]",
			'name = "pickman"',
			'root = ".trackers/pickman"',
			"",
			"[[project]]",
			'name = "z-nile"',
			'root = ".trackers/z-nile"',
			"",
			"[[project]]",
			'name = "arcade"',
			'root = ".trackers/arcade"',
			"",
			"[[project]]",
			'name = "snake"',
			'root = ".trackers/snake"',
			"",
		}, "\n")
		local seed: { [string]: string } = {
			[".gitignore"] = fs.readFile(`{TOP}/.gitignore`),
			["AGENTS.md"] = "agents v1\n",
			["z-nile/projects.toml"] = registry,
			[".trackers/compaction.txt"] = "map v1\n",
			[".trackers/watch-passed"] = "pass-0\n",
			["pickman/architecture.md"] = fs.readFile(`{TOP}/pickman/architecture.md`),
			["pickman/game-design.md"] = "gd v1\n",
			[".trackers/pickman/tributaries.toml"] = "t = 1\n",
			["pickman/tests/meta/architecture.spec.luau"] = "-- meta v1\n",
			["arcade/architecture.md"] = fs.readFile(`{TOP}/arcade/architecture.md`),
			[".trackers/arcade/issues/done/.gitkeep"] = "",
			[".trackers/arcade/rafts/done/.gitkeep"] = "",
			["snake/architecture.md"] = fs.readFile(`{TOP}/snake/architecture.md`),
			[".trackers/snake/issues/done/.gitkeep"] = "",
			[".trackers/snake/rafts/done/.gitkeep"] = "",
			["z-nile/check.sh"] = STUB_GATE,
		}
		-- AC1 rafts (pickman): R0010 tracker skip, R0011 arch, R0012 gamedesign, R0013 compaction, R0014 symlink
		-- AC2 rafts: R0020 snake skips pickman-src, R0021 snake re-gates pickman-meta,
		--            R0022 pickman touching AGENTS.md re-gates on agents-md,
		--            R0023 z-nile re-gates on snake-src,
		--            R0024 arcade discovers newly added pong project in projects.toml
		local items = {
			{ root = ".trackers/pickman", raft = "R0010", id = "c0010" },
			{ root = ".trackers/pickman", raft = "R0011", id = "c0011" },
			{ root = ".trackers/pickman", raft = "R0012", id = "c0012" },
			{ root = ".trackers/pickman", raft = "R0013", id = "c0013" },
			{ root = ".trackers/pickman", raft = "R0014", id = "c0014" },
			{ root = ".trackers/snake", raft = "R0020", id = "c0020" },
			{ root = ".trackers/snake", raft = "R0021", id = "c0021" },
			{ root = ".trackers/pickman", raft = "R0022", id = "c0022" },
			{ root = ".trackers/z-nile", raft = "R0023", id = "c0023" },
			{ root = ".trackers/arcade", raft = "R0024", id = "c0024" },
		}
		for _, s in items do
			seed[`{s.root}/rafts/{s.raft}/{s.raft}.md`] = raftDoc(s.raft, s.id, s.id, s.id)
			seed[`{s.root}/issues/{s.id}/{s.id}.md`] = issueDoc(s.id, `title {s.id}`, s.raft)
			seed[`{s.root}/rafts/{s.raft}/check.sh`] = CHECK
			seed[`{s.root}/issues/{s.id}/check.sh`] = CHECK
			seed[`{s.root}/issues/{s.id}/acceptance/.gitkeep`] = ""
		end

		f = trackerfix.new("c0488-treehash-github.com", seed)
		local bin = `{f.base}/bin`
		gateLog, moves = `{f.base}/gate.log`, `{f.base}/moves`
		fs.writeDir(bin)
		fs.writeFile(
			`{bin}/gh`,
			'#!/bin/sh\ncase "$1 $2" in\n  "pr list") case "$*" in *number*) echo 1 ;; esac; exit 0 ;;\n'
				.. '  "pr create") echo https://github.com/x/y/pull/1; exit 0 ;;\n  "pr view") echo layerbase; exit 0 ;;\nesac\nexit 0\n'
		)
		process.exec("chmod", { "+x", `{bin}/gh` })
		env = { PATH = `{bin}:{process.env.PATH or ""}` }
		for _, s in items do
			trackerfix.trOk(f, f.main, { "ready", s.raft })
		end
	end)

	it("AC1: tracker metadata skips re-gating while docs, compaction, and symlinks re-gate", function()
		-- Tracker metadata (issues, rafts, tributaries.toml, model-consent.md, .trackers/next, watch-passed) -> 1 gate
		local wt0 = built(".trackers/pickman", "R0010", "c0010", { ["pickman/src/a10.luau"] = "a10\n" })
		local out0 = must(runDone(wt0, "R0010", 1, "tracker"), "done R0010")
		t.expect(has(out0, "skipping the gate (attempt 2 of 9)")).toBe(true)
		t.expect(gateRuns()).toBe(1)

		-- architecture.md -> must re-gate (2 gates; the second is exactly --affected, with or without --base forkBase)
		local wt1 = built(".trackers/pickman", "R0011", "c0011", { ["pickman/src/a11.luau"] = "a11\n" })
		local fb1 = git(wt1, { "merge-base", "origin/main", "HEAD" })
		local out1 = must(runDone(wt1, "R0011", 1, "arch"), "done R0011")
		t.expect(has(out1, "running the gate again (attempt 2 of 9)")).toBe(true)
		t.expect(gateRuns()).toBe(2)
		-- The second gate run is exactly --affected (d0535) or exactly --affected --base forkBase.
		local secondGate = string.split(gateLogText(), "\n")[2]
		t.expect(secondGate == "gate: --affected" or secondGate == `gate: --affected --base {fb1}`).toBe(true)

		-- game-design.md -> must re-gate
		local wt2 = built(".trackers/pickman", "R0012", "c0012", { ["pickman/src/a12.luau"] = "a12\n" })
		must(runDone(wt2, "R0012", 1, "gamedesign"), "done R0012")
		t.expect(gateRuns()).toBe(2)

		-- .trackers/compaction.txt -> must re-gate
		local wt3 = built(".trackers/pickman", "R0013", "c0013", { ["pickman/src/a13.luau"] = "a13\n" })
		must(runDone(wt3, "R0013", 1, "compaction"), "done R0013")
		t.expect(gateRuns()).toBe(2)

		-- 120000 symlink replacing tributaries.toml -> must re-gate (fail-closed)
		local wt4 = built(".trackers/pickman", "R0014", "c0014", { ["pickman/src/a14.luau"] = "a14\n" })
		must(runDone(wt4, "R0014", 1, "symlink"), "done R0014")
		t.expect(gateRuns()).toBe(2)
		-- Restore tributaries.toml as a regular file for later cases
		trackerfix.elsewhere(f, { [".trackers/pickman/tributaries.toml"] = "t = 2\n" }, "restore tributaries")
	end)

	it("AC2: project blast-radius scoping (game, arcade, z-nile, unowned root file, new project)", function()
		-- snake skips on pickman/src move
		local wt0 = built(".trackers/snake", "R0020", "c0020", { ["snake/src/s20.luau"] = "s20\n" })
		local out0 = must(runDone(wt0, "R0020", 1, "pickman-src"), "done R0020")
		t.expect(has(out0, "skipping the gate (attempt 2 of 9)")).toBe(true)
		t.expect(gateRuns()).toBe(1)

		-- snake MUST re-gate on pickman/tests/meta/architecture.spec.luau move
		local wt1 = built(".trackers/snake", "R0021", "c0021", { ["snake/src/s21.luau"] = "s21\n" })
		must(runDone(wt1, "R0021", 1, "pickman-meta"), "done R0021")
		t.expect(gateRuns()).toBe(2)

		-- pickman raft that also edits unowned root file AGENTS.md MUST re-gate when origin/main edits AGENTS.md
		local wt2 = built(".trackers/pickman", "R0022", "c0022", {
			["pickman/src/p22.luau"] = "p22\n",
			["AGENTS.md"] = "agents v1\n# line from R0022\n",
		})
		-- Move AGENTS.md cleanly? Wait: concurrent edit to AGENTS.md at end could conflict; edit a different root file .models.toml or top of AGENTS.md?
		-- Test unowned root file by having R0022 edit a new root file `ROOTNOTE.md` while origin/main edits `AGENTS.md`:
		-- both are unowned root files so R0022's blast radius is wholeRepo (includes AGENTS.md) with zero merge conflict!
		git(wt2, { "reset", "--hard", "HEAD~2" })
		git(wt2, { "checkout", "HEAD", "--", "AGENTS.md" })
		write(wt2, "ROOTNOTE.md", "root note\n")
		write(wt2, "pickman/src/p22.luau", "p22\n")
		write(
			wt2,
			".trackers/pickman/rafts/active/R0022/final-review-001.md",
			"# Final Review 001\n\nVerdict: approve\n"
		)
		git(wt2, { "add", "-A" })
		git(wt2, { "commit", "-qm", "c0022 root work" })
		zn(wt2, { "finish", "c0022" })
		seal.trace(wt2, "R0022")
		must(runDone(wt2, "R0022", 1, "agents-md"), "done R0022")
		t.expect(gateRuns()).toBe(2)

		-- z-nile raft uses wholeRepo -> re-gates on snake/src move
		local wt3 = built(".trackers/z-nile", "R0023", "c0023", { ["z-nile/README.md"] = "readme update\n" })
		must(runDone(wt3, "R0023", 1, "snake-src"), "done R0023")
		t.expect(gateRuns()).toBe(2)

		-- arcade raft built BEFORE pong is added to z-nile/projects.toml on origin/main MUST discover pong at mergedOnto
		-- and re-gate when pong/src/ changes during Attempt 1's gate!
		local wt4 = built(".trackers/arcade", "R0024", "c0024", { ["arcade/src/shared/A24.luau"] = "a24\n" })
		local updatedReg = fs.readFile(`{f.other}/z-nile/projects.toml`)
			.. '\n[[project]]\nname = "pong"\nroot = "pong/.tracker"\n'
		trackerfix.elsewhere(f, {
			["z-nile/projects.toml"] = updatedReg,
			["pong/.tracker/architecture.md"] = "pong arch\n",
			["pong/src/init.luau"] = "return 1\n",
		}, "register pong project on main")
		must(runDone(wt4, "R0024", 1, "pong-src"), "done R0024")
		t.expect(gateRuns()).toBe(2)
	end)

	it("AC2: zero while/repeat loops in treehash.luau (Rule 9)", function()
		local text = fs.readFile(`{TOP}/z-nile/engine/treehash.luau`)
		local stripped = string.gsub(text, "%-%-[^\n]*", "")
		t.expect(string.find(stripped, "%f[%w_]while%f[^%w_]") == nil).toBe(true)
		t.expect(string.find(stripped, "%f[%w_]repeat%f[^%w_]") == nil).toBe(true)
		t.expect(table.concat(loops.problems("z-nile/engine/treehash.luau", text, nil, {}), "\n")).toBe("")
	end)
end)
