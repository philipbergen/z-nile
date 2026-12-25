#!/usr/bin/env bash
# Acceptance checks for f0767. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0767 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0767"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t bad rc=0
  bad=$(gofmt -l "$A/approvallessons_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0767-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/approvallessons_test.go"
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestAC' "$t.out"; then
    echo "no TestAC case ran" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

check "AC1: ./zn lessons --approval surfaces matching owner rejection and approval patterns and supports word queries and --limit" \
  run_ac ac1 '^TestAC1_LessonsApprovalMatchesSimilarTicketAndWords$'
check "AC2: ./zn lessons --approval reads strictly from origin/main, handles empty and malformed history cleanly, and rejects invalid flags" \
  run_ac ac2 '^TestAC2_LessonsApprovalIgnoresLocalEditsAndHandlesEmptyOrBadHistory$'
check "AC3: ./zn approve --walk <id> --queue includes approval & rejection lessons in brief.md when matched, omits when empty, and leaves verdicts unchanged" \
  run_ac ac3 '^TestAC3_ApproveBriefSurfacesApprovalLessonsAndOmitsWhenEmpty$'
check "AC4: surfacing approval lessons leaves approval-rules.toml and digest.tsv untouched and ignores outcomes.md and AI review files" \
  run_ac ac4 '^TestAC4_NonGoalRuleGateAndDigestUntouched$'
check "AC5: z-design and z-approve skills document the approval lessons consumer without adding rule-promotion instructions" \
  run_ac ac5 '^TestAC5_DesignAndApproveSkillsDocumentConsumer$'

finish
