#!/usr/bin/env bash
# Acceptance checks for f0432. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0432 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0432"

check "AC1: Go hygiene, nativeGoCommands registration, optional .models.toml [talk], and all 8 zn talk --check address kinds" \
  bash -c 'cd go && go test -v -count=1 -run ^TestAC1_ "$1"' _ "$A/talk_cli_test.go"
check "AC2: zn talk context-pack isolation, fixed CLI argv table, --note-file one-shot delete, and --window .command/Linux launcher" \
  bash -c 'cd go && go test -v -count=1 -run ^TestAC2_ "$1"' _ "$A/talk_cli_test.go"
check "AC3: POST /api/talk X-Zn-Token guards + 1/5s & 6/10m rate limits, GET /board, and zn app --owner --board" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/talk_web_test.go"
check "AC4: Local app (live.js), local board (board.html), and published board Talk/Copy/launch controls and UI regressions" \
  env ZN_APP_DIR="$PWD/app" ZN_HOME="$PWD" node --test "$A/talk-ui.test.mjs"
check "AC5: zz-rules talk & app --board docs, Go watch-file coverage, and zero .luau/.spec.luau acceptance files" \
  bash -c 'grep -q "| talk | \`./zn talk " skills/zz-rules/SKILL.md && grep -q -- "--board" skills/zz-rules/SKILL.md && ! find "$1" -name "*.spec.luau" -o -name "*.luau" | grep -q . && (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)' _ "$A"

finish
