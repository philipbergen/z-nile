#!/usr/bin/env bash
# Acceptance checks for f0563. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0563 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0563"

check "AC1: Go hygiene, pure internal/ideawork, publish/boundcmd/work/land/livefacts/web hooks, and Go unit suites" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "6da47b4f9d806b433d7ba2f0ee5daa137d789fef283a1cd6fc81d7c4e64cd33c" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/ideawork_hygiene_test.go"
check "AC2: End-to-end POST /api/ideas queued maturation, work next, zn idea --mature + land, GET /api/ideas/list, and POST /api/ideas/{edit,challenge}" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "167b90fe018b92392dd98f5d1b57f83075525ebc0528a3fcf18129bb836c80c7" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 "$1"
  ' _ "$A/ideas_maturation_routes_test.go"
check "AC3: Browser SPA #/ideas workspace, filters, owner edit with Scope decision, re-challenge, 409/401/read-only, WCAG AA, and UI regressions" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "59aaf3c27c900cb498ae7b916ef40e617d84525e2aa161f6b019cd0f8769b70b" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    ZN_APP_DIR="$PWD/app" node --test "$1"
  ' _ "$A/app-ideas-workspace.test.mjs"
check "AC4: z-work and zz-rules idea maturation/workspace docs, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF -- "--mature" skills/z-work/SKILL.md &&
    grep -qF "idea: queued" skills/zz-rules/SKILL.md &&
    grep -qF "/api/ideas/edit" skills/zz-rules/SKILL.md &&
    grep -qF "/api/ideas/challenge" skills/zz-rules/SKILL.md &&
    grep -qF "/api/ideas/list" skills/zz-rules/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
