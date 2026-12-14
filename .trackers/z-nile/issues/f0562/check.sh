#!/usr/bin/env bash
# Acceptance checks for f0562. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0562 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0562"

check "AC1: Go hygiene, pure internal/explainer extraction and internal/stageproof status, hooks, and Go unit suites" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/explainer_extract_hygiene_test.go"
check "AC2: End-to-end POST /api/approve explainer validation, staged-only auto-landing, approvals.json, and CLI guard preservation" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/web_approve_explainer_autoland_test.go"
check "AC3: Browser SPA SVG sanitizer, inline explainer and staged.md walkthrough, landed feedback, WCAG AA, and UI regressions" \
  env ZN_APP_DIR="$PWD/app" node --test "$A/app-explainer-staged.test.mjs"
check "AC4: zz-rules web approve explainer/auto-land documentation, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF "explainer.html" skills/zz-rules/SKILL.md &&
    grep -qF "staged.md" skills/zz-rules/SKILL.md &&
    grep -qF "POST /api/approve" skills/zz-rules/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
