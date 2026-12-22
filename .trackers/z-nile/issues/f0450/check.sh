#!/usr/bin/env bash
# Acceptance checks for f0450. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0450 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0450"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 t log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" \( -name '*.luau' -o -name '*.spec.luau' \)) ]] || {
    echo "f0450 acceptance must hold no .luau files" >&2
    return 1
  }
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0450-ac${ac}.XXXXXX") || return 1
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
    echo "f0450 acceptance must hold no .luau files" >&2
    return 1
  }
  (
    source "$FENCE" && cd "$PWD/go" || exit 1
    local pkgs=(
      ./internal/trackerfmt
      ./internal/trackerindex
      ./internal/dispatch
      ./internal/cmd/deliveryutil
      ./internal/cmd/ready
      ./internal/cmd/trace
      ./internal/cmd/done
      ./internal/cmd/audit
      ./internal/cmd/dispatch
      ./internal/cmd/work
      ./internal/cmd/approve
      ./internal/cmd/land
      ./internal/cmd/query
      ./internal/cmd/trustfacts
    )
    local dirs=(
      internal/trackerfmt
      internal/trackerindex
      internal/dispatch
      internal/cmd/deliveryutil
      internal/cmd/ready
      internal/cmd/trace
      internal/cmd/done
      internal/cmd/audit
      internal/cmd/dispatch
      internal/cmd/work
      internal/cmd/approve
      internal/cmd/land
      internal/cmd/query
      internal/cmd/trustfacts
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

check "AC1: ready accepts Closes: commits on origin/main and refuses off-main, unresolvable, empty, duplicate, or malformed Closes:" gotest 1 ac1_ready_closes_test.go '^TestF0450AC1_'
check "AC2: ready refuses closing raft omitting member source commits while ignoring non-source and non-prefix commits" gotest 2 ac2_ready_coverage_test.go '^TestF0450AC2_'
check "AC3: trace and trace --check include Closes: source files, accept citations at stack head, and reject missing/untouched citations" gotest 3 ac3_trace_closes_test.go '^TestF0450AC3_'
check "AC4: trace --check rejects none code cells in a closing raft" gotest 4 ac4_trace_none_test.go '^TestF0450AC4_'
check "AC5: code-review and final-review briefs include the diff of every Closes: commit" gotest 5 ac5_briefs_test.go '^TestF0450AC5_'
check "AC6: done refuses closing raft unless latest code-review (when present/required) and final-review Read: lines list every Closes: commit" gotest 6 ac6_done_read_test.go '^TestF0450AC6_'
check "AC7: audit validates Split: symmetry for 2-way and 3-way splits and rejects asymmetric, missing, duplicate, or self splits" gotest 7 ac7_split_symmetry_test.go '^TestF0450AC7_'
check "AC8: audit checks pre-split Solution sentences appear once or on multiple tickets each with a quoting Scope decision line" gotest 8 ac8_split_sentences_test.go '^TestF0450AC8_'
check "AC9: G<n> moved to <id> preserves original guess line, omits from approval walk, and audit rejects missing target Open+Chose" gotest 9 ac9_moved_guess_test.go '^TestF0450AC9_'
check "AC10: done refuses closing raft holding a split ticket unless a Scope decision names every peer ticket id" gotest 10 ac10_done_split_test.go '^TestF0450AC10_'
check "AC11: hygiene (no .luau in acceptance/, gofmt, go vet, sigguard, touched package tests)" hygiene

finish
