# Idea review 001

## Findings

- F1: The coverage sentence in Problem and the Solution disagree on scope. The owner asked to "fill out the entire mock for everything", but nothing says the listed views (Ideas, Flow, Designs, Rafts, item reader) are all that is missing once f0578 and f0580 are counted, and no non-goal fences off the remaining surfaces. A reader cannot tell whether a still-missing view is a defect in this idea or someone else's.
- F2: Problem sentence 3, "no Rafts list as f0565 describes them", and the absence claims generally can be checked, but "so the owner cannot react to them" and "so the owner judges it apart from the rail" are consequences. Sentence 4's "a placeholder page would not do" is a justification of the solution, not a problem statement that can be found true or false.
- F3: The solution is not the smallest that meets "react before it is built". The stats lens with time, cost and rework footers, river-card rollups, unfold and unbundle, both drag and shift-click bundling, and the same-project, tributary and type bundling constraint go beyond the interactions the Problem names (filtering, dragging a ticket onto a raft, selecting a ticket to see blockers). The idea should either tie them to the Problem, for example as parity with watershed.html, or drop them.
- F4: The item reader is specified only for "a mock ticket", while the Rafts list also "open[s] the item reader" and the reader's behaviour for a raft is unstated. The sentence "list the mock tickets and rafts" also does not say which of Designs and Rafts lists which.
- F5: "Render in light and dark theme with no console error", the contrast sentence and the no-purple sentence are testable. "Feature, chore and defect have distinct colours and glyphs" is testable too, but the contrast sentence covers only "text and background pairs". The type colours used as non-text marks (bars, dependency lines, highlight and dim states) have no stated legibility check, so the time bar's three segments could be indistinguishable and still pass.
- F6: The non-goals are thin fences. "No real data and no real action" and "no Go change" do not exclude the likely creep: replacing or editing existing views, persisting mock state (such as bundles) across reload, or changing or deleting f0565/mockup/watershed.html once it is ported.

## Verdict

revise
