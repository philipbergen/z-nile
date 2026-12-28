#!/usr/bin/env bash
# E5 probe for f0563 design-review-003 F2: fixture ignore rules, capture worktrees and the clean main checkout.
set -euo pipefail
base=$(mktemp -d)
trap 'rm -rf "$base"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CEILING_DIRECTORIES="$base"
run() { # $1 = with|without .gitignore
  local fx="$base/$1"
  mkdir -p "$fx/main" "$fx/origin.git"
  git -C "$fx/origin.git" init --bare -q -b main
  git -C "$fx/main" init -q -b main
  git -C "$fx/main" config user.name T; git -C "$fx/main" config user.email t@example.invalid
  git -C "$fx/main" remote add origin "$fx/origin.git"
  mkdir -p "$fx/main/.trackers/z-nile/issues/f0001"
  echo "# f0001" >"$fx/main/.trackers/z-nile/issues/f0001/f0001.md"
  [[ $1 == with ]] && printf '.cache/\n.worktree/\n' >"$fx/main/.gitignore"
  git -C "$fx/main" add -A; git -C "$fx/main" commit -qm "tracker: new f0001 seed"; git -C "$fx/main" push -qu origin main
  git -C "$fx/main" worktree add -q -b capture-x "$fx/main/.worktree/capture-x" origin/main
  mkdir -p "$fx/main/.cache"; echo board >"$fx/main/.cache/board.html"
  echo "main status ($1): [$(git -C "$fx/main" status --porcelain | tr '\n' ' ')]"
  local wt="$fx/main/.worktree/capture-x"
  mkdir -p "$wt/.cache/idea-run/f0001"; echo p >"$wt/.cache/idea-run/f0001/mature"; printf 'row\n' >"$wt/.cache/measure.tsv"
  echo "# f0001 matured" >"$wt/.trackers/z-nile/issues/f0001/f0001.md"
  echo "x" >"$wt/.trackers/z-nile/issues/f0001/idea-review-001.md"
  git -C "$wt" add -A
  echo "capture staged ($1): [$(git -C "$wt" diff --cached --name-only | tr '\n' ' ')]"
  echo "measure.tsv still on disk ($1): $([[ -f $wt/.cache/measure.tsv ]] && echo yes || echo no)"
}
run without
run with
