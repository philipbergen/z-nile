#!/usr/bin/env bash
# Acceptance checks for f0481. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0481 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0481"

check "AC1: Go tests pass for notifier, web collector, and daemon" bash -c 'source lib/goenv.sh && cd go && go test -count=1 ./internal/notify ./internal/web ./cmd/znlive && go test -count=1 ./...'
check "AC2: board refresh writes approvals.json first and skips unchanged" lune run tests/run -- "$A/refresh-approvals.spec.luau"
check "AC3: znlive notifier guards, non-blocking pokes, and single log messages" lune run tests/run -- "$A/live-notify.spec.luau"
check "AC4: live.js refresh sentences, title count, and desktop banners" lune run tests/run -- "$A/live-page-notify.spec.luau"
check "AC5: existing app, approve-walk, and theme-write suites stay green" lune run tests/run -- tests/tooling/app-cli.spec.luau tests/tooling/app-copy.spec.luau tests/tooling/app-links.spec.luau tests/tooling/app-md.spec.luau tests/tooling/approval-facts.spec.luau tests/tooling/approve-walk.spec.luau tests/tooling/theme-write.spec.luau tests/tooling/units-write.spec.luau

finish
