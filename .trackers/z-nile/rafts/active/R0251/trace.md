# Trace: R0251

Commit: 7fd56513d7e0396958fda08d3d741bfa59fced49

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0283:P1: Scope decision (user, 2026-11-08): "Split it and prototype first, like c0265" (c0263 Ticket provenance was split into c0263 (the record: provenance.md, ./zn record, the append-only publish rule, the union of two writers) and this issue and its siblings; one raft, delivered a layer at a time in depends_on order; this issue depends on c0263, which its prep writes into depends_on). Carried from c0263's capture (User, 2026-11-07): "then who approved the design": Design approval is an explicit human step before prepared (design is a human stage: README, Intent, c0264). ./zn approve <id> records the human, the design hash and the user's words in c0263's record. Decided with the user (2026-11-08), Q2: "Prepared is refused without it": ./zn status <id> prepared refuses until a human has run ./zn approve <id>; a redesign after a stop needs a fresh approval; the human is the git author of the approve commit; under the dispatcher the prep gate stops and waits for the user, not auto-merge. Decided with the user (2026-11-08): "Refuse in any agent session": ./zn approve is refused in any agent session; a human ran it must be true, not just reported. Decided with the user (2026-11-08): "Grandfather those prepared now": a frozen list of the issue ids prepared when this lands passes without an approved row; any other prepared issue without an approval is refused as an error (fold, new raft, ready, raft-plan, audit). |  |  |  |
| c0283:AC1: `./zn approve <id>` on a prep branch commits `approval.md` and `provenance.md` together as `tracker: approve <id>` by the git identity with `/ <UTC YYYY-MM-DD HH:MM> / approved / human:<who> / design=<first 12 hex> /` (carrying `(walkthrough <run>)` when `ZN_APPROVE_RUN` is set), appends a second row on redesign, and refuses uncommitted, staged, or unparseable `provenance.md` before writing `approval.md`. |  |  |  |
| c0283:AC2: `./zn approve <id>` for a design on `origin/main` publishes `approval.md` and the matching `approved` row (built from `origin/main`'s live `provenance.md`) in one `tracker: approve <id>` commit (including when replacing an unreadable `approval.md`), a second `--publish` says already approved, `./zn who <id>` and `./zn board -O` show the `approved` entry, and `./zn provenance record <id> approved` stays refused. |  |  |  |
| c0283:AC3: Approving an `active/` issue on its raft's finished top layer (after `finish` and `trace.md`) commits `approval.md` and `provenance.md` together, keeps the layer `finished` in `./zn stack`, and keeps `./zn trace <R> --check` passing. |  |  |  |
| c0283:AC4: The publish validator (`publish.commit` + `provenance.approvedPublishProblem`) accepts exactly one appended `approved` row for a non-active, non-done issue only beside the matching appended `approval.md` row (or a 1-row replacement of an unreadable `approval.md`), refuses lone/mismatched/agent/wrong-length/duplicate/rewritten/other-issue/active/done cases, keeps `provenance.PUBLISHED` unwidened, and still accepts `approval.md` alone. |  |  |  |
| c0283:AC5: The two narrowed `c0369` promoted specs match their whole-file `@tests/lib/pin` digests (killing comment-joined and deleted-assertion edits), and `z-nile/skills/zz-rules/SKILL.md` and `z-nile/README.md` restate the `approved` row and matching-pair publish rule and flip `c0283` to `exists`. |  |  |  |
| c0283:AC6: `./zn audit`, `./zn lessons --check`, pure unit spec `tests/tooling/provenance-approved.spec.luau`, and the approve, provenance, board, and who regression specs all pass. |  |  |  |
| c0283:AC7: None. |  |  |  |
| c0283:AC8: OC1: In a plain human terminal outside any agent session, run `./zn approve <id>` on a prepared ticket and verify `./zn who <id>` shows the `approved` entry with your git name and 12-hex design hash prefix. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/layergit.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/provenance.luau |  |
| z-nile/engine/publish.luau |  |
| z-nile/engine/trace.luau |  |
