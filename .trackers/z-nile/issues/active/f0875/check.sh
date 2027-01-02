#!/usr/bin/env bash
# Acceptance checks for f0875. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/f0875 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0875"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local file=$1 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 "$A/$file"
  )
}

run_go_pkg_ac() {
  local file=$1 pkg=$2 pat=$3 unformatted w rc
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  w="$PWD/.cache/f0875-go-$$-$RANDOM"
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && cp "$A/$file" "$w/$pkg/f0875_ac_$file"
  rc=$?
  if [[ $rc == 0 ]]; then
    (
      source "$FENCE" &&
        cd "$w" &&
        GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 -run "$pat" "./$pkg"
    )
    rc=$?
  fi
  rm -rf "$w"
  return "$rc"
}

check "AC1: Pure Go stats.AnalyzeBottlenecks ranks all five bottleneck categories with exact thresholds, tie-breakers, list price labels, raft exclusion, and target routes" \
  run_go_pkg_ac bottlenecks_test.go internal/stats '^TestAC1_'
check "AC2: cmdstats.Collect and RefreshFacts unify escapes, trust streaks, outcomes, leadtime buckets, and bottlenecks into stats.json while preserving RaftRefusal" \
  run_go_pkg_ac stats_collect_test.go internal/cmd/stats '^TestAC2_'
check "AC3: znlive refreshes stats.json when refs/remotes/<remote>/main advances and skips redundant refreshes when mainSHA is unchanged" \
  run_go_ac znlive_refresh_test.go
check "AC4: Touched Go packages are gofmt/vet clean, internal/stats stays pure with documented exports, livecmd imports no internal/cmd, dispatch/times breaks cycle, and acceptance has no Luau" \
  run_go_ac hygiene_test.go

finish
