import sys, collections, os, pickle

P = sys.argv[1]
procs = {}
parent = {}
starts = []
for line in open(P + "/starts.log", errors="replace"):
    f = line.rstrip("\n").split("\t")
    if f[0] == "P" and len(f) >= 5:
        pid, ppid = int(f[1]), int(f[2])
        procs[pid] = (f[3], f[4])
        parent.setdefault(pid, ppid)
    elif f[0] == "S" and len(f) >= 6:
        pp, cp = int(f[1]), int(f[2])
        parent[cp] = pp
        starts.append((pp, cp, f[3], f[4], f[5]))


def pkg_of(pid):
    seen = 0
    while pid is not None and (pid in parent or pid in procs):
        if pid in procs and procs[pid][1].endswith(".test"):
            wd = procs[pid][0]
            return wd.split("/z-nile/go/")[-1] if "/z-nile/go/" in wd else wd
        pid = parent.get(pid)
        seen += 1
        if seen > 60:
            break
    return "?"


def kind(pid):
    if pid in procs:
        a = procs[pid][1]
        if a.endswith(".test"):
            return "test"
        return os.path.basename(a)
    return "?"


def gitsub(args):
    a = args.split(" ")
    i = 0
    while i < len(a):
        x = a[i]
        if x in ("-C", "-c", "--git-dir", "--work-tree"):
            i += 2
            continue
        if x.startswith("-"):
            i += 1
            continue
        return x
    return "?"


rows = []
for pp, cp, lp, args, stack in starts:
    b = os.path.basename(lp)
    rows.append((pkg_of(pp), kind(pp), b, gitsub(args) if b == "git" else "", lp, args, stack))
pickle.dump(rows, open(P + "/rows.pkl", "wb"))
print("total starts", len(rows))
for k, v in collections.Counter(r[0] for r in rows).most_common(25):
    print(v, k)
print("--- by exe")
for k, v in collections.Counter(r[2] for r in rows).most_common(15):
    print(v, k)
print("--- git path")
for k, v in collections.Counter(r[4] for r in rows if r[2] == "git").most_common(6):
    print(v, k)
print("--- starter kind x exe")
for k, v in collections.Counter((r[1], r[2]) for r in rows).most_common(15):
    print(v, k)
