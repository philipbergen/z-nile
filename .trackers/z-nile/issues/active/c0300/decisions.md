# decisions

## D1 | design | 2026-12-25 | Redesign c0300 on the Go restack package instead of retired Luau engine
- Trigger: choice
- Choice: Keep all four captured Solution outcomes and redesign only the remaining Go gaps in z-nile/go/internal/cmd/restack/ (detached-HEAD rebase with --reapply-cherry-picks --empty=keep plus pure ChangeKey/KeepsCommits verification), leaving already-shipped d0487/d0759 RebaseUpstream and c0248 derived-spend handling untouched.
- Alternatives: Close c0300 as superseded (drops the detached-HEAD and subject/change/order guarantees); or port the entire old Luau design including pickTip and abort-on-conflict (duplicates d0487/d0759 and breaks d0434).
- Pros: Zero scope cut, zero Luau engine references (passes reach-check and f0512), preserves d0434 in-progress conflict settling and existing Go restack tests.
- Cons: Changes c0300's design while R0093 still lists an older grouped: hash, so z-raft must re-group R0093 before ./zn ready R0093.
- Ref: none

## D2 | design | 2026-12-25 | Preserve Go RedMessage and d0434 conflict contracts
- Trigger: assumption
- Choice: Run clean rebases on detached HEAD so refs/heads/<layer> only moves after KeepsCommits passes; on a content conflict leave the rebase in progress (exit 3) with refs/heads/<layer> unchanged at before for --continue/--abort; on a red check keep the full rebuilt tip locally with origin untouched (existing RedMessage contract).
- Alternatives: Reset local branch back to before on a red check or run rebase --abort on content conflict (breaks d0434 and existing restack_test.go pins).
- Pros: Neither local nor remote ever points at a commit set missing a commit, while keeping existing Go restack UX and tests intact.
- Cons: differs from the superseded 2026-11-12 Luau prep's abort-on-conflict/reset-on-red assertions.
- Ref: none

## D3 | design | 2026-12-25 | Track settledConflict so d0434 provenance merges are not falsely rejected
- Trigger: choice
- Choice: When settleRebase auto-settles a provenance.md or spend.md conflict during rebase, verify commit count, subjects, and order (KeepsSubjects) instead of raw ChangeKey equality, because provenance settling prepends origin/main's rows.
- Alternatives: Always enforce raw ChangeKey equality (would falsely reject clean auto-settled provenance rebases); or skip all checks when settleRebase runs (would miss dropped commits).
- Pros: Preserves d0434 automatic provenance settling while still catching dropped or reordered commits.
- Cons: One boolean return added to settleRebase.
- Ref: none

## D4 | design | 2026-12-25 | Replace Luau acceptance specs with stdlib Go acceptance tests
- Trigger: choice
- Choice: Replace acceptance/layercommits.spec.luau and acceptance/restack-keeps.spec.luau with one stdlib Go file acceptance/restack_test.go (one TestACn_* per Checked AC, run via pickman_signal_jail -- go test in check.sh).
- Alternatives: Keep Luau specs requiring deleted @znile/engine/layercommits (fails promote-check and luau_specs is suspended).
- Pros: Matches z-design step 4, c0665, d0487, and d0759; runs deterministically today.
- Cons: Requires gofmt and Go test build during check.sh.
- Ref: none

## D5 | design | 2026-12-25 | Supersede D3 with skipProvenance so KeepsCommits always runs
- Trigger: choice
- Choice: Remove KeepsSubjects and replace settledAny with settledProvenance (true only when SettleRebaseStop ran). Add skipProvenance to ChangeKey/commitsOf (skipping stateutil.IsRecordPath) and still run full KeepsCommits.
- Alternatives: Keep KeepsSubjects (disables ChangeKey across the entire layer whenever spend.md or provenance.md settles, missing emptied code commits).
- Pros: Catches emptied and partially emptied code commits even on rebases with auto-settled spend.md or provenance.md conflicts; spend.md needs no relaxation because Rule R2 already excludes it.
- Cons: Imports stateutil.IsRecordPath into layercommits.go.
- Ref: none

## D6 | implementation | 2026-12-25 | Adapt AC4 refusal string for c0734
- Trigger: guess
- Choice: Update acceptance/restack_test.go line 728-729 to match 'zn restack R0010' instead of './zn restack R0010'
- Alternatives: Revert c0734 in finish.go; leave AC4 failing and escalate
- Pros: Minimal 1-line fixture adaptation to landed commit 53bbc03a6d without changing the AC4 invariant or finish.go
- Cons: Modifies an existing regular file under acceptance/, which the final reviewer must audit with an Acceptance audit line
- Ref: G1
