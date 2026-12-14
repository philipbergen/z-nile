# Review 002: R0256 (final mode)
Inputs: HEAD d9cacf99c vs origin/main (three-dot diff); trace.md (Commit eedb981b8); c0540.md; z-nile/engine/workerlive.luau; z-nile/tests/tooling/work-can.spec.luau. `./zn trace R0256 --check`: ok. `./zn check c0540`: 1/1 passed.

### F1 [low] The "missing origin/main" case accepts two different outcomes
Where: z-nile/tests/tooling/work-can.spec.luau:975-977
Evidence: `t.expect(missing == nil or #(missing :: { any }) == 0).toBe(true)`. `walkAt` returns an empty list when no layer reads, and `layersAtMain` returns nil only when the pcall fails. The test passes for either result, so a change that made it read HEAD or the working tree would still fail only on the later positive assertion, never on this one.
Critique: The case is the negative half of the spec and is looser than the code's real behaviour. The tempting fix is to assert one exact value.
Consequences: None. Asserting `#missing == 0` fixes the contract to the empty list.
Recommendation: Assert the one value `layersAtMain` returns today, and add a second assertion that the fixture's HEAD does hold `.models.toml`. That proves the nil/empty result is because origin/main is missing, not because the file is missing.
Erred: zz-execute
Upstream: none

### F2 [low] The fixture directory is not removed after the spec
Where: z-nile/tests/tooling/work-can.spec.luau:959-962
Evidence: The spec removes the directory before it runs, and leaves `.cache/c0540-work-can-main` behind after. Nothing else in the file depends on it.
Critique: This is harmless: it is under `.cache`, and the next run clears it. It is only a tidiness point.
Consequences: none
Recommendation: Remove the directory at the end of the case, as the f0459 fixtures do if they do.
Erred: none
Upstream: none

## Checks (Code mode, applied to git diff origin/main...HEAD)
- Correctness: `layersOf` is forwarded decide -> join -> register -> canFor. `decide` still calls a custom `join` unchanged. `layersAtMain(nil)` is byte-identical in behaviour, because dir is "." and the args are the old ones. With a non-nil repoDir the `-C` form is used. `root` is in scope at the F3 case (declared in the same block). Spec and check both pass.
- Sequestration: no `check.sh` or acceptance file changed other than the c0540 results.txt and spend rows. The name-status query listed nothing.
- Weak tests: see F1. The F3 case now reads models from the parsed root layers instead of the real checkout, which removes the dependence on origin/main in a clean clone. That is the stated defect.
- Design adherence: matches the short note (Change, Files, Test). No deviation.
- Architecture rules: engine code only, no new dependency. Optional parameters only.
- Performance: none relevant.
- Judged criteria: none.
- Repository safety: the new fixture runs `git init`, an add and a commit in `.cache/c0540-work-can-main` with `-c user.email=test@example.invalid`, and calls `layersAtMain(dir)`, which uses `git -C dir`. It never touches the real repository. No guard is weakened.
- Everything in the first round: the diff is source plus one spec. Nothing else is in it.
- Lessons: nothing found that repeats a lesson.
- Ruling line: none added.
- Bounded commands: no unbounded process in the diff.
- Overrides: `Overrides: none`. The diff changes only work-can.spec.luau, which no promoted acceptance spec covers as a changed file.
- Mutants: risk easy, so no `mutants.md` is required.

## Design of the unreviewed ticket (c0540, short note)
The note is proportionate: two files, optional parameters, production callers unchanged, a test that proves both branches of the fix. The Risk line is accurate. No raise is needed.

The ticket's own level is enough, so no Level line is written.

## Judged criteria (final mode)
- none

Verdict: approve
