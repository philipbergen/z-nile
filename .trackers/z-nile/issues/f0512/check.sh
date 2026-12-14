#!/usr/bin/env bash
# Acceptance checks for f0512. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0512 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0512"

check "AC1: Go hygiene, internal/stageproof, exhaustive staged.md hooks, and Go unit suites" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/stageproof_hygiene_test.go"
check "AC2: End-to-end staging lifecycle, rollback, idempotency, work next, and edge guards" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/stage_lifecycle_test.go"
check "AC3: End-to-end merge-on-approve, proof invalidation, stale-main fallback, restack, and --apply" \
  bash -c 'cd go && go test -v -count=1 "$1"' _ "$A/approve_autoland_test.go"
check "AC4: Skill docs, pinned sentences, zero .luau files in acceptance/, and Go watch coverage" \
  bash -c '
    grep -qF -- "--stage" skills/zz-rules/SKILL.md &&
    grep -qF "staged.md" skills/zz-rules/SKILL.md &&
    grep -qF -- "| approve | \`./zn approve <issue-id> [--check\\|--publish]\` | one command, with a terminal on stdin, and not while \`ZN_DISPATCH\` is set." skills/zz-rules/SKILL.md &&
    grep -qF -- "--stage" skills/zz-execute/SKILL.md &&
    grep -qF "runs \`./zn approve <id>\` for each member, from anywhere in the checkout (it records in the raft'\''s worktree, on its top layer, and pushes that layer)" skills/zz-execute/SKILL.md &&
    grep -qF "immediately run \`./zn done <R-id>\`" skills/z-approve/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
