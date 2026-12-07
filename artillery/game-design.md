# Game design: Artillery

Approved by the owner in plan mode on 2026-12-07 (c0548). It becomes `artillery/game-design.md`.

**The owner's decisions**
- First-person 3D tank duel. Lob different exploding munitions; blow away the ground holding up the other tank or shielding it.
- Simultaneous turns: each player secretly picks **move or shoot**, then both resolve together.
- Fog of war. The missile-cam shows what the shell sees in flight.
- What it saw stays on your map but goes stale; the enemy tank is a ghost at its last seen spot.
- Each shot is recorded; scrub it back and forth in slow motion while planning.
- First playable: a bot and live 1v1.
- The winner gets a cool new weapon to keep for later, with a dopamine hit.
- Arsenal in the spirit of the original: regular, long range, penetrating, big-crater, MIRV and nuke.

**Arsenal (numbers to be tuned in play)**
| Round | What it does | Supply |
|---|---|---|
| Regular | Plain lob, small blast | Unlimited |
| Long range | Flies much farther, smaller blast | Common drop |
| Penetrator | Drills deep through blocks, then explodes | Common drop |
| Cratering | Wide, deep crater; undermines a tank | Common drop |
| MIRV | Splits at the top into several warheads | Rare drop |
| Parachute | You trigger it in flight; it stops and sinks straight down | Rare drop |
| Heat seeker | Steers toward a hot tank near the end of its flight | Rare drop |
| Nuke | Enormous blast that can catch you too | Legendary drop |

More round types can be added later; each is just data plus its flight and blast behaviour.

**Counterplay rule (the owner's): moving always helps, at least somewhat, against every round**
You only get it by giving up your shot that turn. How each round is dodged (proposed):
| Round | How moving helps |
|---|---|
| Regular, long range, penetrator, cratering | The shot was aimed at where you were |
| MIRV | You get clear of part of the spread |
| Parachute | It sinks slowly enough to drive out from under, and drifts with the wind |
| Heat seeker | It turns only so fast; a ridge between you breaks the lock |
| Nuke | You can't outrun it all, but distance or cover cuts the damage |

**Reward loop (proposed)**
- Winning opens a supply crate: it drops in, you shoot it open, and the rarity colour flashes before the weapon is revealed.
- A kept weapon is ammo: it sits in your armoury until you fire it, so using a nuke is a real decision.
- You pick a small loadout from the armoury before each match.
- The loser still gets a common round now and then, so winners don't run away with it.
- A win streak raises the odds of a rare crate; the odds are shown on screen.
- Bot wins give common drops only, so rare ones can't be farmed.
- Crates are earned, never sold for Robux.

**Proposed starting points (the owner may change any)**
- Terrain is a deterministic grid of ground columns in pure Logic, so craters, falling tanks and replays are exact. Roblox parts only draw it. No caves or overhangs at first.
- Aim by heading, elevation and power; wind is shown and changes per round.
- A tank takes damage from blasts and falls. Last tank standing wins; if both die in one round, it's a draw.
- Tanks drive while shells are in the air. The mover picks the route while planning; the shooter's only in-flight control is a trigger such as the parachute.
- A planning timer; doing nothing means holding position.
- A recording stores only what your shell saw, so a replay never leaks more fog. The server never sends hidden state to a client.
- Every action has a keyboard, gamepad and touch control.
