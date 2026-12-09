#!/usr/bin/env bash
# Acceptance checks for f0566. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0566 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0566"

check "AC1: Go hygiene, pure work queue facts and claim classification, web isolation, hooks, and Go unit suites" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/work_queue_hygiene_test.go"
check "AC2: End-to-end GET /api/queue, GET /api/state silent flags, POST /api/claims/release, guard-bash, and POST /api/workers/spawn" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/workers_claims_spawn_test.go"
check "AC3: Browser SPA live #/workers queue, silent/expired claims, release/spawn controls, 409/401/read-only, WCAG AA, and UI regressions" \
  env ZN_APP_DIR="$PWD/app" node --test "$A/app-workers-queue-claims.test.mjs"
check "AC4: zz-rules worker queue/claims/spawn documentation, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF "/api/queue" skills/zz-rules/SKILL.md &&
    grep -qF "/api/claims/release" skills/zz-rules/SKILL.md &&
    grep -qF "/api/workers/spawn" skills/zz-rules/SKILL.md &&
    grep -qF -- "--owner-release" skills/zz-rules/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
