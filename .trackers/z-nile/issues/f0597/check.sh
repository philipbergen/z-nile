#!/usr/bin/env bash
# Acceptance checks for f0597. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0597 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0597"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0597-${name}.XXXXXX") || return 1
  if [[ $name == ac6 ]]; then
    local unfmt
    unfmt=$(gofmt -l "$A/plan_acceptance_test.go") || { rm -rf "$t"; return 1; }
    if [[ -n $unfmt ]]; then
      echo "gofmt needed: $unfmt" >&2
      rm -rf "$t"
      return 1
    fi
  fi
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/plan_acceptance_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: zn plan manages plans/<tributary>.toml with set, add, remove, move, and show and refuses invalid inputs" run_ac ac1 '^TestAC1_PlanCLI$'
check "AC2: zn plan check and audit fail on unknown IDs, undefined tributaries, and schema errors while skipping done and closed IDs" run_ac ac2 '^TestAC2_PlanCheckAndAudit$'
check "AC3: work next and board Flow share tributaryplan.Rank ordering with plan order first and bands-then-unblocking fallback" run_ac ac3 '^TestAC3_WorkAndBoardParity$'
check "AC4: work next applies CLI capability filtering while board does not, so work next matches the board's first CLI-eligible unit" run_ac ac4 '^TestAC4_CLICapabilityFilter$'
check "AC5: dispatch <tributary> --dry-run picks the same unit as work next without creating dispatch state" run_ac ac5 '^TestAC5_DispatchThemePick$'
check "AC6: plan command is registered sorted in nativeGoCommands, publish.ValidateChanges fails closed on nil ValidatePlan, and tributaryplan, publish, and plan packages pass gofmt, go vet, and go test" run_ac ac6 '^TestAC6_RegistrationAndPublishGuard$'

finish
