#!/usr/bin/env bash
# Acceptance checks for f0600. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0600 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0600"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0600-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        go test -count=1 -timeout 300s -v -run "$run_re" "$A/budget_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: z-nile/budgets.toml is read strictly from origin/main, missing imposes no limits, and malformed config fails closed" run_ac ac1 '^TestAC1_ConfigOriginAndFailClosed$'
check "AC2: refs/zn/state/budget stores validated append-only TSV rows, syncs across clones off main, and sums weekly/monthly periods" run_ac ac2 '^TestAC2_LedgerPeriodsAndMultiCloneSync$'
check "AC3: spent envelope blocks new starts across ready/work/dispatch while draining active runs and requiring reviewed_period for next period" run_ac ac3 '^TestAC3_SoftWallDrainAndReviewGate$'
check "AC4: request-time USD hard cap kills runaway fake CLI with budget-cap without double-counting repeated blocks and records ledger spend" run_ac ac4 '^TestAC4_HardCapRequestTimeKillAndIsolation$'
check "AC5: dispatch fails closed before launch for non-request-metered runtimes (cursor-cli, kimi-cli) and unpriced models under hard_cap_usd > 0" run_ac ac5 '^TestAC5_FailClosedUnmeteredRuntimeAndUnpricedModel$'
check "AC6: board omits budgets when unconfigured, shows optional 85% warning controlled by board_warning, and shows review badge when spent" run_ac ac6 '^TestAC6_OptionalBoardWarningAndReviewBadge$'
check "AC7: nativeGoCommands registers budget sorted and duplicate-free and TestNativeGoCommands passes" run_ac ac7 '^TestAC7_CLIHygieneAndUnconfiguredNonRegression$'

finish
