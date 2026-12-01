# Idea review 001

## Findings

- F1: The non-goal "will not change f0437 or the work it covers" is not a fence, because the Solution does f0437's work. f0437 claims "Every view updates by itself … without a reload", its step 5 is "Live refresh for those views from the same `/api/events` stream", and its settings view is still unbuilt (step 4). Bullets 1 to 4 change f0437's built views in `z-nile/app/live.js`, whose themes view tells the owner to run `./zn approve --queue` "again to refresh them". Bullet 5 needs the settings f0437 owns. The fence must name what stays with f0437, or say this idea depends on it or takes that part over.
- F2: The Problem is false as written for the theme list and the blocking question. Per f0437's design, every board refresh (`./zn sync`, every `land`, `./zn board`) rewrites `themes.json` through `engine/themewrite.luau`, counts a unit with `questions.md` as waiting on the owner without the queue command, and pokes the daemon. The page already refetches `/api/themes` and `/api/approvals` on every stream message (`live.js:1404`). What is actually missing is narrower: only `./zn approve --queue` makes `approvals.json`, and nothing reaches an owner who is not looking at the page.
- F3: Bullet 1 cannot be true as written, because the rebuild triggers itself. The lists are made by the engine, and each write pokes the daemon (`approvewalk.luau:684` "approvals", `themewrite.luau:66` "themes", `unitswrite.luau:210` "units"). "Whenever a tracker poke … reaches the live daemon, it rebuilds" therefore starts the next rebuild from its own pokes. The sentence must say which pokes and which lifecycle events do not rebuild.
- F4: The solution is not the smallest. `raft.landed` answers no Problem sentence: nothing waits for the owner at a landing, and the last bullet rules such events out of every notification. Three card formats are offered where one solves the problem, and no rule says how the format is chosen from the URL, so "posts one card … in Slack Block Kit, Discord or ntfy.sh format" cannot be checked.
- F5: Two sentences cannot be found true or false. "While … waits, the web app shows a desktop notification banner" does not say whether the banner shows once per item or on every rebuild (bullet 6's dedupe covers only the webhook), or what happens when the browser refuses notification permission. "Never posts the same item twice" does not say whether the memory survives a daemon restart; if it does not, a restart re-posts every waiting item and "never" is false.

## Verdict

revise
