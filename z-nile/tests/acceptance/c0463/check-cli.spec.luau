--!strict
-- c0463 AC4: ./zn check <id> statically rejects unfinished items and rafts whose check.sh (or a member's check.sh)
-- has a non-home-relative path or an unpinned branch-editable read BEFORE executing bash check.sh, accepts clean
-- checks (including write redirections and hash-pinned proofs), and still executes historical done/ checks.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
-- c0524: the deleted engine's main, split so ./zn go-status does not count this fixture datum as a spec naming engine Luau
local ENGINE_MAIN = "z-nile/engine/" .. "main.luau"
local trackerfix = require("@tests/lib/trackerfix")

local SHA1 = "bc4d8d944c9b1f6545b47d7b8168e81f276da64a"
local HEAD = table.concat({
	"#!/usr/bin/env bash",
	'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
	'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
	"",
}, "\n")

local function doc(id: string, kind: string, extra: string): string
	return `---\nid: {id}\ntype: {kind}\ntitle: {id}\nslug: {id}\n{extra}design: ready\ncreated: 2026-11-29\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n`
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local f: trackerfix.Fixture

return t.spec("c0463 ./zn check static path and sequestration lint", function(it)
	it("sets up a fixture with bad, clean, raft, and done check.sh files", function()
		local seed: { [string]: string } = {
			-- c0010: non-home-relative literal path; writes sentinel if bash ran
			[".trackers/z-nile/issues/c0010/c0010.md"] = doc("c0010", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0010/check.sh"] = HEAD
				.. 'printf ran > "$HERE/ran.txt"\n'
				.. 'check "AC1: bad literal" test -f '
				.. ENGINE_MAIN
				.. "\n"
				.. "finish\n",
			-- c0011: $ZN_ROOT prefixing home-relative zn find output
			[".trackers/z-nile/issues/c0011/c0011.md"] = doc("c0011", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0011/check.sh"] = HEAD
				.. 'printf ran > "$HERE/ran.txt"\n'
				.. 'DIR="$("$ZN_ROOT/zn" find c0011)"\n'
				.. 'check "AC1: bad prefix" test -d "$ZN_ROOT/$DIR"\n'
				.. "finish\n",
			-- c0012: unpinned branch-editable read in experiments/
			[".trackers/z-nile/issues/c0012/c0012.md"] = doc("c0012", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0012/experiments/helper.sh"] = "exit 0\n",
			[".trackers/z-nile/issues/c0012/check.sh"] = HEAD
				.. 'printf ran > "$HERE/ran.txt"\n'
				.. 'check "AC1: unpinned exp" bash "$HERE/experiments/helper.sh"\n'
				.. "finish\n",
			-- c0013: clean check with write redirection and hash-pinned proof check (guarded by acceptance dir)
			-- (c0524 override: the home-relative file it tests is go/go.mod, as engine/main.luau is deleted)
			[".trackers/z-nile/issues/c0013/c0013.md"] = doc("c0013", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0013/check.sh"] = HEAD
				.. 'printf ok > "$HERE/where.txt"\n'
				.. 'check "AC1: home path" test -f go/go.mod\n'
				.. 'check "AC2: pinned proof" bash -c \'[[ ! -d "$0/acceptance" ]] || { [[ $(git hash-object "$0/proofs/p.sh") == '
				.. SHA1
				.. ' ]] && bash "$0/proofs/p.sh"; }\' "$HERE"\n'
				.. "finish\n",
			-- R0010: raft whose own check.sh is clean, but member c0014 has unpinned experiments read
			[".trackers/z-nile/issues/c0014/c0014.md"] = doc("c0014", "chore", "raft: R0010\n"),
			[".trackers/z-nile/issues/c0014/check.sh"] = HEAD
				.. 'check "AC1: unpinned" bash "$HERE/experiments/m.sh"\n'
				.. "finish\n",
			[".trackers/z-nile/rafts/R0010/R0010.md"] = doc("R0010", "chore", "issues: [c0014]\n"),
			[".trackers/z-nile/rafts/R0010/check.sh"] = HEAD
				.. 'printf ran > "$HERE/ran.txt"\n'
				.. 'check "RC1: ok" true\n'
				.. "finish\n",
			-- c0015: historical done/ item with legacy $HERE/helper.sh (still runs)
			[".trackers/z-nile/issues/done/c0015/c0015.md"] = doc("c0015", "chore", "raft: \n"),
			[".trackers/z-nile/issues/done/c0015/helper.sh"] = "exit 0\n",
			[".trackers/z-nile/issues/done/c0015/check.sh"] = HEAD
				.. 'check "AC1: historical done" bash "$HERE/helper.sh"\n'
				.. "finish\n",
		}
		f = trackerfix.new("c0463-check-cli", seed)
	end)

	it("rejects non-home-relative literal paths before executing check.sh", function()
		local r = trackerfix.tr(f, f.main, { "check", "c0010" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr .. r.stdout, ENGINE_MAIN)).toBe(true)
		t.expect(fs.isFile(`{f.main}/.trackers/z-nile/issues/c0010/ran.txt`)).toBe(false)
	end)

	it("rejects $ZN_ROOT/$VAR from home-frame zn find before executing check.sh", function()
		local r = trackerfix.tr(f, f.main, { "check", "c0011" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr .. r.stdout, "zn-find-prefix")).toBe(true)
		t.expect(fs.isFile(`{f.main}/.trackers/z-nile/issues/c0011/ran.txt`)).toBe(false)
	end)

	it("rejects unpinned branch-editable reads before executing check.sh", function()
		local r = trackerfix.tr(f, f.main, { "check", "c0012" })
		t.expect(r.ok).toBe(false)
		t.expect(has(r.stderr .. r.stdout, "branch-editable")).toBe(true)
		t.expect(fs.isFile(`{f.main}/.trackers/z-nile/issues/c0012/ran.txt`)).toBe(false)
	end)

	it(
		"accepts and runs clean checks with home-relative paths, write redirections, and pinned proofs",
		function()
			local r = trackerfix.tr(f, f.main, { "check", "c0013" })
			t.expect(r.ok).toBe(true)
			t.expect(has(r.stdout, "2/2 criteria passed")).toBe(true)
		end
	)

	it(
		"rejects a raft when any member's check.sh fails static lint, before running the raft check.sh",
		function()
			local r = trackerfix.tr(f, f.main, { "check", "R0010" })
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr .. r.stdout, "c0014/check.sh")).toBe(true)
			t.expect(has(r.stderr .. r.stdout, "branch-editable")).toBe(true)
			t.expect(fs.isFile(`{f.main}/.trackers/z-nile/rafts/R0010/ran.txt`)).toBe(false)
		end
	)

	it("still executes historical done/ checks without applying unfinished lint", function()
		local r = trackerfix.tr(f, f.main, { "check", "c0015" })
		t.expect(r.ok).toBe(true)
		t.expect(has(r.stdout, "1/1 criteria passed")).toBe(true)
	end)
end)
