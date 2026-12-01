#!/usr/bin/env bash
# Acceptance checks for c0488. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0488"

OUTDIR="$PWD/.cache/c0488-check"
cases() {
	local spec="$1" home rel out rcfile rc c
	shift
	home="$(pwd -P)"
	rel="${A#"$home"/}/$spec.spec.luau"
	out="$OUTDIR/$spec.txt"
	rcfile="$OUTDIR/$spec.rc"
	if [[ ${1:-} == --run ]]; then
		shift
		mkdir -p "$OUTDIR" && : >"$out"
		rc=0
		(cd "$(git rev-parse --show-toplevel)" && lune run "$home/specs" -- run --project z-nile --out "$out" -- "$rel") || rc=$?
		printf '%s\n' "$rc" >"$rcfile"
		if [[ $rc -eq 75 ]]; then
			return 75
		fi
	else
		if [[ "$(cat "$rcfile" 2>/dev/null || echo 0)" == "75" ]]; then
			return 75
		fi
	fi
	[[ -f $out ]] || { echo "$spec.spec did not run"; return 1; }
	for c in "$@"; do
		grep -qxF "	$c" "$out" || { echo "did not pass: $c"; return 1; }
	done
}

check "AC1: treehash is invariant to tracker state and sensitive to docs, compaction, and symlinks" \
  cases treehash --run 'AC1: tracker metadata skips re-gating while docs, compaction, and symlinks re-gate'

check "AC2: treehash scopes blast radius per project, fails closed, and has zero while/repeat loops" \
  cases treehash \
    'AC2: project blast-radius scoping (game, arcade, z-nile, unowned root file, new project)' \
    'AC2: zero while/repeat loops in treehash.luau (Rule 9)'

check "AC3: done skips re-gating on tracker-only and unrelated-project main moves and carries spend" \
  cases done-cas-skip --run \
    'AC3: consecutive tracker-only main advances skip re-gating through attempt 3 and carry Attempt 1 spend row' \
    'AC3: unrelated-project main advance before and during done runs plain --affected and skips second gate'

check "AC4: done re-gates with --base forkBase on blast-radius moves and stops on unmoved push failure" \
  cases done-cas-skip \
    'AC4: blast-radius advances (same project, arcade downstream, shared pin) re-gate with --base forkBase and catch break' \
    'AC4: push rejected while main stands still stops on attempt 1 without skipping or retrying'

check "AC5: done refuses conflicting main before running check.sh while preserving --on refusal" \
  cases done-cas-skip 'AC5: conflicting origin/main refuses before runCheck(raft) while --on keeps base-not-landed refusal'

check "AC6: workread.stacked checks conflicts only on finished main stacks while trace --check stays green" \
  cases done-cas-skip 'AC6: workread.stacked detects conflict only on finished main stacks while trace --check stays green'

check "AC7: zz-execute skill documents skip and pre-check conflict preserving prior Phase 5 text" \
  cases done-cas-skip 'AC7: zz-execute skill documents skip and pre-check conflict while preserving prior Phase 5 text'

finish
