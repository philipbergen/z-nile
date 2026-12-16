#!/usr/bin/env bash
# Acceptance checks for c0610. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0610 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0610"

check "AC1: .vscode/settings.json excludes .worktree, .cache, and sourcemaps" lune run tests/run -- "$A/vscode-excludes.spec.luau"
check "AC2: .metadata_never_index and backup xattr stamped on .worktree and .cache" lune run tests/run -- "$A/stamping.spec.luau"
check "AC3: worktree-prune --all-merged prunes eligible worktrees, enforces safety invariants, and matches Luau/Go" lune run tests/run -- "$A/worktree-prune-all-merged.spec.luau"
check "AC4: tests/run and check.sh clean passing fixtures, sweep leaked TMPDIR dirs, and route ZN_SCRATCH_DIR safely" lune run tests/run -- "$A/cleanup-and-scratch.spec.luau"
check "AC5: usage text and skills document changes and helpers invoke neither sudo nor tmutil" lune run tests/run -- "$A/docs-and-guards.spec.luau"
check "AC6: cachepaths, repo-fence, sigguard, and Go scratch/cli/worktree tests pass" bash -c 'ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0077/cache-paths.spec.luau tests/tooling/repo-fence.spec.luau && source "$ZN_ROOT/z-nile/lib/fence.sh" && source "$ZN_ROOT/z-nile/lib/goenv.sh" && gocache="${ZN_SCRATCH_DIR:+$ZN_SCRATCH_DIR/go-build}" && gocache="${gocache:-$PWD/.cache/go-build}" && gotmp="${ZN_SCRATCH_DIR:+$ZN_SCRATCH_DIR/tmp}" && gotmp="${gotmp:-${TMPDIR:-/tmp}}" && mkdir -p "$gocache" "$gotmp" && cd "$ZN_ROOT/z-nile/go" && GOCACHE="$gocache" GOTMPDIR="$gotmp" go run ./cmd/sigguard . && GOCACHE="$gocache" GOTMPDIR="$gotmp" pickman_signal_jail -- go test -count=1 ./internal/scratch ./internal/cmd/cli ./internal/cmd/worktree'

finish
