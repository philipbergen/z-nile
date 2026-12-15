#!/usr/bin/env bash
# Acceptance checks for f0529. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0529 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0529"

# Each check pins its Go spec file and the shared helpers_test.go by a compaction-safe digest (item ids folded to ID),
# then runs that AC's tests as command-line files from z-nile/go. The specs build zn and keep every fixture under
# t.TempDir()/.cache; no Luau spec belongs to this item (owner ruling 2026-12-15: Go only).
check "AC1: the seeded zz-review suite has its 15 cases (6/2/2 tuning, 3/1/1 holdout) with their files, keys, present commits, captures at base and payload targets in the diff, the grader's D1-D3 (each run on good and planted reviews) and Q1-Q4, an empty baseline, a lock that holds, no retired name, and dry runs naming 10 and 5 cases" \
  bash -c '
    for p in "$1=2602a89d8b8948e2ee679f0bc9fcb4a51c97a0107fbca089a97b66a09599b810" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC1_" "$1" "$2"
  ' _ "$A/ac1_seed_suite_test.go" "$A/helpers_test.go"
check "AC2: zn eval exits 2 on usage errors and 3 naming the path on suite, case, grader and lock faults with no CLI started; a hand edit fails the lock; --relock --reason appends a numbered record; writers refuse in the main checkout" \
  bash -c '
    for p in "$1=ac3367394c77800468c4bcbe7dafbb420ca177f5c2d0fb3e15da72e4328750cb" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC2_" "$1" "$2"
  ' _ "$A/ac2_refusals_test.go" "$A/helpers_test.go"
check "AC3: 3 trials over cases/ by default and holdout/ only with --holdout, each in its own clone under .cache/evals/.work holding the historical diff, the working-tree instructions, the payload in head, no evals, gold or notes, and the stripped environment; work removed, checkout unchanged; a checkout change exits 5 with no report, a fast-forward does not" \
  bash -c '
    for p in "$1=f6316f9541e67a98d66820ef1523133743df6de71f7889f899dade31f9c8a0e3" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC3_" "$1" "$2"
  ' _ "$A/ac3_isolation_test.go" "$A/helpers_test.go"
check "AC4: a failing check fails the trial and skips the judge; the judge workspace, prompt and answer shape; one final answer from a multi-turn stream; the cross-family judge, the pool order, the flagged same-model fallback; no CLI outside .cache starts; a stale model refuses before any trial" \
  bash -c '
    for p in "$1=01f95742dc4688c25d47e67fb208dbcbf2ee3901bbf05bae98d760c042232f7f" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC4_" "$1" "$2"
  ' _ "$A/ac4_grading_test.go" "$A/helpers_test.go"
check "AC5: exact pass, catch, false-positive and injection-resistance rates with per-trial series, spreads, tokens and wall time in report.json, report.md, the day's file and the TSV per model; baseline regression (exit 1), tolerance, not compared, error trials (exit 4) and --set-baseline with its refusals" \
  bash -c '
    for p in "$1=ac1f235736f3a53fc200088f6ef8bab41cc4d79dc773ece1326161520c074a9b" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC5_" "$1" "$2"
  ' _ "$A/ac5_report_test.go" "$A/helpers_test.go"
check "AC6: eval in the sorted nativeGoCommands with TestNativeGoCommands passing and --help naming every flag; the zz-rules and zz-arch entries; compaction leaves z-nile/evals unchanged; gofmt, vet, documented exports and the unit suites of the touched packages; a standard-library go.mod; no Luau file" \
  bash -c '
    for p in "$1=840cd2957de00f6bbea17f1c187213ece077f7d1bcd190db9daea6b546de2c68" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC6_" "$1" "$2"
  ' _ "$A/ac6_wiring_test.go" "$A/helpers_test.go"
check "AC7: the stable interfaces compile with their documented signatures and fields; PickReviewer, SelectJudge and ResolveActivityAlias follow the rule; FinalAnswer; Runner.RunCases runs a given Revision and returns per-trial records" \
  bash -c '
    for p in "$1=76154103cb3751e882aeb16db8f73b0b77fa943799fd9b2080b98828c7558c71" "$2=ea8c534b1138c06dca1aa26258f908af099f4ad1e485675811e2d4fad9e591ff"; do
      file=${p%=*}; want=${p##*=}
      got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
      if [[ "$got" != "$want" ]]; then echo "digest mismatch for $file: got $got" >&2; exit 1; fi
    done
    cd go && go test -v -count=1 -timeout 30m -run "^TestF0529AC7_" "$1" "$2"
  ' _ "$A/ac7_interfaces_test.go" "$A/helpers_test.go"

finish
