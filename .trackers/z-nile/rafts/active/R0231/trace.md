# Trace: R0231

Commit: 3cca7b7f748deb3a5b6914b85c9db90696d84714

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0473:P1: Under headless dispatch, the instructions in `z-nile/skills/zz-rules/SKILL.md` prohibit autonomous decisions unconditionally, forcing unattended runs to halt and escalate execution mechanics such as ticket ordering, `depends_on` sequencing, chore splitting, and review tactics. | .trackers/z-nile/issues/active/c0473/c0473.md:30 | z-nile/tests/tooling/headless-autonomy.spec.luau:37 :: zz-rules Headless section allows autonomous execution mechanics via ./zn guess without halting | none |
| c0473:S1: Update the Headless section in `z-nile/skills/zz-rules/SKILL.md` and escalation rules in `z-nile/skills/z-design/SKILL.md` and `z-nile/skills/zz-review/SKILL.md` to instruct dispatched agents to decide ticket ordering, `depends_on` sequencing, chore splits, and review tactics autonomously by recording each choice in `guesses.md` via `./zn guess` without halting, while continuing to escalate scope changes, invariant violations, and missing credentials to `$ZN_DISPATCH_DIR/questions.md` or `## Open to the human`. | .trackers/z-nile/issues/active/c0473/c0473.md:31 | .trackers/z-nile/issues/active/c0473/check.sh:12 | none |
| c0473:AC1: `tests/tooling/headless-autonomy.spec.luau` | .trackers/z-nile/issues/active/c0473/c0473.md:33 | .trackers/z-nile/issues/active/c0473/check.sh:12 | none |
| c0473:AC2: None. | .trackers/z-nile/issues/active/c0473/c0473.md:52 | .trackers/z-nile/issues/active/c0473/check.sh:12 | none |
| c0473:AC3: None. | .trackers/z-nile/issues/active/c0473/c0473.md:55 | .trackers/z-nile/issues/active/c0473/check.sh:12 | none |

## Source files

| file | claims |
|---|---|
