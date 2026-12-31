# decisions

## D1 | design | 2026-12-31 | Deduplicate guesses embedded in approval entries
- Trigger: choice
- Choice: Emit separate guess entries only for open issues with guesses that are not already waiting for approval; approval entries embed their guesses inline.
- Alternatives: Emit both an approval entry and a separate guess entry for the same issue; or drop guess-only entries for draft issues.
- Pros: Avoids showing the same ticket twice back-to-back in a single-item Inbox while still surfacing draft issues that have unapproved guesses.
- Cons: An approval entry carries slightly more inline detail when it also has guesses.
- Ref: none

## D2 | design | 2026-12-31 | Distinguish immediately-unblocked runnable items from partially-blocked dependents
- Trigger: choice
- Choice: Count a direct dependent v as immediately unblocked by u only when every other dependency of v is already done/resolved; partially-blocked dependents count in transitive_downstream only.
- Alternatives: Count every direct ReverseDeps neighbor as immediately unblocked regardless of other open blockers.
- Pros: Matches the owner's goal of prioritizing the one sign-off that actually makes downstream work runnable right now.
- Cons: Slightly more graph inspection per dependent (still O(V + E)).
- Ref: none

## D3 | design | 2026-12-31 | Render inline explainer directly in DOM instead of iframe
- Trigger: assumption
- Choice: Render structured sanitized explainer.View inline with sanitized explainer_html fallback and /explainer/<id> link rather than an iframe.
- Alternatives: Embed /explainer/<id> or srcdoc in an <iframe>.
- Pros: Respects znlive's strict default-src 'none' CSP without loosening frame-src, eliminates iframe height clipping, and reuses existing SVG sanitization.
- Cons: Raw custom CSS from standalone explainer.html files is normalized into Inbox card styles.
- Ref: none
