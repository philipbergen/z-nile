# Review 001: R0430 (final mode)
Inputs: commit 613c4c5bd55d990a03e0bf1fbb618706f5deef4c (`origin/main` a9cc64f82..HEAD 1d3fd967e5), `.trackers/z-nile/rafts/active/R0430/R0430.md`, `.trackers/z-nile/issues/active/c0144/c0144.md`, `.trackers/z-nile/issues/active/c0144/check.sh`, `.trackers/z-nile/issues/active/c0144/acceptance/c0144_acceptance_test.go`, `taste.md`, `z-nile/README.md`, `git diff origin/main...HEAD`.

### F1 [medium] `RenderTable` truncates ANSI-styled cells with plain-text `Truncate`, corrupting SGR escapes on closed `zn list` rows
Where: `z-nile/go/internal/cmd/query/list.go:754-757`, `z-nile/go/internal/termstyle/layout.go:271-273`
Evidence: In `list.go`, closed items append `p.Dim(r.suffix)` (which wraps `"  (won't do: ...)"` in `\x1b[2m...\x1b[0m` or `\x1b[90m...\x1b[0m`) to `titleCell` in the `TITLE` column (`Flex: true`). When `VisibleWidth(cell) > widths[i]`, `RenderTable` calls `Truncate(cell, widths[i], p.Unicode)` (`layout.go:42-59`), which counts `[]rune(s)` including the ANSI escape runes and slices straight through the string. On a closed item under a narrow terminal (e.g. `COLUMNS=60`), `Truncate` counts the 4-rune opening SGR sequence toward `maxWidth` (truncating 4 columns too early), drops the closing `\x1b[0m` reset (bleeding dim styling into subsequent columns/lines), or slices mid-escape sequence (emitting raw broken bytes like `\x1b[…`).
Critique: Any styled text placed in a `Flex` column silently corrupts terminal output when narrowed. A tempted quick fix is to stop dimming `r.suffix` in `list.go`, which leaves `RenderTable` itself as a trap for the next caller that puts styled text in a `Flex` column.
Consequences: Making `RenderTable` truncate ANSI-aware strings introduces escape-sequence state tracking (CSI and OSC 8): if truncation occurs while an SGR sequence is active, the truncated output must append `\x1b[0m` (and close any open OSC 8 with `\x1b]8;;\x07`) so styling never leaks onto the ellipsis or following lines; `Truncate` itself can stay plain-text while a dedicated `truncateVisible(s string, maxWidth int, unicode bool) string` handles styled cells.
Recommendation: Add an ANSI-aware truncation helper in `z-nile/go/internal/termstyle/layout.go` (walking CSI/OSC sequences without counting them toward visible width, stopping before `maxWidth - ellWidth` visible runes, closing any open SGR with `\x1b[0m` and any open OSC 8 with `\x1b]8;;\x07`, then appending the ellipsis) and call it from `RenderTable` when `VisibleWidth(cell) > widths[i]`. Add unit tests in `z-nile/go/internal/termstyle/termstyle_test.go` covering narrow `RenderTable` truncation of a cell containing `p.Dim(...)` and `p.Hyperlink(...)`, asserting visible width `<= p.Width`, valid escape termination (`\x1b[0m` present, no partial `\x1b[`), and zero unclosed dim bleed.
Erred: zz-execute
Upstream: z-design

### F2 [medium] `zn status` footer passes `"<state> <n>"` to `StateStyle`, leaving all summary state counts uncolored
Where: `z-nile/go/internal/cmd/status/status.go:292-296`, `z-nile/go/internal/termstyle/palette.go:93-114`
Evidence: `status.go:294` calls `p.StateStyle(fmt.Sprintf("%s %d", st, n))` (passing `"active 1"`, `"preparing 1"`, `"prepared 2"`, `"new 1"`). `Profile.StateStyle` switches on `strings.ToLower(strings.TrimSpace(s))` against exact single-word tokens (`"active"`, `"preparing"`, `"prepared"`, `"new"`). Because `"active 1"` matches none of those cases, `StateStyle` always hits `default: return s`, emitting uncolored plain text for every state count in the `zn status` summary line.
Critique: The summary line is a primary visual element of `zn status`, and the code clearly intended each state count to share its state's color. A tempted quick fix is to split on spaces inside `StateStyle`, which would accidentally color arbitrary multi-word strings starting with a state keyword.
Consequences: Styling only the state token (`p.StateStyle(st) + " " + strconv.Itoa(n)`) or adding a small helper (`p.StateStyleText(st, label)`) keeps `StateStyle`'s exact-token contract intact while coloring both the label and count consistently; no other caller is affected.
Recommendation: Style the summary count using the state key (e.g. add `StateColor(state, text string) string` or wrap `fmt.Sprintf("%s %d", st, n)` via `st` in `status.go:294`, or `p.StateStyle(st) + " " + p.Bold(fmt.Sprintf("%d", n))`), and add a unit test in `z-nile/go/internal/cmd/status/` asserting that styled `status` summary counts carry distinct ANSI SGR codes matching each state.
Erred: zz-execute
Upstream: none

### F3 [medium] `termstyle.PRURL` has zero production callers and PR hyperlinks from `c0144:S3` / Design are unimplemented
Where: `z-nile/go/internal/termstyle/layout.go:105`, `z-nile/go/internal/cmd/spend/spend.go:374-386`, `z-nile/go/internal/cmd/capture/capture.go:93`
Evidence: `c0144:S3` requires "clickable OSC 8 hyperlinks to item files and PRs", and `c0144.md` Design specifies `PRURL` for OSC 8 PR links when `#<n>` appears and local `origin` is GitHub. `termstyle.PRURL` is defined in `layout.go:105` and tested in `termstyle_test.go:282`, but `grep -rn PRURL z-nile/go/` shows zero callers in `cmd/` or `internal/cmd/`. Meanwhile, `spend.go` never emits `#<n>` in its output (`<id> <phase> +<added>/-<removed> measured` and `<sha>`), whereas `capture.go:93` prints `found.Subject` (commit subjects that routinely include `(#<n>)` on merged PRs) without linking `#<n>`.
Critique: Shipping `PRURL` with zero production callers leaves dead exported code (`code-simplify`) and an unrecorded deviation from `c0144:S3` and the Design. A tempted fix is deleting `PRURL`, which would drop the PR hyperlink outcome from `c0144:S3` without user approval.
Consequences: Wiring PR hyperlinks via a pure `LinkPRs(text, remoteURL string) string` helper on `Profile` (replacing `#(\d+)` tokens with `p.Hyperlink(PRURL(remoteURL, n), "#"+n)` when `p.Hyperlinks && remoteURL != ""`) keeps the lookup purely offline via local `git remote get-url origin` (`cli.GitRun`, served natively by `gitx.Native` with zero network calls and zero cost when `!p.Hyperlinks`). Applying it to `capture.go`'s commit subject (and `spend.go` if `#<n>` appears) makes `PRURL` live and delivers the `S3` PR-hyperlink contract cleanly.
Recommendation: Add `(p Profile) LinkPRs(text, remoteURL string) string` in `z-nile/go/internal/termstyle/layout.go` using `PRURL` and `Hyperlink` (no-op when `!p.Hyperlinks` or `remoteURL == ""`), wire it in `capture.go` (on `found.Subject` using local `git remote get-url origin` only when `p.Hyperlinks` is true) and `spend.go` (if `#<n>` appears), and add unit tests in `termstyle_test.go` and `capture`'s package tests verifying `#123` becomes an OSC 8 `https://github.com/.../pull/123` link when `Hyperlinks` is enabled and stays plain when disabled or on non-GitHub remotes.
Erred: zz-execute
Upstream: z-design

### F4 [low] Minor styling inconsistencies: `busy` active badge lowercase and `runNativeInTracker` implicit `ColorNever`
Where: `z-nile/go/internal/cmd/busy/busy.go:448`, `z-nile/go/cmd/zn/main.go:1015-1020`
Evidence: (1) `busy.go:448` prints `p.StateStyle("active")+""` (lowercase `active` with a stray `+""`), whereas `busy.go:467` and `busy.go:494` print uppercase `BRANCH` and `WORKTREE` (and `c0144.md` Design specifies `ACTIVE`, `BRANCH`, `WORKTREE`). (2) `runNativeInTracker` in `main.go:1015` constructs `cmdquery.Options` without setting `ColorMode: string(termstyle.ColorNever)`, unlike `wave_a3.go:121` and `wave_b.go:166`; it stays plain today only implicitly because `Stdout` is `*terminalFilter` (not `*os.File`) and `StdoutIsTTY` is nil.
Critique: Both are minor consistency gaps that are trivial to tighten alongside F1-F3.
Consequences: None.
Recommendation: Change `busy.go:448` to `p.StateStyle("ACTIVE")` (removing the stray `+""`) and set `ColorMode: string(termstyle.ColorNever)` explicitly in `runNativeInTracker` (`main.go:1015`).
Erred: zz-execute
Upstream: none

## Code & design checks summary
- **Correctness**: `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`, 188.5s); `ZN_PROOF_CACHE=off ./zn check c0144` passed 5/5 (AC1-AC5 PASS, 30s). Edge-case bugs found in `RenderTable` + `list.go` (F1) and `status.go` summary line (F2).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/c0144/acceptance/watch.txt`, generated by `./zn finish` from this layer's sources (per `zz-review/finish-watch-is-generated`; `lessons.go` excluded by `watchmap.IsSource`). Zero edits to `check.sh` or `c0144_acceptance_test.go`.
- **Weak tests**: `termstyle_test.go` is parallel and covers palette no-purple, flag extraction, env precedence, sanitization, and layout; missing unit tests for styled-cell truncation (F1) and `status` summary coloring (F2).
- **Design adherence**: F2, F3, F4. Design itself (unreviewed `risk: normal`) passes Design mode checks: `Mutants: mutants.md` with behavioural rules, stub-fixture E2, Producer/Consumer/Lifecycle Matrix, scope fidelity (except PR links in F3), and `Overrides: none`. No `Level:` raise needed.
- **Architecture rules (`zz-arch`)**: Pass — stdlib-only Go, zero CGO, `internal/termstyle` acyclic, exported identifiers documented, `zz-arch/SKILL.md` updated.
- **Performance**: Pass — O(N) formatting, zero network calls, hot-index preserved in piped mode, streaming `NewLineWriter` for `check`.
- **Repository safety**: Pass — fixtures isolated under `t.TempDir()`, `@example.invalid`, `ZN_LIVE=off`, `pickman_signal_jail` in `check.sh`, `sigguard` clean, no guard weakening or `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` forgery.
- **Lessons**: Checked (`zz-review/finish-watch-is-generated`); `lessons_harvest = "suspended"` on `origin/main`.
- **Ruling line in diff**: None added.
- **Bounded commands**: Pass — E2 ran through `./zn run --time 60`; no unbounded processes in diff.
- **Regressions & Overrides**: `Overrides: none`; zero promoted acceptance specs modified.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish & Evidence verification**: Verified `Verification log` (5/5 PASS) and full diff end-to-end.
- **Code simplification**: F3 (`PRURL` dead code unless wired).
- **Avoid list & Taste**: Pass — gold-e palette, zero purple, offline/fast, Go tooling only.

## Judged criteria (final mode)
none

Verdict: changes
