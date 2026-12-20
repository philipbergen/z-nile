#!/usr/bin/env bash
# Exit criteria for R0371. SEQUESTERED: never edit during execution.
# Runs the raft's project gate, every member issue's check.sh, then raft-level end-to-end checks.
# ac.sh runs this from the raft's project home (pickman/, z-nile/); $ZN_ROOT is the repository root. The project's gate
# proves that project alone; a game pull request's merger runs `z-nile/check.sh --full`, which covers the others (c0120).
source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

check "RC0: project gate passes (affected)" "$ZN_ROOT/z-nile/check.sh" --project z-nile --affected
# every issue naming this raft, including emergent ones
for dir in $("$ZN_ROOT/zn" members R0371); do
  check "RC0: $(basename "$dir") acceptance checks pass" bash "$dir/check.sh"
done

check "RC0: acceptance specs will survive promotion into tests/" "$ZN_ROOT/zn" promote-check R0371

# check "RC1: <end-to-end statement>" <command>
check "RC1: unapproved coupled [pre-code, post-code] pair emits rafting in work next and refuses ready once rafted" bash -c 'dir=$("$ZN_ROOT/zn" find R0371); A="$ZN_ROOT/$dir/acceptance"; [[ -d $A ]] || A="$PWD/tests/acceptance/R0371"; exec lune run tests/run -- "$A/rc1-cluster-approval.spec.luau"'

finish
