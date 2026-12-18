#!/usr/bin/env bash
# c0650 prep experiment: run pickman specs on f0568's prototype tree, with this branch's narrowed files laid over it.
# Takes no directory (z-design/prep-experiments-run-in-standalone-clones): it clones the repository into its own
# `mktemp -d` outside any checkout, applies f0568's two experiment patches, copies the files named on stdin (paths from
# the checkout's top) from this checkout over the clone, runs the specs given as arguments (paths from pickman/) with
# the spec runner there, and removes the clone. Run it through `./zn run --time 600 -- bash <this> <specs...> < list`.
# PROTO=0 skips the two patches (today's main with the overlay), to compare. PATCHES names more patches (paths from the
# checkout's top, space-separated) applied after them, such as a peer's prototype.patch.
set -euo pipefail
top="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
f568="$top/$(cd "$top" && ./zn find f0568)/experiments"
scratch="$(mktemp -d "${TMPDIR:-/tmp}/c0650-proto.XXXXXX")"
case "$scratch" in "$top"*) echo "scratch inside the checkout" >&2; exit 2 ;; esac
trap 'case "$scratch" in */c0650-proto.*) rm -rf "$scratch" ;; esac' EXIT
git clone -q --no-hardlinks --shared "$top" "$scratch/repo" 2>/dev/null || git clone -q "$top" "$scratch/repo"
cd "$scratch/repo"
git checkout -q --detach "$(git -C "$top" rev-parse origin/main)"

if [[ "${PROTO:-1}" != 0 ]]; then
	git apply "$f568/z-nile-shared-place.patch"
	git apply "$f568/prototype.patch"
fi
for p in ${PATCHES:-}; do
	git apply "$top/$p"
done
while IFS= read -r p; do
	[[ -n $p ]] || continue
	mkdir -p "$(dirname "$p")"; cp "$top/$p" "$p"
done
git add -A >/dev/null; git -c user.email=c0650@example.invalid -c user.name=c0650 commit -qm proto --no-verify
cd pickman
ZN_SPEC_CACHE=off lune run tests/run -- "$@"
