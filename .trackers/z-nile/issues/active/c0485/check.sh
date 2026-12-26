#!/usr/bin/env bash
# Acceptance checks for c0485. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0485 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0485"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0485 acceptance must hold no .luau files"; return 1; }
  mkdir -p "$PWD/.cache" || return 1
  log=$(mktemp "$PWD/.cache/c0485-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0485_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/path_zn_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: .claude/settings.json pairs bare Bash(zn <sub>:*) with every Bash(./zn <sub>:*) and keeps root ./zn executable" gotest 1 '^TestC0485AC1_'
check "AC2: AGENTS.md, live skills, and templates invoke bare zn and keep z-work.md mirror identical" gotest 2 '^TestC0485AC2_'
check "AC3: AGENTS.md and core z-nile skills explain running ./zn inside a z-nile feature worktree" gotest 3 '^TestC0485AC3_'
check "AC4: scripts/hooks retain internal \$top/zn and \$proj/zn fallbacks and historical lessons/ stay intact" gotest 4 '^TestC0485AC4_'

finish
