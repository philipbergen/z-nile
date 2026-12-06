#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0526"

check "AC1: Progress display skills protocol, post-steps hook, agy-status wrapper, and SETUP.md pass" \
  lune run tests/run -- "$A/skills-and-hooks.spec.luau"
check "AC2: znlive ANTIGRAVITY_CONVERSATION_ID, progress, session, and term pass" \
  lune run tests/run -- "$A/znlive-progress.spec.luau"
check "AC3: Go suite (gofmt, go vet, go test) passes" \
  bash -c 'cd "$ZN_ROOT/z-nile/go" && test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...'
check "AC4: skills check, doctor parity, cache-paths, boilerplate, and skill-renames guards pass" \
  bash -c 'cd "$ZN_ROOT" && ./zn skills --check && ./zn doctor --parity && cd "$ZN_ROOT/z-nile" && lune run tests/run -- tests/acceptance/c0077/cache-paths.spec.luau tests/acceptance/c0457/boilerplate.spec.luau tests/tooling/skill-renames.spec.luau'

finish
