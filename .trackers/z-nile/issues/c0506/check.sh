#!/usr/bin/env bash
# Acceptance checks for c0506. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0506 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0506"

# The branch point: what this branch changed is judged against it (on main after the landing it is HEAD, so both checks
# below pass there with nothing to judge).
base() { git -C "$ZN_ROOT" merge-base origin/main HEAD; }
# z-nile's README and SETUP.md are not changed: existing specs pin their wording.
docs_kept() {
	local b
	b="$(base)" || return 1
	(
		cd "$ZN_ROOT" || exit 1
		git diff --quiet "$b" -- z-nile/README.md SETUP.md || {
			echo "changed since $b:"
			git diff --stat "$b" -- z-nile/README.md SETUP.md
			exit 1
		}
	)
}
# Outside the tracker folders the branch changes only the root README.md, this ticket's promoted specs and skill lessons
# (a review's harvest may write one). `outside` drops the lines its pattern matches (a search helper: the pattern is text).
# A grep error (status 2) fails; no line left (status 1) is the pass.
outside() {
	local rc=0
	grep -vE -e "$1" || rc=$?
	((rc < 2))
}
only_readme() {
	local b names left
	b="$(base)" || return 1
	names="$(git -C "$ZN_ROOT" diff --name-only "$b")" || return 1
	left="$(outside '^(README[.]md|[.]trackers/.*|z-nile/tests/acceptance/c0506/.*|.*/skills/[^/]+/lessons/.*)$' <<<"$names")" || return 1
	[[ -z $left ]] || {
		echo "outside the ticket:"
		echo "$left"
		return 1
	}
}

check "AC1: the README opens with the owner's hook, word for word" lune run tests/run -- "$A/readme.spec.luau"
check "AC2: after the hook come exactly four sections, in order" lune run tests/run -- "$A/readme.spec.luau"
check "AC3: the README carries no proof numbers" lune run tests/run -- "$A/readme.spec.luau"
check "AC4: How it works names the seven stages in order, where the person acts, and that dispatch never guesses" lune run tests/run -- "$A/readme.spec.luau"
check "AC5: How to get started runs from a fork and setup to a first ticket, in this repository only" lune run tests/run -- "$A/readme.spec.luau"
check "AC6: every ./zn command and /z- skill the README names exists" lune run tests/run -- "$A/readme.spec.luau"
check "AC7: every relative link in the README resolves" lune run tests/run -- "$A/readme.spec.luau"
check "AC8: z-nile/README.md and SETUP.md are not changed" docs_kept
check "AC9: outside the tracker the branch changes only README.md and this ticket's specs" only_readme

finish
