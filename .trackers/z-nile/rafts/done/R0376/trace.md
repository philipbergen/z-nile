# Trace: R0376

Commit: 0bb5b9bff3894609ed72b15facc1eca3c60b7b1b

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0152:P1: zz-rules **Merging** step 4 says that if `main` moved since the PR's green CI, the merger merges `origin/main` in, reruns `check.sh --full`, pushes and waits for CI again. With several sessions publishing tracker state (spend rows, captures, claims) to `main` every few minutes, a PR's 15-minute cycle rarely finishes before `main` moves again, so the cycle can loop indefinitely. Three merges on 2026-10-25 (#126, #117 and earlier ones) went in with `main` one or more tracker-only commits ahead, against the letter of the rule, each recorded as a deviation. | .trackers/z-nile/issues/active/c0152/c0152.md:37 | .trackers/z-nile/issues/active/c0152/check.sh:40 | z-nile/go/internal/cmd/mergeready/mergeready.go:19 |
| c0152:P2: What should happen: the rule says when a PR may merge although `main` moved: when every commit `main` gained since the PR's green head is tracker-only (the publisher's tracker-state classes) and touches none of the PR's files, so GitHub's squash merge produces exactly the tree CI tested plus those tracker changes. Any other movement (code, specs, skills, or a tracker file the PR also changes) still requires merging `main` in and a new green CI. | .trackers/z-nile/issues/active/c0152/c0152.md:37 | .trackers/z-nile/issues/active/c0152/check.sh:42 | z-nile/go/internal/cmd/mergeready/mergeready.go:144 |
| c0152:S1: State the exception in zz-rules Merging step 4 with the exact test (e.g. `git diff --name-only <green head>...origin/main` lists only tracker-state paths, disjoint from `git diff --name-only origin/main...HEAD`), and give it one helper (`./zn merge-ready <pr>` or a function `done`/the Merging poll uses) so leads don't each improvise it. | .trackers/z-nile/issues/active/c0152/c0152.md:73 | .trackers/z-nile/issues/active/c0152/check.sh:46 | z-nile/go/cmd/zn/main.go:64 |
| c0152:S2: A spec case for each side: a tracker-only spend row on main allows the merge; a code commit, or a tracker file the PR also edits, does not. | .trackers/z-nile/issues/active/c0152/c0152.md:148 | .trackers/z-nile/issues/active/c0152/check.sh:40 | z-nile/go/internal/cmd/mergeready/mergeready.go:144 |
| c0152:AC1: `./zn merge-ready` exits 0 for unchanged or tracker-only disjoint `main` (including an appended `spend.md` row and a new item's `check.sh`) and makes zero `gh` calls when run offline with `--head <sha>`. | .trackers/z-nile/issues/active/c0152/c0152.md:37 | .trackers/z-nile/issues/active/c0152/check.sh:40 | z-nile/go/internal/cmd/mergeready/mergeready.go:19 |
| c0152:AC2: `./zn merge-ready` exits 1 naming the offending commit or path for non-tracker commits (code, skill, authority config, `watch-passed`, symlink, edited sequestered `check.sh`, merge commit containing code) or overlapping tracker files (exact match, `.trackers/next`, case-only collision, rename source, intermediate commit reverted on `main`). | .trackers/z-nile/issues/active/c0152/c0152.md:54 | .trackers/z-nile/issues/active/c0152/check.sh:42 | z-nile/go/internal/cmd/mergeready/judge.go:135 |
| c0152:AC3: `./zn merge-ready` fails closed (exit 1) on `gh` errors, invalid JSON, non-`OPEN` PR, non-`main` base, `--head` mismatch, `--base` not an ancestor of `--main`, `head` already contained in `--main`, and unreadable `projects.toml`; usage errors exit 2. | .trackers/z-nile/issues/active/c0152/c0152.md:40 | .trackers/z-nile/issues/active/c0152/check.sh:44 | z-nile/go/internal/cmd/mergeready/judge.go:33 |
| c0152:AC4: `zz-rules/SKILL.md` (Worktrees read-only list, Merging step 4, Other commands) and `zz-execute/SKILL.md` (Phase 6 step 1) document the tracker-only moving-main exception with `./zn merge-ready`, keeping every phrase pinned by `c0172`/`c0239` and introducing none they forbid (`green CI`, `statusCheckRollup`, `missing CI`). | .trackers/z-nile/issues/active/c0152/c0152.md:79 | .trackers/z-nile/issues/active/c0152/check.sh:46 | z-nile/go/cmd/zn/main.go:64 |
| c0152:AC5: `z-nile/go/internal/cmd/mergeready` reuses `trackerstate.CheckEach` and `trackerstate.ParseRaw`, is registered in `commands.go`, `main.go`, `wave_b3.go` (`readOnly: true`), and excluded from `allowedInAHost`; `gofmt -l`, `go vet`, `TestNativeGoCommands` (89), `internal/cmd/gostatus` (89), `internal/cmd/mergeready`, and `internal/modtest` pass, with no `.luau` files in `acceptance/`. | .trackers/z-nile/issues/active/c0152/c0152.md:73 | .trackers/z-nile/issues/active/c0152/check.sh:48 | z-nile/go/cmd/zn/wave_b3.go:19 |
| c0152:AC6: none | .trackers/z-nile/issues/active/c0152/c0152.md:167 | .trackers/z-nile/issues/active/c0152/check.sh:48 | z-nile/go/internal/cmd/mergeready/mergeready.go:19 |
| c0152:AC7: none | .trackers/z-nile/issues/active/c0152/c0152.md:170 | .trackers/z-nile/issues/active/c0152/check.sh:48 | z-nile/go/internal/cmd/mergeready/mergeready.go:19 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | c0152:AC5 |
| z-nile/go/cmd/zn/commands_test.go | c0152:AC5 |
| z-nile/go/cmd/zn/main.go | c0152:S1, c0152:AC4, c0152:AC5 |
| z-nile/go/cmd/zn/wave_b3.go | c0152:AC5 |
| z-nile/go/cmd/zn/wave_b3_test.go | c0152:AC5 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0152:AC5 |
| z-nile/go/internal/cmd/mergeready/base_test.go | c0152:AC3 |
| z-nile/go/internal/cmd/mergeready/judge.go | c0152:AC1, c0152:AC2, c0152:AC3, c0152:AC5 |
| z-nile/go/internal/cmd/mergeready/judge_test.go | c0152:AC1, c0152:AC2, c0152:AC3, c0152:AC5 |
| z-nile/go/internal/cmd/mergeready/mergeready.go | c0152:P1, c0152:P2, c0152:S2, c0152:AC1, c0152:AC2, c0152:AC3, c0152:AC5, c0152:AC6, c0152:AC7 |
