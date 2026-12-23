# Trace: R0430

Commit: 6fe3180f16628490526c6be5104ff3ac833e0af4

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0144:P1: The user, 2026-10-25: "`zn status` should use columns and ansi colors for a visually appealing output in terminal. Similarly for other commands that produce output. Be creative, use colors and terminal features well." |  |  |  |
| c0144:P2: Today `./zn status` prints one plain line per item (`f0143 new Speed boost escape`): the id, the state word and the title run together with no alignment, no color and no grouping, so a long backlog is hard to scan. The other commands that print for a person (`list`, `members`, `busy`, `audit`, `check`, `metrics`, `lessons`, `workstreams`, `spend`, `capture`, `promote-check` and the like) are plain text too. What should happen: in a terminal, `zn status` lays its output out in aligned columns with ANSI colors, and so do the other commands that produce output, using colors and terminal features well and creatively. |  |  |  |
| c0144:S1: Color and layout only when stdout is a terminal; plain, stable text when piped or redirected, and honour `NO_COLOR` (and a `--no-color` or `--color=always` switch), so specs, scripts and the skills' instructions that read the output keep working. |  |  |  |
| c0144:S2: `status`: aligned columns (id, type, state, title, raft, owner or claim), colored by type and by lifecycle state, grouped (by project, then by state or raft), with the terminal width respected (titles truncated with an ellipsis). |  |  |  |
| c0144:S3: Other commands: color PASS/FAIL and counts in `check` and `audit`, headings and tables in `metrics`, `members`, `busy`, `workstreams`, `lessons`; use terminal features where they help (bold and dim, Unicode box or bar glyphs, clickable OSC 8 hyperlinks to item files and PRs, a summary line), falling back cleanly where unsupported. |  |  |  |
| c0144:AC1: piped output stays plain with zero ANSI codes, NO_COLOR and --no-color/--color=never suppress escapes, --color=always overrides, and invalid --color exits 2 |  |  |  |
| c0144:AC2: styled zn status groups by project and state, aligns columns with distinct non-purple type/state colors, truncates titles to COLUMNS with ellipsis, and styles single-item status |  |  |  |
| c0144:AC3: styled list, members, busy, audit, check, metrics, lessons, workstreams, capture, and spend emit non-purple ANSI styling and preserve exit codes and key anchors |  |  |  |
| c0144:AC4: OSC 8 file:// hyperlinks emit when supported and fall back cleanly with Unicode glyphs to ASCII under ZN_HYPERLINKS=0, TERM=dumb, and LC_ALL=C |  |  |  |
| c0144:AC5: internal/termstyle is acyclic and purple-free, and gofmt, go vet, sigguard, modtest, and affected command package tests pass |  |  |  |
| c0144:AC6: none |  |  |  |
| c0144:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_a3.go |  |
| z-nile/go/cmd/zn/wave_b.go |  |
| z-nile/go/cmd/zn/wave_b2.go |  |
| z-nile/go/cmd/zn/wave_c.go |  |
| z-nile/go/internal/cmd/audit/audit.go |  |
| z-nile/go/internal/cmd/busy/busy.go |  |
| z-nile/go/internal/cmd/capture/capture.go |  |
| z-nile/go/internal/cmd/check/promotecheck.go |  |
| z-nile/go/internal/cmd/check/staged.go |  |
| z-nile/go/internal/cmd/deliveryutil/checks.go |  |
| z-nile/go/internal/cmd/guardutil/env.go |  |
| z-nile/go/internal/cmd/metrics/metrics.go |  |
| z-nile/go/internal/cmd/query/find.go |  |
| z-nile/go/internal/cmd/query/list.go |  |
| z-nile/go/internal/cmd/query/options.go |  |
| z-nile/go/internal/cmd/query/workstreams.go |  |
| z-nile/go/internal/cmd/spend/spend.go |  |
| z-nile/go/internal/cmd/status/status.go |  |
| z-nile/go/internal/termstyle/layout.go |  |
| z-nile/go/internal/termstyle/linefilter.go |  |
| z-nile/go/internal/termstyle/metrics.go |  |
| z-nile/go/internal/termstyle/mode.go |  |
| z-nile/go/internal/termstyle/palette.go |  |
| z-nile/go/internal/termstyle/termstyle_test.go |  |
| z-nile/go/internal/termstyle/tty_bsd.go |  |
| z-nile/go/internal/termstyle/tty_linux.go |  |
| z-nile/go/internal/termstyle/tty_other.go |  |
