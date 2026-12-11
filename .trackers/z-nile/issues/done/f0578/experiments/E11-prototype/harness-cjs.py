# Writes the gate's harness z-nile/tests/tooling/app-page-harness.js (CommonJS) from acceptance/page-harness.mjs: the prototype's
# gate tool runs the page on the same small DOM the acceptance tests do. Usage: python3 -I harness-cjs.py <page-harness.mjs> <out.js>
import re, sys
s = open(sys.argv[1]).read()
names = re.findall(r"^export (?:async function|function|const) ([A-Za-z_$][\w$]*)", s, flags=re.M)
s = s.replace('import fs from "node:fs";\nimport path from "node:path";\nimport vm from "node:vm";', '"use strict";\nconst fs = require("fs");\nconst path = require("path");\nconst vm = require("vm");')
s = re.sub(r"^export (async function|function|const) ", r"\1 ", s, flags=re.M)
s = s.replace("// f0578 acceptance harness (sequestered with the tests that import it)", "// f0578: the gate's harness for app-surfaces.node.js (the same small DOM as f0578's acceptance harness)")
s += "\nmodule.exports = { " + ", ".join(names) + " };\n"
open(sys.argv[2], "w").write(s)
print("exports", names)
