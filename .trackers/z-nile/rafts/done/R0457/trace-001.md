# Trace: R0457

Commit: 731af0b4b67bca2d12155f242084e71538db8da6

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0762:P1: Signal jail pool-exec misses --dir inside .cache check copies | .trackers/z-nile/issues/active/d0762/d0762.md:50 | .trackers/z-nile/issues/active/d0762/check.sh:48 | z-nile/lib/fence.sh:628 |
| d0762:AC1: pickman_signal_jail passes --dir <main>/.cache/live and ZN_LIVE_ROOT=<main> to znlive pool-status and pool-exec when ZN_LIVE_DIR is unset from inside .cache/ behind a .cache/.git sentinel (main checkout and linked worktree), preserves explicit ZN_LIVE_DIR, omits --dir when resolved main is empty, and stays clean under set -u | .trackers/z-nile/issues/active/d0762/d0762.md:50 | .trackers/z-nile/issues/active/d0762/check.sh:48 | z-nile/lib/fence.sh:628 |
| d0762:AC2: existing pool_eligible refusal guards (pool-off, live-off, spec-fence, test-fence, and checkout_root under .cache/) remain unchanged and fall back fail-closed without calling znlive | .trackers/z-nile/issues/active/d0762/d0762.md:88 | .trackers/z-nile/issues/active/d0762/check.sh:49 | z-nile/lib/fence.sh:617 |
| d0762:AC3: real znlive pool-status --autostart --dir <main>/.cache/live with ZN_LIVE_ROOT=<main> resolves past a .cache/.git sentinel and still refuses the spec-fence marker as the default state dir | .trackers/z-nile/issues/active/d0762/d0762.md:79 | .trackers/z-nile/issues/active/d0762/check.sh:50 | z-nile/lib/fence.sh:639 |
| d0762:AC4: acceptance holds Go only (gofmt clean, no .luau), z-nile/lib/fence.sh passes bash -n, and repoguards (incl. cachepaths.luau and signal-jail), testpool, livecmd, and modtest pass go test -count=1 | .trackers/z-nile/issues/active/d0762/d0762.md:74 | .trackers/z-nile/issues/active/d0762/check.sh:51 | z-nile/tests/lib/cachepaths.luau:193 |
| d0762:AC5: none | .trackers/z-nile/issues/active/d0762/d0762.md:147 | .trackers/z-nile/issues/active/d0762/check.sh:48 | z-nile/lib/fence.sh:628 |
| d0762:AC6: none | .trackers/z-nile/issues/active/d0762/d0762.md:150 | .trackers/z-nile/issues/active/d0762/check.sh:48 | z-nile/lib/fence.sh:628 |

## Source files

| file | claims |
|---|---|
| z-nile/lib/fence.sh | d0762:P1, d0762:AC1, d0762:AC2, d0762:AC3, d0762:AC4 |
| z-nile/tests/lib/cachepaths.luau | d0762:AC4 |
