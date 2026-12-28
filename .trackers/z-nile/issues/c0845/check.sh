#!/usr/bin/env bash
# Acceptance checks for c0845. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `zn done`, promoted to z-nile/tests/acceptance/c0845 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0845"
FENCE="$PWD/lib/fence.sh"
F0533="$PWD/tests/acceptance/f0533"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0845-gotest.XXXXXX") || return 1
  (source "$FENCE" && ZN_ROOT="$(dirname "$PWD")" && export ZN_ROOT && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

f0533_baseline() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0845's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$F0533/report_test.go" "$F0533/docs_test.go") ]] || {
    echo "gofmt -l is not empty for narrowed f0533 test files" >&2
    return 1
  }
  accept "$F0533/fixture_test.go" "$F0533/report_test.go" -run '^TestF0533DreamRefusesAnotherWindow$' &&
    accept "$F0533/fixture_test.go" "$F0533/docs_test.go" -run '^TestF0533DocsNameDream$'
}

check "AC1: f0533/report_test.go::TestF0533DreamRefusesAnotherWindow rejects malformed --since 7 with exit 2, stderr mentioning --since, and no report written, without rejecting 30d/2d or pinning the old wording" \
  accept "$A/narrow_test.go" -run '^TestC0845AC1ReportNarrowsRefusal$'
check "AC2: f0533/docs_test.go::TestF0533DocsNameDream accepts either 1d|7d or <N><d|w|m|q|y> in the dream row of zz-rules/SKILL.md while retaining required anchors" \
  accept "$A/narrow_test.go" -run '^TestC0845AC2DocsAcceptDreamSinceRanges$'
check "AC3: The edited f0533/{report_test,docs_test}.go files pass gofmt -l, compile individually with fixture_test.go, and pass TestF0533DreamRefusesAnotherWindow and TestF0533DocsNameDream on the current checkout" \
  f0533_baseline

finish