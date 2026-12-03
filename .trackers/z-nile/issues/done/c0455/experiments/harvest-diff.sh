#!/usr/bin/env bash
# c0455 AC10's check, as a script so that harvest.spec.luau can run it on a fixture repository.
# usage: harvest-diff.sh <base> [<item id>...]
# Lists every harvest.md that exists at <base> and was edited or deleted since, except those in an item folder named by
# one of the ids (c0455's own folder and its raft's, which the protocol writes: zz-execute Phase 4 step 5). A rename
# counts as a delete and an add, so an edited harvest.md that moved is listed too. Exit 0 whatever it lists; the caller
# judges the output.
set -euo pipefail
base=$1
shift
git diff --name-only --no-renames --diff-filter=MD "$base"...HEAD | { grep -E '(^|/)harvest\.md$' || true; } | while read -r f; do
  keep=0
  for id in "$@"; do
    case "$f" in */"$id"/harvest.md) keep=1 ;; esac
  done
  if [[ $keep -eq 0 ]]; then echo "$f"; fi
done
