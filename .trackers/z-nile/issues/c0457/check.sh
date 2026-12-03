#!/usr/bin/env bash
# Acceptance checks for c0457. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0457 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0457"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
# boilerplate.spec is one spec run once; each criterion then checks that its own case passed (the runner writes each
# passing case's name to the --out file), as c0250's check does. The runner writes that file only when every case
# passes, so one red case fails every criterion here; the printed PASS/FAIL lines above name the case that is red.
OUT="$PWD/.cache/c0457-check"
caseSpec() {
	local run="" out="$OUT/boilerplate.txt" rel c home
	home="$(pwd -P)"
	rel="${A#"$home"/}/boilerplate.spec.luau"
	if [[ ${1:-} == --run ]]; then
		shift
		mkdir -p "$OUT" && : >"$out"
		(cd "$(git rev-parse --show-toplevel)" && lune run "$home/specs" -- run --project z-nile --out "$out" -- "$rel") || true
	fi
	[[ -f $out ]] || { echo "boilerplate.spec did not run"; return 1; }
	for c in "$@"; do
		grep -qxF "	$c" "$out" || { echo "did not pass: $c"; return 1; }
	done
}
check "AC1: zz-rules holds the one full Lessons text" caseSpec --run "AC1: zz-rules holds the one full Lessons text"
check "AC2: each of the other 25 non-alias skills has a Lessons section that is one pointer line" caseSpec "AC2: every other non-alias skill's Lessons section is the one pointer line"
check "AC3: zz-rules holds the one full Headless section, before its Lessons" caseSpec "AC3: zz-rules holds the one full Headless section, before its Lessons"
check "AC4: z-idea, z-design, z-raft and z-code keep the Headless heading with one pointer line, before Lessons" caseSpec "AC4: the four dispatch-step skills hold the Headless heading, one pointer line, before Lessons"
check "AC5: no other skill keeps the rules under any heading or has a Headless heading outside the four steps, and the aliases stay one thin line" caseSpec "AC5: no skill outside the four steps and zz-rules has a Headless heading, and none keeps the rules anywhere" "AC5: an alias skill stays one thin line with no section"
check "AC6: the nine changed promoted specs (c0111, c0115, c0117, c0136, f0399, c0291, c0394, c0250, c0252) and c0191 pass" lune run tests/run -- tests/acceptance/c0291/notes-docs.spec.luau tests/acceptance/c0394/docs.spec.luau tests/acceptance/c0250/docs.spec.luau tests/acceptance/c0252/docs.spec.luau tests/acceptance/c0111/skill-docs.spec.luau tests/acceptance/c0115/docs.spec.luau tests/acceptance/c0117/docs.spec.luau tests/acceptance/c0136/docs.spec.luau tests/acceptance/f0399/docs.spec.luau tests/acceptance/c0191/docs.spec.luau
check "AC7: ./zn skills --check passes" "$ZN_ROOT/zn" skills --check

finish
