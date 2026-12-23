#!/usr/bin/env bash
# Acceptance checks for f0482. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0482 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0482"

run_ac1() {
  local unfmt
  unfmt=$(gofmt -l "$A"/*.go) || return 1
  [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }
  (cd go && pickman_signal_jail -- go test -v -count=1 "$A/agentenv_tty_test.go")
}

run_ac2() {
  (cd go && pickman_signal_jail -- go test -v -count=1 "$A/owner_token_test.go")
}

run_ac3() {
  (cd go && pickman_signal_jail -- go test -v -count=1 "$A/post_actions_test.go")
}

run_ac4() {
  env ZN_APP_DIR="$PWD/app" node --test "$A/app-owner-ui.test.mjs"
}

run_ac5() {
  grep -q "| app | \`./zn app \[--owner\]" skills/zz-rules/SKILL.md &&
    ! find "$A" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && pickman_signal_jail -- go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
}

check "AC1: Go hygiene, single internal/agentenv + internal/tty + internal/questions, zero lunepin/.luau" run_ac1
check "AC2: ./zn app --owner TTY/agentenv guards, canonical page, token lifecycle, HTTP POST guards, and PreToolUse hook" run_ac2
check "AC3: End-to-end POST /api/approve, /api/rework, /api/answer, and /api/ideas via native Go engine" run_ac3
check "AC4: God View owner UI (god.outbox-approve live, token hygiene, WCAG AA, zero purple, 4 POST flows, 409/401, keys, XSS) and UI regressions" run_ac4
check "AC5: zz-rules app --owner documentation, Go watch-file coverage, and zero .spec.luau files" run_ac5

finish
