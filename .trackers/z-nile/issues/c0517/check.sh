#!/usr/bin/env bash
# Acceptance checks for c0517. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)

A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0517"

run_go_ac() {
  local want=$1 unfmt
  unfmt=$(gofmt -l "$A"/*.go) || return 1
  [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0517 acceptance must hold no .luau files"; return 1; }
  (cd go && C0517_REPO_ROOT="$ZN_ROOT" C0517_ZN_BIN="" GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 -timeout 60s -run "$want" "$A/stats_test.go")
}

check "AC1: lessons --stats classifies active lessons using committed harvest citations and strictly post-lesson shipped defects" run_go_ac '^TestAC1_StatsClassifiesCommittedLessons$'
check "AC2: lessons --stats ignores uncommitted working-tree state, enforces exclusive flags, keeps --graduate intact, and updates docs" run_go_ac '^TestAC2_StatsIsolationFlagsGraduateAndDocs$'

finish
