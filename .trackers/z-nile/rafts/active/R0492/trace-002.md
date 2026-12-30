# Trace: R0492

Commit: 12be4c255f24e9d6f986a1682844b2136309c4e5

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0426:P1: On 2026-11-21 at 04:38 PST the owner's Mac kernel-panicked with "zone map exhausted … likely due to memory leak in zone [data.kalloc.1024]" at 20,764,352 elements in use. | .trackers/z-nile/issues/active/d0426/d0426.md:70 | .trackers/z-nile/issues/active/d0426/check.sh:42 | z-nile/go/internal/kzone/kzone.go:28 |
| d0426:P2: Each `z-nile/check.sh --affected` run adds about 3,400 to 4,900 in-use elements to `data.kalloc.1024` (as read by `zprint`) that do not come back after minutes of rest and that only a reboot frees. | .trackers/z-nile/issues/active/d0426/d0426.md:105 | .trackers/z-nile/issues/active/d0426/check.sh:44 | z-nile/lib/kzone.sh:15 |
| d0426:P3: That measurement is of a whole gate run (format, lint, type checks, Rojo builds, the Go build, vet and test stages, and the specs), so it does not show which stage leaks. | .trackers/z-nile/issues/active/d0426/d0426.md:29 (bisection split to follow-up per Scope decision 2026-12-22; leak-check script delivered here) | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:1 |
| d0426:P4: Nothing in the gate, the spec runner, the worker's stop message or the board reads or shows that count, so no session learns the zone is filling before the machine panics. | .trackers/z-nile/issues/active/d0426/d0426.md:105 | .trackers/z-nile/issues/active/d0426/check.sh:44 | z-nile/tests/run.luau:482, z-nile/go/internal/cmd/work/cmd.go:534, z-nile/go/internal/cmd/board/facts.go:85, z-nile/go/internal/livecmd/appd.go:93 |
| d0426:P5: The operation that leaks is not named: batches of 100 to 300 plain process spawns, sandbox-exec runs, git init/clone/worktree add, file creation and deletion, lune starts, ptys, flock and znlive daemon operations each added nothing. | .trackers/z-nile/issues/active/d0426/d0426.md:29 (root-cause bisection deferred to follow-up per Scope decision 2026-12-22; leak-check script delivered here) | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:42 |
| d0426:P6: No skill tells workers and reviewers to limit gate runs, so every session and worker on the machine adds to the same count. | .trackers/z-nile/issues/active/d0426/d0426.md:141 | .trackers/z-nile/issues/active/d0426/check.sh:48 | z-nile/lib/kzone.sh:15 |
| d0426:S1: Before starting, the gate and the spec runner read the in-use count of `data.kalloc.1024`: above the warning level they print one line saying a reboot is due and how full the zone is, and above the refuse level they do not start and say to reboot. | .trackers/z-nile/issues/active/d0426/d0426.md:105 | .trackers/z-nile/issues/active/d0426/check.sh:44 | z-nile/lib/kzone.sh:15, z-nile/tests/run.luau:482, z-nile/go/internal/kzone/kzone.go:106 |
| d0426:S2: Where the count cannot be read (no `zprint`, another OS), the gate and the spec runner print nothing about it and run as they do today. | .trackers/z-nile/issues/active/d0426/d0426.md:70 | .trackers/z-nile/issues/active/d0426/check.sh:43 | z-nile/go/internal/kzone/kzone.go:107, z-nile/go/internal/kzone/kzone.go:154 |
| d0426:S3: The warning and refuse levels are settings whose defaults are both below 20,764,352, the count at which this machine panicked. | .trackers/z-nile/issues/active/d0426/d0426.md:70 | .trackers/z-nile/issues/active/d0426/check.sh:42 | z-nile/go/internal/kzone/kzone.go:22, z-nile/go/internal/host/settings.go:41 |
| d0426:S4: One command prints the current count and both levels, and the worker's stop message and the board show the same three numbers. | .trackers/z-nile/issues/active/d0426/d0426.md:97 | .trackers/z-nile/issues/active/d0426/check.sh:45 | z-nile/go/internal/cmd/kzone/kzone.go:25, z-nile/go/internal/cmd/work/cmd.go:534, z-nile/go/internal/cmd/board/collect.go:834, z-nile/go/internal/web/web.go:349 |
| d0426:S5: This work names the leaking operation: the ticket records which gate operation leaks, where it runs (a gate stage, the spec runner, or a spec's own fixture code), and the meter readings from the bisection that show it. | .trackers/z-nile/issues/active/d0426/d0426.md:29 (deferred to follow-up ticket per Scope decision 2026-12-22) | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:1 |
| d0426:S6: This work also removes the leak: the code the bisection names is changed so the gate no longer performs that operation, or performs it in a way that does not leak. | .trackers/z-nile/issues/active/d0426/d0426.md:29 (deferred to follow-up ticket per Scope decision 2026-12-22) | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:45 |
| d0426:S7: A leak check reads the zone's in-use count, runs `z-nile/check.sh --affected` three times in a row with no other gate running on the machine, waits five minutes after the last run ends, and reads the count again. | .trackers/z-nile/issues/active/d0426/d0426.md:133 | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:7 |
| d0426:S8: The leak check passes only if the second reading is at most 1,000 elements above the first, which is under a tenth of the 10,200 or more that three runs of today's gate add. | .trackers/z-nile/issues/active/d0426/d0426.md:133 | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:63 |
| d0426:S9: The leak check prints both readings, the difference and the 1,000 limit, and the work is not done until it passes on the owner's machine. | .trackers/z-nile/issues/active/d0426/d0426.md:29 (script delivered here; running to pass on a quiet Mac deferred to follow-up per Scope decision 2026-12-22) | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:58 |
| d0426:S10: From the first merge of this work, the zz-test, zz-execute and zz-review skills tell workers and reviewers to run targeted spec files while iterating and the gate once, with one gate at a time on the machine. | .trackers/z-nile/issues/active/d0426/d0426.md:141 | .trackers/z-nile/issues/active/d0426/check.sh:48 | z-nile/lib/kzone.sh:15 |
| d0426:S11: The change that makes the leak check pass also removes that guidance from the skills, so the guidance is gone from all three when the work is done. | .trackers/z-nile/issues/active/d0426/d0426.md:29 (deferred to follow-up ticket + c0545/docs narrowing chore per Scope decision 2026-12-22) | .trackers/z-nile/issues/active/d0426/check.sh:48 | z-nile/lib/kzone.sh:15 |
| d0426:AC1: `internal/kzone` parses `data.kalloc.1024`, resolves defaults/TOML/env thresholds (`5000000`/`10000000` defaults, `[kzone]` in `origin/main:z-nile/settings.toml` ignoring working-tree edits, `ZN_KZONE_WARN`/`ZN_KZONE_REFUSE` override with invalid/zero fallback), handles malformed settings on stderr (never stdout), and reports unavailable cleanly. | .trackers/z-nile/issues/active/d0426/d0426.md:70 | .trackers/z-nile/issues/active/d0426/check.sh:42 | z-nile/go/internal/kzone/kzone.go:49, z-nile/go/internal/host/settings.go:149 |
| d0426:AC2: `./zn kzone` prints count and both levels, supports `--json` and `--guard` (silent exit 0 when unavailable or below warn, warning on stderr + exit 0 at/above warn, refusal on stderr + exit 1 at/above refuse), and works inside non-`z-nile` git repos and outside any git repo. | .trackers/z-nile/issues/active/d0426/d0426.md:97 | .trackers/z-nile/issues/active/d0426/check.sh:43 | z-nile/go/internal/cmd/kzone/kzone.go:25, z-nile/go/cmd/zn/main.go:424 |
| d0426:AC3: `z-nile/tests/run.luau` runs `zn kzone --guard` (refuse, warn, ok) inside its outer `ZN_MEASURED ~= "1"` block before `zn run --time 3600`, and `z-nile/lib/kzone.sh` delegates to `zn kzone --guard` so `z-nile/check.sh` honors `[kzone]` from `origin/main:z-nile/settings.toml`. | .trackers/z-nile/issues/active/d0426/d0426.md:105 | .trackers/z-nile/issues/active/d0426/check.sh:44 | z-nile/tests/run.luau:482, z-nile/lib/kzone.sh:15 |
| d0426:AC4: `./zn work next` writes the `data.kalloc.1024: <count> (warn <warn>, refuse <refuse>)` line on stderr for Stops messages when readable (keeping stdout pure per `Decided with the user (2026-12-24)`) and omits it when unavailable, keeping `testdata/decisions.jsonl` green. | .trackers/z-nile/issues/active/d0426/d0426.md:113 | .trackers/z-nile/issues/active/d0426/check.sh:45 | z-nile/go/internal/cmd/work/cmd.go:534 |
| d0426:AC5: static `./zn board` (`Model.Kzone` + `z-nile/templates/board.html`) and live `znlive` (`/api/state` `kzone` field + `z-nile/app/{index.html,live.js}`) expose and render the same three kzone numbers when available, hide/omit when unavailable and on `file://`, survive `renderTop()`, add no new HTTP route, and use zero purple. | .trackers/z-nile/issues/active/d0426/d0426.md:120 | .trackers/z-nile/issues/active/d0426/check.sh:46 | z-nile/go/internal/cmd/board/facts.go:85, z-nile/templates/board.html:715, z-nile/go/internal/livecmd/appd.go:93, z-nile/go/internal/web/web.go:349, z-nile/app/index.html:71, z-nile/app/live.js:3247 |
| d0426:AC6: `z-nile/scripts/kzone-leak-check.sh` runs 3 gate passes (supporting multi-word `KZONE_GATE_CMD`), waits (default `300` s), prints both readings, diff, and limit (default `1000`), exits `0` iff `diff <= limit` (checked at exact `limit` and `limit + 1`), and fails non-zero on gate failure or unreadable count. | .trackers/z-nile/issues/active/d0426/d0426.md:133 | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:7 |
| d0426:AC7: `z-nile/skills/zz-execute/SKILL.md` and `z-nile/skills/zz-review/SKILL.md` add single-gate guidance (keeping `zz-test` intact), `acceptance/` holds zero `.luau` files, and `gofmt`, `go vet`, `sigguard`, and `go test` pass on touched Go packages. | .trackers/z-nile/issues/active/d0426/d0426.md:141 | .trackers/z-nile/issues/active/d0426/check.sh:48 | z-nile/go/internal/kzone/kzone.go:1 |
| d0426:AC8: none | .trackers/z-nile/issues/active/d0426/d0426.md:251 | .trackers/z-nile/issues/active/d0426/check.sh:48 | z-nile/go/internal/kzone/kzone.go:1 |
| d0426:AC9: OC1: After the leak-fix follow-up lands, run `z-nile/scripts/kzone-leak-check.sh` on a quiet Mac with no other gates running (default 3 × `z-nile/check.sh --affected` + 5 min wait + `<= 1,000` limit). | .trackers/z-nile/issues/active/d0426/d0426.md:254 | .trackers/z-nile/issues/active/d0426/check.sh:47 | z-nile/scripts/kzone-leak-check.sh:1 |
| d0426:AC10: OC2: Open `./zn board` and `znlive` in a browser on macOS to verify `#kzone-badge` matches `kzone-mockup.html` in light and dark themes with zero purple. | .trackers/z-nile/issues/active/d0426/d0426.md:254 | .trackers/z-nile/issues/active/d0426/check.sh:46 | z-nile/templates/board.html:132, z-nile/app/index.html:71 |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html | d0426:AC5, d0426:AC10 |
| z-nile/app/live.js | d0426:AC5, d0426:P4, d0426:S4 |
| z-nile/go/cmd/zn/commands.go | d0426:AC2, d0426:S4 |
| z-nile/go/cmd/zn/commands_test.go | d0426:AC2, d0426:AC7 |
| z-nile/go/cmd/zn/conflicts_test.go | d0426:AC2, d0426:AC7 |
| z-nile/go/cmd/zn/front.go | d0426:AC2 |
| z-nile/go/cmd/zn/main.go | d0426:AC2, d0426:S4 |
| z-nile/go/internal/cmd/board/collect.go | d0426:AC5, d0426:S4 |
| z-nile/go/internal/cmd/board/facts.go | d0426:AC5, d0426:P4, d0426:S4 |
| z-nile/go/internal/cmd/board/model.go | d0426:AC5, d0426:S4 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | d0426:AC2, d0426:AC7 |
| z-nile/go/internal/cmd/kzone/kzone.go | d0426:AC2, d0426:S4 |
| z-nile/go/internal/cmd/kzone/kzone_test.go | d0426:AC2, d0426:AC7 |
| z-nile/go/internal/cmd/work/cmd.go | d0426:AC4, d0426:P4, d0426:S4 |
| z-nile/go/internal/goaffected/goaffected.go | d0426:AC3, d0426:AC7 |
| z-nile/go/internal/host/settings.go | d0426:AC1, d0426:S3 |
| z-nile/go/internal/host/settings_test.go | d0426:AC1, d0426:AC7 |
| z-nile/go/internal/kzone/kzone.go | d0426:AC1, d0426:P1, d0426:S1, d0426:S2, d0426:S3 |
| z-nile/go/internal/kzone/kzone_test.go | d0426:AC1, d0426:AC3, d0426:AC7 |
| z-nile/go/internal/livecmd/appd.go | d0426:AC5, d0426:P4, d0426:S4 |
| z-nile/go/internal/livecmd/kzone_cache_test.go | d0426:AC5, d0426:AC7 |
| z-nile/go/internal/web/web.go | d0426:AC5, d0426:S4 |
| z-nile/lib/kzone.sh | d0426:AC3, d0426:P2, d0426:S1 |
| z-nile/scripts/kzone-leak-check.sh | d0426:AC6, d0426:AC9, d0426:S7, d0426:S8, d0426:S9 |
| z-nile/templates/board.html | d0426:AC5, d0426:AC10, d0426:S4 |
| z-nile/tests/run.luau | d0426:AC3, d0426:P4, d0426:S1 |
| z-nile/tests/tooling/app-live.node.js | d0426:AC5 |
