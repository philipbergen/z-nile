# Idea review 003

## Findings

- F1: Problem bullet 3 gives `c0116/claims.spec.luau:640` as the rule (a) failure, but (a) already fails for every seeded ticket that three c0116 specs move to `prepared`. Their `check.sh` is `CHECK` with `check "AC1: ok" true` (`claims.spec.luau:14`, `compact-record.spec.luau:15`, `recombine.spec.luau:16`), and the documents `issue()` builds hold no AC at all. The Problem never states this, so Solution bullet 2 has no stated problem behind it, and a reader cannot tell that bullet 3 alone leaves `:647` refused.
- F2: The stand-in in Solution bullet 4 refuses only on (a) and (c), while f0461 runs all four checks on any ticket that is not easy with a short note (`f0461.md:53`). No sentence says the stamped fixture tickets hold no `## Test plan` entry and no `E<n>` entry, so "all nine pass there" does not show they pass (b) and (d). At `328eb27f7` none of the eight specs writes either section and the template's are comments only, but the idea does not say so.
- F3: The "so" in Problem bullet 2 does not follow for tickets made by `new issue` (`commands-claim.spec.luau:49`, `commands-prep.spec.luau:47`, `issue-design.spec.luau:56`). They come from `z-nile/templates/issue/doc.md`, which holds `## Regression guard` (`:45`) and an `Overrides:` line (`:47`), and that file is outside the search the sentence names. Those tickets fail (c) for the template text, not for a missing section. The difference matters because a second Regression guard section makes `guardLines` in `z-nile/engine/light.luau` return nil.

## Verdict

revise
