# decisions

## D1 | idea | 2026-12-27 | Scope f0818 to replay harness
- Trigger: choice
- Choice: Run caller-supplied check commands against pre-fix commits of done/d* defects and current main
- Alternatives: Bundle LLM check synthesis and nightly zn dream hook into f0818
- Pros: Deterministic, falsifiable, zero LLM cost during backtest; composable with dream or manual runs
- Cons: Candidate check synthesis and dream integration remain separate follow-up tickets
- Ref: none

## D2 | design | 2026-12-27 | Use reused shared scratch clone under .cache/.tmp/
- Trigger: choice
- Choice: Clone once with git clone --shared --no-checkout, remove origin, and step commits with git checkout --detach --force + git clean -fdx
- Alternatives: git archive per commit; git worktree add per commit
- Pros: 9x faster per commit than git archive (0.48s vs 4.18s measured), preserves .git for git-based checks, never mutates source .git/worktrees
- Cons: Initial 0.15s clone and 4.8s first checkout
- Ref: none

## D3 | design | 2026-12-27 | Resolve pre-fix commits via first-parent bind and direct commit subjects
- Trigger: choice
- Choice: Match exact R*: bind ... dNNNN merge commit first, then direct dNNNN: commit; skip unresolvable or ambiguous defects with reasons
- Alternatives: git log --diff-filter=A on done/d*/d*.md; fail run on unresolvable defect
- Pros: Unambiguously resolves 70/73 real defects without false-matching tracker layout move commit R0223: bind c0489; avoids aborting on legacy pre-bind defects
- Cons: 3 legacy pre-bind pickman defects are skipped and reported
- Ref: none

## D4 | implementation | 2026-12-27 | Strip z-nile/bin from PATH when ZN_REAL_GIT is dropped
- Trigger: guess
- Choice: Strip z-nile/bin entries from PATH in both backtest.SanitizeEnv and acceptance/backtest_test.go cleanEnv()
- Alternatives: Forward ZN_REAL_GIT into untrusted check commands
- Pros: Matches gittest.CleanPath, eval/runner.go, and livecmd/client.go; avoids leaking ZN_* variables into untrusted checks; lets git work under zn dispatch
- Cons: Modifies one helper line in acceptance/backtest_test.go (recorded as G1 for reviewer audit)
- Ref: G1
