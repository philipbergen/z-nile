#!/usr/bin/env bash
# Acceptance checks for f0730. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0730 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0730"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0730 acceptance must hold no .luau files"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/f0730-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0730_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/questions_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: zn questions is registered in nativeGoCommands, waveB3 (readOnly), and usage; --help exits 0 and invalid flags/args exit 2 naming the offending argument" gotest 1 '^TestF0730AC1_'
check "AC2: zn questions aggregates open dispatch questions.md and unruled Open to the human bullets into Q1..QN with indented options, recommendation, and reply format while excluding stale/ruled/guessed entries" gotest 2 '^TestF0730AC2_'
check "AC3: --all includes stale done/retired/closed dispatch files with stale labels and --project restricts output including empty-state Open: 0" gotest 3 '^TestF0730AC3_'
check "AC4: recommended closes are listed in ## Recommended closes and tagged on ### Qn without misclassifying unrelated close phrasing" gotest 4 '^TestF0730AC4_'
check "AC5: zn questions is read-only and offline, resolves main checkout .cache/dispatch from a linked worktree, and adds no new skill" gotest 5 '^TestF0730AC5_'

finish
