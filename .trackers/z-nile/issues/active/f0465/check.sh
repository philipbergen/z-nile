#!/usr/bin/env bash
# Acceptance checks for f0465. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0465 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0465"

check "AC1: outside dispatch, ready refuses unapproved or guess-changed normal and risky tickets and leaves them in approve --queue" lune run tests/run -- "$A/pre-code-ready.spec.luau"
check "AC2: under ZN_DISPATCH every risk level requires approval; outside dispatch easy tickets ready unapproved and with guesses since approval" lune run tests/run -- "$A/pre-code-ready.spec.luau"
check "AC3: work next waits before coding an unapproved normal or risky active member until approved, does not stop after a real layer commit, and builds easy unapproved" lune run tests/run -- "$A/pre-code-work.spec.luau"
check "AC4: rework --stage design writes append-only rework.md, sets new/draft (keeping preparing), offers draft even inside a backlog raft, blocks ready until hash changes, and preserves layer-only build guesses" lune run tests/run -- "$A/rework-design-idea.spec.luau"
check "AC5: rework --stage idea drives end-to-end re-capture via ./zn land, updates capture, gates preparing, keeps idea precedence across multiple open entries, and stops active raft from main checkout" lune run tests/run -- "$A/rework-design-idea.spec.luau"
check "AC6: rework --stage code records finish patch-id, survives restack/sync, fails --check while open/unapproved, clears after approve, and never wedges after stop" lune run tests/run -- "$A/rework-code.spec.luau"
check "AC7: rework refuses invalid stage/missing layer, active outside main checkout, unknown guess, empty note, lesson/ask mismatch, --lessons, flag-value spoofing, and agent/non-terminal calls in zn and Go zn" lune run tests/run -- "$A/rework-guards.spec.luau"
check "AC8: approve --apply runs rework on y (including multiple change rulings per ticket), records reworked in applied.tsv, leaves unchanged on n, refuses changed contract, and preserves --ruling lesson/ask check" lune run tests/run -- "$A/approve-apply-rework.spec.luau"
check "AC9: sendback.luau exists, rework.luau stays f0453 metrics, f0423.md depends on f0465 and hands off section 6/AC10-12/AC16/steps 3-5 with no stale refs, and usage/skills document pre-code approval, rework, and <ID>/rework.md" lune run tests/run -- "$A/docs-and-handoff.spec.luau"

finish
