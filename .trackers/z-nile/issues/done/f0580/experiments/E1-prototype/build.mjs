// f0580 E1: builds f0580's prototype page on top of f0579's prototype page (f0579's E1 run on f0578's E11): fourteen registry rows,
// fourteen mock blocks, the three enriched blocks (approvals.actions, workers.queue, talk), the CSS, MOCK.mark's provisional chip,
// the shell's one-key shortcuts, its `also` slots and its file drop and paste, and live.js's Coverage list of surfaces with no
// ticket and its `also` slots. Usage: node build.mjs <f0579 prototype app dir> <this folder> <out app dir>. Writes only <out app dir>.
import fs from "node:fs";
import path from "node:path";
const [base, src, out] = process.argv.slice(2);
if (!base || !src || !out) { console.error("usage: node build.mjs <f0579 app dir> <this folder> <out app dir>"); process.exit(2); }
let page = fs.readFileSync(path.join(base, "index.html"), "utf8");
let live = fs.readFileSync(path.join(base, "live.js"), "utf8");
const read = f => fs.readFileSync(path.join(src, f), "utf8");
const swap = (text, what, from, to) => { const i = text.indexOf(from); if (i < 0 || text.indexOf(from, i + 1) >= 0) throw new Error("anchor " + what + " not found once: " + from.slice(0, 70)); return text.slice(0, i) + to + text.slice(i + from.length); };
const once = (what, from, to) => { page = swap(page, what, from, to); };

/* CSS, the registry and the blocks */
{ const i = page.indexOf("</style>"); page = page.slice(0, i) + read("surfaces.css") + page.slice(i); } // the head's style, the first
const reg = page.indexOf("\nconst SURFACES = [\n"), end = page.indexOf("\n];", reg);
page = page.slice(0, end) + "\n" + [
  '  { id: "approvals.guesses", title: "Guess cards", where: "in Approvals, under the ruling", route: "#/approvals", owner: "f0482" },',
  '  { id: "approvals.questions", title: "Blocking questions", where: "in Approvals", route: "#/approvals", owner: "f0482" },',
  '  { id: "approvals.rework", title: "Send-back drawer", where: "in Approvals; another option on a guess card opens it", route: "#/approvals", owner: "f0482" },',
  '  { id: "approvals.idea", title: "New idea", where: "in Approvals, with its dialog", route: "#/approvals", owner: "f0482" },',
  '  { id: "approvals.explainer", title: "Explainer card", where: "in Approvals", route: "#/approvals", owner: "f0562" },',
  '  { id: "approvals.staged", title: "Staged raft banner and Approve & land", where: "in Approvals", route: "#/approvals", owner: "f0562" },',
  '  { id: "approvals.diff", title: "Changed since approval", where: "in Approvals and in the item reader", route: "#/approvals", owner: "f0565", also: "reader", layout: "provisional" },',
  '  { id: "approvals.rulings", title: "Rulings on the open bullets", where: "in Approvals", route: "#/approvals", owner: "f0564", layout: "provisional" },',
  '  { id: "approvals.passkey", title: "Passkey approval", where: "in Approvals", route: "#/approvals", owner: "f0567", layout: "provisional" },',
  '  { id: "ticket.triage", title: "Triage", where: "on a ticket\'s page", route: "#/ticket/f0578", owner: "f0564", layout: "provisional" },',
  '  { id: "workers.claims", title: "Silent and expired claims", where: "in Workers", route: "#/workers", owner: "f0566" },',
  '  { id: "workers.spawn", title: "Launch a background worker", where: "in Workers", route: "#/workers", owner: "f0566" },',
  '  { id: "stats.explorer", title: "Stats explorer and saved views", where: "in Stats", route: "#/stats", owner: "f0446" },',
  '  { id: "ideas.attach", title: "Idea attachments", where: "in Ideas", route: "#/ideas", owner: "f0438", layout: "provisional" },',
].join("\n") + page.slice(end);
const blocks = read("blocks.js").split(/^\/\/\/\/ (\S+)\n/m).slice(1);
let tags = "";
for (let i = 0; i < blocks.length; i += 2) tags += '<script data-mock="' + blocks[i] + '">' + blocks[i + 1].trim() + "</script>\n";
once("shell", '<script id="shell">', tags + '<script id="shell">');

/* MOCK.mark: a provisional row's mark says so, beside its label (the label's own text is unchanged) */
once("attrs", "const attrs = id => ' data-mock-of=\"' + esc(id) + '\" data-owner=\"' + esc(row(id).owner || \"none\") + '\"', chip = id => '<p class=\"mock-label\">' + esc(label(id)) + \"</p>\";",
  "const prov = id => row(id).layout === \"provisional\";\n" +
  "  const attrs = id => ' data-mock-of=\"' + esc(id) + '\" data-owner=\"' + esc(row(id).owner || \"none\") + '\"' + (prov(id) ? ' data-layout=\"provisional\"' : \"\"), chip = id => '<p class=\"mock-label\">' + esc(label(id)) + \"</p>\" + (prov(id) ? '<p class=\"mock-prov\">Provisional layout: ' + esc(who(id)) + \" has not designed it yet</p>\" : \"\");");

/* the enriched blocks */
const block = (id, f) => { const a = page.indexOf('<script data-mock="' + id + '">'), b = page.indexOf("</script>", a); if (a < 0) throw new Error("no block " + id); page = page.slice(0, a) + f(page.slice(a, b)) + page.slice(b); };
block("approvals.actions", t => {
  t = swap(t, "actions act start", "    $w.NOW = ctx.now; const tid = $w.st.sel;\n    switch (name) {", "    $w.NOW = ctx.now; const tid = $w.st.sel;\n    /* f0580 S1: Approve and Send back move the guess on show to approved or sent back (the guess cards and the ruling bar hear it) */\n    const g = \"G\" + (($w.st.gi[tid] || 0) + 1), was = $w.st.status[tid], sent = !!($w.st.sb && $w.st.sb.done);\n    switch (name) {");
  t = swap(t, "actions act end", "    return $w.done();\n  }\n  function tick(n) { $w.NOW += n; return $w.runTimers(); }", "    if (name === \"yes-approve\" && was !== \"approved\" && $w.st.status[tid] === \"approved\") $w.tell(\"ruled\", { tid, g, state: \"approved\" });\n    if (name === \"submit\" && d.form === \"sendback\" && !sent && $w.st.sb && $w.st.sb.done) $w.tell(\"ruled\", { tid, g, state: \"sent back\" });\n    return $w.done();\n  }\n  function tick(n) { $w.NOW += n; return $w.runTimers(); }");
  t = swap(t, "actions bar", '"</div>" + $w.barHtml(tid);', '"</div>" + $w.barHtml(tid).replace(\'data-act="approve"\', \'data-act="approve" data-key="a"\') + ruleBar(tid);');
  t = swap(t, "actions helpers", "  $w.initSim();\n  function view(ctx) {",
    "  $w.initSim();\n" +
    "  /* f0580 S1 (f0482): the ruling bar's strip: the contract the approval binds to, the keys, and the state of the guess on show */\n" +
    "  const ruled = {};\n" +
    "  const ruleBar = tid => { const gi = $w.st.gi[tid] || 0, g = \"G\" + (gi + 1); return '<div class=\"pl-rbar\" data-ruling-bar=\"' + esc(tid) + '\"><span>Contract <span class=\"mono\">sha256 7c41\\u2026</span>: your approval binds to this text</span><span class=\"pl-hint\">Keys: <kbd>a</kbd> approve, <kbd>r</kbd> send back, <kbd>q</kbd> answer a question, <kbd>i</kbd> new idea</span><span data-g-state=\"' + g + '\">' + g + \": \" + esc(ruled[tid + g] || \"waiting\") + \"</span></div>\"; };\n" +
    "  function view(ctx) {");
  t = swap(t, "actions hear", "  return { render: view, act, tick };",
    "  function hear(name, d) {\n" +
    "    if (name === \"guess-pick\" && d.tid === $w.st.sel && $w.T[d.tid] && +d.i >= 0 && +d.i < $w.G(d.tid).length) { $w.st.gi[d.tid] = +d.i; $w.st.form = null; return true; }\n" +
    "    if (name === \"ruled\" && /^G\\d+$/.test(d.g || \"\")) { ruled[$w.st.sel + d.g] = d.state; return true; }\n" +
    "    return false;\n" +
    "  }\n" +
    "  return { render: view, act, tick, hear };");
  return t;
});
block("workers.queue", t => {
  t = swap(t, "queue view", "  function view(ctx) { $w.NOW = ctx.now; return $w.queueHtml($w.queue()); }",
    "  /* f0580 S12 (f0566): Next up, ranked, and what waits or is skipped, from the same made-up queue; and the workers launched */\n" +
    "  const launching = [], UNBLOCKS = [3, 2, 2, 1, 1, 0];\n" +
    "  function nextHtml() {\n" +
    "    const q = $w.queue(), next = q.work.slice(0, 6), wait = q.work.filter(x => x.s === \"busy\"), held = $w.sim.units.filter(u => u.held);\n" +
    "    const why = x => (x.s === \"ready\" ? x.w.id + \" is idle and can deliver it\" : \"no idle worker has \" + x.alias);\n" +
    "    return '<section class=\"pl-next\"><h3>Next up</h3>' + (next.length ? '<ol class=\"qlist\" data-queue-part=\"next\">' + next.map((x, i) => '<li data-rank=\"' + (i + 1) + '\" data-next=\"' + esc(x.key) + '\"><strong>#' + (i + 1) + '</strong> <span class=\"mono\">' + esc(x.label) + '</span> <span class=\"chip c-trib\">' + esc(x.act) + '</span> <span class=\"chip c-alias\">needs ' + esc(x.alias) + \"</span> unblocks \" + UNBLOCKS[i] + ' <span class=\"pl-why\">' + esc(why(x)) + \"</span> \" + $w.talkBtn($w.ref(\"queue\", x.key)) + \"</li>\").join(\"\") + \"</ol>\" : \"<p>Nothing to do next.</p>\") +\n" +
    "      '<h3>Waiting / Skipped</h3><ul class=\"qlist pl-list\" data-queue-part=\"skipped\">' + wait.map(x => '<li data-skip=\"blocked\"><span class=\"chip\">blocked</span> <span class=\"mono\">' + esc(x.label) + \"</span> waits for a worker with \" + esc(x.alias) + \"</li>\").join(\"\") + q.appr.map(x => '<li data-skip=\"approval\"><span class=\"chip\">approval</span> <span class=\"mono\">' + esc(x.label) + \"</span> waits for your approval</li>\").join(\"\") + held.map(u => '<li data-skip=\"held\"><span class=\"chip\">held</span> <span class=\"mono\">' + esc(u.id) + \"</span> is held</li>\").join(\"\") + \"</ul>\" +\n" +
    "      (launching.length ? '<ul class=\"pl-list\" data-queue-part=\"launching\">' + launching.map(n => '<li data-launching=\"' + esc(n) + '\">' + esc(n) + \": launching</li>\").join(\"\") + \"</ul>\" : \"\") + \"</section>\";\n" +
    "  }\n" +
    "  function view(ctx) { $w.NOW = ctx.now; return $w.queueHtml($w.queue()) + nextHtml(); }");
  t = swap(t, "queue hear", "  function hear(name, d) { return $w.simHear(name, d); }", "  function hear(name, d) { if (name === \"spawned\") { launching.push(String(d.id)); return true; } return $w.simHear(name, d); }");
  t = swap(t, "queue tick", "const before = $w.queueHtml($w.queue()); $w.simTick(); return $w.queueHtml($w.queue()) !== before;", "const before = $w.queueHtml($w.queue()) + nextHtml(); $w.simTick(); return $w.queueHtml($w.queue()) + nextHtml() !== before;");
  return t;
});
block("talk", t => {
  t = swap(t, "talk note state", "  let copied = -1;\n",
    "  let copied = -1, note = \"\";\n" +
    "  /* f0580 S16 (f0432): a note for the worker, handed over with the context (at most 300 characters) */\n" +
    "  const noteHtml = () => '<label class=\"pl-note\">A note for the worker (optional)<textarea data-talk-note=\"1\" data-k=\"pop-note\" maxlength=\"300\" rows=\"2\">' + esc(note) + '</textarea></label><p class=\"pl-why\" data-region=\"talk-note\">' + (note.trim() ? \"Hands over your note: \" + esc(note.trim()) : \"No note: the context alone is handed over.\") + \"</p>\";\n");
  t = swap(t, "talk view", 'const h = $w.sink("#pop").innerHTML;', 'const h = $w.sink("#pop").innerHTML + noteHtml();');
  t = swap(t, "talk open", '{ $w.talk = null; $w.openTalk($w.parseRef(d.ref), d.opt || "", null); }', '{ $w.talk = null; note = ""; $w.openTalk($w.parseRef(d.ref), d.opt || "", null); }');
  t = swap(t, "talk input", 'else if (name === "input" && d.cli !== undefined)', 'else if (name === "input" && d.talkNote !== undefined) note = d.value.slice(0, 300);\n    else if (name === "input" && d.cli !== undefined)');
  t = swap(t, "talk term", 'else if (name === "term-open" && $w.talk) {', 'else if (name === "term-open" && $w.talk) { $w.toast("Handed over " + $w.refStr($w.talk.ref) + (note.trim() ? " with your note: " + note.trim() : " with no note") + " (POST /api/talk).");');
  return t;
});

/* the shell: `also` slots, one-key shortcuts, files dropped or pasted */
once("partsOf", 'const partsOf = (main, place) => SURFACES.filter(s => s.id.indexOf(main + ".") === 0 && (s.place || "body") === place).map(s => s.id);',
  '/* f0580: a part shows in its own view and in each view its registry row names in `also` (space-separated view ids) */\n' +
  'const partsOf = (main, place) => SURFACES.filter(s => (s.id.indexOf(main + ".") === 0 || String(s.also || "").split(" ").includes(main)) && (s.place || "body") === place).map(s => s.id);');
once("keys", '  if (e.key === "Escape") { if (modalOf) closeModal(); else if (overlay) closeOverlay(); else if (st.menu) { st.menu = false; renderTop(); } return; }\n',
  '  if (e.key === "Escape") { if (modalOf) closeModal(); else if (overlay) closeOverlay(); else if (st.menu) { st.menu = false; renderTop(); } return; }\n' +
  '  /* f0580: one key, a lower-case letter with no modifier, typed outside any field while no dialog or popover is open, clicks the\n' +
  '     first enabled control on screen whose data-key is that letter, inside a mark */\n' +
  '  if (/^[a-z]$/.test(e.key)) {\n' +
  '    const m = $("#modal"), busy = modalOf || overlay || st.menu || (m && m.hidden === false);\n' +
  '    if (busy || e.ctrlKey || e.metaKey || e.altKey || e.isComposing || e.defaultPrevented || (f && (FIELD(f) || f.isContentEditable))) return;\n' +
  '    const b = allMarks().map(k => $$(\'[data-key="\' + e.key + \'"]\', k)).reduce((a, x) => a.concat(x), []).find(x => !x.disabled);\n' +
  '    if (b) { e.preventDefault(); b.click(); }\n' +
  '    return;\n' +
  '  }\n');
once("files", 'window.addEventListener("hashchange", applyRoute);',
  '/* f0580: files dropped on or pasted into an element with data-files inside a mark: each is read here (a picture as a data URL,\n' +
  '   any other file as text; one over 2 MB is not read) and acts "file" { name, type, size, url | text | big } on that mark */\n' +
  'const FILE_MAX = 2 * 1024 * 1024;\n' +
  'const filesAt = e => { const t = e.target && e.target.closest ? e.target.closest("[data-files]") : null; return t && t.closest("[data-mock-of]") ? t : null; };\n' +
  'function readFiles(t, list) {\n' +
  '  const id = t.closest("[data-mock-of]").dataset.mockOf;\n' +
  '  const send = data => { const m = marksOf(id)[0]; if (m) actOn(m, "file", data); };\n' +
  '  for (const file of Array.from(list || [])) {\n' +
  '    const head = { name: String(file.name || ""), type: String(file.type || ""), size: String(file.size || 0) };\n' +
  '    if (file.size > FILE_MAX) { send(Object.assign(head, { big: "true" })); continue; }\n' +
  '    const r = new FileReader(), pic = /^image\\//.test(head.type);\n' +
  '    r.onload = () => send(Object.assign(head, pic ? { url: String(r.result) } : { text: String(r.result) }));\n' +
  '    if (pic) r.readAsDataURL(file); else r.readAsText(file);\n' +
  '  }\n' +
  '}\n' +
  'document.addEventListener("dragover", e => { if (!dragging && filesAt(e)) e.preventDefault(); });\n' +
  'document.addEventListener("drop", e => { const t = !dragging && filesAt(e); if (!t || !e.dataTransfer || !e.dataTransfer.files) return; e.preventDefault(); readFiles(t, e.dataTransfer.files); });\n' +
  'document.addEventListener("paste", e => { const t = filesAt(e); if (!t || !e.clipboardData || !e.clipboardData.files || !e.clipboardData.files.length) return; e.preventDefault(); readFiles(t, e.clipboardData.files); });\n' +
  'window.addEventListener("hashchange", applyRoute);');

/* live.js: `also` slots on live views, and Coverage's list of the surfaces with no ticket */
live = swap(live, "live partIds", 'const partIds = (main, place) => REG().filter(x => x.id.indexOf(main + ".") === 0 && (x.place || "body") === (place || "body")).map(x => x.id);',
  'const partIds = (main, place) => REG().filter(x => (x.id.indexOf(main + ".") === 0 || String(x.also || "").split(" ").includes(main)) && (x.place || "body") === (place || "body")).map(x => x.id);');
live = swap(live, "live coverage", '"</td></tr>"; }).join("") + "</tbody></table>";\n    }',
  '"</td></tr>"; }).join("") + "</tbody></table>" + noTicket(rows);\n    }\n' +
  '    /* f0580: the surfaces no ticket owns yet, so each one is seen to need a capture */\n' +
  '    function noTicket(rows) {\n' +
  '      const none = rows.filter(r => !r.owner);\n' +
  '      return \'<h2 id="cov-none">No ticket yet</h2>\' + (none.length ? \'<ul class="cov-none" aria-labelledby="cov-none">\' + none.map(r => \'<li data-no-ticket="\' + esc(r.id) + \'">\' + esc(r.title) + " " + mono(r.id) + ": " + esc(r.where) + "</li>").join("") + "</ul>" : "<p>Every surface has a ticket.</p>");\n' +
  '    }');

/* live.js: a live painter's own repaint (the workers stream, a move in Approvals, a detail page) keeps the parts it did not place */
live = swap(live, "workers painter", "      v.scrollTop = sc;\n    }\n    g.renderWorkers", "      v.scrollTop = sc;\n      withParts();\n    }\n    g.renderWorkers");
live = swap(live, "detail painter", "      v.scrollTop = sc;\n    }\n    function syncDraftFromData", "      v.scrollTop = sc;\n      withParts();\n    }\n    function syncDraftFromData");
live = swap(live, "approvals painter", "        AP.appliedHash = want;\n      }\n    }\n", "        AP.appliedHash = want;\n      }\n      withParts();\n    }\n");

fs.mkdirSync(out, { recursive: true });
fs.writeFileSync(path.join(out, "index.html"), page);
fs.writeFileSync(path.join(out, "live.js"), live);
console.log("f0580 prototype page", page.length, "bytes,", page.split("\n").length, "lines; live.js", live.length, "bytes");
