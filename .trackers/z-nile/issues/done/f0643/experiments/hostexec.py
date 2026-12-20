import sys, collections, pickle, re

P = sys.argv[1]
rows = pickle.load(open(P + "/rows.pkl", "rb"))
c = collections.Counter()
callers = collections.Counter()
per = collections.Counter()
for r in rows:
    if r[2] != "git" or "host.(*Repo).exec" not in r[6]:
        continue
    a = r[5].split(" ")
    out = []
    i = 0
    while i < len(a):
        if a[i] in ("-c", "-C"):
            i += 2
            continue
        x = re.sub(r"[0-9a-f]{40}", "<oid>", a[i])
        x = re.sub(r"^/.*", "<abs>", x)
        out.append(x)
        i += 1
    c[" ".join(out[:5])] += 1
    fr = [x for x in r[6].split(";") if x.startswith("znile")]
    j = [k for k, x in enumerate(fr) if "host.(*Repo).exec" in x]
    after = [x for x in fr[j[-1] + 1:] if "host." in x and "(*Repo).exec" not in x and ".git" not in x[-4:]]
    callers[after[0] if after else "?"] += 1
    per[r[0]] += 1
print("host exec total", sum(c.values()), dict(per.most_common(8)))
for k, v in c.most_common(40):
    print(v, k)
print("--- callers")
for k, v in callers.most_common(30):
    print(v, k)
