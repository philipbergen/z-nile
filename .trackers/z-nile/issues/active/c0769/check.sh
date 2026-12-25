#!/usr/bin/env bash
# Acceptance checks for c0769. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0769 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0769"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_port_ac() { # <pattern> <want_pass>
  local pattern=$1 want=$2 cache seq=0 w="$PWD/.cache/c0769-go-$$-$RANDOM" rc=0 n
  cache=$(go_cache) || return 1
  [[ $A == "$HERE/acceptance" ]] && seq=1
  mkdir -p "$w/go" "$w/tmp" || return 1
  trap 'rm -rf "$w" "$w.out"' RETURN
  cp -R go/. "$w/go/" || return 1
  cp "$A/kzone_stderr_test.go" "$w/go/internal/porttest/c0769_kzone_stderr_test.go" || return 1
  (
    source "$PWD/lib/fence.sh" && cd "$w/go" &&
      GOCACHE="$cache" TMPDIR="$w/tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        C0769_TOP="$ZN_ROOT" C0769_SEQUESTERED="$seq" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$pattern" ./internal/porttest
  ) >"$w.out" 2>&1 || rc=$?
  cat "$w.out"
  n=$(grep -c -- '^--- PASS: TestAC' "$w.out" || true)
  if ((rc == 0)) && [[ $n != "$want" ]]; then
    echo "$n TestAC cases passed, want $want" >&2
    rc=1
  fi
  return "$rc"
}

ac1() {
  run_port_ac '^TestAC1_ContractAndSync$' 1
}

ac2() {
  run_port_ac '^TestAC2_KzoneStderrSanitizer$' 1
}

ac3() {
  local cache bad t rc=0 log
  local -a fmt_files=(go/internal/porttest/port_golden_test.go tests/acceptance/c0594/port_golden_test.go)
  [[ -z $(find "$A" -name '*.luau') ]] || {
    echo "c0769 acceptance holds Luau files (Go only)" >&2
    return 1
  }
  [[ -f go/internal/porttest/kzone_stderr_test.go ]] && fmt_files+=(go/internal/porttest/kzone_stderr_test.go)
  fmt_files+=("$A"/*.go)
  bad=$(gofmt -l "${fmt_files[@]}") || return 1
  [[ -z $bad ]] || {
    echo "not gofmt-clean: $bad" >&2
    return 1
  }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0769-ac3.XXXXXX") || return 1
  trap 'rm -rf "$t"' RETURN
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        go vet ./internal/porttest
  ) || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        go build -buildvcs=false -o "$t/zn" ./cmd/zn
  ) || return 1
  log="$t/work.log"
  (
    source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_PORT_BIN="$t/zn" ZN_PORT_GOLDEN= ZN_PORT_CAPTURE= ZN_PORT_AGAIN= ZN_PORT_KEEP= \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v \
        -run '^TestPortGolden$/^work$/^(nothing-ready|takes-a-ready-raft)$' \
        ./internal/porttest
  ) >"$log" 2>&1 || rc=$?
  if ((rc == 0)); then
    (
      source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
          ZN_PORT_BIN="$t/zn" ZN_PORT_GOLDEN= ZN_PORT_CAPTURE= ZN_PORT_AGAIN= ZN_PORT_KEEP= \
          pickman_signal_jail -- go test -count=1 -timeout 300s -v \
          -run '^TestPortGolden$/^every_command_has_a_case_and_every_golden_a_case$' \
          ./internal/porttest
    ) >>"$log" 2>&1 || rc=$?
  fi
  if ((rc == 0)); then
    local c
    for c in 'work/nothing-ready' 'work/takes-a-ready-raft' 'every_command_has_a_case_and_every_golden_a_case'; do
      if ! grep -qF -- "--- PASS: TestPortGolden/$c (" "$log"; then
        echo "missing PASS for TestPortGolden/$c" >&2
        rc=1
      fi
    done
    if grep -q -- '--- SKIP:' "$log"; then
      echo "unexpected SKIP in TestPortGolden" >&2
      rc=1
    fi
  fi
  ((rc == 0)) || tail -n 60 "$log" >&2
  return "$rc"
}

check "AC1: both copies of port_golden_test.go are byte-identical, define portKzoneStderr and call it after portIdeaHint before comparison, preserve c0633 and c0716 anchors, and change no unrelated file in porttest or c0594" ac1
check "AC2: portKzoneStderr strips only optional well-formed data.kalloc.1024 lines in work/ stderr blocks, leaves stdout, other stderr lines, clean goldens, and non-work cases untouched, and fails closed on malformed lines" ac2
check "AC3: port_golden_test.go and acceptance/unit Go files are gofmt-clean with no Luau, go vet passes, and work/ goldens pass under pickman_signal_jail" ac3

finish
