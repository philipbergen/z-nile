# Review 003: f0742 (design mode)
Inputs: stage `.cache/plumbing/f0742` (`refs/zn/stage/f0742` at `98e82e92e32e8b42ddb62a8c19c863efc3053ff4`), `.trackers/z-nile/issues/f0742/{f0742.md,design-review-002.md,design-refute-002.md,harvest.md,check.sh,acceptance/ac4_refusal_classification_test.go,acceptance/ac5_schema_failure_retry_test.go}`, `z-nile/go/internal/modelstep/{adapters.go,final.go,modelstep_test.go}`

Round 2 resolution: F1 is fixed cleanly and verified.
- `acceptance/ac4_refusal_classification_test.go`: imports `"strings"` and splits both `refusalStream` (line 19) and `latchedStream` (line 31) on `"\n"` before passing to `feedAll`, while keeping `FinalAnswer` on the raw multi-line strings. Both 2-line streams decode line-by-line as valid JSON matching `claudeFeed` and `FinalAnswer` expectations.
- `acceptance/ac5_schema_failure_retry_test.go`: imports `"strings"` and splits both `badStream` (line 24) and `bedrockStream` (line 35) on `"\n"` before passing to `feedAll`, while keeping `FinalAnswer` on the raw strings. Both streams decode line-by-line as valid JSON.
- `f0742.md` (`## Unknowns & experiments` E5): updated to record the bounded runtime scratch-overlay check (`TestF0742RT_FeedAllStreamsDecodeJSON`) and cleanup via `./zn tmp rm`.
- `harvest.md`: records `design-review-002 F1 (erred zz-test, upstream zz-review)` matching Round 2's attribution.
- Verified `gofmt -l` clean on all acceptance specs, `ZN_STAGE_DIR=... ./zn check-design f0742` exit 0, and `ZN_STAGE_DIR=... ./zn promote-check f0742` OK. No new defects introduced in the touched lines.

Verdict: approve
