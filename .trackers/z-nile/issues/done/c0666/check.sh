#!/usr/bin/env bash
# Acceptance checks for c0666. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)

# An easy ticket (c0435): its one test is written with the code, red first, in z-nile's Go module (Go only).
# Runs go test for that package from z-nile/go, with temporary files inside z-nile/.cache, and fails unless
# both named cases ran and passed and z-work.md still matches z-work/SKILL.md (a skip or missing case fails).
review_rounds() {
  local f=go/internal/reviewrounds/delta_only_test.go t log rc=0 n
  [[ -f $f ]] || {
    echo "no $f: the test is written with the code" >&2
    return 1
  }
  mkdir -p "$PWD/.cache" || return 1
  t=$(mktemp -d "$PWD/.cache/c0666-gotest.XXXXXX") || return 1
  log="$t/go.log"
  (cd go && TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    go test -count=1 -timeout 300s -v -run '^TestC0666' ./internal/reviewrounds) >"$log" 2>&1 || rc=$?
  (cd go && TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    go test -count=1 -timeout 300s -v -run '^TestDefaultWorkSkill$' ./internal/cmd/work) >>"$log" 2>&1 || rc=$?
  cat "$log"
  for n in TestC0666NormalTicketsDefaultToZeroDesignReviewRounds TestC0666RoundTwoPlusIsStrictlyDeltaOnly TestDefaultWorkSkill; do
    grep -q -- "^--- PASS: $n " "$log" || {
      echo "$n did not run and pass" >&2
      rc=1
    }
  done
  rm -rf "$t"
  return "$rc"
}

check "AC1: z-nile/go/internal/reviewrounds/delta_only_test.go: z-design and z-work reinforce 0 design-review rounds for normal tickets (keeping risky mandatory), z-work.md matches z-work/SKILL.md, and zz-review enforces strictly delta-only Round 2+ (keeping high correctness/security defects)" \
  review_rounds

finish
