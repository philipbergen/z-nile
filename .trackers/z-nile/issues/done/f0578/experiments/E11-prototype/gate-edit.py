# Adds f0578's "app page (node)" stage to a copy of z-nile/check.sh (its plan line and its stage), as the Design gives it.
# Usage: python3 -I gate-edit.py <check.sh>
import sys
p = sys.argv[1]; s = open(p).read()
def rep(old, new):
    global s
    assert s.count(old) == 1, old
    s = s.replace(old, new)
rep("""  { [[ $mode == full ]] || picked z-nile; } && [[ -d z-nile/engine ]] && printf 'engine locals: %s\\n' z-nile/engine
""", """  { [[ $mode == full ]] || picked z-nile; } && [[ -d z-nile/engine ]] && printf 'engine locals: %s\\n' z-nile/engine
  { [[ $mode == full ]] || picked z-nile; } && app_page_wanted && printf 'app page (node): %s\\n' z-nile/app
""")
rep("""source z-nile/lib/par.sh
""", """source z-nile/lib/par.sh
# f0578: the app page's node checks, a stage of their own, so they hold whatever the Luau specs do (c0581 can suspend those).
# Each reads z-nile/app and writes nothing. The stage is wanted when the home has the app and any of the five files: a fixture
# copy of the tooling copies none of them, so a fixture gate has no such stage; a home with the app and only some of them fails,
# naming each missing file. Every run's failure fails the stage (par_start runs it inside an if, where set -e does not hold).
APP_NODE=(z-nile/tests/tooling/app-surfaces.node.js z-nile/tests/tooling/app-live.node.js z-nile/tests/tooling/app-links.node.js z-nile/tests/tooling/app-md.node.js z-nile/tests/acceptance/f0483/setup-ui.node.js)
app_page() {
  local f rc=0
  for f in "${APP_NODE[@]}"; do [[ -f $f ]] || { echo "missing $f: the app page's node checks need all five"; rc=1; }; done
  ((rc == 0)) || return 1
  node z-nile/tests/tooling/app-surfaces.node.js z-nile/app . || rc=1
  node z-nile/tests/tooling/app-live.node.js z-nile/app || rc=1
  node z-nile/tests/tooling/app-links.node.js z-nile/app || rc=1
  node z-nile/tests/tooling/app-md.node.js z-nile/app || rc=1
  node z-nile/tests/acceptance/f0483/setup-ui.node.js z-nile/app || rc=1
  return "$rc"
}
app_page_wanted() {
  local f
  [[ -f z-nile/app/index.html ]] || return 1
  for f in "${APP_NODE[@]}"; do [[ -f $f ]] && return 0; done
  return 1
}
""")
rep("""  par_start "engine locals (lune run z-nile/local-limit)" lune run z-nile/local-limit
fi
""", """  par_start "engine locals (lune run z-nile/local-limit)" lune run z-nile/local-limit
fi
if { [[ $mode == full ]] || picked z-nile; } && app_page_wanted; then
  par_start "app page (node)" app_page
fi
""")
open(p, "w").write(s)
print("gate stage added to", p)
