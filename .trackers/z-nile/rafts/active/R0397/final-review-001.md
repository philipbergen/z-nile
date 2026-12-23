# Review 001: R0397 (final mode)
Inputs: 03aac49d02 (HEAD, trace skeleton), 22621f4e5d (c0243 implementation), origin/main 4133fe797; `.trackers/z-nile/rafts/active/R0397/{R0397.md,check.sh,trace.md}`, `.trackers/z-nile/issues/active/c0243/{c0243.md,check.sh,guesses.md,results.txt,acceptance/portability_test.go}`, `z-nile/tests/acceptance/c0172/cicd.spec.luau`, `z-nile/tests/acceptance/c0076/sweeper.spec.luau`, `git diff origin/main...HEAD`, `./zn capture c0243`, `taste.md`, `z-nile/README.md`.

No findings.

## Code checks (final mode)
- **Correctness**: `cicd.spec.luau` ("the token file is mode 600") replaces BSD `stat -f %Lp` with POSIX `perl -e 'my @s = stat($ARGV[0]) or die "stat: $!"; printf "%o\n", $s[2] & 07777'` and asserts `st.ok == true` and trimmed stdout `"600"`. `sweeper.spec.luau` ("the launcher form refuses, and stops nothing, when its parent is already gone") records `getppid()` and closes the file before `exec`ing `fence.SWEEPER`, seeds a live background candidate in `PICKMAN_SWEEP_ONLY`, kills the candidate unconditionally after the wait loop, asserts `"nothing swept"` and `survived == true`, and checks `"no launcher above me"` when `ppid == "1" or process.os == "macos"` vs `"no jail on"` in the `else` branch for Linux subreapers. Verified directly: `z-nile/check.sh --affected` passed, `ZN_PROOF_CACHE=off ./zn check c0243` passed (4/4), `./zn check R0397` passed, `./zn promote-check R0397` passed, and both edited specs passed uncached (`cicd.spec.luau`: 21 passed, 0 failed; `sweeper.spec.luau`: 10 passed, 0 failed).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` returned empty. No sequestered file was modified.
- **Weak tests**: `TestC0243AC1_CicdModePortable` exercises the Perl stat expression on mode `0600` (`"600"`), mode `0644` (`"644"`), and a missing file (non-zero exit). `TestC0243AC3_SweeperLinuxSubreaper` extracts the real `fence.SWEEPER` from `z-nile/tests/lib/fence.luau`, runs it under `BEGIN { $^O = "linux" }` with a live candidate process, and asserts exit `70`, `"no jail on linux"`, `"nothing swept"`, and candidate survival. Both edited specs run directly in `check.sh`.
- **Design adherence**: Matches `c0243.md` Design §1 and §2; the one minor wording change in the `cicd.spec.luau` override comment (`(BSD -f flag fails on GNU coreutils)` to avoid matching `!strings.Contains(body, "stat -f")` in `portability_test.go:95`) is documented in the Verification log.
- **Architecture rules**: `--!strict` preserved on both `.spec.luau` files, `stylua --check` and `selene` clean, `portability_test.go` is stdlib-only Go and `gofmt`-clean. No production tooling or Luau engine code added.
- **Performance**: Negligible; one short `perl` call replaces `stat`, and one short background `perl` process is killed immediately with `kill -KILL` (matching adjacent cases).
- **Repository safety**: Both edited specs stay in their existing `.cache` fixtures; `portability_test.go` writes only to `t.TempDir()`, runs under `pickman_signal_jail -- go test`, and signals only the child `*os.Process` it started (`pid > 1`). `repo-fence.spec.luau` passes (AC4).
- **Everything in the first round**: Full diff, all commits, tracker documents, `guesses.md`, `check.sh`, `portability_test.go`, and both edited specs audited.
- **Lessons**: `./zn lessons override stat perl sweeper linux portability` returned none; `lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`.
- **Ruling line**: No `shipped:` or `Ruled (user, ...)` lines added in the diff.
- **Bounded commands**: Design probes E2, E3, and E5 ran under `./zn run --time ...`; no unbounded background process is introduced in the diff.
- **Regressions and Overrides**: Both modified promoted specs (`z-nile/tests/acceptance/c0172/cicd.spec.luau` and `z-nile/tests/acceptance/c0076/sweeper.spec.luau`) are explicitly named on `c0243.md`'s `Overrides:` line (`c0243` is itself a `chore`), marked in place with `-- c0243 override:`, preserve `c0076/check.sh`'s exact case-title prefix and `c0172/check.sh`'s execution from `pickman/`, and do not overlap `c0210`'s `overrides.patch` hunks.
- **Mutants**: Exempt under both `origin/main:z-nile/settings.toml` (`mutants = "suspended"`) and the layer-content rule (only `*.spec.luau` and `.trackers/` files changed).
- **Comprehension goldfish**: Single implementation commit (`22621f4e5d`) plus trace skeleton (`03aac49d02`); no later hunk weakens earlier requirements.
- **Evidence verification**: All Verification log claims corroborated by direct command execution (`ZN_PROOF_CACHE=off ./zn check c0243`, uncached `cicd.spec.luau` and `sweeper.spec.luau`, `z-nile/check.sh --affected`, and `./zn trace R0397 --check`).
- **Code simplification**: Minimal, direct edits with no unnecessary abstraction or dead code.
- **Avoid list**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected` holds only `f0437 G40`); no conflict.
- **Taste**: Checked `taste.md`; no conflict (`portability_test.go` is Go stdlib, and the two Luau edits are minimal portability fixes to existing promoted specs).

## Unreviewed design audit (`c0243`, `risk: normal`)
- **Scope fidelity**: `c0243.md` Problem, Non-goals, and Solution match `./zn capture c0243` word-for-word; every captured outcome has a Design and acceptance criterion (with the real GNU/Linux full-gate run recorded under Observed).
- **Guesses**: `guesses.md` G1 (POSIX `perl` `stat()` instead of a GNU/BSD `stat` branch, after E1 confirmed Lune 0.11.2 exposes only `readOnly: boolean`) is well-evidenced and preserves the full captured outcome.
- **Rules & mutants / Producer-Consumer-Lifecycle matrix / Over-pinning**: Behavioural rules 1–5 are stated clearly, all four c0664 matrix lines are concrete and accurate, `portability_test.go` pins structural invariants without over-pinning adjacent lines, and E5 records the stub-fixture sanity check (3/3 passed).
- **Level**: `risk: normal` is appropriate (overrides two promoted specs, touches no production tooling, guards, or gate logic). No `Level:` raise needed.

## Judged criteria (final mode)
None (`c0243` defines no Judged criteria).

Verdict: approve
