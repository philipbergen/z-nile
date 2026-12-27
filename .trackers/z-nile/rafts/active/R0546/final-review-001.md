# Review 001: R0546 (final mode)
Inputs: 83c2cde00417b3b887f46c9b258b2b313eb7db9c (HEAD a119ccbc82), git diff origin/main...HEAD, .trackers/z-nile/rafts/active/R0546/R0546.md, .trackers/z-nile/issues/active/c0809/c0809.md, .trackers/z-nile/issues/active/c0809/check.sh, z-nile/tests/run.luau, z-nile/tests/tooling/runner-dir-args.spec.luau, z-nile/tests/tooling/runner-dir-args.watch.txt

### F1 [high] Passing an explicit directory with no spec files falls back to running the entire test suite
Where: z-nile/tests/run.luau:243-270
Evidence: When `lune run tests/run -- tests/lib` (or any existing directory containing no `*.spec.luau` files, such as an empty directory) is run, `fs.isDir(arg)` is `true` and `collect(dir, files)` appends 0 entries. After the argument loop, `#files == 0` is still true, so line 264 sets `fastFull = true` and lines 265-270 execute `collect("tests", all)`, running the entire fast-tier suite instead of scoping to the requested directory (and enabling `fastFull` duration-pruning).
Critique: Silently running the whole test suite when the caller explicitly passed a directory argument violates the explicit-path contract and can mask empty directories or wrong directory paths. The tempting fix is to check `#files == 0` inside the directory branch and error immediately, which would break multi-argument calls where one directory is empty and another has specs.
Consequences: Tracking `hadExplicitPaths` (set to `true` for every non-flag path argument in `parseArgs()`, whether file or directory) keeps `fastFull = false` and skips the `collect("tests", all)` fallback whenever any path argument was supplied. An explicit empty directory then runs 0 spec files cleanly without touching unrelated specs or duration records, while multi-argument calls containing an empty directory plus a non-empty directory still run the non-empty directory's specs, and missing non-directory paths still fail to load as before.
Recommendation: Add `local hadExplicitPaths = false` in `parseArgs()` in `z-nile/tests/run.luau`, set `hadExplicitPaths = true` inside the `elseif arg ~= "--" then` branch, and gate both `fastFull` (`local fastFull = not hadExplicitPaths and not slowOnly`) and the full-suite fallback (`if not hadExplicitPaths then`) on `not hadExplicitPaths`. Add a spec case in `z-nile/tests/tooling/runner-dir-args.spec.luau` passing an existing directory with no `.spec.luau` files (e.g., `tests/unit/Empty`) and asserting that none of `RAN:alpha`, `RAN:beta`, or `RAN:gamma` appear in stdout.
Erred: zz-execute
Upstream: z-design

## Judged criteria (final mode)
None in c0809.

## Code checks summary
- Correctness: `./zn check c0809` and `z-nile/check.sh --affected` pass (4 passed, 0 failed in `runner-dir-args.spec.luau`); F1 found by reading `parseArgs()` edge cases.
- Sequestration: clean (`git diff --find-renames=100% --name-status origin/main...HEAD` shows no `check.sh` or `acceptance/` changes).
- Weak tests: covered by F1 (missing empty/no-spec directory case).
- Design adherence: matches `c0809.md` short note; ticket remains `easy` (10-line localized change in `parseArgs()`, does not touch fence/jail guards).
- Architecture rules: pure runner arg parsing in `z-nile/tests/run.luau`; clean.
- Performance: no per-frame or O(n^2) issues.
- Repository safety: `runner-dir-args.spec.luau` uses the established standalone fixture repo outside `TOP` with `@example.invalid` commits, matching `runner-children-env.spec.luau` and `speccache-regressions.spec.luau`.
- Bounded commands: no unbounded commands introduced.
- Overrides: `Overrides: none`, no promoted acceptance specs modified.
- Mutants: exempt (`risk: easy`).
- Avoid list & Taste: no violations.

Verdict: changes
