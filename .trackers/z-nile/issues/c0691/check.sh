#!/usr/bin/env bash
# Acceptance checks for c0691. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0691 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0691"

ac3_go_and_specs() {
  (
    source "$PWD/lib/fence.sh"
    source "$PWD/lib/goenv.sh"
    GOCACHE=$(go_shared_cache "$PWD/.cache/go-build") || exit 1
    export GOCACHE
    cd "$PWD/go" || exit 1
    pickman_signal_jail -- go test -count=1 \
      ./cmd/zn/... \
      ./cmd/znlive/... \
      ./internal/cmd/approve/... \
      ./internal/cmd/closecmd/... \
      ./internal/cmd/deliveryutil/... \
      ./internal/cmd/done/... \
      ./internal/cmd/finish/... \
      ./internal/cmd/guardutil/... \
      ./internal/cmd/hook/... \
      ./internal/cmd/land/... \
      ./internal/cmd/newcmd/... \
      ./internal/cmd/proofcache/... \
      ./internal/cmd/provenance/... \
      ./internal/cmd/query/... \
      ./internal/cmd/release/... \
      ./internal/cmd/remap/... \
      ./internal/cmd/renumber/... \
      ./internal/cmd/restack/... \
      ./internal/cmd/rework/... \
      ./internal/cmd/salvage/... \
      ./internal/cmd/specs/... \
      ./internal/cmd/spend/... \
      ./internal/cmd/start/... \
      ./internal/cmd/stateutil/... \
      ./internal/cmd/status/... \
      ./internal/cmd/watchcmd/... \
      ./internal/livecmd/... \
      ./internal/modelstep/... \
      ./internal/porttest/... \
      ./internal/proc/... \
      ./internal/proofcache/... \
      ./internal/staticcache/... \
      ./internal/testpool/... \
      ./internal/where/...
  ) || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/tooling/repo-fence.spec.luau \
    tests/tooling/agy-progress.spec.luau \
    tests/tooling/settings.spec.luau \
    tests/tooling/fence-every-home.spec.luau \
    tests/acceptance/c0055/setup-run.spec.luau \
    tests/acceptance/c0058/fence.spec.luau \
    tests/acceptance/c0076/sweeper.spec.luau \
    tests/acceptance/c0077/cache-paths.spec.luau \
    tests/acceptance/c0114/guards.spec.luau \
    tests/acceptance/c0120/homes.spec.luau \
    tests/acceptance/c0172/narrowed.spec.luau \
    tests/acceptance/c0191/docs.spec.luau \
    tests/acceptance/c0191/runner-cpu.spec.luau \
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

check "AC1: no live legacy env vars remain in z-nile/ or post-steps.sh and fencerules/porttest mirror match" lune run tests/run -- "$A/env-rename.spec.luau"
check "AC2: renamed ZN_* env vars work with no legacy shims and fence.sh allows ZN_TEST_POOL and ZN_TEST_GO" lune run tests/run -- "$A/runtime-behavior.spec.luau"
check "AC3: affected Go packages and pinned/guard/fence/hook/doc acceptance specs pass under ZN_*" ac3_go_and_specs

finish
