"use strict";
// f0578: the gate's checks of the app page and its live layer, as rules over the page's own registry (SURFACES) and live.js's own
// table (LiveApp.result.surfaces), never over today's list. Usage: node app-surfaces.node.js <app folder> <repository root> [page|surfaces]
// Prints "ok" and exits 0, or one "FAIL <rule> <what>" line per problem and exits 1. Reads the app and the tracker's folders; writes nothing.
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const H = require("./app-page-harness.js");

const [app, root, part] = process.argv.slice(2);
if (!app || !root) { console.error("usage: node app-surfaces.node.js <app folder> <repository root> [page|surfaces]"); process.exit(2); }
const fails = [];
const fail = line => { if (!fails.includes(line)) fails.push(line); };
const { page, live } = H.readApp(app);

/* ---- page: esc, the two token blocks, the mark's colours */
const KIT_NAMES = ["esc", "pl", "I", "ic", "mono", "fmtDur", "ptTime", "money", "WSTATE", "prng", "KIT", "world", "SURFACES", "MOCK"];
const lum = h => { const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4))); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const hueSat = h => { const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255); const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn; if (!d) return [0, 0]; let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4; H *= 60; if (H < 0) H += 360; const L = (mx + mn) / 2; return [H, (d / (1 - Math.abs(2 * L - 1))) * 100]; };
function checkPage() {
  if (!/const esc = (s => String\(s == null[^\n]*);\n/.test(page)) fail("FAIL esc: esc is not the one line `const esc = s => String(s == null ...` every page test evaluates");
  const blocks = { root: /:root\{([^}]*)\}/.exec(page), dark: /\[data-theme="dark"\]\{([^}]*)\}/.exec(page) };
  const tok = {};
  for (const [k, m] of Object.entries(blocks)) {
    if (!m) { fail("FAIL tokens " + (k === "root" ? ":root" : "[data-theme=\"dark\"]") + ": the colour block is missing"); continue; }
    tok[k] = {};
    for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]*)\b/g)) {
      if (!/^#[0-9a-fA-F]{6}$/.test(t[2])) fail("FAIL tokens " + t[1] + ": " + t[2] + " in the " + k + " block is not six-digit hex");
      else tok[k][t[1]] = t[2].toLowerCase();
    }
  }
  for (const k of Object.keys(tok)) {
    const T = tok[k];
    for (const n of ["--mock", "--mock-bg"]) if (!T[n]) fail("FAIL colours " + n + ": missing from the " + k + " block");
    if (!T["--mock"] || !T["--mock-bg"]) continue;
    const pairs = [["--mock", "--mock-bg"], ["--mock", "--bg"], ["--mock", "--surface"], ["--mock", "--surface-2"], ["--mock", "--tint"], ["--text", "--mock-bg"], ["--text-2", "--mock-bg"]];
    for (const [a, b] of pairs) if (T[a] && T[b] && ratio(T[a], T[b]) < 4.5) fail("FAIL colours " + a + " on " + b + ": " + ratio(T[a], T[b]).toFixed(2) + " < 4.5 in the " + k + " block");
    for (const n of ["--mock", "--mock-bg"]) { const [h, s] = hueSat(T[n]); if (h >= 235 && h <= 322 && s >= 15) fail("FAIL colours " + n + ": " + T[n] + " is purple (hue " + Math.round(h) + ") in the " + k + " block"); }
  }
}

/* ---- surfaces */
const DONE = id => fs.existsSync(path.join(root, ".trackers", "z-nile", "issues", "done", id));
const KNOWN = id => ["", "active", "done"].some(f => fs.existsSync(path.join(root, ".trackers", "z-nile", "issues", f, id)));
const kindOf = route => (route ? (route.replace(/^#\/?/, "").split("/")[0] || "") : "");
function stubFacts(reg) {
  const ids = new Set(["c0001"]), tribs = new Set(["alpha"]);
  for (const r of reg) { if (!r.route) continue; const p = r.route.replace(/^#\/?/, "").split("/"); if (p.length >= 2) { if (p[0] === "tributary") tribs.add(decodeURIComponent(p[1])); else ids.add(decodeURIComponent(p[1])); } }
  const units = Array.from(ids).map(id => ({ id, kind: id[0] === "R" ? "raft" : "ticket", title: "Unit " + id, project: "z-nile", state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: [], problem: "P", solution: "S", design: [] }));
  return {
    "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units } },
    "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: Array.from(tribs).map(t => ({ id: t, title: t, purpose: "", units: [] })) } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
  };
}
const marks = html => { const out = []; H.walk(H.parse(html), n => { if (n.attrs && n.attrs["data-mock-of"] !== undefined) out.push(n); }); return out; };
const inSlot = n => H.within(n, x => x.attrs && x.attrs["data-slot"] !== undefined);
async function checkSurfaces() {
  const scripts = H.inlineScripts(page);
  const blocks = scripts.filter(s => Object.prototype.hasOwnProperty.call(s.attrs, "data-mock"));
  const kit = scripts.find(s => s.attrs.id === "kit"), shell = scripts.find(s => s.attrs.id === "shell");
  if (!kit || !shell) { fail("FAIL script: the page needs a <script id=\"kit\"> and a <script id=\"shell\">"); return; }
  scripts.forEach((s, i) => { if (s !== kit && s !== shell && !blocks.includes(s)) fail("FAIL script " + i + ": an inline script that is neither the kit, the shell nor a data-mock block"); });
  const f0 = H.loadPage({ dir: app, protocol: "file:" });
  if (f0.registry.errors.length) fail("FAIL errors file: " + f0.registry.errors[0]);
  const reg = f0.json("typeof SURFACES === 'undefined' ? [] : SURFACES") || [];
  if (!reg.length) { fail("FAIL registry: index.html declares no SURFACES"); return; }
  const ids = reg.map(r => r.id), row = id => reg.find(r => r.id === id), routeOf = id => { const r = row(id); return r && r.route ? r.route : "#/approvals"; }, ownerLabel = id => (row(id).owner || "no ticket yet");
  const facts = stubFacts(reg);
  const h0 = H.loadPage({ dir: app, protocol: "http:", hash: "#/themes", live: true, facts });
  await h0.flush();
  const registered = h0.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || [];
  const blockIds = blocks.map(b => b.attrs["data-mock"]);
  for (const id of blockIds) if (!ids.includes(id)) fail("FAIL unknown " + id + ": a data-mock block the registry does not list");
  for (const id of registered) if (!ids.includes(id)) fail("FAIL unknown " + id + ": live.js registers an id the registry does not list");
  for (const r of reg) {
    if (r.owner && !KNOWN(r.owner)) fail("FAIL owner " + r.id + " (" + r.owner + " names no ticket in issues/, issues/active/ or issues/done/)");
    if (r.owner && DONE(r.owner) && !registered.includes(r.id)) fail("FAIL done-owner " + r.id + " (" + r.owner + " is done)");
    if (registered.includes(r.id) && blockIds.includes(r.id)) fail("FAIL live-block " + r.id + ": a live surface still has its mock block");
    if (!registered.includes(r.id) && !blockIds.includes(r.id)) fail("FAIL neither " + r.id + ": no mock block and no live renderer");
  }
  /* the blocks' shape and the kit's inertness */
  for (const b of blocks) {
    const id = b.attrs["data-mock"], text = b.text.trim(), head = 'MOCK.block("' + id + '", () => {';
    let ok = text.startsWith(head) && text.endsWith("});");
    if (ok) { try { const a = vm.runInNewContext("[" + text.slice(('MOCK.block("' + id + '",').length, -2) + "\n]", {}); ok = Array.isArray(a) && a.length === 1 && typeof a[0] === "function"; } catch (e) { ok = false; } }
    if (!ok) fail("FAIL block-shape " + id + ": its body is not one MOCK.block(\"" + id + "\", () => { ... }) call");
  }
  for (const m of kit.text.matchAll(/^(?:const|let|var|function|class)\s+([A-Za-z_$][\w$]*)/gm)) if (!KIT_NAMES.includes(m[1])) fail("FAIL kit " + m[1] + ": the kit may declare only " + KIT_NAMES.join(", "));
  { const box = {}; vm.createContext(box); const before = new Set(Object.getOwnPropertyNames(box)); try { vm.runInContext(kit.text, box); } catch (e) { fail("FAIL kit: it does not run alone: " + e.message); } for (const n of Object.getOwnPropertyNames(box)) if (!before.has(n) && !KIT_NAMES.includes(n)) fail("FAIL kit " + n + ": the kit may declare only " + KIT_NAMES.join(", "));
    /* the kit holds no state: each of its values is a function or frozen through, and each part of KIT is a function */
    const frozenThrough = "(function f(o, d) { if (!o || typeof o !== 'object' || d > 6) return true; if (!Object.isFrozen(o)) return false; return Object.keys(o).every(k => f(o[k], d + 1)); })";
    for (const n of KIT_NAMES.filter(x => x !== "MOCK")) {
      let t = "undefined"; try { t = vm.runInContext("typeof " + n, box); } catch (e) { t = "undefined"; }
      if (t !== "undefined" && t !== "function" && !vm.runInContext(frozenThrough + "(" + n + ", 0)", box)) fail("FAIL kit-state " + n + ": a kit value that is not frozen through is state every block would share");
    }
    try { for (const n of vm.runInContext("typeof KIT === 'object' && KIT ? Object.keys(KIT) : []", box)) if (vm.runInContext("typeof KIT[" + JSON.stringify(n) + "]", box) !== "function") fail("FAIL kit-state " + n + ": a part of KIT is not a function of the world it is handed"); } catch (e) { fail("FAIL kit-state KIT: " + e.message); }
    /* the shared code shrinks as blocks go: each part of KIT and each helper is used by a block, the shell, live.js or a used part */
    try {
      const parts = vm.runInContext("typeof KIT === 'object' && KIT ? Object.keys(KIT).map(n => [n, String(KIT[n])]) : []", box), src = Object.fromEntries(parts);
      const helpers = KIT_NAMES.filter(n => !["KIT", "world", "SURFACES", "MOCK"].includes(n) && vm.runInContext("typeof " + n, box) !== "undefined");
      const hsrc = Object.fromEntries(helpers.map(n => [n, String(vm.runInContext("typeof " + n + " === 'function' ? String(" + n + ") : ''", box))]));
      const at = kit.text.indexOf("\nconst world = ");
      /* from each block, never through a part it overrides (a top-level `$w.<name> = ...;` of its own); then the shell, live.js and
         the kit's own world() and MOCK */
      const used = new Set();
      const walkFrom = (root, over) => {
        const got = new Set(), todo = [root];
        while (todo.length) {
          const t = todo.pop();
          for (const m of t.matchAll(/\$w\.([A-Za-z_$][\w$]*)/g)) if (src[m[1]] !== undefined && !got.has(m[1]) && !over.has(m[1])) { got.add(m[1]); todo.push(src[m[1]]); }
          for (const h of helpers) if (!got.has(h) && new RegExp("(?<![\\w$.])" + h.replace(/\$/g, "\\$") + "(?![\\w$])").test(t)) { got.add(h); todo.push(hsrc[h]); }
        }
        got.forEach(n => used.add(n));
      };
      for (const b of blocks) walkFrom(b.text, new Set(Array.from(b.text.matchAll(/^\s{0,2}\$w\.([A-Za-z_$][\w$]*) = /gm), m => m[1])));
      for (const t of [shell.text, live, at >= 0 ? kit.text.slice(at) : ""]) walkFrom(t, new Set());
      for (const [n] of parts) if (!used.has(n)) fail("FAIL unused-kit " + n + ": no block, the shell or live.js uses this part of KIT any more: delete it");
      for (const n of helpers) if (!used.has(n)) fail("FAIL unused-kit " + n + ": no block, part, the shell or live.js uses this helper any more: delete it");
    } catch (e) { fail("FAIL unused-kit: " + e.message); }
  }
  /* from file://: mock routes marked, live routes not live yet, nothing fetched */
  for (const r of reg) {
    if (!r.route || r.id.includes(".")) continue;
    const p = H.loadPage({ dir: app, protocol: "file:", hash: r.route, live: true });
    if (p.registry.fetches.length) fail("FAIL fetch " + r.route + ": from file:// the page asked for " + p.registry.fetches[0].url);
    const body = H.parse(p.elOf("#pg-body").innerHTML);
    for (const k of body.kids) if (k.attrs["data-mock-of"] === undefined && k.attrs["data-not-live"] === undefined && k.attrs["data-slot"] === undefined) { fail("FAIL unmarked " + r.id + ": #pg-body holds <" + k.tag + "> outside a mark, a not-live line or a slot"); break; }
    if (blockIds.includes(r.id)) {
      const m = marks(p.elOf("#pg-body").innerHTML).find(n => n.attrs["data-mock-of"] === r.id);
      let lab = null; if (m) H.walk(m, n => { if (!lab && /(^|\s)mock-label(\s|$)/.test(n.attrs.class || "")) lab = n; });
      if (!m || m.attrs["data-owner"] !== (r.owner || "none") || !lab || H.textOf(lab) !== "Mock · " + ownerLabel(r.id)) fail("FAIL unmarked " + r.id + ": from file:// " + r.route + " shows no mark labelled 'Mock · " + ownerLabel(r.id) + "'");
    } else {
      let nl = null; H.walk(body, n => { if (!nl && n.attrs && n.attrs["data-not-live"] === r.id) nl = n; });
      if (!nl || !H.textOf(nl).includes((r.owner || "no ticket yet") + " not live yet")) fail("FAIL not-live " + r.id + ": from file:// " + r.route + " does not say '" + (r.owner || "no ticket yet") + " not live yet'");
    }
  }
  for (const id of blockIds) {
    const top = H.parse(String(f0.run("MOCK.render(" + JSON.stringify(id) + ", st.route)"))).kids;
    if (top.length !== 1 || top[0].attrs["data-mock-of"] !== id) fail("FAIL unmarked " + id + ": MOCK.render does not wrap the block in one mark");
  }
  if (!H.textOf(H.parse(f0.elOf("#rail").innerHTML)).includes("0/" + reg.length)) fail("FAIL rail: from file:// the rail does not read 0/" + reg.length);
  /* the rail's entries are NAV's, each once */
  const railOk = p => { const v = p.all('#rail [data-act="nav"]').map(e => e.getAttribute("data-v")), nav = p.json("NAV.map(x => x[0])") || []; return v.length === nav.length && new Set(v).size === v.length && nav.every(x => v.includes(x)) ? null : v.join(","); };
  { const bad = railOk(f0); if (bad !== null) fail("FAIL rail: from file:// the rail's entries are not NAV's, each once: " + bad); }
  /* over http: live surfaces painted, unmarked and with the tag hidden; mock ones with the tag shown */
  const liveN = registered.filter(id => ids.includes(id)).length;
  for (const r of reg) {
    if (!r.route || r.id.includes(".")) continue;
    const p = H.loadPage({ dir: app, protocol: "http:", hash: r.route, live: true, facts });
    await p.flush();
    const all = p.elOf("#view").innerHTML + p.elOf("#top").innerHTML;
    if (!H.textOf(H.parse(p.elOf("#rail").innerHTML)).includes(liveN + "/" + reg.length)) fail("FAIL rail: over http the rail does not read " + liveN + "/" + reg.length);
    { const bad = railOk(p); if (bad !== null) fail("FAIL rail: over http the rail's entries are not NAV's, each once: " + bad); }
    if (registered.includes(r.id)) {
      for (const n of marks(all)) if (!inSlot(n)) fail("FAIL live-mark " + r.id + ": " + r.route + " shows the mark of " + n.attrs["data-mock-of"] + " outside a slot");
      const painted = p.elOf("#pg-body") ? p.elOf("#pg-body").innerHTML : "";
      if (/data-not-live="/.test(painted) || !H.textOf(H.parse(painted)).trim()) fail("FAIL not-painted " + r.id + ": over http " + r.route + " shows " + (painted ? "a not-live line" : "nothing") + " where its painter draws");
      if (p.elOf("#mocktag").hidden !== true) fail("FAIL tag " + r.id + ": the mockup tag shows on a live surface");
      if (kindOf(r.route) === r.id && r.route.split("/").length > 2) {
        const before = p.elOf("#pg-body").innerHTML; p.tick(40); await p.flush();
        if (p.elOf("#pg-body").innerHTML !== before) fail("FAIL tick " + r.id + ": 40 ticks changed the live page " + r.route);
      }
    } else if (p.elOf("#mocktag").hidden === true) fail("FAIL tag " + r.id + ": the mockup tag is hidden on a mock surface");
    for (const id of registered.filter(x => x.indexOf(r.id + ".") === 0))
      H.walk(H.parse(all), n => { if (n.attrs && n.attrs["data-slot"] === id) H.walk(n, k => { if (k !== n && k.attrs && k.attrs["data-mock-of"] !== undefined) fail("FAIL live-mark " + id + ": the slot of a live part holds a mark"); }); });
    if (r.id === "coverage" && registered.includes("coverage")) {
      const rows = {}; H.walk(H.parse(p.elOf("#pg-body").innerHTML), n => { if (n.attrs && n.attrs["data-surface"] !== undefined) rows[n.attrs["data-surface"]] = n.attrs["data-state"]; });
      const want = ids.every(id => rows[id] === (registered.includes(id) ? "live" : "mock")) && Object.keys(rows).length === ids.length;
      if (!want) fail("FAIL coverage: Coverage does not list every registry row once, live exactly when registered");
    }
  }
  /* ticks: a block whose own render moves in 40 ticks also moves on screen, through the page's own interval */
  const ticking = f0.json("MOCK.ticking()") || [];
  if (!f0.registry.intervals.length) fail("FAIL frozen: the page runs no interval, so no mock block moves");
  for (const id of ticking) {
    if (!row(id) || !row(id).route && !id.includes(".")) continue;
    const p = H.loadPage({ dir: app, protocol: "file:", hash: routeOf(id) });
    const onScreen = () => p.all('[data-mock-of="' + id + '"]').filter(e => !e.closest("#modal") && !e.classList.contains("toast")).map(e => e.outerHTML).join("");
    const inner = () => String(p.run("MOCK.inner(" + JSON.stringify(id) + ", parseRoute())"));
    const s0 = onScreen(), i0 = inner();
    p.tick(40);
    if (s0 && inner() !== i0 && onScreen() === s0) fail("FAIL frozen " + id + ": its render moved in 40 ticks of the page's interval but the screen did not");
  }
  /* isolation: each block run alone in a bare context, with only the kit and { route, now, owner }, gives what the page gives */
  const kitText = kit.text, whole = H.loadPage({ dir: app, protocol: "file:" });
  whole.tick(40);
  for (const b of blocks) {
    const id = b.attrs["data-mock"];
    try {
      const box = vm.createContext({ __got: {} });
      vm.runInContext("const __D = Date; Date = function (...a) { if (!a.length) throw new Error('it asked the clock'); return new __D(...a); }; Date.now = () => { throw new Error('it asked the clock'); }; Date.UTC = __D.UTC; Math.random = () => { throw new Error('it asked a random source'); };", box);
      vm.runInContext(kitText.replace(/\nconst MOCK = /, "\nconst __KIT_MOCK = "), box);
      vm.runInContext("var MOCK = { block(id, f) { __got[id] = f; } };", box);
      vm.runInContext(b.text, box);
      const B = box.__got[id]();
      whole.box.location.hash = routeOf(id);
      const route = Object.freeze(whole.json("parseRoute()"));
      let now = 0;
      const ctx = () => Object.freeze({ route, now, owner: row(id) ? row(id).owner : null, paused: false, speed: 1, narrow: Object.freeze({ chat: false, queue: false }) });
      B.render(ctx());
      for (let k = 0; k < 40; k++) { now += 500; if (typeof B.tick === "function" && B.tick(500, ctx())) B.render(ctx()); }
      const html = B.render(ctx());
      if (html !== String(whole.run("MOCK.inner(" + JSON.stringify(id) + ", parseRoute())"))) fail("FAIL isolated " + id + ": run alone with only the kit and its context it renders differently than in the page");
      for (const m of html.matchAll(/data-fill="([^"]+)"/g)) if (String(B.fill(m[1], 640, ctx())) !== String(whole.run("MOCK.fill(" + JSON.stringify(id) + "," + JSON.stringify(m[1]) + ", 640, parseRoute())"))) fail("FAIL isolated " + id + ": run alone it fills " + m[1] + " differently than in the page");
    } catch (e) { fail("FAIL isolated " + id + ": run alone with only the kit and its context it fails: " + (e && e.message)); }
  }
  /* piecemeal: each block alone gives what it gives with all, and without it every other block is unchanged */
  const renderAll = (p, list) => { p.tick(40); const o = {}; for (const id of list) { p.box.location.hash = routeOf(id); o[id] = String(p.run("MOCK.render(" + JSON.stringify(id) + ", parseRoute())")); } return o; };
  const full = renderAll(H.loadPage({ dir: app, protocol: "file:" }), blockIds);
  for (const id of blockIds) {
    const alone = H.loadPage({ dir: app, protocol: "file:", only: s => s.attrs.id === "kit" || s.attrs.id === "shell" || s.attrs["data-mock"] === id });
    if (alone.registry.errors.length || renderAll(alone, [id])[id] !== full[id]) { fail("FAIL piecemeal " + id + ": with only the kit, this block and the shell it " + (alone.registry.errors.length ? "fails: " + alone.registry.errors[0] : "renders differently")); continue; }
    const without = H.loadPage({ dir: app, protocol: "file:", only: s => s.attrs["data-mock"] !== id });
    if (without.registry.errors.length) { fail("FAIL piecemeal " + id + ": without this block the page fails: " + without.registry.errors[0]); continue; }
    const others = renderAll(without, blockIds.filter(x => x !== id).concat([id]));
    if (!/data-not-live="/.test(others[id])) fail("FAIL piecemeal " + id + ": without its block the surface shows no not-live line");
    const moved = blockIds.find(x => x !== id && others[x] !== full[x]);
    if (moved) fail("FAIL piecemeal " + id + ": without it, " + moved + " renders differently");
  }
}

(async () => {
  if (!part || part === "page") checkPage();
  if (!part || part === "surfaces") await checkSurfaces();
  if (fails.length) { for (const l of fails) console.log(l); process.exit(1); }
  console.log("ok");
})().catch(e => { console.log("FAIL crash: " + (e && e.stack)); process.exit(1); });
