# Trace: R0510

Commit: ea6bebce953099bb877f08939bc2ca73b0794b0d

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0787:P1: Upgrade z-nile/templates/explainer.html to the redesigned gold-e layout with dark mode, side-by-side Before/After, choices grid, and grouped changes |  |  |  |
| c0787:AC1: Template defines gold-e light/dark tokens, philip-bergen.com fonts, zero purple hues, and zero external URLs or scripts |  |  |  |
| c0787:AC2: Template provides hero header, `#idea` callout cards, responsive `#choices` grid with `+/−` markers, and grouped `#changes` cards |  |  |  |
| c0787:AC3: Template keeps canonical section DOM order while using CSS Grid for side-by-side/`.compare.stacked` diagrams and `overflow-x: auto` SVG wrappers |  |  |  |
| c0787:AC4: Promoted `f0339` template validation and watch-coverage regression test passes unchanged |  |  |  |
| c0787:AC5: Filling the template's contract hash, `zn-fill` markers, and touched path placeholder passes `./zn explain` with exit 0 |  |  |  |
| c0787:AC6: JC1: Open `z-nile/templates/explainer.html` in light mode, dark mode, narrow viewport (~500px), and with `class="compare stacked"` added; pass if typography, contrast, side-by-side (~490px each) and stacked (~1030px) diagrams, choice cards, and grouped change cards match `.cache/f0704-explainer-preview.html` cleanly with zero clipping or purple hues. |  |  |  |
| c0787:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/templates/explainer.html |  |
