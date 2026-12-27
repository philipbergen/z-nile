# decisions

## D1 | design | 2026-12-27 | Keep ResolveRole.AuthorModel as full SpecID; normalize at comparison sites
- Trigger: choice
- Choice: Keep ResolveRole line 1808 returning AuthorModel = SpecID(ar.Specs[ar.Order[0]]), and compare via SameModel(sp.Model, r.AuthorModel) at line 1839 and SameModel(spec.Model, author) at line 1954.
- Alternatives: Assign IdentityOf(SpecID(...)).Family to AuthorModel at line 1808, or keep exact SpecID equality in legacySpec and resolveAt.
- Pros: Preserves the full author spend-row ID in Spec.Writer (matching resolveAt line 1961 and pickreviewer_test.go) while comparing model family without effort or one trailing bracket marker.
- Cons: If a legacy role ever combined a -fast model name with a separate effort field, SpecID would put -fast before -effort; that combination is unused and rejected by non-agent parseEntry.
- Ref: none

## D2 | design | 2026-12-27 | Delegate deliveryutil.IsModelID to guardutil.IsModelID
- Trigger: choice
- Choice: Replace deliveryutil.ledgerModelIDRe with a direct call to guardutil.IsModelID(s) and keep spendutil.IsModel and setup/models.go unchanged.
- Alternatives: Duplicate the updated bracket regex in deliveryutil/recording.go, or also broaden spendutil.IsModel and setup/models.go.
- Pros: Eliminates duplicate regex drift between guardutil and deliveryutil (zz-arch single source of truth) and keeps edits strictly within c0800's captured scope.
- Cons: Callers of spendutil.IsModel and setup/models.go keep the pre-existing unbracketed regex until a separate ticket requests changing them.
- Ref: none

## D3 | design | 2026-12-27 | Single trailing bracket marker grammar
- Trigger: choice
- Choice: Match trailing bracket context markers with \[[A-Za-z0-9._-]+\]$ (at least 1 safe token char, stripped strictly once in IdentityOf before -fast and effort, and allowed at most once in IsModelID).
- Alternatives: Strip any trailing [...] greedily in a loop, or allow arbitrary characters inside [...].
- Pros: Matches [1m], [200k], [1.5m], [ctx_1m] case-insensitively while rejecting empty [], nested [[1m]], whitespace, slashes, and stacked [1m][2m] (retaining [1m] in IdentityOf).
- Cons: Hypothetical context markers containing punctuation outside [A-Za-z0-9._-] are rejected.
- Ref: none
