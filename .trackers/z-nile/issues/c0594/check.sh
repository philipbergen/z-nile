#!/usr/bin/env bash
# Acceptance checks for c0594. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered files: here before `./zn done`, promoted to its project's tests/acceptance/c0594 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0594"
GO="$ZN_ROOT/z-nile/go"
WORK="$ZN_ROOT/.cache/port/check-$$"
trap 'rm -rf "$WORK"' EXIT

build_zn() {
  mkdir -p "$WORK" || return 1
  [[ -x $WORK/zn ]] || go -C "$GO" build -buildvcs=false -o "$WORK/zn" ./cmd/zn
}

# `go test -v` on the sequestered files themselves, against a binary built from this tree by a plain `go build`.
golden_run() { # <log> <pattern>
  build_zn || return 1
  (cd "$A" && ZN_PORT_BIN="$WORK/zn" ZN_PORT_GOLDEN="$A" ZN_PORT_CAPTURE= ZN_PORT_AGAIN= \
    go test -count=1 -timeout 900s -v -run "$2" port_golden_test.go port_cases_test.go port_cases_run_test.go) >"$1" 2>&1
}

goldens() {
  local log="$WORK/golden.log" file name missing=0 n=0
  golden_run "$log" '^TestPortGolden$' || {
    grep -E '^ *--- FAIL|golden:|now: |^FAIL|\.go:[0-9]+:' "$log" | head -60
    return 1
  }
  for file in "$A"/golden-*.txt; do
    name="$(basename "$file" .txt)"
    name="${name#golden-}"
    n=$((n + 1))
    grep -qF -- "--- PASS: TestPortGolden/${name/__//} (" "$log" || {
      echo "the golden $name did not pass (skipped, or its case is gone)"
      missing=1
    }
  done
  ((n >= 74)) || {
    echo "only $n goldens: 74 were captured"
    return 1
  }
  return "$missing"
}

front_door() {
  local log="$WORK/host.log"
  golden_run "$log" '^TestPortHostRefusal$' && grep -q -- '--- PASS: TestPortHostRefusal' "$log" || {
    tail -n 40 "$log"
    return 1
  }
}

both_forms() {
  [[ -f $ZN_ROOT/z-nile/engine/main.luau ]] || return 0 # c0524 removed the original: the goldens carry on
  local log="$WORK/both.log"
  export ZN_PORT_BOTH=1
  golden_run "$log" '^TestPortBothForms$' && grep -q -- '--- PASS: TestPortBothForms/board' "$log" &&
    ! grep -q -- '--- SKIP' "$log" || {
    grep -vE '^=== ' "$log" | head -60
    return 1
  }
}

# The folded tickets' own reviewed specs, pinned by checksum: the go-parity ones run on the Luau original and on this
# binary, the others on the Go packages. They are read where their ticket lies and never changed.
folded() {
  [[ -f $ZN_ROOT/z-nile/tests/run.luau ]] || return 0 # the Luau runner is gone: the goldens carry on
  local sum id name dir at file n=0
  local -a own=() parity=()
  while read -r sum id name; do
    file=""
    for dir in "$ZN_ROOT"/.trackers/z-nile/issues/{,active/,done/}"$id/acceptance" "$ZN_ROOT/z-nile/tests/acceptance/$id"; do
      at="$dir/$name"
      [[ ! -f $at ]] || file="$at"
    done
    [[ -n $file ]] || {
      echo "no $name of $id: not in its issue folder, nor in z-nile/tests/acceptance/$id"
      return 1
    }
    [[ $(shasum -a 256 <"$file") == "$sum "* ]] || {
      echo "$file is not the reviewed spec: its checksum differs from folded-specs.txt"
      return 1
    }
    n=$((n + 1))
    if [[ $name == parity-* ]]; then parity+=("$file"); else own+=("$file"); fi
  done <"$A/folded-specs.txt"
  ((n == 22 && ${#parity[@]} == 3)) || {
    echo "$n folded specs, ${#parity[@]} of them parity: 22 and 3 are pinned"
    return 1
  }
  build_zn || return 1
  local log="$WORK/folded.log" red=0
  ZN_LUAU_SPECS=run lune run tests/run -- "${own[@]}" >"$log" 2>&1 || red=1
  (cd "$ZN_ROOT" && ZN_LUAU_SPECS=run lune run z-nile/go-parity -- --go-bin "$WORK/zn" "${parity[@]}") >>"$log" 2>&1 || red=1
  ! grep -q 'SKIP' "$log" || red=1
  ((red == 0)) || grep -E 'FAIL|SKIP|passed|failed|missing|undefined|no such' "$log" | head -60
  return "$red"
}

# The dispatcher's and the model step's rules that no golden reaches, each by a Go test of this name that ran and passed.
named_tests() {
  local log="$WORK/named.log" name missing=0
  mkdir -p "$WORK" || return 1
  go -C "$GO" test -count=1 -timeout 300s -v ./internal/dispatch/... ./internal/modelstep/... ./internal/cmd/dispatch/... \
    ./internal/cmd/watchtrace/... ./internal/cmd/locallimit/... >"$log" 2>&1 || {
    grep -E '^ *--- FAIL|^FAIL|\.go:[0-9]+:|no such|cannot find' "$log" | head -40
    return 1
  }
  for name in TestJudgePr TestJudgeRaftingPr TestBackstop TestAfterMerge TestBroker TestCredential TestVetMain TestTripwire \
    TestRunRefs TestAutoMerge TestStatusReport TestQuestionsAndRetry TestLostRun TestNestedRun TestStepOutcomes TestStepEnvironment TestSpendRows TestFlushPending TestReviewFiling \
    TestStopAndRetry TestNextAction TestPrompt TestDriveStopsAtCap TestDriveStalls TestDriveKillsGroup TestDriveLock \
    TestTraceRewrite TestLocalLimitCount; do
    grep -qE -- "^--- PASS: $name \(" "$log" || {
      echo "no passing Go test $name"
      missing=1
    }
  done
  return "$missing"
}

go_checks() {
  local dir="$GO/internal/porttest" f out
  for f in port_golden_test.go port_cases_test.go port_cases_run_test.go; do
    cmp "$A/$f" "$dir/$f" || return 1
  done
  for f in "$A"/golden-*.txt; do
    cmp "$f" "$dir/testdata/port/${f##*/}" || return 1
  done
  out="$(cd "$GO" && gofmt -l .)" && [[ -z $out ]] || {
    echo "gofmt: $out"
    return 1
  }
  (cd "$GO" && go build -buildvcs=false ./... && go vet ./... && go test -count=1 -timeout 600s ./...) 2>&1 | tail -n 60
  return "${PIPESTATUS[0]}"
}

untouched() {
  local base names
  base="$(git -C "$ZN_ROOT" merge-base HEAD origin/main)" || return 1
  names="$(git -C "$PWD" diff --name-only "$base" -- go/cmd/zn/commands.go go/go.mod check.sh engine lib ':(top)zn' ':(glob)*.luau')" || return 1
  if [[ $HERE == */issues/* && $HERE != */done/* && -n $names ]]; then
    echo "the port changes the original it must match:"
    echo "$names"
    return 1
  fi
  [[ ! -f $ZN_ROOT/z-nile/reach-check.luau ]] || (cd "$ZN_ROOT" && lune run z-nile/reach-check)
}

check "AC1: every listed command's Go form matches the goldens captured from the Luau original, without lune or perl" goldens
check "AC2: every listed command is refused with exit 4 in a host repository and writes nothing there" front_door
check "AC3: both forms of the read-only commands print the same on this checkout, and the board holds the same data" both_forms
check "AC4: the rules of dispatch, the model step, watch-trace and local-limit each have their named Go tests and they pass" named_tests
check "AC5: the golden tests run in the module unchanged, and gofmt, go build, go vet and go test pass on ./..." go_checks
check "AC6: the Luau original, its helpers, the command list and go.mod are untouched, and reach-check passes" untouched

check "AC7: the 22 sequestered specs of c0553 to c0556 pass unchanged, the parity ones on both forms" folded

finish
