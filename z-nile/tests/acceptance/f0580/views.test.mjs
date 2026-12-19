// f0580 AC7 to AC10: what the new parts of Workers, Stats, the Talk popover and Ideas show and do: f0566's Next up, waiting
// list, stale claims and Launch (AC7); f0446's stats explorer and saved views (AC8); f0432's note in the Talk popover (AC9);
// and the provisional attachments of an idea, through the shell's file drop and paste (AC10). Run: ZN_APP_DIR=<z-nile/app>
// node --test views.test.mjs. The page runs in the harness's small DOM; nothing is written. A part its owner has turned live
// (registered in live.js) is skipped: its own ticket's tests hold it then.
import test from "node:test";
import assert from "node:assert/strict";
import { loadPage, parse, textOf } from "./page-harness.mjs";
import { EXPLORER, BUCKETS, TABLE, ATTACH } from "./facts.mjs";

const file = hash => loadPage({ protocol: "file:", hash });
const marks = (p, id) => p.all('[data-mock-of="' + id + '"]').filter(e => !e.closest("#modal") && !e.classList.contains("toast"));
const mark = (p, id) => { const m = marks(p, id); assert.equal(m.length, 1, id + " shows one mark on screen"); return m[0]; };
const text = el => textOf(parse(el.innerHTML.replace(/<style[\s\S]*?<\/style>/g, ""))).replace(/\s+/g, " ");
const toasts = (p, id) => p.all('#toasts .toast[data-mock-of="' + id + '"]').map(t => text(t));
const q1 = (el, sel) => { const x = el.querySelectorAll(sel)[0]; assert.ok(x, "found " + sel); return x; };
const stub = () => ({
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
});
/** The surfaces registered on the page and live.js's table: a retired or live part skips its legacy mock case. */
const REG_IDS = new Set((file("").json("typeof SURFACES === 'undefined' ? [] : SURFACES") || []).map(s => s.id));
const LIVE = await (async () => { const p = loadPage({ protocol: "http:", hash: "", live: true, facts: stub() }); await p.flush(); return p.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || []; })();
/** Whether a part is still registered and a mock: its block must then be on the page, or the case fails. */
const has = (p, id) => REG_IDS.has(id) && !LIVE.includes(id);
const typeInto = (p, el, s) => { el.focus(); p.type(s); };

test("AC7: Workers shows f0566's ranked Next up and what waits or is skipped, releases or stops a stale claim, and launches a background worker that the queue shows launching", () => {
  const p = file("#/workers");
  const qm = () => mark(p, "workers.queue");
  if (has(p, "workers.queue")) {
  const next = qm().querySelectorAll('[data-queue-part="next"] li');
  assert.ok(next.length >= 1, "Next up lists work");
  next.forEach((li, i) => {
    assert.equal(li.getAttribute("data-rank"), String(i + 1), "ranked in order");
    assert.ok(li.querySelectorAll(".chip").length >= 2 && /needs /.test(text(li)) && /unblocks \d/.test(text(li)), "each entry names its act, what it needs and what it unblocks: " + text(li));
    assert.ok(li.querySelectorAll('[data-act="talk"]').length === 1, "each entry has a Talk control");
  });
  assert.ok(q1(qm(), '[data-queue-part="skipped"]').querySelectorAll("li").length >= 1, "Waiting or skipped lists what cannot start");
  }
  if (has(p, "workers.claims")) {
  const cm = () => mark(p, "workers.claims"), rows = () => cm().querySelectorAll("li[data-claim-id]");
  assert.ok(text(cm()).includes("Silent & expired claims"), "the stale claims have their heading");
  for (const r of rows()) {
    const b = q1(r, '[data-act="release"]'), kind = b.getAttribute("data-claim-kind");
    assert.equal(text(b), kind === "active-raft" ? "Stop raft" : "Release claim", r.getAttribute("data-claim-id") + " offers f0566's action for a " + kind + " claim");
  }
  const n = rows().length, f = rows().find(r => q1(r, "[data-act=\"release\"]").getAttribute("data-claim-kind") === "preparing-issue"), fid = f.getAttribute("data-claim-id");
  p.click(q1(f, '[data-act="release"]'));
  assert.ok(rows().length === n - 1 && !rows().some(r => r.getAttribute("data-claim-id") === fid), "a released claim leaves the list");
  assert.ok(toasts(p, "workers.claims").some(t => /POST \/api\/claims\/release/.test(t) && t.includes(fid)), "with a marked toast naming the call");
  const raft = rows().find(r => q1(r, "[data-act=\"release\"]").getAttribute("data-claim-kind") === "active-raft"), rid = raft.getAttribute("data-claim-id");
  p.click(q1(raft, '[data-act="release"]'));
  assert.ok(text(cm()).includes("Stopped " + rid), "Stop raft says it stopped the raft");
  }
  if (has(p, "workers.spawn") && has(p, "workers.queue")) {
  p.click(q1(mark(p, "workers.spawn"), '[data-act="spawn"]'));
  assert.ok(text(mark(p, "workers.spawn")).includes("Launched detached background ./zn work worker."), "Launch says what it started");
  assert.ok(qm().querySelectorAll("[data-launching]").length === 1 && /launching/.test(text(q1(qm(), "[data-launching]"))), "the queue shows the new worker launching");
  }
  assert.deepEqual(p.registry.errors, [], "no error");
});

test("AC8: Stats shows f0446's explorer: measure, divided by, slice, bucket and range with no raft anywhere, a chart, KPIs and a table that follow them, and saved views that save, load and delete", () => {
  const p = file("#/stats");
  if (!has(p, "stats.explorer")) return;
  const x = () => mark(p, "stats.explorer"), sel = id => q1(x(), "#" + id), opts = id => sel(id).querySelectorAll("option").map(o => o.getAttribute("value"));
  for (const [id, count, must, never] of EXPLORER) {
    assert.equal(opts(id).length, count, id + " offers " + count + " choices");
    assert.ok(opts(id).includes(must), id + " offers " + must);
    assert.ok(!opts(id).some(v => v.includes(never)), id + " offers nothing about a " + never);
  }
  assert.deepEqual(opts("st-bucket"), BUCKETS, "the time slice has its buckets");
  assert.deepEqual(q1(x(), "table").querySelectorAll("th").map(h => text(h)), TABLE, "the table's columns are f0446's");
  assert.ok(x().querySelectorAll(".pl-kpis > div").length >= 6, "a strip of KPIs");
  const chart = () => q1(x(), "svg[data-chart]").getAttribute("data-chart");
  for (const [id, v] of [["st-measure", "list_usd"], ["st-divide", "ticket_all"], ["st-range", "7d"], ["st-bucket", "week"], ["st-slice", "model"]]) {
    const before = chart(), table = q1(x(), "table").outerHTML;
    p.choose(sel(id), v);
    assert.ok(chart() !== before && q1(x(), "table").outerHTML !== table, id + " = " + v + " redraws the chart and the table");
    assert.equal(sel(id).querySelectorAll("option").find(o => o.hasAttribute("selected")).getAttribute("value"), v, id + " shows " + v);
  }
  assert.ok(!x().querySelectorAll("#st-bucket").length, "a slice other than time has no bucket");
  assert.equal(x().querySelectorAll("tr[data-slice-row]").length, 3, "one row per model");
  assert.ok(text(x()).includes("(list price)"), "a cost says it is at list price");
  p.click(q1(x(), "#st-view-save"));
  assert.ok(text(x()).includes("Name the view before saving it."), "an unnamed view is refused");
  const name = sel("st-view-name");
  typeInto(p, name, "Mine");
  assert.equal(p.doc.activeElement, name, "typing the name keeps the field focused");
  p.click(q1(x(), "#st-view-save"));
  assert.ok(x().querySelectorAll('[data-st-load="Mine"]').length === 1, "the saved view is a chip");
  assert.ok(toasts(p, "stats.explorer").some(t => /POST \/api\/stats\/views/.test(t)), "with a marked toast naming the call");
  p.click(q1(x(), '[data-st-load="Rework by tributary"]'));
  assert.ok(chart().startsWith("rework_pct|none|tributary|"), "loading a view sets every selector: " + chart());
  p.click(q1(x(), '[data-st-load="Mine"]'));
  assert.equal(chart(), "list_usd|ticket_all|model|week|7d", "loading the saved view gives back what was saved");
  p.click(q1(x(), '[data-st-del="Cost by model"]'));
  assert.ok(!x().querySelectorAll('[data-st-load="Cost by model"]').length, "a deleted view is gone");
  assert.deepEqual(p.registry.errors, [], "no error");
});

test("AC9: the Talk popover opened from a guess card or a Next up entry takes a note for the worker, typed without losing focus, and hands it over with the context", () => {
  for (const [hash, from, ref] of [["#/approvals", "approvals.guesses", "guess:"], ["#/workers", "workers.queue", "queue:"]]) {
    const p = file(hash);
    if (!has(p, "talk") || !has(p, from)) continue;
    const btn = p.all('[data-mock-of="' + from + '"] [data-act="talk"]').find(b => b.getAttribute("data-ref").startsWith(ref));
    assert.ok(btn, from + " has a Talk control on a " + ref.slice(0, -1));
    p.click(btn);
    const pop = mark(p, "talk");
    assert.ok(p.elOf("#pop").contains(pop) && text(pop).includes("Talk it through"), hash + ": the Talk popover opens");
    const note = q1(pop, "textarea[data-talk-note]");
    assert.equal(note.getAttribute("maxlength"), "300", "the note holds at most 300 characters");
    typeInto(p, note, "check the AC2 wording");
    assert.equal(p.doc.activeElement, note, "typing the note keeps the same field focused");
    assert.ok(text(q1(mark(p, "talk"), '[data-region="talk-note"]')).includes("check the AC2 wording"), "the popover shows the note it will hand over");
    p.click(q1(mark(p, "talk"), '[data-act="term-open"]'));
    assert.ok(toasts(p, "talk").some(t => /POST \/api\/talk/.test(t) && t.includes("check the AC2 wording") && t.includes(ref)), "the hand-over names the call, the item and the note: " + toasts(p, "talk"));
    assert.ok(!p.elOf("#term").hidden, "the terminal opens");
    assert.deepEqual(p.registry.errors, [], hash + ": no error");
  }
});

/** A FileReader for the harness: reads a stand-in file's `text`, or gives a data URL for a picture. */
const reader = p => { p.box.FileReader = function () { this.readAsText = f => { this.result = f.text; this.onload(); }; this.readAsDataURL = f => { this.result = "data:" + f.type + ";base64,AAAA"; this.onload(); }; }; };
test("AC10: an idea's attachments take a dropped or pasted picture, Markdown file or HTML mockup and preview it (the mockup in a sandbox with no scripts), and refuse any other file with f0438's message", () => {
  const p = file("#/ideas");
  if (!has(p, "ideas.attach")) return;
  reader(p);
  const at = () => mark(p, "ideas.attach"), drop = () => q1(at(), "[data-files]"), figs = () => at().querySelectorAll("[data-att]");
  const fileOf = (name, type, body) => ({ name, type, size: (body || "x").length, text: body || "" });
  p.fire("drop", drop(), { dataTransfer: { files: [fileOf(ATTACH.refused[0], ATTACH.refused[1])] } });
  assert.ok(text(at()).includes("Not attached: " + ATTACH.refused[0] + ". Attach a PNG, JPEG, GIF or WebP picture, a Markdown file (.md) or an HTML mockup (.html); bring other text documents in with zn import."), "another file is refused with f0438's message");
  p.fire("drop", drop(), { dataTransfer: { files: [fileOf("sketch.png", "image/png", "PNG")] } });
  assert.ok(q1(at(), '[data-att="sketch.png"] img').getAttribute("src").startsWith("data:image/png"), "a dropped picture is previewed");
  p.fire("paste", drop(), { clipboardData: { files: [fileOf("notes.md", "text/markdown", "# Why\n\nThe board should say **who**.\n\n- <b>silent</b> workers")] } });
  const md = q1(at(), '[data-att="notes.md"]');
  assert.ok(md.querySelectorAll("h4").length && md.querySelectorAll("strong").length && md.querySelectorAll("li").length, "a pasted Markdown file is rendered");
  assert.ok(!md.querySelectorAll("b").length && text(md).includes("<b>silent</b>"), "its HTML is shown as text, never run");
  p.fire("drop", drop(), { dataTransfer: { files: [fileOf("mockup.html", "text/html", "<h1>Board</h1><script>alert(1)</script>")] } });
  const fr = q1(at(), '[data-att="mockup.html"] iframe');
  assert.equal(fr.getAttribute("sandbox"), "", "the mockup is in a sandbox that allows nothing");
  assert.ok(fr.getAttribute("srcdoc").includes("<h1>Board</h1>"), "the mockup is shown");
  assert.equal(p.all("#view script").length, 0, "nothing of the file becomes a script of the page");
  p.fire("drop", drop(), { dataTransfer: { files: [{ name: "big.png", type: "image/png", size: 3 * 1024 * 1024 }] } });
  assert.ok(text(at()).includes("Not attached: big.png is larger than 2 MB."), "a file over 2 MB is not read");
  const n = figs().length;
  p.fire("drop", q1(p.elOf("#view"), "h1, h2, h3"), { dataTransfer: { files: [fileOf("other.md", "text/markdown", "x")] } });
  assert.equal(figs().length, n, "a file dropped outside the area is not attached");
  for (const [name, , kind] of ATTACH.ok) {
    const q = file("#/ideas");
    q.click(q1(mark(q, "ideas.attach"), '[data-act="att-sample"][data-v="' + kind + '"]'));
    assert.equal(q1(mark(q, "ideas.attach"), '[data-att="' + name + '"]').getAttribute("data-kind"), kind, "the " + kind + " sample is attached");
  }
  assert.deepEqual(p.registry.errors, [], "no error");
});
