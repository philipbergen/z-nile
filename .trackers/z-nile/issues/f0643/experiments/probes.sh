#!/bin/bash
set -u
R="$(mktemp -d "${TMPDIR:-/tmp}/f0643-e12.XXXXXX")"; trap 'rm -rf "$R"' EXIT
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=
cd "$R" && git init -q one && git init -q --object-format=sha256 two
for d in one two; do
  printf 'info 4b825dc642cb6eb9a060e54bf8d69288fbee4904\n' | git -C "$d" cat-file --batch-command
done
mkdir plain && printf 'info 4b825dc642cb6eb9a060e54bf8d69288fbee4904\n' | GIT_CEILING_DIRECTORIES="$R" git -C plain cat-file --batch-command; echo "plain rc=$?"
git -C one remote add origin https://example.invalid/a.git && git -C one ls-remote --get-url origin; echo "ls-remote rc=$?"
git -C one config --list | head -3
