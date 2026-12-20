# Review 001: R0359 (final mode)
Inputs: commit `90aaba072d9e740feb104dd7ce56a0de3caf84d1` (`HEAD` `cf9fa51e01` with verification log and trace skeleton), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0359/R0359.md`, `.trackers/z-nile/rafts/active/R0359/trace.md`, `.trackers/z-nile/issues/active/c0194/{c0194.md,check.sh,guesses.md,harvest.md,acceptance/*.spec.luau}`, `z-nile/check.sh --affected` (PASS, 494.0s), `./zn check c0194` (PASS, 6/6), `./zn trace R0359 --check` (ok: R0359).

### F1 [high] `PrepareCaches` only checks `.tracker` and misses all registered project homes in a real clone of this repository
Where: `z-nile/go/internal/tmp/jail.go:35-93` (`PrepareCaches`), `z-nile/go/internal/tmp/tmp_test.go:130-163` (`TestPrepareCachesAndJailProfile`)
Evidence: On current `main` (since `c0489`), `z-nile/.tracker` and `pickman/.tracker` do not exist; all eight project homes (`pickman`, `z-nile`, `arcade`, `portal`, `snake`, `invaders`, `asteroids`, `artillery`) are registered in `z-nile/projects.toml` with roots under `.trackers/<name>`. `PrepareCaches` only checks `os.Lstat(filepath.Join(home, ".tracker"))` (lines 67 and 85) and never calls `HomesOf(sub)` (`z-nile/go/internal/tmp/tmp.go:345-380`, which loads `projects.Load(checkout)` and falls back to `.tracker`). When running the documented unguarded-code flow (`tree=$(./zn tmp new unguarded); git clone --no-hardlinks . "$tree/repo"; ./zn tmp jail "$tree" -- sh -c 'cd repo/z-nile && lune run tests/run -- ...'`), `PrepareCaches` prepares only `<tree>/repo/.cache` and omits `<tree>/repo/z-nile/.cache` and every other project home's `.cache`, so `sandbox-exec` denies writes to `repo/z-nile/.cache` (`Operation not permitted`).
Critique: `./zn tmp jail` fails on any real clone of this repository, breaking the exact guard-prototype and guard-mutant workflow AC1, `zz-test`, and `z-design` require. The author will be tempted to add an ad-hoc `.trackers/` directory scan beside the `.tracker` check.
Consequences: An ad-hoc `.trackers/` scan duplicates project-registry discovery (`zz-arch` rule 5: one reader per format) and risks following a symlinked home directory inside the clone if `HomesOf`'s `os.Stat` is used without an `os.Lstat` check on each home. Reusing `HomesOf(sub)` plus checking `os.Lstat(home)` is a non-symlink directory keeps one reader (`internal/projects`), preserves stand-in `.tracker` fixtures (`tmp.spec`), and blocks symlink escapes.
Recommendation: In `PrepareCaches` (`z-nile/go/internal/tmp/jail.go`), for each direct child `sub` of `tree` that is a checkout (`os.Lstat(filepath.Join(sub, ".git")) == nil`), call `HomesOf(sub)` and add `.cache` for each returned home after verifying `os.Lstat(home)` is a plain non-symlink directory (retaining the direct `sub/.tracker` check for standalone home fixtures). Add Go unit tests in `z-nile/go/internal/tmp/tmp_test.go` covering (a) a `projects.toml`-based checkout using `.trackers/z-nile` and `.trackers/pickman` with no `.tracker` folders plus an unrelated `docs/` folder, asserting `PrepareCaches` prepares `repo/.cache`, `repo/z-nile/.cache`, and `repo/pickman/.cache` (and not `docs/.cache`), and (b) a symlinked home directory being skipped/refused.
Erred: zz-execute
Upstream: z-design

### F2 [high] `BuildJailPlan` and `cmd/tmp` break `PICKMAN_FENCE_REAL_GIT` from worktrees and export `GIT_COMMON_DIR` into the jailed clone
Where: `z-nile/go/internal/tmp/jail.go:131-147` (`BuildJailPlan`), `z-nile/go/internal/cmd/tmp/tmp.go:311-315` (`Run` `"jail"`)
Evidence:
1. `BuildJailPlan` sets `outerGit := filepath.Join(outerCheckout, ".git")` and appends it to `PICKMAN_FENCE_REAL_GIT`. When `tree` lives under a worktree's `.cache/.tmp` (e.g. `.worktree/R0359/.cache/.tmp/unguarded.XXXXXX`), `outerCheckout/.git` is a regular file (`gitdir: ...`), not a directory. `z-nile/tests/lib/fence.luau:900` (`fixtureOfGuarded`) requires `fs.isDir(real)` for an entry in `PICKMAN_FENCE_REAL_GIT` to prove an outer guard; a file entry is ignored, so nested spec runs inside `./zn tmp jail` from a worktree are refused (`cannot jail this run`).
2. `cmd/tmp/tmp.go:314` sets `inh.Common = envGet(opt.Env, "GIT_COMMON_DIR")` instead of resolving the outer checkout's git common directory, and `jail.go:144-146` appends `"GIT_COMMON_DIR=" + inh.Common` to `plan.Env`. Whenever `inh.Common` is non-empty, exporting `GIT_COMMON_DIR` into the jailed clone forces `git` inside the clone to read the outer repository's `.git` directory instead of the clone's own `.git`.
Critique: `Inherited.Common` is the outer checkout's git common directory to add to `PICKMAN_FENCE_REAL_GIT`, never a `GIT_COMMON_DIR` override for the jailed child. The author will be tempted to remove only the `GIT_COMMON_DIR` export while leaving `outerGit := filepath.Join(outerCheckout, ".git")`.
Consequences: Leaving `outerGit` as `<outerCheckout>/.git` keeps worktree-hosted `./zn tmp jail` runs broken whenever `PICKMAN_FENCE_REAL_GIT` is not already populated by an outer runner, because `<worktree>/.git` is a file rather than a directory. Resolving the outer checkout's `--git-common-dir` (when `outerCheckout` is a git checkout) and appending that directory to `PICKMAN_FENCE_REAL_GIT` without exporting `GIT_COMMON_DIR` works from both the main checkout and any worktree.
Recommendation: In `z-nile/go/internal/cmd/tmp/tmp.go`, resolve the outer checkout's real git common directory (e.g. via `git -C <outerCheckout> rev-parse --path-format=absolute --git-common-dir` or reading `<outerCheckout>/.git` and `commondir`) into `inh.Common` instead of reading `GIT_COMMON_DIR` from `opt.Env`. In `BuildJailPlan` (`z-nile/go/internal/tmp/jail.go`), append `inh.Common` (if non-empty) to `PICKMAN_FENCE_REAL_GIT` (only appending `outerGit` when it is a directory or `inh.Common` is empty) and remove the `env = append(env, "GIT_COMMON_DIR="+inh.Common)` block. Add Go unit tests in `z-nile/go/internal/tmp/tmp_test.go` verifying (a) `inh.Common` is appended to `PICKMAN_FENCE_REAL_GIT` and `GIT_COMMON_DIR` is absent from `plan.Env`, and (b) a worktree-shaped `outerCheckout` (with `.git` as a file) resolves its common `.git` directory into `PICKMAN_FENCE_REAL_GIT`.
Erred: zz-execute
Upstream: none

### F3 [high] `z-nile/lib/tmp.sh` writes through a symlinked `.cache` (or intermediate symlink) and fails open on a symlinked `$TMPDIR`
Where: `z-nile/lib/tmp.sh:11-24` (`_pickman_tmp_root_of`)
Evidence:
```sh
cand="${TMPDIR:-}"
if [ -n "$cand" ]; then
	case "$cand" in
	*/.cache/.tmp | */.cache/.tmp/*)
		if [ -d "$cand" ] && [ ! -L "$cand" ]; then
			_pickman_tmp_refuse_link "$cand" || return 1
			printf '%s\n' "$cand"
			return 0
		fi
		;;
	esac
fi
```
1. When `TMPDIR=<co>/.cache/.tmp` (as `scripts/hooks/session-tmp.sh` exports in every agent session) and `<co>/.cache` is a symlink to `/outside` where `/outside/.tmp` is a real directory, `[ -d "$cand" ]` follows `.cache` (true) and `[ ! -L "$cand" ]` tests only `.tmp` (true). `_pickman_tmp_root_of` returns `$cand` without checking `.cache`, and `pickman_tmp_new` runs `mktemp -d "$root/$kind.XXXXXX"` through the symlink into `/outside/.tmp/`. The same occurs for `TMPDIR=<co>/.cache/.tmp/link/sub` where `link` is a symlink and `sub` is a real directory.
2. When `TMPDIR=<main>/.cache/.tmp` (or `<main>/.cache/.tmp/link`) and the leaf itself is a symlink, `[ ! -L "$cand" ]` is false, so instead of refusing (`is not a plain folder (a symlink or a file); refusing. Stop and report this.`), `_pickman_tmp_root_of` silently falls through to `top="$(git rev-parse ...)"` and writes in the current worktree's `.cache/.tmp` instead of failing closed (`zz-arch` rule 7).
Critique: `z-nile/lib/tmp.sh` runs unjailed in `z-nile/check.sh` and `z-nile/lib/par.sh`; writing through a swapped `.cache` symlink violates `c0077`'s and `c0194`'s symlink guard, and failing open on a symlinked `$TMPDIR` hides tampering. The author will be tempted to add only `_pickman_tmp_refuse_link "$(dirname "$cand")"`.
Consequences: Checking only the immediate parent still misses multi-segment `TMPDIR` paths like `<co>/.cache/.tmp/link/sub` and still falls through when `$cand` is a symlink. Mirroring `tmp.Place` (`z-nile/go/internal/tmp/tmp.go:168-219`) — stripping trailing slashes, locating the `*/.cache/.tmp` prefix, and checking `.cache`, `.tmp`, and every existing segment down to `$cand` with `_pickman_tmp_refuse_link` before falling back — closes both holes cleanly.
Recommendation: Update `_pickman_tmp_root_of` in `z-nile/lib/tmp.sh` so that whenever `$cand` matches `*/.cache/.tmp` or `*/.cache/.tmp/*` (after stripping trailing slashes):
1. Locate the `.cache/.tmp` prefix, and check `_pickman_tmp_refuse_link` on `.cache`, `.tmp`, and every component down to `$cand`, refusing immediately (never falling through) if any is a symlink or non-directory file.
2. Only fall back to the current checkout's `.cache/.tmp` when `$cand` does not exist and none of `.cache`, `.tmp`, or intermediate segments is a symlink or non-directory file.
Add test cases (in `z-nile/go/internal/tmp/tmp_test.go` or a non-sequestered tooling spec) proving `pickman_tmp_new` refuses and writes nothing to the symlink target when (a) `TMPDIR=<co>/.cache/.tmp` with `<co>/.cache` a symlink to a directory containing `.tmp`, (b) `TMPDIR=<co>/.cache/.tmp/link/sub` with `link` a symlink, and (c) `TMPDIR=<other>/.cache/.tmp` where `.tmp` is a symlink while `cwd` is a different checkout.
Erred: zz-execute
Upstream: z-design

## Code checks summary
- **Correctness**: `z-nile/check.sh --affected` passed (494.0s), `./zn check c0194` passed (6/6), `./zn trace R0359 --check` passed (`ok: R0359`). Three high correctness/safety defects found in `z-nile/go/internal/tmp/jail.go`, `z-nile/go/internal/cmd/tmp/tmp.go`, and `z-nile/lib/tmp.sh` (F1–F3).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths lists only `A .trackers/z-nile/issues/active/c0194/acceptance/watch.txt` (written by `./zn finish`) and the two declared Conditional Override files under `.trackers/z-nile/issues/c0075/acceptance/` (`jail-argv.spec.luau` and `linux-jail-script.spec.luau`), whose diffs match `c0194.md`'s Overrides specification line for line.
- **Weak tests**: F1–F3 were missed because `tmp_test.go` tested `PrepareCaches` only on a `.tracker` fixture (not `projects.toml` / `.trackers/`), did not test `BuildJailPlan` with `inh.Common` or a worktree `.git` file, and `callers.spec` tested `tmp.sh` link refusal only with a non-`.cache/.tmp` decoy `TMPDIR`.
- **Design adherence**: Matches `c0194.md` (including the Go-only rework, `c0610`/`f0616` integration, and the two recorded deviations in `Verification log`) except F1–F3.
- **Architecture rules**: Go-only tooling (`z-nile/go/internal/tmp`, `z-nile/go/internal/cmd/tmp`, `z-nile/go/internal/proc/startid*.go`), standard library only, exported identifiers documented, `t.Parallel()` on all new Go tests, `./zn reach-check` green, `cachepaths.ALLOWED` and `loops.ALLOWED` updated. F1 bends `zz-arch` rule 5 (not using `HomesOf` / `internal/projects` in `PrepareCaches`); F3 bends rule 7 (fail-closed symlink check in `tmp.sh`).
- **Performance**: `lsof` called once per sweep with 15s timeout; `WalkDir` short-circuits at the idle cutoff; `proc.StartID` uses direct Darwin `sysctl` / Linux `/proc` with zero Perl/`ps` spawns.
- **Repository safety**: `fencerules.luau` allow-list entries for `c0194`'s promoted specs (`runner.spec`, `docs.spec`, `tmp.spec`) are narrow and justified; `sigguard` and `pickman_signal_jail` pass; `testpool` profile denies `<cache>/.tmp` before allowing `<workerScratch>`. F3 is a symlink-guard gap in unjailed `tmp.sh`.
- **Bounded commands**: `RunJail` enforces `--time` (default 60s, max 3600s, exit 124) with `context.WithTimeout` and `proc.SignalGroup(..., SIGKILL)`; `lsofWorkingDirs` uses a 15s context timeout. No unbounded processes added.
- **Overrides**: `z-nile/tests/acceptance/c0172/merge.spec.luau` (3 cases) and `.trackers/z-nile/issues/c0075/acceptance/{jail-argv,linux-jail-script}.spec.luau` match `c0194.md`'s Overrides line exactly.
- **Ruling lines / Avoid list / Taste / Mutants / Lessons**: No `shipped:` or `Ruled (user, ...)` lines added; no `taste.md` or Avoid-list violations; `[gate] mutants = "suspended"` on `origin/main:z-nile/settings.toml`; `./zn lessons` searched (no matching active lesson repeated).

## Judged criteria (final mode)
None (`c0194.md` declares no Judged criteria).

Verdict: changes
