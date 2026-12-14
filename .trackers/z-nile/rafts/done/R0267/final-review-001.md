# Review 001: R0267 (final mode)
Inputs: commit `ae111e69454e9a628d1838922f277c580f07fd5d` (finish commit `7663fd78714afe8f58d252e2383b2d5f9c519390`, `origin/main` `5f5f5d65ad5397e87a7c6dc43fd70df8f0d87849`, merge-base `83ef90b7ccae5ab961c8c5e3a42bb000bb1e59ae`); `.trackers/z-nile/rafts/active/R0267/{R0267.md,check.sh,trace.md}`; `.trackers/z-nile/issues/active/c0547/{c0547.md,check.sh,guesses.md,design-review-003.md,approval.md,mutants.md,results.txt,acceptance/*.spec.luau}`; `./zn capture c0547` (`e92cb6522d64d52d806201b48aa02785deb29fe6`); `git diff origin/main...HEAD` (51 files); `z-nile/go-migration.md`; `z-nile/skills/{zz-review,zz-arch,zz-test,zz-execute,zz-rules}/SKILL.md`; `z-nile/check.sh --affected`, `./zn check c0547`, `./zn promote-check R0267`, `./zn trace R0267 --check`, and bounded parity probes across the real checkout and `$TMPDIR` fixtures.

### F1 [high] `doctor.go` breaks `parity:hooks` on the real repository's `.claude/settings.json` because `normClaudeCmd` passes unescaped `$CLAUDE_PROJECT_DIR` to `regexp.ReplaceAllString`
Where: `z-nile/go/internal/cmd/doctor/doctor.go:100`, `z-nile/go/internal/cmd/doctor/doctor.go:244-250`, `.claude/settings.json:36,43,50`, `z-nile/go/internal/cmd/doctor/doctor_test.go:19-46`
Evidence:
In this repository, `.claude/settings.json:36,43,50` quotes the project directory variable inside each hook command:
`"command": "\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh"` (and `post-edit.sh`, `session-end.sh`).
In Luau, `z-nile/engine/doctor.luau:191` runs `string.gsub(s, '^"%$CLAUDE_PROJECT_DIR"', "$CLAUDE_PROJECT_DIR")`, normalizing `"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh"` to `"$CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh"`.
In Go, `z-nile/go/internal/cmd/doctor/doctor.go:249` runs:
`s = claudeEnvRe.ReplaceAllString(s, "$CLAUDE_PROJECT_DIR")`
Go's `regexp.Regexp.ReplaceAllString` expands `$name` in its replacement string via `regexp.Expand`: `$CLAUDE_PROJECT_DIR` is treated as a named capture-group reference that does not exist and expands to `""`, turning `"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/pre-bash.sh"` into `"/scripts/hooks/pre-bash.sh"`.
Running both implementations against this checkout via `./zn run --time 30 -- bash -c 'TMP=$(mktemp -d); trap "rm -rf $TMP" EXIT; go -C z-nile/go build -buildvcs=false -o "$TMP/go-zn" ./cmd/zn; ./zn doctor --parity; echo rc=$?; ZN_GO_BIN="$TMP/go-zn" ./zn doctor --parity; echo rc=$?'`:
- Legacy Luau `./zn doctor --parity` exits `0`:
  `OK   parity:hooks: .claude/settings.json, .agents/hooks.json, and hook scripts in parity`
  `doctor: ok (3 checks, 0 warnings)`
- Native Go `ZN_GO_BIN="$TMP/go-zn" ./zn doctor --parity` (and default `zn doctor`) exits `1`:
  `FAIL parity:hooks: .claude/settings.json: missing PreToolUse hook for Bash|Monitor -> $CLAUDE_PROJECT_DIR/scripts/hooks/pre-bash.sh; .claude/settings.json: missing PostToolUse hook for Edit|Write|MultiEdit -> $CLAUDE_PROJECT_DIR/scripts/hooks/post-edit.sh; .claude/settings.json: missing SessionEnd hook -> $CLAUDE_PROJECT_DIR/scripts/hooks/session-end.sh`
  `doctor: failed (1 failures, 0 warnings)`
Critique:
Violates `c0547:AC1` and `c0547:AC5` parity on the repository's own `.claude/settings.json`. Both `doctor_test.go` and the fixture builders seeded unquoted `"$CLAUDE_PROJECT_DIR/scripts/hooks/..."` strings where `claudeEnvRe` never matched, and `z-nile/check.sh`'s `== agents parity (./zn doctor --parity)` gate stage runs without `ZN_GO_BIN`, so it never exercised Go's `normClaudeCmd` on the real `.claude/settings.json`. A tempting fix is escaping only `$$CLAUDE_PROJECT_DIR` without testing the outer-quoted form `"\"$CLAUDE_PROJECT_DIR/scripts/hooks/...\""` (`doctor.luau:190` strips outer quotes before matching `^"$CLAUDE_PROJECT_DIR"`).
Consequences:
Every native Go invocation of `zn doctor` or `zn doctor --parity` on the real repository fails today with exit `1`, and when `c0524` flips `./zn` to the native Go binary, `z-nile/check.sh`'s `agents parity` stage would immediately turn every gate run red.
Recommendation:
In `z-nile/go/internal/cmd/doctor/doctor.go:249`, replace `claudeEnvRe.ReplaceAllString(s, "$CLAUDE_PROJECT_DIR")` with `claudeEnvRe.ReplaceAllLiteralString(s, "$CLAUDE_PROJECT_DIR")` (or `strings.TrimPrefix` + `strings.Replace` without regex template expansion). Add unit tests in `z-nile/go/internal/cmd/doctor/doctor_test.go` covering all three `.claude/settings.json` command shapes (`"\"$CLAUDE_PROJECT_DIR\"/scripts/hooks/..."`, `"\"$CLAUDE_PROJECT_DIR/scripts/hooks/...\""`, and `"$CLAUDE_PROJECT_DIR/scripts/hooks/..."`) as well as running `EvaluateParity` against a fixture carrying the exact quoted command syntax from the real `.claude/settings.json`. Do not edit sequestered specs.
Lesson: zz-test/grammar-cases-from-real-producers
Erred: zz-execute
Upstream: z-design

### F2 [high] Native Wave A3 local dispatch omits `appendRokitBin`, breaking `zn doctor` `rokit:tools` parity when `$HOME/.rokit/bin` is not pre-exported on `PATH` and contradicting `c0547.md` Design
Where: `z-nile/go/cmd/zn/main.go:222-241`, `z-nile/go/cmd/zn/wave_a3.go:41-98`, `z-nile/go/cmd/zn/main.go:301`, `z-nile/go/cmd/zn/main.go:568-592`, `zn:7-13`, `zn:213`, `.trackers/z-nile/issues/active/c0547/c0547.md:121,166`
Evidence:
`c0547.md:121` specifies that `doctor` reads `PATH` from `env.Environ` `"so wave_a3.go's appendRokitBin and unit-test environments apply deterministically"`, and `c0547.md:166` specifies that local `dispatchWaveA3` `"applies appendRokitBin to env.Environ (matching main.go:225)"` (`runLocalEngine` at `main.go:301`).
Legacy `./zn:213` sets `PATH="$HOME/.rokit/bin:$PATH"` before invoking Lune, and `runLocalEngine` (`main.go:301`) calls `appendRokitBin(..., d.env)`. However, `./zn:7-13` `exec`s `"$ZN_GO_BIN"` before line 213, and neither `main.go:222-241` nor `wave_a3.go:41-98` calls `appendRokitBin`. In addition, `appendRokitBin` (`main.go:580-591`) only mutates an existing `PATH=` entry and leaves `out` without `PATH=` if the input env slice lacked `PATH`.
Probing this checkout with `$HOME/.rokit/bin` omitted from `PATH` (`CLEAN_PATH="$TMP/bin:/usr/bin:/bin"` containing `lune`, `git`, `gh`, while `$HOME/.rokit/bin` holds `rokit`, `luau-lsp`, `rojo`, `selene`, `stylua`):
- Legacy Luau `PATH="$CLEAN_PATH" ./zn doctor` prints:
  `OK   rokit:tools: rokit and 5 pinned tools on PATH`
- Native Go `PATH="$CLEAN_PATH" ZN_GO_BIN="$TMP/go-zn" ./zn doctor` fails with:
  `FAIL rokit:tools: missing on PATH: rokit, luau-lsp, rojo, selene, stylua`
Critique:
Violates Design adherence (`c0547.md:121,166`) and `c0547:AC1` / `c0547:AC4` parity whenever `zn` runs in a non-login shell, fresh Rokit setup, editor hook, or daemon environment where `$HOME/.rokit/bin` exists on disk under `$HOME` (`SETUP.md`) but was not manually added to `PATH`. Careless placement of `appendRokitBin` inside `doctor.Run` using `os.Getenv("HOME")` instead of the passed `env` slice would pollute hermetic unit tests that pass custom `HOME` and `PATH` in `opts.Env`.
Consequences:
Standalone `zn doctor` reports false `FAIL rokit:tools` failures (exit `1`) in non-login shells and fresh setups where `./zn doctor` succeeds, and the local native dispatch path in `main.go` diverges from `runLocalEngine`'s tool-resolution environment as subsequent waves move commands onto native Go dispatch.
Recommendation:
In `z-nile/go/cmd/zn/main.go:229-241` (the local Wave A3 dispatch path, matching `runLocalEngine` at `main.go:301`, or inside `dispatchWaveA3` reading `HOME` solely from `env.Environ`), pass `d.env` through `appendRokitBin(d.env, d.env)`, and update `appendRokitBin` (`main.go:580-591`) so an env slice with no `PATH=` entry still receives `PATH=<rokitDir>` when `<HOME>/.rokit/bin` exists as a directory. Add unit tests in `z-nile/go/cmd/zn/wave_a3_test.go` covering `zn doctor` with `$HOME/.rokit/bin` absent from `PATH` (both when `PATH=/usr/bin:/bin` and when `PATH` is unset in `d.env`) while ensuring a hermetic `HOME` without `.rokit/bin` does not pick up the host user's `~/.rokit/bin`.
Lesson: zz-arch/a-moved-caller-keeps-its-cross-cutting-rule
Erred: zz-execute
Upstream: none

### F3 [medium] `model.go`'s duplicate `levelOf` diverges from `roundscmd.luau` and `query/rounds.go` on invalid-`risk:` diagnostics and raft `issues:` resolution
Where: `z-nile/go/internal/cmd/model/model.go:187-236`, `z-nile/go/internal/cmd/query/rounds.go:614-660`, `z-nile/engine/modelcmd.luau:387`, `z-nile/engine/roundscmd.luau:36-63`
Evidence:
In Luau, `modelcmd.luau:387` calls `roundscmd.levelOf(item, ".")` (`roundscmd.luau:36-63`) — the single shared risk-level function for both `rounds` and `model`. `z-nile/go/internal/cmd/query/rounds.go:614-660` (`itemRiskLevel`) already ported `roundscmd.luau:levelOf` in `c0546`. Instead of reusing `query`'s resolver, `model.go:187-236` wrote a second `levelOf` implementation that diverges in two ways:
1. **Invalid `risk:` stderr formats `<item.Doc>` instead of `<item.ID>`**: `roundscmd.luau:55` (and `query/rounds.go:651`) prints `<id>: risk is <val>: easy, normal or risky`, whereas `model.go:205,222` prints `<item.Doc>: risk is <val>: easy, normal or risky`. On a fixture `c0010.md` with `risk: bogus`:
   - Luau `./zn model design --for c0010 --cli claude` (rc=`2`): `model: c0010: risk is bogus: easy, normal or risky`
   - Go `ZN_GO_BIN="$TMP/go-zn" ./zn model design --for c0010 --cli claude` (rc=`2`): `model: .trackers/z-nile/issues/c0010/c0010.md: risk is bogus: easy, normal or risky`
2. **Raft member lookup ignores the raft's `issues:` frontmatter and drops the unreadable-member `"normal"` floor**: `roundscmd.luau:41-62` (and `query/rounds.go:619-659`) reads the raft document's `issues:` list, counts unreadable/missing members in `unreadable`, and calls `LevelForMembers(risks, unreadable)`, which enforces a `"normal"` floor whenever `unreadable > 0` so a missing or unreadable sibling never downgrades a raft to `"easy"`. `model.go:209` instead calls `tracker.Members(item.ID)` (scanning issue `raft:` back-links, ignoring missing or unlinked members listed in the raft's `issues:`). On a fixture where `R0010.md` has `issues: [c0010, c0020]`, `c0010.md` has `risk: easy, raft: R0010`, and `c0020` is missing on disk:
   - Luau `./zn model final-review --for R0010 --cli claude` prints `level=normal ... alias=heavy` (matching Go `./zn rounds R0010`, which reports `at most 2` rounds for `normal`).
   - Go `ZN_GO_BIN="$TMP/go-zn" ./zn model final-review --for R0010 --cli claude` prints `level=easy ... alias=light`.
Critique:
Violates `c0547:AC2` parity and `zz-arch` Rule 5 ("One reader per format ... Two copies drift").
Consequences:
Go `zn model --for <R-id>` and Go `zn rounds <R-id>` disagree on the same raft's effective risk level, silently routing a raft with an unlinked or unreadable member onto the `easy` (`light`) model tier instead of `normal` (`heavy`) or `risky` (`ultra`), and breaking stderr parity on invalid `risk:` values.
Recommendation:
Export `ItemRiskLevel` from `z-nile/go/internal/cmd/query/rounds.go` and call `query.ItemRiskLevel(dir, tracker, item)` directly from `z-nile/go/internal/cmd/model/model.go`, deleting `model.go`'s duplicate `levelOf`. Add unit tests in `z-nile/go/internal/cmd/model/model_test.go` pinning `model: c0010: risk is bogus: easy, normal or risky` on stderr and verifying `--for R0010` resolves `level=normal` when `R0010`'s `issues:` names `[c0010 (easy), c0020 (missing)]` and `level=risky` when `issues:` names `[c0010 (easy), c0020 (risky, unlinked)]`.
Lesson: zz-test/one-rule-one-function
Erred: zz-execute
Upstream: none

### F4 [medium] `audit.go` embeds the absolute checkout path in `provenance` diagnostics when `ZN_ABSOLUTE_PATHS` is unset, breaking stdout parity with `audit.luau`
Where: `z-nile/go/internal/cmd/audit/audit.go:591-598`, `z-nile/go/cmd/zn/main.go:229-240`, `z-nile/engine/audit.luau:581-588`, `z-nile/engine/cmd/audit.luau:10-25`
Evidence:
In Luau, `./zn:212` `cd`s to `$top` and `cmd/audit.luau:10` calls `audit.run(".")`, so `audit.luau:582` builds `recFile = "./" .. f.path .. "/provenance.md"` and `provenance.problems(recFile, f.id, ...)` prefixes every provenance error message with `./<f.path>/provenance.md: <reason>` (and `cmd/audit.luau:21` applies `callerPath` only to `p.path`, never to `p.message`).
In Go, `main.go:229-236` passes `opts.Dir = top` (an absolute path) without changing directory, and `audit.go:591-595` sets `recPath := root + "/" + recRel` and passes that absolute `recPath` into `ProvenanceProblems(recPath, f.ID, string(raw))`.
Probing a fixture repository containing a malformed `.trackers/z-nile/issues/c0010/provenance.md` (`# Provenance: c9999\n` with no blank line 2):
- Legacy Luau `./zn audit` (rc=`1`) prints:
  `error provenance .trackers/z-nile/issues/c0010: ./.trackers/z-nile/issues/c0010/provenance.md: line 2 is not empty`
- Native Go `ZN_GO_BIN="$TMP/go-zn" ./zn audit` (rc=`1`) prints:
  `error provenance .trackers/z-nile/issues/c0010: /private/var/folders/.../p1/.trackers/z-nile/issues/c0010/provenance.md: line 2 is not empty`
Critique:
Violates `c0547:AC1` byte-for-byte stdout parity (`audit_test.go:88-95` tested `ProvenanceProblems("provenance.md", ...)` in isolation, while `TestAuditCleanAndBroken` did not include an item with a malformed `provenance.md` when `opts.Dir` is an absolute checkout path).
Consequences:
`zn audit` leaks machine-specific absolute filesystem paths into `provenance` error lines on stdout, breaking byte-for-byte output parity with `./zn audit` and any caller or test matching `./.trackers/.../provenance.md:`.
Recommendation:
In `z-nile/go/internal/cmd/audit/audit.go:591-595`, read the file from `filepath.Join(root, filepath.FromSlash(recRel))` while passing `"./" + recRel` as the display path to `ProvenanceProblems("./"+recRel, f.ID, string(raw))` (matching `audit.luau:582` in both default and `ZN_ABSOLUTE_PATHS=1` modes). Add an end-to-end `Run` test case in `z-nile/go/internal/cmd/audit/audit_test.go` with `opts.Dir` set to `t.TempDir()` (an absolute path) and a malformed `provenance.md`, asserting the exact `error provenance ...: ./.trackers/.../provenance.md: ...` line.
Erred: zz-execute
Upstream: none

### F5 [medium] `doctor --models` resolves relative and empty `PATH` segments against the process working directory instead of `opts.Dir`
Where: `z-nile/go/internal/cmd/doctor/doctor.go:985`, `z-nile/go/internal/cmd/guardutil/modelpreflight.go:513-538`, `z-nile/go/internal/cmd/doctor/doctor.go:702-719`, `z-nile/go/cmd/zn/main.go:222-241`
Evidence:
Unlike `./zn:212` and `runLocalEngine` (`main.go:323`), which `chdir` to `$top`, Wave A3 native dispatch (`main.go:222-241`) leaves the process working directory unchanged and passes `opts.Dir = top`. In default `doctor` mode, `lookBinInPath` (`doctor.go:708-713`) joins non-absolute `PATH` entries (including empty `""` -> `"."`) against `baseDir` (`opts.Dir`). In `doctor --models`, however, `doctor.go:985` calls `guardutil.ResolveBin(c, pathEnv)` (`modelpreflight.go:513-538`), which calls `os.Stat(filepath.Join(dir, name))` and `filepath.Abs(...)` directly against `os.Getwd()` instead of `opts.Dir`.
Probing from subdirectory `z-nile/` of a fixture repository with an executable stub at `<repo>/relbin/claude` (`cd "$TMP/p1/z-nile" && PATH="relbin:$CLEAN_PATH" ../zn doctor --models`):
- Legacy Luau `../zn doctor --models` exits `0`:
  `WARN models:live:claude: claude has no live model catalog command (skipped)`
  `doctor: ok (5 checks, 5 warnings)`
- Native Go `ZN_GO_BIN="$TMP/go-zn" ../zn doctor --models` exits `1`:
  `FAIL models:live: no configured CLI installed on PATH`
  `doctor: failed (1 failures, 0 warnings)`
Critique:
Violates `c0547:AC1` parity when invoked from any project home or subdirectory (`cd z-nile`, `cd pickman`) and breaks hermetic `query.Options.Dir` isolation whenever `opts.Dir` differs from the caller's process CWD. Furthermore, if a subdirectory contains an executable matching a CLI name while `PATH` carries `""` or `.` or a relative segment, `ResolveBin` resolves the subdirectory binary instead of the repository-root-relative path (outside a check run `Checking` returns `false`, so `ProbeCLI` executes that binary).
Consequences:
Default `zn doctor` (`lookBinInPath` anchored at `opts.Dir`) and `zn doctor --models` (`ResolveBin` anchored at `os.Getwd()`) disagree on which CLIs are installed on `PATH`, and subdirectory invocations of `zn doctor --models` fail or probe the wrong binary when `PATH` contains relative segments.
Recommendation:
Anchor relative (and empty `""` -> `"."`) `PATH` segments in `guardutil.ResolveBin` (or a `ResolveBinInDir(baseDir, name, pathEnv)` helper called by `doctor.go:985` and `ResolveBin`) against `baseDir` (`opts.Dir`) before `os.Stat`, `filepath.EvalSymlinks`, and `filepath.Abs`, matching `doctor.go:708-713` and `cli/env.go:67-73` (`lookGitInEnv`). Also verify `proc.RunBounded` receives `Dir: root` in `ProbeCLI` (or an already-absolute `bin`, which `ResolveBin` returns). Add a unit test in `z-nile/go/internal/cmd/doctor/doctor_test.go` where `os.Getwd()` differs from `opts.Dir` and `PATH` contains a relative segment under `opts.Dir/.cache/bin`.
Lesson: zz-execute/go-exec-resolves-from-child-env-path
Erred: zz-execute
Upstream: none

### F6 [low] Duplicate 700-line TOML parser (`guardutil/toml.go` vs `query/tributaries.go`), duplicate `OrderMembers` (`stack/stack.go` vs `query/guesses.go`), and unreachable code in `checkdesign.go`
Where: `z-nile/go/internal/cmd/guardutil/toml.go:1-708`, `z-nile/go/internal/cmd/query/tributaries.go:155-852`, `z-nile/go/internal/cmd/stack/stack.go:20-139`, `z-nile/go/internal/cmd/query/guesses.go:476-567`, `z-nile/go/internal/cmd/checkdesign/checkdesign.go:702-737`, `.trackers/z-nile/issues/active/c0547/c0547.md:34,40,69,73,138,212`
Evidence:
1. `c0547.md:34,212` commits to `zz-arch` Rule 5 ("One reader per format"), and `internal/cmd/query` already imports `internal/cmd/guardutil` (`z-nile/go/internal/cmd/query/rounds.go:15`). While `query/rounds.go:598` was updated to delegate `ParseModelsRounds` to `guardutil.ParseRounds`, the 700-line `tomlDocParser` was copied into `guardutil/toml.go:1-708` while leaving the original 700-line `tomlDocParser` in `query/tributaries.go:155-852` (`query/tributaries.go:32` still calls its private `parseTOML(text)` instead of `guardutil.ParseTOML(text)`).
2. `c0547.md:40,69,73,92,138,156` specifies that `internal/cmd/stack` reuses `c0546`'s `query.OrderMembers` (`z-nile/go/internal/cmd/query/guesses.go:477-567`). Instead, `stack/stack.go:42-139` re-implemented `topoOrder` and `Order` from scratch alongside `query.OrderMembers`.
3. In `z-nile/go/internal/cmd/checkdesign/checkdesign.go:702-737` (`hasEasyShortNote`), line 720 returns `true` as soon as `level == 0 && inDesign && h > 2 && title == "short note"`, leaving `level` permanently `0` and making lines 722-735 (`if level > 0 ... else if level > 0 { ... _ = slices.Contains(easyParts, pm[1]) }`) unreachable dead code.
Critique:
Violates `zz-arch` Rule 5 ("A format has one parser and one serializer, shared by every command and guard that touches it. Two copies drift"), `c0547.md`'s Design (`query.OrderMembers`), and `zz-review` check 16 (`code-simplify`).
Consequences:
Future TOML grammar fixes or raft `Order & dependencies` topological-sort changes must be applied in two places or `tributaries.toml` vs `.models.toml`/`rokit.toml` and `guesses` vs `stack`/`trace` will silently drift.
Recommendation:
Switch `z-nile/go/internal/cmd/query/tributaries.go:32` to `guardutil.ParseTOML(text)` and delete the duplicate `tomlDocParser` in `query/tributaries.go:155-852`; delegate `stack.Order` to `query.OrderMembers` (removing duplicate `topoOrder`/`Order` logic in `stack.go`); and remove unreachable lines 722-735 (and any unused `easyParts` / `partLineRe` helpers) in `z-nile/go/internal/cmd/checkdesign/checkdesign.go`.
Lesson: zz-test/one-rule-one-function
Erred: zz-execute
Upstream: none

## Code checks
- **1. Correctness**: Ran `z-nile/check.sh --affected` (green: `stylua`, `selene`, `luau-lsp`, `gofmt`, `go vet`, `go test ./...` 39/39 packages, 693/693 Luau specs across 117 files), `./zn check c0547` (6/6 AC1–AC6 green), `./zn promote-check R0267` (`promote-check OK`, 7/7 green), `./zn trace R0267 --check` (`ok: R0267`), and bounded real-corpus + `$TMPDIR` parity probes across all 10 commands. Real-repo outputs matched byte-for-byte on `audit`, `skills --check`, `doctor --models`, `model`, `capture`, `stack`, `check-design`, `lessons`, and `trace`, while targeted probes uncovered F1–F5.
- **2. Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` shows only `A .trackers/z-nile/issues/active/c0547/acceptance/watch.txt` (generated by `./zn finish`). Zero sequestered `check.sh` or `*.spec.luau` files were edited.
- **3. Weak tests**: Flagged in F1 (`doctor_test.go` omitted `.claude/settings.json`'s real quoted `"\"$CLAUDE_PROJECT_DIR\"/..."` form), F2 (`wave_a3_test.go` omitted `rokit:tools` when `~/.rokit/bin` is not on `PATH`), F3 (`model_test.go` omitted invalid-`risk:` stderr text and raft `issues:` with missing/unlinked members), F4 (`audit_test.go` omitted end-to-end `Run` with malformed `provenance.md` and absolute `opts.Dir`), and F5 (`doctor_test.go` omitted relative `PATH` with `opts.Dir != os.Getwd()`). All tests are otherwise deterministic and free of wall-clock or random sleeps.
- **4. Design adherence & Scope fidelity**: `./zn capture c0547` (`e92cb6522d64d52d806201b48aa02785deb29fe6`) matches `c0547.md` (`audit`, `skills`, `doctor`, `model`, `capture`, `stack`, `busy`, `check-design`, `lessons`, `trace` ported to Go; no captured outcome dropped or narrowed). Two build deviations from `c0547.md` are raised in F2 (`appendRokitBin` omitted from local Wave A3 dispatch) and F6 (`query.OrderMembers` re-implemented in `stack.go`); minor file-consolidation choices noted in `c0547.md` Verification log (keeping `doctor`, `checkdesign`, `lessons`, `trace` in single package files rather than splitting helper subfiles) preserve package boundaries and exported APIs. `guesses.md` has 0 guesses and the diff introduces no unrecorded product guesses. `c0547` is `risk: risky` with a passing `design-review-003.md` (`Verdict: approve`), so no `Level:` raise applies.
- **5. Architecture rules**: Pure stdlib Go (`z-nile/go/go.mod` has zero external `require` directives, no `import "C"`), `gofmt` and `go vet` clean, doc comments on all exported Go declarations, pure `Evaluate`/`Check`/`Format` splits in `doctor`, `audit`, `checkdesign`, `lessons`, `trace`, and atomic temp+rename writes via `fsx.ReplaceFile` in `skills`. Violation of `zz-arch` Rule 5 ("One reader per format") is raised in F3 (`levelOf`) and F6 (`parseTOML`, `OrderMembers`).
- **6. Performance**: Pass. All 10 commands run in-process in Go with linear directory walks, bounded git/CLI subprocess calls, and zero Perl or Lune subprocess overhead.
- **7. Judged criteria**: `none` (`c0547.md` declares `### Judged\nnone` and `### Observed\nnone`).
- **8. Repository safety**: Pass. `repo-fence.spec.luau` (10/10) and `./zn promote-check R0267` pass; no guard (`tests/lib/fence.luau`, `z-nile/lib/fence.sh`, `z-nile/lib/git-hooks/`, `z-nile/lib/ac.sh`, `tests/tooling/repo-fence.spec.luau`) was weakened; `doctor --models` resolves symlinks via `filepath.EvalSymlinks` before checking `physicalCache(dir)` confinement inside check runs; `GuardRepoRoot` guards all 6 non-`READ_ONLY` commands (`audit`, `capture`, `stack`, `busy`, `check-design`, `trace`); `skills` refreshes link/manifest files atomically via `fsx.ReplaceFile` only after `GuardRepoRoot` or `LockTracker` under host front-door allowlisting; and every acceptance fixture writes strictly inside `.cache/c0547-*` with `@example.invalid` git identities.
- **9. Everything in the first round**: Pass. All 51 changed files, all 10 ported commands, all Go unit tests, all 6 sequestered specs, `mutants.md`, and `trace.md` were reviewed in full in round 1.
- **10. Lessons**: Searched `./zn lessons` across `zz-review`, `zz-arch`, `zz-test`, and `zz-execute`; cited matching lessons on F1, F2, F3, F5, and F6. No `harvest.md` exists yet (round 1).
- **11a. Ruling line in the diff**: Pass (`none` — no `shipped:` or `Ruled (user, ...)` line added).
- **11. Bounded commands**: Pass. `cli.GitRun` enforces `defaultGitTimeout` (30s), `guardutil.ProbeCLI` uses `proc.RunBounded` with `PreflightTimeout` (15s), `doctor.Checking` uses `proc.RunBounded` (15s), no `nohup`/`setsid`/`perl -e alarm` or bare `lune run` exists in the diff, and recorded probes in `c0547.md` ran through `./zn run --time`.
- **12. Regressions and the Overrides check**: Pass. `Overrides: none` verified — `git diff --name-only origin/main...HEAD -- 'z-nile/tests/acceptance/*' '*/tests/acceptance/*'` is empty, and all 44 affected promoted acceptance specs passed in `z-nile/check.sh --affected`.
- **13. Mutants**: Audited `.trackers/z-nile/issues/active/c0547/mutants.md`: all 12 Design rules (`R1`–`R12`) have rows with concrete behavioural mutants killed by assertions in `c0547/acceptance/*.spec.luau` and `*_test.go`, except the real-producer edge cases missed in F1–F5, whose recommended `*_test.go` cases close those gaps.
- **14. Comprehension goldfish**: Pass, aside from F2 (`appendRokitBin` committed in Design `c0547.md:121,166` and omitted in `wave_a3.go`/`main.go`) and F6 (`query.OrderMembers` committed in Design `c0547.md:40,69,73,138` and re-implemented in `stack.go`).
- **15. Evidence verification**: Pass. Commit history (`7663fd787`, `2b9763901`, `ae111e694`), `results.txt`, `Verification log`, `mutants.md`, and `trace.md` citations were cross-checked against live runs and `file:line` reads.
- **16. Code simplification**: Raised in F3 (`model.go` duplicate `levelOf`) and F6 (`guardutil/toml.go` vs `query/tributaries.go` duplicate 700-line TOML parser, `stack.go` duplicate `OrderMembers`, and `checkdesign.go:722-735` dead code).

## Judged criteria (final mode)
none

Verdict: changes
