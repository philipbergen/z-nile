# f0533 E12: apply the Design's three binding Text blocks to scratch copies of zz-rules' SKILL.md and the README (argv: the
# ticket, the scratch top), so AC10's test reads them as the build will leave them. Writes only under the scratch top.
import re, sys

ticket, top = sys.argv[1], sys.argv[2]
doc = open(ticket).read()
text = doc[doc.index("### Text (binding)"):]
blocks = re.findall(r"```text\n(.*?)\n```", text, re.S)
bullet, row, roadmap = blocks[0], blocks[1], blocks[2]

p = top + "/z-nile/skills/zz-rules/SKILL.md"
s = open(p).read().split("\n")
i = next(k for k, l in enumerate(s) if l.startswith("   - `run` and `reap`"))
s.insert(i + 1, bullet)
i = next(k for k, l in enumerate(s) if l.startswith("| who | "))
s.insert(i + 1, row)
open(p, "w").write("\n".join(s))

p = top + "/z-nile/README.md"
s = open(p).read().split("\n")
start = next(k for k, l in enumerate(s) if l == "### Roadmap")
last = start
for k in range(start, len(s)):
    if s[k].startswith("|"):
        last = k
    elif last > start and s[k].strip() == "":
        break
s.insert(last + 1, roadmap)
open(p, "w").write("\n".join(s))
print("applied 3 Text blocks")
