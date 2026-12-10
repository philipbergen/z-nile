#!/usr/bin/env bash
# E5 probe for f0482's AC3 fixture (f0563 design-review-003 F2): the seed's ignore rules, the .worktree/ worktrees,
# .cache/dispatch/ questions and the clean main checkout that AC3's porcelain assertion requires.
set -euo pipefail
base=$(mktemp -d)
trap 'rm -rf "$base"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CEILING_DIRECTORIES="$base"
run() { # $1 = with|without .gitignore
  local fx="$base/$1"
  mkdir -p "$fx/main" "$fx/origin.git"
  git -C "$fx/origin.git" init --bare -q -b main
  git -C "$fx/main" init -q -b main
  git -C "$fx/main" config user.name T; git -C "$fx/main" config user.email f0482@example.invalid
  git -C "$fx/main" remote add origin "$fx/origin.git"
  mkdir -p "$fx/main/.trackers/z-nile/issues/c0005"
  echo "# c0005" >"$fx/main/.trackers/z-nile/issues/c0005/c0005.md"
  echo "## Q1: x" >"$fx/main/.trackers/z-nile/issues/c0005/questions.md"
  [[ $1 == with ]] && printf '.cache/\n.worktree/\n' >"$fx/main/.gitignore"
  git -C "$fx/main" add -A; git -C "$fx/main" commit -qm "seed fixture"; git -C "$fx/main" push -qu origin main
  # AC3's worktrees and dispatch questions, as post_actions_test.go makes them
  git -C "$fx/main" worktree add -q -b prep-prep-approve "$fx/main/.worktree/prep-prep-approve" origin/main
  git -C "$fx/main" worktree add -q -b R0001/1/c0008 "$fx/main/.worktree/R0001" origin/main
  mkdir -p "$fx/main/.cache/dispatch/c0003" "$fx/main/.cache/dispatch/c0004/z-design-design-c0004-1"
  echo "## Q1" >"$fx/main/.cache/dispatch/c0003/questions.md"
  echo "## Q1" >"$fx/main/.cache/dispatch/c0004/z-design-design-c0004-1/questions.md"
  # a tracker answer published to origin/main and pulled, as POST /api/answer source=tracker does
  local wt="$fx/main/.worktree/prep-prep-approve"
  echo "**Answer:** Option A" >>"$wt/.trackers/z-nile/issues/c0005/questions.md"
  git -C "$wt" commit -qam "tracker: answer c0005"; git -C "$wt" push -q origin HEAD:main
  git -C "$fx/main" pull -q --ff-only origin main
  echo "main status ($1): [$(git -C "$fx/main" status --porcelain | tr '\n' ' ')]"
}
run without
run with
