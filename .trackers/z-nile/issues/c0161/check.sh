#!/usr/bin/env bash
# Acceptance checks for c0161. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0161 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0161"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t bad rc=0
  bad=$(gofmt -l "$A/designrecord_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0161-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/designrecord_test.go"
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestAC' "$t.out"; then
    echo "no TestAC case ran" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

check "AC1: ./zn design-record prints a 12-hex worktree record ignoring process fields and auxiliary files, and refuses non-issues and main checkout without a stage" \
  run_ac ac1 '^TestAC1_DesignRecordHashAndRefusals$'
check "AC2: ./zn status <id> prepared enforces approving hash-quoted review for defect closures, risk: risky, and any reviewed issue while allowing unreviewed easy/normal issues" \
  run_ac ac2 '^TestAC2_StatusPreparedPolicyAndQuoteRules$'
check "AC3: a raft's carried move checks every preparing member's own folder and skips prepared members and the raft itself" \
  run_ac ac3 '^TestAC3_RaftCarriedMoveMembersOnly$'
check "AC4: new raft, fold, recombine, ready, and raft-plan enforce the quoted design record on origin/main and exempt unquoted issues" \
  run_ac ac4 '^TestAC4_CheckAtNextReadAndRaftPlan$'
check "AC5: renumber re-records matching Design record quotes (dirty trees and non-renamed issues) before grouped: hashes" \
  run_ac ac5 '^TestAC5_KeepRecordsBeforeGrouped$'
check "AC6: the six skills document design-record, closure/risky policy with zero-round defaults, quote rules, and rafted-member recovery" \
  run_ac ac6 '^TestAC6_SkillsDocumentPolicyAndRecovery$'

finish
