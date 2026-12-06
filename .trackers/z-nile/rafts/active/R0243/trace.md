# Trace: R0243

Commit: 778c3ebba60ec8c8440c12248ad3770522f3fdd2

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0482:P1: The app's Approvals view only shows copyable commands. To approve a waiting ticket or send it back, the owner has to copy a command, paste it into their own terminal and run `./zn approve --apply <run>` there. |  |  |  |
| f0482:P2: To answer a blocking `questions.md` the owner has to open that file outside the app, and the app has no way to capture a new idea. |  |  |  |
| f0482:S1: This ticket replaces f0437's recorded decision that the daemon stays GET-only and the page has no button, form or POST (`f0437.md:66`, `:186`, decision E). It changes `TestNoRouteOrMethodCanApprove` and `TestNoGoSourceRecordsAnApproval` (`z-nile/go/internal/web/approvals_test.go`) so that they allow exactly the four new POST routes and nothing more. The ticket lists those changes as its overrides. |  |  |  |
| f0482:S2: The daemon serves exactly four new POST routes: `/api/approve`, `/api/answer`, `/api/rework` and `/api/ideas`. Each one refuses a request unless it has an allowed `Host`, an `Origin` of `http://127.0.0.1:PORT` or `http://localhost:PORT`, a `Sec-Fetch-Site` of `same-origin`, and a valid owner token. |  |  |  |
| f0482:S3: The owner token is f0437's per-launch token (`f0437.md:58`), not a second one. It is 32 bytes from the operating system's secure random source (Go's `crypto/rand`), and it is checked with a constant-time comparison. |  |  |  |
| f0482:S4: Only `./zn app --owner` asks the daemon for a token. It refuses with exit 2 whenever stdin or stdout is not a terminal, or whenever any variable in `agentenv.MARKERS` or `agentenv.OWN` is set. A person's shell that has an agent variable set is refused too. |  |  |  |
| f0482:S5: When a daemon is already running, no matter who started it, `./zn app --owner` asks that daemon for the token over its socket. Each new token stops the previous one from working, and all tokens die when the daemon stops. |  |  |  |
| f0482:S6: `./zn app --owner` opens the browser at the app's URL with the token in the fragment (`#t=<token>`). Before anything else, the page reads the token into a JavaScript variable and removes it from the address with `history.replaceState`. The token is never written to localStorage, sessionStorage or a cookie. |  |  |  |
| f0482:S7: After a reload, in a new tab, or after a refusal for a stale token, the page has no token. It keeps working read-only, with no action buttons, and names `./zn app --owner` as the way to get a working owner link. |  |  |  |
| f0482:S8: Once the page holds a token, each approval is one click and nobody copies any text. |  |  |  |
| f0482:S9: `/api/approve` records through the same engine function `./zn approve --apply` uses. That function recomputes the contract hash from the tracker's committed files and answers HTTP 409, recording nothing, when the hash differs from the one the page showed. |  |  |  |
| f0482:S10: `/api/rework` sends a ticket back to the stage and note the owner chose, by calling f0465's `./zn rework` function. f0482 adds f0465 to `depends_on` beside f0481. |  |  |  |
| f0482:S11: `/api/answer` writes the owner's answer into that `questions.md` the same way answering in the file by hand does. |  |  |  |
| f0482:S12: `/api/ideas` captures a backlog ticket the same way `./zn new issue` does, with the owner's text as its description. |  |  |  |
| f0482:S13: Each of the four actions has one key, ignored while the owner is typing: `a` approves, `r` sends back, `q` answers the open question and `i` starts a new idea. These sit beside the existing `j`/`k`, and step 6's `n`/`N` keep their meaning. |  |  |  |
| f0482:S14: Every colour pair the new controls add reaches WCAG 2.1 AA in light and dark: 4.5:1 for text, and 3:1 for large text and control borders. A script checks this, as in f0437. |  |  |  |
| f0482:AC1: `./zn app --owner` enforces TTY on both stdin & stdout and `agentenv.MARKERS`/`OWN` parity (including `ANTIGRAVITY_CONVERSATION_ID`, `internal/agentenv` == `engine/agentenv.luau`), works from linked worktrees using the main checkout's page, prints `http://127.0.0.1:PORT/#t=<64-hex>` on bare `--owner` without opening a browser and opens `#t=<token>` on `--owner --open` (per `Scope decision (user, 2026-12-04)`), rotates an in-memory 32-byte token, clears it on daemon exit or non-checkout `--page`, and leaves plain `./zn app` read-only (`owner-token.spec.luau`, `agentenv-go.spec.luau`). |  |  |  |
| f0482:AC2: Go tests (`./internal/agentenv`, `./internal/tty`, `./internal/where`, `./internal/web`, `./internal/livecmd`, `./cmd/znlive`) and `cmd/zn` vet/compile pass, enforcing all POST security guards (`405`/`403`/`401`/`400`/`409`), keeping `TestRoutesAreTheReviewedSet`, `TestNoRouteOrMethodCanApprove`, `TestNoGoSourceRecordsAnApproval`, `TestRealFactsChain`, `TestAppPagePrefersAppRoot`, and `where.IsDefaultDir` `cwd == "/"` fallback green with only the four new audited POST routes allowed. |  |  |  |
| f0482:AC3: End-to-end HTTP POST actions (`/api/approve`, `/api/answer`, `/api/rework`, `/api/ideas`), dispatched-starter daemon recovery, and `/api/approvals` `questions.md` `## Q<n>` option surfacing work accurately with hash verification, clean main checkout, manual-equivalent `questions.md` updates that unblock issues and rafts, `f0465` `./zn rework` delegation with stale-hash `409`, and `./zn new issue` capture fidelity (`post-actions.spec.luau`). |  |  |  |
| f0482:AC4: Browser SPA (`z-nile/app/live.js`, keeping `z-nile/app/index.html` identical to `f0425`) delivers the `gold-e` SPA design cleanly, synchronously strips `#t=` into closure memory with zero `localStorage`/`sessionStorage`/`cookie` references, renders zero action buttons without a token and downgrades on HTTP `401`, exercises all four POST flows + `G<n>`/`Q<n>` option cards + `a`/`r`/`q`/`i`/`j`/`k`/`n`/`N` without `1`–`4`/`T`, escapes hostile data, contains zero purple, and passes WCAG 2.1 AA >= 4.5:1 (text) and >= 3.0:1 (large text & control borders) in both light and dark themes (`app-owner-ui.spec.luau` / `app-owner-ui.node.js`). |  |  |  |
| f0482:AC5: Existing regression suites (`app-cli`, `app-copy`, `app-links`, `app-md`, `approval-facts`, `approve-hook`, `approve-walk`, `approve`, `agentenv`, `readycheck`, `work-graph`, `theme-write`, `c0053/publish`, `c0077/cache-paths`, `c0081/publish-guard`, `c0191/boundcmd`, `c0193/tree`, and `f0481/{live-notify,live-page-notify,refresh-approvals}`) pass with zero unintended regressions. |  |  |  |
| f0482:AC6: OC1: From an interactive terminal in the main checkout (and a linked worktree), run `./zn app --owner --open`, verify browser opens `http://127.0.0.1:PORT/` (fragment stripped), approve a waiting ticket with `a`, answer a blocking `questions.md` with `q`, rework a test ticket with `r`, capture an idea with `i`, reload or open plain `./zn app` confirming zero action buttons and the `./zn app --owner` notice. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js |  |
| z-nile/engine/agentenv.luau |  |
| z-nile/engine/approvalfacts.luau |  |
| z-nile/engine/approvewalk.luau |  |
| z-nile/engine/board.luau |  |
| z-nile/engine/boundcmd.luau |  |
| z-nile/engine/dispatcher.luau |  |
| z-nile/engine/lightready.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/publish.luau |  |
| z-nile/engine/questions.luau |  |
| z-nile/engine/readycheck.luau |  |
| z-nile/engine/readyfacts.luau |  |
| z-nile/engine/work.luau |  |
| z-nile/engine/workread.luau |  |
| z-nile/go/cmd/zn/tty.go |  |
| z-nile/go/internal/agentenv/agentenv.go |  |
| z-nile/go/internal/agentenv/agentenv_test.go |  |
| z-nile/go/internal/live/types.go |  |
| z-nile/go/internal/livecmd/appd.go |  |
| z-nile/go/internal/livecmd/autostart.go |  |
| z-nile/go/internal/livecmd/client.go |  |
| z-nile/go/internal/livecmd/engine.go |  |
| z-nile/go/internal/livecmd/livecmd.go |  |
| z-nile/go/internal/livecmd/livecmd_test.go |  |
| z-nile/go/internal/livecmd/opts.go |  |
| z-nile/go/internal/livecmd/owner_test.go |  |
| z-nile/go/internal/livecmd/serve.go |  |
| z-nile/go/internal/livecmd/tty.go |  |
| z-nile/go/internal/livecmd/tty_bsd.go |  |
| z-nile/go/internal/livecmd/tty_linux.go |  |
| z-nile/go/internal/tty/tty.go |  |
| z-nile/go/internal/tty/tty_bsd.go |  |
| z-nile/go/internal/tty/tty_linux.go |  |
| z-nile/go/internal/tty/tty_test.go |  |
| z-nile/go/internal/web/actions.go |  |
| z-nile/go/internal/web/actions_test.go |  |
| z-nile/go/internal/web/approvals.go |  |
| z-nile/go/internal/web/approvals_test.go |  |
| z-nile/go/internal/web/web.go |  |
| z-nile/go/internal/where/where.go |  |
| z-nile/go/internal/where/where_test.go |  |
| z-nile/go/internal/wire/server.go |  |
| z-nile/tests/lib/scanners.luau |  |
| z-nile/tests/lib/trackerfix.luau |  |
| z-nile/tests/tooling/app-links.node.js |  |
| z-nile/tests/tooling/app-live.node.js |  |
| zn |  |
