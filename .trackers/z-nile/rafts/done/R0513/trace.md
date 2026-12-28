# Trace: R0513

Commit: 02a7c9a770e9a7c95d2cfe150bda022d0eea853a

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0563:P1: `f0482`'s `POST /api/ideas` creates `idea: unchallenged` backlog ticket stubs that `./zn work next` refuses to pick up, forcing the owner to run `./zn idea` manually in a terminal. |  |  |  |
| f0563:P2: The live web app (`z-nile/app/live.js`) lacks a dedicated `#/ideas` view to browse, edit, or re-challenge ideas across registered projects and tributaries. |  |  |  |
| f0563:S1: `POST /api/ideas` records the owner's rough text in a queued state so `./zn work next` automatically claims an idea-maturation activity, runs the draft and `idea-challenge` loop in a capture worktree, lands `idea: challenged` on `origin/main`, and pauses for the owner only when `idea-challenge` leaves one or more findings without a `revised` or `disputed:` answer. |  |  |  |
| f0563:S2: `z-nile/app/live.js` adds a `#/ideas` view that lists and filters ideas across registered projects, tributaries, types, and states. |  |  |  |
| f0563:S3: Owner-authenticated `POST /api/ideas/edit` updates an idea's text and records a `Scope` decision line when scope changes, and owner-authenticated `POST /api/ideas/challenge` re-queues an idea so `./zn work next` runs `idea-challenge`. |  |  |  |
| f0563:AC1: Go hygiene (`gofmt -l`, `go vet ./...`, stdlib-only `go.mod`, exported doc comments, pure `internal/ideawork` imports, zero `.luau`/`lunepin`/`perl` refs in new Go files, zero `OpenLinesMature`), core contract hooks across `ideawork`, `publish`, `boundcmd`, `web`, `livecmd`, `trackerindex`, `newcmd`, `idea`, `land`, `trace`, `work`, and Go unit suites across touched packages pass. |  |  |  |
| f0563:AC2: End-to-end Go contract test (with `PICKMAN_FENCE_SPECS=1` and isolated `HOME`/`XDG_*`/`GH_CONFIG_DIR`) proves `GET /api/ideas` stays `405`, `POST /api/ideas/edit` and `POST /api/ideas/challenge` enforce POST guards (`405`/`403`/`401`, `Cache-Control: no-store`, zero `Access-Control-*`) and PreToolUse hook refusal, `POST /api/ideas` with `tributary` queues `idea: queued`, `./zn work next` picks queued ideas as action `idea` (leaving `unchallenged` refused), `/api/units` and `/api/item/<id>` expose `idea`/`idea_stage`/`captured`/`doc_hash`, `POST /api/ideas/edit` enforces hash (`409`), captured `scopeDecision` (`400` on legacy empty-key ticket), clean main checkout, `POST /api/ideas/challenge` re-queues preserving `Scope decision`, and `land` refuses `queued`->`challenged` without fresh `Basis:`-matched `idea-review-001.md`. |  |  |  |
| f0563:AC3: `node --test acceptance/godview-ideas.test.mjs` proves `<script data-mock="idea">` is deleted and `<script data-mock="idea.attach">` preserved, `app-surfaces.node.js` passes, `"idea"` is registered in `SURF` at install, Backlog rung renders live status chips and `Maturing now · <worker>` badge with XSS escaping, `+ Idea` modal supports tributary picker with zero file inputs, Item Sidepane renders owner-only `Edit idea` (Scope decision guard + `doc_hash` update on `200 OK`) and `Re-challenge` (zero `z-design`/`z-raft`/`z-code` triggers), `409` preserves edit draft, `401` and read-only mode render zero `data-owner-act` buttons, zero storage/cookie identifiers, and `OWNER_CSS`/`OWNER_RULES` meet WCAG 2.1 AA contrast with zero purple. |  |  |  |
| f0563:AC4: `z-nile/skills/z-work/SKILL.md` documents `--mature`, `z-nile/skills/zz-rules/SKILL.md` documents `idea: queued`, `/api/ideas/edit`, and `/api/ideas/challenge`, `acceptance/` has zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` passes. |  |  |  |
| f0563:AC5: none |  |  |  |
| f0563:AC6: OC1: In a human terminal, run `./zn app --owner --open`, open God View, submit a new idea from `+ Idea` choosing a project and tributary, confirm it shows `Queued` -> `Maturing now · <worker>` -> `Challenged` (or `Needs ruling` if any `disputed:` or unanswered finding remains) in the tributary's Backlog rung once a background `./zn work` worker matures and lands it, edit it in the Item Sidepane with a Scope decision note, and click `Re-challenge` in both light and dark themes. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/go/internal/boundcmd/boundcmd.go |  |
| z-nile/go/internal/boundcmd/owner_test.go |  |
| z-nile/go/internal/cmd/board/collect.go |  |
| z-nile/go/internal/cmd/board/model.go |  |
| z-nile/go/internal/cmd/idea/cmd.go |  |
| z-nile/go/internal/cmd/idea/idea.go |  |
| z-nile/go/internal/cmd/idea/owner.go |  |
| z-nile/go/internal/cmd/land/land.go |  |
| z-nile/go/internal/cmd/land/scope.go |  |
| z-nile/go/internal/cmd/livefacts/model.go |  |
| z-nile/go/internal/cmd/livefacts/unitsfacts.go |  |
| z-nile/go/internal/cmd/newcmd/newcmd.go |  |
| z-nile/go/internal/cmd/trace/trace.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/work.go |  |
| z-nile/go/internal/cmd/work/workpick.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/cmd/work/workwalk.go |  |
| z-nile/go/internal/ideawork/ideawork.go |  |
| z-nile/go/internal/ideawork/ideawork_test.go |  |
| z-nile/go/internal/livecmd/engine.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-idea__refused.txt |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/publish/publish_test.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/itemview.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
| z-nile/go/internal/trackerindex/webviews.go |  |
| z-nile/go/internal/web/actions.go |  |
| z-nile/go/internal/web/actions_test.go |  |
| z-nile/go/internal/web/approvals.go |  |
| z-nile/go/internal/web/approvals_test.go |  |
| z-nile/go/internal/web/units.go |  |
| z-nile/go/internal/web/web.go |  |
| z-nile/tests/tooling/app-page-harness.js |  |
