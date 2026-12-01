#!/usr/bin/env bash
# Reproduce c0488's prototype verification in an isolated throwaway clone under .cache/proto-c0488-run.
# Usage: ./zn run --time 600 -- bash z-nile/.tracker/issues/c0488/experiments/proto-run.sh
set -euo pipefail
export PATH="$HOME/.rokit/bin:$PATH"

TOP="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
P="$TOP/.cache/proto-c0488-run"
rm -rf "$P"
git clone -q --no-hardlinks "$TOP" "$P"
git -C "$P" remote remove origin

# If d0331 has not landed on this checkout yet, apply d0331's prototype first.
if ! grep -q "stack.DONE_ATTEMPTS" "$P/z-nile/engine/stack.luau"; then
	git -C "$P" apply "$TOP/z-nile/.tracker/issues/d0331/experiments/prototype.patch"
	python3 "$TOP/z-nile/.tracker/issues/d0331/experiments/apply-docs.py" "$P"
fi
git -C "$P" add -A
GIT_AUTHOR_NAME="c0488-proto" GIT_AUTHOR_EMAIL="c0488-proto@example.invalid" \
	GIT_COMMITTER_NAME="c0488-proto" GIT_COMMITTER_EMAIL="c0488-proto@example.invalid" \
	git -C "$P" commit -qm "proto base" --allow-empty
git -C "$P" update-ref refs/remotes/origin/main HEAD
git -C "$P" apply "$TOP/z-nile/.tracker/issues/c0488/experiments/prototype.patch"

(cd "$P" && bash z-nile/.tracker/issues/c0488/check.sh)
(cd "$P" && ./zn promote-check c0488)
(cd "$P/z-nile" && lune run tests/run -- tests/tooling/treehash.spec.luau tests/acceptance/c0460/requires.spec.luau tests/acceptance/c0193/tree.spec.luau tests/acceptance/c0239/done.spec.luau)
if [[ "${MUTANTS:-0}" == "1" ]]; then
	python3 "$TOP/z-nile/.tracker/issues/c0488/experiments/mutants.py" "$P"
fi
rm -rf "$P"
echo "c0488 proto-run OK"
