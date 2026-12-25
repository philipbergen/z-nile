#!/usr/bin/env bash
# Acceptance checks for c0166. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0166"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t bad rc=0
  bad=$(gofmt -l "$A/relevant_lessons_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0166-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/relevant_lessons_test.go"
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestAC' "$t.out"; then
    echo "no TestAC case ran" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

check "AC1: --for, --diff, --paths, and --mode select relevant lessons via paths: and lesson-areas.md" \
  run_ac ac1 '^TestAC1_RelevantLessonSelection$'
check "AC2: lessons --check validates paths:, area table, unlisted tags, reachability, and concrete check questions" \
  run_ac ac2 '^TestAC2_LessonsCheckActionableAndReachable$'
check "AC3: --stale enforces check rewrite on recurrence, --rounds checks configured max with grouped prompt notes, and metrics reports both" \
  run_ac ac3 '^TestAC3_StaleRecurrenceMaxRoundsAndMetrics$'
check "AC4: skills and check.sh wire filtered selector, --stale, and --rounds while keeping c0111/c0458 pins green" \
  run_ac ac4 '^TestAC4_SkillsAndCheckShWiring$'

finish
