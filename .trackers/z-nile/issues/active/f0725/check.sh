#!/usr/bin/env bash
# Acceptance checks for f0725. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0725 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0725"
FENCE="$PWD/lib/fence.sh"

accept() {
  local t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0725-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 300s -v "$@") || rc=$?
  rm -rf "$t"
  return $rc
}

check "AC1: First ./zn dream run creates orphan root commit on refs/heads/dream-log with z-nile/dream/<YYYY-MM-DD>.md and z-nile/dream/spend.tsv, leaves main/HEAD/index/working tree and ticket spend ledgers untouched" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC1OrphanBranchAndIsolation$'
check "AC2: Same-day rerun replaces z-nile/dream/<YYYY-MM-DD>.md, preserves earlier days, appends a new row to z-nile/dream/spend.tsv, and records exact added/removed line diff counts" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC2SameDayRerunDiffAndAppend$'
check "AC3: z-nile/dream/spend.tsv uses the 14-column header with no energy column, sets records=1, records wall/minutes, and marks absent model metrics (tokens, cpu, ai, cost_usd, test) in unmeasured" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC3SpendTSVSchemaNoEnergy$'
check "AC4: When the audit model step emits total_cost_usd/cost_usd (with Pricing: nil), spend.tsv records cost_usd, tokens, model, cpu, and ai; when no cost is emitted, cost_usd is empty and marked unmeasured" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC4ModelMetricsAndCostUSD$'
check "AC5: Committed dream-log Markdown redacts any claude/-sourced taste candidate text (no canary transcript text reaches dream-log) while keeping rework.md-only candidates verbatim and leaving .cache/dream/<YYYY-MM-DD>.md unredacted" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC5TranscriptRedactionAndLocalReport$'
check "AC6: commitArtifact refuses cleanly when refs/heads/dream-log is checked out in a worktree, refuses malformed spend.tsv, and when offline/push-fails prints a warning on stderr and exits 0 keeping the local commit" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC6RefusalsAndOfflinePushWarning$'
check "AC7: z-nile/skills/zz-rules/SKILL.md documents refs/heads/dream-log in Worktrees rule 1 and the dream table row" \
  accept "$A/fixture_test.go" "$A/artifact_test.go" -run '^TestF0725AC7DocsNameDreamLog$'

finish
