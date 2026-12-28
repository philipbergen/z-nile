# Review 001: R0513 (final mode)
Inputs: 9dfbad8c6cf156832ae38c89c4673c4169fe793b (layer finish f93eff869197b583ab396c34e13dc5fe5cbd6dc0 vs origin/main a61030cb3d1286a9ec33377c43c79d4824dfce78; .trackers/z-nile/rafts/active/R0513/R0513.md, check.sh, handoff.md, .trackers/z-nile/issues/active/f0563/f0563.md, check.sh, acceptance/*, guesses.md, decisions.md, harvest.md, review-001.md, refute-001.md, taste.md, z-nile/README.md)

### F1 [high] `ApplyIdeaEdit` rewrites the H1 line even when `title:` is unchanged, causing `ValidatePublishIdeaDoc` to reject edits to every backlog ticket whose H1 differs from its frontmatter `title:`
Where: z-nile/go/internal/ideawork/ideawork.go:459-469, z-nile/go/internal/ideawork/ideawork.go:648-655, z-nile/app/live.js:5297-5305
Evidence:
1. `live.js:5297-5305` (`idea-edit-submit`) always includes `title` in the `POST /api/ideas/edit` JSON body (`{ id, hash, title, tributary, problem, solution, nonGoals }`), even when the owner leaves the Title input unchanged and edits only Problem, Solution, Non-goals, or Tributary.
2. `owner.go:130-132` therefore sets `in.HasTitle = true, in.Title = *payload.Title`.
3. `ApplyIdeaEdit` (`ideawork.go:459-469`) unconditionally rewrites the `# <id>: ...` H1 line to `# <id>: <nextTitle>` whenever `in.HasTitle` is true—even when `nextTitle == p.frontMap["title"]`.
4. `ValidatePublishIdeaDoc` (`ideawork.go:648-655`) computes `titleChanged := before.frontMap["title"] != after.frontMap["title"]`. When `title:` did not change, `titleChanged` is `false`, so `else if bHead != aHead` triggers and rejects the publish with `"idea edit altered header text without changing title"` (HTTP 400).
5. 17 of 166 real backlog tickets in `.trackers/z-nile/issues/` have frontmatter `title:` differing from their H1 line (e.g., `f0567` has `title: Optional WebAuthn passkey hardware-touch signing for approvals` vs `# f0567: Webauthn passkey approvals`; `f0755` has `title: Replace God View with Grand Plan tributary view` vs `# f0755: Grand plan view`; `f0563` itself has `title: UI Ideas workspace...` vs `# f0563: Ui ideas...`). None of these tickets can be edited from the God View Sidepane without also altering Title.
Critique: Every backlog ticket whose title was edited or created with `--title` breaks `POST /api/ideas/edit` on non-title edits (including tributary-only edits). The author will be tempted to relax `ValidatePublishIdeaDoc` to allow H1 edits even when `titleChanged == false`, or to omit unchanged `title` only in `live.js`.
Consequences: Relaxing `ValidatePublishIdeaDoc` would weaken the publish guard and allow arbitrary H1 rewrites without changing frontmatter `title:`. Omitting unchanged `title` only in `live.js` leaves direct API/CLI callers of `POST /api/ideas/edit` and `ideawork.ApplyIdeaEdit` broken when passing the full form payload. Guarding the H1 rewrite in `ApplyIdeaEdit` on `nextTitle != p.frontMap["title"]` keeps `ValidatePublishIdeaDoc` strict, fixes both UI and direct callers, and preserves untouched H1 lines on Problem/Solution/Non-goals/Tributary edits.
Recommendation:
1. In `z-nile/go/internal/ideawork/ideawork.go:459-469`, only update frontmatter `title:` and rewrite the H1 line when `nextTitle != strings.TrimSpace(p.frontMap["title"])` (still validating `nextTitle` whenever `in.HasTitle` is true).
2. Add a unit test in `z-nile/go/internal/ideawork/ideawork_test.go` with a ticket whose frontmatter `title:` differs from its `# <id>: ...` H1 line, verifying that calling `ApplyIdeaEdit` with `HasTitle: true` (same `Title`) and a Problem or Tributary edit preserves the existing H1 verbatim and passes `ValidatePublishIdeaDoc`, while changing `Title` updates both frontmatter and H1 and passes `ValidatePublishIdeaDoc`.
Erred: zz-execute
Upstream: none

### F2 [high] God View `+ Idea` and `Edit idea` expose synthetic `"unsorted"` in the Tributary picker and pre-select it on unsorted ideas, causing `POST /api/ideas` and `POST /api/ideas/edit` to fail with HTTP 400
Where: z-nile/app/live.js:4529-4540, z-nile/app/live.js:4559, z-nile/app/live.js:5253, z-nile/app/live.js:5310, z-nile/go/internal/trackerindex/webviews.go:550,633-637
Evidence:
1. `trackerindex/webviews.go:550, 633-637` emits a synthetic theme row `{ id: "unsorted", project: "<proj>", ... }` in `/api/themes` whenever any open item in a project lacks a defined tributary, and `trackerindex/itemview.go:177` (`definedTributaryOf`) returns `"tributary": "unsorted"` in `/api/item/<id>` for every open ticket with empty `tributary:`.
2. `live.js:4529-4540` (`themeNamesForProject`) filters out `"earlier-work"` (`th.id === "earlier-work"`) but does NOT filter out `"unsorted"`.
3. Consequently: (a) in `+ Idea`, `"unsorted"` appears as a selectable Tributary option; choosing it sends `{"tributary":"unsorted",...}` to `POST /api/ideas`, which fails with `HTTP 400: new: unknown tributary "unsorted" in .trackers/.../tributaries.toml`; (b) in the Item Sidepane for ANY unsorted backlog idea (including any idea just created with `(default)` tributary via `+ Idea`), `renderOwnerIdeaSection` (`live.js:4559`) and `idea-edit-open` (`live.js:5253`) set `draft.tributary = _str(it.tributary)` (`"unsorted"`), which matches `<option value="unsorted" selected>unsorted</option>`. Clicking `Save idea` sends `{"tributary":"unsorted",...}` to `POST /api/ideas/edit`, which always fails with `HTTP 400: unknown tributary "unsorted"` (`owner.go:79-98`).
Critique: Any idea created with `(default)` tributary cannot be edited from the Sidepane without manually switching Tributary away from the bogus `"unsorted"` option, and `+ Idea` presents a guaranteed-failing `"unsorted"` option. The author will be tempted to skip `"unsorted"` only in `themeNamesForProject`.
Consequences: Skipping `"unsorted"` in `themeNamesForProject` alone leaves `draft.tributary` initialized to `"unsorted"` when `it.tributary === "unsorted"` (so fallback paths when `trEl` is absent or before a `change` event still send `"unsorted"`). Normalizing synthetic values (`"unsorted"` and `"earlier-work"`) to `""` when initializing `draft.tributary` ensures the `<option value="">(default)</option>` option is selected and submitted as `""` (valid in `validateTributaryAtSnap`, keeping `tributary:` empty), while setting `it.tributary = tributary || "unsorted"` on `200 OK` keeps the Sidepane header chip consistent with `itemview.go`.
Recommendation:
1. In `z-nile/app/live.js:4535` (`themeNamesForProject`), exclude both `"earlier-work"` and `"unsorted"` (`if (!th || !th.id || th.id === "earlier-work" || th.id === "unsorted") continue;`).
2. Add a small helper `editableTributary(t)` returning `""` for `""`, `"unsorted"`, and `"earlier-work"`, and use it when initializing `draft.tributary` in `renderOwnerIdeaSection` (`live.js:4559`), `idea-edit-open` (`live.js:5253`), and the `input`/`change` draft fallback (`live.js:5480, 5562`); on `POST /api/ideas/edit` `200 OK` (`live.js:5310`), set `it.tributary = tributary || "unsorted"`.
3. Add a Node test in `z-nile/tests/tooling/app-live.node.js` seeding `/api/themes` with `{ id: "unsorted", project: "z-nile" }` and an unsorted item (`tributary: "unsorted"`), verifying `"unsorted"` never appears in `+ Idea` or `Edit idea` `<select>` options and saving an edit to an unsorted idea posts `tributary: ""` rather than `"unsorted"`.
Erred: zz-execute
Upstream: none

### F3 [high] `CaptureScope` allows `M`/`D` on `idea-{review,refute}-NNN.md` for `idea: queued` tickets without transitioning to `idea: challenged`, enabling deletion of `idea-review-001.md` and `IsCaptured` bypass
Where: z-nile/go/internal/cmd/land/scope.go:172-177, z-nile/go/internal/cmd/land/scope.go:328-334
Evidence:
1. `CaptureScope` (`land/scope.go:172-177`) allows any `A`/`M` (within round limit) or `D` on `idea-{review,refute}-NNN.md` whenever `s.isQueued(m[1], root)` is true, requiring only that `<id>.md` also appears in `s.captured`.
2. `s.document` (`land/scope.go:328-334`) runs `s.HasFreshHeadIdeaReview` ONLY inside `if k == "idea" && after == "challenged"`.
3. Concrete failing scenario: On a previously captured idea `f0042` that was re-queued (`idea: queued` on `origin/main` with existing `idea-review-001.md`), a capture commit edits `f0042.md` (changing only `## Problem`, leaving `idea: queued` unchanged) and deletes `idea-review-001.md` (`D`) or overwrites it (`M`) without a valid `Basis:`. Line 172 accepts `D`/`M` as a companion to `f0042.md`; line 328 never executes because `idea:` did not change; `CaptureScope` returns `""` (allowed). Once `idea-review-001.md` is deleted while `idea: queued`, `ideawork.IsCaptured("queued", false)` flips from `true` to `false`, dropping the `scopeDecision` guard on a previously captured ticket.
Critique: Widening `CaptureScope` for queued re-challenge must not allow deleting or tampering with review files outside a verified `idea: queued` -> `idea: challenged` maturation commit. The author will be tempted to disallow only `D` on `idea-review-001.md`.
Consequences: Disallowing only `D` on `idea-review-001.md` still permits `M` on `idea-review-001.md` or `D` on `idea-refute-001.md` while keeping `idea: queued`, bypassing `HasFreshHeadIdeaReview`. Requiring every queued-idea `ideaFileRe` companion (`A`/`M`/`D`) to belong to an issue whose document actually transitioned `idea: queued` -> `idea: challenged` (and thus passed `HasFreshHeadIdeaReview`) closes every bypass uniformly for both worktree `land` and staged `land --capture`.
Recommendation:
1. In `z-nile/go/internal/cmd/land/scope.go`, track `matured map[string]bool` on `scope`, set `s.matured[id] = true` in `s.document` when `s.isQueued(id, root)` transitions `idea:` to `"challenged"` and passes `HasFreshHeadIdeaReview`, and mark queued-idea `ideaFileRe` companions (`scope.go:172-177`) as requiring `s.matured[c.id]` (refusing otherwise with a message naming `idea: queued` -> `idea: challenged`).
2. Add negative cases in `z-nile/go/internal/cmd/land/land_test.go` (`TestQueuedIdeaRechallengeScope`) verifying `CaptureScope` refuses `M <id>.md` (keeping `idea: queued`) + `D idea-review-001.md` and refuses `M <id>.md` (keeping `idea: queued`) + `M idea-review-001.md`.
Lesson: zz-arch/widened-publish-rules-pin-their-refusals
Erred: zz-execute
Upstream: none

### F4 [medium] `ideawork.sectionRange` is not fence-aware, corrupting `ApplyIdeaEdit` on tickets whose Problem/Solution/Non-goals contain fenced `## ` headings
Where: z-nile/go/internal/ideawork/ideawork.go:270-287, z-nile/go/internal/ideawork/ideawork.go:297-318
Evidence:
1. `splitSectionsForGuard` (`ideawork.go:541-587`) tracks ```` ``` ```` / `~~~` code fences so `## ` inside fenced blocks does not split sections, and `ideawork_test.go:274-281` verifies `ValidatePublishIdeaDoc` on `fencedBase` containing ```` ```md\n## Open to the human\nexample\n``` ```` inside `## Solution`.
2. However, `sectionRange` (`ideawork.go:270-287`, used by `sectionBodyText`, `replaceSectionBody`, `ScopeChanged`, `ApplyIdeaEdit`, and `PreserveScopeDecisions`) searches raw `strings.Index(hay, "\n## "+heading+"\n")` and `strings.Index(rest, "\n## ")` without tracking fences.
3. Calling `ApplyIdeaEdit` on `fencedBase` to replace `Solution` stops at the fenced `## Open to the human`, leaves `## Open to the human\nexample\n```` orphaned after the new Solution with an unmatched closing fence, and fails `ValidatePublishIdeaDoc` with a duplicate section error (and if `## Problem` contains a fenced `## Solution`, `sectionRange(body, "Solution")` edits inside `## Problem` instead of the real `## Solution`).
Critique: The editor and the publish guard disagree on section boundaries for valid Markdown tickets containing fenced `## ` examples. The author will be tempted to use `strings.Index` only for `## Problem`/`## Solution`/`## Non-goals`.
Consequences: Any non-fence-aware lookup can still match a fenced heading inside an earlier section or truncate before a fenced `## ` line. Making `sectionRange` walk lines with the exact same ```` ``` ```` / `~~~` fence rule as `splitSectionsForGuard` (tracking byte offsets) makes reading, scope comparison, section replacement, scope preservation, and publish validation use one consistent grammar.
Recommendation:
1. Rewrite `sectionRange` in `z-nile/go/internal/ideawork/ideawork.go:270-287` to scan lines with ```` ``` ```` / `~~~` fence tracking (matching `splitSectionsForGuard`) and return exact byte offsets `(start, end, found)` of the unfenced `## <heading>` section.
2. Add a round-trip test in `z-nile/go/internal/ideawork/ideawork_test.go` calling `ApplyIdeaEdit` + `ValidatePublishIdeaDoc` on a ticket whose `## Solution` contains a fenced `## Open to the human` block and whose `## Problem` contains a fenced `## Solution` block.
Erred: zz-execute
Upstream: none

### F5 [medium] Staged `--mature` prints an unlandable `zn land --capture <id>` hint, and fanout `defaultStageProbe` skips `--mature` if a capture stage already holds a pre-existing `idea-review-001.md`
Where: z-nile/go/internal/cmd/idea/cmd.go:481-484, z-nile/go/internal/cmd/work/fanout_run.go:88-115
Evidence:
1. When `./zn idea <id> --mature` runs from the main checkout (or with `--stage`), `cmd.go:481-484` prints `written in its stage: land them with zn land --capture <id> before zn status <id> preparing`. Running that exact command leaves `s.message` at `"tracker: capture <id>"` (`land/staged.go:64-66`), which `QueuedIdeaSubjectRefusal` (`staged.go:225`) immediately refuses (`got "tracker: capture <id>"`).
2. In `work/fanout_run.go:88-115`, `defaultStageProbe` checks only `guardutil.IsFile(revPath)` (`idea-review-001.md` exists in the stage). When a previously challenged idea is re-queued (`idea: queued`) and a capture stage already exists (e.g., opened with `zn stage <id> --kind capture` or left from an interrupted run before `--mature` finished), `plumbing.EnsureStage` copies `origin/main`'s old `idea-review-001.md` into the stage; `executeFanoutTask` sees `exists && hasRev == true`, skips `zn idea <id> --mature`, and fails `zn land --capture <id> -m "tracker: new <id>"` on the `Basis:` guard.
Critique: Following the command's own printed instruction fails immediately, and fanout cannot self-recover an interrupted staged re-challenge. The author will be tempted to default `staged.go:64` to `"tracker: new <id>"` for all capture stages.
Consequences: Changing `staged.go:64` for all captures would silently alter commit subjects for non-queued captures and weaken `QueuedIdeaSubjectRefusal`. Fixing the printed hint in `cmd/idea/cmd.go:481-484` when `s.mature` is true keeps `staged.go` strict and explicit. In `fanout_run.go`, checking that the staged `<id>.md` has `idea: challenged` and staged `idea-review-001.md` has a non-empty `Basis:` (or not skipping `--mature` solely on file existence) prevents skipping maturation on a pre-existing review file while preserving resume-without-re-running when maturation actually completed.
Recommendation:
1. In `z-nile/go/internal/cmd/idea/cmd.go:481-484`, when `s.staged && s.mature`, print `zn land --capture %s -m "tracker: new %s <title>"`.
2. In `z-nile/go/internal/cmd/work/fanout_run.go:88-115`, for `--mature` tasks, only treat a pre-existing capture stage as already matured if its staged `<id>.md` already has `idea: challenged` and its staged `idea-review-001.md` has a valid `Basis:` matching `ideawork.BasisDigest` of the stage's base `<id>.md` (or always run `zn idea <id> --mature` when `idea:` in the stage is still `queued`).
3. Add a unit test in `z-nile/go/internal/cmd/work/fanout_test.go` verifying `executeFanoutTask` on a queued re-challenge task still runs `zn idea <id> --mature` when a pre-existing stage only carries an unmatured/stale review file.
Erred: zz-execute
Upstream: none

### F6 [medium] Missing unit test coverage in `internal/trackerindex` and `internal/cmd/idea` for new index fields and owner CLI exit-code mapping
Where: z-nile/go/internal/trackerindex/index.go:994-1010, z-nile/go/internal/trackerindex/itemview.go:109-112, z-nile/go/internal/cmd/idea/owner.go:100-377
Evidence:
1. `z-nile/go/internal/trackerindex/` has zero unit tests asserting the new `DocHash`, `Captured`, `IdeaStage`, `/api/units` (`idea`/`idea_stage`, omitted on closed/done/active), `/api/item/<id>` (`idea`/`idea_stage`/`captured`/`doc_hash`), or multi-round `idea-review-002.md` / `idea-refute-002.md` indexing (also requested in `review-001.md` F6 and not added in `refute-001.md`).
2. `z-nile/go/internal/cmd/idea/` has zero unit tests covering `owner.go` (377 lines): `runOwnerEdit` / `runOwnerChallenge` exit code `3` (HTTP 409 on `ErrStateConflict`, closed/ready/active/stale hash) vs exit code `2` (HTTP 400 on missing `scopeDecision`, unknown tributary, bad JSON), `refuseOwnerAgent` (`ZN_DISPATCH`, `ZN_APPROVE_SESSION`, `CLAUDECODE`), and `ReviewTextWithBasis` + `workprofile.StampReview` compatibility.
Critique: Leaving a 377-line owner mutation adapter and the `trackerindex` wire schema tested only indirectly by one coarse end-to-end test (`AC2`) makes boundary regressions easy to miss in fast package tests. The author will be tempted to add only happy-path tests.
Consequences: Pair each refusal (`exitCode = 2`, `exitCode = 3`, agent env refusal, non-backlog omission in `/api/units`) with its matching accepted case so off-by-one status mapping and schema regressions fail immediately in `go test`.
Recommendation:
1. Add parallel unit tests in `z-nile/go/internal/trackerindex/` covering `DocHash`, `Captured` (including legacy empty `idea:` and multi-round `idea-review-002.md` without `001`), `IdeaStage` (`queued`/`unchallenged`/`needs-ruling`/`challenged`/`in-design`), `/api/units` backlog-only emission, and `/api/item/<id>` multi-round `idea-{review,refute}-002.md` rendering.
2. Add parallel unit tests in `z-nile/go/internal/cmd/idea/` covering `ReviewTextWithBasis` (with and without `workprofile.StampReview`), `refuseOwnerAgent`, and `runOwnerEdit`/`runOwnerChallenge` exit code 2 vs 3 mapping across state conflicts (`closed`, `design: ready`) and input errors (`missing scopeDecision`, `unknown tributary`, `invalid --hash`).
Lesson: zz-test/guard-needs-its-own-case
Erred: zz-test
Upstream: zz-execute

## Judged criteria (final mode)
none (`f0563.md` has `### Judged: none`).

## Verification notes
- `trace.md` filled for `Commit: f93eff869197b583ab396c34e13dc5fe5cbd6dc0` and verified via `./zn trace R0513 --check --file ...`: zero claim, citation, or source-file gaps; the only pre-commit message was `row Commit, commit: table is stale (commit 9dfbad8c6cf1 added to R0513/1/f0563 before trace.md)` because no `trace-001.md` commit sits atop `9dfbad8c6cf1` yet (the in-tree `trace.md` is still the pre-`refute-001` skeleton from `02a7c9a770`) until the dispatcher commits `trace-001.md`.
- Sequestration diff (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...`): only `A .trackers/z-nile/issues/active/f0563/acceptance/watch.txt` (generated by `./zn finish`); zero edits to `check.sh` or acceptance specs.
- `Overrides:`: `z-nile/tests/acceptance/f0482/app-owner-ui.node.js (c0778)` and `z-nile/tests/acceptance/f0630/godview.test.mjs (c0778)`; `c0778` is in `done/` and this branch modifies zero promoted specs.
- Direct tests run in this session (outer macOS sandbox prevented nested `sandbox-exec` in `pickman_signal_jail`, so `f0563/check.sh` AC1/AC2/AC4 and `repoguards TestSignalJail` refused to start under `signal-jail`; underlying suites were verified directly):
  - `go test -count=1` across all 13 touched Go packages (`ideawork`, `publish`, `boundcmd`, `web`, `livecmd`, `trackerindex`, `newcmd`, `idea`, `land`, `trace`, `work`, `livefacts`, `board`): PASS.
  - `go run ./cmd/sigguard .`, `go test -count=1 ./internal/modtest ./internal/znguards`: PASS.
  - `TestAC1_IdeaWorkPureRulesAndGoHygiene` (28.89s), `TestAC2_IdeasMaturationAndOwnerRoutes` (5.81s), `AC3` (`godview-ideas.test.mjs`, via `./zn check f0563`), `AC4` (`TestLiveSpecsWatchEveryGoSource`, 1.01s): PASS.
  - `app-live.node.js`, `app-surfaces.node.js`, `app-links.node.js`, `app-owner-ui.node.js`: PASS.
  - `./zn watch-check`, `./zn reach-check`, `./zn promote-check R0513`, `./zn skills --check`, `./zn explain f0563`, `diff -u z-nile/skills/z-work/SKILL.md z-nile/go/internal/cmd/work/z-work.md`: PASS.
- Design mode audit of `f0563`'s reworked God View design (`G7`/`G8`): Scope decisions (`2026-12-09`, `2026-12-15`) match `./zn capture f0563`; `taste.md` (Go stdlib, single God View, zero purple, philip-bergen.com AA contrast, offline/fast) and `z-nile/README.md` Avoid list respected; `origin/main:z-nile/settings.toml` suspends `mutants` and `lessons_harvest`; no `Level:` raise needed (`f0563` is already `risk: risky`).
- Repository safety, bounded commands, ruling lines (`f0453`), and code simplification checked across the full diff with no additional findings.

Verdict: changes
