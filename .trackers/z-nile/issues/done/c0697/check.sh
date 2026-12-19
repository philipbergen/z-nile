#!/usr/bin/env bash
# Acceptance checks for c0697. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0697 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0697"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

ac1() {
  local cache seq=0 t rc=0
  cache=$(go_cache) || return 1
  [[ $A == "$HERE/acceptance" ]] && seq=1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0697-ac1.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" C0697_SEQUESTERED="$seq" C0697_ACCEPTANCE="$A" \
        go test -count=1 -timeout 300s -v -run '^TestAC1_SyncedBashAndExactDiff$' "$A/sync_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

ac2() {
  local cache t rc=0 log
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0697-ac2.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" C0697_ACCEPTANCE="$A" \
        go test -count=1 -timeout 300s -v -run '^TestAC2_StandaloneHygiene$' "$A/sync_test.go"
  ) || rc=$?
  if ((rc == 0)) && [[ $A == "$HERE/acceptance" ]]; then
    log="$t/questions.log"
    (
      cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
          go build -buildvcs=false -o "$t/zn" ./cmd/zn
    ) || rc=$?
    if ((rc == 0)); then
      local s="$PWD/tests/acceptance/c0594"
      (
        source "$PWD/lib/fence.sh" && cd "$s" &&
          GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
            ZN_PORT_BIN="$t/zn" ZN_PORT_GOLDEN="$s" ZN_PORT_CAPTURE= ZN_PORT_AGAIN= ZN_PORT_KEEP= \
            pickman_signal_jail -- go test -count=1 -timeout 600s -v -run '^TestPortGolden$/^dispatch/questions$' \
            port_golden_test.go port_cases_test.go port_cases_run_test.go
      ) >"$log" 2>&1 || rc=$?
      if ((rc == 0)); then
        if ! grep -qF -- '--- PASS: TestPortGolden/dispatch/questions (' "$log" || grep -q -- '--- SKIP:' "$log"; then
          cat "$log" >&2
          rc=1
        fi
      else
        tail -n 60 "$log" >&2
      fi
    fi
  fi
  rm -rf "$t"
  return "$rc"
}

check "AC1: c0594/port_golden_test.go uses bash on the script line, matches porttest/port_golden_test.go byte for byte while sequestered, and is the only changed file and line under c0594 and porttest relative to merge-base" ac1
check "AC2: c0594/port_golden_test.go and acceptance Go files are gofmt-clean with no Luau, the standalone c0594 package compiles and passes go vet, and dispatch/questions passes on the standalone copy while sequestered" ac2

finish
