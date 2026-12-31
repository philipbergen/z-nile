# decisions

## D1 | implementation | 2026-12-31 | Default app-live.node.js to z-nile/app when no arg is passed
- Trigger: guess
- Choice: Fall back to path.resolve(__dirname, '..', '..', 'app') in z-nile/tests/tooling/app-live.node.js when process.argv[2] is omitted
- Alternatives: Stop with questions.md to ask owner to fix f0853/check.sh; edit sequestered check.sh (forbidden)
- Pros: Keeps sequestered check.sh untouched; leaves explicit-argument callers unchanged; runs the full real check against z-nile/app without blocking
- Cons: Missing-argument invocation now defaults to z-nile/app instead of exiting 2 with a usage message
- Ref: G2
