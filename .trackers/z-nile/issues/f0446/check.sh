#!/usr/bin/env bash
# Acceptance checks for f0446. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0446 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0446"
FENCE="$PWD/lib/fence.sh"

run_go_ac() {
  local file=$1 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -v -count=1 "$A/$file"
  )
}

check "AC1: Go hygiene, pure internal/stats, internal/web boundary, god.stats mock removed, wiring hooks, and Go unit suites" \
  run_go_ac stats_hygiene_test.go
check "AC2: Native Go spend/record/stats measures, 22-col (col-12 work_profile)+13-col+12-col TSV, 3-kind rework, 13 slices, cache_hit_pct, lifecycle, quality shares, and raft refusal" \
  run_go_ac stats_measures_and_rework_test.go
check "AC3: Native Go live emit telemetry, GET /api/stats, same-origin POST /api/stats/views, CLI saved views, and SSE live updates" \
  run_go_ac stats_web_and_live_test.go
check "AC4: God View slide-in god.stats live pane (live.js, mock deleted from index.html), 10 timeline presets, raft member-ticket scoping, SVG charts, saved views, WCAG AA, and zero storage" \
  env ZN_APP_DIR="$PWD/app" node --test "$A/stats-explorer-ui.test.mjs"
check "AC5: zz-rules and zz-stats documentation, zero .luau/.spec.luau files in acceptance/, and Go watch-file coverage" \
  bash -c '
    grep -qF "./zn stats" skills/zz-rules/SKILL.md &&
    grep -qF "./zn stats" skills/zz-stats/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (source "$2" && cd go && GOTELEMETRY=off GOTOOLCHAIN=local pickman_signal_jail -- go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A" "$FENCE"

finish
