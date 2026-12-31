# decisions

## D1 | implementation | 2026-12-31 | Default app-live.node.js to z-nile/app when no arg is passed
- Trigger: guess
- Choice: Fall back to path.resolve(__dirname, '..', '..', 'app') in z-nile/tests/tooling/app-live.node.js when process.argv[2] is omitted
- Alternatives: Stop with questions.md to ask owner to fix f0853/check.sh; edit sequestered check.sh (forbidden)
- Pros: Keeps sequestered check.sh untouched; leaves explicit-argument callers unchanged; runs the full real check against z-nile/app without blocking
- Cons: Missing-argument invocation now defaults to z-nile/app instead of exiting 2 with a usage message
- Ref: G2

## D2 | implementation | 2026-12-31 | Settle F1 open-state fix at round 1 of 1
- Trigger: guess
- Choice: Fix F1 directly on the layer (2602b2bd49) and settle at easy's max 1 final-review round
- Alternatives: Raise f0853 to normal for a second review round; leave F1 unfixed
- Pros: Fixes the real 2s poll collapse bug with dedicated red-then-green tests without extra review-round overhead
- Cons: No independent second review round re-checks the F1 fix commit before owner approval
- Ref: G3
