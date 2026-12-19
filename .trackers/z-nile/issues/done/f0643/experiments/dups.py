import sys, collections, pickle, re

P = sys.argv[1]
rows = pickle.load(open(P + "/rows.pkl", "rb"))
# zn subprocess runs: group starts by the starting zn process (pid not stored in rows; reload)
starts = []
for line in open(P + "/starts.log", errors="replace"):
    f = line.rstrip("\n").split("\t")
    if f[0] == "S" and len(f) >= 6:
        starts.append((int(f[1]), f[3], f[4], f[5]))
procs = {}
for line in open(P + "/starts.log", errors="replace"):
    f = line.rstrip("\n").split("\t")
    if f[0] == "P" and len(f) >= 5:
        procs[int(f[1])] = f[4]
by = collections.defaultdict(list)
for pp, lp, args, st in starts:
    if lp.endswith("/git") and pp in procs and not procs[pp].endswith(".test"):
        by[pp].append(args)
tot = sum(len(v) for v in by.values())
uniq = sum(len(set(v)) for v in by.values())
print("zn-subprocess runs:", len(by), "git starts:", tot, "unique per run:", uniq, "avg per run %.1f" % (tot / max(1, len(by))))
dup = collections.Counter()
for v in by.values():
    c = collections.Counter(v)
    for a, n in c.items():
        if n > 1:
            s = re.sub(r"-c \S+ ", "", a)
            s = re.sub(r"[0-9a-f]{40}", "<oid>", s)
            s = re.sub(r"/\S+", "<abs>", s)
            dup[s[:90]] += n - 1
print("repeated starts within a run, by shape:")
for k, v in dup.most_common(25):
    print(v, k)
hist = collections.Counter(min(len(v) // 10 * 10, 200) for v in by.values())
print("starts-per-run histogram:", sorted(hist.items()))
