#!/usr/bin/env bash
# Acceptance checks for c0693. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0693 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0693"
FENCE="$PWD/lib/fence.sh"
GO="$PWD/go"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

prep_work() {
  [[ -n $WORK && -d $WORK ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/c0693-check.XXXXXX") || return 1
}

twins_and_goldens() {
  cmp "$PWD/tests/acceptance/c0594/port_cases_run_test.go" "$GO/internal/porttest/port_cases_run_test.go" || return 1
  cmp "$PWD/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt" "$GO/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt" || return 1
  prep_work || return 1
  local log="$WORK/ac1.log"
  (source "$FENCE" && cd "$GO" && GOTELEMETRY=off C0693_TOP="$ZN_ROOT" C0693_HERE="$HERE" pickman_signal_jail -- \
    go test -count=1 -v -run '^TestC0693AC1_' "$A/overrides_test.go") >"$log" 2>&1 || {
    tail -n 60 "$log"
    return 1
  }
  grep -q -- '--- PASS: TestC0693AC1_TwinsAndGoldens' "$log" || {
    tail -n 60 "$log"
    return 1
  }
}

narrowed_specs() {
  prep_work || return 1
  local log="$WORK/ac2.log"
  (source "$FENCE" && cd "$GO" && GOTELEMETRY=off C0693_TOP="$ZN_ROOT" C0693_HERE="$HERE" pickman_signal_jail -- \
    go test -count=1 -v -run '^TestC0693AC2_' "$A/overrides_test.go") >"$log" 2>&1 || {
    tail -n 60 "$log"
    return 1
  }
  grep -q -- '--- PASS: TestC0693AC2_NarrowedSpecs' "$log" || {
    tail -n 60 "$log"
    return 1
  }
}

live_go_checks() {
  prep_work || return 1
  local unfmt
  unfmt=$(gofmt -l \
    "$A/overrides_test.go" \
    "$PWD/tests/acceptance/c0594/port_cases_run_test.go" \
    "$GO/internal/porttest/port_cases_run_test.go" \
    "$PWD/tests/acceptance/f0618/ac6_dispatch_test.go") && [[ -z $unfmt ]] || {
    echo "gofmt: $unfmt"
    return 1
  }
  (cd "$GO" && GOTELEMETRY=off go vet ./internal/porttest) || return 1

  # Build zn once in WORK for standalone c0594 golden verification.
  (cd "$GO" && GOTELEMETRY=off go build -buildvcs=false -o "$WORK/zn" ./cmd/zn) || return 1

  local log="$WORK/ac3-port.log"
  (source "$FENCE" && cd "$GO" && GOTELEMETRY=off pickman_signal_jail -- \
    go test -count=1 -v -timeout 600s -run '^TestPortGolden$/^dispatch$/^(tripwire-main|tripwire)$' ./internal/porttest) >"$log" 2>&1 || {
    tail -n 80 "$log"
    return 1
  }
  grep -qF -- '--- PASS: TestPortGolden/dispatch/tripwire-main (' "$log" &&
    grep -qF -- '--- PASS: TestPortGolden/dispatch/tripwire (' "$log" || {
    tail -n 80 "$log"
    return 1
  }

  # Standalone c0594 promoted copy check.
  local slog="$WORK/ac3-c0594.log"
  local c594="$PWD/tests/acceptance/c0594"
  (source "$FENCE" && cd "$c594" && GOTELEMETRY=off ZN_PORT_BIN="$WORK/zn" ZN_PORT_GOLDEN="$c594" ZN_PORT_CAPTURE= ZN_PORT_AGAIN= \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -run '^TestPortGolden$/^dispatch$/^tripwire-main$' \
    port_golden_test.go port_cases_test.go port_cases_run_test.go) >"$slog" 2>&1 || {
    tail -n 80 "$slog"
    return 1
  }
  grep -qF -- '--- PASS: TestPortGolden/dispatch/tripwire-main (' "$slog" || {
    tail -n 80 "$slog"
    return 1
  }

  # f0618 dispatch tests in a temp copy of z-nile/go.
  local gcopy="$WORK/go" flog="$WORK/ac3-f0618.log"
  rm -rf -- "$gcopy"
  cp -R "$GO" "$gcopy" || return 1
  cp "$PWD/tests/acceptance/f0618/porttest_helpers_test.go" "$gcopy/internal/porttest/f0618_porttest_helpers_test.go" || return 1
  cp "$PWD/tests/acceptance/f0618/ac6_dispatch_test.go" "$gcopy/internal/porttest/f0618_ac6_dispatch_test.go" || return 1
  (source "$FENCE" && cd "$gcopy" && GOTELEMETRY=off F0618_TOP="$ZN_ROOT" pickman_signal_jail -- \
    go test -count=1 -v -timeout 600s -run '^TestF0618AC6_Dispatch(OwnTargetTrips|Tripwire)$' ./internal/porttest) >"$flog" 2>&1 || {
    tail -n 80 "$flog"
    return 1
  }
  grep -q -- '--- PASS: TestF0618AC6_DispatchOwnTargetTrips' "$flog" &&
    grep -q -- '--- PASS: TestF0618AC6_DispatchTripwire' "$flog" || {
    tail -n 80 "$flog"
    return 1
  }
}

luau_lint_and_specs() {
  local specs=(
    tests/acceptance/d0518/watch-passed-tripwire.spec.luau
    tests/acceptance/d0537/pr-merged-fallback.spec.luau
    tests/acceptance/f0612/bind-vet.spec.luau
  )
  ! compgen -G "$A/*.luau" >/dev/null || {
    echo "acceptance/ holds unexpected .luau files"
    return 1
  }
  stylua --check "${specs[@]}" || return 1
  selene "${specs[@]}" || return 1
  # d0518:143 and f0612:763 (untouched wrapper-refusal cases) already fail exit 5 on main after f0618 moved
  # z-design into h.f.main; run d0537 at runtime here (G2).
  ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/d0537/pr-merged-fallback.spec.luau
}

check "AC1: c0594 and porttest twins match byte-for-byte, tripwire-main pins exit 5 / tripwire with exact normalization, dirty tripwire is untouched, and no unrelated files changed" twins_and_goldens
check "AC2: d0518, d0537, f0612, and f0618 narrow unverified external pushes to exit 5 or 6 while keeping own-target and positive checks strict" narrowed_specs
check "AC3: gofmt, go vet, c0594 standalone and porttest tripwire goldens, and f0618 DispatchOwnTargetTrips/DispatchTripwire pass" live_go_checks
check "AC4: stylua and selene pass on all 3 edited Luau specs, no .luau in acceptance/, and d0537/pr-merged-fallback.spec.luau passes at runtime" luau_lint_and_specs

finish
