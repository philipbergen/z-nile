#!/usr/bin/env bash
# Acceptance checks for c0754. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0754 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0754"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

run_ac_test() {
  local name="$1"
  local w="$PWD/.cache/c0754-go-$$-$RANDOM"
  local cache rc
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/cmd/guardutil/c0754_preflight_cache_test.go" "$A/preflight_cache_test.go" >"$w/overlay.json"
  (
    source "$FENCE" && cd "$PWD/go" &&
      GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
      pickman_signal_jail -- go test -count=1 -v -timeout 60s -overlay "$w/overlay.json" -run "^${name}$" ./internal/cmd/guardutil
  ) >"$w/out" 2>&1
  rc=$?
  cat "$w/out"
  if ((rc != 0)) || ! grep -q -- "--- PASS: ${name}" "$w/out" || grep -qE -- "--- (FAIL|SKIP): " "$w/out"; then
    rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

ac4() {
  local cache
  cache=$(go_cache) || return 1
  (
    source "$FENCE" && cd "$PWD/go" &&
      export GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false &&
      test -z "$(gofmt -l ./internal/cmd/guardutil)" &&
      test -z "$(gofmt -l "$A/preflight_cache_test.go")" &&
      pickman_signal_jail -- go vet ./internal/cmd/guardutil &&
      pickman_signal_jail -- go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 ./internal/cmd/guardutil ./internal/modtest
  ) || return 1
  if grep -q 'with zero caching' "$PWD/skills/zz-rules/SKILL.md"; then
    echo "skills/zz-rules/SKILL.md still says 'with zero caching'" >&2
    return 1
  fi
  grep -q 'model-preflight' "$PWD/skills/zz-rules/SKILL.md" || {
    echo "skills/zz-rules/SKILL.md missing model-preflight cache path" >&2
    return 1
  }
  grep -q '5-minute' "$PWD/skills/zz-rules/SKILL.md" || {
    echo "skills/zz-rules/SKILL.md missing 5-minute TTL" >&2
    return 1
  }
  local spec
  for spec in \
    "$PWD/tests/acceptance/c0494/doctor-models.spec.luau" \
    "$PWD/tests/acceptance/c0494/dispatch-preflight.spec.luau" \
    "$PWD/tests/acceptance/c0494/idea-preflight.spec.luau"; do
    grep -q 'ZN_MODEL_PREFLIGHT_CACHE' "$spec" || {
      echo "$spec missing ZN_MODEL_PREFLIGHT_CACHE" >&2
      return 1
    }
  done
}

check "AC1: PreflightTimeout is 60s, PreflightCacheTTL is 5m, and EvaluateCLI formats timeout as 60s" run_ac_test TestC0754AC1_TimeoutAndTTLContract
check "AC2: ProbeCLI caches valid probes for 5m under ZN_MODEL_PREFLIGHT_CACHE_DIR, invalidates on TTL expiry or binary change, and skips caching failures or unparseable stdout" run_ac_test TestC0754AC2_CacheReuseExpiryAndInvalidation
check "AC3: ProbeCLI runs guard before cache, honors bypass env vars, and fails closed on corrupt, mismatched, future-dated, oversized, or symlinked cache files" run_ac_test TestC0754AC3_GuardBypassAndFailClosedCache
check "AC4: guardutil and internal/modtest pass gofmt, go vet, sigguard, and go test -count=1, and zz-rules and c0494 overrides match" ac4

finish
