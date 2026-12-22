# Design refute 002

- F1: fixed: In `acceptance/fixture_test.go`, `newFixture` now resolves `base` with `filepath.EvalSymlinks` right after `t.TempDir()` (so `f.base`, `f.root`, `f.home`, `f.origin`, and `GIT_CEILING_DIRECTORIES` all use physical paths), and `assertInsideBase` canonicalizes both `dir` and `f.base` through `canonicalPath` (`filepath.EvalSymlinks` with fallback to `filepath.Abs` when the path does not yet exist); consequences: none. Verified `gofmt -l` is empty and ran `ac5` and `ac9` against a symlinked `TMPDIR` without tripping `assertInsideBase`.
