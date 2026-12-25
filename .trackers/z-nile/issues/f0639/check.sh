#!/usr/bin/env bash
# Acceptance checks for f0639. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0639 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0639"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t bad rc=0
  bad=$(gofmt -l "$A/digest_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0639-${name}.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/digest_test.go"
  ) >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestAC' "$t.out"; then
    echo "no TestAC case ran" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

check "AC1: unclassified tickets default to high-risk, unapproved/invalid/local rules never widen, and wrap refuses approval-rules.toml" \
  run_ac ac1 '^TestAC1_UnclassifiedDefaultsHighRiskAndConfigProtected$'
check "AC2: matching owner-approved low-risk rule forms one digest listing every covered ticket by id and title and writes digest.tsv" \
  run_ac ac2 '^TestAC2_MatchingApprovedRuleFormsOneDigest$'
check "AC3: notable tickets (open guess, reject in history, failed check) are excluded from the digest with exact reasons" \
  run_ac ac3 '^TestAC3_NotableTicketsExcludedFromDigest$'
check "AC4: digest ruling approves only seen verified tickets, drops drifted/unseen tickets, and records approval.md and provenance.md in one confirmation" \
  run_ac ac4 '^TestAC4_DigestApprovesOnlySeenVerifiedTickets$'
check "AC5: history-only rule proposals require human approval, refuse agent/non-TTY rule commands, never propose risky or rejected buckets, and revert on revoke" \
  run_ac ac5 '^TestAC5_HistoryOnlyProposalsRequireHumanApproval$'
check "AC6: invalid rules (risky, catch-all, non-human approved_by) fail closed, guard-bash allows --rules and refuses rule/digest mutations, and legacy usage lines stay intact" \
  run_ac ac6 '^TestAC6_RuleGuardsAndLegacyUsagePreserved$'

finish
