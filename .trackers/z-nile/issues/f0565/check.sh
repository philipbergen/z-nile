#!/usr/bin/env bash
# Acceptance checks for f0565. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `./zn done`, promoted to z-nile/tests/acceptance/f0565 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0565"

check "AC1: Go hygiene, pure internal/contractdiff imports, exported doc comments, daemon boundary, and Go unit suites" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "14ee84f0b8eec2a6f2c8fa28efedb2c62f98963d9849792bbb8c2b802664de08" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 -run ^TestAC1_ContractDiffPureFlowFactsAndGoHygiene$ "$1"
  ' _ "$A/contractdiff_hygiene_test.go"
check "AC2: End-to-end GET /api/flow, plan bands, cycles, topological layer ordering, and f0446 zero-estimation stats rollups" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "ba72cd0c6c54e9dc6a5460dfb46f10d0d6848962991483662ab9df332bac8eea" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 -run ^TestAC2_FlowEndpointAndF0446StatsRollups$ "$1"
  ' _ "$A/flow_item_raft_api_test.go"
check "AC3: End-to-end zn item --json, GET /api/item/<id> unclipped reader, SVG re-sanitization, and post-approval contract diffs" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "ba72cd0c6c54e9dc6a5460dfb46f10d0d6848962991483662ab9df332bac8eea" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 -run ^TestAC3_OnDemandUnclippedItemReaderAndDiffs$ "$1"
  ' _ "$A/flow_item_raft_api_test.go"
check "AC4: End-to-end POST /api/raft (new, fold, unfold, stop), owner-token/agentenv/PreToolUse guards, and narrow publish" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "ba72cd0c6c54e9dc6a5460dfb46f10d0d6848962991483662ab9df332bac8eea" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    cd go && go test -v -count=1 -run ^TestAC4_OwnerRaftEndpointPublishAndGuards$ "$1"
  ' _ "$A/flow_item_raft_api_test.go"
check "AC5: Browser SPA live Flow watershed, Designs/Rafts/Tickets, unclipped Reader, approvals.diff, mock retirement, XSS, WCAG AA, and APP_NODE regressions" \
  bash -c '
    got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$1" | shasum -a 256 | cut -d" " -f1)
    if [[ "$got" != "e981e0ebb74e8ae21fcf6106c96e73bdaa965f9916b80514714134fb534d2d04" ]]; then
      echo "digest mismatch for $1: got $got" >&2
      exit 1
    fi
    env ZN_APP_DIR="$PWD/app" ZN_REPO_ROOT="$ZN_ROOT" node --test "$1"
  ' _ "$A/app-watershed-reader-diff.test.mjs"
check "AC6: zz-rules docs for item/flow/raft/diff, z-raft <R-id> docs, zero .luau files in acceptance/, app-surfaces gate check, and Go watch coverage" \
  bash -c '
    grep -qF "GET /api/flow" skills/zz-rules/SKILL.md &&
    grep -qF "GET /api/item/" skills/zz-rules/SKILL.md &&
    grep -qF "POST /api/raft" skills/zz-rules/SKILL.md &&
    grep -qF "zn item" skills/zz-rules/SKILL.md &&
    grep -qF "z-raft <R-id>" skills/z-raft/SKILL.md &&
    ! find "$1" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    node tests/tooling/app-surfaces.node.js app "$ZN_ROOT" &&
    (cd go && go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
  ' _ "$A"

finish
