# harvest

- design-review-001 F1 (erred z-design): one-off: omitted live-cli.watch.txt, golden-approve__walk.txt, and cmd/zn/main.go usage entry from initial design; fixed in f0598.md, check.sh, and TestF0598AC1
- design-review-001 F2 (erred z-design): one-off: localSnapshot watched refs/remotes/origin/main without triggering local Sync on ref change and AC3 lacked a git-ref update test; fixed in f0598.md and acceptance/wait_test.go
- design-review-001 F3 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-001 F4 (erred z-design): one-off: signal.NotifyContext cannot distinguish SIGINT (130) from SIGTERM (143) and AC2 only checked err != nil; fixed with owned signal.Notify channel and exit 143 assertion
- design-review-001 F5 (erred z-design): one-off: wave_b3 RunSync called sync.Run without --sync-board (detaching zn-sync-board) and buildZN lacked TestMain cleanup; fixed with --sync-board and TestMain
- design-review-001 F6 (erred z-design): one-off: localSnapshot hardcoded tests/acceptance/<id>/ instead of tracker.Registry.PromotedDir; fixed in f0598.md
- design-review-002 F1 (erred zz-review): one-off: defer os.RemoveAll inside TestMain was bypassed by os.Exit (copying f0709 pattern); fixed by extracting runMain(m) int
