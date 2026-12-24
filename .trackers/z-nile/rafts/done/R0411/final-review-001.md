# Review 001: R0411 (final mode)
Inputs: 5a81b94798 (HEAD, trace-001 skeleton), b8745debd9 (d0328 implementation), origin/main...HEAD, `.trackers/z-nile/rafts/active/R0411/R0411.md`, `.trackers/z-nile/issues/active/d0328/d0328.md`, `.trackers/z-nile/issues/active/d0328/check.sh`, `.trackers/z-nile/issues/active/d0328/acceptance/d0328_test.go`, `z-nile/go/internal/cmd/guardutil/sessionread.go`, `z-nile/go/internal/cmd/guardutil/guardutil_test.go`

### F1 [high] Missing `explainer.html` for `d0328` blocks human approval and fails Design check 13
Where: `.trackers/z-nile/issues/active/d0328/explainer.html` (missing; `d0328` is `risk: normal` with no `design-review-NNN.md`, so Design mode checks apply in final mode)
Evidence: `./zn explain d0328` exits 1 with `- .trackers/z-nile/issues/active/d0328/explainer.html: has no explainer page; copy z-nile/templates/explainer.html there and explain contract 0ea18c2e058e8fb4625f7a949d16f7d61df75c9dcf4de8285c88e4ffe6da72ca`. `./zn approve --check d0328` exits 1 with `d0328 has no approval; approving first needs the issue's explainer page (./zn explain d0328).`
Critique: Because `z-nile/settings.toml` has `pre_code_approval = "off"` and `d0328` skipped design review, the missing explainer page was not caught before coding. Without a passing `explainer.html`, `./zn approve d0328` refuses and R0411 cannot land. The tempted fix is to copy `z-nile/templates/explainer.html` with placeholder `zn-fill` markers left behind, or to edit `d0328.md` afterwards without updating `meta name="zn-contract"`.
Consequences: Adding `explainer.html` to an active finished issue folder is explicitly allowed as a post-finish path (`guardutil.IsPostFinishPath`, verified by `TestPostIssueFileAllowsExplainer`), so it does not disturb finish state or sequestered files. If any contract section of `d0328.md` is also edited, the contract hash changes and `meta name="zn-contract"` must match the new hash from `./zn explain d0328`.
Recommendation: Copy `z-nile/templates/explainer.html` to `.trackers/z-nile/issues/active/d0328/explainer.html`, fill every `zn-fill` section accurately in plain words with distinct Before/After inline SVG diagrams for Claude project folder encoding, list both touched modules (`z-nile/go/internal/cmd/guardutil/sessionread.go`, `z-nile/go/internal/cmd/guardutil/guardutil_test.go`), present pros/cons for key choices, remove all `class="zn-fill"` markers, set `meta name="zn-contract"` to the contract hash printed by `./zn explain d0328`, and confirm `./zn explain d0328` exits 0.
Erred: z-design
Upstream: none

### F2 [low] `claudeProjectDir` returns `~/.claude/projects/` on `""` or `"/"` cwd, causing `SessionSpan` to walk all projects
Where: `z-nile/go/internal/cmd/guardutil/sessionread.go:686-688`
Evidence: `claudeProjectDir(home, "/")` evaluates `strings.TrimRight("/", "/")` to `""` and returns `home + "/.claude/projects/"`. In `SessionSpan` (`sessionread.go:768-771`), `filesUnder(claudeDir, ".jsonl", sinceUnix)` calls `filepath.WalkDir(dir, ...)` recursively (`sessionread.go:589`), so `cwd = "/"` or `""` scans every project directory under `~/.claude/projects/` instead of matching nothing (previously `"/"` resolved to `home + "/.claude/projects/-"`).
Critique: Normal CLI runs pass a repository or worktree path, so this does not break `./zn spend` in practice, but `SessionSpan` is an exported library function and silently aggregating unrelated projects' transcripts on `cwd = "/"` is a latent edge-case regression. Guarding only `SessionSpan` would still leave `SessionRunning` probing `~/.claude/projects/<sid>.jsonl`.
Consequences: Returning `""` from `claudeProjectDir` when `strings.TrimRight(cwd, "/") == ""` makes `filesUnder("", ...)` return `nil` immediately (`sessionread.go:581`), and requires `SessionRunning` (`sessionread.go:703`) to skip the read when `dir == ""` so it does not construct `p = "/" + sid + ".jsonl"`.
Recommendation: Return `""` from `claudeProjectDir` when `strings.TrimRight(cwd, "/") == ""`; in `SessionRunning`, guard `if dir := claudeProjectDir(h, normCwd); dir != ""` before building `p`; add a subtest in `TestClaudeProjectDir` asserting `SessionSpan` and `SessionRunning` return no tokens for `cwd = ""` and `cwd = "/"` even when transcripts exist under `~/.claude/projects/<other>/`.
Erred: zz-execute
Upstream: z-design

## Code & design checks summary
- **Correctness**: `claudeProjectDir` strips trailing `/` with `strings.TrimRight(cwd, "/")` and maps only `/` and `.` to `-` via `strings.NewReplacer("/", "-", ".", "-")`; both `SessionRunning` (`sessionread.go:703`) and `SessionSpan` (`sessionread.go:768`) call it. `./zn check d0328` passes (proof-cache hit `90ccdaae3402`); direct `go test -count=1 ./internal/cmd/guardutil ./internal/cmd/spendutil ./internal/cmd/spend`, `go vet`, and `go run ./cmd/sigguard .` pass. Edge case on `""`/`"/"` recorded as F2 [low].
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/d0328/acceptance/watch.txt` (written by `./zn finish` and required by `./zn done`). `check.sh` and `acceptance/d0328_test.go` are unchanged on this branch.
- **Weak tests**: Pass. `acceptance/d0328_test.go` (AC1 end-to-end `./zn spend` from `.worktree/prep_d0328`; AC2 `SessionSpan` and `SessionRunning` with 3 decoys) and `guardutil_test.go :: TestClaudeProjectDir` (4 subtests with trailing-`-`, unmapped-`.`, mapped-`_`, and mapped-space decoys) cannot pass with a stub.
- **Design adherence**: Code matches `d0328.md` verbatim. Unreviewed design fails Design check 13 (`explainer.html` missing, F1 [high]); all other Design mode checks (Scope fidelity vs `./zn capture d0328` + `idea-review-001.md`, Producer/Consumer/Lifecycle Matrix, Unknowns & experiments E1–E4, stub-fixture sanity check E3, Behavioral rules, Overrides) pass.
- **Architecture rules**: Pass (`zz-arch`: pure Go in `z-nile/go/internal/cmd/guardutil`, no new package edges, no Luau added).
- **Performance**: Pass (package-level `strings.NewReplacer`, O(len(cwd)), zero extra syscalls or processes).
- **Repository safety**: Pass (all tests use `t.TempDir()` / `.cache` fixtures, `@example.invalid`, `GIT_CONFIG_GLOBAL=/dev/null`, `pickman_signal_jail`, `sigguard`; no guards weakened).
- **Lessons**: Checked `./zn lessons`; `lessons_harvest = "suspended"` in `z-nile/settings.toml`.
- **Ruling lines**: Pass (none added in diff).
- **Bounded commands**: Pass (no unbounded commands in diff or `check.sh`).
- **Regressions & Overrides**: Pass (`Overrides: none`; zero promoted acceptance specs modified).
- **Mutants**: Skipped legitimately (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Comprehension goldfish & Evidence verification**: Pass (all claims traced to `trace.md` and verified against `./zn capture d0328`, `d0328.md`, and live test runs).
- **Code simplification**: Pass (minimal 3-line helper + 2 call-site replacements).
- **Avoid list & Taste**: Pass (`z-nile/README.md` Avoid list and `taste.md` checked; no violations).

## Judged criteria (final mode)
- none

Verdict: changes
