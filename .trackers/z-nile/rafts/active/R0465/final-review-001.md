# Review 001: R0465 (final mode)
Inputs: commit 85faaf8724 (top layer 673e9815cd, `git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0465/R0465.md`, `.trackers/z-nile/issues/active/d0760/d0760.md`, `.trackers/z-nile/issues/active/d0760/check.sh`, `.trackers/z-nile/issues/active/d0760/acceptance/gocache_test.go`, `.trackers/z-nile/issues/active/d0760/explainer.html`, `z-nile/settings.toml`, `z-nile/go/internal/gocache/`, `z-nile/go/internal/cmd/gocache/`, `z-nile/go/cmd/zn/`, `z-nile/go/internal/cmd/gostatus/gostatus_test.go`, `z-nile/tests/lib/cachepaths.luau`, `z-nile/tests/tooling/live-cli.watch.txt`, `taste.md`, `z-nile/README.md`.

### F1 [medium] `zn gocache prune --dir ""` silently falls back to pruning the real default Go build cache instead of failing closed
Where: `z-nile/go/internal/cmd/gocache/gocache.go:61-74`, `z-nile/go/internal/cmd/gocache/gocache.go:105-112`
Evidence: When invoked as `zn gocache prune --dir ""` (for example from a shell script running `zn gocache prune --dir "$CACHE_DIR"` when `$CACHE_DIR` is unset), `case arg == "--dir":` accepts `args[i+1]` (`""`) and assigns `dir = ""` without checking for an empty value. Line 105 (`if dir == ""`) then treats `--dir` as omitted, calls `core.ResolveCacheDir(opt.Env)`, and deletes `# test log` files from the operator's default `$HOME/.cache/zn/go-build` (or `$GOCACHE`). By contrast, `case strings.HasPrefix(arg, "--dir="):` on lines 68-73 explicitly rejects an empty value with exit 2.
Critique: A destructive file-deletion command must fail closed when a path flag is explicitly supplied with an empty value (`zz-arch` rules 6–8, AC3 flag/path validation). A naive fix that only checks `dir == ""` inside `case arg == "--dir":` still leaves `--dir "   "` falling through to exit 1 (`gocache: cache directory is empty`) instead of exit 2 with usage, and still conflates "flag omitted" with "flag supplied".
Consequences: Tracking `dirSet := false` and rejecting `strings.TrimSpace(val) == ""` with exit 2 (`gocache: --dir requires a path\n` + usage) in both `--dir <val>` and `--dir=<val>` makes both spellings consistent, fails closed before touching any cache, and never falls back to `ResolveCacheDir` when `--dir` was passed. No existing test expects `--dir ""` to target the default cache.
Recommendation: In `z-nile/go/internal/cmd/gocache/gocache.go`, add `dirSet := false`, set `dirSet = true` on `--dir`/`--dir=`, reject `strings.TrimSpace(dir) == ""` with exit 2 naming `--dir` and usage in both branches, and call `core.ResolveCacheDir(opt.Env)` only when `!dirSet`. Add unit tests in `z-nile/go/internal/cmd/gocache/gocache_test.go` (`TestRunInvalidUsage` or a dedicated test with `HOME` pointing at a populated fixture cache) covering `prune --dir ""`, `prune --dir=`, and `prune --dir "   "` to verify exit 2 and zero deletions.
Erred: zz-execute
Upstream: z-design

### F2 [low] `envLookup` returns the first matching entry instead of the last when `environ` has duplicate keys
Where: `z-nile/go/internal/gocache/gocache.go:63-71`
Evidence: `envLookup` scans `environ` from index `0` upward and returns the first `strings.CutPrefix(kv, prefix)` match. Passing `append(os.Environ(), "GOCACHE=/tmp/override")` when `GOCACHE` is already set in `os.Environ()` resolves the earlier `GOCACHE` value instead of `/tmp/override` (the opposite of POSIX and Go `os/exec` last-wins semantics).
Critique: While `cmd/zn` passes `os.Environ()` directly, any Go caller or test that appends overrides to `os.Environ()` when invoking `ResolveCacheDir` or `cmdgocache.Run` will silently resolve the wrong cache directory. A fix that skips empty values while scanning backward would also be wrong because an explicit `GOCACHE=` override should clear an earlier `GOCACHE=/old`.
Consequences: Scanning `environ` from `len(environ)-1` down to `0` and returning on the first match gives exact last-wins semantics (including explicit empty overrides falling through to `ZN_GOCACHE`/`XDG_CACHE_HOME`/`HOME`) with zero extra allocations and no signature change.
Recommendation: Iterate `environ` in reverse inside `envLookup` (`for i := len(environ) - 1; i >= 0; i--`) and add cases in `z-nile/go/internal/gocache/gocache_test.go` (`TestResolveCacheDir`) asserting `[]string{"GOCACHE=/old", "GOCACHE=/new"}` resolves `/new` and `[]string{"GOCACHE=/old", "GOCACHE=", "HOME=/h"}` resolves `/h/.cache/zn/go-build`.
Erred: zz-execute
Upstream: none

## Checks summary (final mode + unreviewed `normal` design audit)
- **Correctness**: `z-nile/check.sh --affected` passed in 99.5s (35/35 Go packages green, `stylua`/`selene`/`gofmt`/`go vet`/skills/parity clean); `./zn check d0760` passed (proof-cache hit `e9fe8973ea35`). Edge-case audit found F1 (medium) and F2 (low).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `A .trackers/z-nile/issues/active/d0760/acceptance/watch.txt` (written by `./zn finish`); `check.sh` and `acceptance/gocache_test.go` are unchanged.
- **Weak tests**: Acceptance and unit tests are deterministic, parallel, and cover boundaries (`49`/`50` bytes), symlinks, FIFOs, short files, and context cancellation; missing `--dir ""` edge case is covered by F1.
- **Design adherence**: Implementation matches `d0760.md` and the 2026-12-24 Tier 3 Option 1 approval; the two local deviations (`z-nile/tests/lib/cachepaths.luau` and `gostatus_test.go` count `96 -> 97`) are documented in `## Verification log`.
- **Architecture rules (`zz-arch`)**: Go stdlib only, no CGO, no `os/exec`, pure helpers separated from filesystem edge, thin CLI adapter, exported identifiers documented, exhaustive command lists updated.
- **Performance**: `O(entries)` scan reading at most 11 bytes per `-d` file, `O(1)` memory, prompt `ctx.Err()` checks.
- **Repository safety**: No real-repo writes, no guard weakening, no signal/kill calls, `cachepaths.luau` allowlist entry verified symlink-safe (`Lstat` + `O_NOFOLLOW`), all fixtures under `t.TempDir()` with `@example.invalid`.
- **Lessons / Bounded commands / Overrides / Ruling line / Mutants / Avoid / Taste / Simplification**: No matching lessons (`./zn lessons gocache test cache prune`: none), `lessons_harvest` and `mutants` are `suspended` on `origin/main:z-nile/settings.toml`, `Overrides: none` with zero promoted specs edited, no ruling lines added, experiments ran via `./zn run --time`, no Avoid or `taste.md` violations, code is lean.
- **Unreviewed `normal` design (`d0760`)**: Scope matches capture + 2026-12-24 Option 1 approval; E1–E5 run with concrete fallbacks; Producer/Consumer/Lifecycle Matrix complete; `./zn explain d0760` passes (`ok`); `risk: normal` is appropriate (no `Level:` raise).

## Judged criteria (final mode)
none

Verdict: changes
