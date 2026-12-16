#!/usr/bin/env bash
# Acceptance checks for c0638. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0638 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0638"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
check "AC1: the five edited promoted specs are exactly the merge-base plus this change's hunks, each kills a comment-joined line and a deleted assertion, every narrowed doc pin starts the text it replaced and names no worktree, branch or pull request, and nothing else changes" \
	lune run tests/run -- "$A/narrowed.spec.luau"
# while luau_specs is suspended on origin/main (c0581) a suite spec skips unless ZN_LUAU_SPECS is set
check "AC2: the five narrowed specs and c0049/spec-isolation.spec.luau pass on today's tooling" \
	env ZN_LUAU_SPECS=run lune run tests/run -- \
	tests/acceptance/c0278/close-cli.spec.luau \
	tests/acceptance/c0369/approve-main.spec.luau \
	tests/acceptance/c0369/docs.spec.luau \
	tests/acceptance/c0116/docs.spec.luau \
	tests/acceptance/c0283/overrides.spec.luau \
	tests/acceptance/c0049/spec-isolation.spec.luau
# a one-time proof (about three minutes): it runs only while the item is sequestered, and is pinned by hash
check "AC3: (the proof is pinned by hash, so a changed proof fails here) the narrowed close-cli and approve-main specs pass on today's Go engine and on a simulated worktree-free engine of f0618's shape, the simulated close from the main checkout succeeds, and approve-main fails on an engine that loses the kept record" \
	bash -c '[[ ! -d "$0/acceptance" ]] || { [[ $(git hash-object "$0/proofs/sim.sh") == 0c3eb8bc7fa81de78ecda501501ca27196b21f27 ]] || { echo "proofs/sim.sh changed since it was pinned" >&2; exit 1; }; bash "$0/proofs/sim.sh"; }' "$HERE"

finish
