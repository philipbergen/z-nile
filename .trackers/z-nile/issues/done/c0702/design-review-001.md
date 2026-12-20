# Review 001: c0702 (design mode)
Inputs: stage `.cache/plumbing/c0702` (base `b085e698ad7db68b344b2d46b2ad9590745dde5f`, main `a804ca625ac36afe52007586c3d963f08f8f383f`); `.trackers/z-nile/issues/c0702/c0702.md`, `guesses.md`, `check.sh`, `acceptance/c0702_test.go`, `idea-review-001.md`, `idea-refute-001.md`; `z-nile/go/internal/cmd/stagegate/stagegate.go`, `z-nile/go/internal/cmd/audit/audit.go`, `z-nile/go/internal/gitx/batch.go`, `z-nile/go/internal/cmd/query/list.go`, `z-nile/go/internal/modtest/twins_test.go`

### F1 [high] New Go source `audit/tree.go` is omitted from `live-cli.watch.txt`, breaking `internal/modtest` (AC4), and `Affected specs` omits `gitx/batch.go`
Where: `c0702.md` (`### Architecture and interfaces` item 2, `### Touched modules`, `### Affected specs`, `## Implementation steps`)
Evidence:
- `c0702.md` creates a new non-test Go source file `z-nile/go/internal/cmd/audit/tree.go`.
- `z-nile/go/internal/modtest/twins_test.go:53-75` (`TestLiveSpecsWatchEveryGoSource`, matching `z-nile/go/cmd/znlive/watch_test.go:49-71`) walks `z-nile/go` for every non-test `*.go` file and fails if `z-nile/tests/tooling/live-cli.watch.txt` does not list it.
- `check.sh` AC4 explicitly runs `go test -count=1 ... ./internal/modtest` (and the gate always selects `./internal/modtest` on any Go change). Neither `### Touched modules`, `## Implementation steps`, nor `## Regression guard` mentions `z-nile/tests/tooling/live-cli.watch.txt`.
- Additionally, `### Affected specs` ran `./zn affected` on only 3 of the 7 touched modules (`stagegate.go`, `audit.go`, `tree.go`), omitting `z-nile/go/internal/gitx/batch.go`; running `./zn affected` on all 7 touched paths also selects `z-nile/tests/acceptance/f0480/version.spec.luau`.
Critique: An executor following the design creates `audit/tree.go` and immediately fails AC4 and the gate on `TestLiveSpecsWatchEveryGoSource`. The author will be tempted to either add `live-cli.watch.txt` to Touched modules or fold the new `Tree` code into `audit.go`.
Consequences:
- Keeping `z-nile/go/internal/cmd/audit/tree.go` requires adding `z-nile/tests/tooling/live-cli.watch.txt` to `### Touched modules` and `## Implementation steps` (inserting `z-nile/go/internal/cmd/audit/tree.go` in sorted order in the same commit) and rerunning `./zn affected` across all touched paths (which adds `z-nile/tests/tooling/live-cli.spec.luau` and `z-nile/tests/acceptance/f0480/version.spec.luau`). Because `live-cli.watch.txt` is a tooling watch file, not a promoted acceptance spec under `tests/acceptance/`, `Overrides: none` remains valid.
- Alternatively, placing `DirEntry`, `Tree`, `diskTree`, `scanItemsTree`, `RunAuditTree`, and `MembershipTree` inside existing `z-nile/go/internal/cmd/audit/audit.go` avoids adding any new non-test Go file and requires no `live-cli.watch.txt` edit (though `./zn affected` still needs to include `z-nile/go/internal/gitx/batch.go`).
Recommendation: Either add `z-nile/tests/tooling/live-cli.watch.txt` to `### Touched modules` and `## Implementation steps` (adding `z-nile/go/internal/cmd/audit/tree.go` to it before running `modtest`), or keep the new `Tree` types and functions in existing `z-nile/go/internal/cmd/audit/audit.go`. In either case, rerun `./zn affected` across every path in `### Touched modules` (including `z-nile/go/internal/gitx/batch.go`) and update `### Affected specs`.
Lesson: zz-rules/exhaustive-lists-name-new-things
Erred: z-design
Upstream: none

### F2 [high] `check.sh` copies executable `z-nile/go` and logs into `$PWD/.cache` instead of outside the repository
Where: `check.sh:11-21`
Evidence:
- `check.sh:15-19` runs:
  `mkdir -p "$PWD/.cache" || return 1`
  `work=$(mktemp -d "$PWD/.cache/c0702-go.XXXXXX") || return 1`
  `cp -R "$PWD/go" "$work/go" || return 1`
  `cp "$A/c0702_test.go" "$work/go/internal/cmd/stagegate/c0702_test.go" || return 1`
  `log="$work/ac$n.log"`
- `check.sh` runs outside the macOS file-write jail (`pickman_signal_jail` confines only signals, not file writes). Placing a copied Go module and compiling/running `go test` from inside `$PWD/.cache` puts executable build inputs in the directory writable by any concurrent jailed spec run in the same checkout, repeating `zz-test/check-scripts-copy-trees-outside-the-repo` ("Ask: is the copy outside the repository even when its name is random, and does the removal run when the check stops on an error?").
Critique: Copying `f0618/check.sh`'s `$PWD/.cache` pattern keeps the copy inside the repository's `.cache`, and the author may worry that `$TMPDIR` fails inside a jailed spec run.
Consequences: Inside `tests/run`'s macOS jail, `TMPDIR` already points to the run's own writable `pickman-run.*` directory outside the checkout (`z-nile/tests/tooling/repo-fence.spec.luau:246-249`), and outside the jail `${TMPDIR:-/tmp}` is writable and closed to jailed specs. Moving `work` to `${TMPDIR:-/tmp}/c0702-go.XXXXXX` works in both environments, keeps `ac$n.log` and the copied `go` tree outside the repository, and preserves the `EXIT` trap cleanup.
Recommendation: Replace `check.sh:15-16` with `work=$(mktemp -d "${TMPDIR:-/tmp}/c0702-go.XXXXXX") || return 1` (removing `mkdir -p "$PWD/.cache"`), keeping the `EXIT` trap so both the copied `go` tree and `ac$n.log` live outside the repository and are removed on every exit.
Lesson: zz-test/check-scripts-copy-trees-outside-the-repo
Erred: zz-test
Upstream: z-design

### F3 [high] `TestC0702AC3_RealRepoUnder5s` ignores warmup refusals and passes on unrecognised fail-closed refusal strings
Where: `acceptance/c0702_test.go:435-451`, `c0702.md` (`### Architecture and interfaces` item 3)
Evidence:
- Line 436 discards `why` from the warmup call: `if _, err := Audit(ctx, top, env, home, mainSHA, mergedSHA, roots, nil, ""); err != nil`. Because `stagegate.Audit` returns git/timeout/prepare failures as `(why, nil)`, a warmup 30s timeout or failure returns `err == nil` and is ignored.
- Lines 446-448 only reject three substrings: `strings.Contains(why, "could not be prepared") || strings.Contains(why, "could not be exported") || strings.Contains(why, "could not be read")`.
- `c0702.md` specifies the refusal string only for `ls-tree` failure (`"the main tree could not be prepared for the audit"`), leaving the refusal messages for `diff-tree`, `parseLSTreeZ`, `parseRawZ`, `BatchReadOIDsEnv`, and lazy `gitTree.ReadFile` failures unspecified. Any broken implementation returning e.g. `why = "diff-tree failed"` or `why = "git cat-file --batch: ..."` or a bogus `why = "its merge would add an audit error: error registry ..."` with `err == nil` finishes in milliseconds and passes AC3.
- In addition, `c0702.md` says `gitTree.ReadFile` records a lazy fetch error on `gitTree.err` "so `Audit` fails closed after `RunAuditTree`/`MembershipTree` returns" without specifying that `mainTree.err` / `mergedTree.err` must be checked *before* comparing `before` vs `after` error lists (otherwise a fetch failure causes a bogus `no-document` error to be returned as an audit error diff, or causes `issueDoc`'s raft lookup to be silently skipped).
Critique: A substring denylist in AC3 lets any differently worded internal failure pass as fast, and checking `gitTree.err` only at the end of `Audit` masks read errors as audit errors.
Consequences: Specifying exact refusal prefixes in `c0702.md` and switching AC3 from a denylist to an allowlist (on both warmup and timed calls) ensures no prepare/diff/read/parse/registry failure can pass AC3, while still not failing spuriously if a branch's `HEAD~1..HEAD` legitimately introduced a non-registry audit error. Adding a `mergedSHA..mergedSHA` check on the real repo also guarantees `why == ""` with zero errors across all real project roots.
Recommendation:
1. In `c0702.md` Design item 3, specify exact fail-closed refusal strings for `diff-tree`, `parseLSTreeZ`/`parseRawZ`, `BatchReadOIDsEnv`, and lazy `gitTree.ReadFile` failures (e.g. `"the main tree could not be prepared for the audit"`, `"the merged tree could not be prepared for the audit"`, `"the audit blobs could not be read: ..."`), and specify that `mainTree.err` / `mergedTree.err` are checked immediately after `RunAuditTree(mainTree)`, `RunAuditTree(mergedTree)`, `issueDoc` reading, and `MembershipTree(mergedTree, rafts)`.
2. In `acceptance/c0702_test.go` (`TestC0702AC3_RealRepoUnder5s`), assert on **both** the warmup call and the timed call that `why == ""` or (`strings.HasPrefix(why, "its merge would add an audit error: ")` and `!strings.Contains(why, "error registry")` and `!strings.Contains(why, "next-missing")`), and add an assertion that `Audit(ctx, top, env, home, mergedSHA, mergedSHA, roots, nil, "")` returns `why == ""` and `err == nil`.
Erred: zz-test
Upstream: z-design

### F4 [high] `TestC0702AC2` never passes a non-empty `rafts` slice and omits `legacy-name`, `no-document`, `D` dir removal, `T` typechange, and empty-`main` fail-closed cases
Where: `acceptance/c0702_test.go:106,176-417`
Evidence:
- `stagegate.Gate.Raft()` (`z-nile/go/internal/cmd/stagegate/stagegate.go:442,479`) calls `Audit(..., roots, rafts, "")` with a non-empty `rafts` slice and `issueDoc == ""`. Every single one of the 17 cases in `TestC0702AC2_ParityWithExportedAuditAndFailClosed` leaves `tc.rafts` nil (only `issueDoc` is tested on cases 16–17). An implementation of `Audit` that ignores the `rafts` parameter passes AC1–AC4.
- Lines 370-375 skip the reference parity comparison whenever `tc.issueDoc != "" || len(tc.rafts) > 0`, so `MembershipTree` parity against exported `audit.Membership` is never compared directly.
- Several behavioural rules stated in `c0702.md` have no test case in `acceptance/c0702_test.go`:
  - `legacy-name` (`c0011/c0011-old.md`) and `no-document` (`c0011/notes.md` with no `c0011.md`), which are the only paths exercising `t.ReadDir(f.Path)` inside `RunAuditTree`;
  - `D` deleting the sole file in `done/c0020/acceptance/a.spec.luau` (verifying `acceptance` is removed from `dirs` rather than leaving a stale directory entry);
  - `T` (typechange) replacing a regular file with a symlink (`120000`) (verifying `parseRawZ` accepts `T` and `gitTree.IsFile`/`ReadFile` treat `120000` as non-regular, triggering `no-document` rather than crashing `BatchReadOIDsEnv` or parsing a symlink target);
  - `main` as a valid commit containing none of `paths` (e.g. only `README.md`), verifying the fail-closed rule `len(mainFiles) == 0` -> `"the main tree could not be prepared for the audit"`.
- `c0702ExportAudit` (`c0702_test.go:106`) hardcodes `"tracker/next"` and omits `"z-nile/next"`, which is also in `trackerstate.LegacyCounters()`.
Critique: Leaving `rafts` unexercised lets a broken `Gate.Raft()` path pass AC2, and omitting `ReadDir`, `D` directory removal, `T` typechange, and empty-`main` inputs leaves core `gitTree` and fail-closed rules untested in the sequestered acceptance suite.
Consequences: Adding these cases verifies both `Gate.Prep()` and `Gate.Raft()` call signatures against `audit.RunAudit` and `audit.Membership`, proves `gitTree` directory bookkeeping under deletion and non-regular modes, and ensures every fail-closed path in `Audit` has a dedicated input.
Recommendation:
1. Add cases to `TestC0702AC2_ParityWithExportedAuditAndFailClosed`:
   - `rafts: []string{"R0010"}` with `issueDoc: ""` (both mismatch and match), and compare `Audit`'s result against exported `audit.Membership` on the exported `merged` tree;
   - `legacy-name` (`c0011/c0011-old.md`) and `no-document` (`c0011/notes.md`);
   - `D` removing the sole file in `done/c0020/acceptance/a.spec.luau` (seeded on `main`, deleted on `merged`, passing cleanly);
   - `T` replacing an existing regular doc `.trackers/z-nile/issues/c0010/c0010.md` with a symlink (`120000`), verifying `no-document` refusal;
   - a valid `main` commit containing only `README.md` (none of `paths`), verifying fail-closed refusal (`"the main tree could not be prepared for the audit"`).
2. Use `trackerstate.LegacyCounters()` (or include `"z-nile/next"`) in `c0702ExportAudit` (`c0702_test.go:106`).
Erred: zz-test
Upstream: z-design

### F5 [medium] Missing `repo-fence.spec.luau` guard-scan dry-run record in `## Unknowns & experiments`
Where: `c0702.md` (`## Unknowns & experiments`)
Evidence:
- `c0702` adds `check.sh` (which `tests/tooling/repo-fence.spec.luau` scans under `.trackers/**/check.sh` as soon as prep lands) and `acceptance/c0702_test.go`.
- `## Unknowns & experiments` lists E1–E4 with no recorded run of `z-nile/tests/tooling/repo-fence.spec.luau` on the prep tree with `check.sh` and `acceptance/` in place, and no note stating what `repo-fence` scanned (`check.sh` only, since `.go` files are not scanned by `repo-fence`) alongside the repository-safety protections `acceptance/c0702_test.go` enforces itself.
- Lesson `zz-test/dry-run-promoted-specs-under-the-guard-scan` (including its `f0533` note for Go acceptance files) explicitly requires recording this dry run after the last edit to `check.sh` or `acceptance/` and directs reviewers to raise its absence.
Critique: Because `--affected` skips `repo-fence.spec.luau` on a prep landing that adds only tracker files, a banned token in `check.sh` introduced in prep or a review fix turns the post-landing `--full` gate red unless `repo-fence` is dry-run and recorded.
Consequences: Running `ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/repo-fence.spec.luau` in a throwaway clone carrying `c0702`'s `check.sh` and promoted `acceptance/c0702_test.go` after the final prep edit proves `check.sh` passes `fencerules`, and documenting `c0702_test.go`'s own safety invariants (`t.TempDir()`, `@example.invalid`, `PATH` prepending, read-only reads on `C0702_TOP`, `pickman_signal_jail`) closes the `.go` gap.
Recommendation: After applying the `check.sh` and `acceptance/c0702_test.go` updates from this review, dry-run `ZN_LUAU_SPECS=run lune run tests/run -- tests/tooling/repo-fence.spec.luau` in a throwaway clone (via `./zn run --time 60 -- ...`) with `c0702`'s `check.sh` and promoted `acceptance/` folder in place, confirm green, and add an `- E5 (run):` entry in `## Unknowns & experiments` recording the bounded command, what was scanned, and the Go test safety protections.
Lesson: zz-test/dry-run-promoted-specs-under-the-guard-scan
Erred: z-design
Upstream: none

### F6 [medium] Underspecified `gitTree` path normalization, concurrency contract, and strict `-z` parser invariants
Where: `c0702.md` (`### Architecture and interfaces` items 1–3, `### Behavioural rules`)
Evidence:
- `query.ScanItems` (`z-nile/go/internal/cmd/query/list.go:118`) builds directory paths with trailing slashes (`rel := root + "/" + kind.dir + "/" + st`, e.g. `".trackers/z-nile/issues/"`). `c0702.md` states trailing-slash normalization only for `gitTree.IsDir(rel)`, not `gitTree.ReadDir(rel)` or `gitTree.FilesUnder(dir)`. If `scanItemsTree` passes `rel` with a trailing slash to `ReadDir`, an unnormalized `dirs[rel]` lookup silently returns zero items.
- `query.ScanItems` (`list.go:162-183`) spawns up to 8 concurrent goroutines calling `os.ReadDir`. `c0702.md` says `scanItemsTree` mirrors `ScanItems` while `gitTree` lazily builds `dirs` and mutates `blobs`/`err` without any synchronization or sequentiality requirement; copying the goroutine pool onto an unsynchronized `gitTree` causes a `concurrent map writes` panic.
- `BatchReadOIDsEnv` says it deduplicates and returns a map keyed by lowercase OID, without specifying lowercasing *before* deduplication (although `isHexOID` accepts uppercase `A-F`); `parseLSTreeZ` and `parseRawZ` do not state that non-empty output lacking a trailing `\x00` (truncated output), empty paths, or non-hex OIDs (on `A`/`M`/`T`) must fail closed; and `gitTree` does not explicitly state that `dirs[parent]` entries are deduplicated across sibling files.
Critique: Each gap is an executability trap for a clean executor working only from `c0702.md`; fixing only one (e.g. normalizing `ReadDir`) leaves the goroutine race or silent truncation bug behind.
Consequences: Normalizing `strings.TrimSuffix(rel, "/")` across all `gitTree` methods, building deduplicated sorted `dirs` eagerly in `newGitTree`, stating that `scanItemsTree` runs sequentially (no goroutines needed for ~56 directory reads, satisfying `zz-arch` Rule 2 cleanly), lowercasing OIDs before deduplicating, and rejecting truncated/empty-path/non-hex records makes the design unambiguous and race-free.
Recommendation: Update `c0702.md` `### Architecture and interfaces` and `### Behavioural rules` to state:
1. `gitTree` normalizes trailing `/` in `ReadDir`, `IsDir`, `IsFile`, `ReadFile`, and `FilesUnder`, builds deduplicated sorted `dirs` eagerly in `newGitTree`, and `scanItemsTree` runs sequentially without goroutines.
2. `BatchReadOIDsEnv` normalizes valid hex OIDs to lowercase before deduplicating (terminating stdin with `\n`), with a unit-test case in `batch_oids_test.go` for mixed-case duplicate OIDs.
3. `parseLSTreeZ` and `parseRawZ` fail closed on non-empty input missing a trailing `\x00`, empty paths, or non-hex OIDs (for `A`/`M`/`T`), with unit-test cases in `stagegate_test.go`.
Erred: z-design
Upstream: none

Verdict: changes
