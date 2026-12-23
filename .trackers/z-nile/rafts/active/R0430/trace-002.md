# Trace: R0430

Commit: 6fe3180f16628490526c6be5104ff3ac833e0af4

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0144:P1: The user, 2026-10-25: "`zn status` should use columns and ansi colors for a visually appealing output in terminal. Similarly for other commands that produce output. Be creative, use colors and terminal features well." | .trackers/z-nile/issues/active/c0144/c0144.md:127 | .trackers/z-nile/issues/active/c0144/check.sh:50 | z-nile/go/internal/cmd/status/status.go:275 |
| c0144:P2: Today `./zn status` prints one plain line per item (`f0143 new Speed boost escape`): the id, the state word and the title run together with no alignment, no color and no grouping, so a long backlog is hard to scan. The other commands that print for a person (`list`, `members`, `busy`, `audit`, `check`, `metrics`, `lessons`, `workstreams`, `spend`, `capture`, `promote-check` and the like) are plain text too. What should happen: in a terminal, `zn status` lays its output out in aligned columns with ANSI colors, and so do the other commands that produce output, using colors and terminal features well and creatively. | .trackers/z-nile/issues/active/c0144/c0144.md:127 | .trackers/z-nile/issues/active/c0144/check.sh:51 | z-nile/go/internal/termstyle/layout.go:326 |
| c0144:S1: Color and layout only when stdout is a terminal; plain, stable text when piped or redirected, and honour `NO_COLOR` (and a `--no-color` or `--color=always` switch), so specs, scripts and the skills' instructions that read the output keep working. | .trackers/z-nile/issues/active/c0144/c0144.md:48 | .trackers/z-nile/issues/active/c0144/check.sh:49 | z-nile/go/internal/termstyle/mode.go:164 |
| c0144:S2: `status`: aligned columns (id, type, state, title, raft, owner or claim), colored by type and by lifecycle state, grouped (by project, then by state or raft), with the terminal width respected (titles truncated with an ellipsis). | .trackers/z-nile/issues/active/c0144/c0144.md:130 | .trackers/z-nile/issues/active/c0144/check.sh:50 | z-nile/go/internal/cmd/status/status.go:275 |
| c0144:S3: Other commands: color PASS/FAIL and counts in `check` and `audit`, headings and tables in `metrics`, `members`, `busy`, `workstreams`, `lessons`; use terminal features where they help (bold and dim, Unicode box or bar glyphs, clickable OSC 8 hyperlinks to item files and PRs, a summary line), falling back cleanly where unsupported. | .trackers/z-nile/issues/active/c0144/c0144.md:141 | .trackers/z-nile/issues/active/c0144/check.sh:52 | z-nile/go/internal/termstyle/layout.go:212 |
| c0144:AC1: piped output stays plain with zero ANSI codes, NO_COLOR and --no-color/--color=never suppress escapes, --color=always overrides, and invalid --color exits 2 | .trackers/z-nile/issues/active/c0144/c0144.md:72 | .trackers/z-nile/issues/active/c0144/check.sh:49 | z-nile/go/internal/termstyle/mode.go:51 |
| c0144:AC2: styled zn status groups by project and state, aligns columns with distinct non-purple type/state colors, truncates titles to COLUMNS with ellipsis, and styles single-item status | .trackers/z-nile/issues/active/c0144/c0144.md:130 | .trackers/z-nile/issues/active/c0144/check.sh:50 | z-nile/go/internal/cmd/status/status.go:294 |
| c0144:AC3: styled list, members, busy, audit, check, metrics, lessons, workstreams, capture, and spend emit non-purple ANSI styling and preserve exit codes and key anchors | .trackers/z-nile/issues/active/c0144/c0144.md:141 | .trackers/z-nile/issues/active/c0144/check.sh:51 | z-nile/go/internal/cmd/capture/capture.go:93 |
| c0144:AC4: OSC 8 file:// hyperlinks emit when supported and fall back cleanly with Unicode glyphs to ASCII under ZN_HYPERLINKS=0, TERM=dumb, and LC_ALL=C | .trackers/z-nile/issues/active/c0144/c0144.md:97 | .trackers/z-nile/issues/active/c0144/check.sh:52 | z-nile/go/internal/termstyle/layout.go:78 |
| c0144:AC5: internal/termstyle is acyclic and purple-free, and gofmt, go vet, sigguard, modtest, and affected command package tests pass | .trackers/z-nile/issues/active/c0144/c0144.md:38 | .trackers/z-nile/issues/active/c0144/check.sh:53 | z-nile/go/internal/termstyle/palette.go:98 |
| c0144:AC6: none | .trackers/z-nile/issues/active/c0144/c0144.md:278 | .trackers/z-nile/issues/active/c0144/check.sh:55 | z-nile/go/internal/termstyle/mode.go:164 |
| c0144:AC7: none | .trackers/z-nile/issues/active/c0144/c0144.md:281 | .trackers/z-nile/issues/active/c0144/check.sh:55 | z-nile/go/internal/termstyle/mode.go:164 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0144:S1, c0144:AC1 |
| z-nile/go/cmd/zn/wave_a3.go | c0144:S1, c0144:AC1, c0144:AC3 |
| z-nile/go/cmd/zn/wave_b.go | c0144:S1, c0144:AC1, c0144:AC3 |
| z-nile/go/cmd/zn/wave_b2.go | c0144:S1, c0144:AC1, c0144:AC3 |
| z-nile/go/cmd/zn/wave_c.go | c0144:S1, c0144:AC1, c0144:AC3 |
| z-nile/go/internal/cmd/audit/audit.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/busy/busy.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/capture/capture.go | c0144:P2, c0144:S3, c0144:AC3, c0144:AC4 |
| z-nile/go/internal/cmd/check/promotecheck.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/check/staged.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/deliveryutil/checks.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/guardutil/env.go | c0144:S1, c0144:AC1 |
| z-nile/go/internal/cmd/metrics/metrics.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/query/find.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/query/list.go | c0144:P2, c0144:S3, c0144:AC3, c0144:AC4 |
| z-nile/go/internal/cmd/query/options.go | c0144:S1, c0144:AC1 |
| z-nile/go/internal/cmd/query/workstreams.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/spend/spend.go | c0144:P2, c0144:S3, c0144:AC3 |
| z-nile/go/internal/cmd/status/status.go | c0144:P1, c0144:P2, c0144:S2, c0144:AC2, c0144:AC4 |
| z-nile/go/internal/termstyle/layout.go | c0144:P2, c0144:S2, c0144:S3, c0144:AC2, c0144:AC4 |
| z-nile/go/internal/termstyle/linefilter.go | c0144:S3, c0144:AC3 |
| z-nile/go/internal/termstyle/metrics.go | c0144:S3, c0144:AC3 |
| z-nile/go/internal/termstyle/mode.go | c0144:S1, c0144:AC1, c0144:AC4 |
| z-nile/go/internal/termstyle/palette.go | c0144:P1, c0144:S2, c0144:AC2, c0144:AC5 |
| z-nile/go/internal/termstyle/termstyle_test.go | c0144:AC1, c0144:AC2, c0144:AC4, c0144:AC5 |
| z-nile/go/internal/termstyle/tty_bsd.go | c0144:S1, c0144:S2, c0144:AC1, c0144:AC2 |
| z-nile/go/internal/termstyle/tty_linux.go | c0144:S1, c0144:S2, c0144:AC1, c0144:AC2 |
| z-nile/go/internal/termstyle/tty_other.go | c0144:S1, c0144:S2, c0144:AC1, c0144:AC2 |
