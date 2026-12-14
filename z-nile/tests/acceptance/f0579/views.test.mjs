// f0579 AC1 to AC4, AC11, AC12, AC15 and AC17: the five new mock surfaces, their rail entries, the Ideas workspace, the Designs
// and Rafts lists, the item reader, a clean load in both themes, and no existing view changed. Run: ZN_APP_DIR=<z-nile/app>
// node --test views.test.mjs. The page runs in the harness's small DOM; the repository is only read (AC17 reads the page of
// the branch's merge base with origin/main through git show, into a fresh folder under the system's temporary directory).
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { loadPage, readApp, appDir, inlineScripts, parse, walk, textOf } from "./page-harness.mjs";
import { NEW, OWNER, RAIL, ROUTES, IDEAS } from "./facts.mjs";

const file = hash => loadPage({ protocol: "file:", hash });
const stub = () => ({
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
});
const http = async hash => { const p = loadPage({ protocol: "http:", hash, live: true, facts: stub() }); await p.flush(); return p; };
/** Surfaces live.js registers: a surface a later ticket turned live is skipped here (its own ticket holds it). */
const LIVE = await (async () => { const p = loadPage({ protocol: "http:", hash: "#/themes", live: true, facts: stub() }); await p.flush(); return p.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || []; })();
const has = id => !LIVE.includes(id);
const allMock = (...ids) => ids.every(has);

/** The marks of a surface on screen (not in the dialog, not a toast). */
const marks = (p, id) => p.all('[data-mock-of="' + id + '"]').filter(e => !e.closest("#modal") && !e.classList.contains("toast"));
const mark = (p, id) => { const m = marks(p, id); assert.equal(m.length, 1, id + " shows one mark on screen"); return m[0]; };
const text = el => textOf(parse(el.innerHTML.replace(/<style[\s\S]*?<\/style>/g, "")));
const go = async (p, hash) => { p.go(hash); await p.flush(); };
const ideaIds = p => mark(p, "ideas").querySelectorAll("[data-idea-sel]").map(e => e.getAttribute("data-idea-sel")).sort();

test("AC1: the five new surfaces are registered, each with its own mock block, its route and a mark naming its owner", async () => {
  const { page } = readApp();
  const p = file("#/flow");
  const reg = p.json("SURFACES");
  const ids = reg.map(s => s.id);
  assert.equal(new Set(ids).size, ids.length, "registry ids stay unique");
  for (const [id, route, owner] of NEW) {
    const row = reg.find(s => s.id === id);
    assert.ok(row, "the registry lists " + id);
    assert.equal(row.owner, owner, id + " is owned by " + owner);
    assert.ok(typeof row.title === "string" && row.title.trim() && typeof row.where === "string" && row.where.trim(), id + " has a title and says where it shows");
    if (id === "reader") assert.ok(typeof row.route === "string" && row.route.startsWith(route) && row.route.length > route.length, "the reader's sample route is a ticket under #/designs/: " + row.route);
    else assert.equal(row.route, route, id + " is opened at " + route);
  }
  const blocks = inlineScripts(page).filter(s => "data-mock" in s.attrs).map(s => s.attrs["data-mock"]);
  for (const [id] of NEW) assert.equal(blocks.filter(b => b === id).length, has(id) ? 1 : 0, id + (has(id) ? ": one block" : " is live: no block"));
  // routes: Ideas and one idea, Flow, the two lists, and the reader under either list; today's routes keep their surfaces
  const want = [["#/ideas", "ideas", null, null, "ideas"], ["#/ideas/d0593", "ideas", null, "d0593", "ideas"], ["#/flow", "flow", null, null, "flow"], ["#/designs", "designs", null, null, "designs"], ["#/raftlist", "raftlist", null, null, "raftlist"], ["#/designs/c0553", "designs", "reader", "c0553", "reader"], ["#/raftlist/R0281", "raftlist", "reader", "R0281", "reader"], ["#/rafts", "tickets", "list", null, "tickets"], ["#/tickets", "tickets", "list", null, "tickets"]];
  for (const [hash, view, kind, id, surface] of want) {
    p.box.location.hash = hash;
    const r = p.json("parseRoute()");
    assert.equal(r.view, view, hash + " opens the " + view + " view");
    assert.equal(r.kind, kind, hash + " has kind " + kind);
    if (id) assert.equal(r.id, id, hash + " carries the id " + id);
    assert.equal(p.run("surfaceOf(parseRoute())"), surface, hash + " shows the surface " + surface);
  }
  // each route shows its surface's block in a mark labelled with the owner, from file:// and over http
  for (const [hash, id] of ROUTES) {
    if (!has(id)) continue; // a later ticket made it live: no mock mark
    for (const q of [file(hash), await http(hash)]) {
      const m = mark(q, id);
      assert.equal(m.getAttribute("data-owner"), OWNER[id], hash + ": the mark names " + OWNER[id]);
      assert.ok(text(m).includes("Mock · " + OWNER[id]), hash + ": the mark's label reads Mock · " + OWNER[id]);
      assert.ok(q.elOf("#pg-body").contains(m), hash + ": the mark is in the view's body");
      assert.ok(text(m).replace("Mock · " + OWNER[id], "").trim().length > 200, hash + ": the block draws its view, not an empty mark");
    }
  }
  if (has("flow")) {
    const h = await http("#/flow");
    assert.notEqual(h.elOf("#mocktag").hidden, true, "over http the mockup tag shows on a new view: it is mock");
  }
});

test("AC2: the rail has one entry each for Ideas, Flow, Designs and Rafts, and each opens its view", async () => {
  if (!allMock("ideas", "flow", "designs", "raftlist")) return;
  for (const proto of ["file:", "http:"]) {
    const p = proto === "file:" ? file("#/approvals") : await http("#/approvals");
    const entries = p.all('#rail [data-act="nav"]').map(e => e.getAttribute("data-v"));
    assert.equal(new Set(entries).size, entries.length, proto + " the rail holds each entry once: " + entries.join(" "));
    for (const [v, label] of RAIL) {
      const b = p.all('#rail [data-act="nav"][data-v="' + v + '"]');
      assert.equal(b.length, 1, proto + " the rail has the entry " + v);
      assert.ok(textOf(parse(b[0].outerHTML)).includes(label), proto + " the " + v + " entry reads " + label);
    }
    const total = p.json("SURFACES").length;
    assert.ok(textOf(parse(p.elOf("#rail").innerHTML)).includes("/" + total), proto + " the rail's count is out of every surface, the new ones included (" + total + ")");
  }
  for (const [v] of RAIL) {
    const p = file("#/approvals");
    p.click('#rail [data-act="nav"][data-v="' + v + '"]');
    await p.flush();
    assert.equal(p.box.location.hash, "#/" + v, "the " + v + " entry routes to #/" + v);
    mark(p, v);
    assert.equal(p.all('#rail [aria-current="page"]').map(e => e.getAttribute("data-v")).join(), v, "the " + v + " entry shows as the current page");
  }
});

test("AC3: Ideas lists every made-up idea, its four filters narrow the list, and only the ideas a worker holds say Maturing now", async () => {
  if (!allMock("ideas")) return;
  const p = file("#/ideas");
  assert.deepEqual(ideaIds(p), IDEAS.ids.slice().sort(), "the list shows every idea");
  assert.ok(text(mark(p, "ideas")).includes("Showing " + IDEAS.total + " of " + IDEAS.total + " ideas"), "the count says all are shown");
  for (const k of ["project", "tributary", "type", "state"]) assert.equal(mark(p, "ideas").querySelectorAll('select[data-ideas-flt="' + k + '"]').length, 1, "the filter bar has a " + k + " filter");
  for (const [k, vals] of Object.entries(IDEAS.options)) {
    const opts = mark(p, "ideas").querySelector('select[data-ideas-flt="' + k + '"]').querySelectorAll("option").map(o => o.value).filter(Boolean).sort();
    assert.deepEqual(opts, vals, "the " + k + " filter offers every value the ideas hold");
  }
  for (const [flt, want] of IDEAS.filters) {
    const q = file("#/ideas");
    for (const [k, v] of Object.entries(flt)) q.choose('select[data-ideas-flt="' + k + '"]', v);
    assert.deepEqual(ideaIds(q), want.slice().sort(), JSON.stringify(flt) + " narrows the list to " + want.join(", "));
    assert.ok(text(mark(q, "ideas")).includes("Showing " + want.length + " of " + IDEAS.total + " ideas"), JSON.stringify(flt) + ": the count follows");
    for (const k of Object.keys(flt)) q.choose('select[data-ideas-flt="' + k + '"]', "");
    assert.equal(ideaIds(q).length, IDEAS.total, JSON.stringify(flt) + ": choosing All again shows every idea");
  }
  for (const id of IDEAS.ids) {
    const card = mark(p, "ideas").querySelector('[data-idea-sel="' + id + '"]');
    const t = textOf(parse(card.outerHTML));
    if (IDEAS.worker[id]) assert.ok(t.includes("Maturing now · " + IDEAS.worker[id]), id + " is held by " + IDEAS.worker[id] + " and says so: " + t);
    else assert.ok(!t.includes("Maturing now"), id + " is held by no worker and has no Maturing now badge");
    assert.equal(card.getAttribute("href"), "#/ideas/" + id, id + " opens at #/ideas/" + id);
  }
});

test("AC4: an idea's detail shows its whole text, open findings and review history, and New idea, Edit idea and Re-challenge each open a mock dialog", async () => {
  if (!allMock("ideas")) return;
  const p = file("#/ideas/" + IDEAS.open);
  const d = mark(p, "ideas").querySelector(".ideas-detail");
  assert.ok(d, "the detail pane shows");
  const secs = d.querySelectorAll("[data-sec]").map(e => e.getAttribute("data-sec"));
  assert.deepEqual(secs, ["Problem", "Solution", "Non-goals", "Open findings", "Review history"], "the pane shows Problem, Solution, Non-goals, open findings and review history");
  for (const s of d.querySelectorAll("[data-sec]")) assert.ok(textOf(parse(s.innerHTML)).length > 20, s.getAttribute("data-sec") + " has its text");
  assert.ok(/idea-review-001 F2/.test(textOf(parse(d.innerHTML))) && /ruling/.test(textOf(parse(d.innerHTML))), "the open finding names its review and waits for a ruling");
  assert.ok(/idea-review-001/.test(textOf(parse(d.querySelector('[data-sec="Review history"]').innerHTML))) && /idea-refute-001/.test(textOf(parse(d.querySelector('[data-sec="Review history"]').innerHTML))), "the history lists the review and its refute");
  assert.ok(mark(p, "ideas").querySelector('[data-idea-sel="' + IDEAS.open + '"]').classList.contains("is-sel"), "the open idea's card is marked selected");
  assert.ok(text(mark(file("#/ideas/zz9999"), "ideas")).includes("There is no idea zz9999 in this mockup."), "an unknown idea says so");
  assert.equal(mark(file("#/ideas/" + IDEAS.inDesign), "ideas").querySelectorAll('[data-act="edit"], [data-act="rechallenge"]').length, 0, "an idea in design is not edited or re-challenged here");
  const dialog = q => { const m = q.elOf("#modal"); return m.hidden ? null : m.querySelector('[data-mock-of="ideas"]'); };
  const toastOf = q => q.all("#toasts > *").filter(t => t.getAttribute("data-mock-of") === "ideas" && t.getAttribute("data-owner") === "f0563");
  // New idea: opens, cancels, refuses an empty title, queues one with a title and opens it
  const n = file("#/ideas");
  n.click('[data-mock-of="ideas"] [data-act="new"]');
  await n.flush();
  assert.ok(dialog(n), "New idea opens a dialog marked as the Ideas mock");
  assert.equal(dialog(n).getAttribute("data-owner"), "f0563", "the dialog names f0563");
  n.click('#modal [data-act="close"]');
  await n.flush();
  assert.equal(dialog(n), null, "Cancel closes it");
  n.click('[data-mock-of="ideas"] [data-act="new"]');
  await n.flush();
  n.click('#modal button[type="submit"]');
  await n.flush();
  assert.ok(dialog(n) && textOf(parse(dialog(n).innerHTML)).includes("Give the idea a title."), "an empty title keeps the dialog open and says why");
  n.click('#modal input[name="title"]');
  n.type("Rivers show a legend");
  n.click('#modal button[type="submit"]');
  await n.flush();
  assert.equal(dialog(n), null, "a titled idea closes the dialog");
  assert.ok(toastOf(n).length, "a toast marked as the Ideas mock says the idea is queued");
  assert.equal(n.box.location.hash, "#/ideas/" + IDEAS.next, "the new idea opens");
  assert.ok(text(mark(n, "ideas")).includes("Rivers show a legend") && text(mark(n, "ideas")).includes("Showing " + (IDEAS.total + 1) + " of " + (IDEAS.total + 1) + " ideas"), "the list holds it");
  assert.ok(textOf(parse(mark(n, "ideas").querySelector('[data-idea-sel="' + IDEAS.next + '"]').outerHTML)).includes("Queued"), "it is queued");
  // Edit idea: a scope change to a captured idea needs a scope decision note
  const e = file("#/ideas/" + IDEAS.captured);
  e.click('[data-mock-of="ideas"] [data-act="edit"]');
  await e.flush();
  assert.ok(dialog(e), "Edit idea opens a dialog");
  for (const f of ["title", "problem", "solution", "nonGoals", "scope"]) assert.equal(e.all('#modal [name="' + f + '"]').length, 1, "the edit dialog has the field " + f);
  e.click('#modal input[name="title"]');
  e.type(" now");
  e.click('#modal button[type="submit"]');
  await e.flush();
  assert.ok(dialog(e) && textOf(parse(dialog(e).innerHTML)).includes("Enter a scope decision note before saving scope changes to a captured idea."), "a captured idea's scope change without a note is refused");
  e.click('#modal input[name="scope"]');
  e.type("owner: yes");
  e.click('#modal button[type="submit"]');
  await e.flush();
  assert.equal(dialog(e), null, "with a note it saves");
  assert.ok(text(mark(e, "ideas")).includes(" now"), "the detail shows the edited title");
  assert.ok(toastOf(e).length, "the save shows a marked toast");
  // Re-challenge: a dialog, then the idea is queued again
  const r = file("#/ideas/" + IDEAS.captured);
  r.click('[data-mock-of="ideas"] [data-act="rechallenge"]');
  await r.flush();
  assert.ok(dialog(r), "Re-challenge opens a dialog");
  r.click('#modal button[type="submit"]');
  await r.flush();
  assert.equal(dialog(r), null, "confirming closes it");
  assert.ok(textOf(parse(mark(r, "ideas").querySelector('[data-idea-sel="' + IDEAS.captured + '"]').outerHTML)).includes("Queued"), "the idea is queued again");
});

test("AC11: the Designs list holds every ticket and the Rafts list every raft, and each row opens the item reader", async () => {
  if (!allMock("flow", "designs", "raftlist", "reader")) return;
  const p = file("#/designs"), flow = file("#/flow");
  const cards = flow.all('[data-mock-of="flow"] .ws-card[data-node]').map(e => e.getAttribute("data-node")).sort();
  const rows = mark(p, "designs").querySelectorAll("tr[data-row]");
  assert.deepEqual(rows.map(r => r.getAttribute("data-row")).sort(), cards, "one Designs row per ticket of the plan, the same tickets Flow draws");
  for (const r of rows) {
    const id = r.getAttribute("data-row"), a = r.querySelector('a[href="#/designs/' + id + '"]');
    assert.ok(a, id + ": the row links to #/designs/" + id);
    const q = file("#/designs");
    await go(q, a.getAttribute("href"));
    const rd = mark(q, "reader");
    assert.equal(rd.querySelector("[data-doc]").getAttribute("data-doc"), id, id + ": the row opens the reader on that ticket");
  }
  const rp = file("#/raftlist");
  const hulls = flow.all('[data-mock-of="flow"] .ws-hull[data-node]').map(e => e.getAttribute("data-node")).sort();
  const rrows = mark(rp, "raftlist").querySelectorAll("tr[data-row]");
  assert.deepEqual(rrows.map(r => r.getAttribute("data-row")).sort(), hulls, "one Rafts row per raft, the same rafts Flow draws");
  for (const r of rrows) {
    const id = r.getAttribute("data-row");
    assert.ok(r.querySelector('a[href="#/raftlist/' + id + '"]'), id + ": the row links to #/raftlist/" + id);
    const q = file("#/raftlist/" + id);
    assert.equal(mark(q, "reader").querySelector("[data-doc]").getAttribute("data-doc"), id, id + ": the reader opens on that raft");
    const members = r.querySelectorAll(".dl-members a").map(a => a.getAttribute("href"));
    const inFlow = flow.all('[data-mock-of="flow"] .ws-hull[data-node="' + id + '"] .ws-card[data-node]').map(e => "#/designs/" + e.getAttribute("data-node"));
    assert.deepEqual(members, inFlow, id + ": the row lists its members in Flow's layer order");
  }
});

test("AC12: the item reader shows a ticket's whole document and a raft's document with its members in layer order", async () => {
  if (!allMock("reader")) return;
  const p = file("#/designs/c0553");
  const rd = mark(p, "reader");
  const secs = rd.querySelectorAll("[data-sec]").map(e => e.getAttribute("data-sec"));
  assert.deepEqual(secs, ["Problem", "Solution", "Non-goals", "Design", "Acceptance criteria", "Guesses", "Reviews and refutes", "Rework notes", "Provenance"], "a ticket's reader shows every part of the ticket");
  const doc = p.json("(() => { const w = world(); return w.wsDoc(w.wsState, 'c0553'); })()");
  assert.ok(doc && Array.isArray(doc.sections), "the kit's wsDoc gives the ticket's document");
  for (const s of doc.sections) {
    const body = rd.querySelector('[data-sec="' + s.h + '"] .rd-body');
    assert.ok(body, s.h + " has a body");
    assert.equal(body.textContent, s.body, s.h + " is shown whole, not cut short");
  }
  const design = doc.sections.find(s => s.h === "Design").body;
  assert.ok(design.length >= 1500 && /End of the Design of c0553\.$/.test(design), "the Design is long and its end is shown (" + design.length + " characters)");
  assert.ok(!/…/.test(text(rd)), "nothing in the reader is elided");
  assert.ok((doc.sections.find(s => s.h === "Guesses").body.match(/^G\d+ /gm) || []).length >= 4, "the guesses are listed");
  const { page } = readApp();
  const css = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  for (const m of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) if (/\.rd-/.test(m[1])) assert.ok(!/max-height|overflow:\s*(hidden|clip)|text-overflow|line-clamp/.test(m[2]), "the reader's CSS clips nothing: " + m[1].trim());
  assert.ok(!/ style="/.test(rd.innerHTML), "the reader's markup has no inline style that could clip it");
  // a raft: its document, then its members in layer order
  const q = file("#/raftlist/R0281");
  const rr = mark(q, "reader");
  assert.deepEqual(rr.querySelectorAll("[data-sec]").map(e => e.getAttribute("data-sec")), ["Theme", "Order & dependencies", "State", "Members"], "a raft's reader shows its document and its members");
  const rdoc = q.json("(() => { const w = world(); return w.wsDoc(w.wsState, 'R0281'); })()");
  for (const s of rdoc.sections) assert.equal(rr.querySelector('[data-sec="' + s.h + '"] .rd-body').textContent, s.body, "the raft's " + s.h + " is shown whole");
  const ms = rr.querySelectorAll("[data-member]").map(e => e.getAttribute("data-member"));
  assert.deepEqual(ms, ["f0339", "f0562"], "R0281's members in layer order: f0339, then f0562 which builds on it");
  for (const m of ms) assert.ok(rr.querySelector('[data-member="' + m + '"] a[href="#/designs/' + m + '"]'), m + " links to its own reader");
  const deps = q.json("(() => { const w = world(); return w.wsState.issues.map(i => [i.id, i.deps]); })()");
  const D = Object.fromEntries(deps);
  for (const rid of ["R0254", "R0272", "R0273", "R0281"]) {
    const order = mark(file("#/raftlist/" + rid), "reader").querySelectorAll("[data-member]").map(e => e.getAttribute("data-member"));
    order.forEach((m, i) => assert.ok(!order.slice(i + 1).some(later => D[m].includes(later)), rid + ": " + m + " comes after every member it depends on"));
  }
  assert.ok(text(mark(file("#/designs/zz9999"), "reader")).includes("There is no ticket or raft zz9999 in this mockup."), "an unknown id says so");
});

test("AC15: every new view renders in light and dark theme, from file:// and over http, with no console error", async () => {
  for (const [hash, id] of ROUTES) {
    if (!has(id)) continue;
    for (const proto of ["file:", "http:"]) {
      const p = proto === "file:" ? file(hash) : await http(hash);
      for (const theme of ["dark", "light"]) {
        p.click('#top [data-act="theme"]');
        await p.flush();
        assert.equal(p.doc.documentElement.getAttribute("data-theme"), theme, "the theme switch sets " + theme);
        p.tick(4);
        mark(p, id);
      }
      assert.deepEqual(p.registry.errors, [], proto + " " + hash + ": no console error in either theme");
    }
  }
});

test("AC17: no existing view is replaced, edited or removed: blocks, registry rows, rail entries, routes, CSS and kit lines and live.js are as on the merge base, but for a surface the live table now holds", async () => {
  const dir = appDir();
  // the page before f0579: ZN_BASE_APP names its folder, or else it is the branch's merge base with origin/main, written to a
  // fresh folder under the system's temporary directory and removed at the end
  let baseDir = process.env.ZN_BASE_APP, tmp = null;
  if (!baseDir) {
    const git = (...a) => spawnSync("git", ["-C", dir, ...a], { encoding: "utf8", maxBuffer: 64 << 20 });
    const top = git("rev-parse", "--show-toplevel").stdout.trim();
    const mb = git("merge-base", "HEAD", "origin/main").stdout.trim();
    assert.ok(top && mb, "the branch has a merge base with origin/main");
    const rel = path.relative(top, fs.realpathSync(dir)).split(path.sep).join("/");
    tmp = fs.mkdtempSync(path.join(os.tmpdir(), "f0579-base-"));
    for (const f of ["index.html", "live.js"]) fs.writeFileSync(path.join(tmp, f), git("show", mb + ":" + rel + "/" + f).stdout);
    baseDir = tmp;
  }
  try {
    const base = readApp(baseDir), head = readApp(dir);
    assert.ok(base.page.length > 1000, "the base page was read");
    // a surface a later ticket made live is registered in live.js and has no block: the live table of each page says which, never a missing block
    const tableOf = async d => { const q = loadPage({ dir: d, protocol: "http:", hash: "#/themes", live: true, facts: stub() }); await q.flush(); return q.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || []; };
    const baseLive = await tableOf(baseDir), headLive = await tableOf(dir), turned = headLive.filter(id => !baseLive.includes(id));
    for (const id of baseLive) assert.ok(headLive.includes(id), id + " was live on the merge base and still is");
    if (!turned.length) assert.equal(head.live, base.live, "live.js is unchanged");
    const blocks = page => Object.fromEntries(inlineScripts(page).filter(s => "data-mock" in s.attrs).map(s => [s.attrs["data-mock"], s.text]));
    const hb = blocks(head.page);
    for (const [id, t] of Object.entries(blocks(base.page))) {
      if (!turned.includes(id)) assert.equal(hb[id], t, "the mock block " + id + " is byte for byte as it was");
    }
    const firstStyle = page => page.slice(page.indexOf("<style"), page.indexOf("</style>"));
    const kitOf = page => (inlineScripts(page).find(s => s.attrs.id === "kit") || { text: "" }).text;
    // a surface turned live takes its block's own CSS and kit lines with it (the gate's unused-kit rule asks for it): only then may a line be missing
    for (const [what, of] of turned.length ? [] : [["the first <style>", firstStyle], ["the kit", kitOf]]) {
      const have = new Map();
      for (const l of of(head.page).split("\n")) have.set(l, (have.get(l) || 0) + 1);
      for (const l of of(base.page).split("\n")) { assert.ok(have.get(l) > 0, what + " keeps the line: " + l.slice(0, 120)); have.set(l, have.get(l) - 1); }
    }
    const bp = loadPage({ dir: baseDir, protocol: "file:" }), hp = loadPage({ protocol: "file:" });
    const regOf = x => x.json("typeof SURFACES === 'undefined' ? [] : SURFACES"), breg = regOf(bp), hreg = regOf(hp);
    for (const row of breg) assert.deepEqual(hreg.find(s => s.id === row.id), row, "the registry row " + row.id + " is as it was");
    const navOf = page => { const m = /const NAV = (\[[^\n]*\]);/.exec(page); return m ? JSON.parse(m[1]) : []; };
    const hn = navOf(head.page).map(e => JSON.stringify(e));
    for (const e of navOf(base.page)) assert.ok(hn.includes(JSON.stringify(e)), "the rail entry " + e[0] + " is as it was");
    const hashes = breg.map(s => s.route).filter(Boolean).concat(["#/rafts", "#/tickets/rafts", "#/settings", "#/approvals/c0001", "#/tickets/c0553"]);
    for (const h of hashes) {
      bp.box.location.hash = h; hp.box.location.hash = h;
      assert.deepEqual(hp.json("parseRoute()"), bp.json("parseRoute()"), h + " opens what it opened before");
      const sOf = x => x.run("typeof surfaceOf === 'function' ? surfaceOf(parseRoute()) : parseRoute().view");
      assert.equal(sOf(hp), sOf(bp), h + " shows the surface it showed before");
    }
  } finally { if (tmp) fs.rmSync(tmp, { recursive: true, force: true }); }
});
