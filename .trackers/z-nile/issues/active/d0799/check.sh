#!/usr/bin/env bash
# Acceptance checks for d0799. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0799 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0799"
FENCE="$PWD/lib/fence.sh"

_D0799_BUILD_DIR=""
_D0799_BUILD_RC=0
_D0799_BUILD_LOG=""
trap '[[ -z $_D0799_BUILD_DIR ]] || rm -rf "$_D0799_BUILD_DIR"' EXIT

if [[ -z ${AC_LIST:-} ]]; then
  _D0799_BUILD_DIR=$(mktemp -d "${TMPDIR:-/tmp}/d0799-zn.XXXXXX") || {
    _D0799_BUILD_RC=1
  }
  if ((_D0799_BUILD_RC == 0)); then
    export D0799_ZN_BIN="$_D0799_BUILD_DIR/zn"
    _D0799_BUILD_LOG="$_D0799_BUILD_DIR/build.log"
    (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go build -o "$D0799_ZN_BIN" ./cmd/zn) >"$_D0799_BUILD_LOG" 2>&1
    _D0799_BUILD_RC=$?
  fi
fi

run_ac_test() {
  local want="$1" need_bin="$2" log rc=0 unformatted
  if ((need_bin == 1 && _D0799_BUILD_RC != 0)); then
    [[ -n $_D0799_BUILD_LOG && -f $_D0799_BUILD_LOG ]] && tail -n 80 "$_D0799_BUILD_LOG"
    echo "go build ./cmd/zn failed (rc=$_D0799_BUILD_RC)"
    return 1
  fi
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/d0799-ac.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0799_ZN_BIN="$D0799_ZN_BIN" D0799_GO_DIR="$PWD" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/spend_writers_test.go") >"$log" 2>&1
  rc=$?
  local name="${want#^}"
  name="${name%\$}"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac4() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l ./internal/cmd/spendutil ./internal/cmd/deliveryutil ./internal/cmd/model "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off &&
      go vet ./internal/cmd/spendutil ./internal/cmd/deliveryutil ./internal/cmd/model &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 120s ./internal/cmd/spendutil ./internal/cmd/deliveryutil ./internal/cmd/model ./internal/modtest
  )
}

check "AC1: zn model raft-review finds member prep spend rows and reports same-model" run_ac_test '^TestD0799AC1_ModelRaftReviewFindsMemberPrepWriter$' 1
check "AC2: zn spend design-review on a raft finds member prep spend rows and records same-model note" run_ac_test '^TestD0799AC2_SpendRaftDesignReviewRecordsSameModelNote$' 1
check "AC3: deliveryutil.ReviewNoteFor and model.authorsOf delegate to spendutil.SpendWriters with no duplicated loop or writerPhase" run_ac_test '^TestD0799AC3_SingleCanonicalSpendWritersReader$' 0
check "AC4: touched Go packages pass gofmt, go vet, cmd/sigguard, and go test -count=1 including internal/modtest" ac4

finish