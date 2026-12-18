import sys, collections, pickle, re

P = sys.argv[1]
rows = pickle.load(open(P + "/rows.pkl", "rb"))
tre = re.compile(r"\.(Test[A-Za-z0-9_]+)")
c = collections.Counter()
g = collections.Counter()
for r in rows:
    m = None
    for fr in r[6].split(";"):
        mm = tre.search(fr)
        if mm:
            m = mm.group(1)
    key = (r[0], m or "<no test frame: %s>" % r[1])
    c[key] += 1
    if r[2] == "git":
        g[key] += 1
for k, v in c.most_common(40):
    print(v, g[k], k)
