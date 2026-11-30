# Trace: R0169

Commit: ae6e08851039388969edfdf598df31199f3546e7

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0481:P1: Only `./zn approve --queue` writes `approvals.json`, so after a board refresh (`./zn sync`, every `land`, `./zn board`) a ticket that newly waits for approval is missing from the Approvals view and from the themes view's waiting counts until the owner runs that command by hand. |  |  |  |
| f0481:P2: Nothing tells an owner who is not looking at the app that an approval or a blocking question (`questions.md`) is waiting for them. |  |  |  |
| f0481:S1: Every board refresh that writes `themes.json` (`themewrite.refresh`, main checkout only, same live-dir rule) first writes `approvals.json` for every unit with no theme scope, through the code `./zn approve --queue` uses, in its own `pcall` that never fails the refresh, keeps the earlier file on failure, and writes nothing (and pokes nothing) when the waiting tickets and their contract hashes are unchanged. |  |  |  |
| f0481:S2: Only the engine rebuilds the facts, and only at a board refresh; the live daemon never starts a rebuild, so the `approvals`, `themes` and `units` pokes it receives rebuild nothing and only wake the page's stream and the notifier. |  |  |  |
| f0481:S3: The page's sentences telling the owner to run `./zn approve --queue` again to refresh the facts (`z-nile/app/live.js` lines 772, 983 and 985) now say that every board refresh remakes them, and this idea takes over only those sentences from f0437. |  |  |  |
| f0481:S4: On each `approvals` or `themes` poke, the daemon reads the facts it already serves and collects the waiting items: each ticket waiting for approval, keyed by unit id plus the contract hash it is bound to, and each unit waiting on a `questions.md`, keyed by unit id plus `question`. |  |  |  |
| f0481:S5: While N such items wait, the page's tab title starts with `(N)`; at 0 there is no count. |  |  |  |
| f0481:S6: After the owner clicks "Show banners" and the browser grants permission, the page shows one desktop notification for each waiting key that first appears after the page loaded (never for keys present at its first fetch, never twice in one page load), and clicking it focuses the tab on that ticket's place in the Approvals walk. |  |  |  |
| f0481:S7: When the browser has no Notification API, or the permission is denied or dismissed, the page shows no banner, keeps the title count, and says once in its badge line that banners are off. |  |  |  |
| f0481:S8: When `notify.toml` in the daemon's state folder names an `https://` `webhook_url`, the daemon sends one POST for each waiting key not yet in `notified.tsv` beside it, off the request path with a 2-second timeout, so it never delays a poke, an answer or the stream. |  |  |  |
| f0481:S9: The card format follows the URL's host: `hooks.slack.com` gets a Slack Block Kit message, `discord.com` or `discordapp.com` gets a Discord webhook message, and any other host gets a plain-text ntfy.sh body; each names the unit id, its title and what it is waiting for. |  |  |  |
| f0481:S10: A key is added to `notified.tsv` only after its post gets a 2xx answer, the file survives daemon restarts, a key already in it is never posted again, and a post that fails or times out is tried again at the next poke. |  |  |  |
| f0481:S11: With no `notify.toml`, or a URL that is not https, nothing is posted and the daemon log says why once. |  |  |  |
| f0481:S12: A landing, a commit, a claim or any event other than a new waiting key sends no card and no banner. |  |  |  |
| f0481:AC1: Go tests pass for notifier (`internal/notify`), web collector (`internal/web`), and daemon (`cmd/znlive`) including HTTPS POSTs, Slack/Discord/ntfy.sh formats, 2 s timeout, `notified.tsv` persistence/retries, and single-log refusals. |  |  |  |
| f0481:AC2: `themewrite.refresh` writes unscoped `approvals.json` first on main-checkout board/sync refreshes, skips writes and pokes when waiting tickets and contract hashes are unchanged, keeps the earlier file on failure, and respects `themesAfter` and worktree boundaries. |  |  |  |
| f0481:AC3: `znlive` never rebuilds facts on pokes, never delays pokes or streams, logs missing `notify.toml` or non-`https://` URL once without posting, and ignores `units` pokes and non-poke events. |  |  |  |
| f0481:AC4: `z-nile/app/live.js` updates the three refresh sentences, sets `(N)` on `document.title` (none at 0), shows one desktop notification per newly appearing waiting key after permission grant, focuses the tab on `#/approvals/<id>` on click, and shows `"banners off"` once when unsupported/denied/dismissed. |  |  |  |
| f0481:AC5: Existing `app-*`, `approval-facts`, `approve-walk`, `theme-write`, and `units-write` tooling specs stay green. |  |  |  |
| f0481:AC6: (none) |  |  |  |
| f0481:AC7: (none) |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js |  |
| z-nile/engine/approvewalk.luau |  |
| z-nile/engine/themewrite.luau |  |
| z-nile/go/cmd/znlive/notify_test.go |  |
| z-nile/go/cmd/znlive/serve.go |  |
| z-nile/go/internal/notify/notify.go |  |
| z-nile/go/internal/notify/notify_test.go |  |
| z-nile/go/internal/web/approvals.go |  |
| z-nile/go/internal/web/approvals_test.go |  |
| z-nile/tests/tooling/app-live.node.js |  |
