# Review 003: f0450 (design mode)
Inputs: base 0db4691936d33f473839ec6c6638d06889a16597; stage `.cache/plumbing/f0450/.trackers/z-nile/issues/f0450/{design-review-002.md,design-refute-002.md,harvest.md,acceptance/fixture_test.go,acceptance/ac5_briefs_test.go,acceptance/ac9_moved_guess_test.go}`

Checked the round 2 fix against `design-review-002.md` F1 and `design-refute-002.md`:
- `acceptance/fixture_test.go` resolves `base` with `filepath.EvalSymlinks` immediately after `t.TempDir()` in `newFixture` (lines 163-166) so `f.base`, `f.home`, `f.root`, `f.origin`, and `GIT_CEILING_DIRECTORIES` all hold physical paths, and `assertInsideBase` canonicalizes both `dir` and `f.base` through `canonicalPath` (lines 248-271, falling back to `filepath.Abs` when the target path does not yet exist).
- Verified `gofmt -l` on `acceptance/` is empty and ran `ac5_briefs_test.go` and `ac9_moved_guess_test.go` against a symlinked `TMPDIR` under `.cache/.tmp`: `ac5` passed `./zn worktree R0010` and all four `f.mustGit(wt, ...)` calls through `assertInsideBase` without tripping `refusing to operate outside fixture base`, failing only at its expected unimplemented-feature assertion; `ac9` likewise reached its expected unimplemented-feature assertion cleanly.
- `harvest.md` records `design-review-002 F1 (erred z-design)` as a one-off.
- No new defects were introduced in the changed lines.

Verdict: approve
