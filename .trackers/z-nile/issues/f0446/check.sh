#!/usr/bin/env bash
# Acceptance checks for f0446. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0446 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0446"

check "AC1: Go hygiene, pure internal/stats, internal/web boundary, wiring hooks, and Go unit suites" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/stats_hygiene_test.go"
check "AC2: Native Go spend/record/stats measures, 22-col+12-col TSV, 3-kind rework, 13 slices, cache_hit_pct, lifecycle, quality shares, and raft refusal" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/stats_measures_and_rework_test.go"
check "AC3: Native Go live emit telemetry, GET /api/stats, same-origin POST /api/stats/views, CLI saved views, and SSE live updates" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/stats_web_and_live_test.go"
check "AC4: Browser Stats Explorer SPA (live.js, index.html unchanged), SVG charts, saved views, SSE auto-refresh, WCAG AA, and zero storage" \
  env ZN_APP_DIR="$PWD/app" node --test "$A/stats-explorer-ui.test.mjs"
check "AC5: zz-rules and zz-stats documentation, zero .luau/.spec.luau files in acceptance/, and Go watch-file coverage" \
  bash -c '
    grep -qF "./zn stats" skills/zz-rules/SKILL.md &&
    grep -qF "./zn stats" skills/zz-stats/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
