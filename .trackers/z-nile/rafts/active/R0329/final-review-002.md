# Review NNN: R0329 (final mode)
Inputs: stack `git diff origin/main...HEAD` at HEAD 60d6eacfb (code commit bafc2c782, c0648; merge-base 07cc0e558, origin/main 3be85eb70 after `git fetch`). The round-1 stack it answers was fbd6a28f6. The answer commit a0d8892b6 was folded into bafc2c782: `git diff a0d8892b6 bafc2c782 -- z-nile pickman` is empty. Read: `final-review-001.md`, `final-refute-001.md`, `harvest.md`, the c0648 Verification log, and `git diff fbd6a28f6 HEAD` (the whole answer delta).

Round 2 of a `normal` raft, which is the code maximum, so this is the settling round. As the round rules say, it checks the answers. It raises a new finding only for a defect in the changed lines, or for one that round 1 could not have seen.

Ran for this review (2026-12-18, PST):
- `go test -count=1` of `watchmap`, `proofcache`, `cmd/deliveryutil`, `cmd/staticcache`, `staticcache`, `cmd/done`, `cmd/finish`, `cmd/roots` and `cmd/affected`: all `ok`.
- `gofmt -l` on the touched packages was clean, and `go vet` on `watchmap`, `cmd/staticcache`, `cmd/deliveryutil` and `proofcache` was clean.
- Mutants run through `./zn run --time 600`, on a scratch copy of `z-nile/go` under `.cache/` (since removed):
  - Dropping `|| !mountsOK` from `deliveryutil.BlastPaths` and from `proofcache.blastPaths` turns both `TestBlastPathsFollowMounts` red.
  - Making `RevReader.ReadDir` return `fs.ErrNotExist` on a git failure (the pre-fix behaviour) turns `TestMountsReadAtTheRevision` red, at "a rev that does not resolve read as []".
- `ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off lune run tests/run -- tests/tooling/shared-place-home.spec.luau` from `z-nile/`: 3 passed.
- The same runner on `c0185/{crosshome,docs,graph,library,place}` and `c0246/paths`: 47 passed, 0 failed. The library's message text is unchanged ("which is not the library's node").
- `ZN_PROOF_CACHE=off ./zn check c0648`: 10/10.
- `z-nile/check.sh --affected`: `GATE PASSED (affected)`, from `proof-cache: hit gate-affected (19e6ce5e0d4f)`. The gate warned that a reboot is due: kernel zone `data.kalloc.1024` holds 5,901,393 elements, above the 5,000,000 warning level (d0426).
- `stylua --check` and `selene` on `home.luau`, `graph.luau` and `shared-place-home.spec.luau`: clean.
- `./zn trace R0329 --check`: `ok: R0329` (after the trace correction below).

Trace: `trace.md`'s `Commit:` had been repointed to bafc2c782, but five code cells still held the line numbers from before the fix. The four imports added to `places.go`, and `projectsAt` in `graph.luau`, had moved those lines. As the filler of the trace, I corrected them:
- `places.go:78` → `:82` (`OwnerOf`);
- `:103` → `:107` (`Mounts`);
- `:182` → `:186` (`ExtraDirs`);
- `:216` → `:222` (`RevReader`);
- `graph.luau:504` → `:507` (the `@game` place-owner branch of `resolve`).

Every other cited line was spot-checked at HEAD and still holds what it claims.

## Answers to final-review-001
- F1: **accepted, fixed.**
  - `deliveryutil/blast_mounts_test.go` and `proofcache/blast_mounts_test.go` pin the mounts in both directions, the no-mount negative, and "unread mounts give the whole repository". The whole-repository form is compared with `z-nile`'s radius, and `BlastPaths` makes that the whole repository (treehash.go:131).
  - `TestStaticProjectsUnreadablePlace` pins F1(c).
  - `places_rev_test.go` reads a mount at `HEAD` that the working tree has dropped, and shows that `FileReader` does not see it.
  - The mutants above are killed.
  - The author's own caveat stands: nothing pins that each caller picks `RevReader` over `FileReader`. That is exactly the shape round 1 recommended (b), so it is not re-raised.
- F2: **accepted, fixed.**
  - home.luau:418-443 names the first differing segment at any depth ("it sits only N deep" when it is short), and names the owner (`the library's node` or `<home>'s shared-place node`).
  - The loop now runs even when `fine` is already false. It is bounded by `math.min(#parts, #sg)`, and the earlier branches of the reason chain still win for a wrong root or a wrong service, so there is no out-of-range index.
  - The two Rojo cases in `shared-place-home.spec.luau` kill the mutants that round 1 named, by reasoning:
    - ending the loop at `idx = 2` leaves `ServerStorage/Games/snake` "fine", so case 2 finds no "third node";
    - skipping the `games.project.json` block leaves the file judged only as "outside the home", so case 1 finds no "pickman's shared-place node".
  - The gate skips the spec while `luau_specs` is suspended. The Verification log names the command, and I re-ran it.
- F3: **accepted, fixed.**
  - `RevReader` lists each folder once with `git ls-tree -z --full-tree <rev> -- <dir>/`, and `IsDir` and `IsFile` read that listing.
  - A git failure is an error from `ReadDir`. An empty listing is `fs.ErrNotExist`, since git holds no empty folder.
  - `PlacesOf` treats only `ErrNotExist` and `ENOTDIR` as an absent home.
  - Walked:
    - a home missing at an older revision (an empty listing, absent);
    - the root (`.`);
    - a path that is a blob (`dir/` lists nothing, absent);
    - `FileReader` on a missing home (`ENOENT`, absent), on a dangling link (absent, as before) and on `EACCES` (an error, as before, when `IsDir` was true).
  - `IsFile` and `IsDir` still read "" on a git failure. But in `PlacesOf` they only ask about the folder whose `ReadDir` has just succeeded and is cached. The `RevReader` callers (`Mounts` and `StaticProjects`) reach no other folder, so no silent path is left.
  - The `listed` map is not safe for concurrent use. Every caller (treehash.go:274, done.go:341/:370, proofcache.go:1213, donevalidate.go:306) uses its reader on one goroutine.
- F4: **accepted, fixed.** check.sh:579 prints `the places of portal cannot be read`, and case 3 of the new spec asserts the full line. It runs the extracted `roblox_types` in `.cache/shared-place-home` with a stub `zn` that exits 1.
- F5: **accepted, fixed.**
  - `computeKey` keys on the mounter's name through `watchmap.MountedFolders`. For `build` it passes the project file relative to the home; for `roblox` it passes `""`. `watchmapJoin` is deleted.
  - This is equivalent to the old filter for every home but the root. `Mounts` never lists the root, so the "a project file outside the home takes no mounts" consequence changes nothing.
  - The Luau `projectsAt` cache lasts the process, as `rootsAt` does. Its only callers read real files or fixtures that a run does not rewrite: c0648 AC2 and the c0185 graph specs pass.
- F6: **accepted, fixed.** The Verification log names pickman's lobby as the second home this changes, citing round 1's static run and meta specs.
- `harvest.md` copies each Erred and Upstream line of round 1 exactly. The two lesson references are existing lessons, and the one-offs are not restated as lessons.

## Code checks
- **Correctness**: the answer delta was walked above, and every run listed under Inputs is green.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- <the sequestered globs>` lists only `A .trackers/z-nile/issues/active/c0648/acceptance/watch.txt`. That is the `./zn finish`-generated watch (lesson zz-review/finish-watch-is-generated). The answer added only the three new `_test.go` paths, as finish treats a layer's Go tests as sources. No spec or `check.sh` changed, and no `Prep reference:` applies.
- **Weak tests**:
  - The new cases assert on outputs: radius lists, the mount list and its error, the Rojo problem text and the gate's stdout. Each has a negative.
  - The Go fixture is a `t.TempDir` repository through `gittest.Env` (with `GIT_CEILING_DIRECTORIES` and the `@example.invalid` identity), with no clock and no randomness.
  - `TestOwnerOfFirstOtherPlaceByName` also closes round 1's low note on R2's order between two non-default places.
- **Design adherence**: the answers bring R7 ("a place that does not read widens the radius") and R10's message text into line with the design. There is no new deviation.
- **Architecture rules**:
  - git stays inside `RevReader`, the one reader at the edge.
  - There is still one Go reader of project files (`PlacesOf`) and one Luau reader (`projectsIn`).
  - No signal or kill code is added.
- **Performance**: the reader now spawns one `ls-tree` per folder instead of one `cat-file -t` per path, which is fewer processes. The Luau resolver decodes a folder's places once per process. Nothing runs per frame, and there is no replication.
- **Judged criteria**: none (c0648's Judged and Observed are `none`).
- **Repository safety**:
  - `shared-place-home.spec.luau` writes only under `.cache/shared-place-home`. It runs `ln`, `chmod` and `bash run.sh` with `cwd` there, and the extracted `roblox_types` reads `./zn` and `z-nile/projects.toml` relative to that fixture.
  - `places_rev_test.go` uses the standard `gittest` fixture.
  - No guard file is touched. The "Caught only by review" list has no new entry: no read-back, no write to the real index, no model CLI, no `setsid`, no `PICKMAN_*` and no `origin` read.
- **Everything in the first round**: the whole answer delta, `git diff fbd6a28f6 HEAD`, was read line by line. Nothing outside it changed in code.
- **Lessons**: searches for `ls-tree absent error`, `process cache stale fixture` and `trace stale line` found nothing the delta repeats. `./zn lessons --check` skips while lessons harvest is suspended on main.
- **Ruling line**: the delta adds no `shipped:` or `Ruled (user, …)` line.
- **Bounded commands**: there is no `nohup`, `setsid`, `alarm` or bare `lune run` in the delta. My own mutant runs went through `./zn run --time 600`.
- **Regressions and the Overrides check**: the line is `Overrides: none`. The delta changes no promoted acceptance spec. The c0185 and c0246 guards on `home.luau` and `graph.luau` were re-run green.
- **Mutants**: `[gate] mutants = "suspended"` on `origin/main`, so no `mutants.md` is owed. The three Go mutants above were run and killed, and the two Luau mutants were killed by reasoning.
- **Comprehension goldfish**: the answers keep R1–R11 and round 1's commitments, and the Verification log's new entries contradict none of the earlier ones.
- **Evidence verification**:
  - Confirmed by re-running:
    - the refutation's "`go test` on the three packages";
    - "c0185 `library` and `graph`, c0246 `paths` … passed" (c0120's specs were not re-run);
    - the Verification log's "3/3";
    - "AC7 passes" and "AC2 passes" (both inside `./zn check c0648`, 10/10).
  - The trace's stale code lines are corrected above.
- **Code simplification**: `watchmapJoin` is gone, and the key path calls the one `MountedFolders`. Nothing is added beyond the answers.

## Designs nobody reviewed
c0648 (`risk: normal`, no `design-review-NNN.md`) was judged with design mode's checks in round 1. The answers changed tests and fail-closed behaviour only, and they confirm that judgement. The ticket needs no more than its level, so no Level line is raised.

## Judged criteria (final mode)
none

Verdict: approve
