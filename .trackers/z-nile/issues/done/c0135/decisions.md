# decisions

## D1 | design | 2026-12-27 | Shared pure slug helpers live in internal/trackerfmt/slugs.go
- Trigger: choice
- Choice: Add Slugged, SlugClash, SlugOwner, SlugClashes, FreeSlug, and MatchesSuffixedSlug in z-nile/go/internal/trackerfmt/slugs.go (stdlib only, no internal/cmd imports).
- Alternatives: Put helpers in internal/cmd/audit or duplicate free-slug/suffix logic in watchcmd, query, ready, and trackerstate.
- Pros: Zero import cycles across trackerstate, audit, newcmd, ready, query, work, and watchcmd; single source of truth for both deduplication and vetting.
- Cons: Adds one small file to internal/trackerfmt (which already holds pure tracker format rules).
- Ref: G8

## D2 | design | 2026-12-27 | Origin slug lookup uses one git grep on snap.Base
- Trigger: choice
- Choice: Run one git grep -l -E '^slug:[[:space:]]*<slug>[[:space:]]*$' on snap.Base and read only hits via snap.Read, failing closed on git grep exit codes other than 0 or 1.
- Alternatives: Read every item document in snap.Paths on every new command, or change internal/publish to expose a batched scan.
- Pros: Stays fast as the tracker grows (0.07s vs 4.7s measured at 441 docs), covers all roots and retired/, and leaves internal/publish untouched.
- Cons: Adds one git grep call per publishing new issue/raft (and ready single-raft creation).
- Ref: G6

## D3 | design | 2026-12-27 | Every repeating automated writer uses FreeSlug and watchvet accepts n >= 2
- Trigger: choice
- Choice: Use trackerfmt.FreeSlug in raft-plan, workpick, zn ready single-raft creation, and all three watch-net slugs (slow-tier-red, suite-red, watch-map-miss); update watchvet.go to accept <base> or <base>-<n> (n >= 2) via MatchesSuffixedSlug.
- Alternatives: Only update slow-tier-red or allow duplicate slugs in audit via an allowlist.
- Pros: Eliminates every source of duplicate slugs with zero allowlist, honoring the 2026-12-26 owner ruling.
- Cons: Touches watchvet.go (risk: risky) and updates watchcmd_test.go and watchvet_test.go.
- Ref: G8

## D4 | design | 2026-12-27 | Scope AC7 real-tree audit check to slug-duplicate
- Trigger: choice
- Choice: Assert zn audit prints an audit: summary line and emits zero slug-duplicate errors, plus passes overridden c0082/cli.spec.luau.
- Alternatives: Assert bare exit 0 from zn audit (currently blocked by unrelated f0428 moved-guess blank line 13).
- Pros: Non-vacuous real-tree check scoped strictly to c0135's owned contract.
- Cons: Will not catch unrelated audit errors (which belong to the gate and f0428).
- Ref: G9

## D5 | implementation | 2026-12-27 | Minimal fixture adaptations in acceptance/slugs_cli_test.go
- Trigger: guess
- Choice: Added z-nile/templates/prompt.md stub in newFixture (G12) and moved git pull --rebase before editing tracked old.luau in TestC0135AC4 (G13).
- Alternatives: Change ready.go to ignore missing prompt.md, or remove failing checks.
- Pros: Keeps production error handling and all AC invariants intact.
- Cons: Touches an existing regular file under acceptance/; requires Acceptance audit in final review.
- Ref: G12

## D6 | implementation | 2026-12-27 | Use /bin/sh in TestWorkRunResolveSafeCLIPathChecksGuard
- Trigger: assumption
- Choice: Set outside := /bin/sh in z-nile/go/internal/cmd/work/f0420_test.go (Q2 Option 1).
- Alternatives: Edit c0135/check.sh to move TMPDIR outside .cache/.
- Pros: Leaves sequestered check.sh untouched and passes whether TMPDIR sits inside or outside .cache/.
- Cons: Depends on /bin/sh existing on the host.
- Ref: none

## D7 | implementation | 2026-12-27 | Pass global coupled-* raft slugs separately in work.Input (F1) and override d0694/watch-map-miss-dedupe.spec.luau (F2)
- Trigger: guess
- Choice: Added TakenRaftSlugs (filtered to coupled-*) on work.Input / trackerindex.WorkSummary / busindex.go and WorkRaftSummary.Slug; added d0694/watch-map-miss-dedupe.spec.luau to c0135.md Overrides: and updated watch-map.spec.luau for suite-red-2.
- Alternatives: Load all done/retired rafts into work.Input.Rafts, or leave suspended Luau specs failing post-landing.
- Pros: Keeps hot/cold work parity identical with zero bloat on work.Input.Rafts, and keeps post-landing ZN_LUAU_SPECS=run watch-net green.
- Cons: Extends c0135 contract hash requiring re-approval via zn approve c0135.
- Ref: G14
