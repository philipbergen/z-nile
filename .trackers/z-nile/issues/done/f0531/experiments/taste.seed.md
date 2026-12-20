# Taste
<!-- The owner's enduring rulings, at most 60 lines (the Go test TestRepositoryTasteWithinCap holds the cap). Only the owner edits
     this file, by hand; candidates wait in <main checkout>/.cache/taste-candidates.md (z-nile/README.md, Owner taste). -->

## Always
- Keep working through everything: never stop to wait for an approval; an unapproved guess holds only its own ticket (2026-11-20, f0417)
- Take the work that unblocks the most first: parallelism and progress (2026-11-20, f0420)
- Build z-nile's tooling in Go; Luau stays only for tests in Roblox games (2026-12-08, f0512)
- Use philip-bergen.com's colour scheme and fonts in every page and mockup a person sees (2026-11-21, f0425 colours)
- Show a change to what a person sees as a clickable HTML mockup before it is built (2026-11-21, f0423)
- Let the agent resolve what it can, a restack conflict included, and bring the person only what it cannot (2026-11-21, d0434)
- Keep everyday commands offline and fast; reach the network only when asked (2026-11-16, c0249)

## Never
- Never invent new product scope; close a ticket whose work already shipped (2026-12-13, c0449)
- Never count as a shipped defect what was simply not built yet (2026-11-24, d0415)
- Never split one picture into separate views: one god view, each pane real or mocked (2026-12-15, f0630)
- Never use purple in a page a person sees (2026-11-21, f0425 colours)

## Loved
- The gold-e SPA mockup with zero purple: it is the approved visual and interaction target (2026-11-29, f0482)
- Bright status colours on risky and normal: the state reads at a glance (2026-11-21, f0425 colours)
- A page that can be used while it is built: its mocks are replaced piece by piece (2026-12-15, f0630)

## Hated
- Eight separate views: the owner wants one god view (2026-12-15, f0630)
- Purple: the site's scheme replaced it with lime and cobalt (2026-11-21, f0425 colours)
- A list that asks the remote and takes 9.7 s: the offline list takes 0.45 s (2026-11-16, c0249)

## The bar
- Nothing unapproved lands: the owner approves every guess before its ticket merges.
- Work is done only when its check.sh passes and the gate is green.
- Any strong agent can deliver a design on the first attempt without asking a question.
