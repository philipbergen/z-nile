#!/usr/bin/env bash
# Acceptance checks for d0295. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0295 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0295"

# A fixture's publishes and pushes must not hit a dispatched step's broker or git wrapper.
# Do not touch git config entries here: fence.sh replaces them for every spec.
FENCE="$PWD/lib/fence.sh"
nostep() {
  local path
  path=$(tr ':' '\n' <<<"$PATH" | grep -v '/z-nile/bin/*$' | paste -sd: -)
  env -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN -u ZN_DISPATCH -u ZN_HEADLESS -u ZN_DISPATCHER_PID \
    -u ZN_DISPATCH_DIR -u ZN_DISPATCH_HOME -u ZN_REAL_GIT -u ZN_REAL_GH -u ZN_AGENT_GH_TOKEN PATH="$path" "$@"
}

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t log rc=0 passed fmt clean_path
  fmt=$(gofmt -l "$A") || return 1
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "d0295 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/d0295-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  clean_path=$(tr ':' '\n' <<<"$PATH" | grep -v '/z-nile/bin/*$' | paste -sd: -)
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- env -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN -u ZN_DISPATCH -u ZN_HEADLESS \
        -u ZN_DISPATCHER_PID -u ZN_DISPATCH_DIR -u ZN_DISPATCH_HOME -u ZN_REAL_GIT -u ZN_REAL_GH \
        -u ZN_AGENT_GH_TOKEN PATH="$clean_path" \
        go test -count=1 -timeout 300s -v -run "$run_re" "$A/order_test.go"
  ) >"$log" 2>&1 || rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log" || true)"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < 1)); then
    cat "$log"
    echo "want 1 passing test matching $run_re, got $passed (go test exit $rc)"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
  return 0
}

check_go_hygiene() {
  local cache t fmt rc=0 clean_path
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/d0295-hygiene.XXXXXX") || return 1
  clean_path=$(tr ':' '\n' <<<"$PATH" | grep -v '/z-nile/bin/*$' | paste -sd: -)
  fmt=$(gofmt -l "$A" \
    "$PWD/go/internal/trackerfmt" \
    "$PWD/go/internal/trackerindex" \
    "$PWD/go/internal/cmd/query" \
    "$PWD/go/internal/cmd/stack" \
    "$PWD/go/internal/cmd/deliveryutil" \
    "$PWD/go/internal/cmd/status" \
    "$PWD/go/internal/cmd/stagegate" \
    "$PWD/go/internal/cmd/ready" \
    "$PWD/go/internal/cmd/work" \
    "$PWD/go/internal/cmd/stateutil") || { rm -rf "$t"; return 1; }
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    rm -rf "$t"
    return 1
  fi
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        go vet ./internal/trackerfmt ./internal/trackerindex ./internal/cmd/query ./internal/cmd/stack \
        ./internal/cmd/deliveryutil ./internal/cmd/status ./internal/cmd/stagegate ./internal/cmd/ready \
        ./internal/cmd/work ./internal/cmd/stateutil &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- env -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN -u ZN_DISPATCH -u ZN_HEADLESS \
        -u ZN_DISPATCHER_PID -u ZN_DISPATCH_DIR -u ZN_DISPATCH_HOME -u ZN_REAL_GIT -u ZN_REAL_GH \
        -u ZN_AGENT_GH_TOKEN PATH="$clean_path" \
        go test -count=1 \
        ./internal/trackerfmt ./internal/trackerindex ./internal/cmd/query ./internal/cmd/stack \
        ./internal/cmd/deliveryutil ./internal/cmd/status ./internal/cmd/stagegate ./internal/cmd/ready \
        ./internal/cmd/work ./internal/cmd/stateutil
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: carried status <R> prepared refuses an Order start would refuse (non-member, repeat, bad dep order, cycle) and takes Cross-raft waits" \
  run_ac ac1 '^TestAC1_StatusPreparedRefusesInvalidOrder$'
check "AC2: ready and work next refuse Order text faults with fix advice, accept Cross-raft waits into prompt.md, and leave cyclic Order-less rafts to start" \
  run_ac ac2 '^TestAC2_ReadyAndWorkRefuseOrderFaults$'
check "AC3: z-raft SKILL.md, both lessons, raft template, and prompt template agree on ## Cross-raft waits and trackerfmt.OrderSection" \
  run_ac ac3 '^TestAC3_DocsTemplatesAndLessonsAgree$'
check "AC4: every non-empty prepared backlog raft has a valid Order section" \
  run_ac ac4 '^TestAC4_NonEmptyPreparedBacklogRaftsValid$'
check "AC5: gofmt, go vet, and Go tests pass for touched packages and d0295 acceptance" \
  check_go_hygiene
check "AC6: promoted c0067 ready, c0115 prompt, c0116 docs/recombine/plan-cli, and stack-land/stack-fix specs pass" \
  nostep lune run tests/run -- tests/acceptance/c0067/ready.spec.luau tests/acceptance/c0115/prompt.spec.luau \
  tests/acceptance/c0116/docs.spec.luau tests/acceptance/c0116/recombine.spec.luau tests/acceptance/c0116/plan-cli.spec.luau \
  tests/tooling/stack-land.spec.luau tests/tooling/stack-fix.spec.luau

finish
