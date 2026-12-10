//// *
/* -- f0578 adapter: today's functions above run against string holders; nothing here touches the page, the clock or a random source -- */
const EPOCH = 1796407200000;
let NOW = 0, FX = null, KEEP = [];
const SINKS = {};
const sink = sel => SINKS[sel] || (SINKS[sel] = { innerHTML: "", textContent: "", value: "", hidden: true, scrollTop: 0, scrollHeight: 0, clientWidth: 640, style: {}, dataset: {}, classList: { toggle() {}, add() {}, remove() {}, contains: () => false }, focus() {}, setAttribute() {}, removeAttribute() {}, scrollIntoView() {}, setSelectionRange() {} });
const $ = sel => (KEEP.includes(sel) ? sink(sel) : null), $$ = () => [];
const withFocus = f => f(), ms = n => n, focusHeading = () => {}, placePop = () => {}, loadCli = () => "claude", saveCli = () => {}, setTheme = () => {}, renderRail = () => {}, renderTop = () => {}, renderScrim = () => {}, renderSim = () => {}, updateLive = () => {};
const TIMERS = [];
const later = (fn, t) => { TIMERS.push({ at: NOW + (t || 0), fn }); return TIMERS.length; };
const nowHM = () => ptTime(EPOCH + NOW).slice(0, 5);
const fx = () => FX || (FX = {});
const toast = text => { fx().toast = (FX.toast ? FX.toast + " " : "") + text; };
const modal = (html, wide) => { fx().modal = '<div class="modal' + (wide ? " wide" : "") + '" role="dialog" aria-modal="true" aria-labelledby="mt">' + html + "</div>"; delete FX.close; };
const tell = (name, data) => { (fx().tell = FX.tell || []).push({ name, data }); };
const done = () => { const e = FX; FX = null; return e; };
/* a dialog is the shell's: closing it is an effect, so a block that hears a tell (a takeover closes today's dialog) touches no page */
const closeModal = () => { fx().close = true; delete FX.modal; if (st) st.sb = null; };
const runTimers = () => { let moved = false; for (const t of TIMERS) if (!t.done && t.at <= NOW) { t.done = true; t.fn(); moved = true; } return moved; };
const routeOf = r => ({ view: r.view, kind: r.kind, id: r.id, x: r.x, tab: r.tab });
/* the shell's clock: every block's simulation pauses and runs at the one speed the shell holds (ctx.paused, ctx.speed) */
const simSync = ctx => { if (sim) { sim.paused = ctx.paused; sim.speed = ctx.speed; } };
const simStep = (n, ctx) => { NOW += n; simSync(ctx); simTick(); runTimers(); return true; };
/* what changes a simulation is told to every block that runs one, so their feeds, workers and queues stay the same; the block
   that did it has it in its ledger already and does not do it twice */
const TOLD = new Set();
const told = (name, d) => { const k = name + "|" + JSON.stringify(d); if (TOLD.has(k)) return true; TOLD.add(k); return false; };
const tellAll = (name, d) => { told(name, d); tell(name, d); };
const sentBack = () => { if (st.sb && st.sb.done) tellAll("sentback", { tid: st.sb.tid, stage: st.sb.stage, msg: st.sb.msg.trim(), lesson: String(!!st.sb.lesson) }); };
const simHear = (name, d) => {
  if (name === "approved") simApprove(d.tid);
  else if (name === "takeover") takeOver(d.w);
  else if (name === "sentback") { if (told(name, d)) return false; applySendBack(d.tid, d.stage, d.msg, d.lesson === "true"); }
  else return false;
  done(); return true;
};
/* a chart or a graph is drawn at the width the shell measures for its element (today: the element's clientWidth) */
const fills = h => h.replace(/<div class="chart" data-chart="(\w+)"/g, '<div class="chart" data-chart="$1" data-fill="chart:$1"').replace(/<div class="graph" data-g="([^"]+)"/g, '<div class="graph" data-g="$1" data-fill="graph:$1"');
const fillOf = (key, width, stat) => { const i = key.indexOf(":"), k = key.slice(0, i), v = key.slice(i + 1); if (k === "chart" && CHARTS[v]) return CHARTS[v](Math.max(200, Math.floor(width || 300)), rangeOf(stat || CHART_STAT[v])); if (k === "graph" && GRAPHS[v]) return graphSvg(GRAPHS[v], Math.max(260, Math.floor(width || 700))); return ""; };
//// approvals.actions
KEEP = ["#main"];
const renderQueue = () => {}, render = () => {}, renderChat = () => { if (st.sel) tell("guess", { tid: st.sel, gi: String(st.gi[st.sel] || 0) }); };
const simApprove = tid => tell("approved", { tid });
let st = fresh(); st.route = { view: "approvals", kind: null, id: null }; initSim();
/* only the ruling of today's walkthrough: which guess is ruled (its count and dots), the ruling controls with their summary and
   the change form, and the ruling bar; the walkthrough around them (the ticket, its story, the guess's text) is f0437's, live */
function view(ctx) {
  NOW = ctx.now;
  if (ctx.route.view === "approvals" && ctx.route.id && T[ctx.route.id] && st.sel !== ctx.route.id && st.status[ctx.route.id] !== "landed") { st.sel = ctx.route.id; st.form = null; }
  const tid = st.sel;
  if (!tid || !T[tid] || st.status[tid] === "landed") return '<p class="pick">Pick a ticket from the queue. Start at the bottom of a stack: it unblocks the most.</p>';
  const h = guessHtml(tid), gi = st.gi[tid], at = h.indexOf('<p class="costline">'), from = h.indexOf("</p>", at) + 4;
  st.settle = false;
  return '<div class="content"><p class="ruling-of muted">Made-up ticket <span class="mono">' + tid + "</span>, guess " + (gi + 1) + ": " + esc(G(tid)[gi].t) + "</p>" +
    h.slice(h.indexOf('<div class="gprog">'), h.indexOf('<article class="gcard')) + h.slice(from, h.lastIndexOf("</article>")) + "</div>" + barHtml(tid);
}
function act(name, d, ctx) {
  NOW = ctx.now; const tid = st.sel;
  switch (name) {
    case "g": goGuess(+d.i); break;
    case "prev": goGuess(st.gi[tid] - 1); break;
    case "next": goGuess(st.gi[tid] + 1); break;
    case "fine": { const gi = st.gi[tid]; st.rulings[tid][gi] = { s: "fine" }; st.form = null; const rs = st.rulings[tid], nx = rs.findIndex((r, i) => i > gi && r.s === "none"), any = nx >= 0 ? nx : rs.findIndex(r => r.s === "none"); if (any >= 0) later(() => { if (st.sel === tid && st.gi[tid] === gi) goGuess(any); }, 420); break; }
    case "change": { const g = G(tid)[st.gi[tid]], r = st.rulings[tid][st.gi[tid]]; st.form = r.s === "change" ? { opt: r.opt, text: r.text || "", stage: r.stage, note: r.note || "" } : { opt: "0", text: "", stage: g.stage, note: "" }; break; }
    case "cancel": st.form = null; break;
    case "undo": st.rulings[tid][st.gi[tid]] = { s: "none" }; break;
    case "ask": tell("ask", { draft: "About guess " + (st.gi[tid] + 1) + ": " }); break;
    case "approve": openApprove(tid); break;
    case "yes-approve": doApprove(tid); break;
    case "sendback": openSendBack(tid); break;
    case "sb-talk": fx().open = { id: "talk", data: { ref: "ticket:" + st.sb.tid } }; break;
    case "close": closeModal(); break;
    case "copy": toast("Copied: " + d.text); break;
    case "input": {
      if (d.name === "sbstage" && st.sb) { st.sb.stage = d.value; renderSB(true); }
      else if (d.sbf === "msg" && st.sb) st.sb.msg = d.value;
      else if (d.sbf === "lesson" && st.sb) st.sb.lesson = d.checked === "true";
      else if (st.form) { if (d.name === "ctext") { st.form.text = d.value; if (d.value) st.form.opt = "other"; } else if (d.name === "cnote") st.form.note = d.value; else if (d.name === "copt") st.form.opt = d.value; else if (d.name === "cstage") st.form.stage = d.value; }
      break; }
    case "submit": {
      if (d.form === "sendback" && st.sb) { if (!st.sb.msg.trim()) { st.sb.err = true; renderSB(true); } else { submitSendBack(); sentBack(); } }
      if (d.form === "change" && st.form) { st.rulings[tid][st.gi[tid]] = { s: "change", opt: st.form.opt, text: st.form.text, stage: st.form.stage, note: st.form.note }; st.form = null; }
      break; }
  }
  return done();
}
function tick(n) { NOW += n; return runTimers(); }
return { render: view, act, tick };
//// approvals.chat
KEEP = ["#chat", ".msgs"];
let st = fresh(), seen = false;
function view(ctx) {
  NOW = ctx.now;
  if (!seen) { seen = true; if (ctx.narrow.chat) st.chatOpen = false; }
  if (!st.chatOpen) return '<div class="ch-closed"><button class="btn sm ghost" data-act="chat" data-k="chattoggle" aria-expanded="false">' + ic("chat") + "Conversation</button></div>";
  renderChat(); return sink("#chat").innerHTML.replace('id="chat-in"', 'id="chat-in" data-enter="send"');
}
function act(name, d, ctx) {
  NOW = ctx.now;
  if (name === "chat") st.chatOpen = !st.chatOpen;
  if (name === "input" && d.id === "chat-in") st.draft = d.value;
  if (name === "send" || (name === "submit" && d.form === "chat")) { if (d["chat-in"] !== undefined) st.draft = d["chat-in"]; sendChat(); }
  return done();
}
function hear(name, d) {
  if (name === "guess" && T[d.tid]) { st.sel = d.tid; st.gi[d.tid] = +d.gi; return true; }
  if (name === "ask") { st.chatOpen = true; seen = true; if (!st.draft) st.draft = d.draft; return true; }
  return false;
}
return { render: view, act, hear };
//// approvals.filter
let st = fresh();
function view(ctx) {
  NOW = ctx.now;
  const cnt = tr => allT().filter(t => isWaiting(t) && (tr === "all" || T[t].trib === tr)).length;
  return '<div class="tribs" role="group" aria-label="Filter by tributary">' + ["all"].concat(TRIBS).map(tr =>
    '<button class="tchip" data-act="trib" data-v="' + tr + '" data-k="trib-' + tr + '" aria-pressed="' + (st.filter === tr) + '">' + (tr === "all" ? "All tributaries" : esc(tr)) + '<span class="n">' + cnt(tr) + "</span></button>").join("") + "</div>";
}
function act(name, d, ctx) { NOW = ctx.now; if (name === "trib") st.filter = d.v; return done(); }
return { render: view, act };
//// workers.queue
let st = fresh(); initSim();
function view(ctx) { NOW = ctx.now; return queueHtml(queue()); }
function act(name, d, ctx) { NOW = ctx.now; if (name === "goappr") fx().route = "#/approvals/" + d.tid; return done(); }
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { NOW += n; simSync(ctx); const before = queueHtml(queue()); simTick(); return queueHtml(queue()) !== before; }
return { render: view, act, hear, tick };
//// worker
KEEP = ["#pg-h"];
let st = fresh(); initSim();
function view(ctx) {
  NOW = ctx.now; simSync(ctx); const w = sim.workers.find(x => x.id === ctx.route.id);
  if (!w) { const p = notFound("worker", ctx.route.id, "#/workers"); return p.head + p.body; }
  return '<aside class="wdetail open" aria-label="Worker detail" data-mark="self">' + detailHtml(w) + "</aside>";
}
function act(name, d, ctx) { NOW = ctx.now; if (name === "close") closeModal(); else if (name === "wclose") fx().route = "#/workers"; else { simAct(name, { dataset: d }); if (name === "yes-takeover") tell("takeover", { w: d.w }); } return done(); }
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, act, hear, tick };
//// queue
let st = fresh(); initSim(); let PAGE = null;
const renderDetailPage = p => { PAGE = p; };
function view(ctx) { NOW = ctx.now; simSync(ctx); st.route = routeOf(ctx.route); renderQueueEntry(); return PAGE.head + PAGE.body; }
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, hear, tick };
//// stats
KEEP = ["#pg-h"];
let st = fresh(); initSim();
function view(ctx) { NOW = ctx.now; simSync(ctx); st.view = "stats"; renderPgHeader("stats"); return '<header class="pg-h">' + sink("#pg-h").innerHTML + "</header>" + fills(statsHtml()); }
function fill(key, width) { return fillOf(key, width); }
function act(name, d, ctx) { NOW = ctx.now; simSync(ctx); simAct(name, { dataset: d }); return done(); }
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, act, hear, tick, fill };
//// stat
let st = fresh(); initSim(); let PAGE = null;
const renderDetailPage = p => { PAGE = p; };
function view(ctx) { NOW = ctx.now; simSync(ctx); st.route = routeOf(ctx.route); renderStatPage(); return PAGE.head + fills(PAGE.body); }
function fill(key, width, ctx) { return fillOf(key, width, ctx.route.id); }
function act(name, d, ctx) { NOW = ctx.now; if (name === "stat-range") st.range[d.key] = d.v; return done(); }
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, act, hear, tick, fill };
//// event
let st = fresh(); initSim(); let PAGE = null;
const renderDetailPage = p => { PAGE = p; };
function view(ctx) { NOW = ctx.now; simSync(ctx); st.route = routeOf(ctx.route); renderEventPage(); return PAGE.head + PAGE.body; }
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, hear, tick };
//// tickets
KEEP = ["#pg-h", "#pg-body", "#tk-count", "#tk-res"];
let st = fresh(); initSim();
function view(ctx) {
  NOW = ctx.now; simSync(ctx); st.route = routeOf(ctx.route); st.sig = "";
  renderList(false);
  return '<header class="pg-h">' + sink("#pg-h").innerHTML + "</header>" + sink("#pg-body").innerHTML
    .replace('<p class="tk-count" id="tk-count" role="status"></p>', '<p class="tk-count" id="tk-count" role="status" data-region="count">' + esc(sink("#tk-count").textContent) + "</p>")
    .replace('<div id="tk-res"></div>', '<div id="tk-res" data-region="res">' + sink("#tk-res").innerHTML + "</div>");
}
const setText = (sel, t) => { sink(sel).textContent = t; };
function act(name, d, ctx) {
  NOW = ctx.now;
  if (name === "input" && d.tkf) st.tk[d.tkf] = d.value;
  else if (name === "tk-clear") st.tk = defaultTk();
  else if (name === "tk-tab") fx().route = d.v === "rafts" ? "#/tickets/rafts" : "#/tickets";
  else if (name === "goappr") fx().route = "#/approvals/" + d.tid;
  return done();
}
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, act, hear, tick };
//// guess
let st = fresh(); initSim();
const renderQueue = () => {}, renderMain = () => {}, renderChat = () => {}, select = () => {};
function view(ctx) { NOW = ctx.now; simSync(ctx); st.route = routeOf(ctx.route); GRAPHS = {}; const p = ticketPage(ctx.route.id, ctx.route.x); return p.head + fills(p.body); }
function fill(key, width) { return fillOf(key, width); }
function act(name, d, ctx) {
  NOW = ctx.now;
  if (name === "sb-ticket") openSendBack(d.id);
  else if (name === "sendback") openSendBack(st.route.id);
  else if (name === "close") closeModal();
  else if (name === "goappr") fx().route = "#/approvals/" + d.tid;
  else if (name === "sb-talk") fx().open = { id: "talk", data: { ref: "ticket:" + st.sb.tid } };
  else if (name === "input" && st.sb) { if (d.name === "sbstage") { st.sb.stage = d.value; renderSB(true); } else if (d.sbf === "msg") st.sb.msg = d.value; else if (d.sbf === "lesson") st.sb.lesson = d.checked === "true"; }
  else if (name === "submit" && d.form === "sendback" && st.sb) { if (!st.sb.msg.trim()) { st.sb.err = true; renderSB(true); } else { submitSendBack(); sentBack(); } }
  else if (name === "copy") toast("Copied: " + d.text);
  return done();
}
function hear(name, d) { return simHear(name, d); }
function tick(n, ctx) { return simStep(n, ctx); }
return { render: view, act, hear, tick, fill };
//// board
function view(ctx) { NOW = ctx.now; return placeholder("board"); }
return { render: view };
//// talk
KEEP = ["#pop"];
let st = fresh(); initSim(); let copied = -1;
function view(ctx) {
  NOW = ctx.now; if (!talk) return "";
  const r = talk.ref, o = talk.opt; talk = null; openTalk(r, o, null);
  const h = sink("#pop").innerHTML;
  return NOW < copied ? h.replace(/(data-k="pop-copy">[\s\S]*?<\/svg>)Copy<\/button>/, "$1Copied</button>") : h;
}
function act(name, d, ctx) {
  NOW = ctx.now;
  if (name === "open" || name === "talk") { talk = null; openTalk(parseRef(d.ref), d.opt || "", null); }
  else if (name === "pop-close" || name === "close") { talk = null; fx().close = true; }
  else if (name === "copy") { copied = NOW + 2200; toast("Copied: " + d.text); }
  else if (name === "input" && d.cli !== undefined) st.cli = d.value;
  else if (name === "term-open" && talk) { fx().open = { id: "terminal", data: { ref: refStr(talk.ref), opt: talk.opt, cli: st.cli } }; talk = null; fx().close = true; }
  return done();
}
function tick(n) { const was = NOW < copied; NOW += n; return was && NOW >= copied; }
return { render: view, act, tick };
//// terminal
let st = fresh(); initSim(); let term = null;
function view(ctx) {
  NOW = ctx.now; if (!term) return "";
  const c = ctxOf(term.ref, term.opt), cmd = "zn talk " + refStr(term.ref) + (term.opt ? " " + term.opt : ""), cli = term.cli;
  return '<div class="term-h"><span id="term-t">' + esc(cli + " in pickman (simulated terminal)") + '</span><span class="tg">simulated</span><button type="button" class="icon-btn" data-act="term-close" data-k="term-x" aria-label="Close the terminal">' + ic("x") + "</button></div>" +
    '<div class="term-b" id="term-b"><p class="dim">$ ' + esc(cmd) + '</p><p><span class="okc">context loaded:</span> ' + esc(c.line) + "</p>" +
    c.lines.slice(0, 40).map(x => '<p class="dim">  ' + esc(x[0]) + ": " + esc(x[1]) + "</p>").join("") +
    '<p class="dim">(simulated: nothing was started and nothing will change. The real command opens ' + esc(cli) + " with this context.)</p>" +
    '<p><span class="pr">' + esc(cli) + '</span><span class="dim"> &gt; </span><span class="cur" aria-hidden="true"></span></p></div>';
}
function act(name, d, ctx) {
  NOW = ctx.now;
  if (name === "open") term = { ref: parseRef(d.ref || "ticket:f0421"), opt: d.opt || "", cli: d.cli || st.cli };
  else if (name === "term-close" || name === "close") { term = null; fx().close = true; }
  return done();
}
return { render: view, act };
