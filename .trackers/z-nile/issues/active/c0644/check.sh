#!/usr/bin/env bash
# Acceptance checks for c0644. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered files: here before `./zn done`, promoted to its project's tests/acceptance/c0644 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0644"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

# AC1: structural checks — byte-identical stdlib-only copies, template sync.Once and TestMain cleanup,
# OS copy dispatch, legal measured semaphore, f0615 parallel/serial and outside-read annotations,
# c0633 anchors, and unchanged goldens and scope.
structure() {
  local cache log rc seq=0 n
  cache=$(go_cache) || return 1
  [[ $A == "$HERE/acceptance" ]] && seq=1
  log=$(mktemp "${TMPDIR:-/tmp}/c0644-ac1.XXXXXX") || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off C0644_TOP="$ZN_ROOT" C0644_SEQUESTERED="$seq" \
    pickman_signal_jail -- go test -count=1 -v -timeout 300s -run '^TestC0644' "$A/structure_test.go") >"$log" 2>&1
  rc=$?
  n=$(grep -c -- '^--- PASS: TestC0644' "$log")
  if ((rc != 0)) || ((n != 4)) || grep -q -- '--- SKIP:' "$log"; then
    cat "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

# AC2: behavioral checks — template built once under concurrent callers, isolated copies with rewritten git config,
# copy/audit edge cases, stdlib Darwin real-git helper, race-clean, and TestMain removes tpl-* on exit.
template_behavior() {
  local cache w="$PWD/.cache/c0644-tpl-$$-$RANDOM" rc n leftovers d
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" && cp -R go "$w/go" || return 1
  for d in lib bin vendor templates; do
    [[ ! -d $d ]] || cp -R "$d" "$w/$d" || { rm -rf "$w"; return 1; }
  done
  cp "$A/template_behavior_test.go" "$w/go/internal/porttest/c0644_template_behavior_test.go" || { rm -rf "$w"; return 1; }
  (source "$PWD/lib/fence.sh" && cd "$w/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off ZN_PORT_KEEP= \
    pickman_signal_jail -- go test -race -count=1 -v -timeout 300s -run '^TestC0644' ./internal/porttest) >"$w.out" 2>&1
  rc=$?
  n=$(grep -c -- '^--- PASS: TestC0644' "$w.out")
  leftovers=""
  if [[ -d $w/.cache/port ]]; then
    leftovers=$(find "$w/.cache/port" -maxdepth 1 -name 'tpl-*' 2>/dev/null)
  fi
  if ((rc != 0)) || ((n != 3)) || grep -q -- '--- SKIP:' "$w.out" || [[ -n $leftovers ]]; then
    cat "$w.out"
    [[ -z $leftovers ]] || echo "TestMain left template directory behind: $leftovers" >&2
    rm -rf "$w" "$w.out"
    return 1
  fi
  rm -rf "$w" "$w.out"
}

# verify_port_log <log> <goldens dir>: checks zero skips, every golden passed, and every host-refusal subtest passed.
verify_port_log() {
  local log=$1 gdir=$2 file name missing=0 ng=0 nh
  if grep -q -- '--- SKIP:' "$log"; then
    echo "unexpected skipped test in $log" >&2
    grep -- '--- SKIP:' "$log" >&2
    return 1
  fi
  for file in "$gdir"/golden-*.txt; do
    name=$(basename "$file" .txt)
    name=${name#golden-}
    ng=$((ng + 1))
    grep -qF -- "--- PASS: TestPortGolden/${name/__//} (" "$log" || {
      echo "golden $name did not pass in $gdir" >&2
      missing=1
    }
  done
  ((ng >= 74)) || {
    echo "only $ng goldens in $gdir, expected at least 74" >&2
    return 1
  }
  nh=$(grep -c -- '--- PASS: TestPortHostRefusal/' "$log")
  if ((nh < 24)) || ! grep -q -- '--- PASS: TestPortHostRefusal (' "$log"; then
    echo "expected at least 24 passing TestPortHostRefusal subtests, got $nh" >&2
    missing=1
  fi
  return "$missing"
}

# AC3: every golden case and TestPortHostRefusal (with parallel command subtests) pass under pickman_signal_jail
# in both z-nile/go/internal/porttest and standalone z-nile/tests/acceptance/c0594.
both_places() {
  local cache w="$PWD/.cache/c0644-run-$$-$RANDOM" rc=0
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  (cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off go build -buildvcs=false -o "$w/zn" ./cmd/zn) || {
    rm -rf "$w"
    return 1
  }
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off ZN_PORT_BIN="$w/zn" ZN_PORT_GOLDEN= ZN_PORT_CAPTURE= ZN_PORT_AGAIN= ZN_PORT_KEEP= \
    pickman_signal_jail -- go test -count=1 -v -timeout 900s -run '^(TestPortGolden|TestPortHostRefusal)$' ./internal/porttest) >"$w/mod.log" 2>&1
  if (($? != 0)) || ! verify_port_log "$w/mod.log" "$PWD/go/internal/porttest/testdata/port"; then
    echo "module copy (z-nile/go/internal/porttest) failed:" >&2
    grep -E '^ *--- (FAIL|SKIP)|golden:|now: |^FAIL|\.go:[0-9]+:' "$w/mod.log" | head -60 >&2
    rc=1
  fi
  if ((rc == 0)); then
    local c0594="$PWD/tests/acceptance/c0594"
    (source "$PWD/lib/fence.sh" && cd "$c0594" &&
      GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off ZN_PORT_BIN="$w/zn" ZN_PORT_GOLDEN="$c0594" ZN_PORT_CAPTURE= ZN_PORT_AGAIN= ZN_PORT_KEEP= \
      pickman_signal_jail -- go test -count=1 -v -timeout 900s -run '^(TestPortGolden|TestPortHostRefusal)$' port_golden_test.go port_cases_test.go port_cases_run_test.go) >"$w/c0594.log" 2>&1
    if (($? != 0)) || ! verify_port_log "$w/c0594.log" "$PWD/tests/acceptance/c0594"; then
      echo "promoted standalone copy (z-nile/tests/acceptance/c0594) failed:" >&2
      grep -E '^ *--- (FAIL|SKIP)|golden:|now: |^FAIL|\.go:[0-9]+:|package ' "$w/c0594.log" | head -60 >&2
      rc=1
    fi
  fi
  rm -rf "$w"
  return "$rc"
}

# AC4: Go hygiene — gofmt, go vet, sigguard, linux/amd64 and linux/arm64 cross-compile, and no Luau in acceptance.
hygiene() {
  local cache bad w="$PWD/.cache/c0644-hyg-$$-$RANDOM" rc=0 arch
  cache=$(go_cache) || return 1
  bad=$(gofmt -l \
    go/internal/porttest/port_golden_test.go \
    go/internal/porttest/port_cases_test.go \
    go/internal/porttest/port_cases_run_test.go \
    tests/acceptance/c0594/port_golden_test.go \
    tests/acceptance/c0594/port_cases_test.go \
    tests/acceptance/c0594/port_cases_run_test.go \
    "$A"/*.go) || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0644 acceptance must hold no Luau" >&2; return 1; }
  mkdir -p "$w" || return 1
  (cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off go vet ./internal/porttest &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off go run ./cmd/sigguard .) || rc=1
  if ((rc == 0)); then
    for arch in amd64 arm64; do
      (cd "$PWD/go" && GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOOS=linux GOARCH="$arch" \
        go test -c -o "$w/porttest-$arch.test" ./internal/porttest) || { rc=1; break; }
    done
  fi
  rm -rf "$w"
  return "$rc"
}

check "AC1: both copies of porttest's three files are byte-identical and stdlib-only, place the template behind a second sync.Once removed in TestMain, use the OS copy and measured semaphore, carry f0615 parallel/serial and outside-read annotations, preserve c0633 anchors, and leave every golden and product file untouched" structure
check "AC2: the template builds once under concurrent callers, copies are isolated with git config rewritten, copy and audit guards fail closed, stdlib real-git resolution holds, and TestMain removes tpl-* on exit (under -race)" template_behavior
check "AC3: every golden case and all TestPortHostRefusal parallel command subtests pass under pickman_signal_jail in both z-nile/go/internal/porttest and standalone z-nile/tests/acceptance/c0594" both_places
check "AC4: both copies and acceptance Go files are gofmt-clean, internal/porttest passes go vet, sigguard, and linux/amd64 + linux/arm64 cross-compile, and acceptance holds no Luau" hygiene

finish
