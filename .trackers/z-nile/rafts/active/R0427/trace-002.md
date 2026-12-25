# Trace: R0427

Commit: 199cadf7ec49f9456b6152848c4620cbce633d54

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0482:P1: The app's Approvals view only shows copyable commands. To approve a waiting ticket or send it back, the owner has to copy a command, paste it into their own terminal and run `./zn approve --apply <run>` there. | .trackers/z-nile/issues/active/f0482/f0482.md:243 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/live.js:4411, z-nile/go/internal/web/actions.go:384 |
| f0482:P2: To answer a blocking `questions.md` the owner has to open that file outside the app, and the app has no way to capture a new idea. | .trackers/z-nile/issues/active/f0482/f0482.md:243 | .trackers/z-nile/issues/active/f0482/check.sh:37 | z-nile/app/live.js:4447, z-nile/go/internal/web/actions.go:411, z-nile/go/internal/web/actions.go:469 |
| f0482:S1: This ticket replaces f0437's recorded decision that the daemon stays GET-only and the page has no button, form or POST (`f0437.md:66`, `:186`, decision E). It changes `TestNoRouteOrMethodCanApprove` and `TestNoGoSourceRecordsAnApproval` (`z-nile/go/internal/web/approvals_test.go`) so that they allow exactly the four new POST routes and nothing more. The ticket lists those changes as its overrides. | .trackers/z-nile/issues/active/f0482/f0482.md:199 | .trackers/z-nile/issues/active/f0482/check.sh:36 | z-nile/go/internal/web/approvals.go:34, z-nile/go/internal/web/approvals_test.go:159, z-nile/go/internal/modtest/twins_test.go:80 |
| f0482:S2: The daemon serves exactly four new POST routes: `/api/approve`, `/api/answer`, `/api/rework` and `/api/ideas`. Each one refuses a request unless it has an allowed `Host`, an `Origin` of `http://127.0.0.1:PORT` or `http://localhost:PORT`, a `Sec-Fetch-Site` of `same-origin`, and a valid owner token. | .trackers/z-nile/issues/active/f0482/f0482.md:174 | .trackers/z-nile/issues/active/f0482/check.sh:36 | z-nile/go/internal/web/actions.go:121, z-nile/go/internal/web/approvals.go:41, z-nile/go/internal/web/web.go:167 |
| f0482:S3: The owner token is f0437's per-launch token (`f0437.md:58`), not a second one. It is 32 bytes from the operating system's secure random source (Go's `crypto/rand`), and it is checked with a constant-time comparison. | .trackers/z-nile/issues/active/f0482/f0482.md:162 | .trackers/z-nile/issues/active/f0482/check.sh:36 | z-nile/go/internal/web/actions.go:138, z-nile/go/internal/livecmd/appd.go:180 |
| f0482:S4: Only `./zn app --owner` asks the daemon for a token. It refuses with exit 2 whenever stdin or stdout is not a terminal, or whenever any variable in `agentenv.MARKERS` or `agentenv.OWN` is set. A person's shell that has an agent variable set is refused too. | .trackers/z-nile/issues/active/f0482/f0482.md:155 | .trackers/z-nile/issues/active/f0482/check.sh:36 | z-nile/go/internal/livecmd/client.go:485, z-nile/go/internal/agentenv/agentenv.go:18, z-nile/go/internal/tty/tty.go:12 |
| f0482:S5: When a daemon is already running, no matter who started it, `./zn app --owner` asks that daemon for the token over its socket. Each new token stops the previous one from working, and all tokens die when the daemon stops. | .trackers/z-nile/issues/active/f0482/f0482.md:162 | .trackers/z-nile/issues/active/f0482/check.sh:36 | z-nile/go/internal/livecmd/appd.go:147, z-nile/go/internal/livecmd/appd.go:268, z-nile/go/internal/wire/server.go:345 |
| f0482:S6: `./zn app --owner` opens the browser at the app's URL with the token in the fragment (`#t=<token>`). Before anything else, the page reads the token into a JavaScript variable and removes it from the address with `history.replaceState`. The token is never written to localStorage, sessionStorage or a cookie. | .trackers/z-nile/issues/active/f0482/f0482.md:163 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/go/internal/livecmd/client.go:255, z-nile/app/live.js:3143 |
| f0482:S7: After a reload, in a new tab, or after a refusal for a stale token, the page has no token. It keeps working read-only, with no action buttons, and names `./zn app --owner` as the way to get a working owner link. | .trackers/z-nile/issues/active/f0482/f0482.md:255 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/live.js:4411, z-nile/app/live.js:4520 |
| f0482:S8: Once the page holds a token, each approval is one click and nobody copies any text. | .trackers/z-nile/issues/active/f0482/f0482.md:249 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/live.js:4621, z-nile/app/live.js:4993 |
| f0482:S9: `/api/approve` records through the same engine function `./zn approve --apply` uses. That function recomputes the contract hash from the tracker's committed files and answers HTTP 409, recording nothing, when the hash differs from the one the page showed. | .trackers/z-nile/issues/active/f0482/f0482.md:229 | .trackers/z-nile/issues/active/f0482/check.sh:37 | z-nile/go/internal/cmd/approve/owner.go:213, z-nile/go/internal/livecmd/engine.go:239, z-nile/go/internal/web/actions.go:384 |
| f0482:S10: `/api/rework` sends a ticket back to the stage and note the owner chose, by calling f0465's `./zn rework` function. f0482 adds f0465 to `depends_on` beside f0481. | .trackers/z-nile/issues/active/f0482/f0482.md:232 | .trackers/z-nile/issues/active/f0482/check.sh:37 | z-nile/go/internal/cmd/rework/rework.go:142, z-nile/go/internal/livecmd/engine.go:288, z-nile/go/internal/web/actions.go:438 |
| f0482:S11: `/api/answer` writes the owner's answer into that `questions.md` the same way answering in the file by hand does. | .trackers/z-nile/issues/active/f0482/f0482.md:230 | .trackers/z-nile/issues/active/f0482/check.sh:37 | z-nile/go/internal/cmd/approve/owner.go:400, z-nile/go/internal/questions/questions.go:244, z-nile/go/internal/publish/guard.go:780 |
| f0482:S12: `/api/ideas` captures a backlog ticket the same way `./zn new issue` does, with the owner's text as its description. | .trackers/z-nile/issues/active/f0482/f0482.md:233 | .trackers/z-nile/issues/active/f0482/check.sh:37 | z-nile/go/internal/cmd/newcmd/newcmd.go:169, z-nile/go/internal/livecmd/engine.go:303, z-nile/go/internal/web/actions.go:469 |
| f0482:S13: Each of the four actions has one key, ignored while the owner is typing: `a` approves, `r` sends back, `q` answers the open question and `i` starts a new idea. These sit beside the existing `j`/`k`, and step 6's `n`/`N` keep their meaning. | .trackers/z-nile/issues/active/f0482/f0482.md:256 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/live.js:5318 |
| f0482:S14: Every colour pair the new controls add reaches WCAG 2.1 AA in light and dark: 4.5:1 for text, and 3:1 for large text and control borders. A script checks this, as in f0437. | .trackers/z-nile/issues/active/f0482/f0482.md:247 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/live.js:3087 |
| f0482:AC1: `z-nile/go` passes `gofmt -l`, `go vet ./...`, stdlib-only `go.mod`, exported doc-comment AST checks, single canonical `internal/agentenv` (including `ANTIGRAVITY_CONVERSATION_ID`, shared by `livecmd`, `guardutil`, `stateutil`, `cmd/zn`) and `internal/tty` (removing duplicate `livecmd/tty*.go`), pure `internal/questions`, zero `lunepin`/`.luau` references, and unit tests across `internal/{agentenv,tty,questions,where,wire,publish,boundcmd}`. | .trackers/z-nile/issues/active/f0482/f0482.md:136 | .trackers/z-nile/issues/active/f0482/check.sh:35 | z-nile/go/internal/agentenv/agentenv.go:5, z-nile/go/internal/tty/tty.go:12, z-nile/go/internal/questions/questions.go:142 |
| f0482:AC2: `./zn app --owner` refuses non-TTY stdin/stdout and any `agentenv.All()` variable with exit `2` (printing no `#t=`), enforces canonical checkout page rules, mints/rotates/clears 32-byte `crypto/rand` in-memory owner tokens over the Unix socket without disk persistence, guards all 4 POST routes (`405`/`403`/`401`/`400`/`413`, `Cache-Control: no-store`, zero `Access-Control-*`), passes `internal/{web,livecmd}` + `cmd/zn` unit tests (including updated `approvals_test.go`), and `./zn guard-bash` refuses owner actions while allowing plain `zn app`. | .trackers/z-nile/issues/active/f0482/f0482.md:148 | .trackers/z-nile/issues/active/f0482/check.sh:36 | z-nile/go/internal/livecmd/client.go:105, z-nile/go/internal/livecmd/appd.go:147, z-nile/go/internal/web/actions.go:121, z-nile/go/internal/boundcmd/boundcmd.go:215 |
| f0482:AC3: End-to-end HTTP `POST /api/approve` (all 3 `approveplace` places, dirty-prep refusal, eligibility-before-hash `409`, hash mismatch `409`), `POST /api/rework` (`400`/`409`/backlog publish), `POST /api/answer` (top-level + nested dispatch and tracker `questions.md`, `409` hash mismatch, unblocking `work next` with clean main checkout), and `POST /api/ideas` (markdown heading/fence demotion + publish) succeed via the native Go engine and pass unit tests across `internal/cmd/{approve,rework,newcmd,livefacts,board,work,deliveryutil}`. | .trackers/z-nile/issues/active/f0482/f0482.md:202 | .trackers/z-nile/issues/active/f0482/check.sh:37 | z-nile/go/internal/livecmd/engine.go:239, z-nile/go/internal/cmd/approve/owner.go:213, z-nile/go/internal/cmd/rework/rework.go:142, z-nile/go/internal/cmd/newcmd/newcmd.go:169 |
| f0482:AC4: `node --test acceptance/app-owner-ui.test.mjs` passes all God View owner UI checks (`<script data-mock="god.outbox-approve">` deleted from `z-nile/app/index.html`, `god.outbox-approve` registered live at install in `z-nile/app/live.js`, non-empty `[data-slot="god.outbox-approve"]` in both read-only and owner modes, synchronous `#t=` stripping, zero storage/cookie identifiers, `OWNER_RULES`/`OWNER_CSS` WCAG 2.1 AA contrast & zero purple across all CSS syntaxes, 1-click approve, clickable `G<n>` cards, `## Q<n>` forms, owner-mode New Idea modal on `i`/`[data-owner-act="idea-open"]` leaving `[data-gv-act="open-idea"]` for `f0563`, 4 POST flows with `X-Zn-Token`, `409` inline conflict + draft preservation, `401` downgrade, zero-button read-only mode, `a`/`r`/`q`/`i`/`j`/`k`/`n`/`N` keys with `1`–`4`/`T` unbound, XSS escaping, zero nested interactive elements) and existing `app-live`/`app-md`/`app-links`/`f0483/setup-ui` regression suites. | .trackers/z-nile/issues/active/f0482/f0482.md:243 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/index.html:470, z-nile/app/live.js:4647 |
| f0482:AC5: `z-nile/skills/zz-rules/SKILL.md` documents the `app` command table row (`./zn app [--owner] ...`), `acceptance/` contains zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` (`./cmd/znlive`) passes with every new non-test Go file watched in `z-nile/tests/tooling/live-{cli,autostart,livecall}.watch.txt`. | .trackers/z-nile/issues/active/f0482/f0482.md:292 | .trackers/z-nile/issues/active/f0482/check.sh:39 | z-nile/go/internal/agentenv/agentenv.go:1 |
| f0482:AC6: none | .trackers/z-nile/issues/active/f0482/f0482.md:408 | .trackers/z-nile/issues/active/f0482/check.sh:35 | z-nile/go/internal/web/actions.go:1 |
| f0482:AC7: OC1: In a human terminal, run `./zn app --owner --open`, visually inspect the God View Control Center (`#/god`) Outbox and Item Sidepane owner controls in light and dark themes, approve one test ticket with one click (and test `a`/`r`/`q`/`i`), reload the tab to confirm it returns to read-only mode with zero action buttons, and confirm no `#t=` token remains in the browser address bar or DevTools storage. | .trackers/z-nile/issues/active/f0482/f0482.md:412 | .trackers/z-nile/issues/active/f0482/check.sh:38 | z-nile/app/live.js:4411 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0482:AC4, f0482:P1 |
| z-nile/app/live.js | f0482:AC4, f0482:P1, f0482:P2, f0482:S6, f0482:S7, f0482:S8, f0482:S13, f0482:S14, f0482:AC7 |
| z-nile/go/cmd/zn/live_launcher.go | f0482:AC2, f0482:S4 |
| z-nile/go/cmd/zn/main.go | f0482:AC1, f0482:AC2, f0482:S4, f0482:S10 |
| z-nile/go/cmd/zn/tty.go | f0482:AC1, f0482:S4 |
| z-nile/go/cmd/zn/wave_b.go | f0482:AC3, f0482:S10 |
| z-nile/go/internal/agentenv/agentenv.go | f0482:AC1, f0482:AC2, f0482:S4 |
| z-nile/go/internal/agentenv/agentenv_test.go | f0482:AC1 |
| z-nile/go/internal/boundcmd/boundcmd.go | f0482:AC2, f0482:S4 |
| z-nile/go/internal/boundcmd/markers.go | f0482:AC1, f0482:AC2 |
| z-nile/go/internal/boundcmd/owner_test.go | f0482:AC1, f0482:AC2 |
| z-nile/go/internal/cmd/approve/approve.go | f0482:AC3, f0482:S9 |
| z-nile/go/internal/cmd/approve/owner.go | f0482:AC3, f0482:S9, f0482:S11 |
| z-nile/go/internal/cmd/approve/plumbing.go | f0482:AC3, f0482:S9 |
| z-nile/go/internal/cmd/approve/walk.go | f0482:AC3, f0482:S9, f0482:S11 |
| z-nile/go/internal/cmd/board/facts.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/board/read.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/guardutil/env.go | f0482:AC1 |
| z-nile/go/internal/cmd/guardutil/sessionread.go | f0482:AC1 |
| z-nile/go/internal/cmd/guardutil/tty_bsd.go | f0482:AC1 |
| z-nile/go/internal/cmd/guardutil/tty_linux.go | f0482:AC1 |
| z-nile/go/internal/cmd/livefacts/approvalfacts.go | f0482:AC3, f0482:S11, f0482:S12 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | f0482:AC3, f0482:S12 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | f0482:AC3, f0482:S12 |
| z-nile/go/internal/cmd/rework/owner_test.go | f0482:AC3, f0482:S10 |
| z-nile/go/internal/cmd/rework/rework.go | f0482:AC3, f0482:S10 |
| z-nile/go/internal/cmd/stateutil/provenance.go | f0482:AC1 |
| z-nile/go/internal/cmd/work/hot.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/work/work.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/work/work_test.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/work/workpick.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/work/workread.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/cmd/work/workwalk.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/live/types.go | f0482:AC2, f0482:S5 |
| z-nile/go/internal/livecmd/appd.go | f0482:AC2, f0482:S3, f0482:S5 |
| z-nile/go/internal/livecmd/autostart.go | f0482:AC2, f0482:S5 |
| z-nile/go/internal/livecmd/client.go | f0482:AC1, f0482:AC2, f0482:S4, f0482:S6 |
| z-nile/go/internal/livecmd/engine.go | f0482:AC1, f0482:AC3, f0482:S9, f0482:S10, f0482:S11, f0482:S12 |
| z-nile/go/internal/livecmd/livecmd.go | f0482:AC1, f0482:AC2, f0482:S6 |
| z-nile/go/internal/livecmd/livecmd_test.go | f0482:AC2 |
| z-nile/go/internal/livecmd/owner_test.go | f0482:AC2 |
| z-nile/go/internal/livecmd/serve.go | f0482:AC2, f0482:S5 |
| z-nile/go/internal/livecmd/tty.go | f0482:AC1 |
| z-nile/go/internal/livecmd/tty_linux.go | f0482:AC1 |
| z-nile/go/internal/modtest/twins_test.go | f0482:AC2, f0482:S1 |
| z-nile/go/internal/publish/guard.go | f0482:AC1, f0482:AC3, f0482:S11 |
| z-nile/go/internal/publish/publish_test.go | f0482:AC1, f0482:S11 |
| z-nile/go/internal/questions/files.go | f0482:AC1, f0482:AC3, f0482:S11 |
| z-nile/go/internal/questions/map.go | f0482:AC1, f0482:S11 |
| z-nile/go/internal/questions/map_test.go | f0482:AC1 |
| z-nile/go/internal/questions/questions.go | f0482:AC1, f0482:AC3, f0482:S11 |
| z-nile/go/internal/questions/questions_test.go | f0482:AC1 |
| z-nile/go/internal/trackerindex/index.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/trackerindex/questions_test.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/trackerindex/types.go | f0482:AC3, f0482:S11 |
| z-nile/go/internal/trackerindex/webviews.go | f0482:AC3, f0482:S11, f0482:S12 |
| z-nile/go/internal/tty/tty.go | f0482:AC1, f0482:S4 |
| z-nile/go/internal/tty/tty_bsd.go | f0482:AC1, f0482:S4 |
| z-nile/go/internal/tty/tty_linux.go | f0482:AC1, f0482:S4 |
| z-nile/go/internal/tty/tty_test.go | f0482:AC1 |
| z-nile/go/internal/web/actions.go | f0482:AC1, f0482:AC2, f0482:AC3, f0482:S2, f0482:S3, f0482:S9, f0482:S10, f0482:S11, f0482:S12 |
| z-nile/go/internal/web/actions_test.go | f0482:AC2 |
| z-nile/go/internal/web/approvals.go | f0482:AC2, f0482:AC3, f0482:S1, f0482:S2 |
| z-nile/go/internal/web/approvals_test.go | f0482:AC2, f0482:S1 |
| z-nile/go/internal/web/web.go | f0482:AC2, f0482:S2 |
| z-nile/go/internal/where/where.go | f0482:AC1, f0482:AC2 |
| z-nile/go/internal/where/where_test.go | f0482:AC1 |
| z-nile/go/internal/wire/server.go | f0482:AC1, f0482:AC2, f0482:S5 |
| z-nile/tests/lib/cachepaths.luau | f0482:AC3 |
| z-nile/tests/tooling/app-live.node.js | f0482:AC4 |
