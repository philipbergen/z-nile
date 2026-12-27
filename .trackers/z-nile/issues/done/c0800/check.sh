#!/usr/bin/env bash
# Acceptance checks for c0800. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0800 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0800"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t bad rc=0
  bad=$(gofmt -l "$A/bracket_and_author_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0800-${name}.XXXXXX") || return 1
  # Overlay into internal/cmd/deliveryutil so Go allows importing internal/cmd/guardutil and internal/cmd/deliveryutil without writing the module.
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/cmd/deliveryutil/c0800_bracket_and_author_test.go" "$A/bracket_and_author_test.go" >"$t/overlay.json"
  (
    source "$PWD/lib/fence.sh" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
        pickman_signal_jail -- go test -count=1 -timeout 120s -v -overlay "$t/overlay.json" -run "$run_re" ./internal/cmd/deliveryutil
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && { ! grep -q -- '^--- PASS: TestAC' "$t.out" || grep -q -- '^--- SKIP:' "$t.out"; }; then
    echo "expected TestAC pass with no skips" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

run_pkg_tests() {
  local cache t rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0800-pkgs.XXXXXX") || return 1
  (
    source "$PWD/lib/fence.sh" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 -timeout 120s ./internal/cmd/guardutil ./internal/cmd/deliveryutil
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  rm -rf "$t" "$t.out"
  return "$rc"
}

check "AC1: guardutil.IdentityOf and guardutil.SameModel strip exactly one trailing bracket context marker before -fast and effort" \
  run_ac ac1 '^TestAC1_IdentityOfAndSameModelBracketMarker$'
check "AC2: guardutil.IsModelID and deliveryutil.IsModelID accept at most one trailing bracket context marker" \
  run_ac ac2 '^TestAC2_IsModelIDSingleTrailingBracket$'
check "AC3: legacy [roles.*] author comparisons in guardutil match model identity without effort or one trailing bracket marker" \
  run_ac ac3 '^TestAC3_LegacyRolesAuthorMatchesWithoutEffort$'
check "AC4: guardutil and deliveryutil Go unit test suites pass cleanly" \
  run_pkg_tests

finish
