# E5: the edits f0578 makes to z-nile/tests/tooling/app-live.node.js for the one badge rule and the smaller set of required page
# names, applied to a COPY (the path given), never the repository's. Usage: python3 -I E5-app-live-test.py <copy of app-live.node.js>.
import sys

p = sys.argv[1]
s = open(p).read()


def rep(old, new):
    global s
    assert s.count(old) == 1, (old[:80], s.count(old))
    s = s.replace(old, new)


rep('''  const bd = a => R.badge(Object.assign({ on: true, isWorkers: true, kind: undefined, name: "Workers", err: null, stream: true }, a));
  check("badge: workers is live", bd({}).text === "Workers: live" && bd({}).cls === "live");
  check("badge: another view is simulated", bd({ isWorkers: false, name: "Approvals" }).text === "Approvals: simulated");
  check("badge: the queue entry route is simulated", bd({ kind: "queue" }).text.endsWith("simulated"));''',
    '''  const bd = a => R.badge(Object.assign({ on: true, live: true, name: "Workers", err: null, needsStream: true, stream: true }, a));
  check("badge: workers is live", bd({}).text === "Workers: live" && bd({}).cls === "live");
  check("badge: a view with no live renderer is simulated", bd({ live: false, name: "Approvals" }).text === "Approvals: simulated");
  check("badge: from file: a registered view is simulated", bd({ on: false }).text === "Workers: simulated");
  check("badge: a view that needs no stream is live without it", bd({ needsStream: false, stream: false, name: "Themes" }).text === "Themes: live");''')
rep('''for (const gone of ["renderWorkers", "queueHtml", "NAV"]) {''', '''for (const gone of ["renderWorkers", "withFocus", "NAV"]) {''')
open(p, "w").write(s)
print("E5 applied to", p)
