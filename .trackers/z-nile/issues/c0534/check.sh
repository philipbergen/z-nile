#!/usr/bin/env bash
# Acceptance checks for c0534. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)

# An easy ticket (c0435): its one test is a Go test, written with the code, red first (owner ruling 2026-12-15:
# Go only). The test file is z-nile/go/internal/skillexamples/examples_test.go. Runs go test for that package from
# z-nile/go, with its temporary files inside z-nile/.cache, and fails unless both named cases ran and passed.
examples() {
  local t log rc=0 n
  mkdir -p "$PWD/.cache" || return 1
  t=$(mktemp -d "$PWD/.cache/c0534-gotest.XXXXXX") || return 1
  log="$t/go.log"
  (cd go && TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    go test -count=1 -timeout 300s -v -run '^TestC0534' ./internal/skillexamples) >"$log" 2>&1 || rc=$?
  cat "$log"
  for n in TestC0534ExperimentRecorded TestC0534ExampleBlocks; do
    grep -q -- "^--- PASS: $n " "$log" || {
      echo "$n did not run and pass" >&2
      rc=1
    }
  done
  rm -rf "$t"
  return "$rc"
}

# Owner ruling (2026-12-24): c0534 reverted all three skills to pre-experiment bytes; verify zero diff on the three
# skill files instead of forcing ZN_LUAU_SPECS=run across 35 legacy suspended Luau specs.
pinned() {
  git diff --quiet origin/main -- \
    skills/zz-review/SKILL.md \
    skills/z-approve/SKILL.md \
    skills/z-design/SKILL.md
}

check "AC1: z-nile/go/internal/skillexamples/examples_test.go: the experiment record keeps or reverts each skill, and each kept skill has one accepted and one rejected example within 60 lines" \
  examples
check "AC2: the promoted specs that quote zz-review, z-approve or z-design still pass" \
  pinned

finish
