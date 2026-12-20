#!/usr/bin/env bash
# Acceptance checks for f0714. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0714 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0714"

check "AC1: trackerfmt and query pure approval parsing, order, defaults, collapse, floor, IsBuiltLayer, fenced downgrade, review raises, and zero-approval digest" lune run tests/run -- "$A/ac1-pure.spec.luau"
check "AC2: new issue --approval, idea recapture, audit, check-design, status prepared, stagegate.Prep, and stagegate.Raft enforce approval modes and design-review raises" lune run tests/run -- "$A/ac2-guards.spec.luau"
check "AC3: EvalApprovalWaiting, newest-row HasPostCodeApproval, approve.WaitingOf, and trackerindex honor all four modes and both post-code provenance row" lune run tests/run -- "$A/ac3-waiting.spec.luau"
check "AC4: ready omitting Lands approved for auto and work next enforce all four modes, raft collapse, and origin/main floor" lune run tests/run -- "$A/ac4-ready-work.spec.luau"
check "AC5: approve handles both post-code checkpoint, ApprovedPublishProblem, raft checkpoint summary, conflict refusal, batch apply, and f0512 auto-land" lune run tests/run -- "$A/ac5-approve.spec.luau"
check "AC6: done enforces all four modes, legacy omitted-approval boundary, final-review Approval raise fold-in, origin/main floor, and zero-approval digest" lune run tests/run -- "$A/ac6-done.spec.luau"
check "AC7: skills document approval modes, strict order, defaults, ratchet-up escalation, raft collapse, stage=post-code, and zero-approval digest" lune run tests/run -- "$A/ac7-docs.spec.luau"

finish
