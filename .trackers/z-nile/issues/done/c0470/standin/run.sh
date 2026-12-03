#!/usr/bin/env bash
# c0470 stand-in runner: lives outside acceptance/ so `./zn done` does not promote it.
# Builds a throwaway copy of the tooling and the nine promoted specs under z-nile/.cache/,
# patches its status prepared path with standin/check_a.luau + standin/main.patch, and runs
# all nine specs against that copy.
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
ROOT="$1"
STANDIN="$ROOT/z-nile/.cache/c0470-standin-$$"

cleanup() {
  rm -rf "$STANDIN"
}
trap cleanup EXIT

rm -rf "$STANDIN"
mkdir -p "$STANDIN/z-nile" "$STANDIN/pickman/.tracker"

cp "$ROOT/.luaurc" "$STANDIN/.luaurc"
cp "$ROOT/rokit.toml" "$STANDIN/rokit.toml"
cp "$ROOT/.gitignore" "$STANDIN/.gitignore"
cp "$ROOT/zn" "$STANDIN/zn"
cp -R "$ROOT/scripts" "$STANDIN/scripts"
cp "$ROOT/pickman/.tracker/architecture.md" "$STANDIN/pickman/.tracker/architecture.md"

for entry in "$ROOT/z-nile"/*; do
  name="$(basename "$entry")"
  case "$name" in
    next|compaction.txt|go|app) continue ;;
  esac
  cp -R "$entry" "$STANDIN/z-nile/$name"
done
cp "$ROOT/z-nile/.luaurc" "$STANDIN/z-nile/.luaurc"

cp "$HERE/check_a.luau" "$STANDIN/z-nile/engine/standin_c0470.luau"
git -C "$STANDIN" init -q -b main
git -C "$STANDIN" apply "$HERE/main.patch"
git -C "$STANDIN" add -A
git -C "$STANDIN" -c user.name="c0470-standin" -c user.email="c0470-standin@example.invalid" commit -qm "standin"

cd "$STANDIN/z-nile"
exec lune run tests/run -- \
  tests/acceptance/c0053/commands-claim.spec.luau \
  tests/acceptance/c0053/commands-prep.spec.luau \
  tests/acceptance/c0053/commands-start.spec.luau \
  tests/acceptance/c0116/claims.spec.luau \
  tests/acceptance/c0116/compact-record.spec.luau \
  tests/acceptance/c0116/issue-design.spec.luau \
  tests/acceptance/c0116/recombine.spec.luau \
  tests/acceptance/c0278/readers.spec.luau \
  tests/acceptance/f0399/land.spec.luau
