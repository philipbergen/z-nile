--!strict
-- c0463 AC2: static path lint in z-nile/engine/checkpaths.luau rejects non-home-relative paths (missing home-relative
-- literals, $ZN_ROOT/src/... and $ZN_ROOT/tests/..., inline $ZN_ROOT/$(zn find|members ...) and variable $ZN_ROOT/$VAR
-- from home-frame find/members) while accepting valid home-relative paths, root-frame cd "$ZN_ROOT" finds, $PWD/$VAR,
-- and paths covered by Touched modules.
local checkpaths = require("@znile/engine/checkpaths")
local t = require("@tests/lib/t")

local function has(list: { string }, needle: string): boolean
	return string.find(table.concat(list, "\n"), needle, 1, true) ~= nil
end

local function makePresent(existing: { [string]: boolean }): (string, string) -> boolean
	return function(from: string, path: string): boolean
		local full = if from == "." then path else `{from}/{path}`
		return existing[full] == true
	end
end

return t.spec("c0463 static non-home-relative path lint", function(it)
	it("rejects inline $ZN_ROOT/ prefixing of home-relative zn find and zn members", function()
		local p1 = checkpaths.znFindProblems('F="$ZN_ROOT/$("$ZN_ROOT/zn" find f0110)/acceptance"\n')
		t.expect(#p1 > 0).toBe(true)
		t.expect(has(p1, "zn-find-prefix")).toBe(true)

		local p2 = checkpaths.znFindProblems('F="$ZN_ROOT/$(../zn find c0010)/check.sh"\n')
		t.expect(#p2 > 0).toBe(true)

		local p3 = checkpaths.znFindProblems('F="${ZN_ROOT}/$(scripts/tracker.sh members R0010)"\n')
		t.expect(#p3 > 0).toBe(true)
	end)

	it("rejects variable $ZN_ROOT/$VAR when VAR came from a home-frame zn find or members", function()
		local script = table.concat({
			'F0110="$("$ZN_ROOT/zn" find f0110)"',
			'F0110_SPECS="$ZN_ROOT/$F0110/acceptance"',
			"",
		}, "\n")
		local p = checkpaths.znFindProblems(script)
		t.expect(#p > 0).toBe(true)
		t.expect(has(p, "F0110")).toBe(true)

		local loopScript = table.concat({
			'for dir in $("$ZN_ROOT/zn" members R0010); do',
			'  bash "$ZN_ROOT/$dir/check.sh"',
			"done",
			"",
		}, "\n")
		local p2 = checkpaths.znFindProblems(loopScript)
		t.expect(#p2 > 0).toBe(true)
		t.expect(has(p2, "dir")).toBe(true)
	end)

	it("accepts zn find/members used directly, with $PWD, or after cd $ZN_ROOT", function()
		local okScripts = {
			'P="$PWD/$("$ZN_ROOT/zn" find c0263 2>/dev/null)/acceptance"\n',
			'S="$ZN_ROOT/$(cd "$ZN_ROOT" && ./zn find f0220)/acceptance"\n',
			'item="$(cd "$ZN_ROOT" && "$ZN_ROOT/zn" find "$id" | head -1)"\nfor d in "$ZN_ROOT/$item/acceptance"; do :; done\n',
			'for dir in $("$ZN_ROOT/zn" members R0010); do bash "$dir/check.sh"; done\n',
			'cd "$ZN_ROOT"\ndir=$(./zn find c0010)\ncat "$ZN_ROOT/$dir/c0010.md"\n',
			'F="$("$ZN_ROOT/zn" find c0010)"\nF="z-nile"\ncat "$ZN_ROOT/$F/check.sh"\n',
		}
		for _, s in okScripts do
			t.expect(checkpaths.znFindProblems(s)).toEqual({})
		end
	end)

	it(
		"rejects $ZN_ROOT/src/... and $ZN_ROOT/tests/... while allowing $ZN_ROOT/<project>/... and comments",
		function()
			local p1 = checkpaths.znFindProblems('test -f "$ZN_ROOT/src/server/Main.server.luau"\n')
			t.expect(#p1 > 0).toBe(true)
			t.expect(has(p1, "src/server/Main.server.luau")).toBe(true)

			local p2 =
				checkpaths.znFindProblems('lune run tests/run -- "$ZN_ROOT/tests/unit/Maze.spec.luau"\n')
			t.expect(#p2 > 0).toBe(true)
			t.expect(has(p2, "tests/unit/Maze.spec.luau")).toBe(true)

			-- Valid project-qualified $ZN_ROOT paths and comments/labels pass
			local ok = table.concat({
				'# comment: "$ZN_ROOT/src/server" and "$ZN_ROOT/$("$ZN_ROOT/zn" find f0010)"',
				'check "AC1: rejects $ZN_ROOT/src/server and $ZN_ROOT/$(../zn find c0010)" true',
				'echo "do not write $ZN_ROOT/tests/unit/x.spec.luau"',
				'lune run tests/run -- "$ZN_ROOT/z-nile/tests/tooling/x.spec.luau"',
				'"$ZN_ROOT/z-nile/check.sh" --project pickman --affected',
				"",
			}, "\n")
			t.expect(checkpaths.znFindProblems(ok)).toEqual({})
		end
	)

	it("lintText rejects non-home-relative literal paths and accepts existing or Touched paths", function()
		local present = makePresent({
			["z-nile/engine/main.luau"] = true,
			["z-nile/tests/run.luau"] = true,
			["AGENTS.md"] = true,
		})
		-- z-nile/engine/main.luau written from z-nile home without cd $ZN_ROOT resolves to z-nile/z-nile/engine/main.luau
		local bad = checkpaths.lintText("grep -q x z-nile/engine/main.luau\n", {
			home = "z-nile",
			own = {},
			present = present,
			fileLabel = ".trackers/z-nile/issues/c0001/check.sh",
		})
		t.expect(#bad).toBe(1)
		t.expect(has(bad, "z-nile/engine/main.luau")).toBe(true)
		t.expect(has(bad, ".trackers/z-nile/issues/c0001/check.sh")).toBe(true)

		-- Same path after cd "$ZN_ROOT" resolves from root and passes
		local okRoot =
			checkpaths.lintText("bash -c 'cd \"$ZN_ROOT\" && grep -q x z-nile/engine/main.luau'\n", {
				home = "z-nile",
				own = {},
				present = present,
			})
		t.expect(okRoot).toEqual({})

		-- Missing path covered by Touched modules passes
		local okOwned = checkpaths.lintText("test -f tests/tooling/new.spec.luau\n", {
			home = "z-nile",
			own = { "z-nile/tests/tooling/new.spec.luau" },
			present = present,
		})
		t.expect(okOwned).toEqual({})
	end)
end)
