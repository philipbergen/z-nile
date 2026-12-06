#!/usr/bin/env bash
# Acceptance checks for c0467. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0467 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0467"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
OUT="$PWD/.cache/c0467-check"
caseSpec() {
	local out="$OUT/slim-skills.txt" rel c home
	home="$(pwd -P)"
	if [[ $A == "$home"/* ]]; then
		rel="${A#"$home"/}/slim-skills.spec.luau"
	else
		rel="../${A#"$ZN_ROOT"/}/slim-skills.spec.luau"
	fi
	if [[ ${1:-} == --run ]]; then
		shift
		mkdir -p "$OUT" && : >"$out"
		(cd "$ZN_ROOT" && lune run "$home/specs" -- run --project z-nile --out "$out" -- "$rel") || true
	fi
	[[ -f $out ]] || { echo "slim-skills.spec did not run"; return 1; }
	for c in "$@"; do
		grep -qxF "	$c" "$out" || { echo "did not pass: $c"; return 1; }
	done
}

check "AC1: zz-execute Phase 5 step 5 drops ./zn done refusal list and keeps command, commit record, and recovery" \
	caseSpec --run "AC1: zz-execute Phase 5 step 5 drops the ./zn done refusal list and keeps the command, commit record, and recovery"
check "AC2: z-design Claim it drops ./zn status preparing refusal sentences and keeps unprinted/recovery rules" \
	caseSpec "AC2: z-design Claim it drops the ./zn status preparing refusal sentences and keeps unprinted state, legacy, unfold, and rework rules"
check "AC3: z-design step 5.5 drops ./zn status prepared refusal clause and keeps carried and offline recovery" \
	caseSpec "AC3: z-design step 5.5 drops the ./zn status prepared refusal clause and keeps carried and offline recovery"
check "AC4: z-ready drops ./zn ready mechanical checks and step 3 recap while keeping unprinted/unchecked rules" \
	caseSpec "AC4: z-ready drops ./zn ready mechanical checks and step 3 check/write recap while keeping unprinted rules and unchecked acceptance specs"
check "AC5: zz-review drops ./zn lessons --check-review refusal sentence while keeping run and send-back rules" \
	caseSpec "AC5: zz-review drops the ./zn lessons --check-review refusal sentence while keeping the run instruction and send-back rule"
check "AC6: Guess mode, Headless, Lessons pointers, and protected sections of all nine files remain intact" \
	caseSpec "AC6: Guess mode, Headless, Lessons pointers, and protected sections of all nine files remain intact"
check "AC7: promoted doc specs and tooling skill specs reading the four edited skills pass" \
	lune run tests/run -- \
	tests/acceptance/c0047/override-check.spec.luau \
	tests/acceptance/c0116/docs.spec.luau \
	tests/acceptance/c0119/scope-docs.spec.luau \
	tests/acceptance/c0136/docs.spec.luau \
	tests/acceptance/c0172/narrowed.spec.luau \
	tests/acceptance/c0369/docs.spec.luau \
	tests/acceptance/c0457/boilerplate.spec.luau \
	tests/acceptance/c0458/docs.spec.luau \
	tests/acceptance/c0460/requires.spec.luau \
	tests/acceptance/c0466/docs.spec.luau \
	tests/acceptance/f0399/docs.spec.luau \
	tests/acceptance/f0461/docs.spec.luau \
	tests/acceptance/f0464/docs.spec.luau \
	tests/acceptance/f0465/docs-and-handoff.spec.luau \
	tests/tooling/models-skills.spec.luau \
	tests/tooling/rounds-skills.spec.luau \
	tests/tooling/ruling-wording.spec.luau \
	tests/tooling/trace-skeleton.spec.luau
check "AC8: ./zn skills --check passes" "$ZN_ROOT/zn" skills --check

finish
