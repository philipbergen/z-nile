#!/usr/bin/env bash
# Acceptance checks for f0482. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0482 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0482"

run_go_ac2() {
  source lib/goenv.sh
  cd go
  GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 ./internal/agentenv ./internal/tty ./internal/web ./cmd/znlive &&
    GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 -run '^$' ./cmd/zn &&
    GOCACHE="$ZN_ROOT/.cache/go-build" go vet ./internal/agentenv ./internal/tty ./internal/web ./cmd/znlive ./cmd/zn
}

run_reg_ac5() {
  local extra=()
  if [[ -d tests/acceptance/f0481 ]]; then
    for f in tests/acceptance/f0481/*.spec.luau; do
      [[ -e $f ]] && extra+=("$f")
    done
  fi
  lune run tests/run -- \
    tests/tooling/app-cli.spec.luau \
    tests/tooling/app-copy.spec.luau \
    tests/tooling/app-links.spec.luau \
    tests/tooling/app-md.spec.luau \
    tests/tooling/approval-facts.spec.luau \
    tests/tooling/approve-hook.spec.luau \
    tests/tooling/approve-walk.spec.luau \
    tests/tooling/approve.spec.luau \
    tests/tooling/agentenv.spec.luau \
    tests/acceptance/c0077/cache-paths.spec.luau \
    tests/acceptance/c0191/boundcmd.spec.luau \
    "${extra[@]}"
}

check "AC1: ./zn app --owner TTY, agentenv parity, token lifecycle, and read-only default" lune run tests/run -- "$A/owner-token.spec.luau" "$A/agentenv-go.spec.luau"
check "AC2: Go security guards and reviewed route pins pass" run_go_ac2
check "AC3: end-to-end POST actions approve, answer, rework, and ideas" lune run tests/run -- "$A/post-actions.spec.luau"
check "AC4: browser SPA gold-e UI, closure token, keyboard, XSS, and WCAG 2.1 AA" lune run tests/run -- "$A/app-owner-ui.spec.luau"
check "AC5: existing app, approve, agentenv, and repo guard suites stay green" run_reg_ac5

finish
