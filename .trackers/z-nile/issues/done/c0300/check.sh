#!/usr/bin/env bash
# Acceptance checks for c0300. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0300 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0300"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t log rc=0 passed
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0300-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/restack_test.go"
  ) >"$log" 2>&1 || rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log" || true)"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < 1)); then
    cat "$log"
    echo "want 1 passing test matching $run_re, got $passed (go test exit $rc)"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
  return 0
}

check_ac5() {
  local fmt
  fmt=$(gofmt -l "$A") || return 1
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    return 1
  fi
  run_ac ac5 '^TestAC5_RestatedRulesMatchContract$'
}

check "AC1: a restack of an unfinished layer keeps one commit for each commit it held (its unpushed ones too), same subject, same change, same order, on the new main, and pushes that" run_ac ac1 '^TestAC1_RestackKeepsEveryCommitOfUnfinishedLayer$'
check "AC2: a layer whose commit would lose its change, or whose local and origin copies diverged, is refused with its branch and remote unchanged, and the refusal says what to do" run_ac ac2 '^TestAC2_RestackRefusesEmptyOrDivergedLayerUnchanged$'
check "AC3: a restack whose check is red, or that is killed during its check, leaves neither the layer branch nor its remote on a commit set missing a commit, and the next restack finishes the layer with no hand repair" run_ac ac3 '^TestAC3_RestackInterruptedOrRedNeverMissingCommit$'
check "AC4: finish on a layer only behind main names ./zn restack, which moves the layer onto main with no hand rebase, and finish then succeeds" run_ac ac4 '^TestAC4_FinishNamesRestackWhichUnblocksFinish$'
check "AC5: the usage text, the restack package comment and zz-rules state the rule" check_ac5

finish
