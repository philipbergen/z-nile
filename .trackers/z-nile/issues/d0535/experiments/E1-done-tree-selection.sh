#!/usr/bin/env bash
# d0535 E1: rebuild R0239's done tree as `./zn done` built it on 2026-12-05 (main at 13d96ff08, R0239's top layer
# 93f724713 merged --no-commit, c0506's acceptance promoted, the items moved to done/) in a throwaway clone under
# $TMPDIR, and count what the selector picks with and without `--base <forkBase>` (9b69f66f6). Read-only on the real
# repository: `git clone --shared --no-checkout` reads its objects and writes only the clone.
# Run: ./zn run --time 300 -- bash .trackers/z-nile/issues/d0535/experiments/E1-done-tree-selection.sh "$(git rev-parse --show-toplevel)"
set -euo pipefail
src=$1
d="${TMPDIR:-/tmp}/d0535-e1-clone"
rm -rf "$d"
git clone -q --shared --no-checkout "$src" "$d"
cd "$d"
id=(-c user.email=e1@example.invalid -c user.name=e1)
git "${id[@]}" checkout -q --detach 13d96ff08
git update-ref refs/remotes/origin/main 13d96ff08
git "${id[@]}" merge -q --no-ff --no-commit 93f724713
mkdir -p z-nile/tests/acceptance .trackers/z-nile/issues/done .trackers/z-nile/rafts/done
git mv .trackers/z-nile/issues/active/c0506/acceptance z-nile/tests/acceptance/c0506
git mv .trackers/z-nile/issues/active/c0506 .trackers/z-nile/issues/done/c0506
git mv .trackers/z-nile/rafts/active/R0239 .trackers/z-nile/rafts/done/R0239
own=$(lune run z-nile/affected -- --project z-nile)
fork=$(lune run z-nile/affected -- --project z-nile --base 9b69f66f6)
echo "own diff (plain --affected): $(printf '%s\n' "$own" | grep -c . || true) specs"
printf '%s\n' "$own"
echo "--base 9b69f66f6 (what done passed): $(printf '%s\n' "$fork" | grep -c . || true) specs"
echo "paths changed since the fork base: $(git diff --name-only --no-renames 9b69f66f6 | wc -l | tr -d ' ')"
echo "of them main's own (9b69f66f6..13d96ff08): $(git diff --name-only 9b69f66f6 13d96ff08 | wc -l | tr -d ' ')"
git diff --name-only 9b69f66f6 13d96ff08 | grep -E '^z-nile/(tests/run|tests/lib/|engine/main)' || true
rm -rf "$d"
