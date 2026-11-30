#!/usr/bin/env bash
# Acceptance checks for f0461. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0461 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0461"

check "AC1: check (a) pairs each Checked AC with a check line, both ways" lune run tests/run -- "$A/checks.spec.luau"
check "AC2: check (b) judges only the ticket's own specs and their cases" lune run tests/run -- "$A/testplan.spec.luau"
check "AC3: check (c) reads the Overrides line through light.luau and checks its paths and chore id" lune run tests/run -- "$A/overrides.spec.luau"
check "AC4: check (d) reads each entry's state and requires a passing command of a run entry" lune run tests/run -- "$A/experiments.spec.luau"
check "AC5: check-design prints problems and exits 1, runs (a) and (c) for an easy note, prefixes a raft's lines" lune run tests/run -- "$A/command.spec.luau"
check "AC6: status prepared refuses with the problem lines" lune run tests/run -- "$A/status.spec.luau"
check "AC7: the template, z-design and the ledger say what the check reads and where the lesson went" lune run tests/run -- "$A/docs.spec.luau"
check "AC8: lessons --check passes with the lesson file gone" bash -c '[[ ! -e "$ZN_ROOT/z-nile/skills/z-design/lessons/experiments-record-their-bounded-command.md" ]] && "$ZN_ROOT/zn" lessons --check'

finish
