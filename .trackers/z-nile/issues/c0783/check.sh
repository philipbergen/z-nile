#!/usr/bin/env bash
# Acceptance checks for c0783. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
FENCE="$PWD/lib/fence.sh"

run_ac1() {
  local work="$ZN_ROOT/.cache/c0783-f0663-$$"
  trap 'rm -rf "$work"' RETURN
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0713_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s "$PWD/../tests/acceptance/c0713/negation_test.go") &&
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestAC3_DocsTemplatesAndLessonsAgree$' "$PWD/../tests/acceptance/d0295/order_test.go") &&
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off \
    pickman_signal_jail -- go test -count=1 -timeout 120s "$PWD/../tests/acceptance/f0339/docs_and_template_test.go") &&
  (source "$FENCE" && mkdir -p "$work" && cp -R "$PWD/go" "$work/go" && mkdir -p "$work/go/internal/f0663accept" &&
    cp "$PWD/tests/acceptance/f0663/finish_status_test.go" "$work/go/internal/f0663accept/" &&
    cd "$work/go" && GOTELEMETRY=off F0663_ROOT="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestAC4ZzExecuteSkillGuidance$' ./internal/f0663accept) &&
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0744_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestF0744AC3_SkillsDocumentWalkthrough$' "$PWD/../tests/acceptance/f0744/decisions_test.go")
}

check "AC1: go test ./tests/acceptance/c0713 ./tests/acceptance/d0295 ./tests/acceptance/f0339 ./tests/acceptance/f0663 ./tests/acceptance/f0744" run_ac1

finish
