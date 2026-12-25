# Review 001: R0436 (final mode)
Inputs: ff65790464c87485e1369e9911515b54f8b068d9 (layer tip), da9257a09e (trace skeleton), git diff origin/main...HEAD, .trackers/z-nile/rafts/active/R0436/R0436.md, .trackers/z-nile/issues/active/f0744/{f0744.md,check.sh,acceptance/decisions_test.go,decisions.md,approval.md,explainer.html}, z-nile/check.sh --affected (pass), ZN_PROOF_CACHE=off ./zn check f0744 (4/4 pass)

### F1 [medium] `runAdd` and `runNone` swallow non-ENOENT `os.ReadFile` errors and can overwrite an unreadable `decisions.md`
Where: z-nile/go/internal/cmd/decision/decision.go:171-174, 211-214
Evidence: Both `runAdd` and `runNone` read the existing file with:
```go
existing := ""
if raw, rerr := os.ReadFile(absPath); rerr == nil {
    existing = string(raw)
}
```
If `decisions.md` already holds recorded `D1..Dn` entries and `os.ReadFile(absPath)` fails with a non-ENOENT error (for example `EACCES` on a `chmod 000` file, or `EISDIR` if a directory sits at that path), both functions silently ignore `rerr`, treat `existing` as `""`, and proceed to `fsx.ReplaceFile(absPath, ...)`. Because `fsx.ReplaceFile` creates a sibling temporary file and calls `os.Rename` over `absPath` (which succeeds whenever the parent directory is writable), `decision add` or `decision none` silently wipes out existing append-only entries on an unreadable file instead of failing closed. By contrast, `readAndParse` in the same file (`decision.go:231-237`) checks `os.IsNotExist(rerr)` and returns `stateutil.EngineErr(rerr)` for every other error.
Critique: This violates `zz-arch` Rule 2 ("errors returned and never swallowed") and Rule 7 ("Guards fail closed") on an append-only audit artifact. The author will be tempted to patch only `runAdd` or check `rerr != nil` without distinguishing `os.IsNotExist`.
Consequences: Distinguishing `os.IsNotExist(rerr)` from real read errors in one helper (`readExisting` or similar) keeps the missing-file creation path identical while ensuring any permission, I/O, or directory error stops before `decisions.Append`/`MarkNone` and before `fsx.ReplaceFile` touches disk. For unit testing, a `chmod 000` test would be bypassed if tests ever run as root, whereas placing a directory at `decisions.md` (or guarding a `chmod 000` subtest with `os.Geteuid() != 0`) fails `os.ReadFile` reliably across environments.
Recommendation: Extract a small `readOptional(absPath string) (string, error)` helper used by both `runAdd` and `runNone` that returns `"", nil` only when `os.IsNotExist(err)` and returns `stateutil.EngineErr(err)` for any other `os.ReadFile` error. Add unit tests in `z-nile/go/internal/cmd/decision/decision_test.go` verifying that both `add` and `none` fail closed without modifying disk when `decisions.md` cannot be read (e.g. directory at `decisions.md`, plus an unreadable file subtest when `os.Geteuid() != 0`).
Erred: zz-arch
Upstream: none

### F2 [medium] `decision_test.go` leaves R5's missing/malformed `guesses.md` `--ref` refusals, `--staged` refusal, and plain Markdown `show` untested
Where: z-nile/go/internal/cmd/decision/decision_test.go:47-118
Evidence: `f0744.md` Behavioural Rule R5 requires `./zn decision add|none` to fail closed when `--ref G<n>` is passed and `<issue-dir>/guesses.md` is missing or unparseable, and to refuse `--staged` when no stage is open; AC1 and `decision.go:274` also expose plain Markdown output for `decision show <id>` without `--json`. Neither `decision_test.go` nor `acceptance/decisions_test.go` exercises any of those four paths: both fixtures always seed a valid `guesses.md`, never pass `--staged`, and only invoke `show --json`.
Critique: If `verifyGuessRefs` silently ignored a missing or corrupt `guesses.md`, or if `--staged` stopped refusing when no stage is open, or if plain `show` printed empty output, the entire test suite would stay green. The author will be tempted to add only a happy-path `show` assertion without the negative `--ref` and `--staged` cases.
Consequences: Adding focused unit cases in `decision_test.go` covers all four untested branches in milliseconds with zero network or external repo risk, and directly exercises `verifyGuessRefs` (`decision.go:118-126`), `resolveIssue` (`decision.go:82-84`), and `runShow` (`decision.go:274`).
Recommendation: Add parallel unit tests in `z-nile/go/internal/cmd/decision/decision_test.go` covering: (1) `decision add ... --ref G1` refusing when `guesses.md` is absent and when `guesses.md` is malformed; (2) `decision add ... --staged` and `decision none ... --staged` refusing when no stage is open; and (3) `decision show <id>` without `--json` emitting canonical Markdown for both sentinel and entry documents.
Erred: zz-test
Upstream: none

## Code mode checks
- **Correctness**: Verified `z-nile/check.sh --affected` (pass) and `ZN_PROOF_CACHE=off ./zn check f0744` (4/4 pass). Pure parser/renderer/append-only checks in `internal/decisions` are sound; `decision.go` has F1 (swallowed non-ENOENT read error).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths lists only `A .trackers/z-nile/issues/active/f0744/acceptance/watch.txt` (generated by `./zn finish`). Neither `check.sh` nor `acceptance/decisions_test.go` was modified.
- **Weak tests**: `decisions_test.go`, `land_test.go`, `guardutil_test.go`, and `trace_test.go` are deterministic and test negative cases; `decision_test.go` has F2.
- **Design adherence**: Matches `f0744.md` Design; the one deviation (`gostatus_test.go` and `commands_test.go` updated to 97 commands after merging `origin/main`) is recorded in `Verification log`.
- **Architecture rules**: Pure Go stdlib-only core (`internal/decisions`) with I/O at the edge (`internal/cmd/decision`), one reader per format, exported identifiers documented in one line, `gofmt`/`go vet` clean. F1 covers the swallowed error in `decision.go`.
- **Performance**: O(lines) single-pass parser, zero network calls, 1-2 file reads per CLI invocation.
- **Repository safety**: No guard files weakened, no signal/kill calls introduced, all tests use `t.TempDir()` and `@example.invalid` commits.
- **Lessons**: Searched `./zn lessons decisions capture scope trace`; no lesson defect repeated (`lessons_harvest = "suspended"`).
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added.
- **Bounded commands**: No unbounded commands or background jobs introduced.
- **Regressions and Overrides**: `Overrides: none`; no promoted acceptance specs modified.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`; skipping `mutants.md` is valid.
- **Comprehension goldfish**: Checked against `./zn capture f0744`; all captured outcomes and Non-goals are preserved.
- **Evidence verification**: `Verification log` claims match observed outputs.
- **Code simplification**: Clean, minimal implementation without unnecessary abstraction or dead code.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`); no listed approach used.
- **Taste**: Checked `taste.md` (Go tooling, offline/fast, pre-code approval respected); no violations.
- **Unreviewed normal design (`f0744`)**: Checked against Design mode checks (Producer/Consumer/Lifecycle Matrix, Behavioural Rules R1-R9, stub-fixture check E2, `explainer.html` passes `./zn explain f0744`, `approval: pre-code` approved). No `Level:` raise needed.

## Judged criteria (final mode)
none

Verdict: changes
