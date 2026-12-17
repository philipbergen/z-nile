#!/usr/bin/env bash
# Acceptance checks for d0646. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0646 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0646"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.
linux=go/internal/testpool/treemode_linux.go
go124=go/internal/testpool/treemode_go124.go
remap=go/internal/cmd/remap/remap.go

check "AC1: treemode_linux.go is built only for linux && !go1.25 && (amd64 || arm64), treemode_go124.go is the complement before Go 1.25, and the Linux walk chmods through /proc/self/fd/ of the open descriptor rather than by name" \
	bash -c "grep -F -q 'linux && !go1.25 && (amd64 || arm64)' '$linux' && grep -F -q '!(linux && (amd64 || arm64))' '$go124' && grep -F -q '/proc/self/fd/' '$linux' && ! grep -F -q 'Fchmodat' '$linux'"

check "AC2: swapping the directory for a symlink after the O_PATH open leaves the symlink target's mode unchanged and chmods the original inode" \
	go test -C go -count=1 -timeout 120s ./internal/testpool/ -run 'TestPinnedChmodIgnoresASwappedSymlink'

check "AC3: remappedBase returns the commit that wraps the remapped merge-base tree, and its comment says so" \
	bash -c "grep -F -q 'func remappedBase(ctx context.Context, env guardutil.Env, idMap map[string]string) (commit string, err error)' '$remap' && grep -F -q 'wrapping the remapped' '$remap'"

check "AC4: go test of internal/testpool and internal/cmd/remap passes" \
	go test -C go -count=1 -timeout 180s ./internal/testpool/ ./internal/cmd/remap/

finish
