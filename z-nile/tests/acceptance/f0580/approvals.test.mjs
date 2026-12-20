// f0580 AC2 to AC6: what the new parts of Approvals and of a ticket's page show and do: f0482's guess cards, send-back
// drawer, questions, New idea and ruling bar (AC2) and its one-key shortcuts (AC3); f0562's explainer and staged banner
// (AC4); the provisional diff, rulings and passkey (AC5); and the provisional triage of a ticket (AC6). Run:
// ZN_APP_DIR=<z-nile/app> node --test approvals.test.mjs. The page runs in the harness's small DOM; nothing is written.
// A part its owner has turned live (registered in live.js) is skipped: its own ticket's tests hold it then.
import test from "node:test";
import assert from "node:assert/strict";
import { loadPage, parse, textOf } from "./page-harness.mjs";
import { KEYS } from "./facts.mjs";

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
/** Whether every block a case uses is still a mock: a part its owner turned live is held by that owner's own tests. */
const all = (p, ids) => ids.every(id => has(p, id));
const typeInto = (p, el, s) => { el.focus(); p.type(s); };

test("AC2: f0482's guess cards, send-back drawer, questions, New idea and ruling bar act in the mock", async () => {
  const p = file("#/approvals");
  if (!all(p, ["approvals.guesses", "approvals.actions", "approvals.rework", "approvals.questions", "approvals.idea"])) return;
  // guess cards: one per guess of the ticket on show, each with its options and a Talk control
  const n = p.json("(() => { const w = world(); return w.T.d0331.guesses.length; })()");
  const cards = () => mark(p, "approvals.guesses").querySelectorAll("[data-g-id]");
  assert.equal(cards().length, n, "a card for each of d0331's " + n + " guesses");
  for (const c of cards()) {
    assert.ok(c.querySelectorAll(".opt-box").length >= 2, c.getAttribute("data-g-id") + " shows its options");
    assert.ok(c.querySelectorAll('[data-act="talk"]').length === 1, c.getAttribute("data-g-id") + " has a Talk control");
    assert.equal(q1(c, ".pl-state").getAttribute("data-state"), "waiting", "a guess starts waiting");
  }
  // picking card 2 moves the ruling to guess 2 and the ruling bar with it
  p.click(q1(cards()[1], '[data-act="gpick"]'));
  assert.equal(cards()[1].getAttribute("aria-selected"), "true", "card G2 is selected");
  assert.ok(text(mark(p, "approvals.actions")).includes("guess 2"), "the ruling shows guess 2: " + text(mark(p, "approvals.actions")).slice(0, 120));
  const bar = q1(mark(p, "approvals.actions"), "[data-ruling-bar]");
  assert.ok(text(bar).includes("Contract") && text(bar).includes("sha256") && text(bar).includes("approve, send back, answer a question, new idea"), "the ruling bar names the contract and what the keys do: " + text(bar));
  assert.deepEqual(bar.querySelectorAll("kbd").map(k => text(k)), ["a", "r", "q", "i"], "the ruling bar shows the keys");
  assert.ok(q1(bar, "[data-g-state]").getAttribute("data-g-state") === "G2" && text(q1(bar, "[data-g-state]")) === "G2: waiting", "the ruling bar says G2 is waiting");
  // the send-back drawer refuses an empty note, keeps focus while typing, and sends with a marked toast
  p.click(q1(mark(p, "approvals.rework"), '[data-act="rw-open"]'));
  const drawer = () => q1(mark(p, "approvals.rework"), "[data-drawer]");
  assert.equal(drawer().getAttribute("data-drawer"), "open", "Send back opens the drawer");
  p.click(q1(drawer(), '[data-act="rw-send"]'));
  assert.ok(text(drawer()).includes("Write a note for the worker before sending it back."), "an empty note is refused");
  const note = q1(drawer(), 'textarea[name="rw-note"]');
  typeInto(p, note, "Tighten AC2");
  assert.equal(p.doc.activeElement, note, "typing the note keeps the same field focused");
  assert.ok(!text(drawer()).includes("Write a note"), "the refusal clears once there is a note");
  p.click(q1(drawer(), 'input[value="code"]'));
  assert.ok(drawer().getAttribute("data-stage") === "code" && q1(drawer(), 'input[value="code"]').checked, "the stage choice shows");
  p.click(q1(drawer(), '[data-act="rw-send"]'));
  assert.equal(drawer().getAttribute("data-drawer"), "closed", "a send closes the drawer");
  assert.ok(toasts(p, "approvals.rework").some(t => /Mock · f0482/.test(t) && /POST \/api\/rework/.test(t) && /code/.test(t)), "the send says what it would call, marked: " + toasts(p, "approvals.rework"));
  // another option on a card opens the drawer on that guess; its send marks the card and the ruling bar sent back
  const g1 = cards()[0], other = g1.querySelectorAll(".opt-box").find(b => !/Chosen/.test(text(b)));
  p.click(other);
  assert.equal(drawer().getAttribute("data-drawer"), "open", "another option opens the drawer");
  assert.ok(text(drawer()).includes("G1"), "the drawer names G1");
  assert.ok(q1(drawer(), 'textarea[name="rw-note"]').value.startsWith("Switch G1 to: "), "the note starts from the option picked");
  p.click(q1(drawer(), '[data-act="rw-cancel"]'));
  assert.equal(drawer().getAttribute("data-drawer"), "closed", "Cancel closes the drawer");
  p.click(cards()[0].querySelectorAll(".opt-box").find(b => !/Chosen/.test(text(b))));
  p.click(q1(drawer(), '[data-act="rw-send"]'));
  assert.equal(q1(cards()[0], ".pl-state").getAttribute("data-state"), "sent back", "G1's card says sent back");
  assert.equal(text(q1(mark(p, "approvals.actions"), "[data-g-state]")), "G1: sent back", "the ruling bar says G1 is sent back");
  // questions: refused until every question is answered, then answered with a marked toast; a free-text one needs text
  const qs = () => mark(p, "approvals.questions"), doc = id => q1(qs(), '[data-q-doc="' + id + '"]');
  p.click(q1(doc("c0612"), '[data-act="qanswer"]'));
  assert.ok(text(doc("c0612")).includes("Answer all open questions before submitting (Q1, Q2)."), "unanswered questions are named");
  p.click(q1(doc("c0612"), '[data-q-key="Q1"][data-q-choice="a"]'));
  p.click(q1(doc("c0612"), '[data-act="qanswer"]'));
  assert.ok(text(doc("c0612")).includes("(Q2)."), "only Q2 is still open");
  p.click(q1(doc("c0612"), '[data-q-key="Q2"][data-q-choice="b"]'));
  p.click(q1(doc("c0612"), '[data-act="qanswer"]'));
  assert.ok(doc("c0612").querySelectorAll('[data-answered="c0612"]').length && text(doc("c0612")).includes("Q1 a, Q2 b"), "c0612 is answered");
  assert.ok(toasts(p, "approvals.questions").some(t => /POST \/api\/answer/.test(t)), "the answer says what it would call");
  p.click(q1(doc("f0618"), '[data-act="qanswer"]'));
  assert.ok(text(doc("f0618")).includes("Enter an answer before submitting."), "an empty free-text answer is refused");
  const free = q1(doc("f0618"), "textarea");
  typeInto(p, free, "quick to use");
  assert.equal(p.doc.activeElement, free, "typing the answer keeps the field focused");
  p.click(q1(doc("f0618"), '[data-act="qanswer"]'));
  assert.ok(text(doc("f0618")).includes("“quick to use”"), "f0618 is answered in the owner's words");
  // New idea: a dialog marked f0482 that refuses an empty title, cancels, and queues with a marked toast
  p.click(q1(mark(p, "approvals.idea"), '[data-act="idea-open"]'));
  const dlg = () => p.elOf("#modal");
  assert.ok(!dlg().hidden && text(dlg()).includes("Capture a New Idea") && text(dlg()).includes("Mock · f0482"), "New idea opens a dialog marked f0482");
  p.click(q1(dlg(), '[data-act="close"]'));
  assert.ok(dlg().hidden, "Cancel closes it");
  p.click(q1(mark(p, "approvals.idea"), '[data-act="idea-open"]'));
  p.click(q1(dlg(), 'button[type="submit"]'));
  assert.ok(!dlg().hidden && text(dlg()).includes("Give the idea a title before queueing it."), "an empty title is refused");
  p.choose(q1(dlg(), 'select[name="idea-kind"]'), "defect");
  const title = q1(dlg(), 'input[name="idea-title"]');
  typeInto(p, title, "Show cost per raft");
  assert.equal(p.doc.activeElement, title, "typing the title keeps the field focused");
  p.click(q1(dlg(), 'button[type="submit"]'));
  assert.ok(dlg().hidden, "a queued idea closes the dialog");
  assert.ok(toasts(p, "approvals.idea").some(t => /d0601/.test(t) && /Show cost per raft/.test(t) && /POST \/api\/ideas/.test(t)), "the idea is captured with a marked toast: " + toasts(p, "approvals.idea"));
  assert.equal(q1(mark(p, "approvals.idea"), "[data-last-idea]").getAttribute("data-last-idea"), "d0601", "the strip names the captured idea");
  assert.deepEqual(p.registry.errors, [], "no error");
  // the action bar's Approve and Send back move the guess on show to approved or sent back
  for (const [how, want] of [["approve", "approved"], ["sendback", "sent back"]]) {
    const q = file("#/approvals"), act = s => q.click('[data-mock-of="approvals.actions"] ' + s);
    for (let i = 0; i < 3; i++) { act('[data-act="g"][data-i="' + i + '"]'); act('[data-act="fine"]'); q.runTimers(); }
    act('[data-act="g"][data-i="1"]');
    act('[data-act="' + how + '"]');
    const m = q.elOf("#modal");
    assert.ok(!m.hidden, how + " opens its dialog");
    if (how === "approve") q.click(q1(m, '[data-act="yes-approve"]'));
    else { typeInto(q, q1(m, "textarea"), "AC2 is too loose"); q.click(q1(m, 'button[type="submit"]')); }
    assert.equal(q1(mark(q, "approvals.guesses"), "[data-last-ruling]").getAttribute("data-last-ruling"), "d0331:G2:" + want, how + " moves the guess on show, d0331's G2, to " + want);
  }
});

const snap = p => ["#view", "#top", "#modal", "#pop", "#toasts"].map(x => p.elOf(x).innerHTML).join("\u0000");
const key = (p, k, extra) => p.fire("keydown", p.doc.activeElement, Object.assign({ key: k }, extra || {}));
test("AC3: the keys a, r, q and i do what their controls do on Approvals, and nothing while a field has focus, a dialog or popover is open or a modifier is held", async () => {
  if (!all(file("#/approvals"), ["approvals.guesses", "approvals.actions", "approvals.rework", "approvals.questions", "approvals.idea", "talk"])) return;
  for (const [k, id, act] of KEYS) {
    const a = file("#/approvals"), b = file("#/approvals");
    // Approve is enabled once every guess is ruled (f0578's approvals.actions): rule them on both pages first
    if (k === "a") for (const x of [a, b]) for (let i = 0; i < 3; i++) { x.click('[data-mock-of="approvals.actions"] [data-act="g"][data-i="' + i + '"]'); x.click('[data-mock-of="approvals.actions"] [data-act="fine"]'); x.runTimers(); }
    const ctl = b.all('[data-mock-of="' + id + '"] [data-key="' + k + '"]');
    assert.ok(ctl.length >= 1 && ctl[0].getAttribute("data-act") === act, id + "'s " + act + " control carries the key " + k);
    const bar = b.all("[data-ruling-bar] kbd").map(x => text(x));
    assert.ok(ctl[0].querySelectorAll("kbd").map(x => text(x)).includes(k) || bar.includes(k), id + "'s key " + k + " is shown on its control or in the ruling bar");
    const pre = snap(a);
    key(a, k);
    b.click(ctl[0]);
    assert.ok(snap(a) !== pre, k + " does something");
    assert.ok(snap(a) === snap(b), k + " does what clicking " + id + "'s " + act + " control does");
    assert.deepEqual(a.registry.errors, [], k + ": no error");
  }
  const p = file("#/approvals"), dlg = () => p.elOf("#modal"), drawer = () => q1(mark(p, "approvals.rework"), "[data-drawer]");
  key(p, "i");
  assert.ok(!dlg().hidden && text(dlg()).includes("Capture a New Idea"), "i opens New idea");
  key(p, "r");
  assert.equal(drawer().getAttribute("data-drawer"), "closed", "a key does nothing while a dialog is open");
  p.press("Escape");
  assert.ok(dlg().hidden, "Escape closes the dialog");
  for (const mod of ["ctrlKey", "metaKey", "altKey"]) { key(p, "r", { [mod]: true }); assert.equal(drawer().getAttribute("data-drawer"), "closed", "r with " + mod + " does nothing"); }
  key(p, "R");
  assert.equal(drawer().getAttribute("data-drawer"), "closed", "a capital letter does nothing");
  const field = q1(mark(p, "approvals.questions"), "textarea");
  field.focus();
  key(p, "r");
  assert.equal(drawer().getAttribute("data-drawer"), "closed", "r typed in a field does nothing");
  p.doc.body.focus();
  p.click(q1(mark(p, "approvals.guesses"), '[data-act="talk"]'));
  assert.ok(!p.elOf("#pop").hidden, "the Talk popover is open");
  key(p, "r");
  assert.equal(drawer().getAttribute("data-drawer"), "closed", "a key does nothing while the Talk popover is open");
  p.press("Escape");
  key(p, "r");
  assert.equal(drawer().getAttribute("data-drawer"), "open", "with nothing open, r opens the drawer");
  const w = file("#/workers"), before = snap(w);
  for (const [k] of KEYS) key(w, k);
  assert.ok(snap(w) === before, "on Workers the Approvals keys do nothing");
});

test("AC4: f0562's explainer shows its idea, before, changes, after and choices, and its staged banner approves and lands", () => {
  const p = file("#/approvals");
  if (!all(p, ["approvals.explainer", "approvals.staged"])) return;
  const ex = () => q1(mark(p, "approvals.explainer"), ".ap-explainer");
  assert.equal(ex().getAttribute("data-explainer-state"), "valid", "the explainer is valid");
  assert.deepEqual(ex().querySelectorAll("[data-explainer-part]").map(e => e.getAttribute("data-explainer-part")), ["idea", "before", "changes", "after", "choices"], "its parts in f0562's order");
  for (const part of ["before", "after"]) assert.ok(q1(ex(), '[data-explainer-part="' + part + '"] svg[role="img"]').getAttribute("aria-label"), part + " is a labelled diagram");
  assert.ok(ex().querySelectorAll(".exp-changes li").length >= 1, "it lists the changes");
  const choices = ex().querySelectorAll(".exp-choice");
  assert.ok(choices.length >= 2, "it shows the choices");
  for (const c of choices) assert.ok(c.querySelectorAll(".exp-pros li").length && c.querySelectorAll(".exp-cons li").length, "each choice has pros and cons");
  p.click(q1(mark(p, "approvals.explainer"), '[data-act="ex-state"]'));
  assert.equal(ex().getAttribute("data-explainer-state"), "invalid", "the mockup control shows the invalid state");
  assert.ok(text(ex()).includes("./zn explain"), "an invalid explainer says how to fix it");
  const st = () => q1(mark(p, "approvals.staged"), ".staged-banner");
  assert.equal(st().getAttribute("data-staged-state"), "staged");
  assert.ok(text(st()).includes("Staged · auto-lands on final approval"), "the banner's chip is f0562's");
  p.click(q1(st(), '[data-act="land"]'));
  assert.equal(st().getAttribute("data-staged-state"), "landed", "Approve & land lands the raft");
  assert.ok(text(st()).includes("Approved d0331 and landed R0093 onto origin/main."), "in f0562's words");
  assert.ok(toasts(p, "approvals.staged").some(t => /Mock · f0562/.test(t)), "with a marked toast");
});

test("AC5: the provisional diff, rulings and passkey act in the mock: changes or the whole contract, a recorded ruling, and a passkey prompt that signs or cancels", () => {
  const p = file("#/approvals");
  if (has(p, "approvals.diff")) {
  const d = () => q1(mark(p, "approvals.diff"), "[data-diff-of]");
  assert.equal(d().getAttribute("data-diff-mode"), "changes");
  assert.ok(d().querySelectorAll("ins").length && d().querySelectorAll("del").length && !d().querySelectorAll(".same").length, "only what changed, added and removed");
  p.click(q1(d(), '[data-v="whole"]'));
  assert.equal(d().getAttribute("data-diff-mode"), "whole");
  assert.ok(d().querySelectorAll(".same").length && d().querySelectorAll("ins").length, "the whole contract with the changes marked");
  if (REG_IDS.has("reader")) {
    const r = file("#/designs/c0553");
    assert.equal(q1(mark(r, "approvals.diff"), "[data-diff-of]").getAttribute("data-diff-of"), "c0553", "the item reader shows what changed in its ticket");
    assert.ok(text(mark(file("#/designs/zz9999"), "approvals.diff")).includes("There is no ticket or raft zz9999 in this mockup."), "an unknown id says so");
  }
  }
  if (has(p, "approvals.rulings")) {
  // rulings
  const ru = () => mark(p, "approvals.rulings"), li = k => q1(ru(), '[data-open-bullet="' + k + '"]');
  p.click(q1(li("F2"), '[data-act="rule-record"]'));
  assert.ok(text(li("F2")).includes("Choose a ruling first."), "no ruling chosen is refused");
  p.choose(q1(li("F2"), 'select[data-rule="F2"]'), "(b) 15 minutes");
  assert.ok(text(li("F2")).includes("Ruling to record: (b) 15 minutes"), "the choice shows");
  p.click(q1(li("F2"), '[data-act="rule-record"]'));
  assert.ok(text(q1(li("F2"), '[data-ruled="F2"]')).startsWith("Ruled (user, ") && text(li("F2")).includes("(b) 15 minutes"), "the Ruled line is written");
  assert.ok(toasts(p, "approvals.rulings").some(t => /POST \/api\/rule/.test(t)), "with a marked toast");
  p.choose(q1(li("F1"), 'select[data-rule="F1"]'), "other");
  p.click(q1(li("F1"), '[data-act="rule-record"]'));
  assert.ok(text(li("F1")).includes("Write your ruling first."), "an empty own ruling is refused");
  const own = q1(li("F1"), "input[data-rule-text]");
  typeInto(p, own, "keep 90 days");
  assert.equal(p.doc.activeElement, own, "typing keeps the field focused");
  p.click(q1(li("F1"), '[data-act="rule-record"]'));
  assert.ok(text(li("F1")).includes("keep 90 days") && li("F1").querySelectorAll('[data-ruled="F1"]').length, "the owner's words are the ruling");
  }
  if (has(p, "approvals.passkey")) {
  // passkey
  const pk = () => q1(mark(p, "approvals.passkey"), "[data-pk]");
  p.click(q1(pk(), '[data-act="pk-start"]'));
  assert.equal(pk().getAttribute("data-pk"), "prompt");
  p.click(q1(pk(), '[data-act="pk-cancel"]'));
  assert.ok(pk().getAttribute("data-pk") === "cancelled" && text(pk()).includes("nothing was signed"), "Cancel says nothing was signed");
  p.click(q1(pk(), '[data-act="pk-start"]'));
  p.click(q1(pk(), '[data-act="pk-touch"]'));
  assert.ok(pk().getAttribute("data-pk") === "signed" && text(pk()).startsWith("Signed"), "touching the key signs");
  }
  assert.deepEqual(p.registry.errors, [], "no error");
});

test("AC6: the provisional triage on a ticket's page sets risk, tributary, depends_on and fixes, refuses what is not an id, closes only with a reason, never ticks, and says so for an unknown id", () => {
  const p = file("#/ticket/f0578");
  if (!has(p, "ticket.triage")) return;
  const t = () => q1(mark(p, "ticket.triage"), "[data-triage]");
  assert.equal(t().getAttribute("data-triage"), "f0578");
  p.choose(q1(t(), 'select[name="tr-risk"]'), "risky");
  p.choose(q1(t(), 'select[name="tr-trib"]'), "worker");
  const deps = q1(t(), 'input[name="tr-deps"]');
  typeInto(p, deps, "f0578, x12");
  assert.equal(p.doc.activeElement, deps, "typing keeps the field focused");
  assert.ok(text(t()).includes("Not an id: x12"), "a word that is not an id is named as typed");
  p.click(q1(t(), '[data-act="tr-save"]'));
  assert.ok(text(t()).includes("Fix the ids first: x12"), "Save refuses it");
  const deps2 = q1(t(), 'input[name="tr-deps"]');
  deps2.focus(); deps2.value = ""; p.fire("input", deps2);
  typeInto(p, deps2, "f0578");
  p.click(q1(t(), '[data-act="tr-save"]'));
  assert.ok(text(t()).includes("Saved: risk risky, tributary worker"), "Save saves: " + text(t()).slice(0, 200));
  p.click(q1(t(), '[data-act="tr-close"]'));
  assert.ok(text(t()).includes("Give a one-line reason to close it."), "closing needs a reason");
  typeInto(p, q1(t(), 'input[name="tr-reason"]'), "folded into f0566");
  p.click(q1(t(), '[data-act="tr-close"]'));
  assert.equal(t().getAttribute("data-closed"), "1", "it closes");
  assert.ok(toasts(p, "ticket.triage").some(t2 => /folded into f0566/.test(t2)), "with a marked toast naming the reason");
  assert.ok(!p.json("MOCK.ticking()").includes("ticket.triage"), "the triage block does not tick");
  const before = mark(p, "ticket.triage").outerHTML;
  p.tick(40);
  assert.equal(mark(p, "ticket.triage").outerHTML, before, "40 ticks change nothing");
  assert.ok(text(mark(file("#/ticket/zz9"), "ticket.triage")).includes("There is no ticket zz9 to triage"), "an unknown id says so");
});
