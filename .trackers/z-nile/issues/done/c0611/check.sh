#!/usr/bin/env bash
# Acceptance checks for c0611. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0611 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0611"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn find` and other cheap reads; everything else goes inside `check`.
check "AC1: the hook wrappers run the built zn hook (else the shim) with no lune, perl or git, fail as designed, and zn hook keeps every Claude and agy behaviour with no git for normal repositories and no spec reaching the real reaper" \
	lune run tests/run -- "$A/hooks-routing.spec.luau"
check "AC2: zn list makes no audit call, spawns no git in-repo, keeps its filters and errors, parses with cli.FrontBlock only, and serves unchanged documents from its stat-validated cache" \
	lune run tests/run -- "$A/fast-list.spec.luau"
check "AC3: LocalGitPlaces, gitRepoTop and gitCommonDir spawn no git on found or no repository, Locate none where no external tracker is, all ask git when they cannot judge, and isInRepoTracker keeps every f0428 refusal through the index reader" \
	lune run tests/run -- "$A/fast-locate.spec.luau"
# the promoted c0191 and c0524 specs c0611 narrows, found by id (compaction may renumber c0524)
check "AC4: Go quality gates, restated docs, cache list and fence allow list, and the narrowed promoted c0191 and c0524 specs exist, are pinned whole and pass" \
	bash -c 'lune run tests/run -- "$1/go-and-docs.spec.luau" &&
		c0191="$(basename "$("$ZN_ROOT/zn" find c0191)")" && c0524="$(basename "$("$ZN_ROOT/zn" find c0524)")" &&
		[[ -n $c0191 && -n $c0524 ]] &&
		lune run tests/run -- "tests/acceptance/$c0191/hooks.spec.luau" "tests/acceptance/$c0524/gate-and-hooks.spec.luau"' _ "$A"
# AC5 times the real checkout, so it runs before ./zn done only, bounded, and only the script whose SHA-256 this
# sequestered file names (list-timing.luau is not a *.spec.luau, so approval's contract hash covers it through here)
LIST_TIMING_SHA256=ecac5e41bda67825e784ddb7aca38f11c7d6e16e3e03dc29f4e78cf45cca4ab1
check "AC5: zn list on the real checkout finishes in under 15 ms warm median, through ZN_LAUNCHER_TOP and through the front door (check.sh only, before ./zn done)" \
	bash -c '[ "$1" != "$2/acceptance" ] || {
		s="$({ sha256sum "$1/list-timing.luau" 2>/dev/null || shasum -a 256 "$1/list-timing.luau"; } | cut -c1-64)" &&
		{ [ "$s" = "$3" ] || { echo "list-timing.luau is not the approved script (sha256 $s)" >&2; false; }; } &&
		"$ZN_ROOT/zn" run --time 120 -- lune run "$1/list-timing.luau" -- "$ZN_ROOT"; }' _ "$A" "$HERE" "$LIST_TIMING_SHA256"

finish
