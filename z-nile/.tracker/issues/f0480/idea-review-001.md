# Idea review 001

## Findings

- F1: The non-goal "does not change f0452 or f0427" is not a fence, because the Solution delivers what those tickets claim. f0452's whole Problem is "zn is not installed once … an old worktree's `./zn` runs an old engine", which bullets 2, 4 and 5 resolve. f0427 already claims "a person installs one program, `zn`, once", a per-user 0700 unpacked cache, `znlive` folded into `zn`, and release packaging. The fence must name which behaviour stays with each ticket, or say this idea replaces them.
- F2: The Problem's first clause is not true as written. `z-nile/lib/znbuild.sh` (f0427 step 1, on main) already builds one `zn` with Lune, the engine and `lib/` embedded. What is actually missing is narrower: the daemon inside it, an install place, and a refresh.
- F3: "A bare `zn` … runs the latest merged `zn`" cannot be found true or false. The installed copy changes only on `zn upgrade` (latest published release) and on this machine's `zn done`. A z-nile change merged by hand or on another machine and fetched by `sync` leaves it behind main, and `zn upgrade` can move it to a release older than main. The idea never says which of "published" and "merged" wins, or what "merged" means in a repository that is not z-nile's.
- F4: `zn upgrade` is not part of the smallest solution. No Problem sentence concerns a machine without the source, and no published release exists (no `zn` tags; `znbuild.sh` downloads nothing; f0427 keeps release packaging as its own step 12). The merge-time rebuild already keeps the installed copy current.
- F5: "Shared safely by all OS users" conflicts with the last Solution bullet. If any user's `zn done` may swap the shared executable, any user can replace the code every other user runs, which bullet 6 forbids for the unpacked copy. If only the installer may, the bullet is false for everyone else. The idea also does not say what `zn done` does when the shared place is unwritable, the case `zn install` itself falls back from.
- F6: "Does not change the engine's main module" is doubtful beside the `zn done` bullet. `done` is implemented in `z-nile/engine/main.luau`, and the `zn` wrapper has no `done` branch today. The idea should say the swap happens outside the engine, or drop the fence.

## Verdict

revise
