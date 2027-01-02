#!/usr/bin/env bash
# Acceptance checks for c0691. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0691 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0691"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

blackbox() {
  local n=$1 tmp log rc unfmt cache znbin="${C0691_ZN:-}"
  unfmt=$(gofmt -l "$A/c0691_test.go") || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed: $unfmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "FAIL: c0691 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache" || return 1
  tmp=$(mktemp -d "$PWD/.cache/c0691-ac$n.XXXXXX") || return 1
  log="$tmp/out.log"
  if [[ $n == 2 && -z $znbin ]]; then
    if ! (
      cd "$PWD/go" &&
        GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
          go build -o "$tmp/zn" ./cmd/zn
    ) >"$log" 2>&1; then
      tail -n 80 "$log"
      rm -rf "$tmp"
      return 1
    fi
    znbin="$tmp/zn"
  fi
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTMPDIR="$tmp" GOTELEMETRY=off GOTOOLCHAIN=local C0691_TOP="$ZN_ROOT" C0691_ZN="$znbin" \
        pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestC0691AC${n}_" "$A/c0691_test.go"
  ) >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestC0691AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -rf "$tmp"
    return 1
  fi
  rm -rf "$tmp"
}

ac3_go_and_specs() {
  local home="$PWD" cache unfmt
  cache=$(go_cache) || return 1
  unfmt=$(cd "$home/go" && gofmt -l .) || return 1
  if [[ -n $unfmt ]]; then
    echo "FAIL: gofmt needed in z-nile/go: $unfmt"
    return 1
  fi
  (
    source "$FENCE" &&
      cd "$home/go" &&
      GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local go vet ./... &&
      GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local go run ./cmd/sigguard . &&
      GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -count=1 -timeout 300s \
        ./cmd/zn/... \
        ./internal/cmd/gocache/... \
        ./internal/gocache/... \
        ./internal/livecmd/... \
        ./internal/modtest/... \
        ./internal/proofcache/... \
        ./internal/scratch/... \
        ./internal/staticcache/... \
        ./internal/testpool/... \
        ./internal/where/... \
        ./internal/znguards/...
  ) || return 1
  (
    source "$FENCE" &&
      cd "$home/go" &&
      GOCACHE="$cache" GOTELEMETRY=off GOTOOLCHAIN=local ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 120s -run '^TestAC2_DigestAndBlastRadius$' "$home/tests/acceptance/c0812/grandplan_guards_test.go"
  ) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/tooling/repo-fence.spec.luau \
    tests/tooling/agy-progress.spec.luau \
    tests/tooling/narrowed-godview-mock-pins.spec.luau \
    tests/tooling/fence-every-home.spec.luau \
    tests/acceptance/c0055/setup-run.spec.luau \
    tests/acceptance/c0058/fence.spec.luau \
    tests/acceptance/c0076/sweeper.spec.luau \
    tests/acceptance/c0077/cache-paths.spec.luau \
    tests/acceptance/c0114/guards.spec.luau \
    tests/acceptance/c0120/homes.spec.luau \
    tests/acceptance/c0132/killed-report.spec.luau \
    tests/acceptance/c0172/narrowed.spec.luau \
    tests/acceptance/c0191/docs.spec.luau \
    tests/acceptance/c0191/runner-cpu.spec.luau \
    tests/acceptance/c0194/docs.spec.luau \
    tests/acceptance/c0239/docs.spec.luau \
    tests/acceptance/c0467/slim-skills.spec.luau \
    tests/acceptance/c0581/docs.spec.luau \
    tests/acceptance/c0581/runner-suspended.spec.luau \
    tests/acceptance/c0611/hooks-routing.spec.luau \
    tests/acceptance/c0638/narrowed.spec.luau \
    tests/acceptance/d0603/signal-jail.spec.luau \
    tests/acceptance/d0653/skills-and-live-root.spec.luau \
    tests/acceptance/f0616/cow-scratch-isolation.spec.luau \
    tests/acceptance/f0616/runner-and-signal-jail.spec.luau
}

check "AC1: no live legacy env vars remain in z-nile/ or post-steps.sh and fencerules/znguards/porttest mirrors match" blackbox 1
check "AC2: renamed ZN_* env vars work with no legacy shims and fence.sh allows ZN_TEST_POOL and ZN_TEST_GO" blackbox 2
check "AC3: Go hygiene, core env/guard/gocache Go packages, done/f0630 digest check, and pinned/guard/fence/hook/doc acceptance specs pass under ZN_*" ac3_go_and_specs

finish
