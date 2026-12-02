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
  GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 ./internal/agentenv ./internal/tty ./internal/web ./internal/livecmd ./cmd/znlive &&
    GOCACHE="$ZN_ROOT/.cache/go-build" go test -count=1 -run '^$' ./cmd/zn &&
    GOCACHE="$ZN_ROOT/.cache/go-build" go vet ./internal/agentenv ./internal/tty ./internal/web ./internal/livecmd ./cmd/znlive ./cmd/zn
}

run_reg_ac5() {
  local extra=()
  local f481="$ZN_ROOT/z-nile/tests/acceptance/f0481"
  if [[ -d $f481 ]]; then
    local f
    for f in "$f481"/*.spec.luau; do
      [[ -e $f ]] && extra+=("${f#"$ZN_ROOT/z-nile/"}")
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
    tests/tooling/readycheck.spec.luau \
    tests/tooling/work-graph.spec.luau \
    tests/tooling/theme-write.spec.luau \
    tests/acceptance/c0053/publish.spec.luau \
    tests/acceptance/c0077/cache-paths.spec.luau \
    tests/acceptance/c0081/publish-guard.spec.luau \
    tests/acceptance/c0191/boundcmd.spec.luau \
    tests/acceptance/c0193/scanners.spec.luau \
    ${extra[@]+"${extra[@]}"}
}

check "AC1: ./zn app --owner TTY, agentenv parity, worktree page, token lifecycle, and read-only default" lune run tests/run -- "$A/owner-token.spec.luau" "$A/agentenv-go.spec.luau"
check "AC2: Go security guards and reviewed route pins pass" run_go_ac2
check "AC3: end-to-end POST actions approve, answer, rework, ideas, and dispatched-starter recovery" lune run tests/run -- "$A/post-actions.spec.luau"
check "AC4: browser SPA gold-e UI, synchronous closure token, read-only zero buttons, 401 downgrade, keyboard, XSS, and WCAG 2.1 AA" lune run tests/run -- "$A/app-owner-ui.spec.luau"
check "AC5: existing app, approve, publish, work, agentenv, scanner, and repo guard suites stay green" run_reg_ac5

finish
