# Trace: R0627

Commit: 9b36f4e9fdd5c50122af331d26ecb8003370b583

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0882:P1: Tickets whose design-review round hits the `[rounds] design.<risk>` cap inside a local plumbing stage directory (`.cache/plumbing/<id>/.trackers/<project>/issues/<id>/`) with `Verdict: changes` and a matching `design-refute-NNN.md` marking every finding `fixed` (observed in `c0250` round 13 of 13 after `origin/main` W4, `c0251` round 4 of 4, and `c0083` round 3 of 3) cannot run a verification review round or pass `prepared` validation. |  |  |  |
| d0882:P2: Issues whose `origin/main` snapshot has `design: ready` with only pre-`Design record:` `design-review-NNN.md` files (observed in `c0691` with 3 approving unquoted reviews and `c0083` with 1 unquoted review) receive `minRound = 1` from `query.DesignMinRound`, forcing human-terminal `zn rework` before a hash-quoted review round can run even though `trackerfmt.DesignReviewProblem` rejects the latest committed review for lacking `Design record:`. |  |  |  |
| d0882:P3: **Reproduction**: `zn dispatch zz-review c0250 --mode design` (or `c0251`, `c0083`, `c0691`) refuses with `settled the review (approve, or answered at round N of M): there is no further round` via `z-nile/go/internal/dispatch/filing.go:183`, while `zn status <id> prepared` and `stagegate` refuse via `validateLatestRound` (`z-nile/go/internal/trackerfmt/designrecord.go:239-257`) because the latest review says `Verdict: changes` or lacks `Design record:`. |  |  |  |
| d0882:P4: **Root cause**: `query.DesignMinRound` (`z-nile/go/internal/cmd/query/rounds.go:224`, introduced by `d0855` / commit `7098f79833`) returns `1` unconditionally whenever `mainRef` has `design: ready` even when zero committed reviews on `mainRef` quote `Design record:`, and `NextRoundStep` (`z-nile/go/internal/trackerfmt/rounds.go`) plus `stepFiling` (`z-nile/go/internal/dispatch/filing.go:183`) provide no single bounded verification round at the epoch cap when `design-refute-NNN.md` marks every finding `fixed`. |  |  |  |
| d0882:S1: Keep `query.DesignMinRound` anchored strictly on immutable `mainRef` history so unmerged edits to `rework.md`, `design:`, or review files in a worktree or `.cache/plumbing/<id>/.trackers/<project>/issues/<id>/` can never create a reopen epoch or reset `minRound`, and rebase `minRound` once past `mainRef`'s existing reviews only when `mainRef` has `design: ready`, at least one `design-review-NNN.md`, and `trackerfmt.HasAnyDesignRecordQuote` returns `false` for `mainRef`'s `design-review-*.md` files. |  |  |  |
| d0882:S2: When an issue reaches its epoch cap `N` (`minRound - 1 + [rounds] design.<risk>`) with `design-review-NNN.md` saying `Verdict: changes`, allow at most one extra verification round `N+1` per reopen epoch only when `design-refute-NNN.md` classifies every finding as `fixed` (zero `refuted`, `deferred`, `other`, or unanswered findings and no open human questions) and `zn check-design <id>`, `zn explain <id>` (when `explainer.html` exists), and `zn decision check <id>` (when `decisions.md` exists) each exit 0. |  |  |  |
| d0882:S3: Close the reopen epoch immediately after round `N+1` so that if round `N+1` returns `Verdict: changes` or fails to approve with a matching `Design record:` hash, `filing.go` refuses round `N+2` and the ticket stops for owner-recorded rework or escalation. |  |  |  |
| d0882:S4: Keep `validateLatestRound` unchanged across `stagegate` and `status` as a general tooling invariant, verified with throwaway fixture repositories under `.cache/`, so any affected issue passes `prepared` validation only after a clean design review approves and quotes the matching `Design record: <hash>` line. |  |  |  |
| d0882:S5: Escalate this issue's frontmatter `approval:` field to `pre-code` so the owner approves the design-review round-cap and reopen-epoch guard design before any `z-nile` code changes are written. |  |  |  |
| d0882:AC1: An issue on `origin/main` with `design: ready`, at least one `design-review-NNN.md`, and zero `Design record:` quotes rebases `minRound` once past `origin/main`'s reviews so `zn rounds` and `zn dispatch zz-review --mode design` run round `max+1` and `zn status <id> prepared` passes after approval with `Design record:`; once a `Design record:`-quoted review is committed on `origin/main` with `design: ready`, `minRound` stays at `1`. |  |  |  |
| d0882:AC2: An issue reaching its epoch cap `N` inside a local plumbing stage (`.cache/plumbing/<id>/`) with `Verdict: changes`, `design-refute-NNN.md` marking every finding `fixed`, zero open human questions, and passing `check-design`, `explain` (when `explainer.html` exists), and `decision check` (when `decisions.md` exists) is granted verification round `N+1` by `zn rounds` and `zn dispatch zz-review --mode design`, and passes `zn status <id> prepared` once round `N+1` approves with a matching `Design record:` hash. |  |  |  |
| d0882:AC3: The reopen epoch closes immediately after round `N+1`: if round `N+1` returns `Verdict: changes` (even with `design-refute-(N+1).md` marking every finding `fixed`), `zn dispatch zz-review --mode design` refuses round `N+2` without invoking the reviewer CLI, and `zn status <id> prepared` continues to refuse `Verdict: changes` or missing `Design record:`. |  |  |  |
| d0882:AC4: At epoch cap `N`, verification round `N+1` is refused without invoking the reviewer CLI when `design-refute-NNN.md` has any non-`fixed` finding (`refuted`, `deferred`, `other`, or unanswered), `## Open to the human` has an unruled bullet, or `check-design`, `explain` (when `explainer.html` exists), or `decision check` (when `decisions.md` exists) fails. |  |  |  |
| d0882:AC5: Unmerged edits in a worktree or `.cache/plumbing/<id>/` (adding `rework.md`, flipping `design: ready` to `design: draft`, or stripping `Design record:` from committed reviews) never change `minRound` or grant a reopen epoch; `DesignMinRound` stays anchored strictly on `origin/main`. |  |  |  |
| d0882:AC6: none |  |  |  |
| d0882:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/deliveryutil/capverify.go |  |
| z-nile/go/internal/cmd/deliveryutil/capverify_test.go |  |
| z-nile/go/internal/cmd/dispatch/reopen_test.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/query/options.go |  |
| z-nile/go/internal/cmd/query/rounds.go |  |
| z-nile/go/internal/cmd/query/rounds_test.go |  |
| z-nile/go/internal/trackerfmt/rounds.go |  |
| z-nile/go/internal/trackerfmt/rounds_test.go |  |
