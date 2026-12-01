#!/usr/bin/env python3
"""c0488 mutation runner: applies one behavioral mutant at a time on a prototype clone and proves
that the targeted c0488 spec fails on every mutant."""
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
        "tests/tooling/treehash.spec.luau",
    ),
    (
        "M2_skip_all_tracker",
        "z-nile/engine/treehash.luau",
        'if entry.kind == "tree" and TRACKER_SUBTREES[rel] then',
        'if true or (entry.kind == "tree" and TRACKER_SUBTREES[rel]) then',
        "tests/tooling/treehash.spec.luau",
    ),
    (
        "M3_parseTree_accepts_malformed",
        "z-nile/engine/treehash.luau",
        "if not (mode and kind and sha and name) then\n\t\t\treturn nil\n\t\tend",
        "if not (mode and kind and sha and name) then\n\t\t\tcontinue\n\t\tend",
        "tests/tooling/treehash.spec.luau",
    ),
    (
        "M4_no_touches_unowned",
        "z-nile/engine/treehash.luau",
        "if not owned then\n\t\t\treturn true\n\t\tend",
        "if false and not owned then\n\t\t\treturn true\n\t\tend",
        ".tracker/issues/c0488/acceptance/treehash.spec.luau",
    ),
    (
        "M5_no_arcade_downstream",
        "z-nile/engine/treehash.luau",
        'if homes["arcade"] then',
        'if false and homes["arcade"] then',
        "tests/tooling/treehash.spec.luau",
    ),
    (
        "M6_no_pickman_meta_pin",
        "z-nile/engine/treehash.luau",
        'if not homes["pickman"] and projects.named(reg, "pickman") ~= nil then',
        'if false and not homes["pickman"] and projects.named(reg, "pickman") ~= nil then',
        ".tracker/issues/c0488/acceptance/treehash.spec.luau",
    ),
    (
        "M7_fail_open_empty",
        "z-nile/engine/treehash.luau",
        'if not ok or stdout == "" then\n\t\treturn nil\n\tend',
        'if not ok or stdout == "" then\n\t\treturn ""\n\tend',
        "tests/tooling/treehash.spec.luau",
    ),
    (
        "M8_stale_reg_not_projects_at",
        "z-nile/engine/main.luau",
        "local revReg = projects.at(rev)",
        "local revReg = projects.load()",
        ".tracker/issues/c0488/acceptance/treehash.spec.luau",
    ),
    (
        "M9_never_skip_gate",
        "z-nile/engine/main.luau",
        "local skipGate = testedSurface ~= nil and curSurface ~= nil and curSurface == testedSurface",
        "local skipGate = false",
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
    ),
    (
        "M10_always_skip_gate",
        "z-nile/engine/main.luau",
        "local skipGate = testedSurface ~= nil and curSurface ~= nil and curSurface == testedSurface",
        "local skipGate = testedSurface ~= nil",
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
    ),
    (
        "M11_omit_base_fork",
        "z-nile/engine/main.luau",
        "if stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then",
        "if false and stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then",
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
    ),
    (
        "M12_doneNeedsBase_nil_surfaces",
        "z-nile/engine/main.luau",
        "if stack.doneNeedsBase(forkBase, mergedOnto, forkSurface, curSurface) then",
        "if stack.doneNeedsBase(forkBase, mergedOnto, nil, nil) then",
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
    ),
    (
        "M13_no_pre_runcheck_conflict",
        "z-nile/engine/main.luau",
        'if preOntoPr == "main" then',
        'if false and preOntoPr == "main" then',
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
    ),
    (
        "M14_pre_conflict_ignores_on",
        "z-nile/engine/main.luau",
        'if preOntoPr == "main" then\n\t\tlocal clean, conflictDetail = layergit.canMergeCleanly(preOnto, land)',
        'if true then\n\t\tlocal clean, conflictDetail = layergit.canMergeCleanly(layergit.mainTip(), land)',
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
    ),
    (
        "M15_no_workread_conflict",
        "z-nile/engine/workread.luau",
        "return (layergit.canMergeCleanly(mainSha, top.sha))",
        "return true",
        ".tracker/issues/c0488/acceptance/done-cas-skip.spec.luau",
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
            ["lune", "run", "tests/run", "--", spec],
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
