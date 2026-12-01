#!/usr/bin/env python3
"""c0488 mutation runner: applies one behavioral mutant at a time on a prototype clone and proves
that the targeted c0488 acceptance spec fails on every mutant."""
import os
import subprocess
import sys

PROTO = sys.argv[1]

MUTANTS = [
    (
        "M1_no_skip_next",
        "z-nile/engine/treehash.luau",
        '["z-nile/next"] = true,',
        '["z-nile/next"] = false,',
        "treehash",
    ),
    (
        "M2_skip_all_tracker",
        "z-nile/engine/treehash.luau",
        "if entry.kind == \"tree\" and TRACKER_SUBTREES[rel] then",
        "if true or (entry.kind == \"tree\" and TRACKER_SUBTREES[rel]) then",
        "treehash",
    ),
    (
        "M3_no_arcade_downstream",
        "z-nile/engine/treehash.luau",
        'if homes["arcade"] then',
        'if false and homes["arcade"] then',
        "treehash",
    ),
    (
        "M4_no_pickman_meta_pin",
        "z-nile/engine/treehash.luau",
        'if not homes["pickman"] and projects.named(reg, "pickman") ~= nil then',
        'if false and not homes["pickman"] and projects.named(reg, "pickman") ~= nil then',
        "treehash",
    ),
    (
        "M5_fail_open_empty",
        "z-nile/engine/treehash.luau",
        'if not ok or stdout == "" then\n\t\treturn nil\n\tend',
        'if not ok or stdout == "" then\n\t\treturn ""\n\tend',
        "treehash",
    ),
    (
        "M6_never_skip_gate",
        "z-nile/engine/main.luau",
        "local skipGate = testedSurface ~= nil and curSurface ~= nil and curSurface == testedSurface",
        "local skipGate = false",
        "done-cas-skip",
    ),
    (
        "M7_always_skip_gate",
        "z-nile/engine/main.luau",
        "local skipGate = testedSurface ~= nil and curSurface ~= nil and curSurface == testedSurface",
        "local skipGate = testedSurface ~= nil",
        "done-cas-skip",
    ),
    (
        "M8_omit_base_fork",
        "z-nile/engine/main.luau",
        "if stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then",
        "if false and stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then",
        "done-cas-skip",
    ),
    (
        "M9_no_pre_runcheck_conflict",
        "z-nile/engine/main.luau",
        'if preOntoPr == "main" then',
        'if false and preOntoPr == "main" then',
        "done-cas-skip",
    ),
    (
        "M10_no_workread_conflict",
        "z-nile/engine/workread.luau",
        "return (layergit.canMergeCleanly(mainSha, top.sha))",
        "return true",
        "done-cas-skip",
    ),
]

failed = []
for name, rel, old, new, spec in MUTANTS:
    path = os.path.join(PROTO, rel)
    orig = open(path).read()
    if orig.count(old) != 1:
        print(f"ERROR {name}: anchor count {orig.count(old)} in {rel}", file=sys.stderr)
        sys.exit(2)
    open(path, "w").write(orig.replace(old, new, 1))
    try:
        r = subprocess.run(
            ["lune", "run", "tests/run", "--", f".tracker/issues/c0488/acceptance/{spec}.spec.luau"],
            cwd=os.path.join(PROTO, "z-nile"),
            capture_output=True,
            text=True,
        )
        if r.returncode == 0:
            print(f"SURVIVED {name} ({spec})")
            failed.append(name)
        else:
            print(f"KILLED {name} ({spec})")
    finally:
        open(path, "w").write(orig)

if failed:
    print(f"SURVIVORS: {', '.join(failed)}", file=sys.stderr)
    sys.exit(1)
print(f"ALL {len(MUTANTS)} MUTANTS KILLED")
