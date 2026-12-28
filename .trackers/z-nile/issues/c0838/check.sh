#!/usr/bin/env bash
# Acceptance checks for c0838. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/c0838 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0838"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 want=$2 log rc unformatted name
  name="${want#^}"
  name="${name%\$}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  log=$(mktemp "${TMPDIR:-/tmp}/c0838-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0838_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "$want" "$A/c0838_test.go") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name}( |$)" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 60 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac3() {
  local unformatted tests="$PWD/tests/acceptance"
  unformatted=$(cd "$PWD/go" && gofmt -l internal/cmd/affected cmd/zn) || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (source "$FENCE" && cd "$PWD/go" && \
    GOTELEMETRY=off GOTOOLCHAIN=local go vet ./internal/cmd/affected ./cmd/zn ./internal/modtest && \
    GOTELEMETRY=off GOTOOLCHAIN=local go run ./cmd/sigguard . && \
    pickman_signal_jail -- go test -count=1 -timeout 120s ./internal/cmd/affected ./internal/modtest) || return 1
  (source "$FENCE" && cd "$PWD/go" && \
    ZN_SCRATCH_DIR= GOTELEMETRY=off GOTOOLCHAIN=local F0615_TOP="$ZN_ROOT" F0615_ACCEPTANCE="$tests/f0615" pickman_signal_jail -- go test -count=1 -timeout 600s -run '^TestF0615AC2_TheGateNarrowsGoTests$' "$tests/f0615/ac2_gate_test.go" "$tests/f0615/helpers_test.go" && \
    ZN_SCRATCH_DIR= GOTELEMETRY=off GOTOOLCHAIN=local F0615_TOP="$ZN_ROOT" F0615_ACCEPTANCE="$tests/f0615" pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestF0615AC1_|^TestF0615AC4_' "$tests/f0615/ac1_goaffected_test.go" "$tests/f0615/ac4_docs_hygiene_test.go" "$tests/f0615/helpers_test.go" && \
    GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestD0724AC1_' "$tests/d0724/d0724_test.go" && \
    GOTELEMETRY=off GOTOOLCHAIN=local D0785_REPO_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestD0785AC1_' "$tests/d0785/d0785_test.go" && \
    GOTELEMETRY=off GOTOOLCHAIN=local C0764_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestC0764AC1_' "$tests/c0764/callers_allowlist_test.go" && \
    GOTELEMETRY=off GOTOOLCHAIN=local C0837_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestC0837AC' "$tests/c0837/c0837_test.go") || return 1
}

check "AC1: zn affected --go matches cmd/goaffected selection, flags, --base git-diff, and error exit codes" gotest 1 '^TestC0838AC1_AffectedGoParity$'
check "AC2: z-nile/check.sh invokes ./zn affected --go, preserves allowlisted temp/pipe patterns, and falls back cleanly" gotest 2 '^TestC0838AC2_GateUsesZnAffectedGo$'
check "AC3: overridden promoted specs (f0615/ac2, d0724, d0785), unchanged cmd/goaffected specs, and z-nile/go hygiene pass" ac3

finish
