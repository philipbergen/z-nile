#!/usr/bin/env bash
# Acceptance checks for c0735. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0735 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0735"
FENCE="$PWD/lib/fence.sh"
F0533="$PWD/tests/acceptance/f0533"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0735-gotest.XXXXXX") || return 1
  (source "$FENCE" && ZN_ROOT="$(dirname "$PWD")" && export ZN_ROOT && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

f0533_baseline() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0735's acceptance folder holds a .luau file: z-nile work is Go only" >&2
    return 1
  }
  [[ -z $(gofmt -l "$F0533/report_test.go" "$F0533/evalcases_test.go" "$F0533/docs_test.go") ]] || {
    echo "gofmt -l is not empty for narrowed f0533 test files" >&2
    return 1
  }
  accept "$F0533/fixture_test.go" "$F0533/report_test.go" -run '^TestF0533DreamWritesOnlyTheDatedReport$' &&
    accept "$F0533/fixture_test.go" "$F0533/evalcases_test.go" -run '^TestF0533EvalCaseHeadFromTheRound$' &&
    accept "$F0533/fixture_test.go" "$F0533/docs_test.go" -run '^TestF0533DocsNameDream$'
}

check "AC1: f0533/report_test.go::TestF0533DreamWritesOnlyTheDatedReport passes when ./zn dream creates and pushes refs/heads/dream-log and still fails if another ref, HEAD, the index, or a file outside .cache changes" \
  accept "$A/narrow_test.go" -run '^TestC0735AC1ReportAllowsDreamLogOnly$'
check "AC2: f0533/evalcases_test.go::TestF0533EvalCaseHeadFromTheRound passes when ./zn dream creates and pushes refs/heads/dream-log and still fails if any other ref (such as refs/z-nile/evals/*) is written" \
  accept "$A/narrow_test.go" -run '^TestC0735AC2EvalCasesAllowsDreamLogOnly$'
check "AC3: f0533/docs_test.go::TestF0533DocsNameDream accepts both the current zz-rules/SKILL.md text and f0725's updated refs/heads/dream-log / (f0533, f0725) text while still failing when required anchors are removed" \
  accept "$A/narrow_test.go" -run '^TestC0735AC3DocsAcceptF0725Wording$'
check "AC4: The edited f0533/{report_test,evalcases_test,docs_test}.go files pass gofmt -l, compile individually with fixture_test.go, and pass TestF0533DreamWritesOnlyTheDatedReport, TestF0533EvalCaseHeadFromTheRound, and TestF0533DocsNameDream on the current checkout" \
  f0533_baseline

finish
