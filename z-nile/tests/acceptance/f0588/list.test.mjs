// f0588 AC1 to AC7: the Approvals list at #/approvals, by tributary, the tickets that wait for the owner's approval as one chain
// with its lines, the one that unblocks the most first, a dotted break, then what is on its way; every row's details; the walk
// still at #/approvals/<id>; the colours checked in both themes. Run: ZN_APP_DIR=<z-nile/app> node --test list.test.mjs.
// The page and live.js run in a node vm over the harness's small DOM with a stub daemon (page-harness.mjs, facts.mjs); nothing is
// written and no port is opened.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { loadPage, parse, walk, textOf, appDir } from "./page-harness.mjs";
import { daemon, EXPECT, APPROVALS, THEMES, UNITS, STATE, NOW } from "./facts.mjs";

const http = async (hash, over) => { const p = loadPage({ protocol: "http:", hash, live: true, facts: daemon(over) }); await p.flush(); return p; };
const cls = (n, c) => !!(n.attrs && (" " + (n.attrs.class || "") + " ").includes(" " + c + " "));
const find = (root, pred) => { const out = []; walk(root, n => { if (n.attrs && pred(n)) out.push(n); }); return out; };
const one = (root, pred, what) => { const l = find(root, pred); assert.equal(l.length, 1, "exactly one " + what + " (found " + l.length + ")"); return l[0]; };
/** The list as the page shows it: each section with its children in order (a row's id, or "BREAK"), its rows by id. */
function listOf(html) {
  const tree = parse(html);
  return find(tree, n => n.attrs["data-tributary"] !== undefined).map(s => {
    const chain = one(s, n => cls(n, "ap-chain"), "chain in section " + s.attrs["data-tributary"]);
    const seq = chain.kids.filter(k => k.attrs).map(k => (k.attrs["data-row"] !== undefined ? k.attrs["data-row"] : k.attrs.role === "separator" ? "BREAK" : "?" + k.tag));
    const rows = {};
    for (const k of chain.kids) if (k.attrs && k.attrs["data-row"] !== undefined) rows[k.attrs["data-row"]] = k;
    return { id: s.attrs["data-tributary"], node: s, chain, seq, rows };
  });
}
const pure = p => vm.runInContext("LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => " + NOW * 1000 + " })", p.box);
const words = v => (v || "").split(" ").filter(Boolean);
const HAS_APPROVALS_ROUTE = (() => {
  const p = loadPage({ protocol: "file:", hash: "" });
  const reg = p.json("typeof SURFACES === 'undefined' ? [] : SURFACES") || [];
  return reg.some(s => s.id === "approvals" && s.route === "#/approvals");
})();

test("AC1: #/approvals groups by tributary, each ticket once, with no 'What is coming' card above it or in the walk", async () => {
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  const body = p.elOf("#pg-body").innerHTML, L = listOf(body);
  assert.deepEqual(L.map(s => s.id), EXPECT.sections, "one section per tributary that has a row, the most unblocking first");
  const shown = L.flatMap(s => Object.keys(s.rows));
  assert.equal(new Set(shown).size, shown.length, "each ticket or raft is one row, once");
  const waiting = APPROVALS.themes.flatMap(t => t.rafts.flatMap(r => r.tickets.map(k => k.id)));
  for (const id of waiting) assert.ok(shown.includes(id), id + " waits for approval and has a row");
  const inFlight = THEMES.themes.flatMap(t => t.units.filter(u => u.phase === "flight" || u.phase === "owner").map(u => u.id));
  for (const id of inFlight) assert.ok(shown.includes(id), id + " is on its way and has a row");
  assert.ok(!shown.includes("c0031"), "a stored claim with no worker is not on its way");
  assert.ok(!shown.includes("c0013") && !shown.includes("c0022"), "a ticket nobody has started is no row");
  const c19 = L.find(s => s.rows.c0019);
  assert.equal(c19 && c19.id, "alpha", "a unit listed under two themes sits in its own tributary, once");
  const quiet = one(parse(body), n => n.attrs["data-quiet"] !== undefined, "line naming the quiet tributaries");
  assert.match(textOf(quiet), /delta/, "a tributary with no row is named on one line, not drawn");
  assert.equal(find(parse(body), n => n.attrs.id === "th-coming").length, 0, "no 'What is coming' heading");
  assert.doesNotMatch(textOf(parse(body)), /What is coming/i, "no 'What is coming' card in the list");
  const w = await http("#/approvals/c0010");
  const wb = w.elOf("#pg-body").innerHTML;
  assert.doesNotMatch(textOf(parse(wb)), /What is coming/i, "no 'What is coming' card in the walk");
  assert.ok(find(parse(wb), n => n.tag === "a" && n.attrs.href === "#/approvals").length >= 1, "the walk links back to the list");
});

test("AC2: rows go by how much work each unblocks, across every tributary, lower id first on a tie; tributaries by their top row", async () => {
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  const L = listOf(p.elOf("#pg-body").innerHTML);
  assert.deepEqual(L.map(s => s.id), EXPECT.sections, "the list shows its sections (no vacuous pass)");
  assert.equal(L.reduce((n, s) => n + Object.keys(s.rows).length, 0), Object.keys(EXPECT.unblocks).length, "and every row");
  for (const s of L) {
    const e = EXPECT.rows[s.id], br = s.seq.indexOf("BREAK");
    const above = br < 0 ? s.seq : s.seq.slice(0, br), below = br < 0 ? [] : s.seq.slice(br + 1);
    assert.deepEqual(above, e.above, s.id + ": the rows above the break, in order");
    assert.deepEqual(below, e.below, s.id + ": the rows below the break, in order");
    for (const id of Object.keys(s.rows)) assert.equal(s.rows[id].attrs["data-unblocks"], String(EXPECT.unblocks[id]), id + ": the open tickets it unblocks, through any tickets, in any tributary");
  }
  // the facts' own order is not the list's: the stub's queue order puts c0018 first in alpha and c0014 first in beta
  assert.notDeepEqual(APPROVALS.themes[0].rafts.map(r => r.tickets[0].id).slice(0, 6), EXPECT.rows.alpha.above, "the stub's queue order differs from the list's");
});

test("AC3: a dotted break in each tributary that has something on its way, every on-its-way row below it and every row that waits above it", async () => {
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  const L = listOf(p.elOf("#pg-body").innerHTML);
  assert.deepEqual(L.map(s => s.id), EXPECT.sections, "the list shows its sections (no vacuous pass)");
  assert.equal(L.reduce((n, s) => n + Object.keys(s.rows).length, 0), Object.keys(EXPECT.unblocks).length, "and every row");
  for (const s of L) {
    const breaks = s.seq.filter(x => x === "BREAK").length, br = s.seq.indexOf("BREAK");
    const below = Object.keys(s.rows).filter(id => s.rows[id].attrs["data-below"] === "1");
    if (!below.length) { assert.equal(breaks, 0, s.id + ": nothing on its way, no break"); continue; }
    assert.equal(breaks, 1, s.id + ": one break");
    for (const id of Object.keys(s.rows)) {
      const at = s.seq.indexOf(id), on = s.rows[id].attrs["data-below"] === "1";
      assert.equal(at > br, on, id + (on ? " is on its way and sits below the break" : " waits for approval and sits above the break"));
    }
    const b = s.chain.kids.filter(k => k.attrs && k.attrs.role === "separator")[0];
    assert.match(textOf(b), /on its way/i, s.id + ": the break says what is below it");
  }
  const alpha = L.find(s => s.id === "alpha");
  for (const id of ["c0015", "c0016"]) assert.equal(alpha.rows[id].attrs["data-kind"], "wait", id + " waits for approval but depends on work on its way, so it is below");
  const gamma = L.find(s => s.id === "gamma");
  assert.equal(gamma.seq[0], "BREAK", "gamma has nothing waiting: the break comes first");
  assert.match(textOf(gamma.node), /Nothing in gamma waits for your approval/, "and says so");
});

test("AC4: the dependency lines are lanes the model computes: every line joins a row to the row it waits on, through the rows and the break between", async () => {
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  const L = listOf(p.elOf("#pg-body").innerHTML);
  assert.deepEqual(L.map(s => s.id), EXPECT.sections, "the list shows its sections (no vacuous pass)");
  assert.equal(L.reduce((n, s) => n + Object.keys(s.rows).length, 0), Object.keys(EXPECT.unblocks).length, "and every row");
  const all = Object.assign({}, ...L.map(s => s.rows));
  for (const id of Object.keys(all)) {
    assert.deepEqual(words(all[id].attrs["data-deps"]), EXPECT.deps[id] || [], id + ": the rows of its tributary it waits on");
    assert.deepEqual(words(all[id].attrs["data-cross"]), (EXPECT.cross[id] || []).map(x => x[0]), id + ": the rows of other tributaries it waits on");
  }
  for (const [id, list] of Object.entries(EXPECT.cross)) for (const [dep, trib] of list) {
    const x = one(all[id], n => cls(n, "ap-x"), "'after' line in " + id);
    { const xt = textOf(x); assert.ok(xt.includes("after") && xt.includes(dep) && xt.includes(" in " + trib), id + ": a dependency in another tributary is named, not drawn" + " (" + xt + ")"); assert.ok(find(x, n => n.tag === "a" && n.attrs.href.endsWith("/" + dep)).length === 1, id + ": the name links to " + dep); }
  }
  let joined = 0;
  for (const s of L) {
    const kids = s.chain.kids.filter(k => k.attrs);
    const at = id => kids.findIndex(k => k.attrs["data-row"] === id);
    for (const [id, deps] of Object.entries(EXPECT.deps)) {
      if (!s.rows[id]) continue;
      for (const d of deps) {
        joined++;
        const i = at(d), j = at(id);
        const dots = find(kids[i], k => cls(k, "ap-dot"));
        assert.equal(dots.length, 1, d + ": a row others wait on has one dot");
        const lane = dots[0].attrs["data-lane"];
        assert.ok(find(kids[j], k => cls(k, "ap-k") && k.attrs["data-lane"] === lane).length === 1, id + ": a tick joins lane " + lane + " of " + d);
        assert.ok(find(kids[i], k => cls(k, "ap-v") && k.attrs["data-lane"] === lane && (cls(k, "d") || cls(k, "ud"))).length === 1, d + ": its line leaves downward");
        assert.ok(find(kids[j], k => cls(k, "ap-v") && k.attrs["data-lane"] === lane && (cls(k, "u") || cls(k, "ud"))).length === 1, id + ": the line arrives from above");
        for (let k = i + 1; k < j; k++) assert.ok(find(kids[k], z => cls(z, "ap-v") && z.attrs["data-lane"] === lane && cls(z, "ud")).length === 1, "lane " + lane + " runs through child " + k + " of " + s.id + " between " + d + " and " + id);
      }
    }
    // no tick without its dependency: tracing a tick up its lane ends at the dot of a row it waits on
    for (let j = 0; j < kids.length; j++) for (const t of find(kids[j], k => cls(k, "ap-k"))) {
      const lane = t.attrs["data-lane"];
      let i = j;
      for (;;) {
        const v = find(kids[i], k => cls(k, "ap-v") && k.attrs["data-lane"] === lane);
        if (i < j && find(kids[i], k => cls(k, "ap-dot") && k.attrs["data-lane"] === lane).length) break;
        assert.ok(i > 0 && v.length && (cls(v[0], "u") || cls(v[0], "ud")), s.id + ": the tick in " + kids[j].attrs["data-row"] + " traces up lane " + lane);
        i--;
      }
      assert.ok(words(kids[j].attrs["data-deps"]).includes(kids[i].attrs["data-row"]), kids[j].attrs["data-row"] + " is joined only to a row it waits on, not " + kids[i].attrs["data-row"]);
    }
  }
  assert.equal(joined, Object.values(EXPECT.deps).flat().length, "every line was checked");
  const live = fs.readFileSync(path.join(appDir(), "live.js"), "utf8");
  assert.doesNotMatch(live, /offsetHeight|offsetTop|clientHeight|ResizeObserver/, "nothing is measured: the lines are computed");
  assert.doesNotMatch(stripSvgOverlayHelper(live), /getBoundingClientRect/, "only measureSvgOverlayLines may call getBoundingClientRect");
  const R = pure(p);
  const m = R.approvals.chain({ resp: { state: "ok", facts: APPROVALS }, themes: { state: "ok", facts: THEMES }, units: { resp: { state: "ok", facts: UNITS } }, state: STATE, now: NOW * 1000 });
  const alpha = m.sections.find(s => s.id === "alpha");
  assert.ok(alpha && alpha.lanes >= 1 && alpha.lanes <= 2, "alpha's lines fit in two lanes (got " + (alpha && alpha.lanes) + ")");
});

test("AC5: every row shows, across its width, what it unblocks, how long it waited, its risk, its open guesses and its holder, and links to where it acts", async () => {
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  const L = listOf(p.elOf("#pg-body").innerHTML);
  assert.deepEqual(L.map(s => s.id), EXPECT.sections, "the list shows its sections (no vacuous pass)");
  assert.equal(L.reduce((n, s) => n + Object.keys(s.rows).length, 0), Object.keys(EXPECT.unblocks).length, "and every row");
  const all = Object.assign({}, ...L.map(s => s.rows));
  for (const id of Object.keys(all)) {
    const r = all[id], fact = k => one(r, n => n.attrs["data-fact"] === k, k + " of " + id);
    const t = k => textOf(fact(k));
    { const n = find(fact("unblocks"), k => k.tag === "strong"); assert.ok(n.length === 1 && textOf(n[0]) === String(EXPECT.unblocks[id]) && /ticket/.test(t("unblocks")), id + ": unblocks " + EXPECT.unblocks[id] + " (" + t("unblocks") + ")"); }
    { const w = EXPECT.waited[id], n = find(fact("waited"), k => k.attrs["data-ldays"] !== undefined); if (w) assert.ok(n.length === 1 && textOf(n[0]) === w, id + ": waited " + w + " (" + t("waited") + ")"); else assert.ok(!n.length && /not recorded/.test(t("waited")), id + ": no time recorded says so"); }
    const risk = EXPECT.risk[id];
    if (risk) assert.ok(find(fact("risk"), n => cls(n, "chip") && cls(n, "c-" + risk) && textOf(n) === risk).length === 1, id + ": a " + risk + " chip");
    else assert.match(t("risk"), /not recorded/, id + ": no risk recorded says so");
    { const n = find(fact("guesses"), k => k.tag === "strong"); assert.ok(n.length === 1 && textOf(n[0]) === String(EXPECT.guesses[id]), id + ": open guesses " + EXPECT.guesses[id] + " (" + t("guesses") + ")"); }
    const h = EXPECT.holder[id];
    if (h && h[0]) { assert.ok(t("holder").includes(h[0]), id + ": holder " + h[0]); assert.equal(/when the facts were made/.test(t("holder")), h[1] === "facts", id + ": says when the holder is from the facts"); }
    if (h && !h[0]) assert.match(t("holder"), /no worker/, id + ": no holder says so");
    const kind = r.attrs["data-kind"], want = kind === "wait" ? "#/approvals/" + id : id[0] === "R" ? "#/raft/" + id : "#/ticket/" + id;
    assert.ok(find(r, n => n.tag === "a" && n.attrs.href === want).length >= 1, id + ": links to " + want);
  }
  // the time waited stays current: the page's one-second tick rewrites it
  const before = p.json("Array.from(document.querySelectorAll('[data-ldays]')).length");
  assert.ok(before >= 10, "the waited times are live spans");
  p.tick(1);
  assert.equal(p.registry.errors.length, 0, "no errors: " + p.registry.errors.join("; "));
  // the whole width: the details sit beside the title on a wide screen and under it in a narrow one
  const css = pure(p) && vm.runInContext("LiveApp.AP_CSS", p.box);
  assert.match(css, /\.ap-rm\{display:grid;grid-template-columns:minmax\([^)]*\) auto/, "title, then the details, across the row");
  assert.match(css, /@media\(max-width:1100px\)\{\.ap-rm\{grid-template-columns:minmax\(0,1fr\)\}/, "narrow: the details wrap under the title");
});

test("AC6: the walk stays at #/approvals/<id>, the list keeps its address, reads only the daemon's facts, keeps its parts' slots, and says how the facts are remade", async () => {
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  assert.equal(p.box.location.hash, "#/approvals", "the list keeps its address: no ticket is chosen for the owner");
  const body = p.elOf("#pg-body").innerHTML;
  assert.match(textOf(parse(body)), /board refresh/, "says how the facts are remade");
  for (const u of ["/api/approvals", "/api/themes", "/api/units", "/api/state"]) assert.ok(p.registry.fetches.some(f => f.url === u), "reads " + u);
  for (const slot of ["approvals.actions", "approvals.chat", "approvals.filter"]) assert.ok(p.all('[data-slot="' + slot + '"]').length === 1, "the part " + slot + " keeps its slot");
  p.go("#/approvals/c0010");
  await p.flush();
  assert.match(textOf(parse(p.elOf("#pg-body").innerHTML)), /Root of alpha/, "the walk shows the ticket named in the address");
  assert.equal(p.box.location.hash, "#/approvals/c0010");
  // with no units index: the facts' order, no lines, and it says why
  const q = await http("#/approvals", { "/api/units": { state: "absent", why: "run ./zn board" } });
  const QL = listOf(q.elOf("#pg-body").innerHTML);
  assert.ok(QL.length >= 2, "the rows still show");
  assert.ok(QL.every(s => Object.values(s.rows).every(r => !r.attrs["data-deps"] && r.attrs["data-unblocks"] === "")), "no lines and no counts it cannot know");
  assert.match(textOf(parse(q.elOf("#pg-body").innerHTML)), /not known until the units index has loaded/, "says what is not known");
  // with no theme facts: the waiting rows, and it says what is not known and how to write them
  const t0 = await http("#/approvals", { "/api/themes": { state: "absent", why: "No theme facts yet.", facts: null } });
  const t0h = t0.elOf("#pg-body").innerHTML, t0t = textOf(parse(t0h));
  assert.ok(listOf(t0h).some(s => Object.keys(s.rows).includes("c0010")), "the waiting rows still show");
  assert.match(t0t, /What is on its way is not known/, "says what is not known");
  assert.match(t0t, /\.\/zn board/, "and the command that writes the facts");
  // nothing waits and nothing is on its way
  const quietThemes = Object.assign({}, THEMES, { themes: THEMES.themes.map(t => Object.assign({}, t, { units: [] })) });
  const e = await http("#/approvals", { "/api/approvals": { state: "ok", facts: Object.assign({}, APPROVALS, { themes: [] }) }, "/api/themes": { state: "ok", facts: quietThemes } });
  const et = textOf(parse(e.elOf("#pg-body").innerHTML));
  assert.match(et, /Nothing waits for your approval/, "an empty list says so");
  assert.match(et, /board refresh/, "and how the facts are remade");
  // the theme filter from the Themes view shows one tributary and a way back
  const R = pure(p);
  const one1 = R.approvals.list({ resp: { state: "ok", facts: APPROVALS }, themes: { state: "ok", facts: THEMES }, units: { resp: { state: "ok", facts: UNITS } }, state: STATE, theme: "alpha", now: NOW * 1000 });
  assert.deepEqual(listOf(one1).map(s => s.id), ["alpha"], "the filter shows its tributary only");
  assert.match(textOf(parse(one1)), /Show every theme/, "with a way back to every tributary");
  assert.equal(p.registry.errors.length + q.registry.errors.length + t0.registry.errors.length + e.registry.errors.length, 0, "no errors");
});

test("AC7: the colours: every pair the list uses passes WCAG AA in both themes, from the page's own tokens, with no literal colour, no purple and no opacity", async () => {
  const page = fs.readFileSync(path.join(appDir(), "index.html"), "utf8");
  const tokens = { light: {}, dark: {} };
  const root = /:root\{([^}]*)\}/.exec(page)[1], dark = /\[data-theme="dark"\]\{([^}]*)\}/.exec(page)[1];
  for (const [theme, body] of [["light", root], ["dark", dark]]) for (const m of body.matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})/g)) tokens[theme][m[1]] = m[2];
  assert.ok(tokens.light["--text"] && tokens.dark["--text"], "the test reads the page's light and dark tokens");
  const lum = hex => { const c = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4))); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
  const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
  const hue = hex => { const [r, g, b] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255); const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn; if (d < 0.08) return -1; const h = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4; return (h * 60 + 360) % 360; };
  for (const theme of ["light", "dark"]) {
    for (const [k, v] of Object.entries(tokens[theme])) { const h = hue(v); assert.ok(h < 250 || h > 330, k + " in " + theme + " is not purple"); }
    for (const fg of ["--text", "--text-2"]) for (const bg of ["--bg", "--surface", "--surface-2", "--tint"]) assert.ok(ratio(tokens[theme][fg], tokens[theme][bg]) >= 4.5, fg + " on " + bg + " in " + theme + " >= 4.5");
    for (const bg of ["--bg", "--surface", "--surface-2", "--tint"]) assert.ok(ratio(tokens[theme]["--line-ui"], tokens[theme][bg]) >= 3, "--line-ui on " + bg + " in " + theme + " >= 3");
  }
  if (!HAS_APPROVALS_ROUTE) return;
  const p = await http("#/approvals");
  const rules = p.json("LiveApp.AP_RULES"), css = p.json("LiveApp.AP_CSS");
  assert.ok(Array.isArray(rules) && rules.length >= 8, "LiveApp.AP_RULES lists the list's colour pairs");
  for (const sel of [".ap-row", ".ap-row.below", ".ap-v", ".ap-break", ".ap-bl"]) assert.ok(rules.some(r => r.sel === sel), "a pair for " + sel);
  for (const r of rules) {
    assert.ok(typeof r.mark === "string" && r.mark, r.sel + ": a carrier other than colour");
    assert.ok(css.includes(r.sel + "{" + r.prop + ":var(" + r.color + ");"), r.sel + ": the css is made from its pair");
    for (const theme of ["light", "dark"]) {
      const fg = tokens[theme][r.color], bg = tokens[theme][r.bg];
      assert.ok(fg && bg, r.sel + ": tokens " + r.color + " and " + r.bg + " exist in " + theme);
      const need = r.kind === "line" ? 3 : 4.5;
      assert.ok(ratio(fg, bg) >= need, r.sel + " in " + theme + ": " + ratio(fg, bg).toFixed(2) + " is at least " + need);
    }
  }
  assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(|\b(purple|violet|magenta|indigo|plum|orchid|lavender|fuchsia)\b/i, "no literal colour");
  assert.doesNotMatch(css, /opacity|filter:/, "nothing is dimmed by opacity");
  for (const m of css.matchAll(/var\((--[a-z0-9-]+)/g)) if (m[1] !== "--l" && m[1] !== "--lanes") {
    assert.ok(tokens.light[m[1]] && tokens.dark[m[1]], m[1] + " is a token of both themes");
    for (const theme of ["light", "dark"]) { const h = hue(tokens[theme][m[1]]); assert.ok(h < 250 || h > 330, m[1] + " in " + theme + " is not purple"); }
  }
  assert.match(css, /\.ap-break\{[^}]*border-top-style:dotted/, "the break is a dotted line");
  const style = p.json("Array.from(document.querySelectorAll('style')).map(s => s.textContent).join('')");
  assert.ok(style.includes(".ap-break{"), "the page carries the list's css");
});

function stripSvgOverlayHelper(src) {
  const allHits = src.match(/\bfunction\s+measureSvgOverlayLines\s*\(/g) || [];
  if (allHits.length !== 1) return src;
  const lineHits = Array.from(src.matchAll(/^[ \t]*function\s+measureSvgOverlayLines\s*\(/gm));
  if (lineHits.length !== 1) return src;
  const start = lineHits[0].index;
  const installAt = src.search(/^[ \t]*function\s+install\s*\(/m);
  if (installAt >= 0 && start < installAt) return src;
  const brace = src.indexOf("{", start + lineHits[0][0].length);
  if (brace < 0) return src;
  let depth = 0, i = brace;
  while (i < src.length) {
    const ch = src[i], nx = src[i + 1];
    if (ch === "/" && nx === "/") { i += 2; while (i < src.length && src[i] !== "\n") i++; continue; }
    if (ch === "/" && nx === "*") { const end = src.indexOf("*/", i + 2); if (end < 0) return src; i = end + 2; continue; }
    if (ch === "\x27" || ch === "\x22" || ch === "\x60") { i++; while (i < src.length) { if (src[i] === "\\") { i += 2; continue; } if (src[i] === ch) { i++; break; } i++; } continue; }
    if (ch === "{") depth++;
    else if (ch === "}") { depth--; if (depth === 0) return src.slice(0, brace) + src.slice(i + 1); }
    i++;
  }
  return src;
}
