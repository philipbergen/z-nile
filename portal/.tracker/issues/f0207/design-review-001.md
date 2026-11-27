# Design Review 001 — f0207

Verdict: changes

## Findings

### F1 [high] — No prototype or mutation check was run during prep, leaving all 16 `Rules and mutants` rows `reasoned` and `promote-check` untried against `f0207`'s new `Card` types

`f0207.md:183` states: `"Mutation check: No prototype was built during prep, so all rows in Rules and mutants are reasoned; the adversarial design reviewer judges each row by reading the acceptance specs."`

Every module `f0207` touches (`portal/src/shared/Logic/Card/init.luau`, `portal/src/server/Cards.luau`, `portal/src/client/CarouselView.luau`) and both of its dependencies (`f0201`, `f0205`) already exist on `main`. Per `z-design` step 4 and lesson `z-design/prove-specs-pass-on-a-prototype`:
1. Every sequestered spec whose target modules already exist must be run and proven green against a prototype (`experiments/prototype.patch` committed in the issue folder), alongside the project's affected promoted specs (`portal/tests/acceptance/f0205/*.spec.luau` and `portal/tests/acceptance/f0208/*.spec.luau`) to prove `Overrides: none`.
2. `./zn promote-check f0207` must run with the prototype's updated `Card` types in place so strict type-checking verifies `acceptance/{timer,server,client}.spec.luau` and the existing `f0205`/`f0208` specs against the real exported types (`Card.State`, `Card.Badge`, `Card.Words`, `Card.Read`).
3. Each mutant in `### Rules and mutants` (`f0207.md:204-222`) must be executed against the prototype and killed on an assertion (`checked: run`).

Erred: z-design
Upstream: none

### F2 [medium] — `Client adapter flow` does not specify how `draw(gui)` renders badges on carousel scroll or resize while a countdown is ticking or after local expiry

In `portal/src/client/CarouselView.luau:144-161`, `draw(gui)` redraws every card's badge not only when `remote.OnClientEvent` fires (`line 242`), but also on every carousel scroll (`act(gui, "prev")` / `act(gui, "next")` at `lines 166-170`) and every viewport resize (`gui:GetPropertyChangedSignal("AbsoluteSize")` at `lines 197-199`).

`f0207.md:113-118` specifies `drawBadge(name, now)` and says `remote.OnClientEvent` calls `draw(gui)` while `RenderStepped` calls `drawBadge(entry.name, now)`, without stating that `draw(gui)` itself delegates badge rendering to `drawBadge(entry.name, os.clock())`. Nor does `portal/.tracker/issues/f0207/acceptance/client.spec.luau` test scrolling or resizing after a countdown has ticked or flipped locally to `"FREE GAME READY"` at `t = 53`. If `draw(gui)` evaluates `Card.badge(states[entry.name], ...)` directly (or at `receivedAt`), scrolling the carousel or resizing the screen after a countdown ticks down or reaches `0` (before the server's re-ask answer arrives) will revert the badge back to the initial `states[entry.name].wait` sale timer.

Specify in `### Client adapter flow` (`f0207.md:113-118`) that `draw(gui)` calls `drawBadge(entry.name, os.clock())` for each card, and add an assertion in `acceptance/client.spec.luau` that scrolling or resizing mid-countdown and at local expiry preserves the current countdown / `"FREE GAME READY"` badge.

Erred: z-design
Upstream: none

### F3 [low] — `portal/.tracker/architecture.md` is listed in `Touched modules` (`f0207.md:159`) and modified in the prep worktree, while `Implementation steps` omits confirming it

`### Touched modules` (`f0207.md:159`) lists `portal/.tracker/architecture.md` (which is updated in the prep worktree per `z-design` step 2 & step 6), whereas `## Implementation steps` (`f0207.md:237-243`) does not mention confirming `portal/.tracker/architecture.md` (unlike `f0396.md:230`). Note in `## Implementation steps` that `portal/.tracker/architecture.md` is updated in prep and confirmed at execution.

Erred: z-design
Upstream: none
