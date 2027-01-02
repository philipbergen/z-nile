"use strict";
// f0578: the gate's checks of the app page and its live layer, as rules over the page's own registry (SURFACES) and live.js's own
// table (LiveApp.result.surfaces), never over today's list. Usage: node app-surfaces.node.js <app folder> <repository root> [page|surfaces]
// Prints "ok" and exits 0, or one "FAIL <rule> <what>" line per problem and exits 1; any other third argument is a usage error (exit 2).
// Reads the app and the tracker's folders; writes nothing. Required (app-live.node.js tests its rules), it exports them and runs nothing.
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const H = require("./app-page-harness.js");

const MODES = ["page", "surfaces"];
const KIT_NAMES = ["esc", "pl", "I", "ic", "mono", "fmtDur", "ptTime", "money", "WSTATE", "prng", "KIT", "world", "SURFACES", "MOCK"];

/* ---- page: esc, the two token blocks, the mark's colours */
const lum = h => { const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4))); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const hueSat = h => { const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255); const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn; if (!d) return [0, 0]; let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4; H *= 60; if (H < 0) H += 360; const L = (mx + mn) / 2; return [H, (d / (1 - Math.abs(2 * L - 1))) * 100]; };
function checkPage(page, fail) {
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
  /* f0579: the colours of Flow, Designs, Rafts, the item reader and Ideas: each token in both blocks, readable as text (4.5:1)
     on every surface colour, and not purple; --line-ui draws the lines at rest and what is dimmed, a mark at 3:1 */
  const VIEW = ["--feat", "--chore", "--defect", "--tm-active", "--tm-owner", "--tm-queue", "--edge-up", "--edge-down"], ON = ["--bg", "--surface", "--surface-2", "--tint"];
  for (const k of Object.keys(tok)) {
    const T = tok[k];
    for (const n of VIEW) {
      if (!T[n]) { fail("FAIL colours " + n + ": missing from the " + k + " block"); continue; }
      for (const b of ON) if (T[b] && ratio(T[n], T[b]) < 4.5) fail("FAIL colours " + n + " on " + b + ": " + ratio(T[n], T[b]).toFixed(2) + " < 4.5 in the " + k + " block");
      const [h, sat] = hueSat(T[n]);
      if (h >= 235 && h <= 322 && sat >= 15) fail("FAIL colours " + n + ": " + T[n] + " is purple (hue " + Math.round(h) + ") in the " + k + " block");
    }
    /* a token the pairs are measured against is itself needed: "missing" is a failure, never a pair that was skipped as clean */
    for (const n of ["--line-ui"].concat(ON)) if (!T[n]) fail("FAIL colours " + n + ": missing from the " + k + " block");
    for (const b of ON) if (T["--line-ui"] && T[b] && ratio(T["--line-ui"], T[b]) < 3) fail("FAIL colours --line-ui on " + b + ": " + ratio(T["--line-ui"], T[b]).toFixed(2) + " < 3 in the " + k + " block");
    for (let i = 0; i < 6; i++) {
      const fg = "--proj-" + i, bg = "--proj-" + i + "-bg";
      if (!T[fg] || !T[bg]) { fail("FAIL colours " + fg + "/" + bg + ": missing from the " + k + " block"); continue; }
      for (const b of [bg].concat(ON)) if (T[b] && ratio(T[fg], T[b]) < 4.5) fail("FAIL colours " + fg + " on " + b + ": " + ratio(T[fg], T[b]).toFixed(2) + " < 4.5 in the " + k + " block");
      for (const n of [fg, bg]) { const [h, sat] = hueSat(T[n]); if (h >= 235 && h <= 322 && sat >= 15) fail("FAIL colours " + n + ": " + T[n] + " is purple (hue " + Math.round(h) + ") in the " + k + " block"); }
    }
  }
  if (/<nav\b[^>]*\bid\s*=\s*["']rail["']/i.test(page)) fail("FAIL rail: left rail #rail must not exist in single-screen Grand Plan");
}

/* ---- the page's scripts as a browser reads them: a script inside an HTML comment, or of a type that is not JavaScript, never runs */
const RUNS = t => t === undefined || t === "" || /^(text|application)\/(java|ecma)script$|^module$/i.test(t);
function commentRanges(page) {
  const out = [], re = /<!--[\s\S]*?-->|<script\b[^>]*>[\s\S]*?<\/script>/gi;
  let m;
  while ((m = re.exec(page))) if (m[0].startsWith("<!--")) out.push([m.index, m.index + m[0].length]);
  return out;
}
/** The inline scripts in order, each with its index and whether a browser runs it. */
function browserScripts(page) {
  const cm = commentRanges(page), within = i => cm.some(([a, b]) => i > a && i < b);
  return H.inlineScripts(page).map((s, i) => ({ s, i, runs: !within(s.start) && RUNS(s.attrs.type) }));
}
/** Script rules: a block a browser does not run, a block given twice, an external script but live.js, an inline handler in the markup. */
function scriptFails(page) {
  const out = [], seen = new Set();
  for (const { s, i, runs } of browserScripts(page)) {
    const id = s.attrs["data-mock"], what = id !== undefined ? 'the data-mock="' + id + '" block' : "an inline script";
    if (!runs) { out.push("FAIL script " + i + ": " + what + " never runs in a browser (" + (RUNS(s.attrs.type) ? "it is inside an HTML comment" : 'its type is "' + s.attrs.type + '"') + ")"); continue; }
    if (id === undefined) continue;
    if (seen.has(id)) out.push("FAIL script " + i + ': a second data-mock="' + id + '" block (a browser runs both and the later replaces the earlier)');
    seen.add(id);
  }
  const markup = page.replace(/<script\b[^>]*>[\s\S]*?<\/script>|<style\b[^>]*>[\s\S]*?<\/style>|<!--[\s\S]*?-->/gi, m => (/^<script/i.test(m) ? /^<script\b[^>]*>/i.exec(m)[0] : ""));
  for (const m of markup.matchAll(/<script\b([^>]*)>/gi)) {
    const src = /\ssrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/i.exec(m[1]);
    if (src && !["live.js", "elk.bundled.js"].includes(src[1] ?? src[2] ?? src[3])) out.push("FAIL script src " + (src[1] ?? src[2] ?? src[3]) + ": the page loads no script but live.js or elk.bundled.js");
  }
  for (const m of markup.matchAll(/<[a-zA-Z][^>]*?\s(on[a-zA-Z]+)\s*=/g)) out.push("FAIL script " + m[1].toLowerCase() + ": an inline handler in the markup (the shell is the page's one event handler)");
  return out;
}

/* ---- the registry's rows: each has its id, title, where, route and owner, and an owner is a ticket of the tracker or null */
const ID = /^[a-z0-9-]+(\.[a-z0-9-]+)?$/, TICKET = /^[a-z]\d{4,}$/;
const DONE = (root, id) => fs.existsSync(path.join(root, ".trackers", "z-nile", "issues", "done", id));
const KNOWN = (root, id) => ["", "active", "done"].some(f => fs.existsSync(path.join(root, ".trackers", "z-nile", "issues", f, id)));
function registryFails(reg, root) {
  const out = [], has = (r, k) => !!r && typeof r === "object" && Object.prototype.hasOwnProperty.call(r, k);
  for (const r of reg) {
    const id = has(r, "id") ? String(r.id) : "?";
    const bad = ["id", "title", "where", "route", "owner"].filter(k => !has(r, k)).map(k => "no " + k);
    if (has(r, "id") && !ID.test(String(r.id))) bad.push("its id is not <main> or <main>.<part>");
    for (const k of ["title", "where"]) if (has(r, k) && (typeof r[k] !== "string" || !r[k].trim())) bad.push("its " + k + " is empty");
    if (has(r, "route") && r.route !== null && (typeof r.route !== "string" || !/^#\//.test(r.route))) bad.push("its route is neither a hash nor null");
    if (has(r, "place") && r.place !== "top") bad.push('its place is not "top"');
    if (bad.length) out.push("FAIL registry " + id + ": " + bad.join(", "));
    if (!has(r, "owner") || r.owner === null) { out.push("FAIL owner " + id + " (owner must be a ticket id, never null)"); continue; }
    if (typeof r.owner !== "string" || !TICKET.test(r.owner)) out.push("FAIL owner " + id + " (" + r.owner + " is not a ticket id)");
    else if (!KNOWN(root, r.owner)) out.push("FAIL owner " + id + " (" + r.owner + " names no ticket in issues/, issues/active/ or issues/done/)");
  }
  return out;
}

/* ---- from file://, what the shell draws around the view: #pg-h is empty for a block's surface (its mark holds the head) and the
   registry title for one without; the top bar holds only its chrome and slots of marks; the dialog, overlays and toasts only marks */
const cls = n => " " + (n.attrs.class || "") + " ";
const TOP = n => (n.tag === "div" && /^ (brand|ctl|top-sp) $/.test(cls(n))) || (n.tag === "nav" && cls(n) === " shell-nav ") || (n.tag === "button" && (cls(n) === " live " || n.attrs["data-act"] === "theme" || n.attrs["data-gv-act"] !== undefined)) || n.attrs["data-slot"] !== undefined;
const markOrLine = n => n.attrs["data-mock-of"] !== undefined || n.attrs["data-not-live"] !== undefined;
function chromeFails(p, reg, blockIds, r) {
  const out = [], row = reg.find(x => x.id === r.id) || { title: r.id };
  const ph = p.elOf("#pg-h").innerHTML, h = H.parse(ph);
  const okHead = blockIds.includes(r.id) ? ph === "" : h.kids.length === 1 && cls(h.kids[0]) === " pg-t " && H.textOf(h) === row.title;
  if (!okHead) out.push("FAIL unmarked " + r.id + ": from file:// " + r.route + " the shell draws in #pg-h what is neither empty nor the registry's title: " + H.textOf(h).slice(0, 80));
  const top = H.parse(p.elOf("#top").innerHTML);
  for (const k of top.kids) {
    if (!TOP(k)) out.push("FAIL unmarked " + r.id + ": from file:// the top bar holds <" + k.tag + cls(k).trimEnd() + "> beside its chrome and slots");
    else if (k.attrs["data-slot"] !== undefined && !k.kids.every(markOrLine)) out.push("FAIL unmarked " + r.id + ": from file:// the top bar's slot " + k.attrs["data-slot"] + " holds something that is not a mark");
  }
  const pill = p.elOf("#top .live .lbl").textContent;
  if (!/ not live yet$/.test(pill)) out.push("FAIL unmarked " + r.id + ": from file:// the worker pill says '" + pill + "', not who makes it live");
  for (const sel of ["#modal", "#pop", "#term"]) for (const k of H.parse(p.elOf(sel).innerHTML).kids) if (k.attrs["data-mock-of"] === undefined) out.push("FAIL unmarked " + r.id + ": from file:// " + sel + " holds <" + k.tag + "> that is not a mark");
  for (const k of H.parse(p.elOf("#toasts").innerHTML).kids) if (!/ toast /.test(cls(k))) out.push("FAIL unmarked " + r.id + ": from file:// #toasts holds <" + k.tag + "> that is not a toast");
  return out;
}

/* ---- a block run alone in a bare context: the kit, a recorder for MOCK.block, a clock and a random source that throw, and the
   page's globals (document, window, location, timers, ...) defined to throw when read, so a `typeof` guard reaches them too */
const TRAPPED = ["document", "window", "self", "location", "navigator", "localStorage", "sessionStorage", "history", "fetch", "XMLHttpRequest", "EventSource", "WebSocket", "setTimeout", "setInterval", "requestAnimationFrame", "performance", "matchMedia", "getComputedStyle", "alert"];
function bareBox(kitText) {
  const box = vm.createContext({ __got: {} });
  vm.runInContext("const __D = Date; Date = function (...a) { if (!a.length) throw new Error('it asked the clock'); return new __D(...a); }; Date.now = () => { throw new Error('it asked the clock'); }; Date.UTC = __D.UTC; Math.random = () => { throw new Error('it asked a random source'); };", box);
  vm.runInContext("for (const n of " + JSON.stringify(TRAPPED) + ") Object.defineProperty(globalThis, n, { get() { throw new Error('it reached ' + n); }, configurable: true });", box);
  vm.runInContext(kitText.replace(/\nconst MOCK = /, "\nconst __KIT_MOCK = "), box);
  vm.runInContext("var MOCK = { block(id, f) { __got[id] = f; } };", box);
  return box;
}
/** The block of `id` made alone from its script's text (it throws when the script or the factory does). */
function alone(kitText, blockText, id) {
  const box = bareBox(kitText);
  vm.runInContext(blockText, box);
  if (typeof box.__got[id] !== "function") throw new Error("its script makes no block " + id);
  return box.__got[id]();
}
/** The acts a block's render names: each data-act (with the element's other data-* as its data), each data-enter and each form's submit. */
function actsOf(html) {
  const out = [], seen = new Set(), camel = s => s.replace(/-([a-z])/g, (m, c) => c.toUpperCase());
  H.walk(H.parse(html), n => {
    if (!n.attrs) return;
    const data = {}; for (const [k, v] of Object.entries(n.attrs)) if (k.startsWith("data-") && k !== "data-act" && k !== "data-k") data[camel(k.slice(5))] = String(v);
    const add = (name, d) => { const key = name + JSON.stringify(d); if (!seen.has(key)) { seen.add(key); out.push({ name, data: d }); } };
    if (n.attrs["data-act"] !== undefined) add(n.attrs["data-act"], data);
    if (n.attrs["data-enter"] !== undefined) add(n.attrs["data-enter"], {});
    if (n.tag === "form") add("submit", { form: n.attrs["data-form"] || "" });
  });
  return out;
}
const TRAP = e => /^it (reached|asked) /.test(String(e && e.message));
/* a name that is not defined in the bare context (the shell's st, a helper of the page) is something the block reaches outside its own
   world; any other error of an act may come of the made-up data it is called with, and is left to the block */
const UNDEF = e => !!e && e.name === "ReferenceError";
const why = e => (TRAP(e) ? e.message : "names " + String(e.message).replace(/ is not defined$/, "") + ", which is not its own");
/** Calls every act the block's render names, then renders again: a trap that fires is a FAIL isolated line. The effects' tells are kept. */
function actFails(B, id, html, ctx, tells) {
  const out = [];
  if (typeof B.act === "function") for (const a of actsOf(html)) {
    try { const eff = B.act(a.name, a.data, ctx()); if (eff && Array.isArray(eff.tell)) for (const t of eff.tell) tells.push(t); } catch (e) { if (TRAP(e) || UNDEF(e)) { out.push("FAIL isolated " + id + ": its act " + a.name + " " + why(e)); break; } }
  }
  try { B.render(ctx()); } catch (e) { if (TRAP(e) || UNDEF(e)) out.push("FAIL isolated " + id + ": its render after its acts " + why(e)); }
  return out;
}
/** Hands every told event to the block's hear (once each name and data). */
function hearFails(B, id, tells, ctx) {
  const out = [];
  if (typeof B.hear !== "function") return out;
  const seen = new Set();
  for (const t of tells) {
    const key = String(t && t.name) + JSON.stringify((t && t.data) || {}); if (seen.has(key)) continue; seen.add(key);
    const d = {}; for (const k of Object.keys((t && t.data) || {})) d[k] = String(t.data[k]);
    try { B.hear(String(t.name), d, ctx()); } catch (e) { if (TRAP(e) || UNDEF(e)) { out.push("FAIL isolated " + id + ": its hear " + t.name + " " + why(e)); break; } }
  }
  return out;
}

/* ---- over http: what live.js registers at install is all it registers (a route change registers nothing more) */
const surfacesOf = p => p.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || [];
async function lateFails(p, reg, registered) {
  for (const r of reg) { if (!r.route) continue; p.go(r.route); await p.flush(); }
  return surfacesOf(p).filter(id => !registered.includes(id)).map(id => "FAIL register-late " + id + ": live.js registers it only after a route change; register every surface at install");
}
/* ---- over http: a live main surface keeps the slot of each of its body parts, marked or live, after a click on each of its own controls */
async function slotFails(p, id, parts, registered) {
  const own = () => p.all("#pg-body [data-k]").filter(e => !e.closest("[data-slot]") && e.localName === "button" && !e.disabled && !e.hasAttribute("data-copy"));
  const view = p.json("st.view"), hash = p.box.location.hash;
  const missing = () => parts.filter(pid => { const s = p.all('#pg-body [data-slot="' + pid + '"]'); return s.length !== 1 || !(registered.includes(pid) ? s[0].innerHTML.trim() : s[0].querySelector('[data-mock-of="' + pid + '"], [data-not-live="' + pid + '"]')); });
  if (missing().length) return ["FAIL slots " + id + ": over http " + hash + " has no slot, marked or live, for " + missing().join(", ")];
  /* each control once, read again after every click (a click enables others: Next enables Previous) */
  const done = new Set();
  for (let n = 0; n < 40; n++) {
    const el = own().find(e => !done.has(e.getAttribute("data-k")));
    if (!el) break;
    const k = el.getAttribute("data-k"); done.add(k);
    p.click(el); await p.flush();
    if (p.json("st.view") !== view) { p.go(hash); await p.flush(); continue; }
    const gone = missing();
    if (gone.length) return ["FAIL slots " + id + ": after a click on its control " + k + " the slot of " + gone.join(", ") + " is gone or holds no mark"];
  }
  return [];
}

/* ---- surfaces */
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
/* the same facts with two tickets waiting, so a live view has controls to click (Next, Previous, its outline) */
function waitingFacts(facts) {
  const tk = id => ({ id, title: "Unit " + id, why: "no approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], guesses: [], reviews: [], hash: "0123456789abcdef0123456789abcdef", cost: { tokens: 1, minutes: 1 }, links: {} });
  return Object.assign({}, facts, { "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "r", scope: "", questions: [], projects: ["z-nile"], themes: [{ id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "R0001", title: "Raft", single: false, tickets: [tk("c0001"), tk("c0002")] }] }] } } });
}
const marks = html => { const out = []; H.walk(H.parse(html), n => { if (n.attrs && n.attrs["data-mock-of"] !== undefined) out.push(n); }); return out; };
const inSlot = n => H.within(n, x => x.attrs && x.attrs["data-slot"] !== undefined);
async function checkSurfaces(app, root, page, live, fail) {
  const all = browserScripts(page), scripts = all.map(x => x.s), runs = new Set(all.filter(x => x.runs).map(x => x.s.start));
  const browser = s => runs.has(s.start), load = o => H.loadPage(Object.assign({}, o, { only: s => browser(s) && (!o.only || o.only(s)) }));
  for (const l of scriptFails(page)) fail(l);
  const blocks = scripts.filter(s => browser(s) && Object.prototype.hasOwnProperty.call(s.attrs, "data-mock")).filter((s, i, a) => a.findIndex(x => x.attrs["data-mock"] === s.attrs["data-mock"]) === i);
  const kit = scripts.find(s => browser(s) && s.attrs.id === "kit"), shell = scripts.find(s => browser(s) && s.attrs.id === "shell");
  if (!kit || !shell) { fail("FAIL script: the page needs a <script id=\"kit\"> and a <script id=\"shell\">"); return; }
  scripts.forEach((s, i) => { if (browser(s) && s !== kit && s !== shell && !Object.prototype.hasOwnProperty.call(s.attrs, "data-mock")) fail("FAIL script " + i + ": an inline script that is neither the kit, the shell nor a data-mock block"); });
  const f0 = load({ dir: app, protocol: "file:" });
  if (f0.registry.errors.length) fail("FAIL errors file: " + f0.registry.errors[0]);
  const reg = f0.json("typeof SURFACES === 'undefined' ? [] : SURFACES") || [];
  if (!reg.length) { fail("FAIL registry: index.html declares no SURFACES"); return; }
  for (const l of registryFails(reg, root)) fail(l);
  const ids = reg.map(r => r.id), row = id => reg.find(r => r.id === id), routeOf = id => { const r = row(id); return r && r.route ? r.route : "#/approvals"; }, ownerLabel = id => (row(id).owner || "no ticket yet");
  const facts = stubFacts(reg);
  const h0 = load({ dir: app, protocol: "http:", hash: "#/plan", live: true, facts });
  await h0.flush();
  const registered = surfacesOf(h0);
  for (const l of await lateFails(h0, reg, registered)) fail(l);
  const blockIds = blocks.map(b => b.attrs["data-mock"]);
  for (const id of blockIds) if (!ids.includes(id)) fail("FAIL unknown " + id + ": a data-mock block the registry does not list");
  for (const id of registered) if (!ids.includes(id)) fail("FAIL unknown " + id + ": live.js registers an id the registry does not list");
  for (const r of reg) {
    if (r.owner && TICKET.test(r.owner) && DONE(root, r.owner) && !registered.includes(r.id)) fail("FAIL done-owner " + r.id + " (" + r.owner + " is done)");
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
      const walkFrom = (from, over) => {
        const got = new Set(), todo = [from];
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
  /* from file://: mock routes marked, live routes not live yet, the shell's chrome around them made of nothing made up, nothing fetched */
  for (const r of reg) {
    if (!r.route || r.id.includes(".")) continue;
    const p = load({ dir: app, protocol: "file:", hash: r.route, live: true });
    if (p.registry.fetches.length) fail("FAIL fetch " + r.route + ": from file:// the page asked for " + p.registry.fetches[0].url);
    /* nothing claims to be live from file://, also when the rail is drawn again after live.js has run (a later route) */
    p.run("typeof renderRail === 'function' && renderRail()");
    if (p.elOf(".cov-n").textContent !== "0/" + reg.length) fail("FAIL rail: from file:// " + r.route + " the rail drawn again reads " + p.elOf(".cov-n").textContent + ", not 0/" + reg.length);
    const body = H.parse(p.elOf("#pg-body").innerHTML);
    for (const k of body.kids) if (k.attrs["data-mock-of"] === undefined && k.attrs["data-not-live"] === undefined && k.attrs["data-slot"] === undefined) { fail("FAIL unmarked " + r.id + ": #pg-body holds <" + k.tag + "> outside a mark, a not-live line or a slot"); break; }
    for (const l of chromeFails(p, reg, blockIds, r)) fail(l);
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
  if (f0.all("#rail").length) fail("FAIL rail: left rail #rail must not exist from file://");
  if (f0.elOf(".cov-n").textContent.trim() !== "0/" + reg.length) fail("FAIL rail: from file:// Coverage badge does not read 0/" + reg.length);
  /* over http: live surfaces painted, unmarked and with the tag hidden; mock ones with the tag shown */
  const liveN = registered.filter(id => ids.includes(id)).length;
  for (const r of reg) {
    if (!r.route || r.id.includes(".")) continue;
    const p = load({ dir: app, protocol: "http:", hash: r.route, live: true, facts });
    await p.flush();
    const all = p.elOf("#view").innerHTML + p.elOf("#top").innerHTML;
    if (p.all("#rail").length) fail("FAIL rail: left rail #rail must not exist over http");
    if (p.elOf(".cov-n").textContent.trim() !== liveN + "/" + reg.length) fail("FAIL rail: over http Coverage badge does not read " + liveN + "/" + reg.length);
    if (registered.includes(r.id)) {
      for (const n of marks(all)) if (!inSlot(n)) fail("FAIL live-mark " + r.id + ": " + r.route + " shows the mark of " + n.attrs["data-mock-of"] + " outside a slot");
      const painted = p.elOf("#pg-body") ? p.elOf("#pg-body").innerHTML : "";
      if (/data-not-live="/.test(painted) || !H.textOf(H.parse(painted)).trim()) fail("FAIL not-painted " + r.id + ": over http " + r.route + " shows " + (painted ? "a not-live line" : "nothing") + " where its painter draws");
      if (p.elOf("#mocktag").hidden !== true) fail("FAIL tag " + r.id + ": the mockup tag shows on a live surface");
      if (kindOf(r.route) === r.id && r.route.split("/").length > 2) {
        const before = p.elOf("#pg-body").innerHTML; p.tick(40); await p.flush();
        if (p.elOf("#pg-body").innerHTML !== before) fail("FAIL tick " + r.id + ": 40 ticks changed the live page " + r.route);
      }
      const bodyParts = ids.filter(id => id.indexOf(r.id + ".") === 0 && !row(id).place);
      if (bodyParts.length) {
        const q = load({ dir: app, protocol: "http:", hash: r.route, live: true, facts: waitingFacts(facts) });
        await q.flush();
        for (const l of await slotFails(q, r.id, bodyParts, registered)) fail(l);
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
    const p = load({ dir: app, protocol: "file:", hash: routeOf(id) });
    const onScreen = () => p.all('[data-mock-of="' + id + '"]').filter(e => !e.closest("#modal") && !e.classList.contains("toast")).map(e => e.outerHTML).join("");
    const inner = () => String(p.run("MOCK.inner(" + JSON.stringify(id) + ", parseRoute())"));
    const s0 = onScreen(), i0 = inner();
    p.tick(40);
    if (s0 && inner() !== i0 && onScreen() === s0) fail("FAIL frozen " + id + ": its render moved in 40 ticks of the page's interval but the screen did not");
  }
  /* isolation: each block run alone in a bare context, with only the kit and its context, gives what the page gives; then each act its
     render names, and each event the acts tell, reaches neither the page, the clock nor a random source */
  const kitText = kit.text, whole = load({ dir: app, protocol: "file:" });
  whole.tick(40);
  const heard = [], tells = [];
  for (const b of blocks) {
    const id = b.attrs["data-mock"];
    try {
      const B = alone(kitText, b.text, id);
      whole.box.location.hash = routeOf(id);
      const route = Object.freeze(whole.json("parseRoute()"));
      let now = 0;
      const ctx = () => Object.freeze({ route, now, owner: row(id) ? row(id).owner : null, paused: false, speed: 1, narrow: Object.freeze({ chat: false, queue: false }), scope: null });
      B.render(ctx());
      for (let k = 0; k < 40; k++) { now += 500; if (typeof B.tick === "function" && B.tick(500, ctx())) B.render(ctx()); }
      const html = B.render(ctx());
      if (html !== String(whole.run("MOCK.inner(" + JSON.stringify(id) + ", parseRoute())"))) fail("FAIL isolated " + id + ": run alone with only the kit and its context it renders differently than in the page");
      for (const m of html.matchAll(/data-fill="([^"]+)"/g)) if (String(B.fill(m[1], 640, ctx())) !== String(whole.run("MOCK.fill(" + JSON.stringify(id) + "," + JSON.stringify(m[1]) + ", 640, parseRoute())"))) fail("FAIL isolated " + id + ": run alone it fills " + m[1] + " differently than in the page");
      for (const l of actFails(B, id, html, ctx, tells)) fail(l);
      heard.push({ B, id, ctx });
    } catch (e) { fail("FAIL isolated " + id + ": run alone with only the kit and its context it fails: " + (e && e.message)); }
  }
  for (const { B, id, ctx } of heard) for (const l of hearFails(B, id, tells, ctx)) fail(l);
  /* piecemeal: each block alone gives what it gives with all, and without it every other block is unchanged */
  const renderAll = (p, list) => { p.tick(40); const o = {}; for (const id of list) { p.box.location.hash = routeOf(id); o[id] = String(p.run("MOCK.render(" + JSON.stringify(id) + ", parseRoute())")); } return o; };
  const full = renderAll(load({ dir: app, protocol: "file:" }), blockIds);
  for (const id of blockIds) {
    const solo = load({ dir: app, protocol: "file:", only: s => s.attrs.id === "kit" || s.attrs.id === "shell" || s.attrs["data-mock"] === id });
    if (solo.registry.errors.length || renderAll(solo, [id])[id] !== full[id]) { fail("FAIL piecemeal " + id + ": with only the kit, this block and the shell it " + (solo.registry.errors.length ? "fails: " + solo.registry.errors[0] : "renders differently")); continue; }
    const without = load({ dir: app, protocol: "file:", only: s => s.attrs["data-mock"] !== id });
    if (without.registry.errors.length) { fail("FAIL piecemeal " + id + ": without this block the page fails: " + without.registry.errors[0]); continue; }
    const others = renderAll(without, blockIds.filter(x => x !== id).concat([id]));
    if (!/data-not-live="/.test(others[id])) fail("FAIL piecemeal " + id + ": without its block the surface shows no not-live line");
    const moved = blockIds.find(x => x !== id && others[x] !== full[x]);
    if (moved) fail("FAIL piecemeal " + id + ": without it, " + moved + " renders differently");
  }
}

/** Every rule of the asked part(s) over the app folder: the FAIL lines, empty when the app holds them all. */
async function run(app, root, part) {
  const fails = [], fail = line => { if (!fails.includes(line)) fails.push(line); };
  const { page, live } = H.readApp(app);
  if (!part || part === "page") checkPage(page, fail);
  if (!part || part === "surfaces") await checkSurfaces(app, root, page, live, fail);
  return fails;
}

if (require.main === module) {
  const args = process.argv.slice(2), [app, root, part] = args;
  if (!app || !root || args.length > 3 || (part !== undefined && !MODES.includes(part))) { console.error("usage: node app-surfaces.node.js <app folder> <repository root> [" + MODES.join("|") + "]"); process.exit(2); }
  run(app, root, part).then(fails => {
    if (fails.length) { for (const l of fails) console.log(l); process.exit(1); }
    console.log("ok");
  }).catch(e => { console.log("FAIL crash: " + (e && e.stack)); process.exit(1); });
} else {
  module.exports = { checkPage, run, scriptFails, browserScripts, registryFails, chromeFails, alone, actsOf, actFails, hearFails, lateFails, slotFails, stubFacts, waitingFacts };
}
