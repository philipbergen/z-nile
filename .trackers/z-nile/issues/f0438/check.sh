#!/usr/bin/env bash
# Acceptance checks for f0438. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0438 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0438"

check "AC1: Go hygiene, pure internal/attachments, publish/boundcmd/web/livecmd/brief/board hooks, and Go unit suites" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "c2c3be3856ab6352cfbaaf7b42c6ff953fd8cb9eb3e5da83e276039252e56991" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/attachments_hygiene_test.go"
check "AC2: End-to-end CLI --attach, land, ContractHash invariance, static board, approval walk, design/build briefs, lifecycle moves, and POST/GET attachment daemon routes" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "50f3db960bd9610a8cd0b6c388a599ca72dd5ba96b861440d5cf9b5e0d6bda1f" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/attachments_e2e_test.go"
check "AC3: Browser SPA live ideas.attach surface, drag-and-drop/paste upload, client refusals, inline image/Markdown/sandboxed HTML previews across Ideas/Designs/Approvals, WCAG AA, and UI regressions" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "67b3c86e5ac4bdf66acd8a55965ddba13e1f484a89f103e0b8a4943cf10b3109" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    ZN_APP_DIR="$PWD/app" ZN_REPO_ROOT="$ZN_ROOT" node --test "$1"
  ' _ "$A/app-attachments-ui.test.mjs"
check "AC4: zz-rules and z-idea attachment docs, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF "/api/ideas/attach" skills/zz-rules/SKILL.md &&
    grep -qF "/api/attachment/" skills/zz-rules/SKILL.md &&
    grep -qF -- "--owner-attach" skills/zz-rules/SKILL.md &&
    grep -qF "attachments/" skills/zz-rules/SKILL.md &&
    grep -qF -- "--attach" skills/z-idea/SKILL.md &&
    grep -qF "attachments/" skills/z-idea/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
