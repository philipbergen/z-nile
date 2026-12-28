Commit: 2dec08d4e740d50a656d51ec6b3fcb7d90018312
Patch: 565aab42649446e0e9c653303618c199b6b51ee2
# Review 002: f0563 (code mode)
Inputs: e2ca2b5af02e85ba73a9aa22f855f1bbd58e6ea4 (layer commit 2dec08d4e740d50a656d51ec6b3fcb7d90018312 vs origin/main 21d7d8288e89ec6f0348afcd289a520184baa086; review-001.md, refute-001.md, .trackers/z-nile/issues/active/f0563/f0563.md, check.sh, acceptance/*, .trackers/z-nile/rafts/active/R0513/R0513.md)

## Round 2 delta review (answers to review-001.md)

All 6 findings from `review-001.md` (`F1`–`F6`) are verified fixed at `2dec08d4e740d50a656d51ec6b3fcb7d90018312` (`HEAD` `e2ca2b5af02e85ba73a9aa22f855f1bbd58e6ea4`) with no remaining or newly introduced defects in the touched lines:

- **F1 (accepted)**:
  - `z-nile/go/internal/cmd/land/scope.go:165-179, 202-206, 333-339` keeps `kind == "A"` strictly for non-queued completing stubs (`!s.isQueued`), adds a dedicated queued-idea branch allowing `put` (with `s.notPlain` and `s.roundAllowed`) and `kind == "D"`, and gates every queued-idea companion on `s.matured[c.id]` (set only when `idea: queued` transitions to `idea: challenged` and passes `HasFreshHeadIdeaReview`).
  - `z-nile/go/internal/cmd/land/staged.go:175-225` wires `IsQueuedIdea`, `HasFreshHeadIdeaReview` (reading `merged` as `HEAD`), and `QueuedIdeaSubjectRefusal` into `stagedLanding.captureScope`.
  - `z-nile/go/internal/cmd/work/fanout.go:554-583` and `z-nile/go/internal/cmd/work/fanout_run.go:88-150` distinguish `isQueuedIdea`, pass `--mature`, check `"idea-challenge"` capability, validate staged `<id>.md` + `Basis:` in `defaultStageProbe`, execute `--mature` when unmatured/stale, and land with `-m "tracker: new <id>"` (verified against `guardutil.NamedIDs`).
  - Verified by `TestQueuedIdeaRechallengeScope` (`land_test.go:602-672`), `TestQueuedIdeaFanoutAndWorkWalk` (`fanout_test.go:903-968`), and `TestDefaultStageProbeQueuedRechallenge` (`fanout_test.go:970-1040`).
- **F2 (accepted)**:
  - `z-nile/go/internal/cmd/work/workwalk.go:476` exempts unrafted `idea: queued` issues from the early `DraftBlock` shortcut (`!(i.Raft == "" && i.IdeaState == "queued")`) while leaving `trackerfmt.IdeaDesignRefusal` strict for `zn status <id> preparing` and keeping `idea: unchallenged` waiting for the person.
  - `z-nile/go/internal/cmd/work/workwalk.go:786-789, 1130-1166` shares `decisionLacks(in, d)` (checking `"idea-challenge"` at `"normal"` when `d.Action == "idea"`) across both `Decide` and `PickTributaryUnit`.
  - Verified by `TestQueuedIdeaFanoutAndWorkWalk` (`fanout_test.go:933-968`).
- **F3 (accepted)**:
  - `z-nile/go/internal/ideawork/ideawork.go:404-416, 514-526` wraps closed, active/done, and non-`draft` rejections in exported `ErrStateConflict`, and `z-nile/go/internal/cmd/idea/owner.go:215-221, 323-329` maps `errors.Is(err, ideawork.ErrStateConflict)` to exit `3` (HTTP `409`) and input/scope validation errors to exit `2` (HTTP `400`).
  - `z-nile/go/internal/ideawork/ideawork.go:270-318, 535-728` uses fence-aware (```` ``` ```` / `~~~`) line scanning in both `sectionRange` and `splitSectionsForGuard`, rejects duplicate section headings in `content`, preserves divergent H1 lines on unchanged-title edits, and enforces identical ordered non-idea sections (including empty sections) in `ValidatePublishIdeaDoc`.
  - `z-nile/go/internal/publish/guard.go:923` excludes `"/retired/"` alongside `"/active/"` and `"/done/"`.
  - Verified by `TestErrStateConflictAndGuardHardening`, `TestApplyIdeaEditUnchangedTitlePreservesH1`, `TestApplyIdeaEditFenceAwareSections` (`ideawork_test.go:244-362`), `TestValidateIdeaDocGuard` (`publish_test.go:434-488`), and `TestRunOwnerEditAndChallengeExitCodes` (`owner_test.go:108-178`).
- **F4 (accepted)**:
  - `z-nile/app/live.js:1767-1786, 1978-1998, 2502` stores `shortHolderOf`/`workerShort` separately and renders `'Maturing now · ' + esc(n.workerShort || n.worker)` without duplicating `· idea`.
  - `z-nile/app/live.js:4529-4542, 4563, 4708, 5257, 5287, 5459-5501, 5541-5572` excludes synthetic `"unsorted"` from `themeNamesForProject`, normalizes via `editableTributary(t)`, updates only `[data-owner-idea-tributary]` on project `change` (preserving typed Title/Description), syncs `OWN.ideaKind`/`ideaTributary`/`ideaTitle` and `OWN.ideaEditDraft` in place on `input`/`change`, and updates `it` (including `data.scopeLine` and `tributary || "unsorted"`) + calls `paintGod(true)` on `200 OK`.
  - Verified by `z-nile/tests/tooling/app-live.node.js:383-505`, `app-surfaces.node.js`, `app-links.node.js`, and `godview-ideas.test.mjs`.
- **F5 (accepted)**:
  - `z-nile/go/internal/cmd/newcmd/newcmd.go:100-120, 482-490, 590-596, 694-706` extracts `validateTributaryText` returning typed `badInputError`, enforces it and writes `tributary:` in both publishing and local (`PICKMAN_PUBLISH=0`) paths, and maps `badInputError` to `ownerErr(2, ...)` (HTTP `400`) under `--owner-idea`.
  - Verified by `TestNewIssueLocalTributaryAndOwnerUnknownTributary` (`newcmd_test.go:259-304`).
- **F6 (accepted)**:
  - Added fast parallel unit tests across all requested packages: `web/actions_test.go` (`TestIdeasEditAndChallengeValidation`), `cmd/livefacts/livefacts_test.go` (`TestUnitFactIdeaAndInputsSig`), `trackerindex/idea_test.go` (`TestIdeaFieldsUnitsAndItemView`), `cmd/idea/owner_test.go` (`TestReviewTextWithBasisAndProfileStamp`, `TestRefuseOwnerAgent`, `TestRunOwnerEditAndChallengeExitCodes`), plus the F1–F5 tests in `cmd/land`, `cmd/work`, `ideawork`, `publish`, `cmd/newcmd`, and `app-live.node.js`.

## Verification notes
- Sequestration diff (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...`): only `A .trackers/z-nile/issues/active/f0563/acceptance/watch.txt` (generated by `./zn finish`); zero edits to `check.sh` or `acceptance/` specs, and all three `check.sh` ID-masked SHA-256 pins match identically.
- `Overrides:` (`f0482/app-owner-ui.node.js`, `f0630/godview.test.mjs`) reference `c0778` (in `done/`), and this branch modifies zero promoted specs.
- Verified directly on `e2ca2b5af02e85ba73a9aa22f855f1bbd58e6ea4`:
  - `gofmt -l .`, `go vet ./...`, `go run ./cmd/sigguard .`: PASS.
  - `go test -count=1` across all 15 touched/guard Go packages (`ideawork`, `cmd/land`, `cmd/work`, `cmd/idea`, `trackerindex`, `web`, `publish`, `boundcmd`, `cmd/newcmd`, `cmd/livefacts`, `cmd/board`, `livecmd`, `cmd/trace`, `modtest`, `znguards`): PASS.
  - `./zn check f0563` (proof-cache hit `94274c3b9955`), `ZN_PROOF_CACHE=off ./zn check f0563` AC3 (`godview-ideas.test.mjs`) PASS, plus direct execution of AC1 (`TestAC1_IdeaWorkPureRulesAndGoHygiene`, 16.41s), AC2 (`TestAC2_IdeasMaturationAndOwnerRoutes`, 6.05s), and AC4 (`TestLiveSpecsWatchEveryGoSource`, 0.66s + `z-work`/`zz-rules` checks): PASS (outer macOS sandbox blocks nested `sandbox-exec` in `pickman_signal_jail`).
  - `app-live.node.js`, `app-surfaces.node.js`, `app-links.node.js`, `f0482/app-owner-ui.node.js`, `f0630/godview.test.mjs` (10/11 direct; AC3's nested `signal-jail` sub-call blocked by outer sandbox, underlying `board` and `livefacts` Go suites PASS): PASS.
  - `diff -u z-nile/skills/z-work/SKILL.md z-nile/go/internal/cmd/work/z-work.md`, `./zn promote-check R0513`, `./zn explain f0563`, `./zn skills --check`, `./zn watch-check`, `./zn reach-check`: PASS.
  - `origin/main:z-nile/settings.toml` sets `mutants = "suspended"` and `lessons_harvest = "suspended"`; repository safety and bounded commands verified clean on all delta files.

Verdict: approve
