# Setting up a host

Everything here is automated by `z-nile/setup.sh`, which is idempotent. This file explains what the script does and how to fix it when it fails.

```bash
git clone git@github.com:philipbergen/z-nile.git && cd z-nile
z-nile/setup.sh
```

## Prerequisites (manual, one time)
| need | macOS | Linux |
|---|---|---|
| git + a C toolchain | `xcode-select --install`, then **`sudo xcodebuild -license accept`** (without this, git and cargo fail with "You have not agreed to the Xcode license") | distro packages |
| GitHub CLI | `brew install gh` | see cli.github.com |
| GitHub auth | `gh auth login` (the tracker opens draft PRs with `gh`) | same |
| curl, unzip | preinstalled | distro packages |
| Go 1.24 or newer (`go`) | `brew install go` | distro packages, or go.dev/dl. Required: `./zn` is a short shell script that builds the `zn` program from `z-nile/go/` into `.cache/bin/zn` on first use and again whenever its Go sources change, then runs it. Go also builds and tests the live layer (`./zn live build`). Without Go and without a built `.cache/bin/zn`, `./zn` cannot run and the gate fails with one line naming this file |
| Node.js (`node`) | `brew install node` | distro packages; preinstalled on GitHub runners. z-nile's gate needs it: whenever the gate picks z-nile its `app page (node)` stage runs the app page's checks in node (f0578), and the raft board's page script is tested under node (`z-nile/tests/acceptance/c0042/smoke.spec.luau`) |

Git must be 2.38 or newer (f0618). The tracker-only transitions (capture, prep, raft, approve, rework and close) run from the main checkout without a `.worktree/` checkout: they stage an item under `.cache/plumbing/<id>/` and land it on `origin/main` with `git merge-tree --write-tree --merge-base`, which older Git lacks. `./zn doctor` names an older Git. Apple's command-line tools and current distro packages are newer; on an older Linux distribution, install Git from its backports or git-scm.com.

## What `z-nile/setup.sh` does
1. **Rokit** (the toolchain manager, v1.2.0): downloads the prebuilt release asset with `gh release download -R rojo-rbx/rokit`, then runs `rokit self-install`.
   - This installs to `~/.rokit/bin` and adds `. "$HOME/.rokit/env"` to your shell profile.
   - Compiling it with `cargo install rokit` fails at the moment because of a yanked dependency, so the script uses the prebuilt binary.
2. **Pinned tools**: `rokit install` installs what's listed in `rokit.toml`: rojo, selene, stylua, luau-lsp and lune.
   - Lune runs the spec runner and its test harness (`lune run tests/run` in each home). `zn` is Go and carries no Lune of its own.
   - To upgrade a tool: `rokit add --force <owner/tool>`, then commit `rokit.toml` as a chore issue.
3. **Lune type definitions**: `lune setup` writes them to `~/.lune/.typedefs/<version>/`.
   - `.luaurc` refers to them through the `lune` alias (`~/.lune/.typedefs/<version>/`). The version in that alias must match `rokit.toml`.
4. **Install `zn` on `PATH`**: runs `./zn install` to build `origin/main`'s `zn` and install it to `~/.local/bin/zn` (or `/usr/local/bin/zn` as root). Add `~/.local/bin` before `/usr/local/bin` on `PATH` (for example `export PATH="$HOME/.local/bin:$PATH"` in your shell profile).
5. **Diagnostics**: runs `./zn doctor` (fast, read-only, offline check of `git`, `gh`, `zn`, Rokit tools, optional `go`, `.claude/`/`.agents/` parity, and `.models.toml` CLI coverage). Run `z-nile/setup.sh --doctor`, `zn doctor`, or `./zn doctor` anytime to verify a host without installing tools or running the gate. Run `./zn doctor --models` to query installed CLIs' live model catalogs (`agy models`, `grok models`, `agent models`, `kimi provider list --json`) and verify every configured `.models.toml` model ID exists upstream.
6. **Repository hook**: runs `./zn hooks`, which installs `origin/main`'s `z-nile/lib/repo-hooks/reference-transaction` in the git directory every worktree shares (it refuses a commit under the spec fixtures' identity, `@example.invalid`). The gate checks it (`./zn hooks --check`); a missing one is fixed by running `./zn hooks` again.
7. **Gate**: runs `z-nile/check.sh --full`.
   - The first run downloads the Roblox type definitions for luau-lsp to `.cache/globalTypes.d.luau`. This is gitignored and fetched again if missing.

## Optional: Roblox Studio (needed for Observed criteria and playtesting)
1. Install Roblox Studio.
2. Install the Rojo plugin with `rojo plugin install`, or from the Studio plugin marketplace.
3. In `pickman/` (the game's home: its Rojo projects are there), `rojo serve`, then Connect in Studio. You should see `ReplicatedStorage.Shared`, `ServerScriptService.Server` and `StarterPlayer.StarterPlayerScripts.Client`. Play prints `[pickman] server started` and `[pickman] client started`.
4. The lobby place: in `pickman/`, `rojo serve lobby.project.json`, then Connect and Play: a black screen titled HISCORES with an UNAVAILABLE button, and `[pickman] lobby server started` and `[pickman] lobby client started`. To turn the button on, set the attribute `GamePlaceId` on `ServerScriptService` to the id of the game place (Studio refuses the teleport itself; it works in a published session).

## Antigravity (`agy`) window title and status line (optional)
A running `z-` skill shows its item, step counts and next step in the terminal's window title and in `agy`'s status line. After `./zn live build`, add to `~/.gemini/antigravity-cli/settings.json` (use this checkout's absolute path):

```json
{
  "title": { "type": "command", "command": "/path/to/repo/z-nile/scripts/agy-status.sh title" },
  "statusLine": { "type": "command", "command": "/path/to/repo/z-nile/scripts/agy-status.sh statusline" }
}
```

The progress comes from the `update_steps` hook in `.agents/hooks.json` (`scripts/hooks/post-steps.sh`). Without the live layer's binary, or outside a repository, the command prints the folder and the agent's state. `ZN_LIVE=off` turns the progress off.

## Agents on this host
- **Claude Code**: `CLAUDE.md` imports `AGENTS.md`. The hooks in `.claude/settings.json` format and lint each `.luau` edit, guard Bash/Monitor calls, and reap on SessionEnd; `.claude/skills/*` links are managed by `./zn skills`.
- **Antigravity (`agy`)**: `.agents/skills.json` (managed by `./zn skills`), `.agents/hooks.json` (the same `scripts/hooks/` guards, `PreInvocation` lint injection, and conversation-scoped `Stop` reaping), and `.agents/agents/verifier.md` (read-only sandboxed verification subagent). Verify parity with `./zn doctor --parity` or `./zn doctor`.
- **Other agents** (Grok, Codex, …): read `AGENTS.md`. For execution, give them the prompt of a readied raft, `./zn prompt <R-id>` (`/z-ready` writes it), which is self-contained.
- **Worktrees**: every change is made in a worktree under `.worktree/` (gitignored), never in the main checkout, which stays on `main`. Start Claude in the main checkout and run `/z-code R0010`, which enters the raft's worktree; every job starts in a worktree directory inside the repo, never outside it. The one exception is Merging's final check and `lune run scripts/cicd` in that clone, a clone under the checkout's `.cache/.tmp/` that is not a worktree. After a PR merges, the agent removes its worktree; `./zn worktree-prune`, run from the main checkout, removes the worktrees of rafts that are done on `main`.

## CI
Verification is local. A game pull request's merge runs `z-nile/check.sh --full` in a clean clone; a tooling pull request's merge runs `z-nile/check.sh --affected` on the branch; `./zn done` runs the affected gate; `./zn land` runs `--static`. GitHub Actions does not run it, and a merge does not wait for an Actions result. Specs run from a project's home (`cd pickman && lune run tests/run`, `cd z-nile && lune run tests/run`), never from the root.

## Troubleshooting
| symptom | fix |
|---|---|
| `lune: command not found` | open a new shell, or `export PATH="$HOME/.rokit/bin:$PATH"` |
| luau-lsp can't resolve `@lune/...` | run `lune setup`, and check that the `lune` alias version in `.luaurc` matches `rokit.toml` |
| `sourcemap parsing failed` | a Rojo `$path` directory has no `.luau` files. Every root needs at least one |
| `./zn start` fails on `gh pr create` | `gh auth status`. A non-GitHub `origin` skips the draft PR, and with no `origin` the push is skipped too |
| the gate fails at `hooks (./zn hooks --check)` | the repository hook is missing or older than `origin/main`'s: run `./zn hooks` (in any worktree of this repository: they share one git directory). A message about a hook it does not recognise, a link or a git setting that moves the hooks folder names the file to move or the setting to remove |
| lifecycle specs fail with "No such file or directory", or git reports missing objects | the checkout is in a cloud-synced folder (iCloud Drive, Dropbox, OneDrive): move it to a plain directory such as ~/code/pickman |

## Beta publishing (Pickman Beta)
`.github/workflows/deploy.yml` is the only workflow. It publishes a pull request that is ready for review from this repo to the private **Pickman (Beta)** experience by running `lune run scripts/deploy-beta` from `portal/`. A push to `main` and a manual dispatch start the workflow and skip the job. It does not run the gate or the runtime tests. A pull-request comment names the published version and commit.
- **Repo secret** `ROBLOX_API_KEY`: an Open Cloud key scoped to that experience, with `universe-places` write and, for the runtime tests, `luau-execution-sessions` read and write, plus `datastore.control:create` and data-store entry read, create, update and delete for the reservation. The live publish's copy is a GitHub Actions secret. The merging machine keeps its own in `~/.config/pickman/cicd.toml`, mode `600`, outside the repo.
- **Repo variables** `ROBLOX_BETA_UNIVERSE_ID` and `ROBLOX_BETA_PLACE_ID`: plain digits. `ROBLOX_BETA_PLACE_ID` is the experience's start place.
- **Two places** (c0210, f0550): `portal/experience.json` lists the experience's two places, each with the repo variables that hold its Beta place id and the build it publishes: `ROBLOX_BETA_PLACE_ID` the start place (the portal, `portal/default.project.json`, since f0209; before it pickman's lobby, `pickman/lobby.project.json`), and `ROBLOX_BETA_GAME_PLACE_ID` the shared game place, where every game is played (`portal/games.project.json`; the variable keeps its name, and `ROBLOX_BETA_GAMES_PLACE_ID` is read too: the two may not name different ids). A place whose variable is unset or empty is not published, and the deploy says so; it is published from the moment its variable is set. Every place it publishes is told on `ServerScriptService` both places' ids (`PortalPlaceId`, `GamesPlaceId`; 0 for a place not published), the games the shared place hosts (`GamesHosted`: each game of arcade's game table whose two entries `portal/games.project.json` mounts, empty while the game place is not published), paid play's test mode (`PaidPlay` = `test`, each product id 0), and the ids pickman's two places read until the portal replaces them (`LobbyPlaceId` on the game place, the start place's id; `GamePlaceId` on the lobby, the game place's id), in a copy of each project built outside the checkout (the checked-in values stay 0). A variable that is not a place id, the two places with one id, or the game place's two variables with different ids stop the deploy before anything is built. Both places are built before either is published; the game place is published first, then the start place.
- **The start place is the portal** (f0209): `ROBLOX_BETA_PLACE_ID` (read by the shared game place as `LobbyPlaceId` until `f0187`) publishes the portal (`portal/default.project.json`), so every game's game over returns to the portal, and pickman's lobby is no longer published. Because `.github/workflows/deploy.yml` publishes a pull request's merge with `main` as `main` stood at that pull request's event (one at a time under `beta-deploy`, `cancel-in-progress: false`, 20-minute timeout), every deploy whose event comes after the merge publishes the portal; a run queued or still running at the merge publishes its older merge, and the next deploy corrects it. Check which build went out with `git show <m>:portal/experience.json` using the checkout step's merge commit `<m>`. Existing lobby servers keep working until they empty; use Creator Dashboard's **Restart servers for outdated versions** to move players immediately.
- **Rolling the start place back** (until c0188 deletes the lobby): flip `"build": "portal"` back to `"build": "lobby"` on the `Portal` place entry in `portal/experience.json` through a tracked fix PR. The fix's chore narrows or removes f0209's promoted specs (`portal/tests/acceptance/f0209/`: `start`, `deploy`, `runtime`, `rollback` and `docs`).
- **Setting up the game place** (once, by the owner of the experience; nothing in the repo can do it, and Beta already has it: it is the place `ROBLOX_BETA_GAME_PLACE_ID` names):
  1. Creator Dashboard, Pickman (Beta), Places: create a new place (for example "Games") and copy its place id (the digits in its URL). Leave the existing place as the start place.
  2. GitHub, Settings, Secrets and variables, Actions, Variables: add the repository variable `ROBLOX_BETA_GAME_PLACE_ID` with that id (`ROBLOX_BETA_GAMES_PLACE_ID` is read too; both may stay, with the same id).
  3. Check the key: `ROBLOX_API_KEY` must cover the new place too (`universe-places` write and `luau-execution-sessions` read and write for the experience, not for one place). A key limited to the old place fails the game place's publish with HTTP 403.
  4. A pull request that is ready for review publishes both places. The job does not run the runtime suites. Its log names both versions.
- A new game needs no new place: it is mounted in `portal/games.project.json` and is hosted from the next publish.
- If any of the three is missing the job skips with a warning instead of failing. Forks never get the secret, and the secret is only in the environment of the steps that need it.
- Publishes happen one at a time (`beta-deploy`, and a running publish is not cancelled). The comment names the pull request's commit.
- The job has a 20-minute timeout, because it holds the shared `beta-deploy` lock.
- The job installs only the tools (`z-nile/setup.sh --tools`).
- By hand: export the three settings (and the game place's variable) and run `lune run scripts/deploy-beta` in `portal/` (the job runs its steps there too). That publishes to Beta.
- A merge of a pull request that changes a game runs `lune run scripts/cicd` from `portal/`. A tooling pull request does not. It reads `~/.config/pickman/cicd.toml`, reserves the CICD places, publishes them (the shared game place and the start place), and runs both runtime suites. A missing file or a failed suite stops the merge. The command is not part of the gate. By hand, after a version exists: `lune run scripts/runtime-test -- --place Games <version>` for the shared game place (`portal/tests/runtime/games/`), and `lune run scripts/runtime-test -- --place Portal <lobby version>` for the start place (the portal's `portal/tests/runtime/portal/` since f0209, pickman's lobby's `pickman/tests/runtime/lobby` before it and after a rollback), from `portal/`. They skip with a warning when the settings are missing or the place is not published. The comment's version is the game place's.

## Adding z-nile to another repository
For zero-copy CLI onboarding in an existing repository, build and install `zn` once from a `z-nile` checkout (`./zn install`) and run `zn init` in the target repo. To vendor `z-nile/` directly in-repo with its own projects and git history:
1. **Prerequisites**: install `git`, `gh` (`gh auth login`), `curl`, `unzip`, `go` 1.24+ (it builds `zn` and `znlive`), and optionally `node` (for board tests).
2. **Copy the tooling**: add `z-nile/` (keeping only the shared test harness under `z-nile/tests/`—`z-nile/tests/run.luau` and `z-nile/tests/lib/`—omitting `z-nile`'s own `z-nile/tests/{acceptance,tooling,meta}/` and `z-nile/tests/slow.tsv`, and clearing this repo's lesson history—`z-nile/skills/*/lessons/*.md`, `z-nile/skills/legacy-lessons.txt`, and `z-nile/skills/graduated.tsv`), `zn`, `scripts/hooks/`, `rokit.toml`, `stylua.toml`, `selene.toml`, `.luaurc`, and `.gitignore` entries (`.cache/`, `.worktree/`, `/.trackers/*/rafts/active/*/prompt.md`).
3. **Register projects in `z-nile/projects.toml`**: include `z-nile` (`root = ".trackers/z-nile"`) plus either named project homes (`[[project]]` with `name = "<app>"` and `root = ".trackers/<app>"`) or one optional root catch-all project (`root = ".trackers/__root__"`, derived `home = "."`, `f0490`).
4. **Initialize tracker state and model config**: create `.trackers/next` (`issue 1 seed` and `raft 1 seed`), `<root>/tributaries.toml` for each registered project, and `.models.toml` at the repository root configuring your installed CLIs (`claude`, `agy`, `grok`, `agent`, `kimi`).
5. **Bootstrap tools, then link skills and hooks**: run `z-nile/setup.sh --tools` first so Rokit and `lune` are on `PATH` before running `./zn skills` (writes `.claude/skills/*` links and `.agents/skills.json`), add `.claude/settings.json`, `.agents/hooks.json`, and `.agents/agents/verifier.md`, and create a root `AGENTS.md` (with `CLAUDE.md` containing `@AGENTS.md`).
6. **Bootstrap and verify**: once parity files and the repo's suites are in place, run `z-nile/setup.sh` (or verify directly with `./zn doctor`, `./zn doctor --models`, `./zn audit`, and `z-nile/check.sh --affected`).

## Per-project 3D model override (`<game>/.models.toml`)
`.models.toml` files stack like `.gitignore` (`z-nile/go/internal/cmd/guardutil/models.go`): a closer file overrides only the keys it sets while inheriting all other aliases, review tables, and activity budgets from the root `.models.toml`. For a 3D game project whose spatial geometry, camera, or rendering tasks need Claude Opus on `agy`:

```toml
# <game>/.models.toml (and .trackers/<game>/.models.toml in unified-tracker repos)
[clis.agy]
heavy = { model = "claude-opus-5-5-high" }
ultra = { model = "claude-opus-5-5-high" }
```

- **Where the walk reads**: `WalkAt` (in `models.go`) walks folder ancestors of the target directory on `origin/main`. `<game>/.models.toml` applies to home-scoped steps (`z-idea` in `<game>/`, or repositories whose tracker lives under `<game>/`). In a unified-tracker layout (`.trackers/<game>/`, `c0489`), place the same override in `.trackers/<game>/.models.toml` so item and raft steps (`z-design`, `z-raft`, `z-code`, `zz-review`, `./zn model --for <id>`) inherit it as well.
- **Governance and verification**: `.models.toml` is read from `origin/main` (land changes through a reviewed PR; never edited by automated steps). Use `./zn doctor --models` to check root `.models.toml` CLI catalog availability (and `agy models` for `claude-opus-5-5-high`), and once the override lands on `origin/main`, verify per-project resolution from any terminal with `./zn dispatch z-design <id> --cli agy --dry-run` (or inside an `agy` session with `./zn model design --for <id>` and `./zn model final-review --for <R-id>`).
