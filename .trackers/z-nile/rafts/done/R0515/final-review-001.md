# Review 001: R0515 (final mode)
Inputs: ab82e344bfc9b1050fc9776140d142f4f9af8fca (HEAD `6a40305ce7`, `git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0515/R0515.md`, `.trackers/z-nile/issues/active/c0189/c0189.md`, `check.sh`, `acceptance/{hooks_test.go,plan_test.go}`, `guesses.md`, `decisions.md`, `approval.md`, `harvest.md`, `trace.md`, `./zn check c0189` (5/5 pass), `./zn check R0515` (3/3 pass, including `z-nile/check.sh --project z-nile --affected` and `promote-check R0515`).

### F1 [high] `hooks.Run` swallows `git remote` and `git config` errors, failing open on guard checks
Where: `z-nile/go/internal/cmd/hooks/hooks.go:101-109` and `z-nile/go/internal/cmd/hooks/hooks.go:160-163`
Evidence:
1. On lines 101-108, `remotes, _, rrc, rerr := cli.GitRun(ctx, dir, opts.Env, "remote")` ignores `rerr != nil || rrc != 0`, leaving `originListed = false`. If `git remote` fails (for example, corrupt `.git/config` or unreadable config) and `rev-parse --verify -q refs/remotes/origin/main` also fails, `hooks.Run` silently keeps `from = "tree"` and reads the unmerged working tree's hook instead of refusing.
2. On lines 160-163, `cfgOut, _, cfgRC, cfgErr := cli.GitRun(ctx, dir, opts.Env, "config", "--show-scope", "--get-all", ConfigKey)` treats every `cfgErr != nil || cfgRC != 0` identically as `cfgOut = ""`. For `git config --get-all`, only exit code `1` means the key is unset; exit `128` (malformed config) or an exec error means the redirect check failed and must not be treated as "no redirect".
Critique: Both sites violate `zz-arch` rule 2 ("errors returned and never swallowed") and rule 7 ("Guards fail closed. A guard acts only on its one explicit 'no' answer and treats every other outcome as guarded"). A hasty fix might only check `rerr != nil` without checking `rrc != 0`, or treat `cfgRC == 1` as an error and break repos where `core.hooksPath` is unset.
Consequences: Distinguishing `cfgRC == 1` (key absent -> empty `cfgOut`) from `cfgErr != nil || (cfgRC != 0 && cfgRC != 1)` (real error -> exit 1 with `hooks:` error on stderr) preserves normal behavior when `core.hooksPath` is unset while failing closed on malformed config. Checking `rerr != nil || rrc != 0` on `git remote` fails closed before any fallback to `"tree"`. No existing passing case or sequestered acceptance test is broken; editable tests in `z-nile/go/internal/cmd/hooks/hooks_test.go` should cover both malformed-config refusal and an active `core.hooksPath` redirect refusal through `hooks.Run` (note that `acceptance/hooks_test.go`'s `TestAC3_ZnHooksCommand` comment mentions redirecting config at line 456 but does not execute a redirect case through `Run`).
Recommendation: In `z-nile/go/internal/cmd/hooks/hooks.go`, return exit 1 with a `hooks:` stderr message when `git remote` returns `rerr != nil || rrc != 0`, and when `git config --show-scope --get-all core.hooksPath` returns `cfgErr != nil || (cfgRC != 0 && cfgRC != 1)`. Add unit/integration tests in `z-nile/go/internal/cmd/hooks/hooks_test.go` for (a) malformed git config failing closed in both install and `--check` modes, and (b) a local `core.hooksPath` redirect being refused by both install and `--check` without touching the destination hook.
Lesson: zz-arch/guards-trust-only-origin
Erred: zz-execute
Upstream: none

### F2 [medium] `hooks.Run` reads the working-tree hook relative to caller CWD instead of the repository top-level
Where: `z-nile/go/internal/cmd/hooks/hooks.go:95-99` (called from `z-nile/go/cmd/zn/main.go:522-528`)
Evidence: `main.go` passes `Dir: callerCwd(d)` so fixture invocations resolve against the fixture rather than `ZN_LAUNCHER_TOP`. In `hooks.go:97`, `os.ReadFile(filepath.Join(dir, filepath.FromSlash(Source)))` joins `z-nile/lib/repo-hooks/reference-transaction` onto `dir` (the caller's current directory) rather than the repository's worktree root. In a repository with no `origin` remote (such as a clean merge clone after `git remote remove origin`), running `../zn hooks` or `../zn hooks --check` from any subdirectory (e.g. `pickman/` or `z-nile/`) resolves `<repo>/pickman/z-nile/lib/repo-hooks/reference-transaction`, fails to find the file, and exits 1 with `"hooks: this tree's z-nile/lib/repo-hooks/reference-transaction is missing..."`, even though the file exists at `<repo>/z-nile/lib/repo-hooks/reference-transaction`.
Critique: The command works from subdirectories when `origin/main` is present (because `cat-file blob` uses a repo-relative path) but silently breaks from subdirectories when `from == "tree"`. A tempted fix of changing `main.go` to pass `topEnv(d, d.env)` would break fixture tests that invoke `<real-repo>/zn hooks` from a fixture directory under `t.TempDir()`, because `topEnv` follows `ZN_LAUNCHER_TOP` back to the real repo.
Consequences: Keeping `Dir: callerCwd(d)` in `main.go` and resolving the tree root inside `hooks.go` via `git rev-parse --show-toplevel` only when `!fetched` (after `!originListed` is confirmed) fixes subdirectory invocations in no-origin repos, avoids an unnecessary disk read when `origin/main` is used, and leaves bare no-origin repos failing cleanly through `Plan` (empty `source` -> refuse).
Recommendation: In `z-nile/go/internal/cmd/hooks/hooks.go`, remove the unconditional eager `os.ReadFile` before checking `origin`, and when `!fetched` (and `!originListed`), resolve the worktree top-level via `cli.GitRun(ctx, dir, opts.Env, "rev-parse", "--show-toplevel")` and read `filepath.Join(top, filepath.FromSlash(Source))`. Add a test in `z-nile/go/internal/cmd/hooks/hooks_test.go` running `hooks.Run` (both install and `--check`) from a nested subdirectory of a no-origin repository.
Erred: zz-execute
Upstream: none

## Code checks summary
- **Correctness**: `./zn check c0189` (5/5) and `./zn check R0515` (3/3, including `z-nile/check.sh --project z-nile --affected` and `promote-check R0515`) pass. `z-nile/lib/repo-hooks/reference-transaction` (`100755`) and `plan.go` match the design; `hooks.go` has F1 and F2.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/z-nile/issues/active/c0189/acceptance/watch.txt` (generated by `./zn finish`). No `check.sh` or acceptance test was edited.
- **Weak tests**: `hooks_test.go` lacks `hooks.Run` coverage for malformed config, `core.hooksPath` redirect refusal, and subdirectory invocation in a no-origin repo (captured in F1 and F2).
- **Design adherence**: Matches `c0189.md` Design and recorded deviations (`commands_test.go`/`gostatus_test.go` 100->101, `runLocal` placement, `live-cli.watch.txt` entries).
- **Architecture rules**: Standard library only, pure `plan.go` vs edge `hooks.go`, `fsx.ReplaceFile(..., 0o755)` reused, exported identifiers documented; F1 notes fail-closed error handling gaps in `hooks.go`.
- **Performance**: Hook exits immediately on non-`prepared` phases and uses a single `awk` + `git rev-list` fast path; `hooks.Run` only inspects `--first-parent` history on differing `IsOurs` copies.
- **Repository safety**: No guard files modified; `reference-transaction` is read-only and introduces no banned tokens; all tests use `t.TempDir()` with git env stripped.
- **Ruling line / Bounded commands / Overrides / Mutants / Avoid list / Taste**: No ruling lines added; no unbounded commands; `Overrides: none` with zero promoted acceptance specs modified; `[gate] mutants = "suspended"` on `origin/main`; no Avoid list or `taste.md` conflicts.

## Judged criteria (final mode)
None.

Verdict: changes
