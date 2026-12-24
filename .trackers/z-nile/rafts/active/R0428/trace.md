# Trace: R0428

Commit: cec7718c80663004a679bec5bfd1d8382c180fcb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0314:P1: ./zn approve and ./zn status <id> prepared apply the same open-list rule ./zn ready does (openlist.problem: a refuted finding, a high not answered fixed, or a failed Judged criterion must be a ruled bullet under ## Open to the human), and the refute parser either accepts the severity tag an author copies from the review's heading (- F1 [high]: fixed:) or every command refuses it with the expected form, so a design never reaches ready before the mismatch is seen. Seen 2026-11-13: c0264's design-refute-009 wrote '- F1 [high]: fixed: ...'; openlist.answerKind (pattern '- F1:') read all eleven as unanswered, so ./zn ready R0092 refused with 'open to the human (F1, F4)' after the user had approved c0264 and R0092's rafting PR had merged; approve and status prepared check only openlist.pending (bullets carry a ruling) and let it through. The fix took two more PRs (#333, #334), because R0092's grouped hash covers the refute file and fold refuses a member origin/main still lists. |  |  |  |
| c0314:AC1: ./zn approve applies the same open-list rule as ./zn ready across worktree, origin/main, origin/<layer>, and batch paths |  |  |  |
| c0314:AC2: refute lines carrying a severity tag are parsed across rounds, status prepared, and approve while preserving review severity checks |  |  |  |
| c0314:AC3: Go formatting, vet, sigguard, modtest, and touched-package tests pass |  |  |  |
| c0314:AC4: None. |  |  |  |
| c0314:AC5: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve.go |  |
| z-nile/go/internal/cmd/approve/approve_test.go |  |
| z-nile/go/internal/cmd/approve/batch.go |  |
| z-nile/go/internal/cmd/approve/place.go |  |
| z-nile/go/internal/cmd/approve/plumbing.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/query/rounds_test.go |  |
| z-nile/go/internal/completion/completion_test.go |  |
| z-nile/go/internal/trackerfmt/rounds.go |  |
