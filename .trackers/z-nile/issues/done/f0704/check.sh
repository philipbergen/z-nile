#!/usr/bin/env bash
# Acceptance checks for f0704. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0704 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0704"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0704 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0704-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0704_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/contract_hash_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: Editing Design or Test plan prose keeps an existing 3-section approval valid across zn approve --check, zn explain, and zn guesses" gotest 1 '^TestF0704AC1_'
check "AC2: Editing Problem, Solution, Acceptance criteria, check.sh, acceptance specs, or guesses.md still invalidates approval naming the changed part" gotest 2 '^TestF0704AC2_'
check "AC3: Pure 3-section cutover rejects a legacy 5-section approval.md row with no fallback" gotest 3 '^TestF0704AC3_'
check "AC4: FencedEnds keeps detecting fenced headings inside Design and Test plan while sealcore.luau and zz-rules/SKILL.md match the 3 hashed sections" gotest 4 '^TestF0704AC4_'
check "AC5: zn rework --stage design validates --hash against the 3-section hash, records the 5-section hash, stays open on no-op ready flip, and closes when only Design changes" gotest 5 '^TestF0704AC5_'

finish
