# Trace: R0508

Commit: 56e8ff3b03c90744a7135f79e5d3811f14236249

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0432:P1: zn talk opens any item in an AI CLI with its context | .trackers/z-nile/issues/active/f0432/f0432.md:46 | .trackers/z-nile/issues/active/f0432/check.sh:10 | z-nile/go/internal/cmd/talk/talk.go:37 |
| f0432:AC1: `z-nile/go` passes `gofmt -l`, `go vet ./...`, stdlib-only `go.mod`, exported doc-comment AST checks on `internal/cmd/talk` and `internal/web/talk.go`, zero `.luau`/lunepin references, `"talk"` registered sorted in `nativeGoCommands`, optional `[talk]` / `[activities.talk]` parsing in `guardutil/models.go`, and `zn talk --check <address>` validates all 8 item kinds (`ticket`, `raft`, `guess`, `theme`, `worker`, `queue`, `stat`, `event`) against real tracker/live fixtures while refusing invalid syntax (exit `2`) and missing items (exit `1`). | .trackers/z-nile/issues/active/f0432/f0432.md:123 | .trackers/z-nile/issues/active/f0432/check.sh:10 | z-nile/go/internal/cmd/talk/address.go:71 |
| f0432:AC2: `zn talk <address>` writes a `0600` untrusted-data-fenced context pack inside `0700` `<state>/talk` (carrying idea/design/guesses/reviews/events/cost for tickets and computed tables for stats), invokes fixed per-CLI argv shapes (`claude` in `--permission-mode plan`, `grok`, `agent`, `kimi`, `agy`, zero shell, zero raw ticket prose in argv), consumes and deletes valid single-line `<= 300`-char `--note-file` once (refusing `> 300` chars, multi-line, control chars, or symlinks), and `--window` creates a validated `0700` `.command` script launched via `open -a <Terminal/iTerm>` on macOS (or fixed Linux terminal argv) with zero note text in `.command`. | .trackers/z-nile/issues/active/f0432/f0432.md:140 | .trackers/z-nile/issues/active/f0432/check.sh:12 | z-nile/go/internal/cmd/talk/talk.go:180 |
| f0432:AC3: `POST /api/talk` enforces `f0482` owner auth (`405`/`403`/`401`/`413`/`400`, `Cache-Control: no-store`, zero `Access-Control-*`), validates address/note/cli, enforces sliding-window rate limits (`1/5s` and `6/10m` -> `429` with `Retry-After`), launches `zn talk <address> --window` via `internal/livecmd/engine.go` (writing `0600` note file when present; `internal/web` keeps zero `os/exec` and zero `internal/cmd/` imports), `GET /board` serves `<canonicalRepo>/.cache/board.html` (`O_NOFOLLOW`, `404` naming `./zn board` when absent), and `./zn app --owner --board` returns `http://127.0.0.1:PORT/board#t=<64-hex>` under full TTY/`agentenv` guards. | .trackers/z-nile/issues/active/f0432/f0432.md:199 | .trackers/z-nile/issues/active/f0432/check.sh:14 | z-nile/go/internal/web/talk.go:175 |
| f0432:AC4: `node --test acceptance/talk-ui.test.mjs` passes for God View (`z-nile/app/index.html` deletes `<script data-mock="god.sidepane-talk">` keeping its `SURFACES` row; `z-nile/app/live.js` registers `liveSurface("god.sidepane-talk", ...)` at install, exports `R.talk.bar`, renders sibling `zn talk <address>` + Copy controls across God View river nodes, Item Sidepane, Outbox, and Slide-In Stats Pane with zero nested interactive elements; owner mode adds Talk popover/launch posting `POST /api/talk` with `X-Zn-Token` and optional note; read-only and `401` render zero `[data-owner-act]` buttons; `429` handled; XSS escaped; zero web storage; existing `app-live`/`app-md`/`app-links`/`app-surfaces`/`f0482/app-owner-ui`/`f0483/setup-ui` suites green) AND `z-nile/templates/board.html` (all item kinds including live-range charts show `zn talk <address>` + Copy; local owner mode strips `#t=` via `history.replaceState` and launches `POST /api/talk`; `file://` never fetches `/api/talk` and shows owner hint; published mode `model.published === true` or non-loopback host renders zero start controls; legacy minimal DOM stubs pass). | .trackers/z-nile/issues/active/f0432/f0432.md:237 | .trackers/z-nile/issues/active/f0432/check.sh:16 | z-nile/app/live.js:2464 |
| f0432:AC5: `z-nile/skills/zz-rules/SKILL.md` documents `talk` and `app --board`, `acceptance/` contains zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` (`./cmd/znlive`) passes with every new non-test Go file watched in `z-nile/tests/tooling/live-{cli,autostart,livecall}.watch.txt`. | .trackers/z-nile/issues/active/f0432/f0432.md:305 | .trackers/z-nile/issues/active/f0432/check.sh:18 | z-nile/go/cmd/zn/main.go:197 |
| f0432:AC6: none | .trackers/z-nile/issues/active/f0432/f0432.md:374 | .trackers/z-nile/issues/active/f0432/check.sh:10 | z-nile/go/internal/cmd/talk/talk.go:37 |
| f0432:AC7: OC1: On macOS in a human terminal, run `./zn app --owner --open` and `./zn app --owner --board --open`, click Talk on a ticket and on a chart with a one-line question, and confirm a new Terminal (or iTerm) window opens running `zn talk <address>` with no Gatekeeper dialog, displays a `<= 200`-word summary grounded in the context pack, and starts Claude in plan mode. | .trackers/z-nile/issues/active/f0432/f0432.md:377 | .trackers/z-nile/issues/active/f0432/check.sh:12 | z-nile/go/internal/cmd/talk/window.go:31 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0432:AC4 |
| z-nile/app/live.js | f0432:AC4 |
| z-nile/go/cmd/zn/commands.go | f0432:AC1 |
| z-nile/go/cmd/zn/commands_test.go | f0432:AC1 |
| z-nile/go/cmd/zn/conflicts.go | f0432:AC1 |
| z-nile/go/cmd/zn/conflicts_test.go | f0432:AC1 |
| z-nile/go/cmd/zn/main.go | f0432:P1, f0432:AC1, f0432:AC3 |
| z-nile/go/internal/cmd/board/board.go | f0432:AC4 |
| z-nile/go/internal/cmd/board/model.go | f0432:AC4 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0432:AC1 |
| z-nile/go/internal/cmd/guardutil/models.go | f0432:AC1, f0432:AC2 |
| z-nile/go/internal/cmd/talk/address.go | f0432:P1, f0432:AC1 |
| z-nile/go/internal/cmd/talk/context.go | f0432:P1, f0432:AC1, f0432:AC2 |
| z-nile/go/internal/cmd/talk/harness.go | f0432:P1, f0432:AC1, f0432:AC2 |
| z-nile/go/internal/cmd/talk/prompt.go | f0432:P1, f0432:AC2 |
| z-nile/go/internal/cmd/talk/talk.go | f0432:P1, f0432:AC1, f0432:AC2, f0432:AC7 |
| z-nile/go/internal/cmd/talk/talk_test.go | f0432:AC1, f0432:AC2 |
| z-nile/go/internal/cmd/talk/window.go | f0432:AC2, f0432:AC7 |
| z-nile/go/internal/livecmd/appd.go | f0432:AC3 |
| z-nile/go/internal/livecmd/client.go | f0432:AC3 |
| z-nile/go/internal/livecmd/engine.go | f0432:AC3 |
| z-nile/go/internal/livecmd/opts.go | f0432:AC3 |
| z-nile/go/internal/modtest/twins_test.go | f0432:AC1 |
| z-nile/go/internal/web/actions.go | f0432:AC3 |
| z-nile/go/internal/web/approvals.go | f0432:AC3 |
| z-nile/go/internal/web/approvals_test.go | f0432:AC3 |
| z-nile/go/internal/web/talk.go | f0432:AC1, f0432:AC3 |
| z-nile/go/internal/web/talk_test.go | f0432:AC3 |
| z-nile/go/internal/web/web.go | f0432:AC3 |
| z-nile/templates/board.html | f0432:AC4, f0432:AC7 |
| z-nile/tests/lib/cachepaths.luau | f0432:AC1, f0432:AC3 |
