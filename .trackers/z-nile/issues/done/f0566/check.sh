#!/usr/bin/env bash
# Acceptance checks for f0566. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0566 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0566"
FENCE="$PWD/lib/fence.sh"

run_ac1() {
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  source "$FENCE" &&
    (cd go && pickman_signal_jail -- go test -v -count=1 "$A/work_queue_hygiene_test.go")
}

run_ac2() {
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  source "$FENCE" &&
    (cd go && pickman_signal_jail -- go test -v -count=1 -timeout 240s "$A/workers_claims_spawn_test.go")
}

run_ac3() {
  env ZN_APP_DIR="$PWD/app" node --test "$A/godview-run-controls.test.mjs"
}

run_ac4() {
  grep -qF "/api/queue" skills/zz-rules/SKILL.md &&
    grep -qF "/api/trail" skills/zz-rules/SKILL.md &&
    grep -qF "/api/claims/release" skills/zz-rules/SKILL.md &&
    grep -qF "/api/workers/spawn" skills/zz-rules/SKILL.md &&
    grep -qF "/api/run/control" skills/zz-rules/SKILL.md &&
    grep -qF -- "--owner-release" skills/zz-rules/SKILL.md &&
    ! find "$A" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (source "$FENCE" && cd go && pickman_signal_jail -- go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
}

check "AC1: Go hygiene, pure work queue facts and claim classification, daemon pause state, web isolation, hooks, and Go unit suites" run_ac1
check "AC2: End-to-end GET /api/queue, GET /api/state pause/silent flags, GET /api/trail, POST /api/claims/release, POST /api/workers/spawn, and POST /api/run/control" run_ac2
check "AC3: God View live god.run-controls and god.sidepane-run, queue frontier, silent/expired claims, trail tail, 409/401/read-only, WCAG AA, and UI regressions" run_ac3
check "AC4: zz-rules queue/trail/claims/spawn/run-control documentation, zero .luau files in acceptance/, and Go watch coverage" run_ac4

finish
