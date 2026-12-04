# Trace: R0231

Commit: 3cca7b7f748deb3a5b6914b85c9db90696d84714

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0473:P1: Under headless dispatch, the instructions in `z-nile/skills/zz-rules/SKILL.md` prohibit autonomous decisions unconditionally, forcing unattended runs to halt and escalate execution mechanics such as ticket ordering, `depends_on` sequencing, chore splitting, and review tactics. |  |  |  |
| c0473:S1: Update the Headless section in `z-nile/skills/zz-rules/SKILL.md` and escalation rules in `z-nile/skills/z-design/SKILL.md` and `z-nile/skills/zz-review/SKILL.md` to instruct dispatched agents to decide ticket ordering, `depends_on` sequencing, chore splits, and review tactics autonomously by recording each choice in `guesses.md` via `./zn guess` without halting, while continuing to escalate scope changes, invariant violations, and missing credentials to `$ZN_DISPATCH_DIR/questions.md` or `## Open to the human`. |  |  |  |
| c0473:AC1: `tests/tooling/headless-autonomy.spec.luau` |  |  |  |
| c0473:AC2: None. |  |  |  |
| c0473:AC3: None. |  |  |  |

## Source files

| file | claims |
|---|---|
