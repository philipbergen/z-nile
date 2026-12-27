#!/usr/bin/env bash
# Acceptance checks for d0805. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0805 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0805"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

prep() {
  [[ -n $WORK && -d $WORK/acc && -x $WORK/zn ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/d0805-acc.XXXXXX") || return 1
  mkdir -p "$WORK/acc" "$WORK/tmp" || return 1
  cp "$A"/*.go "$WORK/acc/" || return 1
  printf 'module d0805acc\n\ngo 1.24\n' > "$WORK/acc/go.mod" || return 1
  GOTELEMETRY=off go -C "$PWD/go" build -o "$WORK/zn" ./cmd/zn || return 1
}

ac1() {
  local log rc=0
  prep || return 1
  log="$WORK/ac1.log"
  (source "$FENCE" && cd "$WORK/acc" && TMPDIR="$WORK/tmp" D0805_ZN_BIN="$WORK/zn" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestD0805AC1_" .) >"$log" 2>&1 || rc=$?
  if [[ $rc -ne 0 ]] || ! grep -q -- "--- PASS: TestD0805AC1_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -rf -- "${WORK:?}"
    return 1
  fi
  rm -rf -- "${WORK:?}"
}

hygiene() {
  local fmt_bad
  fmt_bad="$(gofmt -l "$PWD/go/internal/cmd/done" "$A")" || return 1
  [[ -z $fmt_bad ]] || { printf '%s\n' "$fmt_bad"; return 1; }
  go -C "$PWD/go" vet ./internal/cmd/done || return 1
  go -C "$PWD/go" run ./cmd/sigguard ./internal/cmd/done || return 1
  local hwork log rc
  mkdir -p "$PWD/.cache" || return 1
  hwork=$(mktemp -d "$PWD/.cache/d0805-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/cmd/done) >"$log" 2>&1 || rc=$?
  rc=${rc:-0}
  if [[ $rc -ne 0 ]]; then
    tail -n 80 "$log"
  fi
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: zn done uses merge-base for acceptance checks when landing onto main after a sync merge, while still refusing the raft's own check.sh edits" ac1
check "AC2: Go hygiene passes (gofmt, vet, sigguard, and ./internal/cmd/done tests)" hygiene

finish
