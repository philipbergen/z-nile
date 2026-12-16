# Review 002: R0314 (final mode)
Inputs: HEAD 985a8d4c9 (layer c0636 at 8cf1591d6, trace skeleton for round 2 on top), origin/main bce5ed7a3 after `./zn sync --fetch`, merge base 9104ef6bf; final-review-001.md, final-refute-001.md, harvest.md; `git diff origin/main...HEAD`; the answer commit 5b645cda8 and the Verification log in 8cf1591d6; f0617.md, c0611.md, c0524.md (to check the F1 refutation); `z-nile/tests/acceptance/c0522/new-status-close.spec.luau`; `z-nile/tests/slow.tsv`; c0636's `results.txt`.

Round 2 checks the answers to round 1. It raises a new finding only for a defect in the lines those answers changed, or one round 1 could not have seen.

Commands this review ran, with what they printed:
- `git diff 4547c0817 8cf1591d6 --stat -- z-nile .trackers/z-nile/issues/active/c0636/acceptance .trackers/z-nile/issues/active/c0636/check.sh`: empty. The stack was squashed after round 1, and the nine promoted specs, the sequestered spec and check.sh are byte-identical to the layer round 1 reviewed (4547c0817). Against round 1, 8cf1591d6 adds only tracker bookkeeping: the Verification log line, harvest.md, final-review/refute-001.md, spend rows, R0314.md's status line and `results.txt`.
- `git diff --name-only 9104ef6bf origin/main`: after the merge base, origin/main changed only tracker files and `z-nile/skills/z-design/lessons/guards-name-slow-tier-specs.md`. No promoted spec, no runtime file.
- Sequestration diff (three-dot, the zz-review globs): only `A .trackers/z-nile/issues/active/c0636/acceptance/watch.txt`, which `./zn finish` generates. That is the same result as round 1.
- `./zn check c0636` on this tree: `PASS AC1`, `PASS AC2`, `2/2 criteria passed`.
- `./zn trace R0314 --check` on the filled table: `ok: R0314`. No stale line.

## Round 1's answers

- **F1 [medium], refuted as "deferred f0617": accepted.** The refutation rests on a dependency chain, and the chain holds:
  - f0617 `depends_on: [c0611, c0636, c0637]` (f0617.md:7).
  - c0611 `depends_on: [c0609, c0524]` (c0611.md:7).
  - c0524 removes the remaining `z-nile/engine/*.luau` and the embedded Lune payload, and replaces the root `./zn` with a Go-only launcher shim (c0524.md:21, :38-43, :213).

  So f0617 can never run on a tree where `new-status-close`'s reference leg (`copyTooling` copies `./zn` and `z-nile/engine`, new-status-close.spec.luau:65-82) is still the Luau engine. That is the only case in which the narrowed else branch (lines 313-323) is wrong. Once c0524 lands, that leg either runs a Go `zn`, in which case both legs write `refs/zn/state/status` under f0617 and the else branch asserts the right thing, or c0524 rewrites or retires it.

  f0617 lists the spec in its Affected specs (f0617.md:399), and its Overrides line names it (f0617.md:432). Round 1 was right that this entry credits the narrowing to c0636 and plans no further edit. But the name on the Overrides line is what lets f0617 change the file if it is still red. Round 1's own option (b) asked only that the spec be named on that ticket's Overrides, and it is.

  The leftover gap is not in this raft: c0524's Overrides (c0524.md:493) does not name `c0522/new-status-close.spec.luau`. That spec copies `z-nile/engine` at run time, so c0524's static-require retirement rule does not cover it. Round 1 saw this and recorded it in F1's Consequences. It is a gap in c0524's design and does not make c0636 wrong, so no finding here.
- **F2 [low], fixed (5b645cda8, kept in 8cf1591d6, c0636.md:148): real.** The new Verification log line says AC2 ran all nine narrowed specs (55 cases), and that `--affected` and `./zn finish` ran only `c0116/docs`, `c0522/new-status-close` and `c0552/record-spend` (plus `c0049/spec-isolation`). It also says the other six are slow-tier. Each claim checks out:
  - `results.txt` lists exactly those four files.
  - `z-nile/tests/slow.tsv` lines 4, 10, 27, 30, 35 and 72 hold the other six.

  The line also says the "all nine modified specs DO run in `--affected`" sentence at c0636.md:42 overstates what ran. It touches no check or spec and breaks nothing.
- **F3 [low], fixed (same line): real.** The same Verification log line says that after promotion, `narrowed.spec.luau` protects the nine specs only through its substring pins and file-existence checks, because its non-sequestered digest comparisons hold for any text. That is what round 1 asked for. Round 1 asked for no change to the sequestered file, and none was made. The harvest entry is in harvest.md.

No new finding. The answers changed only one tracker-document line and harvest.md, and the code round 1 reviewed is unchanged.

## Code checks
- **Correctness**: unchanged since round 1. The code is byte-identical, and on this tree `./zn check c0636` passes 2/2 (AC2 runs all nine narrowed specs).
- **Sequestration**: only the generated `watch.txt` addition. No `check.sh` or acceptance spec changed. No `Prep reference:` line is needed, because no check judges sequestered files against a prep commit.
- **Weak tests**: F3 was answered in the record. No new weakness: the answers added no test.
- **Design adherence**: AC1's whole-file pin passes. The Verification log now states the coverage correctly (F2).
- **Architecture rules**: no source change. The specs require only `@lune/*` and `@tests/lib/*`.
- **Performance**: unchanged since round 1.
- **Judged criteria**: none (`### Judged` and `### Observed` are both `none`).
- **Repository safety**: the answers added no command or script. Round 1's line-by-line pass over "Caught only by review" still applies to identical code. No guard file is touched.
- **Everything in the first round**: round 1 judged the whole diff. This round checked every answer and the squash.
- **Lessons**: searched `parity`, `leg`, `override` (none beyond round 1's). Lessons harvest is suspended (`./zn lessons --check`: `SKIP harvest`). harvest.md's three entries copy round 1's Erred and Upstream lines exactly (F1 and F2 z-design, F3 zz-test upstream z-design).
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, …)` line.
- **Bounded commands**: no new script, probe or loop. Every command this round ran was a `./zn` command, the spec runner via `./zn check`, or a read-only git call.
- **Regressions and the Overrides check**: the diff still changes exactly the nine specs named on c0636's `Overrides:` line. origin/main did not touch them after the merge base.
- **Mutants**: exempt, as in round 1. The changes are `*.spec.luau` files and tracker files only, and `[gate] mutants = "suspended"`.
- **Comprehension goldfish**: the Verification log line narrows the earlier "all nine run in --affected" claim without dropping any requirement. The F1 deferral rests on the dependency chain above, not on an edit to the pin.
- **Evidence verification**: the refutation's citations (f0617.md:399, :432, f0617's and c0611's `depends_on`, c0524's engine removal) are real. The F2/F3 Verification log claims match `results.txt` and `slow.tsv`. The refutation said it did not verify how the leg behaves after c0524. This review checked it as far as the documents allow (above).
- **Code simplification**: unchanged since round 1.

## The design nobody reviewed (c0636, risk normal)
Round 1 judged it with design mode's checks. The answers changed no design section. The normal level still fits.

## Judged criteria (final mode)
none

Verdict: approve
