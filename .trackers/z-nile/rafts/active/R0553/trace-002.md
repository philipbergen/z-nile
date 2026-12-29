# Trace: R0553

Commit: 272346aa46280f0c96543ee7038a7ccc121613b4

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0446:P1: `./zn metrics` is a fixed report that prints cost per issue (lines, agent minutes, tokens), totals by type, spend by phase, design-review cost per round, review rounds per raft, design rounds per issue, size estimates, and a rework rate by lines, issues and agent time. | .trackers/z-nile/issues/active/f0446/f0446.md:191 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/stats/stats.go:15 |
| f0446:P2: Only defect tickets count as rework, so work redone after a review finding or a send-back is not measured. | .trackers/z-nile/issues/active/f0446/f0446.md:209 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:28 |
| f0446:P3: Spend rows and the live layer's events carry the model, tokens, AI seconds and wall seconds, but no CLI-reported dollars, no lines, no machine time for gates, no counts of gate runs or landings, no `work profile` (`c0433`), no `skills_sha` (the short git tree hash of `z-nile/skills/` and `z-nile/templates/prompt.md`), and no mark of first pass or rework. | .trackers/z-nile/issues/active/f0446/f0446.md:145 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/spendutil/buffer.go:22 |
| f0446:P4: The report does not give the time from idea to landed, the time in each stage, or the time waiting for the owner against the time waiting for a worker. | .trackers/z-nile/issues/active/f0446/f0446.md:211 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/stats/collect.go:404 |
| f0446:P5: The report does not give `cache_hit_pct` (cached input tokens divided by total input tokens), the share of findings found in the first review round, or the share of guesses approved unchanged. | .trackers/z-nile/issues/active/f0446/f0446.md:210 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:633 |
| f0446:P6: A person cannot pick a measure, what it is divided by, a slice (including `work profile` and `skills_sha`) or a time range, cannot keep a view to open again later, and no chart updates when a step forward is recorded. | .trackers/z-nile/issues/active/f0446/f0446.md:226 | .trackers/z-nile/issues/active/f0446/check.sh:29 | z-nile/app/live.js:4381 |
| f0446:S1: Every recorded step forward carries these base measures as totals that add up: list-price dollars; tokens in, out and cached; AI time, wall-clock time and machine time for gates; lines added, removed and changed. | .trackers/z-nile/issues/active/f0446/f0446.md:145 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/spendutil/ledger.go:18 |
| f0446:S2: Every recorded step forward also carries counts of tickets by type (feature, chore, defect), review rounds, findings, guesses, send-backs, gate runs and landings, plus `skills_sha` (the short git tree hash of `z-nile/skills/` and `z-nile/templates/prompt.md` at the commit the step ran on). | .trackers/z-nile/issues/active/f0446/f0446.md:174 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/stats/collect.go:35 |
| f0446:S3: The dollars of a step are the list-price cost claimed by the AI CLI itself (with no custom price-table estimation, and no dollar figure when a CLI reports none), and every dollar figure shown is labelled as list price. | .trackers/z-nile/issues/active/f0446/f0446.md:166 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/guardutil/sessionread.go:33 |
| f0446:S4: Every step is marked first pass or rework, and rework is one of three kinds shown apart and summed: work after a review finding, work after a send-back, and a defect ticket charged to the ticket that caused it. | .trackers/z-nile/issues/active/f0446/f0446.md:209 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:68 |
| f0446:S5: Every base measure and rework percent can be sliced by time (hour, day, week, month, year), ticket type, risk level, tributary, project, stage, model and alias, CLI and worker, first pass against rework, `skills_sha`, and `work profile` (the profile name `c0433` writes on each spend row, with rows carrying no name shown as `"none"`). | .trackers/z-nile/issues/active/f0446/f0446.md:202 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:349 |
| f0446:S6: The stats compute and expose `cache_hit_pct` (cached input tokens divided by total input tokens, derived from the recorded tokens in, out and cached) across every slice. | .trackers/z-nile/issues/active/f0446/f0446.md:210 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:789 |
| f0446:S7: The stats give any measure per unit of time, any measure per ticket by type, the rework percent of every measure, and cost per landed line (total list-price dollars divided by total lines added, removed and changed on landed tickets). | .trackers/z-nile/issues/active/f0446/f0446.md:203 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:565 |
| f0446:S8: The stats give the time from idea to landed, the time in each stage, and the time waiting for the owner against the time waiting for a worker. | .trackers/z-nile/issues/active/f0446/f0446.md:211 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/stats/collect.go:404 |
| f0446:S9: The stats give the share of findings found in the first review round and the share of guesses approved unchanged. | .trackers/z-nile/issues/active/f0446/f0446.md:211 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/cmd/stats/collect.go:355 |
| f0446:S10: A person picks a measure, what it is divided by, a slice and a time range and sees the chart. | .trackers/z-nile/issues/active/f0446/f0446.md:226 | .trackers/z-nile/issues/active/f0446/check.sh:29 | z-nile/app/live.js:4479 |
| f0446:S11: A person can keep a view and open it again later. | .trackers/z-nile/issues/active/f0446/f0446.md:212 | .trackers/z-nile/issues/active/f0446/check.sh:27 | z-nile/go/internal/stats/views.go:44 |
| f0446:S12: Every open chart updates when a step forward is recorded, without a reload. | .trackers/z-nile/issues/active/f0446/f0446.md:247 | .trackers/z-nile/issues/active/f0446/check.sh:29 | z-nile/app/live.js:7205 |
| f0446:AC1: `z-nile/go` passes `gofmt -l`, `go vet ./...`, stdlib-only `go.mod`, exported doc-comment AST checks, pure `internal/stats` zero-I/O imports, `internal/web` zero-`cmd`/zero-`os/exec`/zero-`os.WriteFile` imports, zero `.luau`/`lunepin`/`perl`/`os.Chdir` in new files, exhaustive hook wiring (including `god.stats` mock removed from `z-nile/app/index.html`), and Go unit suites across `internal/stats`, `internal/trackerfmt`, `internal/cmd/spendutil`, `internal/cmd/record`, `internal/cmd/spend`, `internal/cmd/stats`, `internal/live`, `internal/web`, `internal/livecmd`, and `cmd/zn`. | .trackers/z-nile/issues/active/f0446/f0446.md:382 | .trackers/z-nile/issues/active/f0446/check.sh:23 | z-nile/go/internal/stats/types.go:1 |
| f0446:AC2: End-to-end native Go `./zn spend`, `./zn record`, and `./zn stats` verify 22-column (preserving `c0433` col-12 `work_profile`), 13-column, and 12-column backwards-compatible `spend.d/*.tsv`, CLI-reported `list_usd` (nil when absent, never estimated, every dollar figure labelled `list price`), `tokens_in`/`tokens_out`/`tokens_cached` and `cache_hit_pct` across every slice (including Agy `cache_read_tokens`, Claude `cache_read_input_tokens`, Kimi `inputCacheRead`), `ai_seconds`/`wall_seconds`/`gate_seconds`, `lines_added`/`lines_removed`/`lines_changed`, all ticket/review/finding/guess/send-back/gate-run/landing counts, deterministic `skills_sha`, `work_profile` defaulting to `"none"`, first-pass vs 3-kind rework (`review-finding`, `send-back`, `defect` charged to `fixes:` target) shown apart and summed + `rework_pct` of every measure, all 13 slices, all 11 `divide_by` denominators including `cost_per_landed_line`, lifecycle & wait durations (`idea_to_landed_seconds`, `stage_seconds`, `owner_wait_seconds`, `worker_wait_seconds`), `first_round_finding_share`, `unchanged_guess_share`, and explicit raft measure/slice refusal naming the 2026-11-21 ruling. | .trackers/z-nile/issues/active/f0446/f0446.md:383 | .trackers/z-nile/issues/active/f0446/check.sh:25 | z-nile/go/internal/stats/query.go:670 |
| f0446:AC3: End-to-end native Go `znlive` daemon + `./zn stats` saved views + HTTP routes verify additive `zn live emit` telemetry fields, `GET /api/stats` (`absent`/`unreadable`/`ok`, `ETag`/`304`, symlink `O_NOFOLLOW` refusal, FIFO non-hang, zero path leakage, `POST` -> `405`), `POST /api/stats/views` (same-origin `Host`/`Origin`/`Sec-Fetch-Site` `403`, `64 KiB` `413`, strict JSON `400`, raft refusal, atomic save/delete persisted across `./zn stats --views`/`--view`/`--save`/`--delete-view` and SSE `stats-views` poke), and `./zn stats --refresh` emitting live update events. | .trackers/z-nile/issues/active/f0446/f0446.md:384 | .trackers/z-nile/issues/active/f0446/check.sh:27 | z-nile/go/internal/web/stats.go:111 |
| f0446:AC4: Browser God View slide-in On-Screen Stats Pane (`god.stats` registered live in `z-nile/app/live.js`, `<script data-mock="god.stats">` deleted from `z-nile/app/index.html`) passes `node --test` verifying zero `localStorage`/`sessionStorage`/`cookie`, `R.stats` pure query engine and inline SVG chart rendering across measures/divide-by/slices/3-kind rework/`cache_hit_pct`/list-price labels/lifecycle/quality shares/10 Done Timeline presets + custom range/raft refusal, synchronous `data-stats-scope` updates on filter/timeline/ticket/raft selection (raft scoped to member tickets), saved view save/reopen/delete via `POST /api/stats/views` with XSS escaping, live SSE `/api/events` auto-refresh without reload (`304` no-repaint vs `200` redraw), WCAG 2.1 AA contrast & zero color literals/purple/opacity across `STATS_RULES` in light and dark themes, `"Stats: live"` over `http:` vs `data-not-live="god.stats"` / `"Stats: simulated"` over `file:`, and zero eager `/api/stats` fetch when the Stats Pane is closed or on Approvals. | .trackers/z-nile/issues/active/f0446/f0446.md:385 | .trackers/z-nile/issues/active/f0446/check.sh:29 | z-nile/app/live.js:4499 |
| f0446:AC5: `z-nile/skills/zz-rules/SKILL.md` and `z-nile/skills/zz-stats/SKILL.md` document `./zn stats`, `.trackers/z-nile/issues/f0446/acceptance/` contains zero `.luau`/`.spec.luau` files, and `TestLiveSpecsWatchEveryGoSource` (`./cmd/znlive`) passes with every new non-test Go file watched. | .trackers/z-nile/issues/active/f0446/f0446.md:386 | .trackers/z-nile/issues/active/f0446/check.sh:31 | z-nile/go/cmd/zn/main.go:203 |
| f0446:AC6: JC1: God View slide-in On-Screen Stats Pane (`god.stats`) visual clarity and legibility in light and dark themes. Rubric: pass when a reader opening `.gv-stats-pane` inside God View can immediately see the active scope (selected ticket/raft members or filtered river), pick a measure, denominator, slice, and range/timeline preset, read list-price labels on dollar metrics, distinguish first-pass vs the three rework kinds without relying on color alone, and save/reopen a view with no clipped labels or overflow. Fail on ambiguous dollar wording, missing rework-kind separation, or unreadable contrast. Ruled by the final reviewer. | .trackers/z-nile/issues/active/f0446/f0446.md:389 | .trackers/z-nile/issues/active/f0446/check.sh:29 | z-nile/app/live.js:4802 |
| f0446:AC7: OC1: Run `./zn app --open`, open God View's slide-in **On-Screen Stats** pane, filter by project/tributary and a Done Timeline preset (e.g. `quarter`), click a ticket or raft to verify scope updates, pick `list_usd` divided by `landed_line` sliced by `stage`, save the view, reload the page, reopen the saved view, then run `./zn stats --refresh` in another terminal and observe the open chart update without reloading. | .trackers/z-nile/issues/active/f0446/f0446.md:392 | .trackers/z-nile/issues/active/f0446/check.sh:29 | z-nile/app/live.js:5830 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | f0446:AC1, f0446:AC4 |
| z-nile/app/live.js | f0446:P6, f0446:S10, f0446:S11, f0446:S12, f0446:AC4, f0446:AC6, f0446:AC7 |
| z-nile/go/cmd/zn/commands.go | f0446:AC1, f0446:AC2 |
| z-nile/go/cmd/zn/commands_test.go | f0446:AC1 |
| z-nile/go/cmd/zn/conflicts.go | f0446:AC1, f0446:AC2 |
| z-nile/go/cmd/zn/conflicts_test.go | f0446:AC1 |
| z-nile/go/cmd/zn/main.go | f0446:AC1, f0446:AC2, f0446:AC5 |
| z-nile/go/cmd/zn/wave_b2.go | f0446:AC1, f0446:AC2 |
| z-nile/go/internal/cmd/board/board.go | f0446:S1, f0446:S12, f0446:AC2 |
| z-nile/go/internal/cmd/commit/commit.go | f0446:S1, f0446:S12, f0446:AC2 |
| z-nile/go/internal/cmd/deliveryutil/derivedspend.go | f0446:S1, f0446:AC2 |
| z-nile/go/internal/cmd/done/done.go | f0446:S1, f0446:S12, f0446:AC2 |
| z-nile/go/internal/cmd/finish/finish.go | f0446:S1, f0446:S12, f0446:AC2 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0446:AC1 |
| z-nile/go/internal/cmd/guardutil/sessionread.go | f0446:P3, f0446:S1, f0446:S3, f0446:S6, f0446:AC2 |
| z-nile/go/internal/cmd/record/record.go | f0446:S1, f0446:S2, f0446:AC2 |
| z-nile/go/internal/cmd/spend/spend.go | f0446:S1, f0446:S12, f0446:AC2 |
| z-nile/go/internal/cmd/spendutil/buffer.go | f0446:P3, f0446:S1, f0446:AC2 |
| z-nile/go/internal/cmd/spendutil/costrow.go | f0446:S2, f0446:S4, f0446:AC2 |
| z-nile/go/internal/cmd/spendutil/ledger.go | f0446:S1, f0446:AC2 |
| z-nile/go/internal/cmd/stats/collect.go | f0446:P4, f0446:P5, f0446:S2, f0446:S8, f0446:S9, f0446:AC2 |
| z-nile/go/internal/cmd/stats/facts.go | f0446:S11, f0446:S12, f0446:AC3 |
| z-nile/go/internal/cmd/stats/stats.go | f0446:P1, f0446:S10, f0446:S11, f0446:AC2, f0446:AC3 |
| z-nile/go/internal/cmd/stats/stats_test.go | f0446:AC1, f0446:AC2 |
| z-nile/go/internal/cmd/sync/sync.go | f0446:S1, f0446:S12, f0446:AC2 |
| z-nile/go/internal/live/ops.go | f0446:P3, f0446:S1, f0446:S2, f0446:AC3 |
| z-nile/go/internal/live/types.go | f0446:P3, f0446:S1, f0446:S2, f0446:AC3 |
| z-nile/go/internal/livecmd/appd.go | f0446:AC1, f0446:AC3 |
| z-nile/go/internal/livecmd/opts.go | f0446:S1, f0446:S2, f0446:AC3 |
| z-nile/go/internal/stats/query.go | f0446:P2, f0446:P5, f0446:S4, f0446:S5, f0446:S6, f0446:S7, f0446:S8, f0446:S9, f0446:AC2 |
| z-nile/go/internal/stats/stats_test.go | f0446:AC1, f0446:AC2 |
| z-nile/go/internal/stats/types.go | f0446:S1, f0446:S2, f0446:AC1, f0446:AC2 |
| z-nile/go/internal/stats/views.go | f0446:S11, f0446:AC3 |
| z-nile/go/internal/trackerfmt/spend.go | f0446:P3, f0446:S1, f0446:AC2 |
| z-nile/go/internal/web/approvals.go | f0446:AC1, f0446:AC3 |
| z-nile/go/internal/web/approvals_test.go | f0446:AC1, f0446:AC3 |
| z-nile/go/internal/web/stats.go | f0446:S11, f0446:S12, f0446:AC1, f0446:AC3 |
| z-nile/go/internal/web/stats_test.go | f0446:AC1, f0446:AC3 |
| z-nile/go/internal/web/web.go | f0446:AC1, f0446:AC3 |
| z-nile/tests/lib/cachepaths.luau | f0446:AC1 |
