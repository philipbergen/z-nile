# decisions

## D1 | design | 2026-12-29 | Restrict options by subsection when an alternatives/options heading exists
- Trigger: choice
- Choice: Scope option extraction to alternatives/options headings when present, while keeping headingless root options working for legacy docs
- Alternatives: Always require ### Alternatives heading; hardcode ### Observed evidence exclusion list
- Pros: Fixes R0319 evidence-bullet bleed and handles all real ### headings without breaking legacy headingless docs or TestParseFailClosedAndSections
- Cons: Slightly more state than always-require-heading (one hasOptSection pre-scan plus subMode)
- Ref: none

## D2 | design | 2026-12-29 | Add optional description and details JSON fields on SectionOption
- Trigger: choice
- Choice: Keep Key, Label, and Cost backwards compatible and add omitempty Description and Details fields
- Alternatives: Concatenate description and trade-offs into Label; replace SectionOption with map.go Option
- Pros: Zero changes required in approvalfacts.go, webviews.go, owner.go, f0482, or f0580 while giving live.js structured description and trade-off copy
- Cons: Two optional fields added to the existing wire struct
- Ref: none

## D3 | design | 2026-12-29 | Reuse mdMake(esc) with no link index inside renderOwnerQuestionForm
- Trigger: choice
- Choice: Instantiate qMd = mdMake(esc) in install(g), use block markdown for prompt/raw, and unwrap single-paragraph output for inline markdown inside button.option-card
- Alternatives: Add a new lightweight markdown helper; pass full link index opt.known into qMd.safe
- Pros: Reuses the single existing safe markdown renderer with zero new dependencies, XSS escaping, and zero nested <a> tags inside option buttons
- Cons: No clickable ticket ID links inside question option cards
- Ref: none
