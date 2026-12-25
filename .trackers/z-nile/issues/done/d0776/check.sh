#!/usr/bin/env bash
# Acceptance checks for d0776. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0776 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0776"
FENCE="$PWD/lib/fence.sh"
REPO_TOP="$(git -C "$PWD" rev-parse --show-toplevel)"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

prep() {
  [[ -n $WORK && -d $WORK/acc && -x $WORK/zn ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/d0776-acc.XXXXXX") || return 1
  mkdir -p "$WORK/acc" || return 1
  cp "$A"/*.go "$WORK/acc/" || return 1
  printf 'module d0776acc\n\ngo 1.24\n' > "$WORK/acc/go.mod" || return 1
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
  (source "$FENCE" && cd "$WORK/acc" && D0776_ZN_BIN="$WORK/zn" D0776_REPO_ROOT="$REPO_TOP" D0776_FENCE_SH="$FENCE" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestD0776AC${n}_" .) >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -q -- "--- PASS: TestD0776AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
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
  hwork=$(mktemp -d "$PWD/.cache/d0776-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  gotest "$log" "$PWD/go" -count=1 -timeout 600s ./internal/cmd/ready
  rc=$?
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: ./zn ready <issue-id> refuses a prepared unrafted issue with an undefined tributary, invalid tributaries.toml, or missing tributaries.toml with a non-empty tributary without advancing origin/main, and readies issues with a defined or empty tributary" ac_probe 1
check "AC2: .trackers/z-nile/rafts/done/R0414/R0414.md and .trackers/z-nile/issues/done/d0587/d0587.md carry tributary: gate and ./zn audit reports no tributaries error for R0414" ac_probe 2
check "AC3: Go hygiene passes (gofmt, vet, sigguard, and ready package unit tests)" hygiene

finish
