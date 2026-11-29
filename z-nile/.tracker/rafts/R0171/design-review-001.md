# Review 001: R0171 (design mode)
Inputs: worktree `raft-f0481` at `d89a8611c6041c0d1bf562f02984a5ed24bffb16` plus uncommitted `z-nile/.tracker/rafts/R0171/R0171.md`, `z-nile/.tracker/rafts/R0171/check.sh`, `z-nile/.tracker/issues/c0083/{c0083.md,check.sh,guesses.md,acceptance/*.spec.luau,experiments/prototype.patch}`, `z-nile/.tracker/issues/c0132/{c0132.md,check.sh,acceptance/killed-report.spec.luau}`, `z-nile/.tracker/issues/c0258/{c0258.md,check.sh,acceptance/*.spec.luau,experiments/prototype.patch}`, `z-nile/{affected.luau,check.sh,projects.toml}`, `z-nile/lib/{context.luau,select.luau,watch.luau,gatequeue.sh,gatequeue.pl}`, `z-nile/engine/{main.luau,broker.luau,stack.luau,layergit.luau}`, `z-nile/tests/{run.luau,lib/fence.luau,tooling/repo-fence.spec.luau,tooling/skill-renames.spec.luau,tooling/gatequeue.spec.luau}`, `z-nile/skills/{z-raft,zz-review,zz-rules,zz-test,z-idea}/SKILL.md`.
Grouped: [c0083@aecc6278aa03, c0132@05251b411a33, c0258@f7ec96a73b40]

### F1 [high] `## Order & dependencies` repeats `c0083` and `c0132`, so `./zn stack R0171` (and `start`, `finish`, `commit`, `done`) refuses the raft with `c0083 is listed twice in R0171's Order`
Where: `z-nile/.tracker/rafts/R0171/R0171.md:43-46` (`## Order & dependencies`)
Evidence: Lines 43–46 read:
```markdown
## Order & dependencies
1. `c0083` (layer 1): lands `--suite` and `watch-check` first (`zz-test/SKILL.md` Suites section).
2. `c0132` (layer 2): adds `fence.REAPER` diagnostics, `zz-test/SKILL.md` Sweeper bullet, and `repo-fence.spec.luau` allow-list entry on top of `c0083`'s `watch-check` and `zz-test/SKILL.md`.
3. `c0258` (layer 3): adds `-h`/`--help` and `landrace` retry logic cleanly on top of `c0083`'s `check.sh` (`--static` unchanged) and `c0132`'s `repo-fence` allow-list.
```
Running `./zn stack R0171` on this worktree exits 1 with `c0083 is listed twice in R0171's Order`. `layergit.orderedMembers` passes the entire `## Order & dependencies` section to `stack.order`, which scans every `[fdc]NNNN` token in order (`c0083`, `c0132`, `c0083`, `c0258`, `c0083`, `c0132`) and fails on the first repeat.
Critique: `./zn status R0171 prepared` and `./zn ready R0171` do not call `layergit.orderedMembers`, so the rafting PR would merge and `R0171` would ready, only for `./zn start R0171` to refuse to open Layer 1. The author will be tempted to edit `## Order & dependencies` after unfolding members without re-running `./zn stack R0171`.
Consequences: `stack.order` treats any `[fdc]NNNN` token inside `## Order & dependencies` as a layer member; naming another member ID in rationale prose or leaving an unfolded member ID in that section causes `stack.order` to fail with `<id> is listed twice` or `<id> is in R0171's Order and is not a member`. Cross-layer rationale belongs in `## Whole-raft design`.
Recommendation: Rewrite `## Order & dependencies` so each remaining member ID in `issues:` (`c0083` after unfolding `c0258` and `c0132` under F2 and F3) appears exactly once and no other `[fdc]NNNN` token appears in that section, then run `./zn stack R0171` and verify it exits 0.
Lesson: z-raft/order-names-members-once
Erred: z-raft
Upstream: none

### F2 [high] `c0258`'s sequestered `acceptance/docs.spec.luau` reads `z-nile/skills/z-ticket/lessons/confirm-landed-before-removing.md`, which `c0436` moved to `z-idea/lessons/` and `skill-renames.spec.luau` bans under `z-ticket/`
Where: `z-nile/.tracker/rafts/R0171/R0171.md:21`, `:41`, `:52`; `z-nile/.tracker/issues/c0258/c0258.md:102`, `:114`; `z-nile/.tracker/issues/c0258/acceptance/docs.spec.luau:16`
Evidence: `z-nile/.tracker/issues/c0258/acceptance/docs.spec.luau:16` executes:
```lua
local lesson = fs.readFile(`{root}/z-nile/skills/z-ticket/lessons/confirm-landed-before-removing.md`)
```
and `git apply --check z-nile/.tracker/issues/c0258/experiments/prototype.patch` fails with `error: z-nile/skills/z-ticket/lessons/confirm-landed-before-removing.md: No such file or directory`. Since `c0258` was prepared, `done/c0436` renamed `z-ticket` to `z-idea`, moved that lesson to `z-nile/skills/z-idea/lessons/confirm-landed-before-removing.md`, and promoted `z-nile/tests/tooling/skill-renames.spec.luau:37` (`t.expect(fs.isDir("{TOP}/z-nile/skills/z-ticket/lessons")).toBe(false)`) and `:138-139` (`lessons.check` refuses any lesson filed under `z-ticket/` with `"is filed under z-ticket, an alias of z-idea"`). In addition, `d0426` added `sh.exitIfNotStarted()` to `cmd.land` (`z-nile/engine/main.luau:2896`), pinned by `z-nile/tests/tooling/gatequeue.spec.luau:528` (`t.expect(n >= 7).toBe(true)`, where today's total across `main.luau` and `restackcmd.luau` is 7, and `c0258`'s prototype `runGate()` drops `cmd.land`'s call), and `f0399`/`f0421` added the `valued` table to `flags(rest, ...)` at `z-nile/engine/main.luau:9469-9472`.
Critique: Because `c0258/acceptance/docs.spec.luau` is sequestered once `R0171` is readied, the executor cannot edit `docs.spec.luau`. Editing `z-nile/skills/z-idea/lessons/confirm-landed-before-removing.md` leaves `c0258/check.sh` AC5 failing on `fs.readFile` of the missing `z-ticket/lessons/` path, whereas creating `z-nile/skills/z-ticket/lessons/confirm-landed-before-removing.md` turns `z-nile/tests/tooling/skill-renames.spec.luau` and `./zn lessons --check` red in `R0171/check.sh` RC0. The author cannot fix `c0258`'s design or sequestered spec in `z-raft` (`z-raft` §4: "A finding whose fix needs a member's own design to change takes that member out of the raft instead (`./zn unfold <R-id> <id>`) and sends it back to z-design; this skill never edits a member's design").
Consequences: Unfolding `c0258` (`./zn unfold R0171 c0258`) removes `c0258` from `R0171`'s `issues:`, `grouped:`, Theme, Whole-raft design, Order & dependencies, and Risks & rollback, and returns `c0258` to `z-design` so its design, `acceptance/docs.spec.luau`, and `experiments/prototype.patch` can be updated for `z-idea/lessons/confirm-landed-before-removing.md`, `sh.exitIfNotStarted()`, and `flags(rest, valued)`.
Recommendation: Unfold `c0258` from `R0171` (`./zn unfold R0171 c0258`), remove `c0258` from `R0171.md`'s sections, and send `c0258` back to `z-design`.
Lesson: z-raft/run-sequestered-specs-on-all-prototypes-together
Erred: z-raft
Upstream: z-design

### F3 [high] `c0132`'s sequestered `check.sh` AC7 (`real_readings`) omits `z-nile/lib/gatequeue.pl` from its fixture copy list, so `./zn check c0132` fails before starting the runner
Where: `z-nile/.tracker/rafts/R0171/R0171.md:20`, `:52`; `z-nile/.tracker/issues/c0132/check.sh:93-95`, `:110`
Evidence: Running `./zn check c0132` on this worktree fails AC7 (`real_readings`) before the runner starts:
```
FAIL  AC7: in real jailed runs, the report reads a group signal from inside the jail, the sweeper's pid alone, and a group signal from outside
      inside: no killed sweeper's report (not jailed?):
      Can't open perl script "/Users/philipbergen/code/pickman/.worktree/raft-f0481/z-nile/.cache/c0132-real/repo/z-nile/lib/gatequeue.pl": No such file or directory
```
`z-nile/.tracker/issues/c0132/check.sh:93-95` builds a standalone fixture repository `$fx/repo` by copying only `ac.sh`, `fence.sh`, `bounded.pl`, `cpu.sh`, `measure.pl`, and `git-hooks` into `$fx/repo/z-nile/lib/`, and line 110 runs `(cd "$fx/repo/z-nile" && exec lune run tests/run -- "$fx/repo/z-nile/tests/probe/$1.spec.luau" 2>&1)`. When `./zn check c0132`, `./zn finish c0132`, `./zn check R0171`, or `./zn done R0171` runs `c0132/check.sh`, `ZN_MEASURED` is unset; since `d0426` (2026-11-21, after `c0132`'s 2026-11-15 re-prep), `z-nile/tests/run.luau:97-122` wraps any run where `ZN_MEASURED ~= "1"` and `ZN_GATE_QUEUE ~= "off"` in `perl {ROOT}/z-nile/lib/gatequeue.pl ...` (`ROOT` = `$fx/repo`).
Critique: Because `c0132/check.sh` is sequestered once `R0171` is readied and `c0132` does not touch `z-nile/tests/run.luau`, the executor cannot add `$top/z-nile/lib/gatequeue.pl` (or `ZN_GATE_QUEUE_DIR` / `ZN_GATE_QUEUE=off`) to `c0132/check.sh` during execution, so `./zn finish c0132` and `R0171/check.sh` RC0 will fail on AC7. Under `z-raft` §4 and `zz-review` §Raft mode, `c0132` must be unfolded and sent back to `z-design`.
Consequences: Unfolding both `c0132` and `c0258` (`./zn unfold R0171 c0132 c0258`) leaves `R0171` as a single-issue raft (`issues: [c0083]`, `size: 190`, `tributary: fast-gate`). By `z-raft` §4, an `unfold` alone needs no new coherence review, and a single-issue raft needs no coherence review on `grouped:` for `./zn status R0171 prepared` or `./zn ready R0171`.
Recommendation: Unfold `c0132` from `R0171` (`./zn unfold R0171 c0132`), remove `c0132` from `R0171.md`'s sections, set `R0171.md`'s `tributary: fast-gate`, and send `c0132` back to `z-design` so `c0132/check.sh:94` copies `$top/z-nile/lib/gatequeue.pl` (and isolates or disables the machine-wide gate queue for its three fixture probe runs).
Lesson: z-raft/run-sequestered-specs-on-all-prototypes-together
Erred: z-raft
Upstream: z-design

### F4 [medium] `## Theme` paraphrases `c0083`'s user decisions instead of copying the quoted decisions from `c0083.md`
Where: `z-nile/.tracker/rafts/R0171/R0171.md:25-27` (`## Theme` → `User decisions relied on:`); `z-nile/.tracker/issues/c0083/c0083.md:26`, `:71-73`
Evidence: `z-nile/.tracker/rafts/R0171/R0171.md:26` writes:
```markdown
- `c0083`: suite split (`harness` vs `game`, 2026-10-04), clean-clone `--full` stays bare (2026-10-31), `done` runs `--affected` (`c0239`, 2026-11-04).
```
with no verbatim quotation marks, whereas `c0083.md` quotes four user decisions:
- `c0083.md:26` (2026-10-04): `"put all the build/tracker related tests in a separate test suite and set up so that it doesn't run unless files in the tracker/build harness is being changed"`, `"and vice versa"`
- `c0083.md:72` (c0239, 2026-10-26): `"The full gate at merge runs all for real so we can find out if dependency graph has gaps."`
- `c0083.md:72` (2026-10-31): `"I want a full end 2 end to have run before the final merge into main for the chore/defect/feature. Along the way we run efficiently and only the affected."`
- `c0083.md:73` (c0239, 2026-11-04, design review 001 F1): `"A: done affected, merge full"`
Critique: A raft's Theme carries the user decisions its members rely on into the execution prompt (`z-raft` §3); paraphrasing or omitting quoted decisions loses the exact wording the member's design and guesses rely on.
Consequences: None beyond copying the verbatim quoted strings from `c0083.md` into `R0171.md`'s `## Theme`.
Recommendation: In `R0171.md` `## Theme`, copy `c0083.md`'s quoted decision strings verbatim (`"put all the build/tracker related tests in a separate test suite and set up so that it doesn't run unless files in the tracker/build harness is being changed"`, `"and vice versa"`, `"The full gate at merge runs all for real so we can find out if dependency graph has gaps."`, `"I want a full end 2 end to have run before the final merge into main for the chore/defect/feature. Along the way we run efficiently and only the affected."`, and `"A: done affected, merge full"`) and verify each quoted string with `git grep -F` against `z-nile/.tracker/issues/c0083/c0083.md`.
Lesson: z-raft/theme-quotes-are-copied
Erred: z-raft
Upstream: none

Verdict: changes
