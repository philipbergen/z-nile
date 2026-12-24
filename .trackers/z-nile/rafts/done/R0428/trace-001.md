# Trace: R0428

Commit: cec7718c80663004a679bec5bfd1d8382c180fcb

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0314:P1: ./zn approve and ./zn status <id> prepared apply the same open-list rule ./zn ready does (openlist.problem: a refuted finding, a high not answered fixed, or a failed Judged criterion must be a ruled bullet under ## Open to the human), and the refute parser either accepts the severity tag an author copies from the review's heading (- F1 [high]: fixed:) or every command refuses it with the expected form, so a design never reaches ready before the mismatch is seen. Seen 2026-11-13: c0264's design-refute-009 wrote '- F1 [high]: fixed: ...'; openlist.answerKind (pattern '- F1:') read all eleven as unanswered, so ./zn ready R0092 refused with 'open to the human (F1, F4)' after the user had approved c0264 and R0092's rafting PR had merged; approve and status prepared check only openlist.pending (bullets carry a ruling) and let it through. The fix took two more PRs (#333, #334), because R0092's grouped hash covers the refute file and fold refuses a member origin/main still lists. | .trackers/z-nile/issues/active/c0314/c0314.md:48 | .trackers/z-nile/issues/active/c0314/check.sh:36, .trackers/z-nile/issues/active/c0314/check.sh:37 | z-nile/go/internal/trackerfmt/rounds.go:194, z-nile/go/internal/cmd/approve/approve.go:479 |
| c0314:AC1: ./zn approve applies the same open-list rule as ./zn ready across worktree, origin/main, origin/<layer>, and batch paths | .trackers/z-nile/issues/active/c0314/c0314.md:52 | .trackers/z-nile/issues/active/c0314/check.sh:36 (runs TestC0314AC1_ApproveAppliesOpenProblem) | z-nile/go/internal/cmd/deliveryutil/readycheck.go:613, z-nile/go/internal/cmd/approve/place.go:353, z-nile/go/internal/cmd/approve/approve.go:447, z-nile/go/internal/cmd/approve/plumbing.go:278, z-nile/go/internal/cmd/approve/batch.go:814 |
| c0314:AC2: refute lines carrying a severity tag are parsed across rounds, status prepared, and approve while preserving review severity checks | .trackers/z-nile/issues/active/c0314/c0314.md:49 | .trackers/z-nile/issues/active/c0314/check.sh:37 (runs TestC0314AC2_TaggedRefuteLinesParsed) | z-nile/go/internal/trackerfmt/rounds.go:194 |
| c0314:AC3: Go formatting, vet, sigguard, modtest, and touched-package tests pass | .trackers/z-nile/issues/active/c0314/c0314.md:376 | .trackers/z-nile/issues/active/c0314/check.sh:38 (runs ac3 gofmt, go vet, sigguard, modtest, and 9 Go packages) | z-nile/go/internal/cmd/approve/approve_test.go:1416, z-nile/go/internal/cmd/query/rounds_test.go:173, z-nile/go/internal/completion/completion_test.go:154 |
| c0314:AC4: None. | .trackers/z-nile/issues/active/c0314/c0314.md:392 (vacuous; empty Judged criteria list) | .trackers/z-nile/issues/active/c0314/check.sh:36 (vacuous; no Judged criteria) | z-nile/go/internal/cmd/approve/approve.go:479 (vacuous; no Judged criteria) |
| c0314:AC5: None. | .trackers/z-nile/issues/active/c0314/c0314.md:395 (vacuous; empty Observed criteria list) | .trackers/z-nile/issues/active/c0314/check.sh:36 (vacuous; no Observed criteria) | z-nile/go/internal/cmd/approve/approve.go:479 (vacuous; no Observed criteria) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/approve.go | c0314:P1, c0314:AC1 |
| z-nile/go/internal/cmd/approve/approve_test.go | c0314:AC1, c0314:AC3 |
| z-nile/go/internal/cmd/approve/batch.go | c0314:P1, c0314:AC1 |
| z-nile/go/internal/cmd/approve/place.go | c0314:P1, c0314:AC1 |
| z-nile/go/internal/cmd/approve/plumbing.go | c0314:P1, c0314:AC1 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0314:P1, c0314:AC1 |
| z-nile/go/internal/cmd/query/rounds_test.go | c0314:AC2, c0314:AC3 |
| z-nile/go/internal/completion/completion_test.go | c0314:AC2, c0314:AC3 |
| z-nile/go/internal/trackerfmt/rounds.go | c0314:P1, c0314:AC2 |
