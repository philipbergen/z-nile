# Trace: R0343

Commit: e3bf162dc81d0a992af8e3c5d8e853be218808ec

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0630:P1: `z-nile/app/index.html` and `z-nile/app/live.js` split navigation across a 12-view left-rail layout and siloed project views instead of rendering all cross-project and cross-tributary work on one single-screen God View Control Center. |  |  |  |
| f0630:P2: The app lacks top-bar filters combining Project (rendered as non-purple color/symbol badges on nodes rather than project silos), Tributary (merging same-named tributaries across projects into one shared column), State (`done`, `active`, `blocked`, `future`), and a Done Timeline Picker offering `week`, `month`, `quarter`, `half`, `year`, `6mo`, `12mo`, `ytd`, `2year`, `3year`, and custom `from`–`to` date ranges. |  |  |  |
| f0630:P3: The app lacks a single downward multi-tributary river DAG placing Done units at the top with directed SVG lines to the Running, Blocked, and Future units they led to, showing the Running group with `Start`, `Stop`, `Pause`, and `Resume` controls and side-by-side runnable-in-parallel alignment, plus a docked Blocking/Opportunistic Approval Outbox, universal clickable project/tributary/raft/ticket links, a slide-in Markdown/mock Item Sidepane, and a slide-in On-Screen Stats Pane, with zero `owner: null` rows in `SURFACES`. |  |  |  |
| f0630:P4: Scope decision (user, 2026-12-15): "I want a god view not 8 separate views. Start by mocking out everything that isn't mocked, build a UI surface that is either real or mock for each pane and replace the mocks with real ux piece by piece in a way that I can use what is built as it is being built: project filters (projects as color/symbol/small heading, not silos), tributary filters (same-named tribs across projects are the same), done/active/blocked/future filters, Done timeline picker (week, month, quarter, half, year, 6mo, 12mo, ytd, 2year, 3year + date range), downward tributary flow with Done up top connected by lines to Running (with start/stop/pause/resume and visible parallelism) and Blocked/Future (with cross-project and cross-trib lines), an outbox of blocking and opportunistic approvals, clickable links on all project/trib/raft/ticket references that set filters or open the item, an Item Sidepane with all markdown files and mock openers, and a slide-in Stats Pane showing stats for what is clicked or currently filtered on screen." |  |  |  |
| f0630:S1: Replace the 12-view left-rail layout in `z-nile/app/index.html` and `z-nile/app/live.js` with one single-screen God View Control Center wired to existing live daemon endpoints (`/api/units`, `/api/themes`, `/api/state`, `/api/approvals`, `/api/events`, `/api/setup`) and isolated `MOCK.block` surfaces for every not-yet-live pane and action so `SURFACES` has zero `owner: null` entries. |  |  |  |
| f0630:S2: Render a top filter and command bar with multi-select Project filters (nodes badged by distinct non-purple project color and symbol, never project silos), Tributary filters (same-named tributaries across projects merged into one shared column), State filters (`done`, `active`, `blocked`, `future`), a Done Timeline Picker visible when `done` is active (and prominent when only `done` is active) with deterministic presets (`week`, `month`, `quarter`, `half`, `year` as calendar periods; `6mo`, `12mo`, `2year`, `3year` as rolling windows; `ytd` from Jan 1; plus custom `from`–`to` dates), and triggers for `+ Idea` (mocked for `f0563`/`f0438`), Stats Pane, Setup (`/api/setup` from `f0483`), and Coverage. |  |  |  |
| f0630:S3: Render a graphical downward multi-tributary river DAG canvas with merged tributary columns side by side: Done units in the selected timeline window at the top with directed SVG edges to the items they led to; the Running group in the active band with mocked `Start`, `Stop`, `Pause`, and `Resume` controls (owned by `f0566`) and horizontal side-by-side alignment highlighting items runnable in parallel; and directed cross-tributary and cross-project SVG edges flowing downward to Blocked and Future units (with mocked river raft-bundling controls owned by `f0565`). |  |  |  |
| f0630:S4: Render a docked Approval Outbox inside the God View grouping live waiting items from `/api/approvals` and `/api/themes` into `Blocking` vs `Opportunistic` queues, with mocked 1-click approve/rework/ruling/passkey actions owned by `f0482`, `f0564`, `f0562`, and `f0567`. |  |  |  |
| f0630:S5: Linkify every rendered reference to a registered project, tributary, raft (`R\d{4}`), or ticket (`[fdc]\d{4}`) across cards, outbox rows, markdown sections, and panes so clicking a project or tributary toggles its filter and clicking a raft or ticket focuses that node in the river and opens the Item Sidepane. |  |  |  |
| f0630:S6: Open a slide-in Item Sidepane on raft or ticket selection displaying live markdown summary sections from `/api/units` and `/api/approvals` alongside clearly badged mocked multi-file markdown tabs and mockup/explainer/attachment openers (`f0565`, `f0438`, `f0562`) and mocked triage/run/talk controls (`f0564`, `f0566`, `f0432`), plus a slide-in On-Screen Stats Pane (mocked for `f0446`) that recomputes its displayed scope synchronously on selection or filter/timeline changes (single item when a ticket or raft is selected; visible filtered set otherwise). |  |  |  |
| f0630:S7: Update `z-nile/tests/tooling/app-*.node.js` to verify zero `owner: null` entries in `SURFACES`, merged cross-project tributary columns and downward cross-tributary/cross-project SVG edges, Project/Tributary/State and 10-preset + custom Done Timeline filtering, Blocking/Opportunistic Outbox rendering, universal project/tributary/raft/ticket link clicks, Item Sidepane and On-Screen Stats Pane reactivity, and Setup/Coverage drawers. |  |  |  |
| f0630:AC1: single-screen God View replaces 12-view left rail, SURFACES has zero owner: null entries, and live vs mock surfaces follow file:// and http: rules |  |  |  |
| f0630:AC2: top filter bar filters by Project (color/symbol badges, no project silos), Tributary, and State (done/active/blocked/future) with multi-select and empty-state reset |  |  |  |
| f0630:AC3: Done Timeline Picker shows/hides/prominent rules, filters all 10 presets + custom from-to dates, and real units.json producers emit since on done tickets and rafts |  |  |  |
| f0630:AC4: merged multi-tributary river DAG places Done at top, flows downward via directed SVG edges (including future->blocked, loose-ticket->raft, cross-trib, cross-proj) and handles cycles safely without DOM measurement |  |  |  |
| f0630:AC5: Running group aligns parallel-runnable items side by side with mocked Start/Stop/Pause/Resume controls (f0566) and mocked river raft-bundling controls (f0565) |  |  |  |
| f0630:AC6: docked Approval Outbox groups live waiting items into Blocking vs Opportunistic queues, fails safe to Blocking when /api/units is absent, and mounts mocked action slots |  |  |  |
| f0630:AC7: universal clickable links on project, tributary, raft, and ticket references toggle filters or focus node and open Item Sidepane with zero XSS, zero MD.safe cache poisoning, and zero nested interactive elements |  |  |  |
| f0630:AC8: slide-in Item Sidepane renders live markdown summary sections, handles done/raft/unknown fallbacks, and mounts badged mocked tabs/openers/explainer/triage/run/talk slots |  |  |  |
| f0630:AC9: slide-in On-Screen Stats Pane (f0446) recomputes synchronously on selection and filter/timeline changes, and + Idea opens f0563/f0438 modal |  |  |  |
| f0630:AC10: Setup drawer enforces owner-token security, Coverage drawer lists every surface with zero owner: null, direct drawer routes mount God View underneath, and tab title + desktop notifications work |  |  |  |
| f0630:AC11: God View tokens and CSS keep zero purple, WCAG 4.5:1 text and 3:1 UI/edge contrast in both themes, no literal colors or opacity dimming, and clean light/dark renders |  |  |  |
| f0630:AC12: updated tooling node checks and app-md-real pass on z-nile/app, and all four editable tooling node scripts fail closed on targeted regressions |  |  |  |
| f0630:AC13: none |  |  |  |
| f0630:AC14: OC1: run `./zn app` and open the loopback URL in a browser at ~1400 px and ~900 px in both light and dark themes: verify merged multi-tributary river columns sit side by side with downward SVG arrows from Done at top through Running (parallel items side by side) to unified Backlog (`future` above `blocked`), the docked Blocking/Opportunistic Outbox sits cleanly on the right, clicking project/tributary links filters without page switches, clicking a card opens the slide-in Item Sidepane, toggling Stats opens the reactive On-Screen Stats Pane, and nothing clips or overlaps. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/app/index.html |  |
| z-nile/app/live.js |  |
| z-nile/go/internal/cmd/board/collect.go |  |
| z-nile/go/internal/cmd/livefacts/livefacts_test.go |  |
| z-nile/go/internal/cmd/livefacts/model.go |  |
| z-nile/go/internal/cmd/livefacts/unitsfacts.go |  |
| z-nile/go/internal/testpool/pool_review_test.go |  |
| z-nile/go/internal/testpool/types.go |  |
| z-nile/tests/tooling/app-links.node.js |  |
| z-nile/tests/tooling/app-live.node.js |  |
| z-nile/tests/tooling/app-md.node.js |  |
| z-nile/tests/tooling/app-surfaces.node.js |  |
