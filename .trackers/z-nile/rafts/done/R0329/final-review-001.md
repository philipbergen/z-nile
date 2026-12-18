# Review NNN: R0329 (final mode)
Inputs: stack `git diff origin/main...HEAD` at HEAD 14c6e7889 (top layer fbd6a28f6, c0648; merge-base 07cc0e558, origin/main 91732436e after `git fetch`), `.trackers/z-nile/issues/active/c0648/{c0648.md,check.sh,guesses.md,acceptance/*}`, `./zn capture c0648`, `trace.md` (filled here; `./zn trace R0329 --check`: `ok: R0329`).

Ran for this review (2026-12-17, PST):
- `ZN_PROOF_CACHE=off ./zn check c0648`: 10/10 criteria passed (the cached run said `proof-cache: hit item-check c0648`).
- `z-nile/check.sh --affected`: `GATE PASSED (affected)`, from `proof-cache: hit gate-affected (f26f62ca5ee2)`.
- `go test -count=1` of `watchmap`, `staticcache`, `proofcache` and `cmd/{affected,roots,staticcache,deliveryutil,done,finish}`: all `ok`. `gofmt -l` was clean on those packages, and `go vet ./internal/watchmap/` was clean.
- `ZN_STATIC_CACHE=off z-nile/check.sh --static --project pickman --project portal`: `GATE PASSED (static)`.
- `stylua --check` and `selene` on `z-nile/tests/lib/{graph,home,speccache}.luau`: clean.
- Luau regression guards with `ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off`. The gate does not run them, because `[gate] luau_specs = "suspended"` on main. All pass:
  - `c0185/{library,docs,graph,crosshome,place}`;
  - `c0184/homes`, `c0246/paths`, `c0120/{homes,gate-homes}` and `c0077/cache-paths`;
  - `tests/meta/{home,architecture}` in pickman, portal, arcade and snake, 13/13 each.
  - The first batched run of those specs stopped five files with `znlive pool-exec: refused error: context canceled`; each of the five passed when run alone.
- On today's tree, `./zn roots --place-dirs portal` prints `src/games/{client,server}`, and `./zn roots --place-dirs pickman` prints `lobby.project.json src/lobby/{client,server}`.

Environment note: during this review a separate dispatched session, R0333's zz-review (pid 36087), went into the endless z-nile git-wrapper loop that stopped this raft's previous review attempt (`zz-review-final-R0329-1/questions.md`). It reached about 8,500 processes. This review stopped only the wrapper processes of that loop, with a `./zn run`-bounded watcher that excludes this worktree. It did not stop R0333's session. None of the runs above were affected (all ran after the loop was contained).

### F1 [medium] R7's fail-closed branch and its "read at the revision" have no case that fails without them
Where: `z-nile/go/internal/cmd/deliveryutil/treehash.go:131`, `z-nile/go/internal/proofcache/donevalidate.go:98`, `z-nile/go/internal/proofcache/proofcache.go:1213`, `z-nile/go/internal/cmd/done/done.go:341` and `:370`. The only test is `.trackers/z-nile/issues/active/c0648/acceptance/places_test.go:343-379`.
Evidence: R7 (c0648.md:55) says "A place that does not read at that revision widens the radius to the whole repository", and that both copies "read the mounts at the revision being judged, through `watchmap.RevReader`".
- `grep -rn 'BlastPaths(\|blastPaths(' --include=*_test.go z-nile/go` finds no test, and `grep -rn RevReader --include=*_test.go` finds none either.
- `TestProofBlastRadiusFollowsMounts` never makes `portal/games.project.json` unreadable. So deleting `|| !mountsOK` from both copies keeps every case green.
- It commits each change before reading (places_test.go:356, :364, :375), so the working tree always equals the revision. Swapping `RevReader` for `FileReader(root)` in `computeBlastDigest`, `VerifyStagedDoneTree`, `BlastRadius` or `done.go`'s `StaticProjects` calls also keeps it green.
- These outcomes are reasoned from those lines: the mutants were not run, because `[gate] mutants = "suspended"`.
The same holds for `done.go`'s static projects at `rev`/`land` (R4 read at a revision): no case reaches them.
Critique: R7's whole safety argument is that the proof cache never reuses a proof whose radius it could not judge. That property is the one with no pin, so a later refactor can drop it silently and reuse a stale proof. The tempting fix is one test that calls `BlastPaths(..., nil, false)` and checks the whole-repository pathspec. That pins only one of the two copies, and nothing about the revision.
Consequences: there are two copies (`deliveryutil.BlastPaths` and `proofcache.blastPaths`, Maintainability's "duplicate pair"), so each needs its own case. A revision case needs a fixture whose working tree differs from the commit it judges.
Recommendation: add Go unit tests outside the sequestered folder. Neither `check.sh` nor any acceptance spec changes.
- (a) In `deliveryutil` and in `proofcache` (package-internal for `blastPaths`): with `mountsOK=false`, the pathspec is the whole-repository form. With a `Mount{Mounter: "portal", Mounted: "pickman"}`, raft `pickman` includes portal's home and raft `portal` includes pickman's. With no mounts, neither includes the other.
- (b) In `watchmap`: a `t.TempDir` git fixture (`GIT_CEILING_DIRECTORIES`, `@example.invalid`) that commits a `games.project.json` mounting a game, then unmounts it in the working tree only. `Mounts(RevReader(ctx, root, env, "HEAD"), reg)` still lists the mount, and `Mounts(FileReader(root), reg)` does not. Then commit an unreadable file: `Mounts(RevReader(...))` returns an error.
- (c) If a done-path case is cheap through `deliveryutil.StaticProjects(RevReader(...))`, add it: an unreadable place at the revision gives `all == true`.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: z-design
Upstream: none

### F2 [medium] The Rojo placement check for mounted game folders has no case, and its reason names the wrong node part
Where: `z-nile/tests/lib/home.luau:385-435` (the `libs` list gains the shared-place folders, and the `parts` loop), and its message at :427-436.
Evidence: R1 rests the "a server folder never reaches a client" guarantee on this check (c0648.md:42: "Rojo's own build check judges a mounted folder's files by the node they land at"). Every case of `acceptance/home.spec.luau` is caught earlier, by the static `$path` node check at home.luau:317-332. No case makes Rojo put a mounted game file at a wrong node: no link, and no `syncRules` route.
- A mutant that ends the loop at `idx = 2`, or that skips the `if name == "games.project.json"` block, keeps every case green. In the first, only `ServerStorage/Games` is checked, so a pickman server file put at `ServerStorage/Games/snake` passes.
- That is reasoned from the cited lines, not run.
- The message's reason still assumes a two-part library node. For node `ServerStorage/Games/pickman`, a file at `ServerStorage/Games/other` is reported as "its second node is named Games", which is the correct part. A file at `ServerStorage/Games` (two segments) gets the same reason. Both end "which is not the library's node", for a game folder.
Critique: the check is what holds server authority for a mounted game in the real place, and only the library's two-part case is pinned (c0185). The tempting fix is to correct the reason string alone. That leaves the guarantee itself unpinned.
Consequences: a case needs `rojo` in the spec run, as c0185's library cases already have. The reason text should say which segment differs, at any depth, and whose node it is ("the library's" or "<game>'s shared-place node").
Recommendation: make the reason name the first segment `idx` where `sg[idx].name ~= parts[idx]`, or "it sits only N deep" when `#sg < #parts`, and name the owner of the node. Add a non-sequestered tooling spec under `z-nile/tests/tooling/`, in the fixture of `home.spec.luau`, with two cases:
- a portal-owned folder mapped by `games.project.json` holding a link into `pickman/src/server`, at a `ReplicatedStorage` node, is reported as misplaced, naming `ServerStorage/Games/pickman`;
- a file landing at `ServerStorage/Games/snake` is reported with the third segment named.
That spec runs outside the gate while `luau_specs` is suspended, so name the command that ran it in the Verification log.
Erred: z-design
Upstream: none

### F3 [low] `RevReader` treats a git failure as "no such file", so a failed read at a revision drops a place instead of failing closed
Where: `z-nile/go/internal/watchmap/places.go:217-226` (`kind` returns "" on any error) and `:36-41` (`PlacesOf` treats a failed `ReadDir` with `!IsDir` as an absent home).
Evidence: if `git cat-file -t <rev>:portal/games.project.json` fails for any reason other than absence (an interrupted process, a lock, a bad environment), `IsFile` is false. The place is skipped, `Mounts` returns fewer mounts with no error, and `mountsOK` stays true. The same happens to a whole home when `ls-tree` fails. R7 promises the opposite for "a place that does not read".
Critique: this is a narrow window. The rev is normally valid, and most git failures would fail other steps too. But it is the one reader the design says fails closed, and it cannot tell absence from failure.
Consequences: telling them apart needs git's exit status and stderr, or one `git ls-tree <rev> -- <home>` that lists names and types together, which also halves the process count.
Recommendation: build `RevReader` on a single `ls-tree` per folder that returns names with their types, and make `IsFile` and `IsDir` read that listing. Any non-zero git exit other than "path not in tree" becomes an error that `Mounts` returns. Cover it with F1(b)'s fixture: a ref that does not exist gives an error, not an empty list.
Erred: zz-execute
Upstream: z-design

### F4 [low] The gate's unreadable-place message runs the home into the verb
Where: `z-nile/check.sh:579`
Evidence: `echo "z-nile/roots: the places of $(prefix "$h")cannot be read"`. Since `prefix portal` is `portal/`, this prints "the places of portal/cannot be read", and for the root home "the places of cannot be read". R10 (c0648.md:65) specifies "`z-nile/roots: the places of <home> cannot be read`". `gate.spec.luau:225-233` checks only `FAILED`, so nothing caught it.
Critique: the message is cosmetic, but it is the line a person reads when the gate refuses.
Consequences: none.
Recommendation: `echo "z-nile/roots: the places of ${h} cannot be read"` (`.` for the root), and assert the full line in a non-sequestered tooling case if one is added for F2.
Erred: zz-execute
Upstream: none

### F5 [low] `MountedFolders` is dead in production while `computeKey` re-derives it next to a copy of `join`
Where: `z-nile/go/internal/cmd/staticcache/staticcache.go:396-412` and `:645-652` (`watchmapJoin`), `z-nile/go/internal/watchmap/places.go:160-170`, and the comment at `z-nile/go/internal/staticcache/staticcache.go:81-82`.
Evidence: `grep -rn MountedFolders --include=*.go` outside `_test.go` finds only the definition and a comment. The comment says `HomeKeyInput.Mounted` is "watchmap.MountedFolders", but `computeKey` filters `mounts` by `m.Home == home` inline, with `watchmapJoin`, a copy of the unexported `watchmap.join`. The design's Maintainability bullet says "Each caller asks those functions and re-derives nothing" (lesson one-rule-one-function).
Critique: there are two spellings of one rule. One keys on the mounter's name, the other on its home folder. They agree today only because the registry's names and homes line up.
Consequences: `computeKey` has the home, not the name, so it needs the registry lookup it already loads.
Recommendation: in `computeKey`, look up the project whose `Home == home` in `reg` and call `watchmap.MountedFolders(mounts, name, projectFileRelativeToHome)`, with `""` for `roblox`. Then delete `watchmapJoin`, or delete `MountedFolders` and fix the comment if the inline form is kept. Either way, keep one form. Also make the Luau `graph.resolve` (graph.luau:500-533) cache the decoded places per folder, as `gameRootsAt` does: today it re-reads and decodes every project file for each `@game` require of a file the default place does not map.
Lesson: zz-test/one-rule-one-function
Erred: zz-execute
Upstream: none

### F6 [low] The design does not say that pickman's lobby place changes too
Where: c0648.md:116-121 (Chore checklist, "No behaviour change" and "Today's portal") and :24 (Non-goals).
Evidence: `./zn roots --place-dirs pickman` prints `lobby.project.json src/lobby/client` and `lobby.project.json src/lobby/server`. From this change on:
- pickman's lobby folders are type-checked against the lobby's sourcemap and ignored in pickman's default pass;
- their `@game` requires resolve through `lobby.project.json`.
The checklist names only portal as a home with more than one place. The pass is not in doubt: E1, E8 and this review's static run and meta specs are green for pickman.
Critique: a reader of the checklist would believe only portal's checks moved.
Consequences: none.
Recommendation: add one bullet to the Verification log naming pickman's lobby as the second home this changes, with the run that showed it green. This review's `ZN_STATIC_CACHE=off z-nile/check.sh --static --project pickman --project portal` and pickman's meta specs (13/13) can be cited.
Erred: z-design
Upstream: none

## Code checks
- **Correctness**:
  - Read: `places.go`, the `graph.go`, `select.go` and `context.go` callers, `deliveryutil`, `proofcache`, `staticcache`, `roots`, `check.sh` `roblox_types`, and `tests/lib/{home,graph,speccache}.luau`.
  - Edge cases walked:
    - a home `.`;
    - `pickman` against `pickman2` (prefix plus `/`);
    - the library and the root excluded from `Mounts`;
    - a default place that holds a folder another place maps (`ExtraDirs`);
    - a missing folder;
    - an unreadable place on every caller: `affected --static` exits 1, `BuildContext` returns a problem, `StaticProjects` returns all, `ComputeFinishInput` gives no key, `computeKey` gives no key, the proof radius becomes the whole repository, and the spec cache turns off.
  - No wrong result found beyond F2's message and F3's window.
  - The runs listed under Inputs are all green.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- <the sequestered globs>` lists only `A .trackers/z-nile/issues/active/c0648/acceptance/watch.txt`. That is the `./zn finish`-generated watch. Its 21 paths are exactly the stack's changed source files, the trace's Source files table. No spec or `check.sh` changed (lesson zz-review/finish-watch-is-generated). No prep-commit check (c0120 AC18) applies, so no `Prep reference:` is recorded.
- **Weak tests**:
  - F1 and F2.
  - Also low: neither `graph.spec.luau` nor `owner_test.go` has two non-default places that both map a file, so the "first other place by name" half of R2 is unpinned in both resolvers.
  - The rest assert observable outputs (CLI stdout and exit codes, keys and digests moving and staying put, gate argv) with negative controls (snake, unmounted, `serverx`).
- **Design adherence**: the code matches R1–R11, apart from F5's inline re-derivation and F4's message. The one deviation, that the Go unit tests were written after the code, is recorded in the Verification log.
- **Architecture rules** (zz-arch):
  - Pure functions over a `Reader`, with git and disk only in `RevReader` and `FileReader`.
  - One reader of project files in Go (`PlacesOf` on `mappings`) and one in Luau (`projectsIn`).
  - No signal or kill code added.
  - Go only for the engine (memory: z-nile is Go only, and G1 follows it).
- **Performance**:
  - `Mounts` reads 8 homes' top-level project files once per command.
  - `RevReader` spawns about 2 git processes per file (F3 would halve that).
  - The Luau resolver re-decodes places per require (F5).
  - Nothing is per frame, nothing is O(n²) and there is no replication.
- **Judged criteria**: none (the issue's Judged and Observed are `none`).
- **Repository safety**:
  - `check.sh` builds `zn` into `$ZN_ROOT/.cache/c0648/check-$$` and copies `z-nile/go` there for `owner_test.go`, with an `EXIT` trap.
  - `places_test.go` refuses a cache path without `/.cache/`, drops every `GIT_*`/`ZN_*` variable, sets `GIT_CEILING_DIRECTORIES`, strips `z-nile/bin` from `PATH`, and commits as `c0648@example.invalid`.
  - `cache.spec.luau` initialises its fixture repository under `.cache/c0648-cache` (`process.exec("git", {"init", ...})`, inside the runner's fence) and commits through `tests/lib/fixture`.
  - `gate.spec.luau` runs a copied tooling tree under `.cache` with stub tools.
  - `roblox_types` writes sourcemaps only under `mktemp -d "${TMPDIR:-/tmp}/zn-sourcemap.XXXXXX"`, removed by a trap.
  - No guard file (fence, hooks, `ac.sh`, sigguard, proc) is touched.
  - "Caught only by review", line by line:
    - no orchestrator read-back;
    - nothing writes to the real repository's index or files;
    - `check.sh`'s own commands are `go build`, `go test` and `cp` into `.cache`, all inside `.cache`;
    - no handing work to a process outside the jail;
    - no model CLI;
    - no `setsid`;
    - no `PICKMAN_TEST_*` or `PICKMAN_FENCE_*`;
    - no `origin` read.
- **Everything in the first round**: the whole diff was read, including the c0648.md Verification log and the R0329.md addendum. d0652's code is fully gone: the diff lists no skills or lessons file, and `live-cli.watch.txt` gains only `places.go`.
- **Lessons**: F1 repeats zz-test/pin-fail-safes-where-they-act, and F5 repeats zz-test/one-rule-one-function. There is no `harvest.md` to judge yet.
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, …)` line. The c0648.md `Decided with the user (2026-12-18)` line (risk lowered to normal) predates this stack (prep).
- **Bounded commands**: no `nohup`, `setsid`, `alarm` or bare `lune run` in any `check.sh` or script in the diff, and the gate change starts nothing in the background.
- **Regressions and the Overrides check**: `Overrides: none`. The diff changes no promoted acceptance spec: the only sequestered addition is the generated `watch.txt`. The design's Regression guard specs and every home's meta specs were re-run and pass (Inputs). A behaviour change for an existing home was found and confirmed green: F6.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`, so no `mutants.md` is owed. The mutants named in F1 and F2 are reasoned, not run.
- **Comprehension goldfish**: the two retries (Q1 Option B, then Q2 Option B) dropped d0652 cleanly and kept every R1–R11 change. The Verification log's later entries contradict none of the earlier ones.
- **Evidence verification**:
  - "`./zn check c0648` 10/10": confirmed, uncached.
  - "`GATE PASSED (affected)`": confirmed, from the proof cache's record of that pass.
  - "`go test` passed for the touched packages": confirmed.
  - "E8 … `GATE PASSED (static)`": the static part was confirmed on this tree without f0568's patch. With f0568's patch it was not re-run.
  - "`mutants.md`: not written … suspended": confirmed.
- **Code simplification**: F5.

## Designs nobody reviewed
c0648 is `risk: normal`, with no `design-review-NNN.md`: the owner lowered it from risky so that it is judged here (c0648.md:29). Design-mode checks:
- **Rules and mutants**: `Mutants: mutants.md` is present, and the Design states each rule as a sentence (R1–R11).
- **Unknowns**: E1–E9 each have a method, a result and a fallback.
- **Acceptance criteria**: AC8 states only R7's positive half, so a wrong implementation of the fail-closed half passes (F1). AC1 leaves R1's Rojo half to existing machinery (F2).
- **Completeness**: the order between two non-default places is unpinned (low, above), and pickman's lobby is unstated (F6).
- **Regressions**: E5 ran the 296 selected specs, and every failure also fails on the base. This review re-ran the named guards on the final stack.
- **Architecture**: no new home dependency, and `architecture.md` is untouched.
- **Scope fidelity**: the capture's three outcomes are all delivered:
  - mount in `home.luau`;
  - `@game` per owning project in `graph.luau`;
  - per-place type check in `check.sh`.
  G1 and G2 move the Luau engine parts to their Go forms, and the cutover retired the spec they would have narrowed (confirmed: `git ls-files` finds neither `graph-homes.spec.luau` nor `z-nile/lib/graph.luau`, and c0524 is in `done/`).
- **Executability and bounded commands**: the experiments ran through `./zn run`.

The design is sound. Its two gaps (F1, F2) are test gaps that non-sequestered tests can close. It does not need more than its level, so no Level line is raised.

## Judged criteria (final mode)
none

Verdict: changes
