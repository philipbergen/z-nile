// f0580 AC1, AC11, AC12 and AC16: the fourteen new parts in the registry and on screen, each marked with its owner (and a
// provisional one saying so); every control of every new part doing something; Coverage's list of surfaces with no ticket;
// and nothing f0578 or f0579 registered changed. Run: ZN_APP_DIR=<z-nile/app> node --test surfaces.test.mjs. The page runs
// in the harness's small DOM; the repository is only read. Every check is by membership: a surface added later, or one
// turned live by its owner (registered in live.js, its block deleted), does not turn a case red.
import test from "node:test";
import assert from "node:assert/strict";
import { loadPage, readApp, inlineScripts, parse, textOf } from "./page-harness.mjs";
import { NEW, ALSO, ENRICHED, KEPT, NAV_IDS } from "./facts.mjs";

const file = hash => loadPage({ protocol: "file:", hash });
const stub = () => ({
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
});
const http = async hash => { const p = loadPage({ protocol: "http:", hash, live: true, facts: stub() }); await p.flush(); return p; };
/** The marks of a surface on screen (not in the dialog, not a toast). */
const marks = (p, id) => p.all('[data-mock-of="' + id + '"]').filter(e => !e.closest("#modal") && !e.classList.contains("toast"));
const mark = (p, id) => { const m = marks(p, id); assert.equal(m.length, 1, id + " shows one mark on screen"); return m[0]; };
const text = el => textOf(parse(el.innerHTML.replace(/<style[\s\S]*?<\/style>/g, "")));
/** The surfaces live.js registers (an owner that turned its surface live); their parts have no mark and no block. */
const liveIds = async () => (await http("")).json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || [];

test("AC1: registered parts keep unique ids, mock-block parity, and (while present) owner and provisional marks", async () => {
  const { page } = readApp();
  const p = file(""), reg = p.json("SURFACES"), live = await liveIds();
  const ids = reg.map(s => s.id);
  assert.ok(ids.length > 0, "registry is non-empty");
  assert.equal(new Set(ids).size, ids.length, "registry ids stay unique");
  const blocks = inlineScripts(page).filter(s => "data-mock" in s.attrs).map(s => s.attrs["data-mock"]);
  assert.deepEqual(blocks.slice().sort(), ids.filter(id => !live.includes(id)).sort(), "one <script data-mock> block per non-live surface");
  for (const [id, owner, route, prov] of NEW) {
    if (!ids.includes(id)) continue;
    const row = reg.find(s => s.id === id);
    assert.equal(row.owner, owner, id + " is owned by " + owner);
    assert.equal(row.route, route, id + " is shown at " + route);
    assert.ok(typeof row.title === "string" && row.title.trim() && typeof row.where === "string" && row.where.trim(), id + " has a title and says where it shows");
    assert.equal(row.layout === "provisional", prov, id + (prov ? " is" : " is not") + " a provisional layout");
    assert.equal(blocks.filter(b => b === id).length, live.includes(id) ? 0 : 1, id + (live.includes(id) ? " is live: no block" : ": one <script data-mock> block"));
  }
  const shows = NEW.map(([id, , route]) => [id, route]).concat(ALSO);
  for (const [id, hash] of shows) {
    if (!ids.includes(id) || live.includes(id)) continue;
    if (hash.startsWith("#/designs/") && !ids.includes("reader")) continue;
    if (hash.startsWith("#/raftlist/") && !ids.includes("reader")) continue;
    const [owner, , prov] = NEW.find(r => r[0] === id).slice(1);
    for (const q of [file(hash), await http(hash)]) {
      const where = q.box.location.protocol + " " + hash + ": ";
      const m = mark(q, id);
      assert.equal(m.getAttribute("data-owner"), owner, where + id + "'s mark names " + owner);
      const label = m.querySelectorAll(".mock-label")[0];
      assert.ok(label && textOf(parse(label.innerHTML)) === "Mock · " + owner, where + id + "'s label reads Mock · " + owner);
      assert.ok(q.elOf("#view").contains(m), where + id + " is in the view");
      if (prov) {
        assert.equal(m.getAttribute("data-layout"), "provisional", where + id + "'s mark says its layout is provisional");
        const chip = m.querySelectorAll(".mock-prov")[0];
        assert.ok(chip && /Provisional layout/.test(textOf(parse(chip.innerHTML))) && textOf(parse(chip.innerHTML)).includes(owner), where + id + " says its layout is provisional until " + owner + " designs it");
      } else assert.ok(!m.hasAttribute("data-layout") && !m.querySelectorAll(".mock-prov").length, where + id + " is not marked provisional");
      assert.ok(text(m).replace("Mock · " + owner, "").trim().length >= 20, where + id + " draws its content, not an empty mark");
    }
  }
});

/** What can change when a control acts: the view, the top bar, the dialog, the popover, the terminal, a toast, the route. */
const snap = p => ["#view", "#top", "#modal", "#pop", "#term", "#toasts"].map(s => p.elOf(s).innerHTML).concat([p.box.location.hash]).join("\u0000");
test("AC11: every control of every surviving new part does something: each button changes the screen, opens a dialog, popover or terminal, shows a toast or routes", async () => {
  const regIds = new Set(file("").json("SURFACES").map(s => s.id));
  const live = await liveIds();
  let n = 0;
  for (const [id, , route] of NEW) {
    if (!regIds.has(id) || live.includes(id)) continue;
    const count = file(route).all('[data-mock-of="' + id + '"] [data-act]').length;
    assert.ok(count > 0, id + " has controls");
    for (let k = 0; k < count; k++) {
      const p = file(route), el = p.all('[data-mock-of="' + id + '"] [data-act]')[k];
      if (el.getAttribute("aria-pressed") === "true" || /^(input|select|textarea)$/.test(el.localName)) continue; // a choice already made; a field types
      const before = snap(p);
      p.click(el);
      await p.flush();
      assert.notEqual(snap(p), before, id + ": the control " + el.getAttribute("data-act") + " (" + textOf(parse(el.outerHTML)).trim().slice(0, 40) + ") does something");
      assert.deepEqual(p.registry.errors, [], id + ": " + el.getAttribute("data-act") + " raises no error");
      n++;
    }
  }
  assert.ok(n >= NEW.filter(([id]) => regIds.has(id) && !live.includes(id)).length, "every surviving new part still a mock had its controls tried (" + n + ")");
});

test("AC12: Coverage lists under 'No ticket yet' exactly the surfaces no ticket owns (when any exist), and still one row per surface", async () => {
  const f0 = file(""), covRow = f0.json("SURFACES").find(s => s.id === "coverage");
  if (!covRow || !covRow.route) { assert.ok(f0.json("SURFACES").length > 0, "SURFACES is non-empty"); return; }
  const p = await http(covRow.route);
  const reg = p.json("SURFACES"), body = p.elOf("#pg-body");
  const unowned = reg.filter(r => !r.owner);
  if (unowned.length) {
    const head = body.querySelectorAll("h2").find(h => textOf(parse(h.innerHTML)).trim() === "No ticket yet");
    assert.ok(head, "Coverage has a 'No ticket yet' heading");
    const listed = body.querySelectorAll("[data-no-ticket]").map(e => e.getAttribute("data-no-ticket")).sort();
    assert.deepEqual(listed, unowned.map(r => r.id).sort(), "it lists every surface with no owner, and only those");
    for (const li of body.querySelectorAll("[data-no-ticket]")) { const r = reg.find(x => x.id === li.getAttribute("data-no-ticket")); assert.ok(textOf(parse(li.innerHTML)).includes(r.title), r.id + " is listed by its title"); }
  }
  const rows = body.querySelectorAll("tr[data-surface]").map(e => e.getAttribute("data-surface"));
  assert.deepEqual(rows.slice().sort(), reg.map(r => r.id).sort(), "the table still has one row per surface");
});

test("AC16: surviving legacy rows keep their shape, no part sits in NAV, and surviving enriched blocks keep their headings, buttons and acts", async () => {
  const p = file(""), reg = p.json("SURFACES"), live = await liveIds();
  assert.ok(reg.length > 0, "SURFACES is non-empty");
  for (const [id, owner, route] of KEPT) {
    const row = reg.find(s => s.id === id);
    if (!row) continue;
    assert.equal(row.owner, owner, id + " keeps its owner " + owner);
    assert.equal(row.route, route, id + " keeps its route");
  }
  const nav = p.json("typeof NAV !== 'undefined' && Array.isArray(NAV) ? NAV.map(x => x[0]) : []");
  for (const [id] of NEW) assert.ok(!nav.includes(id), id + " is a part inside a view, not a rail entry");
  const words = (el, sel) => el.querySelectorAll(sel).map(e => textOf(parse(e.innerHTML)).replace(/\s+/g, " ").trim());
  for (const [id, keep] of Object.entries(ENRICHED)) {
    if (!reg.some(s => s.id === id) || live.includes(id)) continue;
    // the Talk popover opens from the Talk control of a mock page: with that page live there is none to click
    if (id === "talk" && live.includes((reg.find(s => s.route === keep.route && !s.id.includes(".")) || {}).id)) continue;
    const q = file(keep.route);
    if (id === "talk") q.click(q.all('[data-act="talk"]')[0]);
    const m = mark(q, id), buttons = words(m, "button"), acts = m.querySelectorAll("[data-act]").map(e => e.getAttribute("data-act"));
    for (const b of keep.buttons) assert.ok(buttons.some(x => x === b || x.startsWith(b + " ")), id + " keeps the button " + b + ": " + buttons.join(" | "));
    for (const a of keep.acts) assert.ok(acts.includes(a), id + " keeps the act " + a);
    for (const h of keep.headings || []) assert.ok(words(m, "h1, h2, h3, h4").some(x => x.startsWith(h)), id + " keeps the heading " + h);
    assert.equal(m.getAttribute("data-owner"), keep.owner, id + " keeps its owner");
  }
});
