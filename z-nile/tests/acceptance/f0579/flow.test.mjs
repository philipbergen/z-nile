// f0579 AC5 to AC10: Flow, the watershed as a mock view: rivers, plan-order columns, raft hulls and bare cards; the dependency
// chains a hover or a click lights; bundling by drag and by Shift-click under the one project, one tributary, one type rule;
// unfold and unbundle; proportional time bars; the lenses and the rollups; and every control doing something. Run:
// ZN_APP_DIR=<z-nile/app> node --test flow.test.mjs. The page runs in the harness's small DOM; nothing is written.
import test from "node:test";
import assert from "node:assert/strict";
import { loadPage } from "./page-harness.mjs";
import { PLAN } from "./facts.mjs";

const stub = () => ({
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
});
const REG_IDS = new Set((loadPage({ protocol: "file:", hash: "" }).json("typeof SURFACES === 'undefined' ? [] : SURFACES") || []).map(s => s.id));
const LIVE = await (async () => { const p = loadPage({ protocol: "http:", hash: "", live: true, facts: stub() }); await p.flush(); return p.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || []; })();
const allMock = (...ids) => ids.every(id => REG_IDS.has(id) && !LIVE.includes(id));


const open = (hash = "#/flow") => loadPage({ protocol: "file:", hash });
const flow = p => { const m = p.all('[data-mock-of="flow"]').filter(e => !e.classList.contains("toast")); assert.equal(m.length, 1, "Flow shows one mark"); return m[0]; };
const q = (p, sel) => flow(p).querySelectorAll(sel);
const one = (p, sel) => { const e = flow(p).querySelector(sel); assert.ok(e, "Flow shows " + sel); return e; };
/** An element's text in reading order (tags dropped, entities the blocks write decoded). */
const txt = el => el.outerHTML.replace(/<style[\s\S]*?<\/style>/g, "").replace(/<[^>]*>/g, " ").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&amp;/g, "&").replace(/\s+/g, " ").trim();
const attr = (el, k) => el.getAttribute(k) || "";
const words = s => (s || "").split(" ").filter(Boolean);
const px = (el, k) => { const m = new RegExp("(?:^|;)\\s*" + k + ":\\s*(-?[\\d.]+)px").exec(attr(el, "style")); return m ? +m[1] : NaN; };
/** A card's box on the canvas: a member's position is relative to its hull. */
const box = c => { const h = c.parentNode && c.parentNode.classList && c.parentNode.classList.contains("ws-hull") ? c.parentNode : null; return { x: px(c, "left") + (h ? px(h, "left") : 0), y: px(c, "top") + (h ? px(h, "top") : 0), w: px(c, "width"), h: px(c, "height") }; };
/** The made-up plan as the kit seeds it (a fresh world, so nothing a test did to the page shows here). */
const seed = p => (assert.ok(p.run("typeof world === 'function' && !!world().wsState"), "the kit holds the made-up plan as wsState"), p.json("(() => { const s = world().wsState; return { issues: s.issues, rafts: s.rafts, tributaries: s.tributaries }; })()"));
const cards = p => q(p, ".ws-card[data-node]");
const hulls = p => q(p, ".ws-hull[data-node]");
const toasts = p => p.all("#toasts > *").map(txt);
const shift = (p, id) => p.fire("click", one(p, '.ws-card[data-node="' + id + '"]'), { shiftKey: true });
const drag = (p, from, to) => {
  const src = one(p, '[data-drag="' + from + '"]'), dst = one(p, '[data-drop="' + to + '"]');
  const dt = { data: {}, setData(k, v) { this.data[k] = v; }, getData(k) { return this.data[k]; }, effectAllowed: "", dropEffect: "" };
  p.fire("dragstart", src, { dataTransfer: dt });
  const over = p.fire("dragover", dst, { dataTransfer: dt });
  assert.ok(over.defaultPrevented, "dragging " + from + " over " + to + " is allowed: the drop target takes it");
  p.fire("drop", dst, { dataTransfer: dt });
  p.fire("dragend", src, { dataTransfer: dt });
};
const membersOf = (p, rid) => q(p, '.ws-hull[data-node="' + rid + '"] .ws-card[data-node]').map(c => attr(c, "data-node"));
/** The layer order a raft's members must have: each after every member it depends on, ties by id. */
const layerOrder = (ids, D) => { const left = ids.slice(), out = []; while (left.length) { left.sort(); const i = left.findIndex(m => !D[m].some(d => left.includes(d))); out.push(left.splice(i < 0 ? 0 : i, 1)[0]); } return out; };

/** Every focus's chain, worked out here from the cards' data-deps and the hulls' members (not from the page's own code). */
function chainsOf(p) {
  const D = {}, K = {}, R = {};
  for (const c of cards(p)) { D[attr(c, "data-node")] = words(attr(c, "data-deps")); }
  for (const id of Object.keys(D)) for (const d of D[id]) (K[d] = K[d] || []).push(id);
  for (const h of hulls(p)) for (const m of h.querySelectorAll(".ws-card[data-node]")) R[attr(m, "data-node")] = attr(h, "data-node");
  const walk = (seedIds, next) => { const seen = new Set(seedIds), got = new Set(), q2 = seedIds.slice(); while (q2.length) { const c = q2.pop(); for (const o of next(c)) { if (!(o in D)) continue; got.add(o); if (!seen.has(o)) { seen.add(o); q2.push(o); } } } return { got, explored: seen }; };
  const foci = Object.keys(D).concat(hulls(p).map(h => attr(h, "data-node")));
  const out = {};
  for (const f of foci) {
    const isRaft = !(f in D), s0 = isRaft ? Object.keys(R).filter(k => R[k] === f) : [f];
    const up = walk(s0, c => D[c] || []), down = walk(s0, c => K[c] || []);
    const nodes = new Set(s0.concat([...up.got], [...down.got]));
    const rafts = new Set([...nodes].map(n => R[n]).filter(Boolean));
    if (isRaft) rafts.add(f);
    const upE = new Set(), downE = new Set();
    for (const c of up.explored) for (const d of D[c] || []) if (d in D) upE.add(d + ">" + c);
    for (const c of down.explored) for (const k of K[c] || []) downE.add(c + ">" + k);
    out[f] = { seed: new Set(s0), up: up.got, down: down.got, nodes, rafts, upE, downE };
  }
  return { D, K, R, out, foci };
}

test("AC5: Flow draws one river per tributary, plan-order columns from Landed on, a hull per raft holding its members in layer order, and a bare card per unrafted ticket", () => {
  if (!allMock("flow")) return;
  const p = open(), S = seed(p);
  assert.ok(txt(one(p, "h1")).includes("Flow"), "the view is headed Flow");
  const rivers = q(p, ".ws-river[data-trib]");
  assert.deepEqual(rivers.map(r => attr(r, "data-trib")), PLAN.tributaries, "one river per tributary, in order");
  for (const r of rivers) { const t = S.tributaries.find(x => x.id === attr(r, "data-trib")); assert.ok(txt(r).includes(t.title), "the river names its tributary " + t.title); }
  const bands = q(p, ".ws-band[data-band]");
  const labels = bands.map(b => txt(b.querySelector("span")));
  assert.deepEqual(labels.slice(0, 3), ["Landed", "In flight", "Workable now"], "the first columns are Landed, In flight and Workable now");
  labels.slice(3).forEach((l, i) => assert.equal(l, "After " + (i + 1) + " step" + (i ? "s" : ""), "then After 1 step, After 2 steps, ..."));
  const colX = Object.fromEntries(bands.map(b => [attr(b, "data-band"), px(b, "left")]));
  const xs = bands.map(b => px(b, "left"));
  assert.ok(xs.every((x, i) => !i || x > xs[i - 1]), "the columns run left to right in plan order");
  const all = cards(p);
  assert.deepEqual(all.map(c => attr(c, "data-node")).sort(), S.issues.map(i => i.id).sort(), "every ticket of the plan is drawn once");
  const laneTop = rivers.map(r => px(r, "top") - 8);
  for (const c of all) {
    const id = attr(c, "data-node"), it = S.issues.find(i => i.id === id), b = box(c);
    const col = colX[attr(c, "data-band")];
    assert.ok(b.x >= col && b.x + b.w <= col + 258, id + " sits in its column (band " + attr(c, "data-band") + ")");
    const lane = PLAN.tributaries.indexOf(it.trib);
    assert.ok(b.y >= laneTop[lane] && (lane + 1 >= laneTop.length || b.y + b.h <= laneTop[lane + 1]), id + " sits in the river of " + it.trib);
    assert.ok(c.classList.contains(it.type), id + " carries its type " + it.type);
    assert.equal(txt(c.querySelector(".ws-glyph")), { feature: "◆", chore: "⬡", defect: "▲" }[it.type], id + " shows its type's glyph");
    assert.equal(txt(c.querySelector(".ws-st")), it.state, id + " shows its state chip");
    assert.ok(txt(c).includes(it.title), id + " shows its title");
  }
  const landed = all.filter(c => attr(c, "data-band") === "-1").map(c => attr(c, "data-node")).sort();
  assert.deepEqual(landed, S.issues.filter(i => i.state === "done").map(i => i.id).sort(), "the Landed column holds exactly the landed tickets");
  const D = Object.fromEntries(S.issues.map(i => [i.id, i.deps]));
  assert.deepEqual(hulls(p).map(h => attr(h, "data-node")).sort(), PLAN.rafts, "one hull per raft");
  for (const r of S.rafts) {
    const got = membersOf(p, r.id);
    assert.deepEqual(got, layerOrder(r.members, D), r.id + " holds its members in layer order");
    const ys = got.map(id => box(one(p, '.ws-card[data-node="' + id + '"]')).y);
    assert.ok(ys.every((y, i) => !i || y > ys[i - 1]), r.id + ": each layer is drawn below the one it builds on");
  }
  assert.deepEqual(membersOf(p, PLAN.layered[0]), PLAN.layered[1], PLAN.layered[0] + " shows " + PLAN.layered[1].join(" then "));
  const inHull = new Set(S.rafts.flatMap(r => r.members));
  for (const c of all) assert.equal(!!c.closest(".ws-hull"), inHull.has(attr(c, "data-node")), attr(c, "data-node") + (inHull.has(attr(c, "data-node")) ? " is drawn inside its raft's hull" : " is a bare card"));
});

test("AC6: a ticket's or a raft's chain (everything upstream and downstream) lights on hover through the block's own CSS and on a click through classes, and the lines join the cards", () => {
  if (!allMock("flow")) return;
  const p = open(), C = chainsOf(p);
  // what each card, hull and line belongs to
  for (const el of q(p, "[data-node]")) { const id = attr(el, "data-node"); assert.deepEqual(new Set(words(attr(el, "data-in"))), new Set(C.foci.filter(f => C.out[f].nodes.has(id) || C.out[f].rafts.has(id))), id + ": data-in names every chain it is in"); }
  const edges = q(p, "path.ws-edge");
  const want = [];
  for (const [to, ds] of Object.entries(C.D)) for (const d of ds) if (d in C.D && !(C.R[d] && C.R[d] === C.R[to])) want.push(d + ">" + to);
  assert.deepEqual(edges.map(e => attr(e, "data-edge")).sort(), want.sort(), "one line per dependency, none inside a raft");
  for (const e of edges) {
    const k = attr(e, "data-edge");
    assert.deepEqual(new Set(words(attr(e, "data-up"))), new Set(C.foci.filter(f => C.out[f].upE.has(k))), k + ": data-up names every chain it is upstream in");
    assert.deepEqual(new Set(words(attr(e, "data-down"))), new Set(C.foci.filter(f => C.out[f].downE.has(k))), k + ": data-down names every chain it is downstream in");
    if (e.classList.contains("back")) continue;
    const n = attr(e, "d").match(/-?[\d.]+/g).map(Number), a = box(one(p, '.ws-card[data-node="' + attr(e, "data-from") + '"]')), b = box(one(p, '.ws-card[data-node="' + attr(e, "data-to") + '"]'));
    assert.deepEqual([n[0], n[1]], [a.x + a.w, a.y + a.h / 2], k + " starts at the right edge of " + attr(e, "data-from"));
    assert.deepEqual(n.slice(-2), [b.x, b.y + b.h / 2], k + " ends at the left edge of " + attr(e, "data-to"));
  }
  // hover: one rule set per hover target, in the block's own <style>
  const css = flow(p).querySelectorAll("style").map(s => s.textContent).join("\n");
  const hv = q(p, "[data-hv]").map(e => attr(e, "data-hv"));
  assert.ok(hv.length >= cards(p).length + hulls(p).length, "every card and every raft header is a hover target");
  for (const f of hv) {
    const h = '.ws-canvas:has([data-hv="' + f + '"]:hover) ';
    assert.ok(css.includes(h + '[data-node]:not([data-in~="' + f + '"]){border-style:dashed'), "hovering " + f + " dims what is not in its chain, with a dashed border");
    assert.ok(css.includes(h + '.ws-edge[data-up~="' + f + '"]{visibility:visible;stroke:var(--edge-up)'), "hovering " + f + " lights its upstream lines");
    assert.ok(css.includes(h + '.ws-edge[data-down~="' + f + '"]{visibility:visible;stroke:var(--edge-down)'), "hovering " + f + " lights its downstream lines");
  }
  // click: the same chain through classes, for a ticket and for a raft
  for (const f of [PLAN.pick, PLAN.layered[0]]) {
    const r = open();
    r.click(f.startsWith("R") ? '[data-mock-of="flow"] .ws-rhead[data-hv="' + f + '"]' : '[data-mock-of="flow"] .ws-card[data-node="' + f + '"]');
    const ch = C.out[f];
    for (const c of cards(r)) {
      const id = attr(c, "data-node"), cl = c.classList;
      const exp = ch.seed.has(id) ? "" : ch.up.has(id) ? "lit-up" : ch.down.has(id) ? "lit-down" : "dim";
      assert.equal(["lit-up", "lit-down", "dim"].find(k => cl.contains(k)) || "", exp, f + " picked: " + id + " is " + (exp || "plain"));
    }
    for (const h of hulls(r)) assert.equal(h.classList.contains("dim"), !ch.rafts.has(attr(h, "data-node")), f + " picked: hull " + attr(h, "data-node") + (ch.rafts.has(attr(h, "data-node")) ? " is in the chain" : " is dimmed"));
    for (const e of q(r, "path.ws-edge")) { const k = attr(e, "data-edge"), exp = ch.upE.has(k) ? "hi-up" : ch.downE.has(k) ? "hi-down" : "dim"; assert.ok(e.classList.contains(exp), f + " picked: the line " + k + " is " + exp); }
    if (!f.startsWith("R")) {
      const ins = one(r, ".ws-insp"), t = txt(ins);
      assert.ok(t.includes("Waits on (" + C.D[f].length + ")") && t.includes("Unblocks (" + (C.K[f] || []).length + ")"), "the inspector lists what " + f + " waits on and unblocks");
      for (const d of C.D[f].concat(C.K[f] || [])) assert.ok(ins.querySelector('a[href="#/designs/' + d + '"]'), "the inspector links " + d + " to the item reader");
    }
  }
  // the lines control: key lines (between rivers), all, or only on hover; a picked chain always shows
  const cross = e => { const t = id => attr(one(p, '.ws-card[data-node="' + id + '"]'), "data-trib"); return t(attr(e, "data-from")) !== t(attr(e, "data-to")); };
  const l = open();
  for (const e of q(l, "path.ws-edge")) assert.equal(e.classList.contains("hide"), !cross(e), "Key lines: " + attr(e, "data-edge") + (cross(e) ? " shows" : " is hidden"));
  l.click('[data-mock-of="flow"] [data-act="lines"][data-v="all"]');
  assert.equal(q(l, "path.ws-edge.hide").length, 0, "All lines shows every line");
  l.click('[data-mock-of="flow"] [data-act="lines"][data-v="hover"]');
  assert.equal(q(l, "path.ws-edge.hide").length, q(l, "path.ws-edge").length, "On hover hides every line at rest");
  l.click('[data-mock-of="flow"] .ws-card[data-node="' + PLAN.pick + '"]');
  for (const e of q(l, "path.ws-edge")) assert.equal(e.classList.contains("hide"), !(C.out[PLAN.pick].upE.has(attr(e, "data-edge")) || C.out[PLAN.pick].downE.has(attr(e, "data-edge"))), "On hover with " + PLAN.pick + " picked: only its chain's lines show");
  assert.deepEqual(p.registry.errors.concat(l.registry.errors), [], "no console error");
});

test("AC7: bundling: Shift-click picks open unrafted tickets and Bundle makes a raft; a card dragged onto a card makes a raft and onto a raft folds in; the rule refuses mixed projects, tributaries and types; Designs, Rafts and the reader follow", async () => {
  if (!allMock("flow", "designs", "raftlist", "reader")) return;
  const p = open();
  shift(p, PLAN.pair[0]); shift(p, PLAN.pair[1]);
  const fl = one(p, ".ws-float");
  assert.ok(txt(fl).includes("2 picked"), "the bar counts the picked tickets");
  for (const id of PLAN.pair) assert.ok(one(p, '.ws-card[data-node="' + id + '"]').classList.contains("picked"), id + " shows as picked");
  const b = one(p, '[data-act="bundle"]');
  assert.ok(!b.hasAttribute("disabled"), "two tickets of one project, tributary and type can be bundled");
  p.click(b);
  await p.flush();
  assert.deepEqual(membersOf(p, PLAN.next), PLAN.pair, "Bundle makes " + PLAN.next + " holding " + PLAN.pair.join(" and ") + " in layer order");
  assert.ok(toasts(p).some(t => t.includes(PLAN.next) && t.includes("./zn new raft")), "a toast names the raft and the command it stands for");
  assert.equal(q(p, ".ws-float").length, 0, "the picks clear");
  // the other views heard it
  await (p.go("#/designs"), p.flush());
  assert.ok(p.elOf('[data-mock-of="designs"] tr[data-row="' + PLAN.pair[0] + '"] a[href="#/raftlist/' + PLAN.next + '"]').localName === "a", "Designs shows " + PLAN.pair[0] + " in " + PLAN.next);
  await (p.go("#/raftlist"), p.flush());
  assert.ok(p.all('[data-mock-of="raftlist"] tr[data-row="' + PLAN.next + '"]').length, "Rafts lists " + PLAN.next);
  await (p.go("#/raftlist/" + PLAN.next), p.flush());
  assert.deepEqual(p.all('[data-mock-of="reader"] [data-member]').map(e => attr(e, "data-member")), PLAN.pair, "the reader opens " + PLAN.next + " with its members");
  // Shift-click passes over landed, in-flight and rafted tickets
  const s = open(), S = seed(s);
  for (const it of S.issues.filter(i => i.state === "done" || i.state === "active" || S.rafts.some(r => r.members.includes(i.id))).slice(0, 4)) { shift(s, it.id); assert.equal(q(s, ".ws-float").length, 0, it.id + " (" + it.state + ") cannot be picked"); }
  // the rule
  for (const [ids, why] of PLAN.refused) {
    const r = open();
    for (const id of ids) shift(r, id);
    assert.ok(one(r, '[data-act="bundle"]').hasAttribute("disabled"), ids.join(" + ") + " cannot be bundled");
    assert.ok(txt(one(r, ".ws-float")).includes(why), ids.join(" + ") + ": the bar says a raft holds " + why);
    r.click('[data-mock-of="flow"] [data-act="clear"]');
    assert.equal(q(r, ".ws-float").length, 0, "Clear drops the picks");
  }
  // drag a card onto a card, onto a raft, and refused
  const d = open();
  drag(d, PLAN.drag[0], PLAN.drag[1]);
  await d.flush();
  assert.deepEqual(membersOf(d, PLAN.next).sort(), PLAN.drag.slice().sort(), "dragging " + PLAN.drag[0] + " onto " + PLAN.drag[1] + " bundles them into " + PLAN.next);
  const f = open(), before = membersOf(f, PLAN.fold[1]);
  drag(f, PLAN.fold[0], PLAN.fold[1]);
  await f.flush();
  assert.deepEqual(membersOf(f, PLAN.fold[1]), before.concat([PLAN.fold[0]]), "dragging " + PLAN.fold[0] + " onto " + PLAN.fold[1] + " folds it in as the last layer");
  assert.ok(toasts(f).some(t => t.includes("./zn fold")), "the fold's toast names ./zn fold");
  const x = open(), n = hulls(x).length;
  drag(x, PLAN.dragRefused[0], PLAN.dragRefused[1]);
  await x.flush();
  assert.equal(hulls(x).length, n, "a refused drag makes no raft");
  assert.ok(toasts(x).some(t => t.includes("Not bundled") && t.includes("one type")), "the toast says why");
  const a = open();
  drag(a, PLAN.pair[0], PLAN.active);
  await a.flush();
  assert.ok(toasts(a).some(t => t.includes(PLAN.active) && t.includes("stop it first")), "a card dropped on an active raft is refused");
  assert.equal(membersOf(a, PLAN.active).includes(PLAN.pair[0]), false, "the active raft is unchanged");
  for (const z of [p, s, d, f, x, a]) assert.deepEqual(z.registry.errors, [], "no console error");
});

test("AC8: a bundled raft's member can be unfolded and the raft unbundled from the inspector; an active raft offers neither and refuses both", async () => {
  if (!allMock("flow", "raftlist", "reader")) return;
  const [rid, ms] = PLAN.layered;
  const p = open();
  p.click('[data-mock-of="flow"] .ws-rhead[data-hv="' + rid + '"]');
  for (const m of ms) assert.ok(flow(p).querySelector('.ws-insp [data-act="unfold"][data-id="' + m + '"]'), "the inspector offers Unfold for " + m);
  p.click('[data-mock-of="flow"] .ws-insp [data-act="unfold"][data-id="' + ms[0] + '"]');
  await p.flush();
  assert.deepEqual(membersOf(p, rid), ms.slice(1), ms[0] + " leaves " + rid);
  assert.ok(!one(p, '.ws-card[data-node="' + ms[0] + '"]').closest(".ws-hull"), ms[0] + " is a bare card again");
  assert.ok(toasts(p).some(t => t.includes("./zn unfold")), "the toast names ./zn unfold");
  await (p.go("#/raftlist/" + rid), p.flush());
  assert.deepEqual(p.all('[data-mock-of="reader"] [data-member]').map(e => attr(e, "data-member")), ms.slice(1), "the reader heard the unfold");
  const u = open();
  u.click('[data-mock-of="flow"] .ws-rhead[data-hv="' + rid + '"]');
  u.click('[data-mock-of="flow"] .ws-insp [data-act="unbundle"]');
  await u.flush();
  assert.equal(q(u, '.ws-hull[data-node="' + rid + '"]').length, 0, "Unbundle removes " + rid);
  for (const m of ms) assert.ok(!one(u, '.ws-card[data-node="' + m + '"]').closest(".ws-hull"), m + " is a bare card");
  await (u.go("#/raftlist"), u.flush());
  assert.equal(u.all('[data-mock-of="raftlist"] tr[data-row="' + rid + '"]').length, 0, "Rafts no longer lists " + rid);
  const a = open(), am = membersOf(a, PLAN.active);
  a.click('[data-mock-of="flow"] .ws-rhead[data-hv="' + PLAN.active + '"]');
  assert.equal(q(a, '.ws-insp [data-act="unfold"], .ws-insp [data-act="unbundle"]').length, 0, "an active raft offers no Unfold or Unbundle");
  assert.ok(txt(one(a, ".ws-insp")).includes("./zn stop " + PLAN.active), "it says to stop the raft first");
  a.click('[data-mock-of="flow"] .ws-card[data-node="' + am[0] + '"]');
  assert.equal(q(a, '.ws-insp [data-act="unfold"]').length, 0, "an active raft's member offers no Unfold");
  for (const [name, data] of [["unfold", { raft: PLAN.active, id: am[0] }], ["unbundle", { raft: PLAN.active }]]) assert.equal(a.run("MOCK.act('flow', " + JSON.stringify(name) + ", " + JSON.stringify(data) + ", parseRoute())"), null, name + " on an active raft does nothing");
  a.go("#/flow");
  assert.deepEqual(membersOf(a, PLAN.active), am, PLAN.active + " is unchanged");
});

test("AC9: every card, raft and river has a time bar whose active, waiting-on-you and queued parts are proportional to its times", () => {
  if (!allMock("flow")) return;
  const p = open(), S = seed(p);
  const check = (bar, a, o, qq, what) => {
    assert.ok(bar, what + " has a time bar");
    assert.deepEqual([+attr(bar, "data-a"), +attr(bar, "data-o"), +attr(bar, "data-q")], [a, o, qq], what + "'s bar carries its times");
    const t = a + o + qq, segs = bar.querySelectorAll(".ws-seg"), w = Object.fromEntries(segs.map(s => [["a", "o", "q"].find(k => s.classList.contains(k)), px(s, "width") || +(/width:\s*([\d.]+)%/.exec(attr(s, "style")) || [])[1]]));
    assert.deepEqual(segs.map(s => ["a", "o", "q"].find(k => s.classList.contains(k))), ["a", "o", "q"].filter((k, i) => [a, o, qq][i] > 0), what + ": one part per kind of time it has, in order active, on you, queued");
    if (!t) return;
    assert.equal(Object.values(w).reduce((x, y) => x + y, 0), 100, what + ": the parts fill the bar");
    for (const [k, v] of [["a", a], ["o", o], ["q", qq]]) if (v > 0) assert.ok(w[k] >= 6 && Math.abs(w[k] - (100 * v) / t) <= 7, what + ": the " + k + " part is " + w[k] + "% for " + Math.round((100 * v) / t) + "% of the time");
    assert.ok(/Active .*waiting on you .*queued /.test(attr(bar, "aria-label")), what + ": the bar reads its times aloud");
  };
  for (const it of S.issues) check(one(p, '.ws-card[data-node="' + it.id + '"] .ws-tbar'), it.activeMin, it.ownerMin, it.queueMin, it.id);
  const sum = (list, k) => list.reduce((n, i) => n + i[k], 0);
  for (const r of S.rafts) { const ms = S.issues.filter(i => r.members.includes(i.id)); check(one(p, '.ws-hull[data-node="' + r.id + '"] .ws-rhead .ws-tbar'), sum(ms, "activeMin"), sum(ms, "ownerMin"), sum(ms, "queueMin"), r.id + " (the sum of its members)"); }
  for (const t of S.tributaries) { const ms = S.issues.filter(i => i.trib === t.id); check(one(p, '.ws-river[data-trib="' + t.id + '"] > .ws-tbar'), sum(ms, "activeMin"), sum(ms, "ownerMin"), sum(ms, "queueMin"), "the river " + t.id + " (the sum of its tickets)"); }
  const r = open();
  r.click('[data-mock-of="flow"] .ws-card[data-node="' + PLAN.pick + '"]');
  const it = S.issues.find(i => i.id === PLAN.pick);
  check(one(r, ".ws-insp .ws-tbar"), it.activeMin, it.ownerMin, it.queueMin, "the inspector's " + PLAN.pick);
});

test("AC10: the Time, Cost and Rework lenses change each card's figure and each river's rollups, the type chips filter, zoom zooms, and every control does something", async () => {
  if (!allMock("flow")) return;
  const p = open(), S = seed(p);
  const money = v => "$" + v.toFixed(2);
  const roll = t => { const all = S.issues.filter(i => i.trib === t.id), s = k => all.reduce((n, i) => n + (i[k] || 0), 0); return { act: s("activeMin"), own: s("ownerMin"), que: s("queueMin"), usd: s("listUsd"), rw: s("rwReviewMin") + s("rwSendbackMin") + s("rwDefectMin"), waiting: all.filter(i => i.state !== "done" && i.waitingNow === "owner").length }; };
  for (const lens of ["time", "cost", "rework"]) {
    p.click('[data-mock-of="flow"] [data-act="lens"][data-v="' + lens + '"]');
    assert.equal(attr(one(p, '[data-act="lens"][data-v="' + lens + '"]'), "aria-pressed"), "true", "the " + lens + " lens shows as chosen");
    for (const t of S.tributaries) {
      const h = one(p, '.ws-river[data-trib="' + t.id + '"] .ws-head'), R = roll(t), ht = txt(h);
      assert.equal(attr(h, "data-lens"), lens, t.id + ": the river's head follows the lens");
      if (lens === "time") { assert.ok(ht.includes(Math.round((100 * R.act) / Math.max(1, R.act + R.own + R.que)) + "% flow"), t.id + ": flow efficiency " + ht); assert.ok(R.waiting ? ht.includes(R.waiting + " waiting on you") : ht.includes("nothing waits on you"), t.id + ": what waits on you"); }
      if (lens === "cost") assert.ok(ht.includes(money(R.usd) + " list") && /\/kL/.test(ht) && /cached/.test(ht), t.id + ": list cost, cost per 1k lines and cache " + ht);
      if (lens === "rework") assert.ok(ht.includes((R.act ? Math.round((100 * R.rw) / R.act) : 0) + "% rework") && ht.includes("target 20%"), t.id + ": rework against the 20% target " + ht);
    }
    for (const it of S.issues) {
      const ft = txt(one(p, '.ws-card[data-node="' + it.id + '"] .ws-foot'));
      if (lens === "cost") assert.ok(ft.includes(money(it.listUsd) + " list"), it.id + ": its list cost");
      if (lens === "rework") assert.ok(ft.includes((it.activeMin ? Math.round((100 * (it.rwReviewMin + it.rwSendbackMin + it.rwDefectMin)) / it.activeMin) : 0) + "% rework"), it.id + ": its rework");
      if (lens === "time") assert.ok(/running|on you|quiet|queued|start to land/.test(ft), it.id + ": where its time goes");
    }
  }
  // a river picked shows its rollups in the inspector
  const t0 = S.tributaries[0];
  p.click('[data-mock-of="flow"] .ws-river[data-trib="' + t0.id + '"]');
  const it0 = txt(one(p, ".ws-insp"));
  assert.ok(it0.includes(t0.title) && it0.includes("Flow efficiency") && it0.includes("List cost") && it0.includes("Rework"), "a river's inspector shows its rollups");
  // the type chips
  for (const ty of ["feature", "chore", "defect"]) {
    const r = open(), chip = one(r, '[data-act="type"][data-v="' + ty + '"]');
    assert.ok(txt(chip).includes(String(S.issues.filter(i => i.type === ty && i.state !== "done").length)), "the " + ty + " chip counts its open tickets");
    r.click(chip);
    assert.equal(attr(one(r, '[data-act="type"][data-v="' + ty + '"]'), "aria-pressed"), "false", "the " + ty + " chip turns off");
    assert.equal(q(r, '.ws-card[data-type="' + ty + '"]').length, 0, "no " + ty + " card is drawn");
    assert.ok(q(r, ".ws-card").length > 0, "the other types stay");
    for (const e of q(r, "path.ws-edge")) for (const end of [attr(e, "data-from"), attr(e, "data-to")]) assert.notEqual(S.issues.find(i => i.id === end).type, ty, "no line ends on a hidden " + ty);
    r.click('[data-mock-of="flow"] [data-act="type"][data-v="' + ty + '"]');
    assert.equal(q(r, '.ws-card[data-type="' + ty + '"]').length, S.issues.filter(i => i.type === ty).length, "turning " + ty + " on again draws them all");
  }
  // zoom
  const z = open(), zoom = () => attr(one(z, ".ws-canvas"), "data-zoom");
  z.click('[data-mock-of="flow"] [data-act="zoom"][data-v="in"]');
  assert.equal(zoom(), "1.1", "+ zooms in");
  assert.ok(attr(one(z, ".ws-canvas"), "style").includes("scale(1.1)") && px(one(z, ".ws-size"), "width") === Math.round(px(one(z, ".ws-canvas"), "width") * 1.1), "the canvas and its scroll size grow");
  z.click('[data-mock-of="flow"] [data-act="zoom"][data-v="fit"]');
  assert.equal(zoom(), "1.0", "the middle button resets");
  for (let i = 0; i < 8; i++) z.click('[data-mock-of="flow"] [data-act="zoom"][data-v="out"]');
  assert.equal(zoom(), "0.5", "zooming out stops at 50%");
  for (let i = 0; i < 12; i++) z.click('[data-mock-of="flow"] [data-act="zoom"][data-v="in"]');
  assert.equal(zoom(), "1.5", "zooming in stops at 150%");
  // every control of every new view does something (skip a view a later ticket made live)
  const routes = ["#/flow", "#/ideas", "#/ideas/d0593", "#/designs", "#/raftlist", "#/designs/c0553", "#/raftlist/R0281"];
  for (const hash of routes) {
    const base = open(hash), marks = base.all("#pg-body [data-mock-of]");
    if (!marks.length) continue; // surface live: no mock mark
    const id = attr(marks[0], "data-mock-of");
    if (!REG_IDS.has(id) || LIVE.includes(id)) continue;
    const sigs = new Map();
    for (const el of base.all('#pg-body [data-mock-of="' + id + '"] [data-act]')) { const k = attr(el, "data-act") + "|" + attr(el, "data-v"); if (!sigs.has(k)) sigs.set(k, el); }
    for (const [k, el0] of sigs) {
      if (attr(el0, "aria-pressed") === "true" || el0.hasAttribute("disabled")) continue;
      const r = open(hash), sel = '#pg-body [data-mock-of="' + id + '"] [data-act="' + attr(el0, "data-act") + '"]' + (el0.hasAttribute("data-v") ? '[data-v="' + attr(el0, "data-v") + '"]' : "");
      if (k === "zoom|fit") r.click('[data-mock-of="flow"] [data-act="zoom"][data-v="in"]');
      const before = r.elOf("#pg-body").innerHTML + r.elOf("#modal").innerHTML + r.all("#toasts > *").length + r.box.location.hash;
      r.click(sel);
      await r.flush();
      const after = r.elOf("#pg-body").innerHTML + r.elOf("#modal").innerHTML + r.all("#toasts > *").length + r.box.location.hash;
      assert.notEqual(after, before, hash + ": the control " + k + " does something");
      assert.deepEqual(r.registry.errors, [], hash + ": " + k + " throws nothing");
    }
    for (const sel of ["[data-ideas-flt]"]) for (const el of base.all('#pg-body [data-mock-of="' + id + '"] ' + sel)) {
      const r = open(hash), s2 = r.all('#pg-body [data-mock-of="' + id + '"] select[name="' + attr(el, "name") + '"]')[0], before = r.elOf("#pg-body").innerHTML;
      r.choose(s2, s2.querySelectorAll("option")[1].value);
      assert.notEqual(r.elOf("#pg-body").innerHTML, before, hash + ": the " + attr(el, "name") + " filter does something");
    }
  }
});
