#!/usr/bin/env bash
# Acceptance checks for d0814. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0814 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0814"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t bad rc=0
  bad=$(gofmt -l "$A/batch_explainer_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/d0814-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        D0814_GO_DIR="$PWD" ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/batch_explainer_test.go"
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestD0814AC' "$t.out"; then
    echo "no TestD0814AC case ran" >&2
    rc=1
  fi
  if [[ $rc == 0 ]] && grep -qE -- '--- (FAIL|SKIP): ' "$t.out"; then
    echo "unexpected FAIL or SKIP in test output" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

check "AC1: multi-ID zn approve opens and prompts validated explainers in input order with unchanged single-ID behavior" \
  run_ac ac1 '^TestD0814AC1_BatchOpensAndPromptsInOrder$'
check "AC2: missing, invalid, or dirty explainers refuse before opening; n/EOF/non-yes refuse per ticket; opener failure warns and proceeds" \
  run_ac ac2 '^TestD0814AC2_BatchExplainerGatesAndPartialFailure$'
check "AC3: TOCTOU contract drift while an explainer page is open refuses the drifted ticket without blocking siblings" \
  run_ac ac3 '^TestD0814AC3_BatchTOCTOURefusesDriftedContract$'
check "AC4: mixed destinations batch 1 commit/push per destination in input order; --publish and digest --apply emit no per-ticket explainer prompts" \
  run_ac ac4 '^TestD0814AC4_BatchDestinationsAndPreconfirmedFlows$'

finish
