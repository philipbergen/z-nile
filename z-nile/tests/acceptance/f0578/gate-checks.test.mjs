// f0578 AC8, AC9, AC12 and AC13: the gate's checks of the app (z-nile/tests/tooling/app-surfaces.node.js), the zz-arch rule for
// UI tickets, the mark's colours, and the gate stage that runs the app's node checks whatever c0581 does to the Luau specs. Run: ZN_APP_DIR=<z-nile/app> node --test
// gate-checks.test.mjs. Every changed copy of the app and every fake tracker lives in a fresh folder under the system's
// temporary directory, removed at the end; the repository is only read.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync, spawn } from "node:child_process";
import { appDir, loadPage } from "./page-harness.mjs";

const APP = appDir();
const HOME = path.resolve(APP, "..");
const ROOT = path.resolve(HOME, "..");
const TOOL = path.join(HOME, "tests", "tooling", "app-surfaces.node.js");

const run = (app, root) => {
  const r = spawnSync(process.execPath, [TOOL, app, root], { encoding: "utf8", timeout: 60000 });
  return { code: r.status, out: (r.stdout || "") + (r.stderr || "") };
};
/** The same run, not waited for, so the broken copies are checked four at a time. */
const runLater = (app, root) => new Promise(done => {
  const c = spawn(process.execPath, [TOOL, app, root]);
  let out = "";
  c.stdout.on("data", d => { out += d; }); c.stderr.on("data", d => { out += d; });
  const t = setTimeout(() => c.kill(), 60000);
  c.on("close", code => { clearTimeout(t); done({ code, out }); });
});
const inFours = async jobs => { const out = []; let i = 0; await Promise.all([0, 1, 2, 3].map(async () => { while (i < jobs.length) { const k = i++; out[k] = await jobs[k](); } })); return out; };
const scratch = () => fs.mkdtempSync(path.join(os.tmpdir(), "f0578-gate-"));
const copyApp = (dir, edit) => {
  const app = path.join(dir, "app");
  fs.mkdirSync(app);
  let page = fs.readFileSync(path.join(APP, "index.html"), "utf8");
  let live = fs.readFileSync(path.join(APP, "live.js"), "utf8");
  if (edit) ({ page, live } = edit({ page, live }));
  fs.writeFileSync(path.join(app, "index.html"), page);
  fs.writeFileSync(path.join(app, "live.js"), live);
  return app;
};
/** Every ticket the page's own registry names as an owner: a fake tracker holds them all, whichever tickets have added surfaces since f0578. */
const REG0 = loadPage({ protocol: "file:" }).json("SURFACES") || [];
const OWNERS = Array.from(new Set(REG0.map(s => s.owner).filter(Boolean)));
/** A fake tracker: every owner the registry names is in the backlog, except those named done or active. */
const fakeRoot = (dir, done, active) => {
  const root = path.join(dir, "root"), issues = path.join(root, ".trackers", "z-nile", "issues");
  fs.mkdirSync(path.join(issues, "done"), { recursive: true });
  fs.mkdirSync(path.join(issues, "active"), { recursive: true });
  for (const id of OWNERS) fs.mkdirSync(path.join(issues, (done || []).includes(id) ? "done" : (active || []).includes(id) ? "active" : "", id), { recursive: true });
  return root;
};
/** Escape a string for a RegExp literal. */
const escRe = s => s.replace(/[.*+?^$()|[\]\\]/g, "\\$&");
/** Match the owner field of a specific surface row in SURFACES. */
const ownerRe = (id, owner) => new RegExp("(\\{\\s*id:\\s*\"" + escRe(id) + "\",[^\\n]*?owner:\\s*)([\"'])" + escRe(owner) + "\\2");
/** The text between a block's opening call and the next block or the shell. */
const dropBlock = (page, id) => page.replace(new RegExp('<script data-mock="' + id.replace(/\./g, "\\.") + '">[\\s\\S]*?</script>\\n?'), "");
/** The page without the named parts of the kit's KIT table (each part starts a line "  <name>: $w => "). */
const dropParts = (page, names) => {
  const a = page.indexOf("\nconst KIT = Object.freeze({\n"), b = page.indexOf("\n});", a);
  const parts = page.slice(a, b).split(/\n(?=  [A-Za-z_$][\w$]*: \$w => )/);
  return page.slice(0, a) + parts.filter(t => !names.includes(t.trim().split(":")[0])).join("\n") + page.slice(b);
};
const strip = t => t.split("\n").map(l => l.replace(/(^|\s)#.*$/, "")).join("\n");
const once = (s, a, b) => { const n = typeof a === "string" ? s.split(a).length - 1 : (s.match(new RegExp(a.source, "g")) || []).length; assert.equal(n, 1, "the page has exactly one " + a); return s.replace(a, b); };
/** A block's script, by the tag the design gives it. */
const blockRe = id => new RegExp('(<script data-mock="' + id.replace(/\./g, "\\.") + '">)([\\s\\S]*?)(</script>)');

test("AC8: the gate's app check passes on the app and fails, naming the rule and the surface, on each broken copy", async () => {
  assert.ok(fs.existsSync(TOOL), "z-nile/tests/tooling/app-surfaces.node.js exists");
  const ok = run(APP, ROOT);
  assert.equal(ok.code, 0, "the check passes on the app against the real tracker:\n" + ok.out);
  const dir = scratch();
  try {
    const a = path.join(dir, "a");
    fs.mkdirSync(a);
    const base = run(copyApp(a), fakeRoot(a));
    assert.equal(base.code, 0, "a copy passes against a tracker with nothing done:\n" + base.out);
    const page0 = fs.readFileSync(path.join(APP, "index.html"), "utf8");
    const blockIds0 = [...page0.matchAll(/<script data-mock="([^"]+)">/g)].map(m => m[1]);
    const mockOwned = REG0.find(s => s.id === "stats" && blockIds0.includes("stats") && s.owner) || REG0.find(s => blockIds0.includes(s.id) && s.owner);
    const liveRow0 = REG0.find(s => s.id === "themes" && !blockIds0.includes("themes")) || REG0.find(s => !blockIds0.includes(s.id));
    const hasLegacy12 = blockIds0.includes("stats") && blockIds0.includes("workers.queue") && REG0.some(s => s.id === "themes") && REG0.some(s => s.id === "coverage") && page0.includes("\nsetInterval(tickMock, 500);") && page0.includes("const NAV = ");
    const b = path.join(dir, "b");
    fs.mkdirSync(b);
    const act = run(copyApp(b), fakeRoot(b, [], OWNERS.slice(0, 2)));
    assert.equal(act.code, 0, "a copy passes when owners are in issues/active/ (an owner being built is a ticket):\n" + act.out);
    const reg = (id, spec) => "\n;LiveApp.result.register(" + JSON.stringify(id) + ", " + spec + ");\n";
    const pgBody = html => "{ paint() { ensurePage(\"x\"); document.getElementById(\"pg-body\").innerHTML = " + JSON.stringify(html) + "; }, fetch() {}, err: () => null }";
    const shellEnd = (a, code) => ({ page: once(a.page, /<script src="live\.js">/, '<script id="shell-extra">' + code + "</script>\n<script src=\"live.js\">"), live: a.live });
    const inShell = (a, code) => ({ page: once(a.page, "\nsetInterval(tickMock, 500);", "\nsetInterval(tickMock, 500);\n" + code), live: a.live });
    const swapTok = (page, theme, name, val) => { const re = theme === "light" ? /:root\{[^}]*\}/ : /\[data-theme="dark"\]\{[^}]*\}/, blk = re.exec(page)[0]; return page.replace(blk, blk.replace(new RegExp(escRe(name) + ":#[0-9a-fA-F]{6}"), val === null ? "" : name + ":" + val)); };
    const cases = [
      ...(mockOwned ? [
        ["done-owner " + mockOwned.id, a => a, [mockOwned.owner]],
        ["owner " + mockOwned.id, a => ({ page: once(a.page, ownerRe(mockOwned.id, mockOwned.owner), '$1"f9999"'), live: a.live })],
        ["block-shape " + mockOwned.id, a => ({ page: a.page.replace(blockRe(mockOwned.id), (m, o, body, c) => o + body + '\nMOCK.block(' + JSON.stringify(mockOwned.id) + ', () => ({ render: () => "" }));' + c), live: a.live })],
        ["isolated " + mockOwned.id, a => ({ page: a.page.replace(blockRe(mockOwned.id), (m, o, body, c) => o + body.trim().replace(new RegExp('^MOCK\\.block\\("' + escRe(mockOwned.id) + '", \\(\\) => \\{'), 'MOCK.block(' + JSON.stringify(mockOwned.id) + ', () => { const B = (() => {').replace(/\}\);$/, '})(); return { render: x => B.render(x) + (typeof document === "undefined" ? "" : document.title), tick: B.tick, act: B.act, hear: B.hear }; });') + c), live: a.live })],
      ] : []),
      ...(liveRow0 ? [
        ["live-block " + liveRow0.id, a => ({ page: once(a.page, /<script[^>]*\bid="shell"/, m => '<script data-mock="' + liveRow0.id + '">MOCK.block(' + JSON.stringify(liveRow0.id) + ', () => ({ render: () => "<p>old</p>" }));</script>\n' + m), live: a.live })],
      ] : []),
      ["neither ghost", a => ({ page: once(a.page, "\nconst SURFACES = [", '\nconst SURFACES = [{ id: "ghost", title: "Ghost", where: "nowhere", route: "#/ghost", owner: null },'), live: a.live })],
      ["unknown ghost", a => ({ page: once(a.page, /<script[^>]*\bid="shell"/, m => '<script data-mock="ghost">MOCK.block("ghost", () => { return { render: () => "<p>ghost</p>" }; });</script>\n' + m), live: a.live })],
      ["unknown spectre", a => ({ page: a.page, live: a.live + reg("spectre", pgBody("<p>s</p>")) })],
      ["esc", a => ({ page: once(a.page, 'const esc = s => String(s == null ? "" : s)', 'const esc = s =>\n  String(s == null ? "" : s)'), live: a.live })],
      ["tokens --bg", a => ({ page: a.page.replace(/--bg:#[0-9a-fA-F]{6}/, "--bg:#fff"), live: a.live })],
      ["tokens --bg", a => { const i = a.page.indexOf('[data-theme="dark"]{'); return { page: a.page.slice(0, i) + a.page.slice(i).replace(/--bg:#[0-9a-fA-F]{6}/, "--bg:#000"), live: a.live }; }],
      ["tokens :root", a => ({ page: once(a.page, ":root{", ":root {"), live: a.live })],
      ["colours --mock on --mock-bg", a => ({ page: swapTok(a.page, "light", "--mock", "#7fb8c9"), live: a.live })],
      ["colours --mock-bg", a => ({ page: swapTok(a.page, "light", "--mock-bg", "#eee0fb"), live: a.live })],
      ["colours --mock", a => ({ page: swapTok(a.page, "dark", "--mock", null), live: a.live })],
      ["kit WORLD", a => ({ page: once(a.page, "\nconst MOCK = ", "\nconst WORLD = { feed: [] };\nconst MOCK = "), live: a.live })],
      ["kit-state KIT", a => ({ page: once(a.page, "\nconst KIT = Object.freeze({\n", "\nconst KIT = ({\n"), live: a.live })],
      ["kit-state zzShared", a => ({ page: once(a.page, "\nconst KIT = Object.freeze({\n", "\nconst KIT = Object.freeze({\n  zzShared: { n: 0 },\n"), live: a.live })],
      ["unused-kit zzUnused", a => ({ page: once(a.page, "\nconst KIT = Object.freeze({\n", "\nconst KIT = Object.freeze({\n  zzUnused: $w => 1,\n"), live: a.live })],
      ["unmarked", a => ({ page: a.page.split('data-mock-of="').join('data-mock-off="'), live: a.live })],
      ["script", a => shellEnd(a, "var extra = 1;")],
      ...(hasLegacy12 ? [
        ["live-mark coverage", a => ({ page: a.page, live: a.live + reg("coverage", pgBody('<section class="mock-mark" data-mock-of="coverage" data-owner="f0578">x</section>')) })],
        ["live-mark stats", a => ({ page: dropBlock(a.page, "stats"), live: a.live + reg("stats", "{ paint() { ensurePage(\"stats\"); document.getElementById(\"pg-body\").innerHTML = MOCK.render(\"stats\", st.route).replace(\"data-not-live\", \"data-mock-of\"); }, fetch() {}, err: () => null }") })],
        ["live-mark workers.queue", a => ({ page: dropBlock(a.page, "workers.queue"), live: a.live + reg("workers.queue", '{ part: () => \'<section class="mock-mark" data-mock-of="workers.queue" data-owner="f0566">q</section>\' }') })],
        ["isolated workers.queue", a => ({ page: a.page.replace(/(<script id="kit">[\s\S]*?)(<\/script>)/, (m, k, c) => k + '\n{ const W = { n: 0 }, b = MOCK.block, t = MOCK.tick; MOCK.block = (id, f) => b(id, () => { const B = f(); return Object.assign({}, B, { render: x => B.render(Object.assign({}, x, { world: W })) }); }); MOCK.tick = ms => { W.n++; return t(ms); }; }\n' + c).replace(blockRe("workers.queue"), (m, o, body, c) => o + body.trim().replace(/^MOCK\.block\("workers\.queue", \(\) => \{/, 'MOCK.block("workers.queue", () => { const B = (() => {').replace(/\}\);$/, '})(); return { render: x => B.render(x) + x.world.n, tick: B.tick, act: B.act, hear: B.hear }; });') + c), live: a.live })],
        ["unused-kit statsHtml", a => ({ page: dropBlock(a.page, "stats"), live: a.live + reg("stats", pgBody("<p>live stats</p>")) + "\n;renderRail();\n" })],
        ["piecemeal stats", a => inShell(a, 'const _r = MOCK.render; MOCK.render = (id, r) => _r(id, r) + (MOCK.has("stats") ? "" : "<i>x</i>");')],
        ["frozen", a => ({ page: once(a.page, "\nsetInterval(tickMock, 500);", "\n"), live: a.live })],
        ["frozen stats", a => ({ page: once(a.page, "setInterval(tickMock, 500)", "setInterval(() => MOCK.tick(500), 500)"), live: a.live })],
        ["tag themes", a => ({ page: a.page, live: a.live + '\n;Object.defineProperty(document.getElementById("mocktag"), "hidden", { get: () => false, set() {} });\n' })],
        ["rail", a => ({ page: a.page, live: a.live + "\n;liveIds = () => []; renderRail();\n" })],
        ["rail", a => ({ page: a.page, live: a.live + '\n;NAV.push(["setup", "gear", "Setup"]); renderRail();\n' })],
        ["coverage", a => ({ page: a.page, live: a.live + reg("coverage", pgBody("<p>none</p>")) })],
        ["tick ticket", a => inShell(a, 'setInterval(() => { const b = document.getElementById("pg-body"); b.innerHTML = b.innerHTML + "."; }, 500);')],
        ["fetch", a => inShell(a, 'if (location.protocol === "file:") fetch("/api/state");')],
        ["not-painted themes", a => ({ page: a.page, live: a.live + reg("themes", "{ paint() { ensurePage(\"themes\"); document.getElementById(\"pg-body\").innerHTML = MOCK.render(\"themes\", st.route); }, fetch() {}, err: () => null }") + "\n;renderView();\n" })],
      ] : []),
    ];
    // both sides of unused-kit: a block turned live and deleted leaves the parts only it used, named; deleted with them, it passes
    if (hasLegacy12) {
      const turn = a => ({ page: dropBlock(a.page, "stats"), live: a.live + reg("stats", pgBody("<p>live stats</p>")) + "\n;renderRail();\n" });
      const u = path.join(dir, "u1"); fs.mkdirSync(u);
      const r1 = await runLater(copyApp(u, turn), fakeRoot(u));
      const orphans = Array.from(r1.out.matchAll(/^FAIL unused-kit (\S+):/gm), m => m[1]);
      assert.ok(r1.code === 1 && orphans.includes("statsHtml"), "stats turned live with its block deleted: the check names the parts only it used:\n" + r1.out);
      assert.ok(r1.out.trim().split("\n").every(l => /^FAIL unused-kit /.test(l)), "and nothing else fails:\n" + r1.out);
      const v = path.join(dir, "u2"); fs.mkdirSync(v);
      const r2 = await runLater(copyApp(v, a => { const t = turn(a); return { page: dropParts(t.page, orphans), live: t.live }; }), fakeRoot(v));
      assert.equal(r2.code, 0, "with those " + orphans.length + " parts deleted too, the check passes:\n" + r2.out);
    }
    const runs = await inFours(cases.map(([want, edit, done], i) => () => { const d = path.join(dir, "c" + i); fs.mkdirSync(d); return runLater(copyApp(d, edit), fakeRoot(d, done)); }));
    cases.forEach(([want], i) => {
      const r = runs[i];
      assert.equal(r.code, 1, want + ": the check fails:\n" + r.out);
      assert.match(r.out, new RegExp("^FAIL " + want.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + "\\b", "m"), want + ": a line 'FAIL " + want + " ...' names it:\n" + r.out);
    });
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
  // tests/tooling/app-copy.spec.luau runs the tool, one case per part, in code (Luau comments stripped), and no longer the mockup
  const spec = fs.readFileSync(path.join(HOME, "tests", "tooling", "app-copy.spec.luau"), "utf8").split("\n").map(l => l.replace(/--.*$/, "")).join("\n");
  assert.match(spec, /process\.exec\(\s*"node"\s*,\s*\{[^\n]*app-surfaces\.node\.js/, "app-copy.spec.luau runs node on app-surfaces.node.js");
  for (const part of ["page", "surfaces"]) assert.match(spec, new RegExp('\\brun\\("' + part + '"\\)|"' + part + '"\\s*\\}'), "app-copy.spec.luau passes the part " + part + " to the tool");
  assert.ok(!/f0425|mockup\/index\.html/.test(spec), "app-copy.spec.luau no longer compares the page with the f0425 mockup");
  const watch = fs.readFileSync(path.join(HOME, "tests", "tooling", "app-copy.watch.txt"), "utf8").split("\n");
  for (const p of ["z-nile/app/index.html", "z-nile/app/live.js", "z-nile/tests/tooling/app-surfaces.node.js", "z-nile/tests/tooling/app-page-harness.js"]) assert.ok(watch.includes(p), "app-copy.watch.txt names " + p);
  // the cases above are not text matches: the tool's own source has no case's name and FAIL text, only rules over the registry
  const tool = fs.readFileSync(TOOL, "utf8");
  for (const id of ["stats", "themes", "ghost", "spectre", "workers.queue", "f0446", "WORLD"]) assert.ok(!tool.includes('"' + id + '"'), "app-surfaces.node.js names no surface, owner or case (" + id + "): its rules read the page's registry");
});

test("AC9: zz-arch tells a UI ticket to change the mock first and to turn its surfaces live and delete their mock blocks in the same change", () => {
  const text = fs.readFileSync(path.join(HOME, "skills", "zz-arch", "SKILL.md"), "utf8").replace(/`/g, "").replace(/\s+/g, " ");
  const want = "A UI ticket changes the in-app mock in z-nile/app/index.html first when its design differs from it, and when built it registers its surfaces live in z-nile/app/live.js and deletes their mock blocks in the same change.";
  assert.ok(text.includes(want), "zz-arch SKILL.md says: " + want);
});

const hex = /^#[0-9a-f]{6}$/;
const lum = h => { const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4))); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const hue = h => { const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255); const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn; if (!d) return [0, 0]; let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4; H *= 60; if (H < 0) H += 360; const L = (mx + mn) / 2; return [H, (d / (1 - Math.abs(2 * L - 1))) * 100]; };

test("AC12: the mark has its own colour tokens in both themes, readable on every surface colour and not purple", () => {
  const page = fs.readFileSync(path.join(APP, "index.html"), "utf8");
  for (const [name, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) {
    const m = re.exec(page);
    assert.ok(m, "the " + name + " colour block exists");
    const T = {};
    for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]+)/g)) T[t[1]] = t[2].toLowerCase();
    for (const n of ["--mock", "--mock-bg", "--bg", "--surface", "--surface-2", "--tint", "--text", "--text-2"]) assert.match(T[n] || "", hex, name + ": " + n + " is a six-digit colour");
    for (const [a, b] of [["--mock", "--mock-bg"], ["--mock", "--bg"], ["--mock", "--surface"], ["--mock", "--surface-2"], ["--mock", "--tint"], ["--text", "--mock-bg"], ["--text-2", "--mock-bg"]])
      assert.ok(ratio(T[a], T[b]) >= 4.5, name + ": " + a + " on " + b + " has contrast " + ratio(T[a], T[b]).toFixed(2) + ", at least 4.5");
    for (const n of ["--mock", "--mock-bg"]) { const [h, sat] = hue(T[n]); assert.ok(!(h >= 235 && h <= 322 && sat >= 15), name + ": " + n + " " + T[n] + " is not purple (hue " + Math.round(h) + ")"); }
  }
  assert.match(page, /\.mock-mark\{[^}]*var\(--mock\)/, "the mark is drawn in --mock");
  assert.match(page, /\.mock-label[^{]*\{[^}]*color:var\(--mock\)[^}]*background:var\(--mock-bg\)/, "the mark's label is --mock on --mock-bg");
});

test("AC13: the gate runs the app's node checks in a stage of its own whenever z-nile is picked, so they hold when the Luau specs are suspended", () => {
  const gate = strip(fs.readFileSync(path.join(HOME, "check.sh"), "utf8"));
  const from = gate.indexOf("\nAPP_NODE=("), wantAt = gate.indexOf("\napp_page_wanted() {", from);
  assert.ok(from >= 0 && wantAt > from, "z-nile/check.sh defines APP_NODE, app_page and app_page_wanted as the design gives them");
  const defs = gate.slice(from + 1, gate.indexOf("\n}\n", wantAt) + 3);
  const at = gate.indexOf('par_start "app page (node)"');
  const ifAt = gate.lastIndexOf("\nif ", at);
  assert.ok(at > 0 && ifAt > 0, "z-nile/check.sh starts the stage with par_start \"app page (node)\" inside an if");
  const cond = gate.slice(ifAt + 1, gate.indexOf("\n", ifAt + 1));
  const block = defs + gate.slice(ifAt + 1, gate.indexOf("\nfi\n", at) + 4);
  assert.match(cond, /\[\[ \$mode == full \]\] \|\| picked z-nile/, "the stage runs in a full gate and whenever z-nile is picked: " + cond);
  assert.match(cond, /app_page_wanted/, "and when the home wants it: " + cond);
  assert.ok(!/luau_specs/.test(block), "the stage does not depend on the Luau specs' setting (c0581)");
  const FIVE = ["tests/tooling/app-surfaces.node.js", "tests/tooling/app-live.node.js", "tests/tooling/app-links.node.js", "tests/tooling/app-md.node.js", "tests/acceptance/f0483/setup-ui.node.js"];
  for (const f of FIVE) assert.ok(block.includes("z-nile/" + f), "the stage names z-nile/" + f);
  // the stage run as the gate runs it (par_start runs its function inside an if, so a failure that is not returned is lost)
  const dir = scratch();
  try {
    const home = (name, edit) => {
      const t = path.join(dir, name), z = path.join(t, "z-nile");
      fs.mkdirSync(z, { recursive: true });
      copyApp(z, edit);
      for (const f of FIVE.concat(["tests/tooling/app-page-harness.js"])) { fs.mkdirSync(path.dirname(path.join(z, f)), { recursive: true }); fs.copyFileSync(path.join(HOME, f), path.join(z, f)); }
      fs.cpSync(path.join(HOME, "tests", "fixtures"), path.join(z, "tests", "fixtures"), { recursive: true });
      const issues = path.join(t, ".trackers", "z-nile", "issues");
      for (const id of OWNERS) fs.mkdirSync(path.join(issues, id), { recursive: true });
      fs.mkdirSync(path.join(issues, "done"), { recursive: true });
      return t;
    };
    const stage = t => { const r = spawnSync("bash", ["-c", 'source "$1" || exit 9; cd "$2" || exit 9; mode=full; picked() { [[ $1 == z-nile ]]; }\n' + block + "\npar_wait", "stage", path.join(HOME, "lib", "par.sh"), t], { encoding: "utf8", timeout: 180000 }); return { code: r.status, out: (r.stdout || "") + (r.stderr || "") }; };
    const ok = stage(home("ok"));
    assert.equal(ok.code, 0, "the stage passes on the app as it is:\n" + ok.out);
    assert.match(ok.out, /== app page \(node\) \([\d.]+s\)/, "the gate reports the stage, passed:\n" + ok.out);
    const ownedRow = REG0.find(s => s.id === "stats" && s.owner) || REG0.find(s => s.owner);
    assert.ok(ownedRow, "SURFACES holds at least one owned surface");
    const first = stage(home("first", a => ({ page: once(a.page, ownerRe(ownedRow.id, ownedRow.owner), '$1"f9999"'), live: a.live })));
    assert.notEqual(first.code, 0, "the stage fails when its first run fails and the others pass:\n" + first.out);
    assert.match(first.out, /app page \(node\) \([\d.]+s, FAILED\)/, "the gate reports the stage failed");
    assert.match(first.out, new RegExp("^FAIL owner " + escRe(ownedRow.id) + "\\b", "m"), "and shows the check's line");
    const tl = home("last");
    fs.writeFileSync(path.join(tl, "z-nile", FIVE[4]), "process.exit(3);\n");
    assert.notEqual(stage(tl).code, 0, "the stage fails when only its last run fails");
    const one = home("one");
    fs.rmSync(path.join(one, "z-nile", FIVE[0]));
    const r1 = stage(one);
    assert.notEqual(r1.code, 0, "with one of the five files missing the stage still runs, and fails:\n" + r1.out);
    assert.ok(r1.out.includes("z-nile/" + FIVE[0]), "and names the missing file");
    const none = home("none");
    for (const f of FIVE) fs.rmSync(path.join(none, "z-nile", f));
    const r0 = stage(none);
    assert.ok(r0.code === 0 && !/app page \(node\)/.test(r0.out), "a home without any of the five (a fixture copy of the tooling) has no such stage:\n" + r0.out);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
  // the stage is in the full plan the gate prints, and is narrowed out of an affected plan when clean
  const plan = spawnSync("bash", [path.join(HOME, "check.sh"), "--full", "--plan"], { cwd: ROOT, encoding: "utf8", timeout: 60000 });
  assert.ok(/app page \(node\)/.test((plan.stdout || "") + (plan.stderr || "")), "./z-nile/check.sh --full --plan lists the app page (node) stage:\n" + plan.stdout + plan.stderr);
  const cleanDir = scratch();
  try {
    const cleanRepo = path.join(cleanDir, "repo");
    fs.mkdirSync(path.join(cleanRepo, "z-nile"), { recursive: true });
    for (const rel of [
      "z-nile/check.sh", "z-nile/affected.luau", "z-nile/roots.luau", "z-nile/settings.luau",
      "z-nile/lib/par.sh", "z-nile/lib/fence.sh", "z-nile/lib/goenv.sh", "z-nile/lib/changed.luau",
      "z-nile/lib/bounded.pl", "z-nile/lib/cpu.sh", "z-nile/lib/measure.pl",
      "z-nile/lib/context.luau", "z-nile/lib/graph.luau", "z-nile/lib/select.luau", "z-nile/lib/watch.luau",
      "z-nile/lib/sh.luau", "z-nile/lib/settings.luau", "z-nile/engine/projects.luau",
      "z-nile/engine/stack.luau", "z-nile/engine/status.luau", "z-nile/engine/store.luau",
    ]) {
      const dst = path.join(cleanRepo, rel);
      fs.mkdirSync(path.dirname(dst), { recursive: true });
      fs.copyFileSync(path.join(ROOT, rel), dst);
    }
    fs.writeFileSync(path.join(cleanRepo, "z-nile/projects.toml"), '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n');
    fs.mkdirSync(path.join(cleanRepo, ".trackers/z-nile/issues"), { recursive: true });
    fs.writeFileSync(path.join(cleanRepo, ".trackers/z-nile/issues/.gitkeep"), "");
    copyApp(path.join(cleanRepo, "z-nile"));
    for (const f of ["tests/tooling/app-surfaces.node.js", "tests/tooling/app-live.node.js", "tests/tooling/app-links.node.js", "tests/tooling/app-md.node.js", "tests/acceptance/f0483/setup-ui.node.js", "tests/tooling/app-page-harness.js"]) {
      const dst = path.join(cleanRepo, "z-nile", f);
      fs.mkdirSync(path.dirname(dst), { recursive: true });
      fs.copyFileSync(path.join(HOME, f), dst);
    }
    fs.writeFileSync(path.join(cleanRepo, "z-nile/other.luau"), "--!strict\nreturn 1\n");
    for (const args of [
      ["init", "-q", "-b", "main"],
      ["config", "user.name", "f0578"],
      ["config", "user.email", "f0578@example.invalid"],
      ["add", "-A"],
      ["commit", "-q", "-m", "seed"],
    ]) {
      const g = spawnSync("git", args, { cwd: cleanRepo, encoding: "utf8" });
      assert.equal(g.status, 0, "git setup failed: " + g.stderr);
    }
    fs.writeFileSync(path.join(cleanRepo, "z-nile/other.luau"), "--!strict\nreturn 2\n");
    const affPlan = spawnSync("bash", ["z-nile/check.sh", "--affected", "--plan"], { cwd: cleanRepo, encoding: "utf8", timeout: 60000 });
    assert.equal(affPlan.status, 0, "./z-nile/check.sh --affected --plan failed:\n" + affPlan.stdout + affPlan.stderr);
    assert.ok(!/app page \(node\)/.test((affPlan.stdout || "") + (affPlan.stderr || "")), "./z-nile/check.sh --affected --plan omits app page (node) when clean:\n" + affPlan.stdout + affPlan.stderr);
  } finally {
    fs.rmSync(cleanDir, { recursive: true, force: true });
  }
});
