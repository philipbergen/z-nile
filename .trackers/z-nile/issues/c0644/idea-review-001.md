# Idea review 001

## Findings

- F1: "Runs its golden cases serially" and "have no `t.Parallel()` calls" are false. Each golden subtest already calls `t.Parallel()` (`z-nile/go/internal/porttest/port_golden_test.go:761`), limited by a semaphore of `max(2, min(8, NumCPU/2))` (`:758`). State what is actually missing: the top-level calls, parallel host-refusal subtests and the annotations.
- F2: "The tty responder can send input unboundedly" is false, because `port_golden_test.go:513` stops it after 100 sends, one per second. No other Problem sentence justifies changing it to 500 sends at 0.2 s. Either state the measured wait this change removes or drop it.
- F3: "Dominated by the porttest package" names no command or measurement. f0615's `design-review-001.md:43` records porttest at 349 of 1,542 CPU-s (about 23%), close to dispatch (306) and cmd/zn (280), which argues against dominance by CPU. Give porttest's measured share or wall time, so a reader can check the claim and tell whether the template and parallel work helped.

## Verdict

revise
