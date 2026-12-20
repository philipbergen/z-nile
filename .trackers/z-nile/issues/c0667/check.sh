#!/usr/bin/env bash
# Acceptance checks for c0667. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0667 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0667"
FENCE="$PWD/lib/fence.sh"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0667-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 120s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

hygiene() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0667's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  (
    cd go || exit 1
    [[ -z $(gofmt -l internal/cmd/lessons) ]] || {
      echo "gofmt -l internal/cmd/lessons is not empty" >&2
      exit 1
    }
    # shellcheck source=/dev/null
    source "$FENCE" || exit 1
    local t listed rc=0
    mkdir -p "$PWD/../.cache" && t=$(mktemp -d "$PWD/../.cache/c0667-hygiene.XXXXXX") || exit 1
    listed=$(TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -list '.*' ./internal/cmd/lessons) || {
      rm -rf "$t"
      exit 1
    }
    grep -qx 'TestQuestionsEscapeHarvest' <<<"$listed" || {
      echo "go test -list does not name TestQuestionsEscapeHarvest" >&2
      rm -rf "$t"
      exit 1
    }
    GOTELEMETRY=off go vet ./internal/cmd/lessons/... &&
      TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 120s ./internal/cmd/lessons/... || rc=1
    rm -rf "$t"
    exit $rc
  )
}

check "AC1: lessons.ParseHarvest parses questions.md Q<n> entries, sorts them numerically in Sources, ignores them in Uncovered, flags ungrouped ones in Unattributed, and rejects mismatches and duplicates" \
  accept "$A/question_escape_test.go" -run '^TestC0667ParseAndIndexing$'
check "AC2: lessons.Check validates questions.md Q<n> without a committed questions.md file, enforces host/none/design-step/ungrouped rules, and supports recurs on questions.md entries" \
  accept "$A/question_escape_test.go" -run '^TestC0667CheckValidation$'
check "AC3: zz-execute and zz-rules document Escape attribution values, awaiting-approval/awaiting-land exclusion, and harvest.md questions.md Q<n> format" \
  accept "$A/question_escape_test.go" -run '^TestC0667SkillWording$'
check "AC4: no .luau in acceptance, gofmt and go vet clean on internal/cmd/lessons, and TestQuestionsEscapeHarvest listed and passing" \
  hygiene

finish
