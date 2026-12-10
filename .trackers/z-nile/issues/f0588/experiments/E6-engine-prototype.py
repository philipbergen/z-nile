#!/usr/bin/env python3
"""E6: f0588's engine change on a copy of z-nile (board.luau, unitsfacts.luau, unitswrite.luau). Usage: E6-engine.py <z-nile dir>.
Each edit names the exact text it replaces and fails when that text is not there once."""
import sys

root = sys.argv[1]


def edit(rel, pairs):
    p = f"{root}/{rel}"
    src = open(p, encoding="utf-8").read()
    for old, new in pairs:
        n = src.count(old)
        if n != 1:
            raise SystemExit(f"{rel}: expected 1 of {old[:70]!r}, found {n}")
        src = src.replace(old, new)
    open(p, "w", encoding="utf-8").write(src)


edit("engine/board.luau", [
    ("local projects = require(\"./projects\")", "local projects = require(\"./projects\")\nlocal rounds = require(\"./rounds\")"),
    ("\tdoneAt: number?,\n\tdoneFrom: string?,", "\tdoneAt: number?,\n\tdoneFrom: string?,\n\trisk: string?, -- f0588: its `risk:` level (rounds.level: absent is normal); nil when the value is not a level\n\tsince: number?, -- f0588: when its current status began (history's last open spell), UTC epoch seconds; nil when unknown"),
    ("\t\t\tdoneFrom = if doneAt[i.id] then \"history\" else nil,\n\t\t\tage = nil,",
     "\t\t\tdoneFrom = if doneAt[i.id] then \"history\" else nil,\n\t\t\trisk = (rounds.level(i.front.risk)),\n\t\t\tsince = sinceOf(hist, i.id),\n\t\t\tage = nil,"),
    ("\tlocal issues: { Issue } = {}\n\tlocal issueById: { [string]: Issue } = {}",
     "\tlocal issues: { Issue } = {}\n\tlocal issueById: { [string]: Issue } = {}\n\t-- f0588: the start of an item's current spell, when history has one still open\n\tlocal function sinceOf(h: history.Parsed?, id: string): number?\n\t\tlocal s = if h and h.spells then h.spells[id] else nil\n\t\tlocal last = if s then s[#s] else nil\n\t\tif not last or last.to ~= nil then\n\t\t\treturn nil\n\t\tend\n\t\tlocal ok, at = pcall(stats.seconds, last.from)\n\t\treturn if ok then at else nil\n\tend"),
])

edit("engine/unitsfacts.luau", [
    ("\tdepends_on: { string },\n\tproblem: string?, -- only an open unit has these four",
     "\tdepends_on: { string },\n\trisk: string?, -- f0588: a ticket's level; a raft's, its members' highest (rounds.highest); absent when not known\n\tsince: number?, -- f0588: a ticket's current status began; a raft's arrival in active/ (activeAt); epoch seconds\n\tproblem: string?, -- only an open unit has these four"),
    ("local board = require(\"./board\")", "local board = require(\"./board\")\nlocal rounds = require(\"./rounds\")"),
    ("\t\t\tdepends_on = table.clone(i.dependsOn),\n\t\t}\n\t\tif open(i.state) then",
     "\t\t\tdepends_on = table.clone(i.dependsOn),\n\t\t\trisk = i.risk,\n\t\t\tsince = i.since,\n\t\t}\n\t\tif open(i.state) then"),
    ("\tfor _, r in model.rafts do\n\t\tlocal u: Unit = {",
     "\tlocal byId: { [string]: board.Issue } = {}\n\tfor _, i in model.issues do\n\t\tbyId[i.id] = i\n\tend\n\t-- a raft's level by the rule a raft's rounds use (rounds.forMembers): a member the model lacks counts as unreadable (at least\n\t-- normal); a member whose own level is not known leaves the raft's unknown too\n\tlocal function raftRisk(members: { string }): string?\n\t\tlocal risks: { string? } = {}\n\t\tlocal missing = 0\n\t\tfor _, m in members do\n\t\t\tlocal i = byId[m]\n\t\t\tif not i then\n\t\t\t\tmissing += 1\n\t\t\telseif not i.risk then\n\t\t\t\treturn nil\n\t\t\telse\n\t\t\t\ttable.insert(risks, i.risk)\n\t\t\tend\n\t\tend\n\t\treturn (rounds.forMembers(risks, missing))\n\tend\n\tfor _, r in model.rafts do\n\t\tlocal u: Unit = {"),
    ("\t\t\tmembers = table.clone(r.issues),\n\t\t\tdepends_on = table.clone(r.dependsOn),\n\t\t}",
     "\t\t\tmembers = table.clone(r.issues),\n\t\t\tdepends_on = table.clone(r.dependsOn),\n\t\t\trisk = raftRisk(r.issues),\n\t\t\tsince = if r.state == \"active\" then r.activeAt else nil,\n\t\t}"),
])

edit("engine/unitswrite.luau", [
    ("\t\t\t\ttable.concat(i.dependsOn, \",\"),\n\t\t\t\tserde.hash(\"sha256\", i.body),",
     "\t\t\t\ttable.concat(i.dependsOn, \",\"),\n\t\t\t\ti.risk or \"\",\n\t\t\t\ttostring(i.since or \"\"),\n\t\t\t\tserde.hash(\"sha256\", i.body),"),
    ("\t\t\t\ttable.concat(r.dependsOn, \",\"),\n\t\t\t\tserde.hash(\"sha256\", r.body),",
     "\t\t\t\ttable.concat(r.dependsOn, \",\"),\n\t\t\t\ttostring(r.activeAt or \"\"),\n\t\t\t\tserde.hash(\"sha256\", r.body),"),
])
print("applied")
