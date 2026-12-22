#!/usr/bin/env python3
# c0210 prep's mutation check (two places, f0550). Run from the prototype's checkout top (a scratch worktree with
# experiments/prototype.patch applied, this issue's acceptance folder in .trackers/portal/issues/c0210/acceptance/, and
# for O1-O4 a base commit whose promoted f0169 and c0194 specs stand in for those items being done):
#   ./zn run --time 3000 -- python3 -u <this file> [M1 P2 ...]   (no names: every mutant)
# Each mutant replaces one text in one file (or, for a "new file" mutant, writes one), runs the named spec file from its
# home (or overrides.sh), and passes ("killed") only when the run reports a failed case whose message is an assertion
# ("expected ... got") or a refusal the code under test raised itself ("beta: ...", "experience.json: ...", "AC12: ..."),
# never a load, syntax or require error. Every file is restored after its run.
import os, re, subprocess, sys

A = "../.trackers/portal/issues/c0210/acceptance/"  # relative to portal/, where these specs run
EXP = "portal/scripts/lib/experience.luau"
BETA = "portal/scripts/lib/beta.luau"
DEPLOY = "portal/scripts/deploy-beta.luau"
RT = "portal/scripts/runtime-test.luau"
MAN = "portal/experience.json"
WF = ".github/workflows/deploy.yml"
SIMBASE = os.environ.get("C0210_SIMBASE", "")  # the base commit AC12's mutants judge against
AC12 = "AC12"

MUTANTS = [
    ("M1", EXP, "return fail(`place {name} is missing: every place of Places.NAMES is listed`)", "continue", "portal", A + "manifest.spec.luau"),
    ("M2", EXP, '"^ROBLOX_BETA_[A-Z0-9_]*PLACE_ID$"', '"^[A-Za-z_]+$"', "portal", A + "manifest.spec.luau"),
    ("M3", EXP, "if vars[var] then", "if false then", "portal", A + "manifest.spec.luau"),
    ("M4", EXP, "if #env ~= 1 then", "if false then", "portal", A + "manifest.spec.luau"),
    ("M5", EXP, "if used[build] then", "if false then", "portal", A + "manifest.spec.luau"),
    ("M6", EXP, "if table.find(reserved, attribute) then", "if false then", "portal", A + "manifest.spec.luau"),
    ("M7", EXP, "if occurrences(text, key) ~= counted[key] then", "if false then", "portal", A + "manifest.spec.luau"),
    ("M8", MAN, '"env": ["ROBLOX_BETA_GAME_PLACE_ID", "ROBLOX_BETA_GAMES_PLACE_ID"]', '"env": ["ROBLOX_BETA_GAMES_PLACE_ID", "ROBLOX_BETA_GAME_PLACE_ID"]', "portal", A + "manifest.spec.luau"),
    ("M9", MAN, '"output": "lobby_version"', '"output": "start_version"', "portal", A + "lobby-start.spec.luau"),
    ("M10", EXP, 'if string.find(text, "\\\\", 1, true) then', "if false then", "portal", A + "manifest.spec.luau"),
    ("M11", EXP, "\t\tinto[k] = (into[k] or 0) + 1\n", "\t\tif table.find(FIELDS, k) then\n\t\t\tinto[k] = (into[k] or 0) + 1\n\t\tend\n", "portal", A + "manifest.spec.luau"),
    ("M12", EXP, "\t\tif same then\n", "\t\tif false and same then\n", "portal", A + "manifest.spec.luau"),
    ("M13", MAN, '"project": "games.project.json"', '"project": "../pickman/default.project.json"', "portal", A + "manifest.spec.luau"),
    ("P1", BETA, 'if value ~= nil and value ~= "" then', "if value ~= nil then", "portal", A + "plan.spec.luau"),
    ("P2", BETA, "\ttable.insert(targets, start)\n", "\ttable.insert(targets, 1, start)\n", "portal", A + "plan.spec.luau"),
    ("P3", BETA, "out[Places.attribute(name :: Places.Name)] = ids[name] or 0", "out[Places.attribute(name :: Places.Name)] = ids[name]", "portal", A + "plan.spec.luau"),
    ("P4", BETA, "for _, var in place.env do", "for _, var in { place.env[1] } do", "portal", A + "plan.spec.luau"),
    ("P5", BETA, "elseif found ~= value then", "elseif false then", "portal", A + "plan.spec.luau"),
    ("P6", BETA, 'if not string.match(value, "^[1-9]%d*$") or n == nil or n > Beta.MAX_PLACE_ID then', 'if not string.match(value, "^%d+$") then', "portal", A + "plan.spec.luau"),
    ("P7", BETA, "if owner[id] then", "if false then", "portal", A + "plan.spec.luau"),
    ("P8", BETA, "\tout[Experience.PAID_PLAY] = Beta.PAID_PLAY_MODE\n", "", "portal", A + "plan.spec.luau"),
    ("P9", BETA, "attributes[attribute] = ids[name] or 0", "", "portal", A + "way-back.spec.luau"),
    ("P10", BETA, "\t\tout[entry.revive] = 0\n", "", "portal", A + "plan.spec.luau"),
    # GamesHosted (f0550): the game table, what the place's project mounts, published places only, the table's order
    ("H1", BETA, "if ids[entry.place] ~= nil and mounted ~= nil and table.find(mounted, entry.name) then", "if ids[entry.place] ~= nil then", "portal", A + "plan.spec.luau"),
    ("H2", BETA, "if ids[entry.place] ~= nil and mounted ~= nil and table.find(mounted, entry.name) then", "if mounted ~= nil and table.find(mounted, entry.name) then", "portal", A + "plan.spec.luau"),
    ("H3", BETA, "\t\t\ttable.insert(out, entry.name)\n", "\t\t\ttable.insert(out, 1, entry.name)\n", "portal", A + "plan.spec.luau"),
    ("H4", BETA, "\tout[Hosted.ATTRIBUTE] = Hosted.encode(hosted)\n", "", "portal", A + "deploy.spec.luau"),
    ("H5", BETA, "\t\tlocal mounted = mounts[entry.place]\n", "\t\tlocal mounted = mounts.Games\n", "portal", A + "plan.spec.luau"),
    ("D1", DEPLOY, "\ttable.insert(files, out)\nend\n", "\ttable.insert(files, out)\n\tlocal pc = table.clone(cfg)\n\tpc.placeId = target.placeId\n\tpcall(OpenCloud.publish, pc, fs.readFile(out))\nend\n", "portal", A + "deploy.spec.luau"),
    ("D2", BETA, "\t\tif id then\n\t\t\tlocal build", "\t\tif true then\n\t\t\tid = id or \"999\"\n\t\t\tlocal build", "portal", A + "deploy.spec.luau"),
    ("D4", DEPLOY, "local manifestPath = `{root}/{Experience.FILE}`", "local manifestPath = `{(string.match(debug.info(1, \"s\"), \"^(.*)/scripts/\") or root)}/{Experience.FILE}`", "portal", A + "deploy.spec.luau"),
    ("D5", DEPLOY, "local mounts = Beta.mounts(manifest :: Experience.Manifest, readProject)", "local mounts = {}", "portal", A + "deploy.spec.luau"),
    ("R1", RT, 'local place = "Games"', 'local place = "Portal"', "portal", A + "runtime.spec.luau"),
    ("R2", RT, "if target == nil then\n", "if false then\n", "portal", A + "runtime.spec.luau"),
    ("R3", RT, "if not known then", "if false then", "portal", A + "runtime.spec.luau"),
    ("R4", RT, "\ttable.sort(files)\n", "\ttable.sort(files, function(a, b) return a > b end)\n", "portal", A + "runtime.spec.luau"),
    ("W1", WF, "          ROBLOX_BETA_GAMES_PLACE_ID: ${{ vars.ROBLOX_BETA_GAMES_PLACE_ID }}\n", "", "portal", A + "workflow.spec.luau"),
    ("W2", WF, "        working-directory: portal\n", "        working-directory: pickman\n", "portal", A + "workflow.spec.luau"),
    ("B1", BETA, "\tout[Experience.PAID_PLAY] = Beta.PAID_PLAY_MODE\n", "\tout[Experience.PAID_PLAY] = 0 :: any\n", "portal", A + "build.spec.luau"),
    ("L1", MAN, '"build": "lobby"', '"build": "portal"', "portal", A + "lobby-start.spec.luau"),
    ("G1", "portal/tests/runtime/games/structure.luau", "", "", "portal", A + "games.spec.luau"),  # file removed
    ("X1", "SETUP.md", "`lune run scripts/runtime-test -- --place Portal <lobby version>`", "`lune run scripts/runtime-test -- --lobby <lobby version>`", "portal", A + "layout.spec.luau"),
    ("X2", "pickman/.luaurc", '"pickman_scripts": "../portal/scripts"', '"pickman_scripts": "./scripts"', "portal", A + "layout.spec.luau"),
    ("X3", "pickman/scripts/live.luau", None, "--!strict\nreturn {}\n", "portal", A + "layout.spec.luau"),  # new file
    ("X4", "portal/scripts/runtime-test.luau", 'require("@portal_scripts/lib/opencloud")', 'require("@portal_scripts/lib/opencloudx")', "portal", A + "layout.spec.luau"),
    ("C1", "portal/scripts/cicd.luau", '{ "--place", "Portal", lobbyVersion :: string }', '{ "--lobby", lobbyVersion :: string }', "z-nile", "tests/acceptance/c0172/cicd.spec.luau"),
    # AC12: overrides.sh judges every overridden file against the merge base plus the reviewed hunks
    ("O1", "pickman/tests/acceptance/c0064/plan.spec.luau", "--!strict\n", "--!strict\n-- an edit\n", "bash", AC12),
    ("O2", "pickman/tests/acceptance/f0169/live.spec.luau", '.toBe("test")', ".toBe(nil)", "bash", AC12),
    ("O3", "z-nile/tests/acceptance/c0194/callers.spec.luau", ', "portal/scripts" }', " }", "bash", AC12),
    ("O4", "pickman/tests/acceptance/c0051/retry.spec.luau", "--!strict\n", "--!strict\n-- an edit\n", "bash", AC12),
    ("O5", "pickman/tests/unit/stray.spec.luau", None, "--!strict\nreturn nil\n", "bash", AC12),  # new file
    ("E1", "portal/" + A + "deploy.spec.luau", '\t\t\tout[var] = ""\n', "", "portal", A + "deploy.spec.luau"),
    ("E2", "portal/" + A + "runtime.spec.luau", '\t\t\tout[var] = ""\n', "", "portal", A + "runtime.spec.luau"),
]


def run(home, spec):
    if home == "bash":
        r = subprocess.run(["bash", ".trackers/portal/issues/c0210/acceptance/overrides.sh", SIMBASE], capture_output=True, text=True, timeout=300)
        out = r.stdout + r.stderr
        return out + ("\n0 passed, 1 failed, 1 spec files\nexpected 0 got 1\n" if r.returncode != 0 else "\n1 passed, 0 failed, 1 spec files\n")
    r = subprocess.run(["lune", "run", "tests/run", "--", spec], cwd=home, capture_output=True, text=True, timeout=900)
    return r.stdout + r.stderr


only = set(sys.argv[1:])
for name, path, old, new, home, spec in MUTANTS:
    if only and name not in only:
        continue
    path = os.path.normpath(path)
    existed = os.path.exists(path)
    text = open(path).read() if existed else None
    if old is None:
        if existed:
            print(f"{name}: NOT APPLIED ({path} exists)")
            continue
        open(path, "w").write(new)
    elif old == "" and new == "":
        os.remove(path)
    else:
        if text is None or text.count(old) != 1:
            print(f"{name}: NOT APPLIED ({0 if text is None else text.count(old)} matches in {path})")
            continue
        open(path, "w").write(text.replace(old, new))
    try:
        out = run(home, spec)
    finally:
        if existed:
            open(path, "w").write(text)
        else:
            os.remove(path)
    m = re.search(r"(\d+) passed, (\d+) failed, \d+ spec files", out)
    failed = int(m.group(2)) if m else -1
    assertion = re.search(r"expected .*?got|beta: |experience\.json: |AC12: ", out, re.S) is not None
    broken = re.search(r"could not load spec|attempt to |Unable to require|Syntax|syntax error", out) is not None
    verdict = "killed" if failed > 0 and assertion and not broken else ("SURVIVED" if failed == 0 else "ERROR (not an assertion)")
    cases = [l.split(" :: ", 1)[1] for l in out.splitlines() if l.startswith("FAIL ") and " :: " in l]
    print(f"{name}: {verdict} ({m.group(0) if m else 'no result line'}) {path} -> {spec}")
    for c in cases[:3]:
        print(f"    FAIL {c}")
    detail = [l.strip() for l in out.splitlines() if l.startswith("     ") or l.startswith("AC12:")]
    for d in detail[:1]:
        print(f"      {d[:200]}")
