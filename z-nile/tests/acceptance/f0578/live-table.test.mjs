// f0578 AC3 to AC7: live.js's one table of live surfaces, the on-screen mock marks, the rail count and the Coverage view, the
// live detail page under the simulation tick, and the page opened from file://. Run: ZN_APP_DIR=<z-nile/app> node --test
// live-table.test.mjs. The page and live.js run in a node vm over the harness's small DOM with a stub daemon (page-harness.mjs); nothing is
// written and no port is opened.
import test from "node:test";
import assert from "node:assert/strict";
import vm from "node:vm";
import { loadPage, parse, walk, within, textOf } from "./page-harness.mjs";
import { SURFACES as WANT, LIVE_IDS, MOCK_IDS, OWNER, daemon } from "./facts.mjs";

/* Counts come from the page's registry and live.js's table, never from f0578's day-one list: later tickets add surfaces. */
const TOTAL = loadPage({ protocol: "file:" }).json("SURFACES").length;
const route = (p, hash) => { p.box.location.hash = hash; vm.runInContext("applyRoute()", p.box); };
const reg = p => vm.runInContext("typeof SURFACES === 'undefined' ? [] : SURFACES", p.box);
const routeOf = (p, id) => { const s = reg(p).find(x => x.id === id); assert.ok(s, "the registry lists " + id); return s.route; };
const http = async hash => { const p = loadPage({ protocol: "http:", hash, live: true, facts: daemon() }); await p.flush(); return p; };
const badge = p => textOf(parse(p.elOf("#srcbadge").innerHTML));
const label = owner => "Mock · " + (owner || "no ticket yet");
const marks = html => { const out = []; walk(parse(html), n => { if (n.attrs && n.attrs["data-mock-of"] !== undefined) out.push(n); }); return out; };
const result = p => vm.runInContext("typeof LiveApp === 'undefined' ? null : LiveApp.result", p.box);
const liveIds = p => p.json("typeof LiveApp === 'undefined' || !LiveApp.result ? null : Array.from(LiveApp.result.surfaces)");
/** The first of the candidate ids that is not live yet: a surface a later ticket made live is not registered again by a test. */
const free = (live, ...ids) => ids.find(x => !live.includes(x));
/** A live surface's own mark is gone; a mark that remains is a part's, inside that part's slot. */
const onlyPartMarks = (html, id, say) => {
  for (const n of marks(html)) {
    assert.notEqual(n.attrs["data-mock-of"], id, say + ": the surface's own mock mark is gone");
    assert.ok(within(n, x => x.attrs && x.attrs["data-slot"] !== undefined), say + ": the mark of " + n.attrs["data-mock-of"] + " is inside a part's slot");
  }
};
/** A test renderer for a main surface: it draws the page's frame and one paragraph, as a live painter would. */
const painter = (p, id, html, extra) => Object.assign({ paint() { p.box.ensurePage(id); p.box.document.getElementById("pg-body").innerHTML = html; }, fetch() {}, err: () => null }, extra || {});
const every15 = p => { const t = p.registry.intervals.find(x => x.ms === 15000); assert.ok(t, "live.js refreshes every 15 seconds"); return t; };
const slotOf = (html, id) => { let f = null; walk(parse(html), n => { if (!f && n.attrs && n.attrs["data-slot"] === id) f = n; }); return f; };

test("AC3: live.js keeps one table: f0578's live surfaces are registered, every registered id is a surface of the registry, the badge has one rule, and registering a surface makes it live everywhere", async () => {
  const p = await http("#/themes");
  const r = result(p);
  assert.ok(r && Array.isArray(r.surfaces), "LiveApp.result.surfaces lists the registered ids");
  const base = (liveIds(p) || []).slice(), ids = reg(p).map(s => s.id);
  assert.equal(new Set(base).size, base.length, "the table holds each id once");
  for (const id of LIVE_IDS) assert.ok(base.includes(id), id + " is live (f0578 made it so): the table holds it");
  for (const id of base) assert.ok(ids.includes(id), id + " is registered live and is a surface of the registry");
  const LIVE_N = base.length, added = new Set();
  const add = (id, spec) => { if (!base.includes(id)) added.add(id); r.register(id, spec); };
  // any main view of the registry that is not live yet (a plain #/<view> route; the list and detail kinds are registered below)
  const mains = reg(p).filter(x => !x.id.includes(".") && x.id !== "tickets" && /^#\/[a-z]+$/.test(x.route || "")).map(x => x.id);
  const sid = free(base, "stats", "board", ...mains);
  assert.ok(sid, "a main surface that is not live yet is left to register: the table holds all of " + mains.join(", "));
  const R = vm.runInContext("LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => 0 })", p.box);
  assert.equal(R.badge({ on: true, live: true, name: "Themes" }).text, "Themes: live");
  assert.equal(R.badge({ on: true, live: false, name: "Stats" }).text, "Stats: simulated");
  assert.equal(R.badge({ on: false, live: true, name: "Themes" }).text, "Themes: simulated", "from file: nothing is live");
  assert.equal(R.badge({ on: true, isApprovals: true, isThemes: true, isSetup: true, isDetail: true, isWorkers: true, name: "Approvals" }).text, "Approvals: simulated", "per-view flags no longer decide liveness");
  assert.equal(R.badge({ on: true, live: true, needsStream: true, stream: false, why: "WHY", name: "Workers" }).text, "Workers: live, WHY");
  assert.equal(R.badge({ on: true, live: true, err: "x", name: "Setup" }).text, "Setup: live, cannot reach the daemon (run ./zn app)");
  assert.equal(typeof r.register, "function", "LiveApp.result.register(id, spec) adds a live renderer");
  let refreshed = 0;
  // the name the badge gives the surface while it is mock is the name it must keep once it is live
  route(p, routeOf(p, sid));
  await p.flush();
  const sname = badge(p).replace(/: simulated.*$/, "");
  assert.ok(sname && sname !== badge(p), "the mock badge names the surface: " + badge(p));
  add(sid, painter(p, sid, "<p>LIVE-STATS</p>", { refresh() { refreshed++; } }));
  route(p, routeOf(p, sid));
  await p.flush();
  assert.ok(p.elOf("#pg-body").innerHTML.includes("LIVE-STATS"), "the view paints through the registered renderer");
  assert.ok(badge(p).startsWith(sname + ": live"), "the badge follows the table and keeps the surface's name: " + badge(p));
  assert.equal(p.elOf("#mocktag").hidden, true, "the mockup tag is hidden on a live surface");
  onlyPartMarks(p.elOf("#pg-body").innerHTML, sid, "a live surface shows no mock mark of its own");
  assert.ok(textOf(parse(p.elOf("#rail").innerHTML)).includes((LIVE_N + added.size) + "/" + TOTAL), "the rail counts the new live surface");
  route(p, "#/coverage");
  await p.flush();
  const row = (() => { let f = null; walk(parse(p.html()), n => { if (n.attrs && n.attrs["data-surface"] === sid) f = f || n; }); return f; })();
  assert.ok(row && row.attrs["data-state"] === "live", "Coverage lists the newly registered surface as live");
  // the 15 s refresh calls the refresh of the surface on screen, and of no other
  every15(p).fn();
  await p.flush();
  assert.equal(refreshed, 0, "on #/coverage the refresh of " + sid + " is not called");
  route(p, routeOf(p, sid));
  await p.flush();
  every15(p).fn();
  await p.flush();
  assert.equal(refreshed, 1, "on its route the 15 s refresh calls the registered refresh of " + sid + " once");
  // a later registration of the same id wins
  add(sid, painter(p, sid, "<p>LIVE-STATS-2</p>"));
  route(p, routeOf(p, sid));
  await p.flush();
  assert.ok(p.elOf("#pg-body").innerHTML.includes("LIVE-STATS-2") && !p.elOf("#pg-body").innerHTML.includes("LIVE-STATS<"), "the later registration of an id replaces the earlier one");
  assert.ok(textOf(parse(p.elOf("#rail").innerHTML)).includes((LIVE_N + added.size) + "/" + TOTAL), "registering an id again does not count it twice");
  // registration reaches the list routes (#/tickets and #/rafts are kind "list" of the surface tickets) and the detail routes
  const lid = free(base, "tickets"), wid = free(base, "worker", "queue", "stat", "event", "guess");
  if (lid) add(lid, painter(p, lid, "<p>LIVE-LIST</p>"));
  if (wid) add(wid, painter(p, wid, "<p>LIVE-WORKER-PAGE</p>"));
  const shows = (lid ? [["#/tickets", "LIVE-LIST", lid], ["#/rafts", "LIVE-LIST", lid]] : []).concat(wid ? [[routeOf(p, wid), "LIVE-WORKER-PAGE", wid]] : []);
  assert.ok(shows.length, "a list route or a detail kind is left to register");
  for (const [hash, word, id] of shows) {
    route(p, hash);
    await p.flush();
    assert.ok(p.elOf("#pg-body").innerHTML.includes(word), hash + ": the registered renderer paints it");
    assert.ok(badge(p).includes(": live"), hash + ": the badge says live: " + badge(p));
    assert.equal(p.elOf("#mocktag").hidden, true, hash + ": the mockup tag is hidden");
    onlyPartMarks(p.elOf("#pg-body").innerHTML, id, hash + ": no mock mark of its own shows");
  }
  // registration reaches a part: its slot in the live view holds the live part, and its mark is gone
  // pick any unlive body part of Workers from the registry (a later ticket may have made workers.queue live)
  const bodyParts = reg(p).filter(x => x.id.startsWith("workers.") && (x.place || "body") === "body").map(x => x.id);
  const qid = free(base, ...bodyParts);
  if (qid) {
    route(p, "#/workers");
    await p.flush();
    assert.ok(marks(p.html()).some(n => n.attrs["data-mock-of"] === qid), "before, live Workers shows the mock part " + qid);
    let partRefreshed = 0;
    add(qid, { part: route => "<p>LIVE-QUEUE " + String(route && route.view) + "</p>", refresh() { partRefreshed++; } });
    route(p, "#/workers");
    await p.flush();
    every15(p).fn();
    await p.flush();
    assert.equal(partRefreshed, 1, "on #/workers the 15 s refresh calls the live part's refresh once");
    const slot = slotOf(p.html(), qid);
    assert.ok(slot && textOf(slot).includes("LIVE-QUEUE workers"), "the part's slot holds the live part, given the route");
    assert.ok(!marks(p.html()).some(n => n.attrs["data-mock-of"] === qid), "the part's mock mark is gone");
    assert.ok(textOf(parse(p.elOf("#rail").innerHTML)).includes((LIVE_N + added.size) + "/" + TOTAL), "the rail counts every registered id once");
  }
  // a part shown in the top bar goes live the same way: its top slot holds the live part, unmarked
  // pick any unlive top part of Approvals from the registry (a later ticket may have made approvals.filter live)
  const topParts = reg(p).filter(x => x.id.startsWith("approvals.") && x.place === "top").map(x => x.id);
  const tid = free(base, ...topParts);
  if (tid) {
    add(tid, { part: () => "<p>LIVE-FILTER</p>" });
    route(p, "#/approvals");
    await p.flush();
    const top = p.elOf('#top [data-slot="' + tid + '"]');
    assert.ok(top.textContent.includes("LIVE-FILTER") && !top.querySelector("[data-mock-of]"), "the top bar's " + tid + " slot holds the live part and no mark");
  }
});

test("AC4: every mock surface shows marked with its owner, no live surface shows a mark, and the mockup tag shows only on mock surfaces", async () => {
  // from file://, every mock view shows its block inside a mark naming its owner (a surface a later ticket made live has no block)
  const liveNow = liveIds(await http("#/themes")), MOCK_NOW = MOCK_IDS.filter(x => !liveNow.includes(x));
  for (const id of MOCK_NOW.filter(x => !x.includes(".") && x !== "talk" && x !== "terminal")) {
    const p0 = loadPage({ protocol: "file:" });
    const p = loadPage({ protocol: "file:", hash: routeOf(p0, id) });
    const m = marks(p.elOf("#pg-body").innerHTML).find(n => n.attrs["data-mock-of"] === id);
    assert.ok(m, id + ": #pg-body holds an element data-mock-of=\"" + id + "\"");
    assert.equal(m.attrs["data-owner"], OWNER[id] || "none", id + ": the mark carries its owner");
    let lab = null; walk(m, n => { if (!lab && n.attrs && /(^|\s)mock-label(\s|$)/.test(n.attrs.class || "")) lab = n; });
    assert.ok(lab && textOf(lab) === label(OWNER[id]), id + ": the mark's label reads '" + label(OWNER[id]) + "'");
    for (const kid of parse(p.elOf("#pg-body").innerHTML).kids) {
      const ok = kid.attrs["data-mock-of"] !== undefined || kid.attrs["data-not-live"] !== undefined || kid.attrs["data-slot"] !== undefined;
      assert.ok(ok, id + ": everything in #pg-body is a mark, a not-live line or a slot, never bare mock content (<" + kid.tag + ">)");
    }
    assert.notEqual(p.elOf("#mocktag").hidden, true, id + ": the mockup tag shows on a mock view");
  }
  // every block's render comes wrapped in its mark, parts and overlays included
  const pk = loadPage({ protocol: "file:" });
  for (const id of MOCK_NOW) {
    const html = String(vm.runInContext("MOCK.render(" + JSON.stringify(id) + ", st.route)", pk.box));
    const top = parse(html).kids;
    assert.ok(top.length === 1 && top[0].attrs["data-mock-of"] === id && top[0].attrs["data-owner"] === (OWNER[id] || "none"), id + ": MOCK.render wraps the block in one mark");
  }
  // over http, live views carry no mark outside the slots that hold their mock parts, and those parts are marked
  for (const id of ["themes", "approvals", "workers", "setup", "coverage"]) {
    const p = await http("#/" + id);
    for (const n of marks(p.html())) assert.ok(within(n, x => x.attrs && x.attrs["data-slot"] !== undefined), id + ": the mark of " + n.attrs["data-mock-of"] + " is inside a part's slot");
    assert.equal(p.elOf("#mocktag").hidden, true, id + ": the mockup tag is hidden on a live view");
  }
  // a live view is painted from the daemon's facts: no not-live line, and what the stub daemon said shows
  for (const [id, word] of [["themes", "alpha"], ["approvals", "f0482"], ["workers", "LIVE-WORKER-1"], ["coverage", "surfaces are live"], ["setup", ""]]) {
    const p = await http("#/" + id);
    const body = p.elOf("#pg-body").innerHTML;
    assert.ok(body.trim() && !/data-not-live="/.test(body), id + ": over http the live view is painted, not left saying it is not live");
    if (word) assert.ok(textOf(parse(body)).includes(word), id + ": it shows the daemon's '" + word + "'");
  }
  const pa = await http("#/approvals");
  const livePa = liveIds(pa) || [];
  for (const part of ["approvals.actions", "approvals.chat", "approvals.filter"]) {
    if (livePa.includes(part)) continue; // a later ticket made this part live: no mock mark to check
    assert.ok(marks(pa.html()).some(n => n.attrs["data-mock-of"] === part && within(n, x => x.attrs && x.attrs["data-slot"] === part)), "live Approvals shows its mock part " + part + " marked in its slot");
  }
  // under live Approvals no made-up walkthrough shows: its mock parts hold the ruling, the conversation and the filter only
  for (const n of marks(pa.html())) for (const w of ["What this is", "What you asked for", "What was built", "The guesses", "An example of the difference", "Where it came up"])
    assert.ok(!textOf(n).includes(w), "live Approvals' mock part " + n.attrs["data-mock-of"] + " shows no walkthrough text ('" + w + "')");
  // a mock act's toast on a live view carries its mark's label and owner, so it never reads as real
  if (!livePa.includes("approvals.actions")) {
    const mark = () => pa.elOf('[data-slot="approvals.actions"] section[data-mock-of="approvals.actions"]');
    for (let k = 0; k < 12 && mark().querySelector('[data-act="approve"][disabled]'); k++) { const f = mark().querySelector('[data-act="fine"]'); if (f) pa.click(f); pa.tick(1); }
    pa.click(mark().querySelector('[data-act="approve"]'));
    const dlg = pa.elOf('#modal section[data-mock-of="approvals.actions"]');
    assert.ok(dlg.getAttribute("data-owner") === "f0482" && dlg.querySelector(".mock-label").textContent === label("f0482"), "the approve dialog of the mock part is marked with its owner");
    pa.click(dlg.querySelector('[data-act="yes-approve"]'));
    const toasts = pa.all("#toasts .toast");
    assert.ok(toasts.length, "approving in the mock part shows a toast");
    for (const toast of toasts) assert.ok(toast.getAttribute("data-mock-of") === "approvals.actions" && toast.getAttribute("data-owner") === "f0482" && toast.querySelector(".mock-label") && toast.querySelector(".mock-label").textContent === label("f0482"), "the toast carries the label 'Mock · f0482' and its owner: " + toast.outerHTML.slice(0, 200));
    assert.equal(pa.elOf("#mocktag").hidden, true, "on live Approvals the page-wide mockup tag stays hidden; the toast's own label says it is mock");
  }
  const pw = await http("#/workers");
  const livePw = liveIds(pw) || [];
  if (!livePw.includes("workers.queue")) {
    assert.ok(marks(pw.html()).some(n => n.attrs["data-mock-of"] === "workers.queue"), "live Workers shows the mock queue marked");
    assert.ok(!pw.html().includes("srcbadge sim"), "the live Workers view no longer labels the queue with its own 'simulated' badge");
  }
  const ps = await http("#/stats");
  const livePs = liveIds(ps) || [];
  if (!livePs.includes("stats")) {
    assert.notEqual(ps.elOf("#mocktag").hidden, true, "over http the mockup tag shows on a mock view");
    assert.ok(badge(ps).startsWith("Stats: simulated"), "over http a mock view's badge says simulated: " + badge(ps));
  }
});

test("AC5: the rail shows live surfaces out of all, and Coverage lists every surface with its owner, the owner's status and mock or live", async () => {
  const p = await http("#/coverage");
  const REG = p.json("SURFACES"), LIVE = liveIds(p), LIVE_N = LIVE.length;
  assert.equal(REG.length, TOTAL, "the page's registry has the same surfaces from file:// and over http");
  const rail = parse(p.elOf("#rail").innerHTML);
  let cov = null; walk(rail, n => { if (!cov && n.attrs && n.attrs["data-v"] === "coverage") cov = n; });
  assert.ok(cov, "the rail has a Coverage entry (data-v=\"coverage\")");
  assert.ok(textOf(cov).includes(LIVE_N + "/" + TOTAL), "the Coverage entry shows " + LIVE_N + "/" + TOTAL + ": " + textOf(cov));
  // the rail's entries are the page's NAV entries, each once (Setup once), over http and from file://, and f0578's eight are among them in order
  const NAV8 = ["themes", "approvals", "workers", "stats", "tickets", "board", "setup", "coverage"];
  const NAV = p.json("NAV.map(n => n[0])");
  const entries = q0 => q0.all('#rail [data-act="nav"]').map(e => e.getAttribute("data-v"));
  assert.deepEqual(entries(p), NAV, "over http the rail holds NAV's entries, each once, Setup once");
  assert.deepEqual(entries(loadPage({ protocol: "file:" })), NAV, "from file:// too");
  assert.deepEqual(NAV.filter(x => NAV8.includes(x)), NAV8, "f0578's eight entries are all there, in their order");
  await p.flush();
  const body = p.elOf("#pg-body").innerHTML;
  assert.ok(textOf(parse(body)).includes(LIVE_N + " of " + TOTAL + " surfaces are live"), "Coverage says how many are live");
  const rows = {}; walk(parse(body), n => { if (n.attrs && n.attrs["data-surface"] !== undefined) rows[n.attrs["data-surface"]] = n; });
  assert.deepEqual(Object.keys(rows).sort(), REG.map(s => s.id).sort(), "one row per surface of the registry");
  const words = { "approvals.actions": "waiting for your approval", setup: "done", coverage: "in code (active)", stats: "in the backlog", "workers.queue": "not in the units index", board: "no ticket yet" };
  for (const [id, w] of Object.entries(words)) assert.ok(textOf(rows[id]).includes(w), id + ": the owner's status reads '" + w + "': " + textOf(rows[id]));
  for (const [id, , state] of WANT) { assert.ok(rows[id], "Coverage lists f0578's surface " + id); if (state === "live") assert.equal(rows[id].attrs["data-state"], "live", id + " stays live"); }
  for (const { id, owner } of REG) {
    assert.equal(rows[id].attrs["data-state"], LIVE.includes(id) ? "live" : "mock", id + " is " + (LIVE.includes(id) ? "live" : "mock") + " by live.js's table");
    if (owner) { let a = null; walk(rows[id], n => { if (!a && n.tag === "a" && n.attrs.href === "#/ticket/" + owner) a = n; }); assert.ok(a, id + ": the owner is a link to #/ticket/" + owner); }
  }
  const urls = p.registry.fetches.map(f => f.url);
  assert.ok(urls.includes("/api/units") && urls.includes("/api/approvals"), "Coverage reads the units and the approvals facts: " + urls.join(" "));
  // the statuses follow the facts: a change in the units index shows at the next refresh, with no reload
  const facts = daemon();
  const q = loadPage({ protocol: "http:", hash: "#/coverage", live: true, facts });
  await q.flush();
  const status = () => { let f = null; walk(parse(q.elOf("#pg-body").innerHTML), n => { if (!f && n.attrs && n.attrs["data-surface"] === "stats") f = n; }); return f ? textOf(f) : ""; };
  assert.ok(status().includes("in the backlog"), "a direct load of #/coverage shows the owners' statuses: " + status());
  const units = JSON.parse(JSON.stringify(facts["/api/units"].facts));
  units.units.find(u => u.id === "f0446").state = "done";
  units.at = (units.at || 0) + 1;
  units.sig = String(units.sig || "") + "-2";
  facts["/api/units"] = { state: "ok", facts: units };
  const every = q.registry.intervals.find(t => t.ms === 15000);
  assert.ok(every, "live.js refreshes every 15 seconds");
  every.fn();
  await q.flush();
  assert.ok(status().includes("done"), "after the units index changes, the next refresh shows f0446 done: " + status());
});

test("AC6: a live ticket, raft or tributary page stays as painted while the simulation ticks", async () => {
  for (const [hash, word] of [["#/ticket/c0001", "LIVE-TITLE"], ["#/raft/R0001", "LIVE-RAFT"], ["#/tributary/alpha", "alpha"]]) {
    const p = await http("#/themes");
    route(p, hash);
    await p.flush();
    const painted = p.elOf("#pg-body").innerHTML;
    assert.ok(painted.includes(word), hash + ": the live page is painted");
    p.tick(40);
    await p.flush();
    assert.equal(p.elOf("#pg-body").innerHTML, painted, hash + ": 40 ticks leave the live page as it was");
  }
});

test("AC7: from file:// nothing is fetched, mock surfaces show their marked blocks and surfaces without a block say which ticket makes them live", () => {
  for (const id of LIVE_IDS) {
    const p0 = loadPage({ protocol: "file:" });
    const hash = { ticket: "#/ticket/c0001", raft: "#/raft/R0001", tributary: "#/tributary/alpha" }[id] || routeOf(p0, id);
    const p = loadPage({ protocol: "file:", hash, live: true });
    const body = parse(p.elOf("#pg-body").innerHTML);
    let nl = null; walk(body, n => { if (!nl && n.attrs && n.attrs["data-not-live"] === id) nl = n; });
    assert.ok(nl, id + ": #pg-body holds data-not-live=\"" + id + "\"");
    assert.ok(textOf(nl).includes(OWNER[id] + " not live yet"), id + ": it reads '" + OWNER[id] + " not live yet': " + textOf(nl));
    assert.deepEqual(p.registry.fetches, [], id + ": nothing is fetched from file://");
    assert.ok(badge(p).includes("simulated") || p.elOf("#srcbadge").innerHTML === "", id + ": nothing claims to be live from file://");
  }
  const pa = loadPage({ protocol: "file:", hash: "#/approvals", live: true });
  const liveFile = liveIds(pa) || [];
  if (!liveFile.includes("approvals.actions"))
    assert.ok(marks(pa.html()).some(n => n.attrs["data-mock-of"] === "approvals.actions"), "from file:// Approvals still shows its mock actions, marked");
  const rail = textOf(parse(pa.elOf("#rail").innerHTML));
  assert.ok(rail.includes("0/" + TOTAL), "from file:// the rail counts no live surface: " + rail);
});
