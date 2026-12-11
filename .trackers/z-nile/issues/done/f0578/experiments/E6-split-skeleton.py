# E6: writes a skeleton of the split page to <out>: the real page's <head> and first <style> (title, :root and dark token blocks)
# kept whole, then a kit script holding the one-line esc, one mock block, a shell script, and the live.js line. Everything else of
# the page is gone. E3 run against it shows which tests read anything of index.html beyond the title, the tokens and esc.
# Usage: python3 -I E6-split-skeleton.py <real index.html> <out index.html>
import re, sys
src = open(sys.argv[1]).read()
head = src[: src.index("</style>") + len("</style>")]
esc = re.search(r"const esc = s => String\(s == null[^\n]*\n", src).group(0)
out = head + """
</head><body>
<nav id="rail"></nav><header id="top"></header><div id="view" class="view"></div><div id="toasts"></div>
<div id="mocktag" class="mock-tag">Mockup: made-up data, nothing is saved</div>
<script id="kit">
""" + esc + """const SURFACES = [{ id: "stats", title: "Stats", where: "#/stats", route: "#/stats", owner: "f0446" }];
const MOCK = (() => { const B = {}; return { block(id, f) { B[id] = f(); }, render(id) { return B[id] ? '<section class="mock-mark" data-mock-of="' + id + '">' + B[id].render() + "</section>" : '<div class="not-live">' + id + " not live yet</div>"; } }; })();
</script>
<script data-mock="stats">MOCK.block("stats", () => { const n = 3; return { render() { return "<p>" + n + " made-up stats</p>"; } }; });</script>
<script id="shell">/* shell: rail, top, router, view composer, events, start */</script>
<script src="live.js"></script>
</body></html>
"""
open(sys.argv[2], "w").write(out)
print("E6 wrote", sys.argv[2], len(out), "bytes")
