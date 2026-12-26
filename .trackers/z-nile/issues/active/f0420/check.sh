#!/usr/bin/env bash
# Acceptance checks for f0420. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0420 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0420"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

BUILD_TMP=""
ZN_BIN=""
ZNLIVE_BIN=""
cleanup_build() {
  [[ -n $BUILD_TMP && -d $BUILD_TMP ]] && rm -rf "$BUILD_TMP"
}
trap cleanup_build EXIT

ensure_bins() {
  if [[ -n $ZN_BIN && -x $ZN_BIN && -n $ZNLIVE_BIN && -x $ZNLIVE_BIN ]]; then
    return 0
  fi
  local cache
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  BUILD_TMP=$(mktemp -d "$PWD/.cache/f0420-bin.XXXXXX") || return 1
  ZN_BIN="$BUILD_TMP/zn"
  ZNLIVE_BIN="$BUILD_TMP/znlive"
  (cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$BUILD_TMP" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go build -o "$ZN_BIN" ./cmd/zn && GOCACHE="$cache" TMPDIR="$BUILD_TMP" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false go build -o "$ZNLIVE_BIN" ./cmd/znlive)
}

if [[ -z ${AC_LIST:-} ]]; then
  ensure_bins || exit 1
fi

gotest() {
  local ac=$1 want=$2 cache tmp log rc unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  cache=$(go_cache) || return 1
  tmp=$(mktemp -d "$PWD/.cache/f0420-ac${ac}.XXXXXX") || return 1
  log="$tmp/test.log"
  (source "$FENCE" && cd "$PWD/go" && GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false F0420_ZN="$ZN_BIN" F0420_ZNLIVE="$ZNLIVE_BIN" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/delta_test.go" "$A/workers_live_test.go") >"$log" 2>&1
  rc=$?
  local name=${want#^}
  name=${name%\$}
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |\$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -rf "$tmp"
    return 1
  fi
  rm -rf "$tmp"
}

check "AC1: raft-plan --closure bundles only the named ticket's dependency/coupled closure and never pulls in unrelated prepared tickets" \
  gotest 1 '^TestAC1_ClosureOnlyBundling$'
check "AC2: ready R --on A --on D records On: A D, builds a merged R/base commit, and start cuts layer 1 from it" \
  gotest 2 '^TestAC2_MultiBaseReadyAndStart$'
check "AC3: conflicting bases or more than 3 bases are refused at ready, naming both rafts and leaving origin/main unchanged" \
  gotest 3 '^TestAC3_MultiBaseConflictAndCapRefused$'
check "AC4: advancing a base triggers restack on R, restack replays layer 1 onto the rebuilt base, and done refuses until both bases land" \
  gotest 4 '^TestAC4_MultiBaseRestackAndDoneOrder$'
check "AC5: work next --cli none returns only mechanical actions and never model activities" \
  gotest 5 '^TestAC5_CLINoneMechanicalOnly$'
check "AC6: work release refuses dirty tracked files and unpushed commits naming each, and succeeds once clean and pushed" \
  gotest 6 '^TestAC6_WorkReleaseRefusesDirtyAndUnpushed$'
check "AC7: [workers] gate_slots caps concurrent gating claims via --limit passed to znlive claim" \
  gotest 7 '^TestAC7_GateSlotsLimitPassedToClaim$'
check "AC8: unnamed work next respects live claim holders and reports the holder instead of handing out the held unit" \
  gotest 8 '^TestAC8_LiveHolderAndSameModelPreference$'
check "AC9: work wait exits 75 after --timeout and wakes within 1.5s on a relevant release" \
  gotest 9 '^TestAC9_WorkWaitTimeoutAndWake$'
check "AC10: work run --cli <stand-in> --once runs one activity with ZN_WORKER set and prints a summary" \
  gotest 10 '^TestAC10_WorkRunOnce$'
check "AC11: ready writes Host: <name> and a ready commit naming another host is shown held on <host> and never claimed" \
  gotest 11 '^TestAC11_HostTrailerRefusesOtherHost$'
check "AC40: a session that runs work next is registered in the live layer with its CLI, its pid, its account label and what it can deliver" \
  gotest 40 '^TestAC40_WorkerRegistersOnceWithIdentityAndAccount$'
check "AC41: every work next beats the heartbeat and the unit and activity it was given are the worker's claim" \
  gotest 41 '^TestAC41_WorkNextBeatsAndClaimsAction$'
check "AC42: two workers at once do not double-claim a held unit and the second is told who holds it" \
  gotest 42 '^TestAC42_TwoWorkersDoNotDoubleClaimHeldUnit$'
check "AC43: a worker's previous claim is released before claiming its next action" \
  gotest 43 '^TestAC43_ClaimEndsOnNextActionAndStop$'
check "AC44: with the layer off, absent or refusing the output and exit code match and a refusing layer is called once" \
  gotest 44 '^TestAC44_LayerOffAbsentOrRefusingMatchesPlain$'
check "AC45: an unsafe ZN_ACCOUNT label is not sent and a bounded check run creates no default state folder" \
  gotest 45 '^TestAC45_UnsafeAccountNotSent$'
check "AC46: workerlive.go reads no credential, token, email or CLI config, and only allowed env vars" \
  gotest 46 '^TestAC46_WorkerLiveReadsNoCredentials$'

finish
