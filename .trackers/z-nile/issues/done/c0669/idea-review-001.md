# Idea review 001

## Findings

- F1: Problem 1 claims z-nile "does not recognize Gemini Helium as a model" and the Solution says it "accepts Gemini Helium wherever it accepts a Gemini model", which is not falsifiable as written and appears false for validation: [models.go](file:///Users/philipbergen/code/pickman/.worktree/capture-helium-model-support/z-nile/go/internal/cmd/guardutil/models.go#L173) and [models.go](file:///Users/philipbergen/code/pickman/.worktree/capture-helium-model-support/z-nile/go/internal/setup/models.go#L590) already accept any `gemini-*` ID, and the Solution never names the concrete Helium model IDs or effort variants (e.g., effort-suffixed for `agy` vs bare for `agent`) to assign.
- F2: Problem 1 ("is less capable") and Problem 2 ("would be enough") are subjective value judgments rather than claims a reader can test as true or false.
- F3: Requiring that "no z-nile reference to Gemini Hydrogen remains" is larger than the smallest solution: `gemini-4-hydrogen-*` appears as an arbitrary fixture string across unit tests, golden files under `z-nile/tests/fixtures/models/`, and historical acceptance specs (`c0492`, `c0494`) that do not affect live model recognition or defaults.
- F4: The non-goal ("will not change which models are assigned to heavy activities such as design, code and the final review") contradicts the Solution's blanket removal of Hydrogen: [models.go](file:///Users/philipbergen/code/pickman/.worktree/capture-helium-model-support/z-nile/go/internal/setup/models.go#L484-L540) currently assigns `gemini-4-hydrogen-high` to the `agy` preset's `heavy` alias and its `normal`/`risky` `design`, `raft`, and `code` defaults.

## Verdict

revise
