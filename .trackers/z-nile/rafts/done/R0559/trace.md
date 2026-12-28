# Trace: R0559

Commit: 595c92ff942b62796375deeb3488be9398ff754c

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0562:P1: `./zn approve` opens `explainer.html` in an OS browser and prompts `[y/N]` on `/dev/tty`, breaking headless `approve --owner-apply` calls from `POST /api/approve`, while the web Approvals UI neither renders `explainer.html` nor triggers in-process `./zn done` auto-landing for a staged active raft's final approval. |  |  |  |
| f0562:S1: `approve --owner-apply` validates the ticket's `explainer.html` contract without opening an OS browser or prompting `/dev/tty`. |  |  |  |
| f0562:S2: Approving the final waiting member of a staged active raft via `POST /api/approve` immediately runs in-process `./zn done` auto-landing and returns whether the raft landed. |  |  |  |
| f0562:S3: `approvals.json` and `z-nile/app/live.js` surface the ticket's validated `explainer.html` sections (plain-English idea, inline before and after SVG diagrams, touched-module changes, and choice pros/cons) and `staged.md` merge-rehearsal status inline in the web Approvals walkthrough. |  |  |  |
| f0562:AC1: `z-nile/go` passes `gofmt -l`, `go vet ./...`, stdlib-only `go.mod`, exported doc-comment AST checks, pure `internal/explainer` and `internal/stageproof` imports (zero `internal/cmd`/`os`/`os/exec`), zero `.luau`/`lunepin`/`perl`/`os.Chdir` in new files, exhaustive integration hooks across `explainer`, `stageproof`, `deliveryutil`, `approve`, `livefacts`, `trackerindex`, `web`, and `livecmd`, and Go unit suites across `internal/explainer`, `internal/stageproof`, `internal/trackerindex`, `internal/web`, `internal/livecmd`, `internal/cmd/deliveryutil`, `internal/cmd/approve`, `internal/cmd/livefacts`, and `internal/cmd/done`. |  |  |  |
| f0562:AC2: End-to-end HTTP `POST /api/approve` (`approve --owner-apply`) refuses missing, stale, scripted, and dirty `explainer.html` with HTTP `409` and zero writes, approves valid backlog and `prep-<slug>` tickets headless (`landed: false`, zero `open`/`xdg-open` invocations, zero `/dev/tty` prompt, no auto-merge), refuses agent/dispatch markers, records without auto-merging on un-staged, stale-staged, and non-final multi-member active rafts (`landed: false`), immediately runs in-process `./zn done` auto-landing skipping the affected gate on the final waiting member of a staged active raft (`landed: true`, raft moved to `done/` on `origin/main`), surfaces validated `explainer` sections and `staged` status in `GET /api/approvals`, and rejects tampered unsafe SVGs in `approvals.json` on read while leaving CLI `./zn approve` guards intact. |  |  |  |
| f0562:AC3: `node --test acceptance/app-explainer-staged.test.mjs` passes God View mock-block deletion (`god.outbox-staged`, `god.sidepane-explainer` deleted from `z-nile/app/index.html`) and live install-time registration, `LiveApp.sanitizeSvg` allowlist and hostile-SVG fail-closed tests, inline explainer rendering inside `[data-slot="god.sidepane-explainer"]` (idea, before/after SVG diagrams, changes, choice pros/cons, invalid state, absent-field compatibility), inline `staged.md` banner rendering inside `[data-slot="god.outbox-staged"]` (`staged`/`stale`/`unstaged`/`invalid` + `"Approve & land"` label), `POST /api/approve` `landed: true` vs `false` feedback, XSS escaping, `OWNER_RULES`/`OWNER_CSS` WCAG 2.1 AA contrast & zero purple, zero storage/cookie identifiers, and existing app UI regression suites (`app-live`, `app-md`, `app-links`, `app-surfaces`, `f0483/setup-ui`, and `f0482/app-owner-ui`). |  |  |  |
| f0562:AC4: `z-nile/skills/zz-rules/SKILL.md` documents web `POST /api/approve` explainer validation and staged auto-landing, `acceptance/` contains zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` (`./cmd/znlive`) passes with every new non-test Go file watched. |  |  |  |
| f0562:AC5: none |  |  |  |
| f0562:AC6: OC1: In a human terminal, run `./zn app --owner --open`, select a waiting ticket on a staged active raft in God View, verify the inline before/after SVG diagrams, touched-module changes, and choice pros/cons in the Item Sidepane and the staged status banner in the docked Approval Outbox render clearly in both light and dark themes, click Approve & land, and confirm the raft lands onto `origin/main` without opening an OS browser tab or prompting `/dev/tty`. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/go/internal/cmd/approve/approve.go |  |
| z-nile/go/internal/cmd/approve/gather.go |  |
| z-nile/go/internal/cmd/approve/land.go |  |
| z-nile/go/internal/cmd/approve/owner.go |  |
| z-nile/go/internal/cmd/approve/plumbing.go |  |
| z-nile/go/internal/cmd/approve/walk.go |  |
| z-nile/go/internal/cmd/deliveryutil/staged.go |  |
| z-nile/go/internal/cmd/livefacts/approvalfacts.go |  |
| z-nile/go/internal/explainer/extract.go |  |
| z-nile/go/internal/explainer/extract_test.go |  |
| z-nile/go/internal/livecmd/engine.go |  |
| z-nile/go/internal/stageproof/stageproof_test.go |  |
| z-nile/go/internal/stageproof/status.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/staged_test.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
| z-nile/go/internal/trackerindex/webviews.go |  |
| z-nile/go/internal/web/actions.go |  |
| z-nile/go/internal/web/approvals.go |  |
