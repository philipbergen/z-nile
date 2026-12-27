# Trace: R0545

Commit: c966b94f5571a430226a9170893fc627a1b59659

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0421:P1: One review round is enforced for every ticket whatever its risk (`dispatch.filing` refuses a second, and the skills z-design, zz-review, z-raft, zz-execute and zz-rules say so). | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:P2: The worker's next action stays on "review" forever after a review said changes, even when every finding is answered, because `workread.reviewState` counts only an approve verdict. | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:P3: `.models.toml` gives one model per role whatever the ticket, with fallback lists to other CLIs. | .trackers/z-nile/issues/active/f0421/f0421.md:66 | .trackers/z-nile/issues/active/f0421/check.sh:57 | .models.toml:119, z-nile/go/internal/cmd/guardutil/models.go:1272 |
| f0421:P4: Only `./zn dispatch` reads `.models.toml`, so no activity in a person-started z-work session gets a configured model. | .trackers/z-nile/issues/active/f0421/f0421.md:70 | .trackers/z-nile/issues/active/f0421/check.sh:58 | z-nile/go/internal/cmd/guardutil/models.go:2158, z-nile/go/internal/cmd/guardutil/models.go:2410 |
| f0421:P5: Design review takes 43% and design 25% of recorded agent-minutes across done tickets, and nothing lets a low-risk ticket spend less. | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:S1: Each ticket records a risk level (easy, normal or risky), chosen at design from its size, complexity and how easily it is fixed or reverted, and the owner can overrule it. | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:S2: TOML sets the maximum review rounds per stage (design, implementation) for each level, and a separate maximum for the idea stage, where the level is not yet known. | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:S3: The skills state that these numbers are maximums and that a review should find everything in its first round. | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:S4: A review whose findings are all answered counts as settled, so the worker's next action moves past "review". | not met: "Q4=Option A (keep `[catalog]` + `offers` + strict preference order in `f0421`; split `--prefer` to `f0802` and `--consent` to `f0803`)" |  |  |
| f0421:S5: TOML defines the aliases xlight, light, heavy and ultra per CLI, each as a model, effort and context. | .trackers/z-nile/issues/active/f0421/f0421.md:66 | .trackers/z-nile/issues/active/f0421/check.sh:57 | .models.toml:119, z-nile/go/internal/cmd/guardutil/models.go:1272 |
| f0421:S6: TOML gives each activity (design, design review, code, code review), per level, either an alias or a specific model-effort-context. | .trackers/z-nile/issues/active/f0421/f0421.md:69 | .trackers/z-nile/issues/active/f0421/check.sh:57 | z-nile/go/internal/cmd/guardutil/models.go:1326, z-nile/go/internal/cmd/guardutil/models.go:1343 |
| f0421:S7: The seed is: easy writes design and code with xlight and reviews both with light; normal writes with light and reviews with heavy; risky writes with heavy and reviews with ultra. | not met: "Q3=Option A (minimal `[catalog]` + `offers` seed derived strictly from today's `.models.toml` lineup keeping current explicit CLI tables intact)" |  |  |
| f0421:S8: The seed defines the four aliases as four different models on every CLI it configures, so every seeded level gives a writer and its reviewer different models. | not met: "Q3=Option A (minimal `[catalog]` + `offers` seed derived strictly from today's `.models.toml` lineup keeping current explicit CLI tables intact)" |  |  |
| f0421:S9: The final gate uses ultra at every level. | not met: "Q3=Option A (minimal `[catalog]` + `offers` seed derived strictly from today's `.models.toml` lineup keeping current explicit CLI tables intact)" |  |  |
| f0421:S10: When the configuration is read, any level and stage whose writer and reviewer resolve to the same model name (whatever the effort and context) is refused with an error naming the level, the stage and the model. | not met: "same-model reviews are allowed and recorded with `same-model=yes`" |  |  |
| f0421:S11: That refusal happens before any activity starts, and no model is ever quietly replaced. | not met: "same-model reviews are allowed and recorded with `same-model=yes`" |  |  |
| f0421:S12: When the active CLI cannot deliver the model an activity names, that is an error telling the person to switch configuration or CLI. | .trackers/z-nile/issues/active/f0421/f0421.md:72 | .trackers/z-nile/issues/active/f0421/check.sh:59 | z-nile/go/internal/cmd/guardutil/models.go:1343, z-nile/go/internal/cmd/guardutil/models.go:1702 |
| f0421:S13: The same configuration is read and applied in a person-started z-work session and under `./zn dispatch`. | .trackers/z-nile/issues/active/f0421/f0421.md:70 | .trackers/z-nile/issues/active/f0421/check.sh:58 | z-nile/go/internal/cmd/guardutil/models.go:2014, z-nile/go/internal/cmd/guardutil/modelpreflight.go:204 |
| f0421:S14: This ticket takes over the round rules of f0417, c0418, c0251, c0306 and c0325 and the note in c0166. | not met: "closed `c0325` via PR #1671 and captured the remaining Go gaps in `d0798`, `d0799`, `c0800`" |  |  |
| f0421:AC1: catalog and offers resolve in strict preference order without leaking into explicit CLI lists | .trackers/z-nile/issues/active/f0421/f0421.md:66 | .trackers/z-nile/issues/active/f0421/check.sh:57 | z-nile/go/internal/cmd/guardutil/models.go:1272, z-nile/go/internal/cmd/guardutil/models.go:1326, z-nile/go/internal/cmd/guardutil/models.go:1343 |
| f0421:AC2: shared callers and exact effort-carrying offers stay consistent across guardutil | .trackers/z-nile/issues/active/f0421/f0421.md:70 | .trackers/z-nile/issues/active/f0421/check.sh:58 | z-nile/go/internal/cmd/guardutil/models.go:1267, z-nile/go/internal/cmd/guardutil/models.go:1566, z-nile/go/internal/cmd/guardutil/modelpreflight.go:204 |
| f0421:AC3: catalog guardrails fail closed for closer catalogs, unplaced or upward entries, duplicates, -fast, and missing offers | .trackers/z-nile/issues/active/f0421/f0421.md:72 | .trackers/z-nile/issues/active/f0421/check.sh:59 | z-nile/go/internal/cmd/guardutil/models.go:675, z-nile/go/internal/cmd/guardutil/models.go:1272, z-nile/go/internal/cmd/guardutil/models.go:1297, z-nile/go/internal/cmd/guardutil/models.go:1566 |
| f0421:AC4: root .models.toml carries the minimal catalog and offers seed with zero routing changes | .trackers/z-nile/issues/active/f0421/f0421.md:71 | .trackers/z-nile/issues/active/f0421/check.sh:60 | .models.toml:119, .models.toml:126, .models.toml:132, .models.toml:143, .models.toml:151, .models.toml:169 |
| f0421:AC5: Go hygiene, touched package unit tests, and promoted root lineup specs pass | .trackers/z-nile/issues/active/f0421/f0421.md:133 | .trackers/z-nile/issues/active/f0421/check.sh:61 | z-nile/go/internal/cmd/guardutil/catalog_test.go:8, z-nile/go/internal/cmd/guardutil/catalog_test.go:37, z-nile/go/internal/cmd/guardutil/catalog_test.go:81, z-nile/go/internal/cmd/guardutil/catalog_test.go:116, z-nile/go/internal/cmd/guardutil/catalog_test.go:192 |
| f0421:AC6: None. | .trackers/z-nile/issues/active/f0421/f0421.md:218 | .trackers/z-nile/issues/active/f0421/check.sh:61 | z-nile/go/internal/cmd/guardutil/models.go:1272 |
| f0421:AC7: None. | .trackers/z-nile/issues/active/f0421/f0421.md:221 | .trackers/z-nile/issues/active/f0421/check.sh:61 | z-nile/go/internal/cmd/guardutil/models.go:1272 |

## Source files

| file | claims |
|---|---|
| .models.toml | f0421:P3, f0421:S5, f0421:AC4 |
| z-nile/go/internal/cmd/guardutil/catalog_test.go | f0421:AC5 |
| z-nile/go/internal/cmd/guardutil/modelpreflight.go | f0421:S13, f0421:AC2 |
| z-nile/go/internal/cmd/guardutil/models.go | f0421:P3, f0421:P4, f0421:S5, f0421:S6, f0421:S12, f0421:S13, f0421:AC1, f0421:AC2, f0421:AC3, f0421:AC6, f0421:AC7 |
