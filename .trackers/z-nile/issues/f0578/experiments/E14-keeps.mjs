// E14: what each mock block must keep, read off today's page (z-nile/app/index.html before f0578) through the acceptance
// harness: from file://, at a fixed 40 ticks of the page's own interval, the region of today's page each block takes over.
// Round 3: approvals.actions is only the ruling (the guess's count and dots, the ruling controls with their summary, the
// change form, the ruling bar) and its dialogs, never the walkthrough around them; and each region records what each of its
// controls does (`effects`: one click from that state, its kinds of change, by the harness's effectOf) and where its links
// lead (`links`: the route kinds of its `#/` links), each click from that state on a fresh page `effectTicks` ticks after
// load. A key with `steps` is reached by clicking those controls of the region ("type <selector> <text>" types it there).
// Prints the KEEPS table that acceptance/facts.mjs holds (`--js`), or a summary. Usage:
//   ZN_APP_DIR=<today's z-nile/app> ./zn run --time 300 -- node experiments/E14-keeps.mjs [--js]
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
const here = path.dirname(fileURLToPath(import.meta.url));
const H = await import(pathToFileURL(path.join(here, "..", "acceptance", "page-harness.mjs")).href);

let TICKS = 40;
const W = "claude-66554@M5-Max";
const ACT = ['#main .gprog', '#main .rsum', '#main .gacts', '#main form.cform', '#main .rbar'];
const FINE = [0, 1, 2].flatMap(i => ['[data-act="g"][data-i="' + i + '"]', '[data-act="fine"]']);
/* key: [route, today's region selectors, steps (clicks inside the region, in order), the region after the steps] */
const PLAN = {
  "approvals.actions": ["#/approvals", ACT],
  "approvals.actions@change": ["#/approvals", ACT, ['[data-act="change"]']],
  "approvals.actions@fine": ["#/approvals", ACT, ['[data-act="fine"]']],
  "approvals.actions@approve": ["#/approvals", ACT, FINE.concat(['[data-act="approve"]']), ["#modal"]],
  "approvals.actions@sendback": ["#/approvals", ACT, ['[data-act="sendback"]'], ["#modal"]],
  "approvals.chat": ["#/approvals", ["#chat"]],
  "approvals.filter": ["#/approvals", ["#top .tribs"]],
  "workers.queue": ["#/workers", ["#pg-body .qpanel"]],
  worker: ["#/worker/" + W, ["#wdetail"]],
  queue: [null, ["#pg-h", "#pg-body"]],
  stats: ["#/stats", ["#pg-h", "#pg-body"]],
  stat: ["#/stat/throughput", ["#pg-h", "#pg-body"]],
  event: ["#/event/1", ["#pg-h", "#pg-body"]],
  tickets: ["#/tickets", ["#pg-h", "#pg-body"]],
  "tickets@rafts": ["#/rafts", ["#pg-h", "#pg-body"]],
  "tickets@search": ["#/tickets", ["#pg-h", "#pg-body"], ['type [data-tkf="q"] c02']],
  guess: ["#/guess/f0421/1", ["#pg-h", "#pg-body"]],
  talk: ["#/tickets", ["#pop"], ["talk"]],
  terminal: ["#/tickets", ["#term"], ["talk", '[data-act="term-open"]']],
};
{ const p = H.loadPage({ protocol: "file:", hash: "#/workers" }); p.tick(40); const a = p.all('#pg-body .qpanel a[href^="#/queue/"]')[0]; PLAN.queue[0] = "#/queue/" + encodeURIComponent(decodeURIComponent(a.getAttribute("href").slice(8))); }

const htmlOf = (p, sels) => sels.map(s => p.all(s).map(e => e.outerHTML).join("")).join("");
/* a page at a key's state: its route after the ticks, then its steps (Talk is the first Talk control of the Tickets list) */
function at(key) {
  const [route, sels, steps] = PLAN[key], p = H.loadPage({ protocol: "file:", hash: route });
  p.tick(TICKS); p.runTimers(0);
  for (const s of steps || []) {
    if (s === "talk") p.click(p.all('#pg-body [data-act="talk"]')[0]);
    else if (s.startsWith("type ")) { const [, sel, text] = /^type (.+) (\S+)$/.exec(s); p.click(sels.map(x => p.all(x)).flat().map(r => r.querySelector(sel)).find(Boolean)); p.type(text); }
    else { const el = sels.map(x => p.all(x)).flat().map(r => (r.matches(s) ? r : r.querySelector(s))).find(Boolean) || p.elOf(s); p.click(el); }
    p.runTimers(0);
  }
  return p;
}
const regionOf = key => PLAN[key][3] || PLAN[key][1];
const read = () => {
  const R = {};
  for (const key of Object.keys(PLAN)) R[key] = [PLAN[key][0], htmlOf(at(key), regionOf(key))];
  { const p = H.loadPage({ protocol: "file:", hash: "#/approvals" }); R.board = ["#/board", String(p.run('placeholder("board")'))]; }
  return R;
};
const R = read();
TICKS = 0;
const R0 = read();
/* what each control of a region does, one click from the key's state on a fresh page at load (no ticks: so a click is not
   credited with redrawing what the ticks moved), except an event's page, whose event exists only after the ticks */
const EFFECT_TICKS = key => (key === "event" ? 40 : 0);
const controlsOf = (p, sels) => {
  const seen = new Set(), out = [];
  for (const el of sels.map(s => p.all(s)).flat().map(r => [r].concat(r.querySelectorAll("[data-act]"))).flat()) {
    if (!el.dataset || !el.dataset.act || /^(input|select|textarea)$/.test(el.localName)) continue;
    const v = el.dataset.v || el.dataset.i || "", k = el.dataset.act + "|" + v;
    if (!seen.has(k)) { seen.add(k); out.push([el.dataset.act, v]); }
  }
  return out;
};
const pick = (p, sels, [act, v]) => sels.map(s => p.all(s)).flat().map(r => [r].concat(r.querySelectorAll('[data-act="' + act + '"]'))).flat().find(e => e.dataset && e.dataset.act === act && (e.dataset.v || e.dataset.i || "") === v);
const out = {};
for (const [key, [route, html]] of Object.entries(R)) {
  const o = Object.assign({ route }, H.measure(html), { moves: html !== R0[key][1] });
  if (PLAN[key] && PLAN[key][2]) o.steps = PLAN[key][2];
  if (PLAN[key] && PLAN[key][3]) o.region = "dialog";
  if (PLAN[key]) {
    TICKS = EFFECT_TICKS(key);
    const sels = regionOf(key), p0 = at(key);
    o.links = H.linksOf(html);
    o.effectTicks = TICKS;
    o.effects = [];
    for (const c of controlsOf(p0, sels)) { const p = at(key), el = pick(p, sels, c); o.effects.push(c.concat([el ? await H.effectOf(p, () => htmlOf(p, sels), el) : "missing"])); }
    TICKS = 40;
  }
  out[key] = o;
}
if (process.argv.includes("--js")) {
  console.log("export const KEEPS = " + JSON.stringify(out, null, 1).replace(/\n\s*/g, " ") + ";");
} else {
  for (const [id, m] of Object.entries(out)) {
    console.log(id.padEnd(26), m.route.slice(0, 30).padEnd(31), "headings", String(m.headings.length).padStart(2), "columns", String(m.columns.length).padStart(2), "buttons", String(m.buttons.length).padStart(3), "acts", String(m.acts.length).padStart(2), "rows", String(m.rows).padStart(3), "text", m.text, m.moves ? "moves" : "still");
    if (m.links) console.log("   links", m.links.join(" ") || "-");
    if (m.effects) console.log("   effects", m.effects.map(e => e[0] + (e[1] ? "=" + e[1] : "") + ":" + e[2]).join("  ") || "-");
  }
}
