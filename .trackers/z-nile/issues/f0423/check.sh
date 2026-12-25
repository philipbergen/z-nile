#!/usr/bin/env bash
# Acceptance checks for f0423. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0423 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0423"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local pat=$1 p unformatted log rc
  p="${pat#^}"
  p="${p%\$}"
  unformatted=$(gofmt -l "$A") && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  [[ -z $(find "$A" -name '*.luau') ]] || {
    echo "f0423 acceptance must hold no .luau files"
    return 1
  }
  log=$(mktemp "${TMPDIR:-/tmp}/f0423-go.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off ZN_ROOT="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 240s -run "$pat" "$A/f0423_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${p}( |\$)" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

check "AC1: approve <tributary> --queue lists matching waiting tickets and refuses unknown names" run_go_ac "^TestF0423AC1_TributaryScope$"
check "AC2: rework --lessons writes step-mapped lessons, harvest notes, and --into notes idempotently" run_go_ac "^TestF0423AC2_ReworkLessons$"
check "AC3: lessons --check exempts ruled lessons from 2-item staging and done refuses missing harvest notes" run_go_ac "^TestF0423AC3_RuledStagingAndDone$"
check "AC4: guess and approve brief.md show up to 3 matching ruled lessons" run_go_ac "^TestF0423AC4_RuledLessonHints$"
check "AC5: work next pauses before final-review for unapproved guesses while keeping zero-guess post-code timing" run_go_ac "^TestF0423AC5_PreFinalReviewGuessWait$"
check "AC6: brief.md includes mockup/index.html when present and skills document mockups, ruled lessons, and assumptions" run_go_ac "^TestF0423AC6_MockupBriefAndSkills$"

finish
