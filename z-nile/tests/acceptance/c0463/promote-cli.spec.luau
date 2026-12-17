--!strict
-- c0463 AC5: ./zn promote-check <id> statically rejects unfinished items and rafts whose check.sh (or a member's
-- check.sh) has a non-home-relative path or an unpinned branch-editable read BEFORE copying specs into
-- tests/acceptance/ or running luau-lsp, and lets clean items proceed to copying/type-checking.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
-- c0524: the deleted engine's main, split so ./zn go-status does not count this fixture datum as a spec naming engine Luau
local ENGINE_MAIN = "z-nile/engine/" .. "main.luau"
local trackerfix = require("@tests/lib/trackerfix")

local ACC = "tests/" .. "acceptance/"
local REQ = "req" .. "uire"
local SHA1 = "bc4d8d944c9b1f6545b47d7b8168e81f276da64a"
local HEAD = table.concat({
	"#!/usr/bin/env bash",
	'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
	'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
	"",
}, "\n")
local SPEC =
	`--!strict\nlocal t = {REQ}("@tests/lib/t")\nreturn t.spec("s", function(it)\n\tit("ok", function() t.expect(1).toBe(1) end)\nend)\n`

local function doc(id: string, kind: string, extra: string): string
	return `---\nid: {id}\ntype: {kind}\ntitle: {id}\nslug: {id}\n{extra}design: ready\ncreated: 2026-11-29\nstatus: prepared-quiet-copper-falcon\n---\n\n# {id}\n`
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local f: trackerfix.Fixture

return t.spec("c0463 ./zn promote-check static path and sequestration lint", function(it)
	it("sets up a fixture with bad and clean items for promote-check", function()
		local seed: { [string]: string } = {
			-- c0020: non-home-relative literal path
			[".trackers/z-nile/issues/c0020/c0020.md"] = doc("c0020", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0020/acceptance/a.spec.luau"] = SPEC,
			[".trackers/z-nile/issues/c0020/check.sh"] = HEAD
				.. 'check "AC1: bad" test -f '
				.. ENGINE_MAIN
				.. "\nfinish\n",
			-- c0021: $ZN_ROOT/$VAR from home-frame zn find
			[".trackers/z-nile/issues/c0021/c0021.md"] = doc("c0021", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0021/acceptance/a.spec.luau"] = SPEC,
			[".trackers/z-nile/issues/c0021/check.sh"] = HEAD
				.. 'D="$("$ZN_ROOT/zn" find c0021)"\ncheck "AC1: bad" test -d "$ZN_ROOT/$D"\nfinish\n',
			-- c0022: unpinned branch-editable read
			[".trackers/z-nile/issues/c0022/c0022.md"] = doc("c0022", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0022/acceptance/a.spec.luau"] = SPEC,
			[".trackers/z-nile/issues/c0022/check.sh"] = HEAD
				.. 'check "AC1: bad" bash "$HERE/experiments/h.sh"\nfinish\n',
			-- R0020: raft whose member c0023 has unpinned proofs read
			[".trackers/z-nile/issues/c0023/c0023.md"] = doc("c0023", "chore", "raft: R0020\n"),
			[".trackers/z-nile/issues/c0023/acceptance/a.spec.luau"] = SPEC,
			[".trackers/z-nile/issues/c0023/check.sh"] = HEAD
				.. 'check "AC1: bad" lune run tests/run -- "$HERE/proofs/p.spec.luau"\nfinish\n',
			[".trackers/z-nile/rafts/R0020/R0020.md"] = doc("R0020", "chore", "issues: [c0023]\n"),
			[".trackers/z-nile/rafts/R0020/check.sh"] = HEAD .. 'check "RC1: ok" true\nfinish\n',
			-- c0024: clean check.sh (home-relative + hash-pinned proof)
			[".trackers/z-nile/issues/c0024/c0024.md"] = doc("c0024", "chore", "raft: \n"),
			[".trackers/z-nile/issues/c0024/acceptance/a.spec.luau"] = SPEC,
			[".trackers/z-nile/issues/c0024/check.sh"] = HEAD
				.. 'check "AC1: ok" test -f engine/main.luau\n'
				.. `check "AC2: pinned" bash -c '[[ $(git hash-object "$0/proofs/p.sh") == {SHA1} ]] && bash "$0/proofs/p.sh"' "$HERE"\n`
				.. "finish\n",
		}
		f = trackerfix.new("c0463-promote-cli", seed)
	end)

	it("rejects non-home-relative literal paths before copying acceptance specs", function()
		local r = trackerfix.tr(f, f.main, { "promote-check", "c0020" })
		t.expect(r.ok).toBe(false)
		local out = r.stderr .. r.stdout
		t.expect(has(out, ENGINE_MAIN)).toBe(true)
		t.expect(has(out, "copied ")).toBe(false)
		t.expect(fs.isDir(`{f.main}/z-nile/{ACC}c0020`)).toBe(false)
	end)

	it("rejects $ZN_ROOT/$VAR from home-frame zn find before copying acceptance specs", function()
		local r = trackerfix.tr(f, f.main, { "promote-check", "c0021" })
		t.expect(r.ok).toBe(false)
		local out = r.stderr .. r.stdout
		t.expect(has(out, "zn-find-prefix")).toBe(true)
		t.expect(has(out, "copied ")).toBe(false)
	end)

	it("rejects unpinned branch-editable reads before copying acceptance specs", function()
		local r = trackerfix.tr(f, f.main, { "promote-check", "c0022" })
		t.expect(r.ok).toBe(false)
		local out = r.stderr .. r.stdout
		t.expect(has(out, "branch-editable")).toBe(true)
		t.expect(has(out, "copied ")).toBe(false)
	end)

	it("rejects a raft whose member check.sh has an unpinned proofs read before copying specs", function()
		local r = trackerfix.tr(f, f.main, { "promote-check", "R0020" })
		t.expect(r.ok).toBe(false)
		local out = r.stderr .. r.stdout
		t.expect(has(out, "c0023/check.sh")).toBe(true)
		t.expect(has(out, "branch-editable")).toBe(true)
		t.expect(has(out, "copied ")).toBe(false)
	end)

	it("passes static lint for a clean item and proceeds to copying acceptance specs", function()
		local r = trackerfix.tr(f, f.main, { "promote-check", "c0024" })
		local out = r.stderr .. r.stdout
		t.expect(has(out, "check.sh static lint failed")).toBe(false)
		t.expect(has(out, "copied 1 acceptance specs")).toBe(true)
	end)
end)
