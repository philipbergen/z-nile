#!/usr/bin/env bash
# Acceptance checks for d0587. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0587 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0587"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

prep() {
  [[ -n $WORK && -d $WORK/acc && -x $WORK/zn ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/d0587-acc.XXXXXX") || return 1
  mkdir -p "$WORK/acc" || return 1
  cp "$A"/*.go "$WORK/acc/" || return 1
  printf 'module d0587acc\n\ngo 1.24\n' > "$WORK/acc/go.mod" || return 1
  GOTELEMETRY=off go -C "$PWD/go" build -o "$WORK/zn" ./cmd/zn || return 1
}

gotest() {
  local log=$1 dir=$2
  shift 2
  (source "$FENCE" && cd "$dir" && GOTELEMETRY=off pickman_signal_jail -- go test "$@") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
}

ac_probe() {
  local n=$1 log
  prep || return 1
  log="$WORK/ac$n.log"
  (source "$FENCE" && cd "$WORK/acc" && D0587_ZN_BIN="$WORK/zn" D0587_FENCE_SH="$FENCE" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestD0587AC${n}_" .) >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -q -- "--- PASS: TestD0587AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

hygiene() {
  local fmt_bad
  fmt_bad="$(gofmt -l "$PWD/go" "$A")" || return 1
  [[ -z $fmt_bad ]] || { printf '%s\n' "$fmt_bad"; return 1; }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  local hwork log rc
  mkdir -p "$PWD/.cache" || return 1
  hwork=$(mktemp -d "$PWD/.cache/d0587-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  gotest "$log" "$PWD/go" -count=1 -timeout 600s ./internal/cmd/checkdesign ./internal/cmd/ready ./internal/cmd/status ./internal/cmd/deliveryutil
  rc=$?
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: ./zn check-design refuses a check.sh with a missing or non-home-relative path (issue, staged issue, and raft) naming the bad path, and passes when valid" ac_probe 1
check "AC2: ./zn ready refuses a check.sh with a missing or non-home-relative path (single-issue and raft paths) naming the bad path without advancing origin/main, and readies valid items" ac_probe 2
check "AC3: ./zn status <id> prepared refuses a check.sh with a missing or non-home-relative path (worktree and staged) naming the bad path without stamping prepared, and succeeds when valid" ac_probe 3
check "AC4: Go hygiene passes (gofmt, vet, sigguard, and touched package unit tests)" hygiene

finish