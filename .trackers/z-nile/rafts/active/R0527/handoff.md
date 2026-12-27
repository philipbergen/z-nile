## 2026-12-26, c0792, step
### Decided and why
- Updated the five exact `./zn` assertions in `z-nile/tests/acceptance/c0189/hooks_test.go` (lines 562, 576, 580, 594) and `z-nile/tests/acceptance/f0725/artifact_test.go` (line 315) to accept either `./zn <cmd>` or bare `zn <cmd>` (word-bounded regex in `hooks_test.go`, `strings.Contains` for both forms in `artifact_test.go`), leaving `SETUP.md` and all other checks untouched.
- Did not bypass the dispatch environment's `z-nile/bin/git` wrapper.

### Done and left
- Done: edited both test files; `gofmt -l` produced no output; `f0725/artifact_test.go` passed (`ok command-line-arguments 42.218s`); the doc assertions in `c0189/hooks_test.go` passed.
- Left: `./zn check c0792` fails in `TestAC1_RepoHook` (`hooks_test.go:310`) and `TestAC3_ZnHooksCommand` (`hooks_test.go:392`) because `z-nile/bin/git` refuses `git push origin main` in test fixtures under this dispatch `PATH`. Needs a check run without `z-nile/bin/git` shadowing `/usr/bin/git` (or a separate fix to the wrapper/test fixture), then `./zn finish c0792`, final review, and `./zn done R0527`.

### Key files
- `z-nile/tests/acceptance/c0189/hooks_test.go`
- `z-nile/tests/acceptance/f0725/artifact_test.go`

### Tried and failed
- `./zn check c0792` failed AC1 (exit 1) due to `git (z-nile wrapper): git push to main refused: could not fetch a fresh copy of main` in `TestAC1_RepoHook` and `TestAC3_ZnHooksCommand`.
