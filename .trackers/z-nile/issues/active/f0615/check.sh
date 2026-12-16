#!/usr/bin/env bash
# Acceptance checks for f0615. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0615 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0615"

check_latency_budgets() {
  source "$ZN_ROOT/z-nile/lib/fence.sh"
  source "$ZN_ROOT/z-nile/lib/goenv.sh"
  [[ -d "$ZN_ROOT/z-nile/go/cmd/goaffected" ]] || {
    echo "missing z-nile/go/cmd/goaffected"
    return 1
  }
  local cache
  cache="$(go_shared_cache "$ZN_ROOT/.cache/go-build")"
  # Warm the Go build/test binaries once so timing measures test + DAG execution, not cold compilation.
  (cd "$ZN_ROOT" && GOCACHE="$cache" GOTELEMETRY=off go -C z-nile/go build -o /dev/null ./cmd/goaffected >/dev/null 2>&1) || true
  (cd "$ZN_ROOT" && GOCACHE="$cache" GOTELEMETRY=off go -C z-nile/go test -c -o /dev/null ./cmd/sigguard >/dev/null 2>&1) || true

  # 1. Incremental single-leaf affected run: cmd/goaffected + go test -count=1 <selected> < 3.0s
  local t0 t1 leaf_ms pkgs
  t0=$(perl -MTime::HiRes=time -e 'printf "%.0f\n", time()*1000')
  pkgs=$(cd "$ZN_ROOT" && GOCACHE="$cache" GOTELEMETRY=off go -C z-nile/go run ./cmd/goaffected --repo-root "$ZN_ROOT" z-nile/go/cmd/sigguard/main.go) || {
    echo "cmd/goaffected failed on leaf input"
    return 1
  }
  [[ "$pkgs" == "./cmd/sigguard" ]] || {
    echo "expected ./cmd/sigguard for leaf change, got: $pkgs"
    return 1
  }
  (cd "$ZN_ROOT" && GOCACHE="$cache" GOTELEMETRY=off pickman_signal_jail -- go -C z-nile/go test -count=1 "$pkgs") || return 1
  t1=$(perl -MTime::HiRes=time -e 'printf "%.0f\n", time()*1000')
  leaf_ms=$((t1 - t0))
  echo "leaf affected Go test: ${leaf_ms}ms (budget < 3000ms)"
  if ((leaf_ms >= 3000)); then
    echo "FAIL: single-leaf affected Go run took ${leaf_ms}ms (limit < 3000ms)"
    return 1
  fi

  # 2. Full uncached Go test run: go test -count=1 ./... < 12.0s
  local load
  load=$(sysctl -n vm.loadavg 2>/dev/null || uptime)
  t0=$(perl -MTime::HiRes=time -e 'printf "%.0f\n", time()*1000')
  (cd "$ZN_ROOT/z-nile/go" && GOCACHE="$cache" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s ./...) || return 1
  t1=$(perl -MTime::HiRes=time -e 'printf "%.0f\n", time()*1000')
  local full_ms=$((t1 - t0))
  echo "full Go test ./...: ${full_ms}ms (budget < 12000ms; host load: $load)"
  if ((full_ms >= 12000)); then
    echo "FAIL: full Go test ./... took ${full_ms}ms (limit < 12000ms; host load: $load)"
    return 1
  fi
}

check "AC1: goaffected computes exact reverse-dependency closure, testdata/test scoping, watched scripts, and fail-closed fallbacks" lune run tests/run -- "$A/goaffected-dag.spec.luau"
check "AC2: check.sh narrows Go tests in --affected/--static, preserves --full/watch-net/sigguard/signal-jail/go_test_flags, and fails closed" lune run tests/run -- "$A/gate-go-affected.spec.luau"
check "AC3: porttest, host, cmd/zn, payload, and slow internal/cmd suites use isolated temp dirs, CoW/sync.Once templates, and t.Parallel()" lune run tests/run -- "$A/parallel-go-suites.spec.luau"
check "AC4: z-nile/go passes hygiene and doc-comment checks and zz-test/zz-arch document Go affected selection" lune run tests/run -- "$A/docs-and-hygiene.spec.luau"
check "AC5: warm-cache incremental leaf Go run finishes under 3s and full Go test run finishes under 12s" check_latency_budgets

finish
