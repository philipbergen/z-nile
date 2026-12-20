#!/usr/bin/env bash
# Acceptance checks for d0696. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0696 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0696"
FENCE="$PWD/lib/fence.sh"

# Every check is a `go test` case (z-nile is Go only). In-package probes for internal/cmd/audit and
# internal/cmd/stagegate run inside one throwaway copy of z-nile/go under z-nile/.cache, removed on exit.
WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

copy() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/d0696-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac1_audit_tree_test.go" "$WORK/go/internal/cmd/audit/d0696_ac1_test.go" || return 1
  cp "$A/ac2_stagegate_audit_test.go" "$WORK/go/internal/cmd/stagegate/d0696_ac2_test.go" || return 1
  cp "$A/ac2_dispatch_backstop_test.go" "$WORK/go/internal/cmd/dispatch/d0696_ac2_dispatch_test.go" || return 1
}

gotest() {
  local log=$1 dir=$2
  shift 2
  (source "$FENCE" && cd "$dir" && GOTELEMETRY=off D0696_TOP="$ZN_ROOT" pickman_signal_jail -- go test "$@") >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
}

probes() {
  local n=$1 pkg=$2 log
  copy || return 1
  log="$WORK/ac$n.log"
  gotest "$log" "$WORK/go" -count=1 -v -timeout 300s -run "^TestD0696AC${n}_" "./$pkg" || return 1
  grep -q -- "--- PASS: TestD0696AC${n}_" "$log" && ! grep -qE -- "--- (FAIL|SKIP): " "$log" || {
    tail -n 80 "$log"
    return 1
  }
}

blackbox() {
  local n=$1 file=$2 log
  log=$(mktemp "${TMPDIR:-/tmp}/d0696-ac$n.XXXXXX") || return 1
  if ! gotest "$log" "$PWD/go" -count=1 -v -timeout 300s -run "^TestD0696AC${n}_" "$A/$file"; then
    rm -f "$log"
    return 1
  fi
  if ! grep -q -- "--- PASS: TestD0696AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac2() {
  probes 2 internal/cmd/stagegate && probes 2 internal/cmd/dispatch
}

ac4() {
  blackbox 4 ac4_hygiene_test.go || return 1
  (
    source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off &&
      test -z "$(gofmt -l ./internal/cmd/audit ./internal/cmd/stagegate ./internal/cmd/dispatch)" &&
      pickman_signal_jail -- go vet ./internal/cmd/audit ./internal/cmd/stagegate ./internal/cmd/dispatch &&
      pickman_signal_jail -- go run ./cmd/sigguard &&
      pickman_signal_jail -- go test -count=1 ./internal/cmd/audit ./internal/cmd/stagegate ./internal/cmd/dispatch ./internal/modtest
  )
}

check "AC1: audit.NewTreeCache and audit.OpenTree read commit and raw tree objects in memory matching disk RunAudit and Membership, serve ReadFile for audited files, fail closed on invalid revisions, and reuse cached blob OIDs across revisions" probes 1 internal/cmd/audit
check "AC2: stagegate.Audit and dispatch.backstop audit main and merged (commit and raw tree OIDs) directly from git objects with zero scratch files in home and zero git archive/init/add or tar calls, preserving baseline-delta, raft membership, and fail-closed checks" ac2
check "AC3: end-to-end zn land --prep passes audit with zero git archive/init/add or tar calls and cleans its stage, while refusing a staged prep that introduces an audit error" blackbox 3 ac3_land_prep_test.go
check "AC4: touched packages pass audit/stagegate/dispatch tests and zz-arch Rule 2 checks, and dispatch/gate.go delegates to stagegate.Audit without duplicated audited/untar helpers" ac4

finish
