#!/usr/bin/env bash
# Acceptance checks for f0715. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0715 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0715"

check "AC1: work next designs undesigned coupled siblings, blocks solo ready on preparing sibling, and emits rafting when cluster is prepared" lune run tests/run -- "$A/work-cluster.spec.luau"
check "AC2: work next keeps standalone and solo: true issues on ./zn ready and finished active base deps on --on" lune run tests/run -- "$A/work-cluster.spec.luau"
check "AC3: raft-plan proposes concept-coupled new raft/fold commands without 1,500-line cap or bin-packing, stays read-only, and applies in a worktree" lune run tests/run -- "$A/raft-plan.spec.luau"
check "AC4: new raft, fold, and recombine allow supporting chores in feature/defect rafts and keep rejecting invalid mixes" lune run tests/run -- "$A/mixed-types.spec.luau"
check "AC5: trackerindex and work/hot.go propagate Single, Type, Project, Cohort, Touched, and Solo with hot/cold cluster parity tests passing" bash -c 'set -euo pipefail; source "$1/z-nile/lib/fence.sh"; item="$(awk "/^type WorkItemSummary struct/,/^}/" go/internal/trackerindex/types.go)"; grep -q "Cohort" <<<"$item" && grep -q "Touched" <<<"$item" && grep -q "json:\"project,omitempty\"" <<<"$item" && grep -q "json:\"type,omitempty\"" <<<"$item" && grep -q "json:\"solo,omitempty\"" <<<"$item" && grep -q "Cohort" go/internal/cmd/work/hot.go && grep -q "Touched" go/internal/cmd/work/hot.go && grep -q "Single" go/internal/cmd/work/hot.go && out="$(cd go && ZN_TEST_POOL=off GOTELEMETRY=off pickman_signal_jail -- go test -v -count=1 ./internal/cmd/work -run "^Test(CollectHotParityWithCollect|HotClusterParity)$")" && ! grep -q "no tests to run" <<<"$out" && grep -q "^--- PASS: TestCollectHotParityWithCollect " <<<"$out" && grep -q "^--- PASS: TestHotClusterParity " <<<"$out"' _ "$ZN_ROOT"
check "AC6: stop on a Level: raise groups >=2 salvageable unraised siblings under cohort: salvage-<r-lower> and leaves blocked-by-raised ungrouped" lune run tests/run -- "$A/raise-stop.spec.luau"
check "AC7: z-nile/templates/issue/doc.md includes cohort: and new issue --cohort validates and writes it" lune run tests/run -- "$A/cohort-idea.spec.luau"
check "AC8: query.OpenTributarySiblings and zn idea report open same-tributary backlog siblings as a cohort-join hint" bash -c 'set -euo pipefail; source "$1/z-nile/lib/fence.sh"; out="$(cd go && ZN_TEST_POOL=off GOTELEMETRY=off pickman_signal_jail -- go test -v -count=1 ./internal/cmd/query ./internal/cmd/idea -run "^Test(OpenTributarySiblings|IdeaPrintsTributarySiblingHint)$")" && ! grep -q "no tests to run" <<<"$out" && grep -q "^--- PASS: TestOpenTributarySiblings " <<<"$out" && grep -q "^--- PASS: TestIdeaPrintsTributarySiblingHint " <<<"$out"' _ "$ZN_ROOT"
check "AC9: skills, README.md, and AGENTS.md document the concept-boundary rule, coupled packing, supporting chores, salvage grouping, and cohort prompting" lune run tests/run -- "$A/docs.spec.luau"
check "AC10: Go unit tests, sigguard, go vet, and gofmt pass for all modified packages including internal/modtest" bash -c 'set -euo pipefail; source "$1/z-nile/lib/fence.sh"; pkgs="./cmd/zn ./internal/store ./internal/trackerfmt ./internal/trackerindex ./internal/cmd/query ./internal/cmd/work ./internal/cmd/newcmd ./internal/cmd/stateutil ./internal/cmd/recombine ./internal/cmd/salvage ./internal/cmd/idea ./internal/modtest"; cd go && test -z "$(gofmt -l $pkgs)" && GOTELEMETRY=off go vet $pkgs && GOTELEMETRY=off ZN_TEST_POOL=off pickman_signal_jail -- go run ./cmd/sigguard . && GOTELEMETRY=off ZN_TEST_POOL=off pickman_signal_jail -- go test -count=1 $pkgs' _ "$ZN_ROOT"

finish
