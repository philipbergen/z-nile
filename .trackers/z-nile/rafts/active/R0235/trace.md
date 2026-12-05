# Trace: R0235

Commit: 780b957c878dc3cc6da9012f75b3bca917307c54

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0465:P1: Outside `./zn dispatch`, `./zn ready` asks no approval of a `normal` or `risky` member and lets through a guess recorded since its approval (f0399's rule, `z-nile/engine/readycheck.luau:242`), and `./zn work next` then hands its code out, so the owner first rules on that ticket's guesses at `./zn done`, after the build and review tokens are spent. |  |  |  |
| f0465:P2: A `change` ruling (`./zn approve --ruling <run> <issue-id> change --stage idea/design/code`) names a stage, but no `./zn rework` command exists to move the ticket back to that stage. |  |  |  |
| f0465:S1: Outside `./zn dispatch`, `./zn ready` refuses a `normal` or `risky` member unless `approval.standing` reports `holds` for its prepared contract, and the refusal leaves the ticket in the `./zn approve` queue. |  |  |  |
| f0465:S2: `./zn work next` hands out no coding action for a `normal` or `risky` ticket that has no layer commit yet unless its approval holds; once its layer has a commit, a guess recorded during the build does not stop it, and the ticket runs to `./zn done` as it does today. |  |  |  |
| f0465:S3: `easy` tickets are readied and built with no approval, exactly as today, and `./zn done` asks for their approval as it does now. |  |  |  |
| f0465:S4: `./zn rework <issue-id> --stage idea/design/code`, in `z-nile/engine/sendback.luau`, appends one entry to the ticket's `rework.md` in one tracker-only commit and sets its `status:` and `design:` lines by f0423 Design section 6's stage table, and `./zn approve --apply <run>` runs it for every confirmed `change` ruling. |  |  |  |
| f0465:S5: f0423 is revised to hand f0465 its Design section 6 (`./zn rework` and `rework.md`), AC10–AC12, AC16 and build steps 3–5, so f0423 no longer defines `./zn rework` or has `--apply` run it. |  |  |  |
| f0465:S6: f0423's Non-goal "The worker does not wait for approval before it designs, rafts or builds" is rewritten to say that building a `normal` or `risky` ticket waits for its approval. |  |  |  |
| f0465:AC1: Outside `./zn dispatch`, `./zn ready` (for both a backlog raft and a raftless prepared issue `<issue-id>`) refuses a `normal` or `risky` member whose `approval.standing` is not `holds` (no approval, guess recorded since approval, or stale contract), leaves the refused ticket (even with 0 guesses) in `./zn approve --queue`, and accepts it once approved so `approval.standing == "holds"`. |  |  |  |
| f0465:AC2: Under `ZN_DISPATCH=1`, `./zn ready` still refuses every member at every risk level (`easy` included) unless `approval.standing == "holds"`; outside `./zn dispatch`, `easy` tickets (raft or raftless) ready with no approval and with a guess recorded since approval, and `./zn done` asks for their approval as before. |  |  |  |
| f0465:AC3: On an active raft, `./zn work next` hands out no coding action (returns `wait` naming `./zn approve <id>`) for a `normal` or `risky` member that has no implementation commit yet unless its approval holds; once its layer has a non-start implementation commit, a build-time guess does not stop `./zn work next` (`finish` runs as today until `./zn done`); an `easy` member builds with no approval. |  |  |  |
| f0465:AC4: `./zn rework <id> --stage design` publishes one tracker-only commit (`tracker: rework <id> design W<n>`) appending an entry to `<issue dir>/rework.md` (append-only, with `guess`, `rejected` contract hash, `owner` note, optional `lesson`/`ask`/`into`), sets `design: draft` and stamps `status: new-...` (keeping an existing `preparing` stamp unchanged); `./zn work next` offers `draft` quoting all open entries even inside a backlog raft (and `./zn status <id> preparing` accepts claiming it), `./zn ready` refuses while the contract hash still equals `rejected`, and `status prepared` / `ready` refuse if a layer-only build guess named by `rework.md` is missing from `guesses.md`. |  |  |  |
| f0465:AC5: `./zn rework <id> --stage idea` publishes one tracker-only commit (`tracker: rework <id> idea W<n>`) setting `design: draft` and `status: new-...` (`preparing` kept); `./zn work next` offers `draft` quoting all open entries (keeping `idea` precedence when a `design` entry follows an `idea` entry) and naming `./zn idea <id> --text` + `./zn land`; `./zn status <id> preparing`, `./zn status <id> prepared` (including for tickets that already held `preparing`), and `./zn ready` refuse until a `tracker: new <id>` re-capture lands via `./zn land` (which accepts `idea-review-*.md`/`idea-refute-*.md`, waives `approvedDrift` during open `idea` rework, and refuses before pushing if the subject does not name `<id>` in `tracker: new`), after which `./zn capture <id>` returns the reworked idea and `preparing` -> redesign (including Guess-mode design-review bullets under `## Open to the human`) -> re-approval -> `./zn renumber` -> `ready` succeeds; for an active member, `--stage idea/design` from the main checkout stops the raft first and then publishes the rework commit. |  |  |  |
| f0465:AC6: `./zn rework <id> --stage code` records `rejected: patch <40-hex>` (the `git patch-id --stable` of the layer's finish commit, ignoring post-finish commits above it) and leaves `status:` and `design:` unchanged; `./zn work next` returns `rework` for that layer across `./zn restack` and `./zn sync` (with `rework.md` excluded from `trail.isDoc` and accepted as post-finish by `layergit` and `trace`) until a real code edit alters the finish commit's patch-id, after which the ticket waits for re-approval (`reworked since approval (W<n>)`) in `./zn approve --queue`, `./zn approve <id> --check`, `./zn work next`, and `./zn done`, and re-approving records a newer approval row and clears the wait; stopping a raft after a `code` rework never wedges `ready` or pre-code `approve`, while re-committing the rejected patch on the new raft still triggers `rework`. |  |  |  |
| f0465:AC7: `./zn rework` refuses, naming `rework` and the way out: unknown option flags, invalid or missing `--stage`, `--stage code` with no finished layer, `--stage idea/design` on an active member outside the main checkout, an unknown `--guess` id, an empty or missing `--note`, `--lesson`/`--ask` mismatch or `--ask` without `?`, `--lessons` (deferred to `f0423`), flag-value and unknown-flag spoofing (`--note --lessons`, `--note --help`, `-x --lessons`, `-- --lessons`), and any non-terminal, `ZN_DISPATCH`, `ZN_APPROVE_SESSION`, or agent-marker invocation in both `./zn` and the Go `zn` wrapper (`go test ./cmd/zn`). |  |  |  |
| f0465:AC8: `./zn approve --apply <run>` runs `./zn rework` for each confirmed (`y`) `change` ruling (including multiple `change` rulings on the same ticket in one `--apply` run, recording `outcome = reworked` in `applied.tsv` for each), leaves the ticket unchanged and pending on any other answer (`n`), refuses a contract hash changed since the walkthrough, and preserves `--ruling`'s `--lesson`/`--ask` pairing rule. |  |  |  |
| f0465:AC9: `z-nile/engine/sendback.luau` exists, `z-nile/engine/rework.luau` stays f0453's metric module unchanged, `.trackers/z-nile/issues/f0423/f0423.md` depends on `f0465`, hands Design section 6, AC10–AC12, AC16 and build steps 3–5 to `f0465` with no stale `rework.luau`/AC11 references, and rewrites its Non-goal for pre-code approval of `normal`/`risky` tickets, and `./zn` usage and skills (`z-ready`, `z-design`, `z-approve`, `zz-rules` including `<ID>/rework.md`) document pre-code approval and `./zn rework`. |  |  |  |
| f0465:AC10: none |  |  |  |
| f0465:AC11: OC1: In a real terminal outside any agent session, run `./zn approve --walk <ticket>` on a prepared `normal` ticket with one guess, rule `change --stage design`, exit the session, confirm `y` at `--apply`, and verify the `tracker: rework <id> design W1` commit, `<dir>/rework.md`, and `./zn work next <id>` quoting the owner's note. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/approveplace.luau |  |
| z-nile/engine/approverun.luau |  |
| z-nile/engine/approvewalk.luau |  |
| z-nile/engine/layergit.luau |  |
| z-nile/engine/lightready.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/publish.luau |  |
| z-nile/engine/readycheck.luau |  |
| z-nile/engine/readyfacts.luau |  |
| z-nile/engine/restackcmd.luau |  |
| z-nile/engine/sendback.luau |  |
| z-nile/engine/trace.luau |  |
| z-nile/engine/trail.luau |  |
| z-nile/engine/waiting.luau |  |
| z-nile/engine/work.luau |  |
| z-nile/engine/workread.luau |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/main_test.go |  |
| z-nile/tests/lib/scanners.luau |  |
| zn |  |
