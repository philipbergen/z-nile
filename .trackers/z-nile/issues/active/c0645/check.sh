#!/usr/bin/env bash
# Acceptance checks for c0645. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)

# An easy ticket (c0435): its one test is a Go test, written with the code, red first (owner ruling 2026-12-15:
# Go only). The test file is z-nile/go/internal/setup/finalreview_test.go. Runs go test for that package from
# z-nile/go, with its temporary files inside z-nile/.cache, and fails unless the named case ran and passed.
finalreview() {
  local t log rc=0
  mkdir -p "$PWD/.cache" || return 1
  t=$(mktemp -d "$PWD/.cache/c0645-gotest.XXXXXX") || return 1
  log="$t/go.log"
  (cd go && TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    go test -count=1 -timeout 300s -v -run '^TestC0645FinalReviewCarbon$' ./internal/setup) >"$log" 2>&1 || rc=$?
  cat "$log"
  grep -q -- "^--- PASS: TestC0645FinalReviewCarbon " "$log" || {
    echo "TestC0645FinalReviewCarbon did not run and pass" >&2
    rc=1
  }
  rm -rf "$t"
  return "$rc"
}

check "AC1: z-nile/go/internal/setup/finalreview_test.go: final review resolves to agy's gemini-4-carbon ids at every risk level, and no other model" \
  finalreview

finish
