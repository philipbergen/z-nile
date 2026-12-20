#!/usr/bin/env bash
# Acceptance checks for c0152. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0152 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0152"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0152-gotest.XXXXXX") || return 1
  (cd go && TMPDIR="$t" GOTELEMETRY=off go test -count=1 -timeout 300s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0152's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  (
    cd go || exit 1
    [[ -d internal/cmd/mergeready ]] || { echo "missing internal/cmd/mergeready" >&2; exit 1; }
    [[ -z $(gofmt -l internal/cmd/mergeready cmd/zn internal/cmd/gostatus) ]] || {
      echo "gofmt -l is not empty" >&2
      exit 1
    }
    [[ $(go list -f '{{join .Imports "\n"}}' ./internal/cmd/mergeready | grep -cx 'znile/internal/trackerstate') -eq 1 ]] || {
      echo "internal/cmd/mergeready must import znile/internal/trackerstate" >&2
      exit 1
    }
    GOTELEMETRY=off go vet ./internal/cmd/mergeready ./cmd/zn ./internal/cmd/gostatus &&
      GOTELEMETRY=off go test -count=1 -timeout 300s ./internal/cmd/mergeready ./cmd/zn ./internal/cmd/gostatus ./internal/modtest
  )
}

check "AC1: merge-ready exits 0 for unchanged or tracker-only disjoint main and makes zero gh calls offline" \
  accept -run '^TestAC1_' "$A/fixture_test.go" "$A/merge_ready_test.go"
check "AC2: merge-ready exits 1 naming the commit or path for non-tracker or overlapping main changes" \
  accept -run '^TestAC2_' "$A/fixture_test.go" "$A/merge_ready_test.go"
check "AC3: merge-ready fails closed on PR lookup, head/base, rewritten main, registry, and usage errors" \
  accept -run '^TestAC3_' "$A/fixture_test.go" "$A/merge_ready_test.go"
check "AC4: zz-rules and zz-execute document the tracker-only moving-main exception without breaking c0172/c0239 pins" \
  accept "$A/fixture_test.go" "$A/docs_test.go"
check "AC5: mergeready reuses trackerstate, passes gofmt/vet/tests (89 commands), and acceptance/ has no .luau files" \
  hygiene

finish
