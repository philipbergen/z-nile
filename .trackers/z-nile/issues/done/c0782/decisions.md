# decisions

## D1 | design | 2026-12-26 | Match both bare and backticked Overrides path tokens
- Trigger: choice
- Choice: Add Overrides.Effective() and HasPathToken(target) matching bounded tokens in Value/SubLines only
- Alternatives: Require backticks only (breaks c0778 as written); scan whole Regression guard prose (would accept c0780's prose-only mention)
- Pros: Unblocks c0778 without editing its doc, preserves c0705 bullet format, and fails closed on prose-only mentions
- Cons: Accepts slightly looser Markdown formatting inside Overrides: than backtick-only Overrides.Paths
- Ref: none

## D2 | design | 2026-12-26 | Check tip masked SHA-256 against NewHex without pinning OldHex
- Trigger: assumption
- Choice: Require MaskedSHA256(tipBytes) == edit.NewHex and at least one hashed file changed in base..tip
- Alternatives: Also require MaskedSHA256(baseBytes) == edit.OldHex
- Pros: Works when a prior chore left a done check.sh digest stale (as c0746 did to f0630 G= on main) while still proving the new digest matches tip
- Cons: Does not detect a pre-existing stale digest on main
- Ref: none

## D3 | design | 2026-12-26 | Fail closed to known masked digest helpers and changed target sets
- Trigger: choice
- Choice: Parse only pinned (helper and inline), same, and gotest with standard masked SHA-256, requiring every changed hashed file in Overrides and at least one changed file per edited digest variable
- Alternatives: Allow any 64-hex assignment edit in done/<id>/check.sh without parsing helper call sites; execute check.sh to test digest
- Pros: Prevents tampering with unrelated digests or non-digest helpers and avoids executing untrusted branch shell code in CheckRaftAcceptance
- Cons: Adding a new check.sh helper pattern later requires updating ResolveDigestTargets
- Ref: none

## D4 | implementation | 2026-12-26 | Register new trackerfmt Go file in live-cli.watch.txt
- Trigger: choice
- Choice: Added done_check_digest.go and done_check_digest_test.go to z-nile/tests/tooling/live-cli.watch.txt
- Alternatives: Modify TestLiveSpecsWatchEveryGoSource to exempt trackerfmt (weakens guard); leave out (breaks modtest)
- Pros: Satisfies TestLiveSpecsWatchEveryGoSource without weakening guards
- Cons: Minor touch outside Touched modules list (watch file only)
- Ref: none
