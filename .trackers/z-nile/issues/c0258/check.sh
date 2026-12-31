#!/usr/bin/env bash
# Acceptance checks for c0258. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0258"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp bin log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0258 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/c0258-${ac}.XXXXXX") || return 1
  bin="$tmp/zn"
  log="$tmp/test.log"
  if (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off go build -buildvcs=false -o "$bin" ./cmd/zn) >"$log" 2>&1; then
    (
      source "$FENCE" &&
        cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
          C0258_ZN="$bin" C0258_TOP="$ZN_ROOT" ZN_REAL_GIT="${ZN_REAL_GIT:-}" \
          pickman_signal_jail -- go test -count=1 -timeout 180s -v -run "$want" "$A/c0258_test.go"
    ) >"$log" 2>&1
    rc=$?
    local name="${want#^}"
    name="${name%\$}"
    if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
      tail -n 80 "$log"
      rc=1
    fi
  else
    tail -n 80 "$log"
    rc=1
  fi
  rm -rf "$tmp"
  return "$rc"
}

check "AC1: zn -h/--help and subcommand -h/--help print usage and run nothing; option values and post--- args are not help; every command has a usage entry" gotest ac1 '^TestC0258AC1_HelpPrintsUsageAndRunsNothing$'
check "AC2: lost race skips gate on disjoint tracker-only moves, regates on merged tree for non-tracker or capture-file moves, and reports already landed when main took the change" gotest ac2 '^TestC0258AC2_LostRaceRegateRules$'
check "AC3: up to 10 pushes with 1 gate on tracker-only races, immediate fail on unmoved push or broker no-answer, clean give-up naming last push" gotest ac3 '^TestC0258AC3_RetryBoundAndStopConditions$'
check "AC4: silent push already on origin/main succeeds; already-landed branch succeeds before and after merging origin/main with no gate; empty branch still fails nothing to publish" gotest ac4 '^TestC0258AC4_AlreadyLandedAndSilentPush$'
check "AC5: zz-rules Merging step 2 and confirm-landed-before-removing lesson state the new publish retry, regate, already-landed, and help rules" gotest ac5 '^TestC0258AC5_DocsAndLessonRules$'

finish
