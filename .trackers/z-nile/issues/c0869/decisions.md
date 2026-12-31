# decisions

## D1 | design | 2026-12-31 | Keep risk easy and use standalone tooling spec
- Trigger: guess
- Choice: Keep risk: easy with a Short note, write AC1 against z-nile/tests/tooling/agents-self-answer-rule.spec.luau, and leave no acceptance/ folder.
- Alternatives: Promote to risk: normal with a Go acceptance/ test and design review.
- Pros: Matches the single-paragraph doc change and satisfies deliveryutil.EasyNote without ceremony or over-building.
- Cons: Defers writing the tooling spec until execution (red-first).
- Ref: G1

## D2 | design | 2026-12-31 | Insert standalone rule paragraph after Untrusted data boundary
- Trigger: choice
- Choice: Insert **Answering your own questions:** as one standalone paragraph in AGENTS.md immediately after **Untrusted data boundary:** and before The skills live in ...
- Alternatives: Inline inside **Untrusted data boundary:** or inside **Non-negotiable:**; append at the end of AGENTS.md.
- Pros: Keeps all existing AGENTS.md paragraphs untouched (zero Overrides needed) and groups the rule with the other repo-wide behavioral rules.
- Cons: Slightly lengthens AGENTS.md by one concise paragraph.
- Ref: none
