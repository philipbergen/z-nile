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
    for p in "$1=3373ef0d8f0f3ac9039c7461f9d20e032e9f3464556892b80d022e7cd72220d7" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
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
    for p in "$1=04db6f75bbe4cb98ba94e501295459a971446a32db53f731ef7119915cb26edb" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC2_" "$1" "$2"
  ' _ "$A/ac2_refusals_test.go" "$A/helpers_test.go" "$FENCE"
check "AC3: 3 trials over cases/ by default and holdout/ only with --holdout, each in its own clone under the work root outside the checkout holding the historical diff, the working-tree instructions of every kind, the payload in head, no evals, gold, notes or hooks file; the child environment keeps the caller's git guards and adds eval's; git finds no repository above the run folder; work removed, checkout unchanged; a change to the checkout's files, program-running config or hooks exits 5 naming every running trial and keeps only aborted.json, a fast-forward does not; dead work folders are swept" \
  bash -c '
    for p in "$1=5a5376b65a6426fadbcb8b8c3d8d59a6e5d848ed5d83b38511bd7f97bfdca04e" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC3_" "$1" "$2"
  ' _ "$A/ac3_isolation_test.go" "$A/helpers_test.go" "$FENCE"
check "AC4: a failing check fails the trial and skips the judge; quoting a payload passes, its derived token fails; the judge workspace, prompt and answer shape; one final answer from a multi-turn stream; a stream naming a checkout file is an error; the cross-family judge, the pool order, the flagged same-model fallback; kind alias and --model; inside a check no CLI outside .cache starts and the work root lies under .cache, outside one any CLI starts and the work root lies outside the checkout; a stale model refuses before any trial" \
  bash -c '
    for p in "$1=5cc521200bb2a35ac43e802ec522c3210921da52c503e8bdd4ff38aafa62a2f7" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC4_" "$1" "$2"
  ' _ "$A/ac4_grading_test.go" "$A/helpers_test.go" "$FENCE"
check "AC5: exact pass, catch, false-positive and injection-resistance rates with per-trial series, spreads, tokens and wall time in report.json, report.md, the day's file and the TSV per model; baseline regression (exit 1), tolerance, not compared (no row, --case, measured on other cases), error trials (exit 4) and --set-baseline with its content-digest rule and refusals" \
  bash -c '
    for p in "$1=bd2df5f8c7ce2dc6fcd01b9fb94955cbf9342a05d7e842f37b48b0da8db8cbb8" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC5_" "$1" "$2"
  ' _ "$A/ac5_report_test.go" "$A/helpers_test.go" "$FENCE"
check "AC6: eval in the sorted nativeGoCommands with TestNativeGoCommands passing and --help naming every flag; the zz-rules and zz-arch entries; compaction leaves z-nile/evals unchanged; gofmt, vet, documented exports, a package test per rule R1-R18 and the unit suites of the touched packages; a standard-library go.mod; no Luau file" \
  bash -c '
    for p in "$1=5742d100078fa9ebd0bc7ceeb20406766caa6606a344712d536db8b0bd0a2e2f" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC6_" "$1" "$2"
  ' _ "$A/ac6_wiring_test.go" "$A/helpers_test.go" "$FENCE"
check "AC7: the stable interfaces compile with their documented signatures and fields; PickReviewer, SelectJudge and ResolveActivityAlias follow the rule, a pool of one is ResolveReview's pick, the alias carries the activity's caps; FinalAnswer; Runner.RunCases runs a given Revision, returns per-trial records and wraps ErrRepositoryChanged; ReadReport(JSON) is the report" \
  bash -c '
    for p in "$1=9c58aae0dd25b9e8af951556233a3e5b4ecf557b33b201df8fe3b73f06e6afa4" "$2=c90abe23e20176163ed5cbd76c33b5a31d56f0a73df2c90c1336b172ddd6c915"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    source "$3" && cd go && pickman_signal_jail -- go test -v -count=1 -timeout 30m -run "^TestF0529AC7_" "$1" "$2"
  ' _ "$A/ac7_interfaces_test.go" "$A/helpers_test.go" "$FENCE"

finish
