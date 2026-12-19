#!/usr/bin/env bash
# Acceptance checks for f0504. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)

# An easy ticket (c0435): its one test is written with the code, red first, in z-nile's Go module (Go only, owner ruling
# 2026-12-15). Runs go test for that file's package from z-nile/go, with its temporary files inside z-nile/.cache, and
# fails unless the file exists and each of its three named cases ran and passed (a skip or a missing case is a failure).
choices() {
  local f=go/internal/dispatch/choiceprompts_test.go t log rc=0 n
  [[ -f $f ]] || {
    echo "no $f: the test is written with the code" >&2
    return 1
  }
  mkdir -p "$PWD/.cache" || return 1
  t=$(mktemp -d "$PWD/.cache/f0504-gotest.XXXXXX") || return 1
  log="$t/go.log"
  (cd go && TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    go test -count=1 -timeout 300s -v -run '^TestF0504' ./internal/dispatch) >"$log" 2>&1 || rc=$?
  cat "$log"
  for n in TestF0504ZzRulesHasChoicePrompts TestF0504SkillsNameChoicePrompts TestF0504QuestionsInstructionNamesChoicePrompts; do
    grep -q -- "^--- PASS: $n " "$log" || {
      echo "$n did not run and pass" >&2
      rc=1
    }
  done
  rm -rf "$t"
  return "$rc"
}

check "AC1: z-nile/go/internal/dispatch/choiceprompts_test.go: zz-rules has ## Choice prompts, and z-work, z-design, z-raft, zz-execute, z-approve and the questions.md instruction of the dispatch prompt each name it" \
  choices

finish
