# Trace: R0247

Commit: 4407240e9a8dd62e6626ab5a2ece9155e49dae01

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0467:P1: At `2e89bda0a`, four passages list conditions that a `./zn` command already checks and refuses on: `z-nile/skills/zz-execute/SKILL.md:89` (Phase 5 step 5's sentence on what `./zn done` refuses), `z-nile/skills/z-design/SKILL.md:16` (the "Claim it" sentences on what `./zn status <id> preparing` refuses), `z-nile/skills/z-design/SKILL.md:75` (the parenthesis on what `./zn status <id> prepared` refuses) and `z-nile/skills/z-ready/SKILL.md:18` (step 3's account of what `./zn ready` checks and publishes). |  |  |  |
| c0467:P2: None of the Solutions of `c0457`, `c0460`, `f0461`, `f0464`, `f0465` or `c0466` rewrites any of those four passages, so each one still holds a hand-written copy of a command's checks after all six land. |  |  |  |
| c0467:P3: Each copy goes stale whenever its command changes, as `f0461` shows: it adds a refusal to `./zn status <id> prepared` without changing the parenthesis at `z-design/SKILL.md:75` that lists that command's refusals. |  |  |  |
| c0467:S1: In `z-idea`, `z-design`, `z-ready`, `z-work`, `z-code`, `zz-execute`, `zz-review`, `z-approve` and `z-nile/README.md`, a sentence is removed only when it states what a named `./zn` command checks, refuses, writes or prints, and that command, run in the case the sentence describes, prints a line naming the same condition. |  |  |  |
| c0467:S2: No sentence is removed if it forbids an action ("never", "do not"), says what to do after a command refuses, or names something a command does not check (for example `z-ready/SKILL.md:13`, "`ready` doesn't check this one"). |  |  |  |
| c0467:S3: Each removed passage is replaced by one sentence that names the command and the moment to run it. |  |  |  |
| c0467:S4: The design lists every removed sentence next to the command and the line that command prints in its place, and the four passages in the Problem are removed under this rule except for any condition whose command prints no such line, which stays. |  |  |  |
| c0467:S5: The design lists every promoted spec under `z-nile/tests/acceptance/` that reads a file this chore changes and would fail after the change. The chore narrows each one in its own change and names it on its own `Overrides:` line (z-design step 3, "Any other type"). Any narrowed spec with a row in `PINNED` in `z-nile/tests/acceptance/c0172/narrowed.spec.luau` gets that row's digest recomputed in the same change. |  |  |  |
| c0467:S6: c0467's `depends_on` lists `c0457`, `c0460`, `f0461`, `f0464`, `f0465` and `c0466`, and its design is written against the text on main once all six have landed. |  |  |  |
| c0467:AC1: `z-nile/skills/zz-execute/SKILL.md` Phase 5 step 5 drops the `./zn done` refusal list sentence and keeps `./zn done R0010` with the moment to run it, the binding commit `Verdict:`/`Trace:` sentence, and the `./zn approve` recovery sentence. |  |  |  |
| c0467:AC2: `z-nile/skills/z-design/SKILL.md` step 1 "Claim it" drops the `./zn status <id> preparing` refusal clauses/sentences and keeps the publish-on-`origin/main` command-and-moment sentence, the `idea:` frontmatter sentence, and the legacy, give-back, `unfold`, `rework`, and raftless sentences. |  |  |  |
| c0467:AC3: `z-nile/skills/z-design/SKILL.md` step 5.5 drops the `./zn status <id> prepared` refusal clause inside the parenthesis and keeps `(carried: it edits the local document)` and the offline `PICKMAN_PUBLISH=0` recovery. |  |  |  |
| c0467:AC4: `z-nile/skills/z-ready/SKILL.md` step 2 drops the three `./zn ready`-enforced bullets and replaces its lead-in with a command-and-moment sentence while keeping pre-code approval, unchecked acceptance specs (`ready` doesn't check this one), `depends_on` recovery, `origin/main`, and `--on`; step 3 drops the printed checks/pull/prompt recap and keeps the command, moment, `check.sh` path-rewrite note, and gitignored `prompt.md` note. |  |  |  |
| c0467:AC5: `z-nile/skills/zz-review/SKILL.md` line 71 drops the redundant `./zn lessons --check-review` refusal sentence while keeping the run instruction and send-back rule. |  |  |  |
| c0467:AC6: `## Guess mode`, `## Headless`, and `## Lessons` pointer lines, plus the five unchanged in-scope files (`z-idea`, `z-work`, `z-code`, `z-approve`, `z-nile/README.md`) remain intact. |  |  |  |
| c0467:AC7: the 14 promoted doc specs and 4 tooling skill specs reading the four edited skills pass. |  |  |  |
| c0467:AC8: `./zn skills --check` passes. |  |  |  |
| c0467:AC9: none |  |  |  |
| c0467:AC10: none |  |  |  |

## Source files

| file | claims |
|---|---|
