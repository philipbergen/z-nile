#!/usr/bin/env python3
"""E1: apply acceptance/narrowed.spec.luau's HUNKS to the five promoted specs in a throwaway clone.
usage: E1-apply-hunks.py <narrowed.spec.luau> <clone top>
Never run against the real checkout: the clone must sit under $TMPDIR."""
import os, re, sys

spec, top = sys.argv[1], os.path.realpath(sys.argv[2])
tmp = os.path.realpath(os.environ.get("TMPDIR", "/tmp"))
assert top.startswith(tmp + "/"), f"refusing: {top} is not under $TMPDIR"
src = open(spec).read()
paths = {
    "S_CMD": "z-nile/tests/acceptance/c0522/cmd-dispatch.spec.luau",
    "S_P22": "z-nile/tests/acceptance/c0522/parity-cmds.spec.luau",
    "S_P52": "z-nile/tests/acceptance/c0552/parity-cmds.spec.luau",
    "S_SLIM": "z-nile/tests/acceptance/c0467/slim-skills.spec.luau",
    "S_DOCS": "z-nile/tests/acceptance/c0117/docs.spec.luau",
}
body = src[src.index("local HUNKS"):src.index("local MUTANTS")]
blocks = re.split(r"\n\t\[(S_[A-Z0-9]+)\] = \{\n", body)
done = 0
for name, block in zip(blocks[1::2], blocks[2::2]):
    path = os.path.join(top, paths[name])
    text = open(path).read()
    for old, new in re.findall(r"old = \[==\[(.*?)\]==\],\n\t+new = \[==\[(.*?)\]==\]", block, re.S):
        assert text.count(old) == 1, f"{name}: anchor count {text.count(old)}"
        text = text.replace(old, new)
        done += 1
    open(path, "w").write(text)
print(f"applied {done} hunks")
