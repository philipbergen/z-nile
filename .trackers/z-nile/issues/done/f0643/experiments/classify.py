import sys, collections, os, pickle, re

P = sys.argv[1]
GO = sys.argv[2]
rows = pickle.load(open(P + "/rows.pkl", "rb"))

# function -> file index
idx = {}
fre = re.compile(r"^func\s+(?:\(\s*\w*\s*(\*?)\s*(\w+)(?:\[[^\]]*\])?\s*\)\s*)?(\w+)\s*[\[(]")
for root, dirs, files in os.walk(GO):
    if "/testdata" in root or "/.cache" in root:
        continue
    for fn in files:
        if not fn.endswith(".go"):
            continue
        path = os.path.join(root, fn)
        rel = os.path.relpath(root, GO)
        pkg = "znile" if rel == "." else "znile/" + rel
        for line in open(path, errors="replace"):
            m = fre.match(line)
            if not m:
                continue
            star, recv, name = m.groups()
            if recv:
                key = "%s.(*%s).%s" % (pkg, recv, name) if star else "%s.%s.%s" % (pkg, recv, name)
                idx[key] = path
                idx["%s.%s.%s" % (pkg, recv, name)] = path
                idx["%s.(*%s).%s" % (pkg, recv, name)] = path
            else:
                idx["%s.%s" % (pkg, name)] = path

TESTINFRA = ("znile/internal/gittest", "znile/internal/fxtree", "znile/internal/cmd/deliverytest", "znile/internal/testpool")


def resolve(fn):
    f = fn
    while True:
        if f in idx:
            return idx[f]
        m = re.match(r"^(.*)\.(func\d+|gowrap\d+|deferwrap\d+|\d+)$", f)
        if not m:
            return None
        f = m.group(1)


def classify(r):
    pkg, kind, exe, sub, lp, args, stack = r
    frames = [x for x in stack.split(";") if x.startswith("znile")]
    if kind != "test":
        return "product-sub", frames[0] if frames else "", ""
    inner_prod = None
    for fr in frames:
        path = resolve(fr)
        is_test = (path is not None and path.endswith("_test.go")) or fr.startswith(TESTINFRA)
        if is_test:
            return ("product-inproc" if inner_prod else "test-fixture"), (inner_prod or ""), fr
        if inner_prod is None or True:
            # remember the outermost product frame below the first test frame
            inner_prod = fr
    return "unknown", inner_prod or "", ""


out = collections.Counter()
detail = collections.defaultdict(collections.Counter)
subs = collections.defaultdict(collections.Counter)
for r in rows:
    if r[2] != "git":
        continue
    c, prod, tf = classify(r)
    out[(r[0], c)] += 1
    detail[c][(r[0], prod)] += 1
    subs[c][r[3]] += 1
tot = collections.Counter()
for (p, c), v in out.items():
    tot[c] += v
print("git starts by class:", dict(tot))
for c in subs:
    print("---", c, "subcommands:", subs[c].most_common(20))
pk = collections.defaultdict(dict)
for (p, c), v in out.items():
    pk[p][c] = v
print("--- per package (top 20 by total)")
for p in sorted(pk, key=lambda p: -sum(pk[p].values()))[:20]:
    print(sum(pk[p].values()), p, pk[p])
for c in ("product-inproc", "product-sub"):
    print("--- top entry points", c)
    for k, v in detail[c].most_common(40):
        print(v, k)
