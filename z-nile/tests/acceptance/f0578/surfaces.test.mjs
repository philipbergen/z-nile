// f0578 AC1, AC2 and AC11: the registry of surfaces in z-nile/app/index.html; one mock block per mock surface that holds its own
// data and reads no other block's (each block run alone, outside the page, renders, ticks and acts as in it), on code shared
// once in the kit, which holds no state; and each block shows on screen and does what today's page shows and does in its
// region (facts.mjs KEEPS, read off today's page by E14): its content, what each control does, where its links lead, typed
// input, its ticks (which replace no control), the one clock, its charts' widths and the narrow window. Run: ZN_APP_DIR=<z-nile/app> node --test surfaces.test.mjs. Reads the page; writes nothing.
import test from "node:test";
import assert from "node:assert/strict";
import vm from "node:vm";
import { readApp, inlineScripts, loadPage, parse, walk, textOf, measure, linksOf, effectOf } from "./page-harness.mjs";
import { SURFACES as WANT, LIVE_IDS, MOCK_IDS, OWNER, VIEWS, DETAILS, KIT_NAMES, KEEPS, ACTS, UNKNOWN, daemon } from "./facts.mjs";

const blocks = page => inlineScripts(page).filter(s => Object.prototype.hasOwnProperty.call(s.attrs, "data-mock"));
const routeOf = id => { const p = loadPage({ protocol: "file:" }); const r = p.json("SURFACES.find(s => s.id === " + JSON.stringify(id) + ")"); return r && r.route ? r.route : "#/approvals"; };
/** What the page's MOCK.render gives for each id, each on its own route, after `ticks` ticks of the page's own interval. */
const renders = (p, ids, ticks) => {
  p.tick(ticks);
  const out = {};
  for (const id of ids) { p.box.location.hash = routeOf(id); out[id] = String(p.run("MOCK.render(" + JSON.stringify(id) + ", parseRoute())")); }
  return out;
};
const isKit = s => s.attrs.id === "kit", isShell = s => s.attrs.id === "shell";
/* Every count and list below comes from the page's own registry (SURFACES) and live.js's table; facts.mjs holds f0578's own rows, which are checked by membership only. */
const REG = loadPage({ protocol: "file:" }).json("SURFACES");
const ownerOf = id => { const r = REG.find(s => s.id === id); return r && r.owner ? r.owner : null; };
const liveNow = async () => { const h = loadPage({ protocol: "http:", hash: "#/themes", live: true, facts: daemon() }); await h.flush(); return h.json("typeof LiveApp === 'undefined' || !LiveApp.result ? [] : Array.from(LiveApp.result.surfaces)"); };
const label = id => "Mock · " + (ownerOf(id) || "no ticket yet");
const inner = (p, id, hash) => { p.box.location.hash = hash || routeOf(id); return String(p.run("MOCK.inner(" + JSON.stringify(id) + ", parseRoute())")); };
/** A block's marks on screen (the view, the top bar and the overlays; not a dialog's or a toast's). */
const marksOf = (p, id) => p.all('[data-mock-of="' + id + '"]').filter(e => !e.closest("#modal") && !e.classList.contains("toast"));
const shown = (p, id) => marksOf(p, id).map(e => e.outerHTML).join("");
/** The context the design gives a block: the frozen { route, now, owner, paused, speed, narrow }. */
const ctxOf = (route, now, owner) => Object.freeze({ route, now, owner, paused: false, speed: 1, narrow: Object.freeze({ chat: false, queue: false }) });
/**
 * Runs one block outside the page: a fresh vm context holding the kit (its MOCK renamed away) and a recorder for MOCK.block,
 * with no document, window or location, a Date that throws when asked the time and a Math.random that throws. The factory is
 * called by hand and the block gets only the frozen { route, now, owner } the design gives a block's context.
 */
function bare(kit, block, id) {
  const box = vm.createContext({ __got: {} });
  vm.runInContext("const __D = Date; Date = function (...a) { if (!a.length) throw new Error('a block asked the clock'); return new __D(...a); }; Date.now = () => { throw new Error('a block asked the clock'); }; Date.UTC = __D.UTC; Math.random = () => { throw new Error('a block asked a random source'); };", box);
  vm.runInContext(kit.replace(/\nconst MOCK = /, "\nconst __KIT_MOCK = "), box);
  vm.runInContext("var MOCK = { block(id, f) { __got[id] = f; } };", box);
  vm.runInContext(block, box);
  const f = box.__got[id];
  assert.equal(typeof f, "function", id + ": its script hands MOCK.block its factory");
  return f();
}

test("AC1: index.html holds one registry of every surface with its id, title, where, route and owner", () => {
  const { page } = readApp();
  assert.match(page, /\nconst SURFACES = \[/, "the registry is declared as `const SURFACES = [` at the start of a line of the kit script");
  const p = loadPage({ protocol: "file:", hash: "#/stats" });
  const got = p.json("typeof SURFACES === 'undefined' ? null : SURFACES");
  assert.ok(Array.isArray(got), "index.html must declare the registry `const SURFACES = [...]` in its kit script");
  const ids = got.map(s => s && s.id);
  assert.equal(new Set(ids).size, ids.length, "surface ids are unique: " + ids.join(", "));
  for (const [id] of WANT) assert.ok(ids.includes(id), "the registry lists f0578's surface " + id);
  for (const s of got) {
    assert.match(s.id, /^[a-z0-9-]+(\.[a-z0-9-]+)?$/, "id grammar: <main> or <main>.<part>: " + s.id);
    assert.ok(typeof s.title === "string" && s.title.trim(), s.id + " has a title");
    assert.ok(typeof s.where === "string" && s.where.trim(), s.id + " says where it shows");
    if (Object.prototype.hasOwnProperty.call(OWNER, s.id)) assert.equal(s.owner, OWNER[s.id], s.id + " is owned by " + OWNER[s.id]);
    else assert.ok(s.owner === null || /^[fdc]\d{4}$/.test(s.owner), s.id + " has an owner that is a ticket id or none: " + s.owner);
    const main = s.id.split(".")[0];
    if (s.id.includes(".")) {
      assert.ok(ids.includes(main), s.id + " is a part of the registered surface " + main);
      assert.equal(s.route, got.find(x => x.id === main).route, s.id + " has its view's route");
      assert.ok(s.place === undefined || s.place === "top" || s.place === "body", s.id + ": a part's place is top or body");
    } else if (!Object.prototype.hasOwnProperty.call(OWNER, s.id)) assert.ok(s.route === null || (typeof s.route === "string" && s.route.startsWith("#/")), s.id + " has a route #/... or none (an overlay): " + s.route);
    else if (VIEWS.includes(s.id)) assert.equal(s.route, "#/" + s.id, s.id + " is opened at #/" + s.id);
    else if (DETAILS.includes(s.id)) assert.ok(typeof s.route === "string" && s.route.startsWith("#/" + s.id + "/"), s.id + " has a sample route #/" + s.id + "/...: " + s.route);
    else assert.equal(s.route, null, s.id + " is an overlay with no route");
  }
  // the page's surfaceOf names the registry row a route shows (the route's kind when the registry has it, else its view)
  const cases = [["{view:'tickets',kind:'list',id:null,x:null,tab:'rafts'}", "tickets"], ["{view:'tickets',kind:'list',id:null,x:null,tab:'tickets'}", "tickets"], ["{view:'tickets',kind:'ticket',id:'c0001',x:null}", "ticket"], ["{view:'workers',kind:'worker',id:'w',x:null}", "worker"], ["{view:'stats',kind:'stat',id:'s',x:null}", "stat"], ["{view:'workers',kind:null,id:null,x:null}", "workers"], ["{view:'coverage',kind:null,id:null,x:null}", "coverage"]];
  for (const [r, want] of cases) assert.equal(p.run("surfaceOf(" + r + ")"), want, "surfaceOf(" + r + ") is " + want);
  for (const [hash, view, kind] of [["#/rafts", "tickets", "list"], ["#/tickets", "tickets", "list"], ["#/coverage", "coverage", null], ["#/themes", "themes", null], ["#/board", "board", null]]) {
    p.box.location.hash = hash;
    const r = p.json("parseRoute()");
    assert.equal(r.view, view, hash + " opens the " + view + " view");
    assert.equal(r.kind, kind, hash + " has kind " + kind);
  }
});

test("AC2: each mock surface is one named block that holds its own data and reads no other block's, and live surfaces have none", async () => {
  const { page } = readApp();
  const bs = blocks(page);
  const named = bs.map(b => b.attrs["data-mock"]);
  const live = await liveNow();
  assert.deepEqual(Array.from(named).sort(), REG.map(s => s.id).filter(id => !live.includes(id)).sort(), "one <script data-mock=\"<id>\"> per registered surface that is not live, none for a live one");
  for (const id of LIVE_IDS) assert.ok(live.includes(id) && !named.includes(id), id + " is live (f0578 made it so): live.js holds it and its mock block is deleted");
  for (const id of MOCK_IDS) assert.ok(named.includes(id) || live.includes(id), id + " is a mock surface of f0578's: it has its block, or a later ticket made it live");
  const all = inlineScripts(page);
  const kit = all.find(isKit), shell = all.find(isShell);
  assert.ok(kit && shell, "the page has a <script id=\"kit\"> and a <script id=\"shell\">");
  assert.deepEqual(all.map(s => (isKit(s) ? "kit" : isShell(s) ? "shell" : "data-mock" in s.attrs ? "block" : "other")), ["kit"].concat(bs.map(() => "block"), ["shell"]), "the inline scripts are the kit, the blocks, then the shell, and nothing else");
  // the old shared generator is gone from the page's names, and the kit declares only its fixed names
  const p = loadPage({ protocol: "file:", hash: "#/stats" });
  for (const name of ["initSim", "simTick", "sim", "T", "WORKERS", "STACKS", "TRIBS", "POOL"])
    assert.equal(p.run("typeof " + name), "undefined", "the page has no shared mock name " + name);
  for (const m of kit.text.matchAll(/^(?:const|let|var|function|class)\s+([A-Za-z_$][\w$]*)/gm)) assert.ok(KIT_NAMES.includes(m[1]), "the kit declares only " + KIT_NAMES.join(", ") + ", not " + m[1]);
  const kbox = {};
  vm.createContext(kbox);
  vm.runInContext(kit.text, kbox);
  for (const n of Object.getOwnPropertyNames(kbox)) assert.ok(KIT_NAMES.includes(n), "running the kit alone adds only its fixed names, not " + n);
  // the kit holds no state: every value in it but MOCK is a function or frozen through; each part of KIT is a pure function of the
  // world it is handed, and two worlds built from it share no object (so the code is shared and the data is each block's own)
  const through = "(function f(o, d) { if (!o || typeof o !== 'object' || d > 6) return true; if (!Object.isFrozen(o)) return false; return Object.keys(o).every(k => f(o[k], d + 1)); })";
  for (const n of KIT_NAMES.filter(x => x !== "MOCK")) { const t = vm.runInContext("typeof " + n, kbox); assert.ok(t === "function" || vm.runInContext(through + "(" + n + ", 0)", kbox), "the kit's " + n + " is a function or frozen through, not state"); }
  assert.ok(vm.runInContext("Object.isFrozen(KIT) && Object.keys(KIT).length > 0 && Object.values(KIT).every(f => typeof f === 'function')", kbox), "KIT is frozen and each of its parts is a function");
  const shared = vm.runInContext("(() => { const a = world(), b = world(), out = []; for (const n of Object.keys(KIT)) { let x, y; try { x = a[n]; y = b[n]; } catch (e) { continue; } if (x && (typeof x === 'object' || typeof x === 'function') && x === y) out.push(n); } return out.join(' '); })()", kbox);
  assert.equal(shared, "", "two worlds share no object: the data is each block's own");
  for (const b of bs) {
    const id = b.attrs["data-mock"];
    const text = b.text.trim();
    assert.ok(text.startsWith('MOCK.block("' + id + '", () => {') && text.endsWith("});"), id + ": the block's whole body is one MOCK.block(\"" + id + "\", () => { ... }) call");
    let arr = null;
    try { arr = vm.runInNewContext("[" + text.slice(('MOCK.block("' + id + '",').length, -2) + "\n]", {}); } catch (e) { arr = null; }
    assert.ok(Array.isArray(arr) && arr.length === 1 && typeof arr[0] === "function", id + ": the block's one argument after its id is its factory function, and nothing follows the call");
  }
  // each block run outside the page, with only the kit and the context the design gives it, renders, ticks and acts as it does
  // in the page: a block that reads the page, the shell's state, the clock, a random source, MOCK or anything shared through
  // its context throws or differs here
  const full = loadPage({ protocol: "file:" });
  full.tick(40);
  for (const b of bs) {
    const id = b.attrs["data-mock"], hash = routeOf(id);
    let B;
    assert.doesNotThrow(() => { B = bare(kit.text, b.text, id); }, id + ": its factory runs with only the kit");
    full.box.location.hash = hash;
    const route = Object.freeze(full.json("parseRoute()"));
    let now = 0;
    const ctx = () => ctxOf(route, now, ownerOf(id));
    let html;
    assert.doesNotThrow(() => { B.render(ctx()); for (let k = 0; k < 40; k++) { now += 500; if (typeof B.tick === "function" && B.tick(500, ctx())) B.render(ctx()); } html = B.render(ctx()); }, id + ": outside the page it renders and ticks with only its context");
    assert.equal(html, inner(full, id, hash), id + ": outside the page, after 40 ticks, it renders what the page's block renders");
    for (const m of html.matchAll(/data-fill="([^"]+)"/g)) assert.ok(String(B.fill(m[1], 640, ctx())) === String(full.run("MOCK.fill(" + JSON.stringify(id) + "," + JSON.stringify(m[1]) + ", 640, parseRoute())")), id + ": outside the page it fills " + m[1] + " as the page's block does");
    if (ACTS[id]) {
      const [name, data] = ACTS[id];
      assert.doesNotThrow(() => { B.act(name, Object.assign({}, data), ctx()); html = B.render(ctx()); }, id + ": outside the page it does " + name);
      full.box.location.hash = hash;
      full.run("MOCK.act(" + JSON.stringify(id) + "," + JSON.stringify(name) + "," + JSON.stringify(data) + ", parseRoute())");
      assert.equal(html, inner(full, id, hash), id + ": after " + name + " it renders what the page's block renders");
    }
  }
  // rendering, ticking and acting on every block adds no global name, and an act on one block changes no other block
  const before = new Set(Object.getOwnPropertyNames(p.box));
  renders(p, named, 40);
  for (const [id, [n, d]] of Object.entries(ACTS).filter(([x]) => named.includes(x))) {
    const others = Object.fromEntries(named.filter(x => x !== id).map(x => [x, inner(p, x)]));
    p.box.location.hash = routeOf(id);
    p.run("MOCK.act(" + JSON.stringify(id) + "," + JSON.stringify(n) + "," + JSON.stringify(d) + ", parseRoute())");
    for (const x of Object.keys(others)) assert.equal(inner(p, x), others[x], "an act on " + id + " (" + n + ") leaves " + x + " as it was");
  }
  assert.deepEqual(Object.getOwnPropertyNames(p.box).filter(n => !before.has(n)), [], "blocks add no global names when they render, tick and act");
  // piecemeal: each block with only the kit and the shell renders as it does among all; without it, every other block is unchanged
  const all40 = renders(loadPage({ protocol: "file:" }), named, 40);
  for (const id of named) {
    const alone = loadPage({ protocol: "file:", only: s => isKit(s) || isShell(s) || s.attrs["data-mock"] === id });
    assert.deepEqual(alone.registry.errors, [], id + ": the page runs with only the kit, this block and the shell");
    assert.equal(renders(alone, [id], 40)[id], all40[id], id + ": alone, after 40 ticks, it renders as it does among all");
    const without = loadPage({ protocol: "file:", only: s => s.attrs["data-mock"] !== id });
    assert.deepEqual(without.registry.errors, [], id + ": the page runs without this block");
    const r = renders(without, named, 40);
    let nl = null; walk(parse(r[id]), n => { if (!nl && n.attrs && n.attrs["data-not-live"] === id) nl = n; });
    assert.ok(nl && textOf(nl).includes((ownerOf(id) || "no ticket yet") + " not live yet"), id + ": without its block the surface says '" + (ownerOf(id) || "no ticket yet") + " not live yet'");
    for (const other of named) if (other !== id) assert.equal(r[other], all40[other], "without " + id + ", " + other + " renders as before");
  }
  // the kit's shared constants can be frozen and nothing changes: no block writes them
  const frozen = loadPage({ protocol: "file:", after: (s, box) => { if (isKit(s)) vm.runInContext("(function f(o){ if (o && typeof o === 'object' && !Object.isFrozen(o)) { Object.freeze(o); for (const k of Object.keys(o)) f(o[k]); } })({ I, WSTATE, SURFACES })", box); } });
  assert.deepEqual(frozen.registry.errors, [], "the page runs with the kit's constants frozen");
  assert.deepEqual(renders(frozen, named, 40), all40, "with the kit's constants frozen every block renders as before");
});

test("AC11: each mock block shows and does what today's mock does: its content, its acts and typed input, its ticks, its not-found line and a reset", async () => {
  const { page } = readApp();
  const named = blocks(page).map(b => b.attrs["data-mock"]), live = await liveNow();
  /* f0578's blocks: those of its mock surfaces that a later ticket has not made live. Blocks added since are held to the registry rules of AC2, not to f0578's day-one content. */
  const kept = Object.keys(KEEPS).filter(k => named.includes(k.split("@")[0])), keptIds = kept.filter(k => !k.includes("@"));
  for (const id of Object.keys(KEEPS).filter(k => !k.includes("@"))) assert.ok(named.includes(id) || live.includes(id), id + ": f0578's block is still a block, or a later ticket made its surface live");
  for (const id of MOCK_IDS.filter(x => named.includes(x))) assert.ok(KEEPS[id], "today's page names the content of the block " + id);
  // what today's page showed in each block's region is on screen, inside the block's marks, after the same 40 ticks
  /* a key's state: its route after 40 ticks, then its steps clicked in the block's marks (Talk: the first Talk control of Tickets) */
  const open = (key, ticks = 40) => {
    const id = key.split("@")[0], k = KEEPS[key], p = loadPage({ protocol: "file:", hash: k.route });
    p.tick(ticks); p.runTimers(0);
    for (const s of k.steps || []) {
      if (s === "talk") p.click(p.all('[data-mock-of="tickets"] [data-act="talk"]')[0]);
      else if (s.startsWith("type ")) { const [, sel, text] = /^type (.+) (\S+)$/.exec(s); p.click(marksOf(p, id).map(m => m.querySelector(sel)).find(Boolean)); p.type(text); }
      else p.click(marksOf(p, id).map(m => (m.matches(s) ? m : m.querySelector(s))).find(Boolean) || p.elOf(s));
      p.runTimers(0);
    }
    return p;
  };
  const rootsOf = (p, key) => (KEEPS[key].region === "dialog" ? p.all("#modal [data-mock-of]") : marksOf(p, key.split("@")[0]));
  const region = (p, key) => rootsOf(p, key).map(e => e.outerHTML).join("");
  const control = (p, key, act, v) => rootsOf(p, key).map(r => [r].concat(r.querySelectorAll('[data-act="' + act + '"]'))).flat().find(e => e.dataset && e.dataset.act === act && (e.dataset.v || e.dataset.i || "") === v);
  /* at least today's kinds of change; a change elsewhere on the screen ("other") is asked for only when it was all the control did */
  const kinds = (key, act, v, kind, got) => { const want = kind.split("+").filter(k => k !== "other"); for (const k of want.length ? want : ["other"]) assert.ok(got.split("+").includes(k), key + ": " + act + (v ? "=" + v : "") + " does what today's did (" + kind + "), not " + got); };
  // a key whose steps open Talk needs tickets and talk still mock
  const stepsOk = key => { const s = KEEPS[key].steps || []; return !(s.includes("talk") && (live.includes("talk") || live.includes("tickets") || live.includes("terminal"))); };
  for (const key of kept.filter(stepsOk)) {
    const k = KEEPS[key], p = open(key), html = region(p, key), m = measure(html);
    assert.deepEqual(p.registry.errors, [], key + ": no error on " + k.route);
    for (const f of ["headings", "columns", "buttons", "acts", "fields"]) for (const x of k[f]) assert.ok(m[f].includes(x), key + ": on " + k.route + " its marks keep today's " + f.replace(/s$/, "") + " '" + x + "'");
    assert.ok(m.rows >= k.rows, key + ": " + m.rows + " table rows, today " + k.rows);
    assert.ok(m.text >= 0.9 * k.text, key + ": " + m.text + " characters of text, today " + k.text);
    // its links lead where today's did
    const to = linksOf(html);
    for (const l of k.links || []) assert.ok(to.includes(l), key + ": its links still lead to " + l + " pages, as today's did (now: " + to.join(", ") + ")");
  }
  // each control does what today's did there: one click from the same state on a fresh page makes at least today's kinds of change
  // an effect whose kind includes "other" needs the other end still mock (a later-live surface changes cross-block results)
  const otherOk = kind => !/\bother\b/.test(kind) || !MOCK_IDS.some(id => live.includes(id));
  for (const key of kept.filter(stepsOk)) for (const [act, v, kind] of KEEPS[key].effects || []) {
    if (kind === "none" || kind === "missing" || !otherOk(kind)) continue;
    const p = open(key, KEEPS[key].effectTicks), el = control(p, key, act, v);
    assert.ok(el, key + ": its marks hold today's control " + act + (v ? "=" + v : ""));
    kinds(key, act, v, kind, await effectOf(p, () => region(p, key), el));
  }
  // a tick changes marks in place: a control held from before 10 ticks is still on screen, and a click on it then does what it did
  for (const key of kept.filter(x => KEEPS[x].moves && stepsOk(x))) for (const [act, v, kind] of (KEEPS[key].effects || []).filter(e => e[2] !== "none" && otherOk(e[2]))) {
    const p = open(key, KEEPS[key].effectTicks), el = control(p, key, act, v);
    p.tick(10);
    assert.ok(el && el.isConnected, key + ": 10 ticks leave its control " + act + (v ? "=" + v : "") + " on screen: a tick replaces no control");
    kinds(key, act, v, kind, await effectOf(p, () => region(p, key), el));
  }
  // each block moves on screen in 40 ticks of the page's interval exactly when today's region did, and a tick writes only marks
  for (const id of keptIds.filter(x => x !== "talk" && x !== "terminal" && stepsOk(x))) {
    const p = loadPage({ protocol: "file:", hash: KEEPS[id].route }), t0 = shown(p, id), w0 = p.registry.writes.length;
    p.tick(40);
    if (KEEPS[id].moves) assert.notEqual(shown(p, id), t0, id + ": 40 ticks of the page's own interval move it on screen");
    else assert.equal(shown(p, id), t0, id + ": 40 ticks leave it as it was");
    for (const w of p.registry.writes.slice(w0).filter(x => x.connected)) assert.ok(!["#view", "#pg-h", "#pg-body", "#rail", "#top"].includes(w.key), id + ": a tick redraws marks only, never " + w.key);
    assert.deepEqual(p.registry.fetches, [], id + ": nothing is fetched");
  }
  // the ruling of approvals.actions is the ruling only: none of the walkthrough around it (f0437's, live) is made up beside it
  if (!live.includes("approvals.actions")) {
    const ap = loadPage({ protocol: "file:", hash: "#/approvals" }), act = shown(ap, "approvals.actions"), words = textOf(parse(act));
    for (const w of ["What this is", "What you asked for", "What was built", "The guesses", "An example of the difference", "Where it came up", "What was open"]) assert.ok(!words.includes(w), "approvals.actions does not show the walkthrough's '" + w + "'");
    assert.ok(!/class="(w-top|w-title|gfacts|example|opts|asked|outs|costline)"/.test(act), "approvals.actions holds no part of the walkthrough");
  }
  // the worker page's mark is its fixed panel itself, so the outline surrounds the panel
  if (!live.includes("worker")) {
    const wk = loadPage({ protocol: "file:", hash: KEEPS.worker.route }), panel = wk.elOf("#pg-body .wdetail");
    assert.ok(panel.getAttribute("data-mock-of") === "worker" && panel.classList.contains("mock-mark") && panel.firstElementChild.classList.contains("mock-label") && panel.firstElementChild.textContent === label("worker"), "the worker panel carries its own mark and label");
  }
  // Pause and the speed are one clock for every block: paused, no simulation moves; at speed 4 the clock runs four times as fast
  if (!live.includes("stats")) {
    const SIMS = ["workers.queue", "worker", "queue", "stats", "stat", "event", "tickets", "guess"].filter(x => !live.includes(x));
    const c = loadPage({ protocol: "file:", hash: "#/stats" });
    c.tick(4);
    c.click('[data-mock-of="stats"] [data-act="sim-toggle"]');
    const still = Object.fromEntries(SIMS.map(x => [x, inner(c, x)]));
    c.tick(20);
    for (const x of SIMS) assert.equal(inner(c, x), still[x], "Pause on Stats pauses " + x + " too");
    c.go("#/stats");
    assert.ok(/Resume/.test(textOf(parse(shown(c, "stats")))), "Stats then offers Resume");
    c.click('[data-mock-of="stats"] [data-act="sim-toggle"]');
    c.click('[data-mock-of="stats"] [data-act="sim-speed"][data-v="4"]');
    const secs = () => { const t = c.elOf('[data-mock-of="stats"] #clock').textContent.replace(" PT", "").split(":").map(Number); return t[0] * 3600 + t[1] * 60 + t[2]; };
    const t0 = secs();
    c.tick(2);
    assert.equal(secs() - t0, 4, "at speed 4, two ticks of 500 ms move the clock 4 seconds");
  }
  // the blocks' simulations stay one: after an approval, a takeover, a send-back and 60 ticks at speed 4, every event, worker and
  // queue link any block shows leads to a page that has it
  if (!["approvals.actions", "stats", "workers.queue", "worker", "guess", "tickets", "queue", "event", "stat"].some(x => live.includes(x))) {
    const f = loadPage({ protocol: "file:", hash: "#/approvals" });
    for (let i = 0; i < 3; i++) { f.click('[data-mock-of="approvals.actions"] [data-act="g"][data-i="' + i + '"]'); f.click('[data-mock-of="approvals.actions"] [data-act="fine"]'); }
    f.click('[data-mock-of="approvals.actions"] [data-act="approve"]');
    f.click('#modal [data-act="yes-approve"]');
    f.go("#/stats");
    f.click('[data-mock-of="stats"] [data-act="sim-speed"][data-v="4"]');
    f.tick(30);
    // a worker the blocks link to that has lost its heartbeat offers a takeover, which is taken
    const wids = new Set();
    for (const x of ["stats", "workers.queue", "queue", "tickets"]) for (const m of inner(f, x).matchAll(/href="#\/worker\/([^"]+)"/g)) wids.add(m[1]);
    const queued = () => new Set([...inner(f, "workers.queue").matchAll(/href="#\/queue\/([^"]+)"/g)].map(m => m[1]));
    const before = queued();
    let took = false;
    for (const id of wids) {
      f.go("#/worker/" + id);
      const take = f.all('[data-mock-of="worker"] [data-act="takeover"]')[0];
      if (take) { f.click(take); f.click('#modal [data-act="yes-takeover"]'); took = true; break; }
    }
    assert.ok(took, "one of the " + wids.size + " workers the blocks link to offers a takeover, and it is taken");
    assert.ok([...queued()].some(k => !before.has(k)), "the work taken over is back in the Workers queue, another block, as in today's one simulation");
    f.go("#/guess/f0421/1");
    f.click('[data-mock-of="guess"] [data-act="sb-ticket"]');
    f.click('#modal input[name="sbstage"]');
    f.click('#modal #sb-msg'); f.type("again");
    f.fire("submit", f.elOf('#modal form[data-form="sendback"]'));
    f.tick(30);
    const NO = { event: "There is no event", worker: "There is no worker", queue: "This entry is no longer in the queue" }, seen = new Set();
    for (const x of ["stats", "workers.queue", "worker", "queue", "event", "stat", "tickets", "guess"]) for (const m of inner(f, x).matchAll(/href="#\/(event|worker|queue)\/([^"]+)"/g)) seen.add(m[1] + "/" + m[2]);
    assert.ok(seen.size > 5, "the blocks link to events, workers and queue entries (" + seen.size + ")");
    for (const l of seen) { const [kind] = l.split("/"); assert.ok(!inner(f, kind, "#/" + l).includes(NO[kind]), "#/" + l + ", linked from a block, has its page"); }
  }
  // charts are drawn at their element's width, again after a resize; a narrow window starts the conversation closed, as today
  if (!live.includes("stats") && !live.includes("approvals.chat")) {
    const g = loadPage({ protocol: "file:", hash: "#/stats" }), charts = g.all('[data-mock-of="stats"] [data-fill]');
    assert.ok(charts.length > 0 && charts.every(e => /<svg/.test(e.innerHTML)), "every chart of Stats is drawn");
    assert.ok(/\b640\b/.test(charts[0].innerHTML), "a chart is drawn at its element's width (640 in the harness)");
    charts[0].clientWidth = 900;
    g.resize({});
    assert.ok(charts[0].isConnected && /\b900\b/.test(charts[0].innerHTML) && !/\b640\b/.test(charts[0].innerHTML), "after a resize it is drawn at its new width, 900");
    const wide = loadPage({ protocol: "file:", hash: "#/approvals" }), narrow = loadPage({ protocol: "file:", hash: "#/approvals", media: { "(max-width:1180px)": true } });
    assert.equal(wide.all('[data-mock-of="approvals.chat"] #chat-in').length, 1, "a wide window shows the conversation open");
    assert.equal(narrow.all('[data-mock-of="approvals.chat"] #chat-in').length, 0, "a window 1180 px or narrower starts it closed");
    narrow.click('[data-mock-of="approvals.chat"] [data-act="chat"]');
    assert.equal(narrow.all('[data-mock-of="approvals.chat"] #chat-in').length, 1, "and its Conversation control opens it");
  }
  // an id the made-up data does not hold gets today's answer
  for (const [id, [hash, words]] of Object.entries(UNKNOWN).filter(([x]) => named.includes(x))) {
    const p = loadPage({ protocol: "file:", hash });
    assert.ok(textOf(parse(shown(p, id))).includes(words), id + ": " + hash + " says '" + words + "'");
  }
  // typing in the Tickets search: the field keeps its value, caret and focus, the list narrows, and nothing else is redrawn
  if (live.includes("tickets")) { /* skip: tickets is live */ } else {
  const q = loadPage({ protocol: "file:", hash: "#/tickets" });
  const search = q.elOf('[data-mock-of="tickets"] [data-tkf="q"]');
  const rows = () => q.all('[data-mock-of="tickets"] #tk-res tr').length;
  const n0 = rows();
  q.click(search);
  assert.ok(q.doc.activeElement === search, "a click puts the caret in the search box");
  const w0 = q.registry.writes.length;
  q.type("c02");
  assert.ok(q.doc.activeElement === search, "typing leaves focus in the same field: the field is never redrawn");
  assert.equal(search.value, "c02", "the field holds what was typed, in order");
  assert.equal(search.selectionStart, 3, "the caret stays after the typed text");
  assert.ok(rows() < n0, "the list narrows as you type (" + n0 + " rows, then " + rows() + ")");
  for (const w of q.registry.writes.slice(w0).filter(x => x.connected)) assert.ok(/^\[data-region=/.test(w.key), "typing redraws only the block's regions, not " + w.key);
  q.click(search);
  assert.equal(search.value, "c02", "a click on the field is not an act: it keeps its value");
  q.tick(40);
  assert.ok(q.doc.activeElement === search && search.value === "c02" && search.selectionStart === 3, "40 ticks leave the field, its value, its caret and its focus alone");
  const n1 = rows();
  q.choose('[data-mock-of="tickets"] [data-tkf="stage"]', "design");
  assert.equal(q.doc.activeElement.dataset.k, "tkf-stage", "after a choice, focus is back on the stage control");
  assert.ok(rows() <= n1, "choosing a stage narrows the list");
  q.click('[data-mock-of="tickets"] [data-act="tk-tab"][data-v="rafts"]');
  q.runTimers(0);
  assert.equal(q.box.location.hash, "#/tickets/rafts", "the Rafts tab routes to #/tickets/rafts");
  }
  // a click on a mock act redraws its mark: the tributary chip is pressed
  if (!live.includes("approvals.filter") && !live.includes("approvals.actions") && !live.includes("approvals.chat") && !live.includes("talk") && !live.includes("terminal") && !live.includes("tickets") && !live.includes("stats")) {
  const a = loadPage({ protocol: "file:", hash: "#/approvals" });
  a.click('#top [data-mock-of="approvals.filter"] [data-act="trib"][data-v="worker"]');
  assert.equal(a.elOf('#top [data-mock-of="approvals.filter"] [data-v="worker"]').getAttribute("aria-pressed"), "true", "the chosen tributary chip shows pressed");
  // Send back: the dialog opens marked with its owner, typing in it keeps the field, the stage is chosen, the form never submits the page
  a.click('[data-mock-of="approvals.actions"] [data-act="sendback"]');
  const modal = a.elOf("#modal");
  assert.equal(modal.hidden, false, "Send back opens the dialog");
  const mk = modal.querySelector('section[data-mock-of="approvals.actions"]');
  assert.ok(mk && mk.getAttribute("data-owner") === ownerOf("approvals.actions") && mk.querySelector(".mock-label").textContent === label("approvals.actions"), "the dialog is a mark of approvals.actions with its owner and label");
  const msg = modal.querySelector("#sb-msg");
  a.click(msg);
  a.type("Redo the parser");
  assert.ok(a.doc.activeElement === msg && msg.value === "Redo the parser", "typing in the dialog keeps the field and its focus");
  a.click(modal.querySelector('input[name="sbstage"][value="design"]'));
  assert.equal(modal.querySelector("#sb-msg").value, "Redo the parser", "choosing the stage keeps the instruction typed");
  const ev = a.fire("submit", modal.querySelector('form[data-form="sendback"]'));
  assert.ok(ev.defaultPrevented, "the shell keeps a mock form from submitting the page");
  assert.ok(/--stage design --note "Redo the parser"/.test(modal.textContent), "the dialog then shows the command the send-back stands for: " + modal.textContent.slice(0, 200));
  a.click(modal.querySelector('[data-act="close"]'));
  assert.equal(a.elOf("#modal").hidden, true, "Done closes the dialog");
  // Enter in the chat box sends what was typed and leaves the box focused and empty
  const box = a.elOf('[data-mock-of="approvals.chat"] #chat-in');
  a.click(box);
  a.type("TYPED-CHAT-9");
  a.press("Enter");
  assert.ok(textOf(parse(shown(a, "approvals.chat"))).includes("TYPED-CHAT-9"), "Enter in the chat box sends the typed text");
  assert.ok(a.doc.activeElement.id === "chat-in" && a.doc.activeElement.value === "", "the chat box is focused again, and empty");
  // Talk and the terminal: the Talk control opens Talk marked with its owner, Open in terminal opens the terminal, close empties it
  const t = loadPage({ protocol: "file:", hash: "#/tickets" });
  t.click(t.all('[data-mock-of="tickets"] [data-act="talk"]')[0]);
  const pop = t.elOf("#pop").querySelector('section[data-mock-of="talk"]');
  assert.ok(pop && pop.getAttribute("data-owner") === ownerOf("talk") && pop.querySelector(".mock-label").textContent === label("talk"), "the Talk control opens Talk in #pop, marked with its owner");
  t.click('#pop [data-act="term-open"]');
  const term = t.elOf("#term").querySelector('section[data-mock-of="terminal"]');
  assert.ok(term && term.getAttribute("data-owner") === "none" && /context loaded:/.test(term.textContent), "Open in terminal opens the terminal in #term, marked, with no owner");
  assert.ok(t.elOf("#pop").querySelector("[data-mock-of]") === null, "Talk closes when the terminal opens");
  t.click('#term [data-act="term-close"]');
  assert.ok(t.elOf("#term").querySelector("[data-mock-of]") === null, "closing the terminal empties it");
  // the menu's reset gives the first render back
  const r = loadPage({ protocol: "file:", hash: "#/stats" }), first = r.elOf("#pg-body").innerHTML;
  r.tick(40);
  assert.notEqual(r.elOf("#pg-body").innerHTML, first, "the stats block moved");
  r.click('[data-act="menu"]');
  r.click('[data-act="ctl-reset"]');
  assert.equal(r.elOf("#pg-body").innerHTML, first, "the menu's reset gives the first render back");
  }
});
