#!/usr/bin/env bash
# Acceptance checks for d0828. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/d0828 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0828"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 t log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" \( -name '*.luau' -o -name '*.spec.luau' \)) ]] || {
    echo "d0828 acceptance must hold no .luau files" >&2
    return 1
  }
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/d0828-ac${ac}.XXXXXX") || return 1
  log="$t/test.log"
  (source "$FENCE" && cd "$PWD/go" && TMPDIR="$t" GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/fixture_test.go" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
}

hygiene() {
  [[ -z $(find "$A" \( -name '*.luau' -o -name '*.spec.luau' \)) ]] || {
    echo "d0828 acceptance must hold no .luau files" >&2
    return 1
  }
  (
    source "$FENCE" && cd "$PWD/go" || exit 1
    local pkgs=(
      ./internal/cmd/deliveryutil
      ./internal/cmd/commit
      ./internal/cmd/model
    )
    local dirs=(
      internal/cmd/deliveryutil
      internal/cmd/commit
      internal/cmd/model
    )
    local unformatted
    unformatted=$(gofmt -l "${dirs[@]}") || exit 1
    [[ -z $unformatted ]] || {
      echo "gofmt -l is not empty: $unformatted" >&2
      exit 1
    }
    GOTELEMETRY=off go vet ./... &&
      GOTELEMETRY=off go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 600s "${pkgs[@]}"
  )
}

check "AC1: committing issues/active/<issue>/review-NNN.md matches measure.tsv by issue ID, refuses raft-ID-only row, and cites --mode code" gotest 1 ac1_issue_review_buffer_test.go '^TestD0828AC1_'
check "AC2: committing issues/active/<issue>/review-NNN.md falls back to <main>/.cache/dispatch/<issue>/state.json plus filed.log and fails closed" gotest 2 ac2_issue_review_dispatch_state_test.go '^TestD0828AC2_'
check "AC3: final-review-NNN.md and design-review-NNN.md keep their existing verification behavior unchanged" gotest 3 ac3_final_review_unchanged_test.go '^TestD0828AC3_'
check "AC4: hygiene (no .luau in acceptance/, gofmt, go vet, sigguard, touched package tests)" hygiene

finish
