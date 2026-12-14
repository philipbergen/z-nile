# Idea review 001

## Findings

- F1: "Opened from file://, every surface is shown as mock" cannot hold together with "The mock blocks of the surfaces that are live today ... are deleted" and "A check fails when a live surface still has a mock block". Over file:// no renderer makes a surface live, and Themes, Setup and the other deleted surfaces have no mock block left to show.
- F2: The claim that replacing the app-copy spec frees the index page to change is false. The promoted spec `z-nile/tests/acceptance/f0483/setup-ui.spec.luau` also requires `z-nile/app/index.html` to be identical to the f0425 mockup apart from the title and the `live.js` script line. The Solution neither replaces nor overrides it, so it would fail as soon as the registry or any mock deletion lands.

## Verdict

revise
