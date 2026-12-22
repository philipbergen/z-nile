#!/usr/bin/env bash
# Acceptance checks for f0601. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0601 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0601"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t rc=0
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0601-${name}.XXXXXX") || return 1
  (
    source "$FENCE" && cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/pdi_test.go"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: pdi is registered sorted in nativeGoCommands, --help lists subcommands, and z-pdi skill passes skills --check" run_ac ac1 '^TestAC1_RegistrationHelpAndSkill$'
check "AC2: pdi new allocates unique PNNNN IDs without touching .trackers/next, guards main checkout, and list/show stay read-only" run_ac ac2 '^TestAC2_CreateListShowAndGuards$'
check "AC3: pdi report scaffolds and validates required evidence sections, transitions open to reported, and refuses terminal states" run_ac ac3 '^TestAC3_ReportTemplateAndValidation$'
check "AC4: pdi check enforces write isolation to the PDI folder and validates frontmatter and report schema" run_ac ac4 '^TestAC4_CheckWriteIsolationAndSchema$'
check "AC5: pdi promote requires a reported PDI, links the report in a z-idea issue, updates only the PDI doc, and refuses invalid states" run_ac ac5 '^TestAC5_PromoteLinksReportAndRejectsInvalidStates$'
check "AC6: pdi close stays outside the backlog with valid reason, and internal/pdi stays pure Go with clean gofmt and go vet" run_ac ac6 '^TestAC6_CloseOutsideBacklogAndGoPurity$'

finish
