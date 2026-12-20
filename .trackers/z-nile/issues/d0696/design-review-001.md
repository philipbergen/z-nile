# Review 001: d0696 (design mode)
Inputs: repo HEAD `a804ca625ac36afe52007586c3d963f08f8f383f`, stage base `bdf4669c5cac08e411a586e3bdd2e8be2829890d`, capture `0f8ccf7008f2e69d6980c9d3958d0793d1f87684`, staged files under `.cache/plumbing/d0696/.trackers/z-nile/issues/d0696/` (`d0696.md`, `check.sh`, `idea-review-001.md`, `idea-refute-001.md`, `acceptance/ac1_audit_tree_test.go`, `acceptance/ac2_stagegate_audit_test.go`, `acceptance/ac3_land_prep_test.go`, `acceptance/ac4_hygiene_test.go`)

### F1 [high] AC3 (`ac3_land_prep_test.go`) is unpassable as written because it omits `PICKMAN_LAND_GATE` and `z-nile/check.sh`, and sets a non-existent `ZN_NO_WATCH` variable
Where: `.cache/plumbing/d0696/.trackers/z-nile/issues/d0696/acceptance/ac3_land_prep_test.go:64-78, 86-175, 241-298`
Evidence:
- `stagedLanding.land()` (`z-nile/go/internal/cmd/land/staged.go:84-94`) calls `s.judge(mainSHA, merged)` (`stagegate.Gate.Prep`) and then immediately calls `s.gate()` (`z-nile/go/internal/cmd/land/land.go:352-363`), which executes `bash -c "z-nile/check.sh --static"` unless `PICKMAN_LAND_GATE` is set.
- `d0696SetupFixture` neither sets `PICKMAN_LAND_GATE` in `baseEnv` nor writes `z-nile/check.sh` in `mainDir`. Running `go test -count=1 -v -run ^TestD0696AC3_ .../ac3_land_prep_test.go` on `main` today fails earlier at `stagegate.Audit` (`land --prep failed (exit 1): the main tree could not be exported for the audit`), masking the missing gate setup. Once `d0696` fixes `stagegate.Audit`, `zn land --prep c0010` will reach `s.gate()` and always fail with `bash: z-nile/check.sh: No such file or directory` / `land: the gate failed: nothing was pushed`.
- `baseEnv` sets `ZN_NO_WATCH=1` (`ac3_land_prep_test.go:76`), which is read nowhere in `z-nile/go/` (`git grep -n ZN_NO_WATCH z-nile/go/` returns no matches). `watchcmd.Kick` (`z-nile/go/internal/cmd/watchcmd/kick.go:78`) checks `PICKMAN_WATCH_NET=off` (as `z-nile/go/internal/cmd/land/land_test.go:251` sets). Without `PICKMAN_WATCH_NET=off`, `s.done(landed)` (`staged.go:268`) runs `watchcmd.Kick` inside the fixture under `spyEnv`.
- The audit-refusal subcase at `ac3_land_prep_test.go:291` also discards its `git.log` (`badSpyEnv, _ := d0696WithSpy(t, badEnv)`), so it does not check whether the refusal path ran `git init`/`add`/`archive`.
Critique: Because `acceptance/ac3_land_prep_test.go` is sequestered, an executor cannot edit it and will hit an unavoidable stop condition even with a completely correct implementation. Adding only `PICKMAN_LAND_GATE=true` without switching `ZN_NO_WATCH=1` to `PICKMAN_WATCH_NET=off` still leaves `watchcmd.Kick` running in the fixture.
Consequences: Setting `PICKMAN_LAND_GATE=true` and `PICKMAN_WATCH_NET=off` in `baseEnv` isolates `zn land --prep` in the fixture to `PackStageCommit`, `MergeOntoMain`, `stagegate.Gate.Prep` (including `stagegate.Audit`), `push`, and `DropStage` without depending on an outer gate script or spawning `watch-net`. Checking `badSpyEnv`'s git log on the refusal subcase ensures neither passing nor failing `land --prep` calls forbidden export commands.
Recommendation: In `ac3_land_prep_test.go`, replace `"ZN_NO_WATCH=1"` with `"PICKMAN_WATCH_NET=off"` and add `"PICKMAN_LAND_GATE=true"` to `baseEnv`; assert the spy git log on the refusal subcase (line 291) also contains no `archive`/`init`/`add` subcommand. Verify against a prototype in a standalone clone or scratch copy that `TestD0696AC3_LandPrepNoExportAndRefusesAuditError` passes end to end.
Erred: zz-test
Upstream: z-design

### F2 [high] New Go file `z-nile/go/internal/cmd/audit/source.go` will fail `TestLiveSpecsWatchEveryGoSource`, but `z-nile/tests/tooling/live-cli.watch.txt` is omitted from Touched modules, Implementation steps, and AC4
Where: `d0696.md` (`### Touched modules`, `### Usability`, `## Implementation steps`) and `check.sh:59-67` (`ac4`)
Evidence:
- `d0696.md` adds a new non-test Go source file `z-nile/go/internal/cmd/audit/source.go`.
- `z-nile/go/internal/modtest/twins_test.go:53-76` (`TestLiveSpecsWatchEveryGoSource`, always selected on every Go change by `cmd/goaffected`) and `z-nile/go/cmd/znlive/watch_test.go:49` walk all non-test `.go` files under `z-nile/go` and fail if any file is absent from `z-nile/tests/tooling/live-cli.watch.txt` (lines 45–47 currently list only `audit.go`, `provenance.go`, and `rework.go`).
- Neither `### Touched modules`, `### Usability`, nor `## Implementation steps` mentions `z-nile/tests/tooling/live-cli.watch.txt`.
- `check.sh:66` (`ac4`) runs `go test -count=1 ./internal/cmd/audit ./internal/cmd/stagegate ./internal/cmd/dispatch`, omitting `./internal/modtest` (which also enforces `TestEveryTestIsParallelOrSaysWhy` and `TestOutsideReadsAreWatched` on new unit tests in `audit_test.go` and `stagegate_test.go`).
Critique: Adding `source.go` without updating `live-cli.watch.txt` breaks `z-nile/check.sh --affected` on the first build run. Furthermore, `ac2_stagegate_audit_test.go:217` omits `t.Parallel()` inside its `t.Run` subtest; if an executor copies that structure into `stagegate_test.go` or `audit_test.go`, `internal/modtest` will fail too.
Consequences: Listing `z-nile/tests/tooling/live-cli.watch.txt` in `### Touched modules` and `## Implementation steps` keeps the watch map in sync (`live-cli.spec.luau` is already in `### Affected specs`). Adding `./internal/modtest` to `check.sh`'s `ac4` `go test` invocation (and noting the `t.Parallel()` subtest rule in Implementation step 5) catches missing watch entries and non-parallel unit tests during `./zn check d0696`.
Recommendation: Add `z-nile/tests/tooling/live-cli.watch.txt` to `### Touched modules`, `### Usability`, and `## Implementation steps` (adding `z-nile/go/internal/cmd/audit/source.go` in sorted order), note in Implementation step 5 that every new test and `t.Run` subtest in `audit_test.go` and `stagegate_test.go` must call `t.Parallel()`, and add `./internal/modtest` to the `go test` line in `check.sh`'s `ac4`.
Lesson: zz-rules/exhaustive-lists-name-new-things
Erred: zz-rules
Upstream: z-design

### F3 [high] Unresolved `projects.Load` error-wording note in `d0696.md` contradicts `treeSource`'s interface while sequestered AC1 asserts `reflect.DeepEqual` on missing `projects.toml`
Where: `d0696.md` (`### Architecture and Public Signatures` sections 1 & 2, lines 48-55 and 92-94) and `acceptance/ac1_audit_tree_test.go:270-281`
Evidence:
- `d0696.md:92-93` contains an unfinished note: *"wait: check `projects.Load` error message on missing file so `RunAudit` keeps the exact same error wording — reuse `projects.Load` only on error or format identically."*
- `projects.Load(dir)` (`z-nile/go/internal/projects/projects.go:629-641`) formats a missing `z-nile/projects.toml` as `fmt.Errorf("no %s in %s: the tracker refuses to guess the project roots", File, base)` where `base` is `dir` (or `"."` when `dir == ""`).
- `ac1_audit_tree_test.go:270-281` deletes `z-nile/projects.toml` and asserts `reflect.DeepEqual(trMissing.RunAudit(), RunAudit(ctx, dir, env))`, which requires `trMissing.RunAudit()` to embed the exact `dir` string (the `t.TempDir()` path) in `Problem.Message`.
- However, `treeSource` (`d0696.md:48-54`) defines only `readFile`, `readDir`, `isDir`, `isFile`, and `filesUnder` — it exposes neither `loadRegistry() (projects.Registry, error)` nor `dir`, so `runAuditWith(src)` cannot produce `projects.Load(dir)`'s error message from `src.readFile(projects.File)` alone.
Critique: Leaving a `"wait: check ..."` placeholder in the design and omitting the registry-loading method from `treeSource` forces the executor to reverse-engineer AC1's `reflect.DeepEqual` requirement and breaks executability.
Consequences: Adding `loadRegistry() (projects.Registry, error)` to `treeSource` keeps both `runAuditWith` and `membershipWith` clean and unified: `diskSource.loadRegistry()` delegates directly to `projects.Load(s.root)` (preserving exact OS and missing-file errors), and `gitTreeSource.loadRegistry()` reads `projects.File` via `s.readFile`, returning `fmt.Errorf("no %s in %s: the tracker refuses to guess the project roots", projects.File, base)` (with `base = s.dir`, defaulting to `"."` when empty) when absent, and `projects.Parse(string(raw))` when present. In `stagegate.Audit`, if both `main` and `merged` lack `projects.toml`, both `OpenTree` instances share `dir` so their `registry` baseline errors match, while `mergedTree.Membership(rafts)` returns the missing-registry error and fails closed.
Recommendation: Remove the `"wait: check ..."` note from `d0696.md`, add `loadRegistry() (projects.Registry, error)` to `treeSource` with the `diskSource` and `gitTreeSource` behavior specified above, and add `trMissing.Membership` error parity and a malformed `projects.toml` case to `ac1_audit_tree_test.go`.
Erred: z-design
Upstream: none

### F4 [high] AC4 checks `stagegate.go` and `dispatch/gate.go` with raw `strings.Contains` instead of AST, skips exported methods/values in doc-comment checks, and no AC behaviorally verifies zero-export in `dispatch.backstop`
Where: `acceptance/ac4_hygiene_test.go:54-90` and `check.sh:59-67`
Evidence:
- `ac4_hygiene_test.go:69-90` checks `strings.Contains(string(sgBytes), "func audited(")`, `!strings.Contains(gateSrc, "stagegate.Audit(")`, `strings.Contains(gateSrc, "func (d *dispatcher) audited(")`, and `strings.Contains(gateSrc, "func (d *dispatcher) untar(")` on raw file bytes, even though lines 39–66 already parse those files with `go/parser` and `go/ast`.
- No acceptance test in AC1–AC4 runs `dispatch.backstop` with a failing `tar` stub or `git` spy (`z-nile/go/internal/cmd/dispatch/gate_test.go:228` `TestBackstop` checks only refusal strings, not zero export). A wrong implementation that renames `d.audited`/`d.untar` (e.g. `exportAndAudit`) while keeping double export in `d.backstop` and adding a comment `// delegates to stagegate.Audit(` passes all four ACs.
- `ac4_hygiene_test.go:55` checks `if d.Recv == nil && ast.IsExported(d.Name.Name) && d.Doc == nil`, skipping exported methods (`(*Tree).RunAudit`, `(*Tree).Membership`, `(*Tree).ReadFile`), exported `ValueSpec`s, and whitespace-only doc comments. Promoted `z-nile/tests/acceptance/c0552/go-hygiene.spec.luau:109-128` enforces non-empty doc comments on all exported `FuncDecl` (including methods), `TypeSpec`, and `ValueSpec` in `internal/cmd/audit`, so an undocumented method would pass AC4 and fail `c0552`.
Critique: Raw substring matching can be fooled by comments or helper renames, and without a behavioral `dispatch.backstop` probe, the duplicate sibling bug `d0696` claims to eliminate is not behaviorally pinned.
Consequences: Checking `go/ast` declarations and `ast.CallExpr` inside `backstop` eliminates comment/string false positives, and adding a behavioral `dispatch.backstop` probe (run via `probes` in `internal/cmd/dispatch` with a failing `tar` stub, a `git` spy, and an empty-`d.home` check) proves the sibling actually stops exporting `.trackers/` without relying solely on source text.
Recommendation:
1. In `ac4_hygiene_test.go`, enforce non-empty doc comments (`strings.TrimSpace(doc.Text()) != ""`) on every exported `FuncDecl` (methods included), `TypeSpec`, and `ValueSpec`, and replace the raw `strings.Contains` checks with `go/ast` inspection (no `FuncDecl` named `audited` or `untar` in `stagegate.go` or `dispatch/gate.go`, and a real `stagegate.Audit(...)` `ast.CallExpr` inside `(*dispatcher).backstop`).
2. Add a behavioral in-package probe for `dispatch.backstop` (copied into `$WORK/go/internal/cmd/dispatch/` by `check.sh` and run via `probes`) that puts a failing `tar` stub and a `git` spy on `d.env.Environ`'s `PATH` and verifies `d.backstop` succeeds on a clean change, refuses an audit error, runs zero `archive`/`init`/`add`/`tar` calls, and writes zero entries under `d.home`.
Lesson: zz-test/source-text-pins-read-the-code
Erred: zz-test
Upstream: z-design

### F5 [medium] AC1 omits tests for legacy counters, malformed `projects.toml`, dual-location `spec-not-promoted`, and empty/flag-prefixed revisions; AC2/AC3 git spies only inspect `fields[0]`
Where: `acceptance/ac1_audit_tree_test.go:1-4, 173-290`, `acceptance/ac2_stagegate_audit_test.go:124-131`, `acceptance/ac3_land_prep_test.go:249-256`
Evidence:
- `ac1_audit_tree_test.go:2-4` claims to test `"legacy counters"` and `"missing/malformed projects.toml"`, and `d0696.md` Rule 4 requires `OpenTree` to reject empty and flag-prefixed revisions (`rev != "" && !strings.HasPrefix(rev, "-")`), yet `ac1_audit_tree_test.go` never creates a legacy counter (`z-nile/next` or `tracker/next`), never tests a malformed `projects.toml`, never tests `done/<id>/acceptance` when `<home>/tests/acceptance/<id>` also exists (`audit.go:146`), and never calls `OpenTree` with `""` or `"--all"`. A mutant dropping `LegacyCounters` from `metaPaths`/step 6 or removing the `strings.HasPrefix(rev, "-")` guard passes AC1.
- `ac2_stagegate_audit_test.go:124-131` and `ac3_land_prep_test.go:249-256` check `switch fields[0] { case "archive", "init", "add": ... }`. Any git command with a leading option (e.g., `git -C <dir> init -q`, `git -C <dir> add -A`, `git -c k=v archive ...`) puts a flag in `fields[0]` and bypasses the check.
Critique: Unexercised branches in `OpenTree` and flag-bypassable git spies allow plausible wrong implementations to pass the sequestered acceptance tests.
Consequences: Parsing past leading `-*` options (including value-taking options `-C`, `-c`, `--git-dir`, `--work-tree`, `--namespace`, `--super-prefix`, `--config-env`, matching `z-nile/bin/git:85-91`) makes the spy check resilient to global git flags. Adding the missing cases to `ac1_audit_tree_test.go` pins every branch described in `d0696.md` and `ac1`'s own header comment.
Recommendation:
1. In `ac1_audit_tree_test.go`, add cases for a legacy counter (`z-nile/next` triggering `old-counter` alongside `.trackers/next`), malformed `projects.toml`, dual-location `spec-not-promoted` (both `done/c0012/acceptance/` and `z-nile/tests/acceptance/c0012/` present), and `OpenTree` failing closed on `""` and `"--all"`.
2. In `ac2_stagegate_audit_test.go` and `ac3_land_prep_test.go`, skip leading git global flags before checking the subcommand against `archive`, `init`, and `add`.
Lesson: zz-test/a-test-must-fail-with-the-feature-deleted
Erred: zz-test
Upstream: z-design

### F6 [medium] `OpenTree` omits `--full-tree` on `git ls-tree` and leaves `src.dirs` registration for `040000 tree` entries and trailing-slash normalization under-specified
Where: `d0696.md` (`### Architecture and Public Signatures` section 1, lines 66-86)
Evidence:
- `OpenTree` steps 1, 4, and 5 specify `cli.GitRun(ctx, dir, env, "ls-tree", "-r", "-z", rev, "--", ...)` and `cli.GitRun(ctx, dir, env, "ls-tree", "-z", rev, "--", accDirs...)` without `--full-tree`.
- Without `--full-tree`, calling `OpenTree` when `dir` is a subdirectory of a checkout resolves pathspecs relative to `dir`, returning empty output (exit 0) for `z-nile/projects.toml` and silently misreporting a missing registry. `stagegate.go:93` passes `--full-tree` for this reason, and `gitx.Native.lsTree` (`z-nile/go/internal/gitx/native.go:2026`) also declines without `--full-tree` whenever `r.cwd != r.top`.
- Step 5 says *"recording returned entries (including `040000 tree` direct child dirs) into `src.dirs` only (not `src.allFiles`)"*, without stating that a `040000 tree` entry (`demo/tests/acceptance/c0012`) must register both as a child `{name: "c0012", isDir: true}` in `src.dirs["demo/tests/acceptance"]` **and** as a directory key so `src.isDir("demo/tests/acceptance/c0012")` (called at `audit.go:146,174`) returns `true`. Similarly, `query.ScanItems` constructs `<root>/<kind>/<st>` where `st == ""` leaves a trailing `/`, so `gitTreeSource` lookups (`readDir`, `isDir`, `isFile`, `readFile`) must trim trailing slashes.
Critique: Omitting `--full-tree` silently breaks subdirectory callers and bypasses `gitx.Native`; omitting the `040000 tree` directory-key and trailing-slash rules invites parity bugs during implementation.
Consequences: Passing `--full-tree` on all three `ls-tree` calls works identically from repo root, subdirectories, and bare repositories while keeping `ls-tree -r -z` on `gitx.Native`. Documenting `040000 tree` registration and trailing-slash normalization removes implementation ambiguity.
Recommendation: Update `OpenTree` steps 1, 4, and 5 in `d0696.md` to pass `--full-tree` on every `ls-tree` call, explicitly state that `040000 tree` entries in step 5 register both as a child of their parent directory and as a directory key for `isDir`, and specify `strings.TrimSuffix(rel, "/")` normalization on `gitTreeSource` path lookups (plus a unit test in `audit_test.go` calling `OpenTree` from a subdirectory).
Erred: z-design
Upstream: none

### F7 [medium] No `promote-check` / `repo-fence.spec.luau` dry-run is recorded in `Unknowns & experiments`, and the `lessonsAdded` sibling is not captured as its own issue
Where: `d0696.md` (`## Unknowns & experiments`, `### Defect checklist` Siblings, `## Non-goals`) and `acceptance/ac1_audit_tree_test.go:25,94`, `acceptance/ac2_stagegate_audit_test.go:22,102`, `acceptance/ac3_land_prep_test.go:66`
Evidence:
- `d0696.md` `## Unknowns & experiments` records E1–E5, with no entry recording a green run of `./zn promote-check d0696` (which executes `tests/tooling/repo-fence.spec.luau` with `acceptance/` copied to its promoted path). Lesson `zz-test/dry-run-promoted-specs-under-the-guard-scan` requires prep to record that run after the last edit to sequestered specs and `check.sh` and requires the reviewer to raise its absence.
- Note that `ac1`, `ac2`, and `ac3` also include the literal string `"GIT_CONFIG_NOSYSTEM=1"`, which matches the banned token `"GIT_CONFIG_"` in `z-nile/tests/lib/fencerules.luau:23` (currently unscanned only because `repo-fence.spec.luau:83-85` scans `.luau`, `.sh`, and extensionless files, not `.go`, though worth keeping clean or noting if not needed alongside `HOME=t.TempDir()`).
- In `### Defect checklist` Siblings, `stagegate.lessonsAdded` (`z-nile/go/internal/cmd/stagegate/stagegate.go:303`, which still calls `export` twice on `roots` + `skills.Folders(reg)` whenever a prep/raft touches a lesson or `lessons_harvest` is on) is left as an uncaptured *"follow-up chore candidate"* (`git grep -l 'lessonsAdded\|lessons\.Load' .trackers/z-nile/issues/` returns empty). `z-nile/skills/z-design/checklists/defect.md` requires every sibling to be *"fixed in this issue or captured as its own."*
Critique: Skipping the recorded `promote-check` / `repo-fence` dry-run violates `zz-test/dry-run-promoted-specs-under-the-guard-scan`, and leaving a confirmed sibling uncaptured leaves the defect checklist open.
Consequences: Running `./zn promote-check d0696` after the final round's edits proves `check.sh` passes `LintStagedCheck` and `repo-fence` at the promoted path. Capturing a separate follow-up chore issue for `stagegate.lessonsAdded` satisfies `checklists/defect.md` without widening `d0696`'s scope.
Recommendation:
1. After revising `check.sh` and `acceptance/*`, run `./zn promote-check d0696` and record the exact command and passing result as `E6 (run)` in `## Unknowns & experiments`.
2. Capture a follow-up chore issue for replacing `stagegate.lessonsAdded`'s double `export` with a git-tree loader and cite its issue ID in `d0696.md` Non-goals and Siblings (keeping `d0696`'s own scope unchanged).
Lesson: zz-test/dry-run-promoted-specs-under-the-guard-scan
Erred: zz-test
Upstream: z-design

Verdict: changes
