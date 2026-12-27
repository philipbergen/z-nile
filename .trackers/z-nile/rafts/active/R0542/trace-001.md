# Trace: R0542

Commit: cc81adeb90dbe2e8604288bd8941c9f205836974

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0161:P1: z-design: a defect the user closes because it does not reproduce (no code change) skips the design review and goes straight to a raft | .trackers/z-nile/issues/active/c0161/c0161.md:51 | .trackers/z-nile/issues/active/c0161/check.sh:39 | z-nile/go/internal/trackerfmt/designrecord.go:187 |
| c0161:AC1: `./zn design-record <issue-id>` prints a 12-hex record covering `<id>.md` (excluding `status:`, `raft:`, `design:`), `check.sh`, `acceptance/**`, and `experiments/**` from the work tree as git sees it, ignores reviews/refutes/`harvest.md`/`spend.md`/`guesses.md`/`approval.md`/`explainer.html`, refuses non-issue IDs, and refuses in the main checkout of a repo with an origin when no stage exists for `<id>`. | .trackers/z-nile/issues/active/c0161/c0161.md:56 | .trackers/z-nile/issues/active/c0161/check.sh:37 | z-nile/go/internal/cmd/designrecord/designrecord.go:18 |
| c0161:AC2: `./zn status <id> prepared` (and `stagegate` on `land --prep`) refuses a defect closure (`type: defect` with `No code change` in `## Design`, even when `risk: easy`) or a `risk: risky` issue with no approving hash-quoted `design-review-NNN.md`, allows non-closure `easy`/`normal` issues with no design review, and refuses any issue that has a design review whose newest round lacks `Verdict: approve` or a matching single `Design record: <12-hex>` line (naming the issue, file, and rule without writing or publishing). | .trackers/z-nile/issues/active/c0161/c0161.md:94 | .trackers/z-nile/issues/active/c0161/check.sh:39 | z-nile/go/internal/cmd/status/status.go:680 |
| c0161:AC3: A raft's carried move (`./zn status <R-id> prepared`) applies the same check to every `preparing` member it takes (never using the raft's folder as a stand-in) and skips already-`prepared` members and the raft's own folder. | .trackers/z-nile/issues/active/c0161/c0161.md:95 | .trackers/z-nile/issues/active/c0161/check.sh:41 | z-nile/go/internal/cmd/status/status.go:680 |
| c0161:AC4: On `origin/main`, `new raft`, `fold`, `recombine`, and `ready` refuse any prepared issue with a quoted `Design record:` whose newest round does not approve and match `origin/main`'s record, take matching ones (including after a newer approving round, and at `ready` even though `ready` rewrites `check.sh`), and exempt issues with no quoted record; `raft-plan` skips stale prepared raftless issues and plans matching/exempt ones when `origin/main` exists. | .trackers/z-nile/issues/active/c0161/c0161.md:100 | .trackers/z-nile/issues/active/c0161/check.sh:43 | z-nile/go/internal/cmd/stateutil/raftplan.go:43 |
| c0161:AC5: Mechanical ID rewrites (`renumber`, `compact`, `remap` via `idutil.KeepRecords`) re-record only `Design record:` lines that matched before the rewrite (including on dirty trees and non-renamed issues referencing renamed IDs) before re-recording `grouped:`. | .trackers/z-nile/issues/active/c0161/c0161.md:111 | .trackers/z-nile/issues/active/c0161/check.sh:45 | z-nile/go/internal/cmd/idutil/keeprecords.go:88 |
| c0161:AC6: `z-design/SKILL.md`, `z-design/checklists/defect.md`, `zz-review/SKILL.md`, `zz-rules/SKILL.md`, `z-raft/SKILL.md`, and `z-ready/SKILL.md` document `./zn design-record`, the defect-closure and `risk: risky` requirement alongside `c0435`/`c0458`/`c0666` zero-round defaults, the reviewer-only `Design record:` quote rule, the main-checkout refusal/stage behavior, and the check-at-next-read two-landing rafted-member recovery. | .trackers/z-nile/issues/active/c0161/c0161.md:117 | .trackers/z-nile/issues/active/c0161/check.sh:47 | z-nile/go/cmd/zn/main.go:192 |
| c0161:AC7: None. | .trackers/z-nile/issues/active/c0161/c0161.md:231 | .trackers/z-nile/issues/active/c0161/check.sh:37 | z-nile/go/internal/trackerfmt/designrecord.go:1 |
| c0161:AC8: None. | .trackers/z-nile/issues/active/c0161/c0161.md:234 | .trackers/z-nile/issues/active/c0161/check.sh:37 | z-nile/go/internal/trackerfmt/designrecord.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | c0161:AC1 |
| z-nile/go/cmd/zn/commands_test.go | c0161:AC1 |
| z-nile/go/cmd/zn/main.go | c0161:AC1, c0161:AC6 |
| z-nile/go/cmd/zn/wave_a3.go | c0161:AC1 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0161:AC4 |
| z-nile/go/internal/cmd/designrecord/designrecord.go | c0161:AC1 |
| z-nile/go/internal/cmd/designrecord/designrecord_test.go | c0161:AC1 |
| z-nile/go/internal/cmd/fold/fold.go | c0161:AC4 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0161:AC1 |
| z-nile/go/internal/cmd/idutil/keeprecords.go | c0161:AC5 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | c0161:AC4 |
| z-nile/go/internal/cmd/query/raftplan.go | c0161:AC4 |
| z-nile/go/internal/cmd/ready/ready.go | c0161:AC4 |
| z-nile/go/internal/cmd/recombine/recombine.go | c0161:AC4 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | c0161:AC2 |
| z-nile/go/internal/cmd/stateutil/raftplan.go | c0161:AC1, c0161:AC2, c0161:AC3, c0161:AC4, c0161:AC5 |
| z-nile/go/internal/cmd/status/status.go | c0161:P1, c0161:AC2, c0161:AC3 |
| z-nile/go/internal/cmd/work/workread.go | c0161:AC4 |
| z-nile/go/internal/trackerfmt/designrecord.go | c0161:P1, c0161:AC1, c0161:AC2, c0161:AC3, c0161:AC4, c0161:AC5, c0161:AC7, c0161:AC8 |
| z-nile/go/internal/trackerfmt/designrecord_test.go | c0161:P1, c0161:AC1, c0161:AC2, c0161:AC3, c0161:AC4, c0161:AC5 |
| z-nile/tests/acceptance/c0314/openlist_test.go | c0161:AC2 |
