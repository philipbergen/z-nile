--!strict
-- c0463 AC3: static sequestration lint in z-nile/engine/checkpaths.luau rejects unpinned reads/executions of
-- branch-editable files ($HERE/<non-sequestered>, experiments/..., proofs/...) per file, while accepting sequestered
-- check.sh and acceptance/..., write redirections, git exclude pathspecs, prose/comments/labels, hash pins, and
-- merge-base immutability pins.
local checkpaths = require("@znile/engine/checkpaths")
local t = require("@tests/lib/t")

local SHA1_A = "bc4d8d944c9b1f6545b47d7b8168e81f276da64a"
local SHA1_B = "fcafc1510deaedc8fee0c2e271214ad28e972cba"
local SHA256_A = "65f66165f8604cab287ca499ee274f9b835325cfb12c0a823fe570dbd5169217"

local function has(list: { string }, needle: string): boolean
	return string.find(table.concat(list, "\n"), needle, 1, true) ~= nil
end

return t.spec("c0463 static sequestration lint for branch-editable reads", function(it)
	it("rejects unpinned experiments/, proofs/, and other non-sequestered $HERE/ reads", function()
		local cases = {
			{ 'lune run "$HERE/experiments/order-scan.luau"\n', "order-scan.luau" },
			{ 'bash -c \'bash "$1"\' _ "$HERE/experiments/harvest-diff.sh"\n', "harvest-diff.sh" },
			{ 'bash -c \'lune run "$1/experiments/prune-audit.luau"\' _ "$HERE"\n', "prune-audit.luau" },
			{ 'lune run tests/run -- "$0/proofs/race.spec.luau"\n', "race.spec.luau" },
			{ 'P="$HERE/probe"\nlune run tests/run -- "$P/fixtures.spec.luau"\n', "probe" },
			{ 'EXPECTED="$HERE/expected-pass.txt"\ncomm -23 "$EXPECTED" out.txt\n', "expected-pass.txt" },
			{ 'echo "hi" < "$HERE/experiments/in.txt"\n', "in.txt" },
		}
		for _, c in cases do
			local probs = checkpaths.sequestrationProblems(c[1])
			t.expect(#probs > 0).toBe(true)
			t.expect(has(probs, "branch-editable")).toBe(true)
			t.expect(has(probs, c[2])).toBe(true)
		end
	end)

	it(
		"checks pins per file: pinning one proof or experiment does not waive another unpinned file",
		function()
			local script = table.concat({
				`check "AC1: two proofs" bash -c '[[ $(git hash-object "$0/proofs/a.spec.luau") == {SHA1_A} ]] && lune run tests/run -- "$0/proofs/a.spec.luau" "$0/proofs/b.spec.luau"' "$HERE"`,
				"",
			}, "\n")
			local probs = checkpaths.sequestrationProblems(script)
			t.expect(#probs).toBe(1)
			t.expect(has(probs, "b.spec.luau")).toBe(true)
			t.expect(has(probs, "a.spec.luau")).toBe(false)
		end
	)

	it("accepts hash-pinned proofs and experiments (git hash-object SHA-1 and shasum SHA-256)", function()
		local pinnedProofs = table.concat({
			`check "AC1: pinned" bash -c '[[ $(git hash-object "$0/proofs/a.spec.luau") == {SHA1_A} ]] || exit 1; [[ $(git hash-object "$0/proofs/b.spec.luau") == {SHA1_B} ]] || exit 1; lune run tests/run -- "$0/proofs/a.spec.luau" "$0/proofs/b.spec.luau"' "$HERE"`,
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(pinnedProofs)).toEqual({})

		local pinnedShasum = table.concat({
			`check "AC2: shasum pinned" bash -c 'test "$(shasum -a 256 < "$1" | cut -d" " -f1)" = {SHA256_A} || exit 1; python3 "$1"' _ "$HERE/experiments/narrow.py"`,
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(pinnedShasum)).toEqual({})
	end)

	it("accepts merge-base immutability pins covering experiments/ (c0174 pattern)", function()
		local mergeBasePinned = table.concat({
			'check "AC1: patch" lune run "$HERE/experiments/folder-case.luau"',
			'check "AC2: unchanged from merge base" bash -c \'base=$(git merge-base origin/main HEAD) && got=$(git diff --find-renames=100% --name-status "$base" -- "*/.tracker/**/c0174/experiments/**" | grep -v "^R100") && [[ -z $got ]]\'',
			"",
		}, "\n")
		t.expect(checkpaths.sequestrationProblems(mergeBasePinned)).toEqual({})
	end)

	it(
		"ignores sequestered paths, write redirections, git exclude pathspecs, comments, labels, and echo prose",
		function()
			local safe = table.concat({
				"#!/usr/bin/env bash",
				'# comment: "$HERE/experiments/ignored.sh" and "$0/proofs/ignored.spec.luau"',
				'HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"',
				'source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"',
				'A="$HERE/acceptance"',
				'[[ -d $A ]] || A="$PWD/tests/' .. 'acceptance/c0001"',
				'printf "%s\\n" "$PWD" > "$HERE/where.txt"',
				'date > "$HERE/stamp.txt"',
				'printf "%s\\n" "$GIT_CEILING_DIRECTORIES" >> "$HERE/ceiling.txt"',
				'named=$(grep -E "^check" "$HERE/check.sh")',
				'check "AC1: never reads $HERE/experiments/bad.sh or proofs/bad.spec.luau" lune run tests/run -- "$A/good.spec.luau"',
				"files=$(git ls-files -- '*/review-*.md' ':!*/experiments/*')",
				'echo "add a row to experiments/plan.tsv or proofs/x.spec.luau"',
				"",
			}, "\n")
			t.expect(checkpaths.sequestrationProblems(safe)).toEqual({})
		end
	)

	it("rejects a short or non-hex digest as a pin (fail closed)", function()
		local weakPin =
			'check "AC1: weak" bash -c \'[[ $(git hash-object "$0/proofs/a.spec.luau") == deadbeef ]] && lune run tests/run -- "$0/proofs/a.spec.luau"\' "$HERE"\n'
		local probs = checkpaths.sequestrationProblems(weakPin)
		t.expect(#probs).toBe(1)
		t.expect(has(probs, "a.spec.luau")).toBe(true)
	end)
end)
