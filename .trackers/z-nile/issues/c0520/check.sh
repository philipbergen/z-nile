#!/usr/bin/env bash
# Acceptance checks for c0520. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0520 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0520"

check "AC1: Go internal/projects resolves project roots and homes with parity to projects.luau" lune run tests/run -- "$A/projects.spec.luau"
check "AC2: Go internal/frontmatter and internal/store parse, round-trip, and locate tracker items with parity to store.luau" lune run tests/run -- "$A/frontmatter-store.spec.luau"
check "AC3: Go internal/proc and internal/fsx enforce timeouts (124/123), timing, flock (75), symlink-safe replace, and SHA-256" lune run tests/run -- "$A/proc-fsx.spec.luau"
check "AC4: Go internal/gitx and internal/publish implement plumbing commits, worktrees, and origin/main CAS push/retry" lune run tests/run -- "$A/gitx-publish.spec.luau"
check "AC5: z-nile/go foundation packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and live-store checks" lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
