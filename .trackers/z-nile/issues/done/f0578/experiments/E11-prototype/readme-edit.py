# f0578: the README's "The app." bullet, rewritten for the registry, the marks and Coverage. Usage: python3 -I readme-edit.py <README.md>
import sys
p = sys.argv[1]; s = open(p).read()
def rep(old, new):
    global s
    assert s.count(old) == 1, old
    s = s.replace(old, new)
rep("`/` is `z-nile/app/index.html` (the f0425 mockup plus one script line, read at each request",
    "`/` is `z-nile/app/index.html` (the app page: its registry of surfaces, a marked mock block for each surface not live yet, and one script line that loads the data layer; read at each request")
rep("In this first step (f0437) only the Workers view shows real data and says *live*; every other view is still the simulation and says *simulated*, and the page opened from `file://` is simulated throughout. *exists* (step 1 of f0437)",
    "Each surface of the page (a view, or a named part of one) is live, painted from the daemon's facts, or mock, drawn inside an outline labelled with the ticket that makes it real (\"Mock · f0446\"); the rail shows how many are live out of all, and its Coverage view lists every surface with that ticket's status (f0578). Opened from `file://` nothing is fetched and nothing is live. *exists* (f0437, f0578)")
open(p, "w").write(s)
print("README bullet rewritten in", p)
