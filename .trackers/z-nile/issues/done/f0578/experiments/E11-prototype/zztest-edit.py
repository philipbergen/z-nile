# f0578: corrects zz-test's --static row, since the app page's node checks are a static stage. Usage: python3 -I zztest-edit.py <zz-test SKILL.md>
import sys
p = sys.argv[1]; s = open(p).read()
old = "| `z-nile/check.sh --static` | the static stages of the projects whose files changed, and no specs. `./zn land` runs it |"
new = "| `z-nile/check.sh --static` | the static stages of the projects whose files changed (z-nile's include the app page's node checks, f0578), and no Luau specs. `./zn land` runs it |"
assert s.count(old) == 1
open(p, "w").write(s.replace(old, new))
print("zz-test row corrected in", p)
