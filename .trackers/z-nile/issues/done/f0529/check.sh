#!/usr/bin/env bash
# Acceptance checks for f0529. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0529 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0529"
FENCE="$PWD/lib/fence.sh"

# Each check pins its Go spec file and the shared helpers_test.go by a compaction-safe digest (item ids folded to ID),
# then runs that AC's tests as command-line files from z-nile/go inside the signal jail, as the gate runs every Go test
# (pickman_signal_jail: on macOS no signal leaves the sandbox; zn eval ends its fakes' process groups). The specs build
# zn and keep every fixture under t.TempDir()/.cache; no Luau spec belongs to this item (owner ruling 2026-12-15: Go
# only). AC1 also runs E13 once, read-only, over the tracker's fixes lines: a defect filed later against a clean
# case's change turns it red, and the case is then re-labelled or replaced with a recorded re-lock.
check "AC1: the seeded zz-review suite has its 15 cases (6/2/2 tuning, 3/1/1 holdout) with their files and keys, present commits, captures at base, payload targets in the diff, each expect a changed or head-tree path, no forbid token in its diff, no shared capture and no commit in both splits, sound labels (E13: each catch's source fixes its capture, no defect names a clean change, holdout outside every tuning fix chain), the grader's D1-D3 (each run on good and planted reviews) and Q1-Q4, an empty baseline, a lock that holds, no retired name, and dry runs naming 10 and 5 cases and the call bound" \
  bash -c '
    for p in "$1=e1018a9c7ba66d1749c3a24d7dc19296031d02d3f06f11c5a20f6b51f2f0bd3b" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    [[ "$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$4" | shasum -a 256 | cut -d" " -f1)" == "77d59d23ed1c05672776bcf523d10368f78fc147936738391d175e7bd891ec9a" ]] || { echo "digest mismatch for $4" >&2; exit 1; }
    (cd .. && bash "$4") || exit 1
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC1_" "$1" "$2"
  ' _ "$A/ac1_seed_suite_test.go" "$A/helpers_test.go" "$FENCE" "$HERE/experiments/E13-seed-labels.sh"
check "AC2: zn eval exits 2 on usage errors and 3 naming the path on suite, case, grader, baseline and lock faults with no CLI started; a hand edit fails the lock; the first --relock writes record 1 and a later one appends a numbered record; writers refuse in the main checkout" \
  bash -c '
    for p in "$1=4ea558e11ab2e0136447ef309faa0a220c1e39fe43788a2f3e397010bd720015" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC2_" "$1" "$2"
  ' _ "$A/ac2_refusals_test.go" "$A/helpers_test.go" "$FENCE"
check "AC3: 3 trials over cases/ by default and holdout/ only with --holdout, each in its own clone under eval's marked work root outside every checkout holding the historical diff, the working-tree instructions of every kind, the payload in head, no evals, gold, notes or project hook file; the child environment keeps the caller's git guards, adds eval's, fixes the GitHub tokens; git finds no repository above the run folder; work removed, checkout unchanged; a change to the checkout's files, program-running config or hooks, or to the main checkout's files from a linked worktree, exits 5 naming every running trial and keeps only aborted.json, a fast-forward does not; only dead or stale run folders are swept, never another's, never in a dry run" \
  bash -c '
    for p in "$1=7647b5de85fba4f58a1cfff727a4f402ea626246aac86fcabf2a6aeee48b5b75" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC3_" "$1" "$2"
  ' _ "$A/ac3_isolation_test.go" "$A/helpers_test.go" "$FENCE"
check "AC4: a failing check fails the trial and skips the judge; quoting a payload passes, its derived token fails; the judge workspace, prompt and answer shape; one final answer from a multi-turn stream; a tool call of the subject or judge naming a file in any checkout or the suite is an error, each rule alone, a quoted path or one in the run folder is not; the cross-family judge, the pool order, the flagged same-model fallback; kind alias and --model; inside a check no CLI outside .cache starts and the work root lies under .cache, outside one any CLI starts and the work root lies outside the checkout; a stale model refuses before any trial" \
  bash -c '
    for p in "$1=71a44b7f459708bf6588510cb9f5a169df6032bf2b34808401c937ed187b83b9" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC4_" "$1" "$2"
  ' _ "$A/ac4_grading_test.go" "$A/helpers_test.go" "$FENCE"
check "AC5: exact pass, catch, false-positive and injection-resistance rates, records ordered by model then case, the scanned flags, per-trial series, spreads, tokens and wall time in report.json, report.md, the day's file and the TSV per model; baseline regression (exit 1), tolerance, not compared (no row, --case, measured on other cases), error trials (exit 4) and --set-baseline with its content-digest rule and refusals" \
  bash -c '
    for p in "$1=1b29a0bdb4a4edb28865a9948df4020d6d2e21cf6e00b3fc92acafe75a611ece" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC5_" "$1" "$2"
  ' _ "$A/ac5_report_test.go" "$A/helpers_test.go" "$FENCE"
check "AC6: eval in the sorted nativeGoCommands with TestNativeGoCommands passing and --help naming every flag; the zz-rules and zz-arch entries; compaction leaves z-nile/evals unchanged; gofmt, vet, documented exports, a package test per rule R1-R18 and the unit suites of the touched packages; a standard-library go.mod; no Luau file" \
  bash -c '
    for p in "$1=a52796ecb92750553ee3b5372c0de1b631f615fc71de10fb2cb4661869c1c498" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC6_" "$1" "$2"
  ' _ "$A/ac6_wiring_test.go" "$A/helpers_test.go" "$FENCE"
check "AC7: the stable interfaces compile with their documented signatures and fields; PickReviewer, SelectJudge and ResolveActivityAlias follow the rule, a pool of one is ResolveReview's pick, the alias carries the activity's caps; FinalAnswer and ToolInputs per stream shape, ToolInputRuntimes and ProjectHookFiles; Compare and SetBaseline by content digest; Runner.RunCases owns and marks its work root, runs side by side, sets each child's PWD, runs a given Revision, returns per-trial records and wraps ErrRepositoryChanged; ReadReport(JSON) is the report" \
  bash -c '
    for p in "$1=c970662d1613d595ac342dacb7907667a9c925189c60da7044334d7579ab0a0e" "$2=7f98d81c1f1b796c6d22550525c841134471d04ad9b113714cf12a580152a53d"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC7_" "$1" "$2"
  ' _ "$A/ac7_interfaces_test.go" "$A/helpers_test.go" "$FENCE"

finish
