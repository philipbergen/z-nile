#!/usr/bin/env bash
# Acceptance checks for d0535. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0535 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0535"
FENCE="$PWD/lib/fence.sh"

_d0535_go() {
  local test_name="$1"
  local need_bin="${2:-0}"
  local tmpdir="" bin="" log="" rc=0 unformatted=""
  unformatted=$(gofmt -l "$A/d0535_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "d0535 acceptance must hold no .luau files"; return 1; }
  tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/d0535-run.XXXXXX") || return 1
  log="$tmpdir/test.log"
  if ((need_bin == 1)); then
    bin="$tmpdir/zn"
    (cd "$PWD/go" && GOTELEMETRY=off go build -o "$bin" ./cmd/zn) >"$log" 2>&1 || {
      cat "$log"
      rm -rf "$tmpdir"
      return 1
    }
  fi
  set +e
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0535_TOP="$ZN_ROOT" D0535_HOME="$ZN_ROOT/z-nile" D0535_ZN_BIN="$bin" \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run "^${test_name}\$" "$A/d0535_test.go") >"$log" 2>&1
  rc=$?
  set -e
  local pass_count=0
  pass_count=$(grep -c -- "^--- PASS: ${test_name}" "$log" || true)
  if ((rc != 0)) || ((pass_count != 1)) || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -rf "$tmpdir"
    return 1
  fi
  rm -rf "$tmpdir"
}

ac1() { _d0535_go TestD0535AC1_DoneOwnDiff 1; }
ac2() { _d0535_go TestD0535AC2_BoundedMultiProcessStatus 1; }
ac3() {
  local tmpdir="" base="" rel=".cache/d0535-runner" req="req""uire" fail_rc=0 pass_rc=0 log="" unformatted="" rc=0
  unformatted=$(gofmt -l "$A/d0535_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/d0535-ac3.XXXXXX") || return 1
  base="$PWD/.cache/d0535-runner"
  rm -rf "$base"
  mkdir -p "$base"
  printf 'return { name = "fixture", cases = { { name = "case", fn = function() %s("@tests/lib/t").expect(1).toBe(1); end } } }\n' "$req" >"$base/a-good.spec.luau"
  printf 'return { name = "fixture", cases = { { name = "case", fn = function() %s("@tests/lib/t").expect(1).toBe(1); error("broken on purpose") end } } }\n' "$req" >"$base/b-bad.spec.luau"
  printf 'return {{{ not luau\n' >"$base/c-broken.spec.luau"
  set +e
  PICKMAN_JOBS="" ZN_SPEC_CACHE=off ZN_LUAU_SPECS=run lune run tests/run -- --jobs 2 "$rel/a-good.spec.luau" "$rel/b-bad.spec.luau" "$rel/c-broken.spec.luau" >"$tmpdir/fail.out" 2>"$tmpdir/fail.err"
  fail_rc=$?
  PICKMAN_JOBS="" ZN_SPEC_CACHE=off ZN_LUAU_SPECS=run lune run tests/run -- "$rel/a-good.spec.luau" >"$tmpdir/pass.out" 2>"$tmpdir/pass.err"
  pass_rc=$?
  set -e
  rm -rf "$base"
  log="$tmpdir/test.log"
  set +e
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off \
    D0535_FAIL_STDOUT="$tmpdir/fail.out" D0535_FAIL_EXIT="$fail_rc" \
    D0535_PASS_STDOUT="$tmpdir/pass.out" D0535_PASS_EXIT="$pass_rc" \
    pickman_signal_jail -- go test -count=1 -v -timeout 120s -run '^TestD0535AC3_RunnerFailedRecap$' "$A/d0535_test.go") >"$log" 2>&1
  rc=$?
  set -e
  local pass_count=0
  pass_count=$(grep -c -- "^--- PASS: TestD0535AC3_RunnerFailedRecap" "$log" || true)
  if ((rc != 0)) || ((pass_count != 1)) || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rm -rf "$tmpdir"
    return 1
  fi
  rm -rf "$tmpdir"
}
ac4() { _d0535_go TestD0535AC4_Docs 0; }
ac5() {
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 180s \
    ./internal/cmd/deliveryutil ./internal/cmd/done ./internal/cmd/run ./internal/cmd/reap) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/d0331/docs.spec.luau \
    tests/acceptance/c0191/docs.spec.luau
}

check "AC1: done gates the done tree's own changes, never main's since the fork base" ac1
check "AC2: zn run keeps a multi-process direct executable's exit 1 with a CPU note and exit 125 for 128+SIGXCPU" ac2
check "AC3: a failing spec run names each failing spec file before its summary" ac3
check "AC4: zz-execute and zz-test document the done-gate selection and direct-executable CPU-limit rules" ac4
check "AC5: existing Go done/run/reap package tests and promoted docs specs stay green" ac5

finish