import sys, json, collections

P = sys.argv[1]
pkgs = sys.argv[2:]
el = collections.defaultdict(dict)
par = collections.defaultdict(set)
pk = {}
for line in open(P + "/test.json"):
    try:
        e = json.loads(line)
    except Exception:
        continue
    p = e.get("Package", "").replace("znile/", "")
    t = e.get("Test")
    a = e.get("Action")
    if t is None:
        if a in ("pass", "fail"):
            pk[p] = e.get("Elapsed")
        continue
    if a == "pause":
        par[p].add(t)
    if a in ("pass", "fail", "skip") and "/" not in t:
        el[p][t] = e.get("Elapsed", 0)
for p in pkgs:
    tests = el[p]
    ser = {t: v for t, v in tests.items() if t not in par[p]}
    print("==== %s pkg %.1fs, %d tests (%d serial, serial sum %.1fs, parallel max %.1fs)" % (
        p, pk.get(p, 0), len(tests), len(ser), sum(ser.values()),
        max([v for t, v in tests.items() if t in par[p]] or [0])))
    for t, v in sorted(tests.items(), key=lambda kv: -kv[1])[:8]:
        print("   %6.1f %s %s" % (v, "par" if t in par[p] else "SER", t))
