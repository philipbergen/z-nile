#!/usr/bin/env bash
# Acceptance checks for f0482. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0482 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0482"

check "AC1: Go hygiene, single internal/agentenv + internal/tty + internal/questions, zero lunepin/.luau" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/agentenv_tty_test.go"
check "AC2: ./zn app --owner TTY/agentenv guards, canonical page, token lifecycle, HTTP POST guards, and PreToolUse hook" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/owner_token_test.go"
check "AC3: End-to-end POST /api/approve, /api/rework, /api/answer, and /api/ideas via native Go engine" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/post_actions_test.go"
check "AC4: Browser SPA token hygiene, WCAG 2.1 AA contrast, zero purple, 4 POST flows, 409/401, read-only, keys, and UI regressions" \
  env ZN_APP_DIR="$PWD/app" node --test "$A/app-owner-ui.test.mjs"
check "AC5: zz-rules app --owner documentation, Go watch-file coverage, and zero .spec.luau files" \
  bash -c 'grep -q "| app | \`./zn app \[--owner\]" skills/zz-rules/SKILL.md && ! find "$1" -name "*.spec.luau" -o -name "*.luau" | grep -q . && (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)' _ "$A"

finish
