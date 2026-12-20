#!/usr/bin/env bash
# Acceptance checks for f0663. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered Go tests: here before `./zn done`, promoted to its project's tests/acceptance/f0663 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0663"
GO="$ZN_ROOT/z-nile/go"
WORK="$ZN_ROOT/.cache/f0663/check-$$"
trap 'rm -rf "$WORK"' EXIT

goenv() { env GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off "$@"; }

# Build a scratch copy of z-nile/go with the sequestered acceptance tests in internal/f0663accept.
prepare() {
  [[ -x $WORK/zn ]] && return 0
  mkdir -p "$WORK" && cp -R "$GO" "$WORK/go" && mkdir -p "$WORK/go/internal/f0663accept" &&
    cp "$A"/*_test.go "$WORK/go/internal/f0663accept/" &&
    goenv go -C "$WORK/go" build -buildvcs=false -o "$WORK/zn" ./cmd/zn
}

# accept <pattern> <count>: every named TestAC* case ran and passed, none failed or skipped.
accept() {
  prepare || return 1
  local log="$WORK/${1//[^A-Za-z0-9]/_}.log" passed
  (cd "$WORK/go" && F0663_ROOT="$ZN_ROOT" F0663_ZN="$WORK/zn" goenv go test -count=1 -timeout 600s -v -run "$1" ./internal/f0663accept) >"$log" 2>&1
  local rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log")"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < $2)); then
    grep -E '^(=== RUN|--- |\s+\S+_test\.go:[0-9]+:|FAIL|ok )' "$log" | head -80
    echo "want $2 passing tests matching $1, got $passed (go test exit $rc)"
    return 1
  fi
}

hygiene() {
  local bad
  bad=$(gofmt -l "$GO/internal/dispatch" "$GO/internal/cmd/dispatch" "$GO/internal/cmd/board" "$GO/internal/cmd/work" "$A"/*.go) || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  goenv go -C "$GO" vet ./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/board ./internal/cmd/work || return 1
  goenv go -C "$GO" run ./cmd/sigguard . || return 1
  goenv go -C "$GO" test -count=1 ./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/board ./internal/cmd/work || return 1
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0663's acceptance holds Luau" >&2; return 1; }
}

check "AC1: pure dispatch awaiting outcome constants, formatters, stopFirst priority, nextRaft classification, and ranCode" accept '^TestAC1' 5
check "AC2: end-to-end zn dispatch and z-run awaiting-approval/awaiting-land, real-stop preservation, done flush, and dispatch status output" accept '^TestAC2' 5
check "AC3: board.ReadDispatch, work.ApplyDispatchOutcomes, work.Status, and zn work status display awaiting outcomes without masking questions.md" accept '^TestAC3' 2
check "AC4: dispatch.Prompt sentence stays inside c0633 single-line masked span and zz-execute/SKILL.md documents awaiting outcomes preserving pinned rules" accept '^TestAC4' 2
check "AC5: hygiene: gofmt, vet, sigguard, touched package tests, and zero Luau in acceptance" hygiene

finish
