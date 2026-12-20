#!/usr/bin/env bash
# Acceptance checks for c0248. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0248 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0248"

# Black-box CLI specs under .cache/ (requiring only @lune/* and @tests/lib/*).
OUT_COMP="$PWD/.cache/c0248-check/completion-cli.txt"
OUT_LAYERS="$PWD/.cache/c0248-check/layers-land.txt"
OUT_DISP="$PWD/.cache/c0248-check/dispatch-work.txt"

runSpecCases() {
	local spec="$1" out="$2"
	shift 2
	local home rel
	home="$(pwd -P)"
	rel="${A#"$home"/}/$spec"
	if [[ ${1:-} == --run ]]; then
		shift
		mkdir -p "${out%/*}" && : >"$out"
		(cd "$(git rev-parse --show-toplevel)" && "$ZN_ROOT/zn" specs run --project z-nile --out "$out" -- "$rel") || true
	fi
	[[ -f $out ]] || { echo "$spec did not run"; return 1; }
	local c
	for c in "$@"; do
		grep -qxF "	$c" "$out" || { echo "did not pass: $c"; return 1; }
	done
}

check "AC1: a risk: risky layer with no review in its issue folder is incomplete; non-risky layers need no per-layer review" \
	runSpecCases completion-cli.spec.luau "$OUT_COMP" --run \
	'AC1: risky layer with no review is incomplete; normal layer needs no per-layer review'
check "AC2: missing Verdict, unanswered finding, missing consequences, deferred high, and raft-only ruling fail; issue-doc ruling passes" \
	runSpecCases completion-cli.spec.luau "$OUT_COMP" \
	'AC2: missing Verdict, unanswered finding, missing consequences, deferred high, and raft-only ruling fail; issue-doc ruling passes'
check "AC3: currency checks Commit:/Patch:, refute fixed-only carry, and missing stamp fails closed" \
	runSpecCases completion-cli.spec.luau "$OUT_COMP" \
	'AC3: currency checks Commit:/Patch:, refute fixed-only carry, and missing stamp fails closed'
check "AC4: ./zn commit stamps layer reviews/refutes and refuses untrue stamps, bad Inputs:, deletion/rename; local done/ is not landed" \
	runSpecCases completion-cli.spec.luau "$OUT_COMP" \
	'AC4: commit refuses untrue hand stamps, bad Inputs:, deletion/rename, and fresh re-add; post-finish review keeps layer finished; local done/ is not landed'

check "AC5: start and done gate risky layers, allow clean restack without new review, and land full bind" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" --run \
	'AC5: start and done gate risky layers, allow clean restack without new review, and land full bind'
check "AC6: done --through lands prefix with its own final-review-NNN and trace-NNN, keeps raft active, scopes members and RC1" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" \
	'AC6: done --through lands prefix with its own final-review-NNN and trace-NNN, keeps raft active, scopes members and RC1'
check "AC7: done --through refuses non-member, already-landed, wrong HEAD, and incomplete risky layer" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" \
	'AC7: done --through refuses non-member, already-landed, wrong HEAD, and incomplete risky layer'
check "AC8: layer above a landing is judged against its fork with no restack; stack shows landed and complete" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" \
	'AC8: layer above a landing is judged against its fork with no restack; stack shows landed and complete'
check "AC9: after early landing, stop and ready keep landed members in done/ and start resumes above them" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" \
	'AC9: after early landing, stop and ready keep landed members in done/ and start resumes above them'

check "AC10: ./zn dispatch zz-review --mode code files stamped review in risky issue folder and --mode final --through files final-review-NNN and trace-NNN" \
	runSpecCases dispatch-work.spec.luau "$OUT_DISP" --run \
	'AC10: dispatched code review files stamped review in risky issue folder, refuses unfinished or non-risky, and allows next round after settled change' \
	'AC10: dispatched final review with --through files final-review-NNN.md and trace-NNN.md per landing'

check "AC11: ready writes layers: reviewed and unmarked rafts refuse --through" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" \
	'AC11: ready writes layers: reviewed and unmarked rafts refuse --through'
check "AC12: PR body names Theme, Order, and Stack table; failed gh pr edit only warns" \
	runSpecCases layers-land.spec.luau "$OUT_LAYERS" \
	'AC12: PR body names Theme, Order, and Stack table; failed gh pr edit only warns'

check "AC13: zz-execute, zz-rules, zz-review, z-work, prompt template and raft template say the Go-era risky-only stacked delivery rules" \
	lune run tests/run -- "$A/docs.spec.luau"
check "AC14: README Stacked delivery, Roadmap row, and R0352 placement are updated with no bottom-up or R-vision sentences" \
	lune run tests/run -- "$A/docs.spec.luau"

# Surviving fast stack/trace specs only (those not in tests/slow.tsv; slow tier runs in gate/step 13).
fastSpecs() {
	local s
	for s in tests/tooling/start-pr-reuse.spec.luau tests/tooling/trace-out-cache.spec.luau tests/acceptance/c0117/docs.spec.luau; do
		grep -qF "	$s" tests/slow.tsv || printf '%s\n' "$s"
	done
}
runFast() {
	local list
	list=$(fastSpecs)
	[[ -n $list ]] || { echo "no fast stack spec is listed"; return 1; }
	# shellcheck disable=SC2086 # one spec path per word
	lune run tests/run -- $list
}
check "AC15: surviving fast stack/trace specs still pass" runFast

check "AC16: ./zn work next reviews finished risky layer before next start, skips normal layer review, skips landed layers, and names trace-NNN.md" \
	runSpecCases dispatch-work.spec.luau "$OUT_DISP" \
	'AC16: work next reviews finished risky layer before next start, skips normal layer review, skips landed layers, and names trace-NNN.md'

check "AC17: Go unit tests for internal/completion pass" \
	bash -c 'cd "$ZN_ROOT/go" 2>/dev/null || cd "$ZN_ROOT/z-nile/go"; go test ./internal/completion/...'

finish
