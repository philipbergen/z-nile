#!/usr/bin/env bash
# Acceptance checks for c0247. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/c0247 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0247"

accept() {
  local pat="$1" t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0247-gotest.XXXXXX") || return 1
  (
    cd go &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" C0247_ROOT="${C0247_ROOT:-$ZN_ROOT}" \
        pickman_signal_jail -- go test -count=1 -timeout 120s -v -run "$pat" "$A/intent_confirm_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

run_promo() {
  local file="$1" pat="$2" t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0247-promo.XXXXXX") || return 1
  (
    cd go &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" C0436_TOP="$ZN_ROOT" F0618_TOP="$ZN_ROOT" F0744_TOP="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 120s -v -run "$pat" "$ZN_ROOT/z-nile/tests/acceptance/$file"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

ac7() {
  ! find "$A" \( -name "*.luau" -o -name "*.spec.luau" \) | grep -q . || {
    echo "c0247's acceptance folder holds a .luau file: redesigned z-nile work is Go only" >&2
    return 1
  }
  local bad
  bad=$(gofmt -l "$A/intent_confirm_test.go") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  run_promo "c0135/slugs_cli_test.go" '^TestC0135AC6$' || return 1
  run_promo "c0436/stage_names_test.go" '^TestC0436AC3_DocsAndStageTable$' || return 1
  run_promo "f0618/ac7_hygiene_test.go" '^TestF0618AC7_SkillDocs$' || return 1
  run_promo "f0744/decisions_test.go" '^TestF0744AC3_SkillsDocumentWalkthrough$' || return 1
}

check "AC1: z-idea restates the request (title, outcome, who, non-goals, Solution ideas, type, project, overlaps) before anything is created and creates nothing until the user approves" \
  accept '^TestAC1_'
check "AC2: a dispatched run asks via questions.md first and exclusively; otherwise plan mode where EnterPlanMode is offered or deferred, and printing or a subagent's return to its lead, in that order" \
  accept '^TestAC2_'
check "AC3: one restatement per message, no added design or scope, already-approved restatements count, and only a ticket made from the agent's own finding is filed at once" \
  accept '^TestAC3_'
check "AC4: the confirm-intent paragraph appears once, before step 0, unwrapped in comments, and step 0 waits for the confirmation" \
  accept '^TestAC4_'
check "AC5: the README's Skills table and flow step 1 name the confirmation, and z-ticket stays a redirect alias" \
  accept '^TestAC5_'
check "AC6: z-idea's numbered steps stay strictly sequential starting at 0. **Open a capture worktree first** (at least 7 headings)" \
  accept '^TestAC6_'
check "AC7: promoted Go acceptance checks (c0135, c0436, f0618, f0744) stay green, acceptance has no .luau, and gofmt is clean" \
  ac7

finish
