# Review 001: R0169 (final mode)
Inputs: f758316dd (top layer `R0169/1/f0481` finish commit ae6e08851039388969edfdf598df31199f3546e7, origin/main 6179c5bb1); `z-nile/.tracker/rafts/active/R0169/R0169.md`; `z-nile/.tracker/rafts/active/R0169/check.sh`; `z-nile/.tracker/rafts/active/R0169/trace.md`; `z-nile/.tracker/issues/active/f0481/f0481.md`; `z-nile/.tracker/issues/active/f0481/check.sh`; `z-nile/.tracker/issues/active/f0481/guesses.md`; `z-nile/.tracker/issues/active/f0481/acceptance/{refresh-approvals,live-notify,live-page-notify}.spec.luau`; `./zn capture f0481` (2884f722671c97a905b7e9d80faff2564a57049a); `.cache/dispatch/R0169/answered-1.md`; `git diff origin/main...HEAD`

## Traceability (`trace.md`)
- Filled `z-nile/.tracker/rafts/active/R0169/trace.md` from the committed skeleton at finish commit `ae6e08851039388969edfdf598df31199f3546e7` for `f0481:P1`–`f0481:P2`, `f0481:S1`–`f0481:S12`, `f0481:AC1`–`f0481:AC7`, and all 10 changed source files (`z-nile/app/live.js`, `z-nile/engine/approvewalk.luau`, `z-nile/engine/themewrite.luau`, `z-nile/go/cmd/znlive/notify_test.go`, `z-nile/go/cmd/znlive/serve.go`, `z-nile/go/internal/notify/notify.go`, `z-nile/go/internal/notify/notify_test.go`, `z-nile/go/internal/web/approvals.go`, `z-nile/go/internal/web/approvals_test.go`, `z-nile/tests/tooling/app-live.node.js`). Also verified changed tooling spec `z-nile/tests/tooling/theme-write.spec.luau` (serves `f0481:P1, f0481:S1, f0481:AC2, f0481:AC5`).
- `./zn trace R0169 --check` passes (`ok: R0169`).
- `f0481:AC6: (none)` and `f0481:AC7: (none)` (derived from the empty `### Judged` and `### Observed` sections) are explicitly marked vacuous in every cell (`zz-review/trace-cells-say-when-vacuous`, `zz-review/trace-cells-cite-their-own-proof`).
- Proofs not directly citable via `:: <case>` in `trace.md` due to `trace.luau`'s single-line/comma matching (`zz-review/trace-cells-cite-their-own-proof`): `z-nile/.tracker/issues/active/f0481/acceptance/refresh-approvals.spec.luau:52` (opens `it(` on line 52 with case title `"writes approvals.json across projects on board and sync, pokes approvals then themes, and skips unchanged"` on line 53, containing commas), which runs via `z-nile/.tracker/issues/active/f0481/check.sh:11` and is recorded green in `results.txt:6-7`; and `z-nile/tests/tooling/theme-write.spec.luau:440` (opens `it(` on line 440 with case title `"board and sync refresh unscoped approvals.json first, skip unchanged, preserve on error, and respect themesAfter"` on line 441), which runs via `z-nile/.tracker/issues/active/f0481/check.sh:14` and is recorded green in `results.txt:150`.

## Design checks for `f0481` (unreviewed `normal` design)
- **Guesses**: `f0481/guesses.md` records `G1 (design, 2026-11-29): risk of f0481 Chose: normal Why: Adds debounced read-only refresh and non-blocking outbound webhooks in znlive with no tracker write path`. No unrecorded judgement calls or scope reductions.
- **Rules and mutants**: all 12 behavioural rules in the Design have rows in `f0481.md:190-203` with concrete mutants and explanations.
- **Unknowns**: `E1` (`go test -count=1 ./internal/web ./internal/live` + `httptest.NewTLSServer`), `E2` (`affected` and `grep -rlF` confirming no promoted spec conflicts), and `E3` (`TestHTTPOffByDefault` log substring check) are documented in `f0481.md:166-172`.
- **Acceptance criteria**: AC1–AC5 map 1:1 to `check "AC1: ..."`–`check "AC5: ..."` in `f0481/check.sh` and fail without the implementation.
- **Completeness & Regressions**: verified main-checkout vs worktree guards, `inThemesAfter` recursion guard around scoped `approve <scope> --queue`, symlink and size caps (`O_NOFOLLOW`, 8 MiB on facts, 64 KiB on `notify.toml`), control-char rejection in `CollectWaiting`, 2 s timeout and non-HTTPS redirect rejection in `notify`, and baseline suppression + deduplication in `live.js`. `Overrides: none` confirmed via `lune run z-nile/affected` and `grep -rlF` across `z-nile/tests/acceptance/`.
- **Architecture, Scalability, Maintainability, Usability, Raft coherence, Executability**: single-member feature raft `R0169` agrees with `f0481.md`; `web.CollectWaiting` reuses `Handler.readFacts` and `Handler.readThemes` ("one reader per format"); `notify.ParseConfig` and `notify.FormatCard` are pure over texts/structs with file/network edges in `Notifier.Sync`; `z-nile/engine/main.luau` and `z-nile/app/index.html` are untouched.
- **Scope fidelity**: compared against `./zn capture f0481` (`2884f722671c97a905b7e9d80faff2564a57049a`); title, `## Problem`, `## Non-goals`, and `## Solution` match the capture word for word, and `idea-review-001 F4` carries `Ruled (user, 2026-11-29): Keep all three webhook formats (Slack Block Kit, Discord, and ntfy.sh), selected by the webhook URL's host.`
- **Level check**: `f0481` is appropriately `risk: normal` with a complete full design; no `Level:` raise is warranted.

## Code checks (`git diff origin/main...HEAD`)
1. **Correctness**:
   - `./zn check f0481` passed (`5/5 criteria passed`: AC1 Go tests `./internal/notify ./internal/web ./cmd/znlive`, AC2 `refresh-approvals.spec.luau`, AC3 `live-notify.spec.luau`, AC4 `live-page-notify.spec.luau`, AC5 `app-cli`, `app-copy`, `app-links`, `app-md`, `approval-facts`, `approve-walk`, `theme-write`, `units-write`).
   - `go test -v -count=1 ./internal/notify ./internal/web ./cmd/znlive`, `go vet ./...`, `gofmt -l .`, `stylua --check`, `selene`, `lune run z-nile/watch-check`, `node z-nile/tests/tooling/app-live.node.js z-nile/app`, and `./zn promote-check R0169` all passed.
2. **Sequestration**:
   - `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` lists:
     - `A z-nile/.tracker/issues/active/f0481/acceptance/watch.txt`: generated by `./zn finish` (`zz-review/finish-watch-is-generated`), matching the 10 changed source files of the layer.
     - `M z-nile/.tracker/issues/active/f0481/acceptance/refresh-approvals.spec.luau` and `M z-nile/.tracker/issues/active/f0481/check.sh`: user-authorized sequestered edits ruled in `.cache/dispatch/R0169/answered-1.md` (Q1 Option B and Q2 Option B, 2026-11-29) and recorded in `R0169.md:59-61` and `f0481.md:229`. Because those two files are part of `f0481`'s contract hash, `./zn guesses R0169` and `./zn approve f0481 --check` report `changed since approval (check.sh, refresh-approvals.spec.luau)`, so `./zn done R0169` will wait for the owner's `./zn approve f0481` re-approval before landing.
3. **Weak tests**:
   - Go unit/integration tests and Luau acceptance/tooling specs test real HTTPS delivery via `httptest.NewTLSServer`, 500 and >2 s timeout retry paths, `notified.tsv` persistence across restart, symlink/control-char/non-HTTPS refusals, single-log deduplication, `themewrite.refresh` unchanged skip and failure preservation, and Node VM DOM/Notification/EventSource interactions without wall-clock flakiness or unseeded randomness.
4. **Design adherence**:
   - Code matches `f0481`'s Design and `R0169`'s Whole-raft design, with the two user-authorized sequestered test fixes recorded in `f0481.md:229` and `R0169.md:59-61`.
5. **Architecture rules**:
   - `--!strict` is line 1 of every touched Luau file; acceptance specs require only via `@lune` and `@tests` aliases; all new Go packages use standard library only, `gofmt` and `go vet` clean, with documented exports, owned goroutine (`runNotifier` waited on `<-notifyDone` in `serve`), and 2 s request context deadlines.
6. **Performance**:
   - `approvewalk.refreshAll` skips run creation, file writes, and daemon pokes when waiting `(id, hash)` pairs match existing unscoped `approvals.json`.
   - `runNotifier` runs off the request path in a background goroutine triggered only on `approvals` and `themes` pokes, with a 2 s timeout per webhook POST.
7. **Judged criteria**:
   - None (`f0481.md` has `### Judged: (none)`).
8. **Repository safety**:
   - Checked against `zz-test`'s "Caught only by review" list: all specs run inside `.cache` fixtures (`trackerfix.new`, `live.with`, `.cache/f0481-page-notify`) using `fixlib.git`/`fixlib.exec` and loopback-only `httptest.NewTLSServer`; no guard or fence file is touched or weakened.
9. **Everything in the first round**:
   - Reviewed all 26 changed files in `git diff origin/main...HEAD`; zero code or design defects remain.
10. **Lessons**:
    - Searched `zz-review`, `z-design`, and `zz-test` lessons; `./zn lessons --check` passed (`656 lessons, 4676 harvest entries, ok`).
11a. **A ruling line in the diff**:
    - No `shipped:` or `Ruled (user, ...)` line was added by this branch's diff.
11. **Bounded commands**:
    - No script, spec, or `check.sh` in the diff starts an unbounded process (`live-notify.spec.luau` kills its child `sleep 30` pid before exiting and runs inside the jailed spec runner's sweeper).
12. **Regressions and the Overrides check**:
    - `Overrides: none` holds: `git diff origin/main...HEAD` modifies zero files under `tests/acceptance/`.

## Judged criteria (final mode)
none

Verdict: approve
