#!/usr/bin/env bash
# Acceptance checks for c0570. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0570 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0570"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

prep() {
  [[ -n $WORK && -d $WORK/acc && -x $WORK/zn ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/c0570-acc.XXXXXX") || return 1
  mkdir -p "$WORK/acc" "$WORK/tmp" || return 1
  cp "$A"/*.go "$WORK/acc/" || return 1
  printf 'module c0570acc\n\ngo 1.24\n' > "$WORK/acc/go.mod" || return 1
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
  local n=$1 log rc=0
  prep || return 1
  log="$WORK/ac$n.log"
  # ZN_TEST_POOL=off keeps pickman_signal_jail in its direct macOS sandbox (avoids pool cleanup dropping $WORK/zn and ac1.log).
  (source "$FENCE" && cd "$WORK/acc" && ZN_TEST_POOL=off TMPDIR="$WORK/tmp" C0570_ZN_BIN="$WORK/zn" C0570_REPO_ROOT="$ZN_ROOT" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "^TestC0570AC${n}_" .) >"$log" 2>&1 || rc=$?
  if [[ $rc -ne 0 ]] || ! grep -q -- "--- PASS: TestC0570AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -rf -- "${WORK:?}"
    return 1
  fi
  rm -rf -- "${WORK:?}"
}

hygiene() {
  local fmt_bad
  fmt_bad="$(gofmt -l "$PWD/go" "$A")" || return 1
  [[ -z $fmt_bad ]] || { printf '%s\n' "$fmt_bad"; return 1; }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  local hwork log rc
  mkdir -p "$PWD/.cache" || return 1
  hwork=$(mktemp -d "$PWD/.cache/c0570-hygiene.XXXXXX") || return 1
  log="$hwork/hygiene.log"
  gotest "$log" "$PWD/go" -count=1 -timeout 600s ./internal/trackerfmt ./internal/cmd/checkdesign ./internal/cmd/query ./internal/cmd/finish ./internal/cmd/done ./internal/cmd/approve ./internal/cmd/work ./internal/dispatch
  rc=$?
  rm -rf -- "${hwork:?}"
  return $rc
}

check "AC1: ./zn done enforces acceptance adaptation rules (guess, unfenced Acceptance audit pass per file, negative audit blocks landing, check.sh/add/delete/Overrides refused, watch.txt exempted, unapproved and post-approval non-.spec.luau edits refused, real pre-code-approved -> finish -> review -> approve -> done lands)" ac_probe 1
check "AC2: ./zn guesses and ./zn approve surface acceptance adaptation summaries and audit confirmations (including origin-layer reads from main), with exact baseline output when none exist" ac_probe 2
check "AC3: zz-execute, zz-review, zz-test, and dispatch/prompt.go document the audited acceptance adaptation protocol (including round N+1 re-auditing) while trackerstate keeps Sequestered for tracker-state pushes" ac_probe 3
check "AC4: Go hygiene passes (gofmt, vet, sigguard, and touched package unit tests)" hygiene

finish
