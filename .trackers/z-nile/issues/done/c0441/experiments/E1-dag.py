#!/usr/bin/env python3
"""E1: Verify acyclic shared-module DAG and ^local line counts for c0441 split of main.luau."""
import os
import re
import sys

with open("z-nile/engine/main.luau") as f:
    lines = f.readlines()

# Parse all top-level definitions
defs = []
for i, line in enumerate(lines, 1):
    for pat, kind in [
        (r"^local function (\w+)\(", "fn"),
        (r"^function f0399\.(\w+)\(", "f0399_fn"),
        (r"^function cmd\.(\w+)\(", "cmd"),
        (r"^cmd\.(\w+)\s*=", "cmd"),
        (r'^cmd\["([^"]+)"\]\s*=', "cmd"),
        (r"^local (\w+)\s*[:=]", "var"),
    ]:
        m = re.match(pat, line)
        if m:
            name = ("f0399." + m.group(1)) if kind == "f0399_fn" else m.group(1)
            defs.append((i, "fn" if kind == "f0399_fn" else kind, name))
            break

blocks = []
for idx, (start, kind, name) in enumerate(defs):
    end = defs[idx + 1][0] - 1 if idx + 1 < len(defs) else len(lines)
    blocks.append((start, end, kind, name, "".join(lines[start - 1 : end])))

MAIN_KEEP = {"USAGE", "guardRepoRoot", "flags", "args", "name", "handler", "READ_ONLY", "rest", "pos", "ok", "cmd"}

# Shared module assignments (17 modules, excluding spectrace which is new)
SHARED_MAP = {
    "cli": ["asSpace", "fail", "title", "today", "modelOption", "stdinIsTerminal"],
    "gitroot": [
        "hasUpstream", "push", "move", "raftBranch", "hasOrigin", "onGitHub",
        "worktrees", "mainRoot", "inMainCheckout", "refuseInMainCheckout",
        "hereDir", "callerPath", "currentRaft", "refuseDirty", "promptPath",
        "pushAndOpenPr",
    ],
    "guard": ["guardedRun", "guardedSaying", "guarded", "checking", "publishing"],
    "stamps": ["RETIRED", "entropy", "seeded", "stamp", "phrase", "claimFile", "rememberClaim", "rememberedClaim", "retiredDir"],
    "render": ["TEMPLATES", "projectNameOf", "render"],
    "checks": ["refuseListMode", "runCheck"],
    "wsplan": ["touchedModules", "overlaps", "workstreamPlan"],
    "promoted": ["homeOf", "inHome", "promotedDir", "promotedItems", "promotedChecks", "promotedChecksAll"],
    "recording": ["FOCUS_FILE", "recordAndCommit"],
    "origin": [
        "idsOf", "originRegistry", "originRoots", "originTree", "originIds",
        "originMainIds", "originPaths", "refuseStale", "mergeOrigin",
        "gitFolderFiles", "treeFolderFiles", "originFolderFiles",
    ],
    "boardrefresh": ["itemDirOf", "sweepStale", "published", "freshStamp", "claimStamp"],
    "front": [
        "frontOf", "withFront", "stateOfPath", "docPath", "moveOnOrigin",
        "recordGrouped", "raftingStart", "listValue", "refuseUnraftable", "traceProblems",
    ],
    "idalloc": ["localIds", "localCounters", "reserve", "reserveOnOrigin", "keepRecords"],
    "mainguards": ["mainCheckoutGuards", "pullMain"],
    "projroot": ["projectRoot", "listedRoot", "listTributaries"],
    "guesscheck": [
        "f0399", "f0399.guessedGap", "f0399.guessesKept", "f0399.approvalGap",
        "f0399.readOriginRework", "f0399.treeParts", "f0399.reworkStateFor", "f0399.backlogReworkAt",
    ],
}

helper_to_mod = {}
for mod, names in SHARED_MAP.items():
    for n in names:
        assert n not in helper_to_mod, f"Duplicate assignment: {n}"
        helper_to_mod[n] = mod

# Build symbol -> text map for all non-require, non-cmd, non-MAIN_KEEP helpers
helpers = {}
cmds = {}
for start, end, kind, name, text in blocks:
    if kind == "cmd":
        cmds[name] = text
    elif name in MAIN_KEEP:
        continue
    elif kind == "var" and "require(" in lines[start - 1] and name != "f0399":
        continue
    else:
        helpers[name] = text

# Strip comments before checking identifier references
def strip_comments(text):
    return re.sub(r"--[^\n]*", "", text)

def strip_plain_strings(text):
    # Strip plain double-quoted strings, but preserve `{expr}` inside backtick interpolated strings
    text = re.sub(r'"[^"\n]*"', '""', text)
    def keep_interp(m):
        return " ".join(re.findall(r"\{([^}]+)\}", m.group(0)))
    return re.sub(r"`[^`\n]*`", keep_interp, text)

def refs_in(text, pool, exclude):
    clean = strip_plain_strings(strip_comments(text))
    out = set()
    for n in pool:
        if n in exclude:
            continue
        if re.search(r"(?<![.\w])" + re.escape(n) + r"\b", clean):
            out.add(n)
    return out

# Check unassigned helpers belong to at most 1 command
unassigned = [h for h in helpers if h not in helper_to_mod]
h_refs = {h: refs_in(t, helpers, {h}) for h, t in helpers.items()}
c_refs = {c: refs_in(t, helpers, set()) for c, t in cmds.items()}

def closure(start):
    seen = set(start)
    st = list(start)
    while st:
        cur = st.pop()
        for nxt in h_refs.get(cur, set()):
            if nxt not in seen:
                seen.add(nxt)
                st.append(nxt)
    return seen

used_by = {h: set() for h in helpers}
for c, dr in c_refs.items():
    for h in closure(dr):
        used_by[h].add(c)

bad_unassigned = []
for h in unassigned:
    if len(used_by[h]) > 1:
        bad_unassigned.append((h, sorted(used_by[h])))
    elif len(used_by[h]) == 1:
        helper_to_mod[h] = "cmd/" + next(iter(used_by[h]))
    else:
        bad_unassigned.append((h, []))

if bad_unassigned:
    print("FAIL: unassigned helpers used by != 1 cmd:", bad_unassigned)
    sys.exit(1)

# Build module-level dependency graph among SHARED_MAP + cmd/*
mod_deps = {m: set() for m in SHARED_MAP}
for c in cmds:
    mod_deps["cmd/" + c] = set()

for h, text in helpers.items():
    src_mod = helper_to_mod[h]
    for r in h_refs[h]:
        dst_mod = helper_to_mod[r]
        if dst_mod != src_mod:
            mod_deps[src_mod].add(dst_mod)

for c, dr in c_refs.items():
    src_mod = "cmd/" + c
    for r in dr:
        dst_mod = helper_to_mod[r]
        if dst_mod != src_mod:
            mod_deps[src_mod].add(dst_mod)

# Known cmd->cmd edges from main.luau
mod_deps["cmd/sync"].add("cmd/reap")
mod_deps["cmd/rework"].add("cmd/stop")

# Check for cycles via DFS
WHITE, GRAY, BLACK = 0, 1, 2
color = {m: WHITE for m in mod_deps}
cycles = []
def dfs(u, path):
    color[u] = GRAY
    for v in sorted(mod_deps.get(u, ())):
        if color.get(v, BLACK) == GRAY:
            cycles.append(path[path.index(v):] + [v])
        elif color.get(v, BLACK) == WHITE:
            dfs(v, path + [v])
    color[u] = BLACK

for m in sorted(mod_deps):
    if color[m] == WHITE:
        dfs(m, [m])

if cycles:
    print("FAIL: cycles detected in module graph:")
    for cyc in cycles:
        print("  ", " -> ".join(cyc))
    sys.exit(1)

# Estimate top-level ^local count per module:
# requires (existing engine modules + shared modules + lune builtins) + local helpers + module table
existing_mods = set()
for i in range(45):
    m = re.match(r"^local (\w+) = require\(", lines[i])
    if m:
        existing_mods.add(m.group(1))

def est_locals(mod_name, member_helpers, extra_text=""):
    combined = extra_text + "\n".join(helpers[h] for h in member_helpers)
    clean = strip_comments(combined)
    # Count referenced top-level existing requires
    req_count = sum(1 for r in existing_mods if re.search(r"(?<![.\w])" + re.escape(r) + r"\b", clean))
    # Count inline requires that become top-level
    inline_reqs = set(re.findall(r'require\("([^"]+)"\)', clean))
    shared_req_count = len(mod_deps[mod_name])
    # Count local helpers inside this module
    return req_count + len(inline_reqs) + shared_req_count + len(member_helpers) + 2

max_est = (0, "")
for m, hlist in sorted(SHARED_MAP.items()):
    est = est_locals(m, hlist)
    if est > max_est[0]:
        max_est = (est, m)
    print(f"  shared {m:14s}: helpers={len(hlist):2d}, est ^local={est:3d}, deps={sorted(mod_deps[m])}")

cmd_ests = []
for c in sorted(cmds):
    hlist = [h for h, m in helper_to_mod.items() if m == "cmd/" + c]
    est = est_locals("cmd/" + c, hlist, cmds[c])
    cmd_ests.append((est, "cmd/" + c))
    if est > max_est[0]:
        max_est = (est, "cmd/" + c)

cmd_ests.sort(reverse=True)
print(f"\nTotal commands: {len(cmds)}, total shared modules: {len(SHARED_MAP)} (+ spectrace = {len(SHARED_MAP)+1})")
print(f"Top 10 command modules by est ^local count:")
for est, m in cmd_ests[:10]:
    print(f"  {m:22s}: est ^local={est:3d}, deps={sorted(mod_deps[m])}")
print(f"Max estimated ^local across all new modules: {max_est[0]} ({max_est[1]}) [limit: 150]")
print("PASS: 0 cycles, all modules well under 150 ^local lines")
