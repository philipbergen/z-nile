#!/usr/bin/env bash
# Acceptance checks for c0394. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0394 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0394"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

check_fmt_and_no_luau() {
  local fmt
  fmt=$(gofmt -l "$A") || return 1
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "c0394 acceptance must hold no .luau files"
    return 1
  fi
}

run_pkg_test() {
  local name="$1" pkg="$2" file="$3" run_re="$4" pass_name cache t log rc=0
  pass_name="${run_re#^}"
  pass_name="${pass_name%\$}"
  check_fmt_and_no_luau || return 1
  if [[ ! -d "$PWD/go/$pkg" ]]; then
    echo "missing package z-nile/go/$pkg"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  t=$(mktemp -d "$PWD/.cache/c0394-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  mkdir -p "$t/go" "$t/tmp"
  cp -R "$PWD/go/." "$t/go/"
  cp "$A/$file" "$t/go/$pkg/c0394_${file}"
  (
    source "$FENCE" &&
      cd "$t/go" &&
      GOCACHE="$cache" TMPDIR="$t/tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 180s -v -run "$run_re" "./$pkg"
  ) >"$log" 2>&1 || rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${pass_name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
}

run_ac() {
  local name="$1" run_re="$2" pass_name cache t log rc=0
  pass_name="${run_re#^}"
  pass_name="${pass_name%\$}"
  check_fmt_and_no_luau || return 1
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  t=$(mktemp -d "$PWD/.cache/c0394-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/c0394_test.go"
  ) >"$log" 2>&1 || rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${pass_name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
}

run_ac11() {
  run_pkg_test ac11pkg internal/trackerfmt answers_test.go '^TestAC11_AnswerChecks$' &&
    run_ac ac11 '^TestAC11_ReviewAnswers$'
}

run_ac15() {
  run_pkg_test ac15 internal/cmd/idea idea_test.go '^TestAC15_ChallengePromptZnileRule$' &&
    run_ac ac15doc '^TestAC15_ZnileDocsAndLessonStaging$'
}

check "AC1: internal/added places added issues in raft order, names the first waiting member and member below it, and refuses unknown waits: and invalid, self or cyclic before:" \
  run_pkg_test ac1 internal/added added_test.go '^TestAC1_AddedOrderAndValidation$'
check "AC2: ./zn new issue --raft --wait --found [--before] publishes the active added issue and raft issues: line in one commit, leaves the layer clean, prints tell-the-user, and refuses invalid flags" \
  run_ac ac2 '^TestAC2_NewIssueRaftWait$'
check "AC3: adding an issue in front keeps existing layer branches and PRs unchanged, stack prints the new order, and work next, list and board show it waiting with found:" \
  run_ac ac3 '^TestAC3_OrderBranchAndVisibility$'
check "AC4: ./zn done lands nothing while an issue waits in front of every complete layer, and names the blocker" \
  run_ac ac4 '^TestAC4_DoneRefusesWaitingFront$'
check "AC5: after approve, an in-front issue opens with the next free layer number, the parked layer restacks cleanly staying reviewed, worktree checks out the last member's layer, and upper layers survive lower landings" \
  run_ac ac5 '^TestAC5_ApproveInFrontAndSurvivingUpperLayer$'
check "AC6: ./zn done with no --through lands through the member below the first waiting one, keeps the raft and waiting issue active with audit green, and refuses --through at or above a waiting member" \
  run_ac ac6 '^TestAC6_DoneDefaultThroughAndAudit$'
check "AC7: ./zn work next gives wait with approve and reject commands when only a waiting member remains" \
  run_ac ac7 '^TestAC7_WorkNextWait$'
check "AC8: after approve, the last added issue starts on origin/main and done lands it and moves the raft to done/" \
  run_ac ac8 '^TestAC8_ApproveLastAndLandWhole$'
check "AC9: ./zn reject removes a waiting issue in one published commit only with a not-worth-doing lesson, re-points followers, unblocks behind, moves empty raft to done/, and stop keeps waiting members" \
  run_ac ac9 '^TestAC9_RejectAndStop$'
check "AC10: a raft with no added issue lands whole exactly as before" \
  run_ac ac10 '^TestAC10_NoAddedIssueLandsWhole$'
check "AC11: review answers accept dropped (medium/low + not-worth-doing lesson) and added (high in front or ruled), across code, final and design refutes, and keep deferred as legacy" \
  run_ac11
check "AC12: ./zn new issue --with --found creates a bound issue in its parent's project with idea: finding that prepares without challenge, rafts/folds/unfolds/recombines together, and skips ready's approval check" \
  run_ac ac12 '^TestAC12_BoundIssueAtDesign$'
check "AC13: zz-rules has Findings with the four ends, 50-line threshold and placement rule and no Emergent issues section; no skill/AGENTS/README sends findings or lessons to backlog; zz-execute has Added comment and report lines" \
  run_ac ac13 '^TestAC13_SkillsAndFindingsRule$'
check "AC14: zz-rules Lessons and AGENTS.md say every lead writes lessons directly with no lesson-<slug> capture, and every skill delegates or matches" \
  run_ac ac14 '^TestAC14_LessonsEveryLeadRule$'
check "AC15: z-idea states the z-nile ticket rule, ChallengePromptFor applies it only to z-nile non-finding issues, and lessons --check accepts not-worth-doing lessons" \
  run_ac15
check "AC16: ./zn --help lists --wait, --before, --found, --with and reject" \
  run_ac ac16 '^TestAC16_UsageListsNewFlagsAndReject$'

finish
