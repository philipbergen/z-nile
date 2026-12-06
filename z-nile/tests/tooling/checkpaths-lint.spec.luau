--!strict
-- R0220 final-review-001 F2–F4 regression cases: fail-closed sequestrationProblems, scoped znFindProblems, and c0394 blob exemption in lintItem.
local checkpaths = require("@znile/engine/checkpaths")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local SHA1_A = "bc4d8d944c9b1f6545b47d7b8168e81f276da64a"
local SHA256_C0469 = "252ca8dd3fb2dc5f45b3fc79822efcb0408f4ee6fcb0369329b3d91cb6554f1c"
local SHA1_C0277 = "868cee5e1dac4f2e2b83200fb07f72fd4e8abcbe"
local PROTO_C0257 = "38f7334788efc7b3f3701a7d1ae905f9dbaf3ae3"

local function has(list: { string }, needle: string): boolean
	return string.find(table.concat(list, "\n"), needle, 1, true) ~= nil
end

local function makePresent(existing: { [string]: boolean }): (string, string) -> boolean
	return function(from: string, path: string): boolean
		local full = if from == "." then path else `{from}/{path}`
		return existing[full] == true
	end
end

return t.spec("checkpaths F2-F4 fail-closed lint and c0394 exemption", function(it)
	it("rejects positional $0/$1 pin bleed inside and outside bash -c (F2 #1)", function()
		local sameCmd = table.concat({
			`check "AC1: two" bash -c '[[ $(git hash-object "$1") == {SHA1_A} ]] && bash "$1" && bash "$2"' _ "$HERE/experiments/ok.sh" "$HERE/experiments/bad.sh"`,
			"",
		}, "\n")
		local p1 = checkpaths.sequestrationProblems(sameCmd)
		t.expect(#p1).toBe(1)
		t.expect(has(p1, "bad.sh")).toBe(true)
		t.expect(has(p1, "ok.sh")).toBe(false)

		local outerCmd = table.concat({
			`check "AC1: bad" bash -c '[[ $(git hash-object "$1") == {SHA1_A} ]] && bash "$1"' _ "$HERE/experiments/a.sh" && bash "$HERE/experiments/b.sh"`,
			"",
		}, "\n")
		local p2 = checkpaths.sequestrationProblems(outerCmd)
		t.expect(#p2).toBe(1)
		t.expect(has(p2, "b.sh")).toBe(true)
		t.expect(has(p2, "a.sh")).toBe(false)
	end)

	it("accepts valid corpus bash -c forms from c0469, c0277, and c0257 (F2 corpus)", function()
		local c0469 = table.concat({
			'A="$HERE/acceptance"',
			'check "AC1: narrow" \\',
			`\tbash -c 'test "$(shasum -a 256 < "$1" | cut -d" " -f1)" = {SHA256_C0469} \\`,
			'\t\t|| { echo "narrow.py bad"; exit 1; }',
			'\t\tpython3 -I "$1" "$2"\' _ "$A/narrow.py" "$ZN_ROOT"',
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(c0469)).toEqual({})

		local c0277 = table.concat({
			'A="$HERE/acceptance"',
			`check "AC4: guard" bash -c 'if [[ -d "$0/acceptance" ]]; then [[ $(git hash-object "$0/proofs/discard.spec.luau") == {SHA1_C0277} ]] || exit 1; lune run tests/run -- "$0/acceptance/guard.spec.luau" "$0/proofs/discard.spec.luau"; else lune run tests/run -- "$1/guard.spec.luau"; fi' "$HERE" "$A"`,
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(c0277)).toEqual({})

		local c0257 = table.concat({
			`PROTO={PROTO_C0257}`,
			'check "AC9: proto" bash -c \'',
			'  cd "$ZN_ROOT" || exit 1',
			"  for f in a.qml; do",
			"    p=z-nile-omarchy/znile.board/$f",
			'    [[ -f $p && "$(git hash-object "$p")" == "$(git rev-parse "$0:$p")" ]] || exit 1',
			"  done",
			'\' "$PROTO"',
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(c0257)).toEqual({})
	end)

	it(
		"does not waive folders on :! excludes, single-file diffs, or another item's folder (F2 #2)",
		function()
			local excl = table.concat({
				"git diff --exit-code origin/main -- '*/.tracker/**' ':!*/experiments/*'",
				'lune run "$HERE/experiments/unpinned.luau"',
				"",
			}, "\n")
			local p1 = checkpaths.sequestrationProblems(excl)
			t.expect(#p1).toBe(1)
			t.expect(has(p1, "unpinned.luau")).toBe(true)

			local singleFile = table.concat({
				'git diff --exit-code origin/main -- "$HERE/experiments/pinned.txt"',
				'lune run "$HERE/experiments/unpinned.luau"',
				"",
			}, "\n")
			local p2 = checkpaths.sequestrationProblems(singleFile)
			t.expect(#p2).toBe(1)
			t.expect(has(p2, "unpinned.luau")).toBe(true)
			t.expect(has(p2, "pinned.txt")).toBe(false)

			local otherItem = table.concat({
				'git diff --exit-code origin/main -- "z-nile/.tracker/issues/c0001/experiments/"',
				'lune run "$HERE/experiments/unpinned.luau"',
				"",
			}, "\n")
			local p3 = checkpaths.sequestrationProblems(otherItem)
			t.expect(#p3).toBe(1)
			t.expect(has(p3, "unpinned.luau")).toBe(true)

			local otherWildcard = table.concat({
				'base=$(git merge-base origin/main HEAD) && git diff --exit-code "$base" -- "*/.tracker/**/c0001/experiments/**"',
				'lune run "$HERE/experiments/unpinned.luau"',
				"",
			}, "\n")
			local p4 = checkpaths.lintText(otherWildcard, {
				home = "z-nile",
				own = {},
				present = makePresent({}),
				fileLabel = "z-nile/.tracker/issues/active/c0463/check.sh",
			})
			t.expect(#p4).toBe(1)
			t.expect(has(p4, "unpinned.luau")).toBe(true)
		end
	)

	it("rejects git rev-parse HEAD: pins while accepting origin/main: pins (F2 #3)", function()
		local headPin = table.concat({
			'[[ $(git hash-object "$HERE/experiments/evil.luau") == $(git rev-parse HEAD:z-nile/.tracker/issues/c0001/experiments/evil.luau) ]] && lune run "$HERE/experiments/evil.luau"',
			"",
		}, "\n")
		local p1 = checkpaths.sequestrationProblems(headPin)
		t.expect(#p1).toBe(1)
		t.expect(has(p1, "evil.luau")).toBe(true)

		local originPin = table.concat({
			'[[ $(git hash-object "$HERE/experiments/ok.luau") == $(git rev-parse origin/main:z-nile/.tracker/issues/c0001/experiments/ok.luau) ]] && lune run "$HERE/experiments/ok.luau"',
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(originPin)).toEqual({})
	end)

	it("rejects basename-only and folder-variable collisions (F2 #4)", function()
		local dupName = table.concat({
			`check "AC1: dup" bash -c '[[ $(git hash-object "$0/proofs/run.luau") == {SHA1_A} ]] && lune run tests/run -- "$0/proofs/run.luau" "$0/experiments/run.luau"' "$HERE"`,
			"",
		}, "\n")
		local p1 = checkpaths.sequestrationProblems(dupName)
		t.expect(#p1).toBe(1)
		t.expect(has(p1, "experiments/run.luau")).toBe(true)

		local folderVar = table.concat({
			'P="$HERE/probe"',
			`[[ $(git hash-object "$P/a.spec.luau") == {SHA1_A} ]] && lune run tests/run -- "$P/a.spec.luau" "$P/b.spec.luau"`,
			"",
		}, "\n")
		local p2 = checkpaths.sequestrationProblems(folderVar)
		t.expect(#p2).toBe(1)
		t.expect(has(p2, "b.spec.luau")).toBe(true)
		t.expect(has(p2, "probe")).toBe(true)
		t.expect(has(p2, "a.spec.luau")).toBe(false)
	end)

	it("rejects non-sequestered $HERE reads via -c args, alias vars, and split quotes (F2 #5)", function()
		local cases = {
			{ 'check "AC1: helper" bash -c \'bash "$1/helper.sh"\' _ "$HERE"\n', "helper.sh" },
			{
				'check "AC1: expected" bash -c \'comm -23 "$0/expected.txt" out.txt\' "$HERE"\n',
				"expected.txt",
			},
			{ 'bash "$HERE"/helper.sh\n', "helper.sh" },
			{ 'P="$HERE"\nbash "$P/helper.sh"\n', "helper.sh" },
		}
		for _, c in cases do
			local probs = checkpaths.sequestrationProblems(c[1])
			t.expect(#probs > 0).toBe(true)
			t.expect(has(probs, c[2])).toBe(true)
		end
	end)

	it("scopes znFindProblems root frames across subshells, functions, and -c scripts (F3 #1)", function()
		local scripts = {
			'check "AC1: sub" (cd "$ZN_ROOT" && git status >/dev/null)\nDIR="$("$ZN_ROOT/zn" find c0010)"\ncheck "AC2: bad" test -d "$ZN_ROOT/$DIR"\n',
			'f() { cd "$ZN_ROOT" && true; }\nDIR="$("$ZN_ROOT/zn" find c0010)"\ncheck "AC2: bad" test -d "$ZN_ROOT/$DIR"\n',
			'check "AC1: sh" sh -c \'cd "$ZN_ROOT" && true\'\nDIR="$("$ZN_ROOT/zn" find c0010)"\ncheck "AC2: bad" test -d "$ZN_ROOT/$DIR"\n',
			'check "AC1: mix" bash -c \'cd "$ZN_ROOT" && true\' && test -d "$ZN_ROOT/$("$ZN_ROOT/zn" find c0010)"\n',
		}
		for _, s in scripts do
			local p = checkpaths.znFindProblems(s)
			t.expect(#p > 0).toBe(true)
			t.expect(has(p, "zn-find-prefix")).toBe(true)
		end
	end)

	it(
		"catches multiline continuations, inline ; assignments, and split-quote $ZN_ROOT paths (F3 #2-4)",
		function()
			local multiline = 'DIR="$(\n "$ZN_ROOT/zn" find c0010\n)"\ntest -d "$ZN_ROOT/$DIR"\n'
			local p1 = checkpaths.znFindProblems(multiline)
			t.expect(#p1 > 0).toBe(true)
			t.expect(has(p1, "DIR")).toBe(true)

			local inlineSemi =
				'check "AC1: bash-c" bash -c \'D=$("$ZN_ROOT/zn" find c0010); test -d "$ZN_ROOT/$D"\'\n'
			local p2 = checkpaths.znFindProblems(inlineSemi)
			t.expect(#p2 > 0).toBe(true)
			t.expect(has(p2, "D")).toBe(true)

			local splitSrc = 'test -f "$ZN_ROOT"/src/server/Main.server.luau\n'
			local p3 = checkpaths.znFindProblems(splitSrc)
			t.expect(#p3).toBe(1)
			t.expect(has(p3, "src/server/Main.server.luau")).toBe(true)

			local splitTests = 'test -f "${ZN_ROOT}"/tests/unit/Maze.spec.luau\n'
			local p4 = checkpaths.znFindProblems(splitTests)
			t.expect(#p4).toBe(1)
			t.expect(has(p4, "tests/unit/Maze.spec.luau")).toBe(true)
		end
	)

	it("exempts c0394's user-ruled blob in lintItem and rejects a modified copy (F4)", function()
		local repoRoot =
			string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", "")
		local c0394Check = fs.readFile(`{repoRoot}/.trackers/z-nile/issues/c0394/check.sh`)
		local fx = ".cache/checkpaths-lint"
		if fs.isDir(fx) then
			fs.removeDir(fx)
		end
		fs.writeDir(`{fx}/.trackers/z-nile/issues/c0394`)
		fs.writeDir(`{fx}/z-nile`)
		fs.writeFile(`{fx}/z-nile/projects.toml`, '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n')
		fs.writeFile(`{fx}/.trackers/z-nile/issues/c0394/c0394.md`, "# c0394\n### Touched modules\n")
		fs.writeFile(`{fx}/.trackers/z-nile/issues/c0394/check.sh`, c0394Check)

		local target = {
			dir = ".trackers/z-nile/issues/c0394",
			id = "c0394",
			kind = "issue",
			state = "backlog",
		}
		t.expect(checkpaths.lintItem(fx, target, nil)).toEqual({})

		fs.writeFile(`{fx}/.trackers/z-nile/issues/c0394/check.sh`, c0394Check .. "\n# edited\n")
		local probs = checkpaths.lintItem(fx, target, nil)
		t.expect(#probs > 0).toBe(true)
		t.expect(has(probs, "AGENTS.md")).toBe(true)
		fs.removeDir(fx)
	end)

	it("skips negated -f/-e existence checks while still rejecting non-negated ones", function()
		local negated = table.concat({
			'check "AC1: neg-test-f" test ! -f src/missing1.luau',
			'check "AC2: neg-test-e" test ! -e src/missing2.luau',
			'check "AC3: neg-brack-f" [ ! -f src/missing3.luau ]',
			'check "AC4: neg-brack-e" [ ! -e src/missing4.luau ]',
			'check "AC5: neg-dbrack-f" [[ ! -f src/missing5.luau ]]',
			'check "AC6: neg-dbrack-e" [[ ! -e src/missing6.luau ]]',
			"check \"AC7: neg-sh-c\" sh -c 'test ! -f src/missing7.luau || exit 75'",
			"",
		}, "\n")
		local negProbs = checkpaths.lintText(negated, {
			home = "z-nile",
			own = {},
			present = makePresent({}),
			fileLabel = "z-nile/.tracker/issues/active/d0503/check.sh",
		})
		t.expect(negProbs).toEqual({})

		local nonNegated = table.concat({
			'check "AC1: pos-test-f" test -f src/missing1.luau',
			'check "AC2: pos-test-e" test -e src/missing2.luau',
			'check "AC3: pos-brack-f" [ -f src/missing3.luau ]',
			'check "AC4: pos-brack-e" [ -e src/missing4.luau ]',
			'check "AC5: pos-dbrack-f" [[ -f src/missing5.luau ]]',
			'check "AC6: pos-dbrack-e" [[ -e src/missing6.luau ]]',
			"",
		}, "\n")
		local posProbs = checkpaths.lintText(nonNegated, {
			home = "z-nile",
			own = {},
			present = makePresent({}),
			fileLabel = "z-nile/.tracker/issues/active/d0503/check.sh",
		})
		t.expect(#posProbs).toBe(6)
		for i = 1, 6 do
			t.expect(has(posProbs, `src/missing{i}.luau`)).toBe(true)
		end
	end)

	it("-n and -z string-length test operands in test, [, and [[ are not treated as path literals", function()
		local stringTests = table.concat({
			'check "AC1: test-n" test -n src/missing1.luau',
			'check "AC2: test-z" test -z src/missing2.luau',
			'check "AC3: brack-n" [ -n src/missing3.luau ]',
			'check "AC4: brack-z" [ -z src/missing4.luau ]',
			'check "AC5: dbrack-n" [[ -n src/missing5.luau ]]',
			'check "AC6: dbrack-z" [[ -z src/missing6.luau ]]',
			'check "AC7: neg-test-n" test ! -n src/missing7.luau',
			'check "AC8: neg-test-z" test ! -z src/missing8.luau',
			'check "AC9: neg-brack-n" [ ! -n src/missing9.luau ]',
			'check "AC10: neg-brack-z" [ ! -z src/missing10.luau ]',
			'check "AC11: neg-dbrack-n" [[ ! -n src/missing11.luau ]]',
			'check "AC12: neg-dbrack-z" [[ ! -z src/missing12.luau ]]',
			"check \"AC13: sh-c\" sh -c '[ -n src/missing13.luau ] || exit 1'",
			"",
		}, "\n")
		local probs = checkpaths.lintText(stringTests, {
			home = "z-nile",
			own = {},
			present = makePresent({}),
			fileLabel = "z-nile/.tracker/issues/active/d0511/check.sh",
		})
		t.expect(probs).toEqual({})

		local nonTestCmd = table.concat({
			'check "AC14: non-test-n" cat -n src/missing14.luau',
			'check "AC15: non-test-z" foo -z src/missing15.luau',
			"",
		}, "\n")
		local nonTestProbs = checkpaths.lintText(nonTestCmd, {
			home = "z-nile",
			own = {},
			present = makePresent({}),
			fileLabel = "z-nile/.tracker/issues/active/d0511/check.sh",
		})
		t.expect(#nonTestProbs).toBe(2)
		t.expect(has(nonTestProbs, "src/missing14.luau")).toBe(true)
		t.expect(has(nonTestProbs, "src/missing15.luau")).toBe(true)
	end)
end)
