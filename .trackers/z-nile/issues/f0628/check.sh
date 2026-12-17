#!/usr/bin/env bash
# Acceptance checks for f0628. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0628 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0628"
FENCE="$PWD/lib/fence.sh"

# Each check runs one AC's black-box Go tests (package f0628_acceptance_test) as command-line files from z-nile/go, with
# the shared helpers_test.go, inside the signal jail as the gate runs every Go test (pickman_signal_jail: on macOS no
# signal leaves the sandbox; zn eval ends its fakes' process groups), and with the tests' temporary folders (the built zn,
# the probes and every fixture) inside z-nile/.cache. The owner's answers reach calibrate only through guardutil.Env in an
# in-process probe; no test opens a terminal or starts a real model. No Luau spec belongs to this item (owner ruling
# 2026-12-15: Go only).
accept() {
  local n=$1 file=$2 t rc=0
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/f0628-gotest.XXXXXX") || return 1
  (source "$FENCE" && cd go && TMPDIR="$t" GOTELEMETRY=off pickman_signal_jail -- \
    go test -v -count=1 -timeout 30m -run "^TestF0628AC${n}_" "$A/$file" "$A/helpers_test.go") || rc=$?
  rm -rf "$t"
  return $rc
}

check "AC1: calibrate, at a terminal in a worktree, runs ceil(10/n) trials of each tuning case, or one trial of the first 10 in the seed's order when there are 10 or more (holdout only with --holdout), and one second pass when fewer than 10 are graded (the same cases again below 10, else one run per ungraded output, next cases first), shows the first 10 graded outputs in the seed's order one at a time (block k before answer k, no verdict line before the tenth) with task, gold and questions and never the grade, announces a record it replaces, takes p/f and asks again on anything else, prints the agreement and each disagreement with the failed items (built-in check ids included), and writes exactly z-nile/evals/<target>.calibration.md in the design's format, which the next run reads, and nothing else; too few graded outputs after the second pass (exit 4), a quit or the end of input (exit 3), an interrupt while it waits (exit 130, at once) and a change during the session (exit 3) record nothing; a dry run prints the worst-case bound and the calibration line" \
  accept 1 ac1_calibrate_test.go
check "AC2: calibrate refuses with exit 3 before any CLI or question without a terminal on stdin, with any agent marker or agent-own variable set, in the main checkout and on a broken lock, recording nothing; its usage errors exit 2" \
  accept 2 ac2_calibrate_refusals_test.go
check "AC3: every zn eval run and dry run prints per subject model 'judge calibrated: <p>% agreement' only while grader.md, the judge picked for the model and every instruction file match the record, else 'judge not calibrated (stale: ...)' naming each change in order, '(no calibration record)' or the strict reader's error; the line never changes the exit code or the report" \
  accept 3 ac3_stale_test.go
check "AC4: --ablate '<heading>' removes exactly one section outside fences and --ablate lessons removes every lesson (the working tree's and history's) from the clone; both sides run fresh on the same cases and trials; pass rate, spread, total, subject and judge tokens and wall side by side with no recommendation, the bound for both sides and the calibration line computed on the working tree; history-wins notes; an ablate report with the scanned flags that is never a run report or the day's file; missing or repeated headings, no lessons, a symlinked report folder and usage errors refuse before any CLI; a subject trip exits 5 writing no file anywhere and naming no aborted.json" \
  accept 4 ac4_ablate_test.go
check "AC5: --ab uses the tuning cases by default and the holdout only with --holdout, measures both refs' instructions fresh, pairs trial t with trial t, has the judge pick blind in the seed's order with no ref, commit, side or grade in the prompt's own words, maps the pick back, counts wins, losses, ties and pairs not judged (exit 4, also alone) beside both sides' numbers, the bound and the calibration line computed on the working tree, trips with exit 5 writing no file anywhere (no aborted.json) when a subject or pair judge changes the checkout, refuses unknown refs and refs without the instructions, and writes an ab report with the scanned flags that is never a run report" \
  accept 5 ac5_pairwise_test.go
check "AC6: zn eval --help, zz-rules and zz-arch name calibrate, --ablate, --ab and the calibration record, say no agent writes it, and keep f0529's strings; internal/eval and internal/cmd/eval are gofmt- and vet-clean, Go only, and carry a passing TestRuleC<n>_ test for each of C1-C19" \
  accept 6 ac6_wiring_test.go
check "AC7: the stable interfaces compile with the documented signatures and fields; the record round-trips and Stale names each change; RemoveSection, WithoutLessons, With, RevisionEntries, PairOrder, ParsePair and TallyPairs follow their rules; Runner.Keep sees each trial once with its answer; Measure is RunCases plus Summarize; a removal entry leaves the lessons out of the clone; JudgePairs judges blind in PairOrder and wraps ErrRepositoryChanged; ReadReport refuses both new schemas" \
  accept 7 ac7_interfaces_test.go

finish
