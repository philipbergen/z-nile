import sys, collections, pickle, re, os
GO = sys.argv[2]

P = sys.argv[1]
rows = pickle.load(open(P + "/rows.pkl", "rb"))
exec(open(P + "/classify.py").read().split("out = collections.Counter()")[0].split("rows = pickle.load")[1].split("\n", 1)[1], globals())


def shape(args):
    a = args.split(" ")
    out = []
    i = 0
    while i < len(a):
        x = a[i]
        if x == "-C":
            i += 2
            continue
        if x == "-c":
            out.append("-c " + a[i + 1].split("=")[0] if i + 1 < len(a) else "-c")
            i += 2
            continue
        x = re.sub(r"[0-9a-f]{40}", "<oid>", x)
        x = re.sub(r"^/.*", "<abs>", x)
        x = re.sub(r"^(refs/[a-z]+/)[^ ]*", r"\1*", x)
        x = re.sub(r"^([A-Za-z0-9_./-]*):(.+)$", r"\1:<path>", x)
        out.append(x)
        i += 1
    return " ".join(out[:6])


subs = collections.defaultdict(collections.Counter)
callers = collections.defaultdict(collections.Counter)
for r in rows:
    if r[2] != "git":
        continue
    c, prod, tf = classify(r)
    if c == "test-fixture":
        continue
    subs[r[3]][shape(r[5])] += 1
    fr = [x for x in r[6].split(";") if x.startswith("znile")]
    # first frame that is not a generic wrapper
    gen = re.compile(r"(cli\.GitRun|gitx\.RunEnv|gitx\.Run$|deliveryutil\.Git|idutil\.Git|\.git$|gitRun|runGit|gitText|gitLines|GitLines|gitOut|\.Git$|projects\.AtEnv|gitCmdEnv)")
    site = next((x for x in fr if not gen.search(x)), fr[0] if fr else "")
    callers[r[3]][site] += 1
tot = collections.Counter({k: sum(v.values()) for k, v in subs.items()})
for s, n in tot.most_common(18):
    print("====", n, s)
    for k, v in subs[s].most_common(8):
        print("   ", v, k)
    print("  callers:")
    for k, v in callers[s].most_common(6):
        print("   ", v, k)
