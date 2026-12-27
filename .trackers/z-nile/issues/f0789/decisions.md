# decisions

## D1 | idea | 2026-12-26 | Classify the logo ticket as a feature
- Trigger: choice
- Choice: Capture it as a feature: adding the approved logo and using it where branding appears is a new developer-facing capability.
- Alternatives: Capture it as a chore, treating the work as documentation and asset upkeep with no new capability.
- Pros: The ticket asks for a new visible project mark, not only a wording fix.
- Cons: A chore would understate that branding surfaces gain a logo they do not have today.
- Ref: none

## D2 | idea | 2026-12-26 | Keep the approved JPEG beside the ticket
- Trigger: choice
- Choice: Save the exact approved JPEG as z-nile-logo-final.jpg in the ticket folder, with the SHA-256 named in the ticket.
- Alternatives: Describe the logo in words only, or store a PNG conversion instead of the original JPEG.
- Pros: The implementer has the exact approved asset and can check the hash.
- Cons: A words-only ticket would leave the artwork to be reconstructed, and a PNG would not be the original file.
- Ref: none

## D3 | idea | 2026-12-26 | Propose normal risk for the logo ticket
- Trigger: guess
- Choice: Set risk to normal: the change is easy to revert, but it spans branding surfaces, every README, other documentation, and possibly philip-bergen.com/z-nile.
- Alternatives: Mark it easy as a small asset-and-docs change, or risky because an external page may be involved.
- Pros: Normal matches a documentation sweep whose missed surface would leave stale branding.
- Cons: Easy would skip the Premise line and treat the work as a tiny local edit.
- Ref: none
