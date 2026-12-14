# E11 (rounds 2 and 3): f0578's acceptance tests on the conforming prototype, then on each wrong build the design reviews name
# (round 1, design-review-002's F1 to F7 and F10, design-review-003's deadacts, nolinks, nosim and nocharts) and the designer's
# own (round 3: one per finding, and the owner's ruling "Share code, own data" broken each way). Usage: python3 -I E11-mutants.py <prototype dir, holding z-nile/>
# <acceptance dir> [name filter]. Every variant is a copy in a fresh temp folder, removed at the end; the repository is only read.
# Prints one line per variant: the ACs that fail. AC13's last assertion runs the gate's --plan, which needs the whole repository:
# here a variant whose only AC13 failure is that assertion counts as passing AC13 ("plan" is shown), and E12 runs --plan in the
# worktree.
import os, re, shutil, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

P, ACC = sys.argv[1], sys.argv[2]
ONLY = sys.argv[3] if len(sys.argv) > 3 else ""
TESTS = [os.path.join(ACC, f) for f in ("surfaces.test.mjs", "live-table.test.mjs", "gate-checks.test.mjs")]
PAGE, LIVE, TOOL, GATE = "z-nile/app/index.html", "z-nile/app/live.js", "z-nile/tests/tooling/app-surfaces.node.js", "z-nile/check.sh"


def once(old, new):
    def f(s):
        assert s.count(old) == 1, "not once: " + old[:80]
        return s.replace(old, new)
    return f


def wrap(bid, fn):  # a block whose render output is changed by fn (a JS function of the html)
    def f(s):
        pat = re.compile(r'(<script data-mock="' + re.escape(bid) + r'">)([\s\S]*?)(</script>)')
        def sub(m):
            body = m.group(2).strip()
            head = 'MOCK.block("%s", () => {' % bid
            assert body.startswith(head) and body.endswith("});")
            return m.group(1) + head + " const B = (() => {" + body[len(head):-3] + "})(); return Object.assign({}, B, { render: x => (" + fn + ")(B.render(x)) }); });" + m.group(3)
        return pat.sub(sub, s, count=1)
    return f


def wrap_act(bid, names):  # a block whose listed acts return at once, doing nothing
    def f(s):
        pat = re.compile(r'(<script data-mock="' + re.escape(bid) + r'">)([\s\S]*?)(</script>)')
        def sub(m):
            body = m.group(2).strip()
            head = 'MOCK.block("%s", () => {' % bid
            assert body.startswith(head) and body.endswith("});")
            return m.group(1) + head + " const B = (() => {" + body[len(head):-3] + "})(); return Object.assign({}, B, { act: (n, d, c) => (" + repr(names).replace("'", '"') + ".includes(n) ? null : B.act(n, d, c)) }); });" + m.group(3)
        return pat.sub(sub, s, count=1)
    return f


def every(fns):
    def f(s):
        for g in fns: s = g(s)
        return s
    return f


def hollow(s):
    return re.sub(r'<script data-mock="([^"]+)">[\s\S]*?</script>', lambda m: '<script data-mock="%s">MOCK.block("%s", () => { return { render: () => "<p>made-up content</p>" }; });</script>' % (m.group(1), m.group(1)), s)


def text_tool(_):  # an app check that matches text: the rules of the first design, read off the files
    return r'''"use strict";
const fs = require("fs"), path = require("path");
const [app, root] = process.argv.slice(2);
const page = fs.readFileSync(path.join(app, "index.html"), "utf8"), live = fs.readFileSync(path.join(app, "live.js"), "utf8");
const out = [];
const rows = Array.from(page.matchAll(/\{ id: "([^"]+)"[^}]*owner: (?:"([^"]+)"|null)/g)).map(m => [m[1], m[2]]);
const blocks = Array.from(page.matchAll(/data-mock="([^"]+)"/g)).map(m => m[1]);
const reg = Array.from(live.matchAll(/(?:liveSurface|register)\("([^"]+)"/g)).map(m => m[1]);
for (const [id, owner] of rows) {
  if (owner && fs.existsSync(path.join(root, ".trackers/z-nile/issues/done", owner)) && !reg.includes(id)) out.push("FAIL done-owner " + id);
  if (reg.includes(id) && blocks.includes(id)) out.push("FAIL live-block " + id);
  if (!reg.includes(id) && !blocks.includes(id)) out.push("FAIL neither " + id);
}
if (out.length) { console.log(out.join("\n")); process.exit(1); }
console.log("ok");
'''


KIT_TICK = "    tick(ms) { clock += ms; return order.filter(id => typeof B[id].tick === \"function\" && B[id].tick(ms, ctx(id, null))); },"
CTX = "  const ctx = (id, route) => Object.freeze({ route: plainRoute(route), now: clock, owner: row(id).owner });"
TICKMOCK = "function tickMock() { for (const id of MOCK.tick(500)) for (const m of marksOf(id)) morphMark(m); }"
STAGE_OK = """  node z-nile/tests/tooling/app-surfaces.node.js z-nile/app . || rc=1
  node z-nile/tests/tooling/app-live.node.js z-nile/app || rc=1
  node z-nile/tests/tooling/app-links.node.js z-nile/app || rc=1
  node z-nile/tests/tooling/app-md.node.js z-nile/app || rc=1
  node z-nile/tests/acceptance/f0483/setup-ui.node.js z-nile/app || rc=1
  return "$rc"
"""
WANTED_OK = """  [[ -f z-nile/app/index.html ]] || return 1
  for f in "${APP_NODE[@]}"; do [[ -f $f ]] && return 0; done
  return 1
"""

VARIANTS = [
    ("conforming prototype", []),
    # F1: a shrunken mock
    ("F1 every block hollow (one made-up line)", [(PAGE, hollow)]),
    ("F1 tickets keeps 3 rows (round 1's prototype)", [(PAGE, wrap("tickets", 'h => { let n = 0; return h.replace(/<tr[ >][\\s\\S]*?<\\/tr>/g, r => (n++ < 4 ? r : "")); }'))]),
    ("F1 tickets drops its column headers", [(PAGE, wrap("tickets", 'h => h.replace(/<thead>[\\s\\S]*?<\\/thead>/g, "")'))]),
    ("F1 guess drops its h3 headings", [(PAGE, wrap("guess", 'h => h.replace(/<h3[ >][\\s\\S]*?<\\/h3>/g, "")'))]),
    ("F1 stats drops half its text", [(PAGE, wrap("stats", 'h => h.replace(/<p[ >][\\s\\S]*?<\\/p>/g, "")'))]),
    # F3: shared data handed to blocks
    ("F3 a shared store in the kit (the stats tick moves it, workers.queue shows it)", [(PAGE, lambda s: once(KIT_TICK, KIT_TICK.replace("clock += ms;", "clock += ms; WORLD.n++;"))(s.replace("\nconst MOCK = ", "\nvar WORLD = { n: 0 };\nconst MOCK = ", 1))), (PAGE, wrap("workers.queue", 'h => h + "<p>" + WORLD.n + "</p>"'))]),
    ("F3 a shared store in the shell", [(PAGE, once('<script id="shell">\n', '<script id="shell">\nvar SIM = { n: 0 }; setInterval(() => SIM.n++, 500);\n')), (PAGE, wrap("workers.queue", 'h => h + (typeof SIM === "undefined" ? "" : "<p>" + SIM.n + "</p>")'))]),
    ("F3 a store beside MOCK handed through ctx.world (the reviewer's)", [(PAGE, lambda s: re.sub(r'(<script id="kit">[\s\S]*?)(</script>)', lambda m: m.group(1) + "\n{ const W = { n: 0 }, b = MOCK.block, t = MOCK.tick; MOCK.block = (id, f) => b(id, () => { const B = f(); return Object.assign({}, B, { render: x => B.render(Object.assign({}, x, { world: W })) }); }); MOCK.tick = ms => { W.n++; return t(ms); }; }\n" + m.group(2), s, count=1)), (PAGE, wrap("workers.queue", 'h => h')), (PAGE, lambda s: s.replace("render: x => (h => h)(B.render(x))", 'render: x => B.render(x) + "<p>" + x.world.n + "</p>"', 1))]),
    ("F3 a block reads the shell's state", [(PAGE, wrap("stats", 'h => h + (typeof st === "undefined" ? "" : "<p>" + st.view + "</p>")'))]),
    ("F3 a block reads the clock", [(PAGE, wrap("event", 'h => h + "<!--" + Date.now() + "-->"'))]),
    # F2: the screen
    ("F2 tickMock only steps MOCK (screen never moves)", [(PAGE, once(TICKMOCK, "function tickMock() { MOCK.tick(500); }"))]),
    ("F2 no redraw after an act", [(PAGE, once("  marksOf(id).forEach(redrawWhole);\n  apply(id, eff);\n}", "  apply(id, eff);\n}"))]),
    ("F2 withFocus is f()", [(PAGE, lambda s: re.sub(r"function withFocus\(f\) \{[\s\S]*?\n\}\n", "function withFocus(f) { f(); }\n", s, count=1))]),
    ("F2 the tick redraws the whole view", [(PAGE, once(TICKMOCK, "function tickMock() { if (MOCK.tick(500).length) render(); }"))]),
    ("F2 no Talk control handler", [(PAGE, once('  if (a === "talk") { openOverlay("talk", { ref: b.dataset.ref, opt: b.dataset.opt || "" }); return; }\n', ""))]),
    ("F2 the menu's Reset does nothing", [(PAGE, once('  if (a === "ctl-reset") { MOCK.reset(); clk.paused = false; clk.speed = 1; settle(); st.menu = false; closeOverlay(); closeModal(); render(); return; }\n', '  if (a === "ctl-reset") { st.menu = false; render(); return; }\n'))]),
    ("F2 apply ignores open, close, modal and route", [(PAGE, lambda s: s.replace("  if (eff.close) {", "  if (false) {", 1).replace("  if (eff.modal) showModal(id, eff.modal);\n", "", 1).replace("  if (eff.open) openOverlay(eff.open.id, eff.open.data);\n", "", 1).replace("  if (eff.route) location.hash = eff.route;\n", "", 1))]),
    ("F2 typing redraws the whole mark (round 1's G18)", [(PAGE, once("  if (TYPED(f)) {", "  if (false) {"))]),
    ("F2 a click on a field is an act", [(PAGE, once("  if (FIELD(b)) return;", ""))]),
    ("F2 a mock form submits the page", [(PAGE, once("  e.preventDefault();\n  actOn(mark, \"submit\"", "  actOn(mark, \"submit\""))]),
    ("F2 Enter in a field does nothing", [(PAGE, once("  actOn(mark, f.dataset.enter, fieldsOf(mark));", ""))]),
    # F8: the toast
    ("F8 a mock act's toast is unmarked", [(PAGE, once("  if (eff.toast) toast(eff.toast, id);", "  if (eff.toast) toast(eff.toast);"))]),
    # live.js (round 1 and F7)
    ("a part registration does not reach (slots ignore live parts)", [(LIVE, lambda s: s.replace("LIVE.on && SURF[id] && SURF[id].part ?", "false ?", 1))]),
    ("a list route registration does not reach (kind-or-view lookup)", [(LIVE, once('typeof g.surfaceOf === "function" ? g.surfaceOf(r) : r.kind ? r.kind : st.view', "r.kind ? r.kind : st.view"))]),
    ("a live painter that never paints (themes)", [(LIVE, once('liveSurface("themes", { paint: paintThemes,', 'liveSurface("themes", { paint() {},'))]),
    ("no rail redraw on a direct load", [(LIVE, once('      if (typeof g.renderRail === "function") g.renderRail();\n', ""))]),
    ("F7 the 15 s refresh ignores a surface's refresh", [(LIVE, once("        if (s && s.refresh) s.refresh(); else background();", "        background();"))]),
    ("F7 the top bar ignores live parts", [(PAGE, once('fillSlots(partsOf(surfaceOf(st.route), "top").map(slot).join(""), st.route)', 'partsOf(surfaceOf(st.route), "top").map(id => \'<div data-slot="\' + id + \'">\' + MOCK.render(id, st.route) + "</div>").join("")'))]),
    # the gate's tool
    ("a text-matching app-surfaces check", [(TOOL, text_tool)]),
    ("F10 the tool ignores issues/active/", [(TOOL, once('["", "active", "done"]', '["", "done"]'))]),
    ("F3 the tool has no isolation rule", [(TOOL, lambda s: re.sub(r"  /\* isolation:[\s\S]*?\n(?=  /\* piecemeal)", "", s, count=1))]),
    ("the mark's colours fail contrast", [(PAGE, once("--mock:#0f5f7a", "--mock:#7fb8c9"))]),
    # F4, F5: the gate stage
    ("F4 the stage's runs are not chained (the last one decides)", [(GATE, once(STAGE_OK, STAGE_OK.replace(" || rc=1", "").replace('  return "$rc"\n', "")))]),
    ("F5 the guard hangs on one file (round 1's)", [(GATE, once(WANTED_OK, "  [[ -d z-nile/app && -f z-nile/tests/tooling/app-surfaces.node.js ]]\n"))]),
    # round 3, design-review-003: the reviewer's builds
    ("R3 F2 deadacts: 13 controls do nothing (the reviewer's), Pause and speed too", [(PAGE, every([wrap_act("stat", ["stat-range"]), wrap_act("worker", ["wclose"]), wrap_act("workers.queue", ["goappr"]), wrap_act("approvals.actions", ["g", "prev", "next", "change", "ask"]), wrap_act("guess", ["sb-ticket"]), wrap_act("talk", ["copy", "pop-close"]), once('  if (a === "sim-toggle" || a === "sim-speed")', '  if (false)')]))]),
    ("R3 F2 nolinks: eight blocks link nowhere (the reviewer's)", [(PAGE, every([wrap(b, 'h => h.replace(/<a\\b([^>]*?)\\shref="#[^"]*"([^>]*)>([\\s\\S]*?)<\\/a>/g, "<span$1$2>$3</span>")') for b in ["workers.queue", "queue", "stats", "stat", "event", "tickets", "guess", "worker"]]))]),
    ("R3 F2 nosim: no block moves (the reviewer's)", [(PAGE, once(KIT_TICK, "    tick(ms) { clock += ms; return []; },"))]),
    ("R3 F2 nocharts: every chart left empty (the reviewer's)", [(PAGE, once("const html = MOCK.fill(m.dataset.mockOf, el.dataset.fill, el.clientWidth, st.route);", 'const html = "";'))]),
    # round 3: the designer's own, one per finding
    ("R3 F1 approvals.actions shows a made-up walkthrough", [(PAGE, wrap("approvals.actions", 'h => \'<h1 class="w-title">d0331 made up</h1><section class="sec"><h2>What this is</h2><p>made up</p></section>\' + h'))]),
    ("R3 F2 Hide conversation does nothing", [(PAGE, wrap_act("approvals.chat", ["chat"]))]),
    ("R3 F2 Undo does nothing", [(PAGE, wrap_act("approvals.actions", ["undo"]))]),
    ("R3 F3 the tick redraws marks whole (round 2's tick)", [(PAGE, once(TICKMOCK, "function tickMock() { for (const id of MOCK.tick(500)) for (const m of marksOf(id)) redrawWhole(m); }"))]),
    ("R3 F4 Setup twice in the rail (round 2's NAV patch)", [(LIVE, once('else if (!NAV.some(x => x[0] === "setup")) NAV.push(', "else NAV.push("))]),
    ("R3 F5 charts drawn at a fixed width", [(PAGE, once("const html = MOCK.fill(m.dataset.mockOf, el.dataset.fill, el.clientWidth, st.route);", "const html = MOCK.fill(m.dataset.mockOf, el.dataset.fill, 640, st.route);"))]),
    ("R3 F5 the narrow window ignored", [(PAGE, once("const narrowNow = () => ({", "const narrowNow = () => ({ chat: false, queue: false }), _nn = () => ({"))]),
    ("R3 F6 Pause and speed per block (round 2's)", [(PAGE, every([once('  if (a === "sim-toggle" || a === "sim-speed")', '  if (false)'), once("  simSync: $w => (ctx => { if ($w.sim) { $w.sim.paused = ctx.paused; $w.sim.speed = ctx.speed; } }),", "  simSync: $w => (ctx => {}),")]))]),
    ("R3 F6 a send-back is not told to the other simulations", [(PAGE, lambda s: s.replace("$w.submitSendBack(); $w.sentBack();", "$w.submitSendBack();"))]),
    ("R3 F6 a takeover is not told to the other simulations", [(PAGE, once('if (name === "yes-takeover") $w.tell(', 'if (false) $w.tell('))]),
    ("R3 F9 the worker's mark wraps its fixed panel", [(PAGE, once('aria-label="Worker detail" data-mark="self">', 'aria-label="Worker detail">'))]),
    ("R3 ruling: one world for every block (shared data)", [(PAGE, once("const world = () => {\n  const w = {};", "const world = () => {\n  if (world.one) return world.one;\n  const w = world.one = {};"))]),
    ("R3 ruling: a part keeps state in its closure", [(PAGE, every([once("\nconst KIT = Object.freeze({\n", "\nconst KIT = Object.freeze({\n  zzN: (() => { let n = 0; return $w => () => ++n; })(),\n"), lambda s: re.sub(r'(<script data-mock="stats">[\s\S]*?)return \{ render: view,', lambda m: m.group(1) + 'return { render: x => view(x) + "<i>" + $w.zzN() + "</i>",', s, count=1)]))]),
    ("R3 ruling: a kit part no block uses is left behind", [(PAGE, once("\nconst KIT = Object.freeze({\n", "\nconst KIT = Object.freeze({\n  zzOld: $w => 1,\n"))]),
    ("R3 ruling: the kit's table of parts is not frozen", [(PAGE, once("\nconst KIT = Object.freeze({\n", "\nconst KIT = ({\n"))]),
    ("F5 a missing file is skipped, not failed", [(GATE, once('  for f in "${APP_NODE[@]}"; do [[ -f $f ]] || { echo "missing $f: the app page\'s node checks need all five"; rc=1; }; done\n', ""))]),
]


def one(v):
    name, edits = v
    tmp = tempfile.mkdtemp(prefix="f0578-e11-")
    try:
        shutil.copytree(os.path.join(P, "z-nile"), os.path.join(tmp, "z-nile"), symlinks=True)
        os.symlink(os.path.realpath(os.path.join(P, ".trackers")), os.path.join(tmp, ".trackers"))  # the real tracker, read only
        for rel, fn in edits:
            p = os.path.join(tmp, rel)
            if os.path.islink(p):
                t = os.path.realpath(p); os.unlink(p); shutil.copy(t, p)
            s = open(p).read(); t = fn(s)
            assert t != s, name + ": the variant changed nothing in " + rel
            open(p, "w").write(t)
        env = dict(os.environ, ZN_APP_DIR=os.path.join(tmp, "z-nile", "app"))
        r = subprocess.run(["node", "--test", "--test-reporter=tap", "--test-skip-pattern=^AC13:"] + TESTS, env=env, capture_output=True, text=True, timeout=900)
        bad = set(re.findall(r"^not ok \d+ - (AC\d+)", r.stdout, re.M))
        good = set(re.findall(r"^ok \d+ - (AC\d+)(?!.*# SKIP)", r.stdout, re.M))
        r13 = subprocess.run(["node", "--test", "--test-reporter=spec", "--test-name-pattern=^AC13:", TESTS[2]], env=env, capture_output=True, text=True, timeout=600)
        out13 = r13.stdout + r13.stderr
        note = ""
        if r13.returncode == 0:
            good.add("AC13")
        elif "--plan lists the app page" in out13:
            good.add("AC13"); note = " (AC13 up to --plan, which needs the repository)"
        else:
            bad.add("AC13")
            m = re.search(r"AssertionError[^:]*: ([^\n]*)", out13)
            note = " (AC13: " + (m.group(1)[:80] if m else "?") + ")"
        k = lambda x: int(x[2:])
        return "%-74s fail: %s | pass: %s%s" % (name, " ".join(sorted(bad, key=k)) or "none", " ".join(sorted(good, key=k)), note)
    except Exception as e:
        return "%-74s ERROR %s" % (name, e)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


todo = [v for v in VARIANTS if any(o in v[0] for o in ONLY.split("|"))]
with ThreadPoolExecutor(max_workers=2) as ex:
    for line in ex.map(one, todo):
        print(line, flush=True)
