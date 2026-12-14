//// approvals.guesses
MOCK.block("approvals.guesses", () => {
  /* f0580 S2 (f0482): the guess cards. Each guess of the ticket on show is a card; a card is selected by its header, and an
     option picked that is not the chosen one opens the send-back drawer on that guess (f0482: "clicking a non-chosen option
     pre-opens the Rework drawer targeting G<n>"). The ticket and its guesses are the kit's made-up ones, in this block's world. */
  const $w = world();
  const st = $w.fresh();
  let tid = st.sel, sel = 0;
  const picked = {}, state = {};
  let last = null; // the last ruling heard: a ticket approved or sent back moves on to the next one, so it is said here too
  const gs = () => $w.T[tid].guesses;
  const chosen = g => Math.max(0, g.options.findIndex(o => o.chosen));
  const WORDS = { waiting: "Waiting", approved: "Approved", "sent back": "Sent back" };
  function render() {
    return '<div class="pl-gcards" role="list" aria-label="Guesses of ' + esc(tid) + '"><p class="pl-sub">Guesses of <span class="mono">' + esc(tid) + "</span>: pick a card to rule on it; pick another option to send that guess back.</p>" +
      gs().map((g, i) => {
        const n = "G" + (i + 1), s = state[tid + ":" + n] || "waiting", p = picked[i] == null ? chosen(g) : picked[i];
        return '<article class="pl-gcard' + (i === sel ? " sel" : "") + '" role="listitem" data-g-id="' + n + '" aria-selected="' + (i === sel) + '">' +
          '<div class="pl-gh"><button type="button" class="pl-gpick" data-act="gpick" data-g="' + i + '" data-k="gpick-' + i + '" aria-pressed="' + (i === sel) + '">' + n + " · " + esc(g.t) + "</button>" +
          '<span class="pl-state" data-state="' + s + '">' + WORDS[s] + "</span>" + $w.talkBtn($w.ref("guess", tid, String(i + 1))) + "</div>" +
          '<div class="pl-opts">' + g.options.map((o, j) => '<button type="button" class="opt-box pl-opt' + (j === p ? (o.chosen ? " picked" : " rework-pick") : "") + '" data-act="gopt" data-g="' + i + '" data-o="' + j + '" data-g-choice="' + j + '" data-k="gopt-' + i + "-" + j + '" aria-pressed="' + (j === p) + '">' +
            '<span class="opt-tag">' + (o.chosen ? "Chosen" : "Option " + (j + 1)) + (j === p ? " · ✓ Selected" : "") + "</span><h4>" + esc(o.label) + "</h4></button>").join("") + "</div></article>";
      }).join("") + (last ? '<p class="pl-sub" data-last-ruling="' + esc(last.tid + ":" + last.g + ":" + last.state) + '">Last ruling: ' + esc(last.tid) + " " + esc(last.g) + " " + esc(last.state) + "</p>" : "") + "</div>";
  }
  function act(name, d) {
    const i = +d.g;
    if (!(i >= 0 && i < gs().length)) return null;
    sel = i;
    if (name === "gpick") return { tell: [{ name: "guess-pick", data: { tid, g: "G" + (i + 1), i: String(i) } }] };
    if (name === "gopt") {
      const g = gs()[i], j = +d.o;
      if (!(j >= 0 && j < g.options.length)) return null;
      picked[i] = j;
      const tell = [{ name: "guess-pick", data: { tid, g: "G" + (i + 1), i: String(i) } }];
      if (!g.options[j].chosen) tell.push({ name: "rework-open", data: { tid, g: "G" + (i + 1), opt: g.options[j].label } });
      return { tell };
    }
    return null;
  }
  function hear(name, d) {
    if (name === "guess" && d.tid && $w.T[d.tid]) { const ch = tid !== d.tid || sel !== +d.gi; tid = d.tid; sel = +d.gi || 0; return ch; }
    if (name === "ruled" && /^G\d+$/.test(d.g || "")) { const t = d.tid || tid; state[t + ":" + d.g] = d.state; last = { tid: t, g: d.g, state: d.state }; return true; }
    return false;
  }
  return { render, act, hear };
});
//// approvals.questions
MOCK.block("approvals.questions", () => {
  /* f0580 S3 (f0482): blocking questions.md cards. A document with sections shows each Q<n> as option cards; one with none
     shows a free-text answer. Answering refuses what f0482 refuses, in its words. */
  const docs = [
    { id: "c0612", source: ".cache/dispatch/c0612/questions.md", sections: [
      { key: "Q1", heading: "Where are saved views kept?", options: [{ key: "a", label: "A file beside the live facts", cost: "cheap, not in git" }, { key: "b", label: "Committed in the tracker", cost: "a commit for every save" }] },
      { key: "Q2", heading: "Who may delete a saved view?", options: [{ key: "a", label: "Anyone with the app open", cost: "no token" }, { key: "b", label: "Only the owner link", cost: "needs ./zn app --owner" }] },
    ] },
    { id: "f0618", source: ".trackers/z-nile/issues/f0618/questions.md", sections: [], prompt: "The capture says \"keep it quick\". Did you mean quick to build or quick to use? Answer in your own words." },
  ];
  const pick = {}, free = {}, err = {}, done = {};
  const open = () => docs.find(d => !done[d.id]);
  function card(d) {
    const first = open() === d, key = first ? ' data-key="q"' : "";
    let body;
    if (done[d.id]) body = '<p class="pl-done" data-answered="' + d.id + '">' + ic("check") + "Answered: " + esc(done[d.id]) + ". The worker resumes.</p>";
    else if (d.sections.length) body = d.sections.map(s => '<div class="pl-qsec" data-q-key="' + s.key + '"><h4>' + s.key + " · " + esc(s.heading) + '</h4><div class="pl-opts">' +
      s.options.map(o => { const on = pick[d.id + s.key] === o.key; return '<button type="button" class="option-card pl-opt' + (on ? " picked" : "") + '" data-act="qpick" data-q="' + d.id + '" data-q-key="' + s.key + '" data-q-choice="' + o.key + '" data-k="q-' + d.id + s.key + o.key + '" aria-pressed="' + on + '"><span class="opt-tag">' + o.key + (on ? " · ✓ Selected" : "") + "</span><h4>" + esc(o.label) + "</h4><p>" + esc(o.cost) + "</p></button>"; }).join("") + "</div></div>").join("") +
      '<p class="pl-err" role="alert" data-region="qerr-' + d.id + '">' + esc(err[d.id] || "") + '</p><button type="button" class="btn primary" data-act="qanswer" data-q="' + d.id + '" data-k="qanswer-' + d.id + '"' + key + ">Answer and resume the worker</button>";
    else body = "<p>" + esc(d.prompt) + '</p><textarea name="q-free-' + d.id + '" data-q-free="1" data-q="' + d.id + '" data-k="q-free-' + d.id + '" rows="3" aria-label="Your answer">' + esc(free[d.id] || "") + "</textarea>" +
      '<p class="pl-err" role="alert" data-region="qerr-' + d.id + '">' + esc(err[d.id] || "") + '</p><button type="button" class="btn primary" data-act="qanswer" data-q="' + d.id + '" data-k="qanswer-' + d.id + '"' + key + ">Send answer</button>";
    return '<article class="q-card pl-qcard" data-q-doc="' + d.id + '"><p class="pl-sub"><span class="chip c-back">Blocking question</span> <span class="mono">' + d.id + "</span> · " + esc(d.source) + "</p>" + body + "</article>";
  }
  function render() { return '<div class="pl-qcards"><h3>Questions waiting for you</h3>' + docs.map(card).join("") + "</div>"; }
  function act(name, d) {
    const doc = docs.find(x => x.id === d.q);
    if (!doc || done[doc.id]) return null;
    if (name === "qpick") { pick[doc.id + d.qKey] = d.qChoice; err[doc.id] = ""; return null; }
    if (name === "input" && d.qFree === "1") { free[doc.id] = d.value; if (err[doc.id] && d.value.trim()) err[doc.id] = ""; return null; }
    if (name !== "qanswer") return null;
    if (doc.sections.length) {
      const miss = doc.sections.filter(s => !pick[doc.id + s.key]).map(s => s.key);
      if (miss.length) { err[doc.id] = "Answer all open questions before submitting (" + miss.join(", ") + ")."; return null; }
      done[doc.id] = doc.sections.map(s => s.key + " " + pick[doc.id + s.key]).join(", ");
    } else {
      if (!(free[doc.id] || "").trim()) { err[doc.id] = "Enter an answer before submitting."; return null; }
      done[doc.id] = "“" + free[doc.id].trim() + "”";
    }
    return { toast: "Answered " + doc.id + " (POST /api/answer): the worker resumes." };
  }
  return { render, act };
});
//// approvals.rework
MOCK.block("approvals.rework", () => {
  /* f0580 S4 (f0482): the send-back drawer. It opens from its own button (key r) or from a guess card whose other option was
     picked; it closes on Cancel and on a send, which needs a note (f0482's rework refuses an empty reason). */
  const STAGES = ["idea", "design", "code"];
  let open = false, g = null, stage = "design", note = "", err = "", last = null, tid = "d0331";
  function render() {
    if (!open) return '<div class="pl-strip pl-rw" data-drawer="closed"><button type="button" class="btn warn" data-act="rw-open" data-key="r" data-k="rw-open">' + ic("back") + "Send back <kbd>r</kbd></button>" +
      '<span class="muted">' + (last ? "Sent back to " + esc(last.stage) + (last.g ? " (" + last.g + ")" : "") + ": “" + esc(last.note) + "”" : "Opens the send-back drawer for " + esc(tid) + ".") + "</span></div>";
    return '<div class="rework-drawer pl-drawer" data-drawer="open" data-stage="' + stage + '" role="region" aria-label="Send back"><p class="pl-dh"><strong>Send back (<span class="mono">POST /api/rework</span>) → stage: <span class="mono">' + stage + "</span></strong>" +
      (g ? ' <span class="chip c-back">' + g + "</span>" : "") + "</p>" +
      '<fieldset class="pl-stages"><legend>Back to</legend>' + STAGES.map(s => '<label><input type="radio" name="rw-stage" value="' + s + '" data-k="rw-stage-' + s + '"' + (s === stage ? " checked" : "") + "> " + s + "</label>").join("") + "</fieldset>" +
      '<textarea name="rw-note" data-k="rw-note" rows="2" placeholder="A note for the worker">' + esc(note) + "</textarea>" +
      '<p class="pl-err" role="alert" data-region="rw-err">' + esc(err) + "</p>" +
      '<div class="pl-row"><button type="button" class="btn sm ghost" data-act="rw-cancel" data-k="rw-cancel">Cancel</button><button type="button" class="btn sm warn" data-act="rw-send" data-k="rw-send">Send back to worker</button></div></div>';
  }
  function act(name, d) {
    if (name === "rw-open") { open = !open; err = ""; return null; }
    if (name === "rw-cancel") { open = false; err = ""; return null; }
    if (name === "input" && d.name === "rw-stage" && STAGES.includes(d.value)) { stage = d.value; return null; }
    if (name === "input" && d.name === "rw-note") { note = d.value; if (err && note.trim()) err = ""; return null; }
    if (name === "rw-send") {
      if (!note.trim()) { err = "Write a note for the worker before sending it back."; return null; }
      last = { g, stage, note: note.trim() }; open = false; err = ""; note = "";
      const eff = { toast: "Sent " + tid + " back to " + stage + (g ? " on " + g : "") + " (POST /api/rework): the worker picks up your note." };
      if (g) eff.tell = [{ name: "ruled", data: { g, state: "sent back" } }];
      return eff;
    }
    return null;
  }
  function hear(name, d) {
    if (name === "guess-pick") { g = d.g; if (d.tid) tid = d.tid; return open; }
    if (name === "rework-open") { g = d.g; if (d.tid) tid = d.tid; open = true; note = "Switch " + d.g + " to: " + d.opt; err = ""; return true; }
    return false;
  }
  return { render, act, hear };
});
//// approvals.idea
MOCK.block("approvals.idea", () => {
  /* f0580 S5 (f0482): the New Idea dialog: "+ New idea" (key i) opens it, Cancel closes it, and a queued idea needs a title. */
  const KINDS = ["feature", "defect", "chore"], PROJECTS = ["z-nile", "pickman", "arcade", "portal", "snake", "invaders", "asteroids"];
  let f = { kind: "feature", project: "z-nile", title: "", notes: "" }, err = "", next = 601, last = null;
  const opt = (v, cur) => '<option value="' + v + '"' + (v === cur ? " selected" : "") + ">" + v + "</option>";
  const dialog = () => '<form class="pl-idea" data-form="idea"><h2>Capture a New Idea</h2><p class="muted">Write the idea in a sentence; <span class="mono">zn work</span> picks it up.</p>' +
    '<div class="pl-row"><label>Kind <select name="idea-kind" data-k="idea-kind">' + KINDS.map(k => opt(k, f.kind)).join("") + '</select></label><label>Project <select name="idea-project" data-k="idea-project">' + PROJECTS.map(p => opt(p, f.project)).join("") + "</select></label></div>" +
    '<input type="text" name="idea-title" data-k="idea-title" data-autofocus="1" placeholder="The idea in one sentence" value="' + esc(f.title) + '">' +
    '<textarea name="idea-notes" data-k="idea-notes" rows="3" placeholder="Optional details or constraints">' + esc(f.notes) + "</textarea>" +
    '<p class="pl-err" role="alert" data-region="idea-err">' + esc(err) + "</p>" +
    '<div class="pl-row"><button type="button" class="btn ghost" data-act="close" data-k="idea-cancel">Cancel</button><button type="submit" class="btn primary" data-k="idea-submit">Queue Idea for zn work →</button></div></form>';
  function render() {
    return '<div class="pl-strip"><button type="button" class="btn primary" data-act="idea-open" data-key="i" data-k="idea-open">' + ic("plus") + "New idea <kbd>i</kbd></button>" +
      '<span class="muted" data-last-idea="' + (last ? last.id : "") + '">' + (last ? "Last captured: " + last.id + " " + esc(last.title) + " (" + last.kind + ", " + last.project + ")" : "Capture an idea without leaving Approvals.") + "</span></div>";
  }
  function act(name, d) {
    if (name === "idea-open") { f = { kind: "feature", project: "z-nile", title: "", notes: "" }; err = ""; return { modal: dialog() }; }
    if (name === "close") { err = ""; return { close: true }; }
    if (name === "input") {
      if (d.name === "idea-title") { f.title = d.value; if (err && d.value.trim()) err = ""; return { modal: dialog() }; }
      if (d.name === "idea-notes") { f.notes = d.value; return null; }
      if (d.name === "idea-kind" && KINDS.includes(d.value)) { f.kind = d.value; return { modal: dialog() }; }
      if (d.name === "idea-project" && PROJECTS.includes(d.value)) { f.project = d.value; return { modal: dialog() }; }
      return null;
    }
    if (name === "submit" && d.form === "idea") {
      if (d["idea-title"] != null) f.title = d["idea-title"];
      if (!f.title.trim()) { err = "Give the idea a title before queueing it."; return { modal: dialog() }; }
      const id = (f.kind === "defect" ? "d" : f.kind === "chore" ? "c" : "f") + "0" + next++;
      last = { id, title: f.title.trim(), kind: f.kind, project: f.project };
      return { close: true, toast: "Captured " + id + " “" + last.title + "” in " + f.project + " (POST /api/ideas): zn work picks it up." };
    }
    return null;
  }
  return { render, act };
});
//// approvals.explainer
MOCK.block("approvals.explainer", () => {
  /* f0580 S6 (f0562): the explainer card, its parts in the order idea, before, changes, after, choices. A mockup control shows
     what an invalid explainer looks like (f0562 renders that state with its problems and ./zn explain). */
  let invalid = false;
  const svg = (label, boxes) => '<svg class="pl-svg" role="img" aria-label="' + esc(label) + '" viewBox="0 0 320 90">' + boxes.map((b, i) => '<rect x="' + (10 + i * 105) + '" y="25" width="92" height="40" rx="8"></rect><text x="' + (56 + i * 105) + '" y="50" text-anchor="middle">' + esc(b) + "</text>").join("") +
    boxes.slice(1).map((_, i) => '<line x1="' + (102 + i * 105) + '" y1="45" x2="' + (115 + i * 105) + '" y2="45"></line>').join("") + "</svg>";
  function render() {
    const tog = '<button type="button" class="btn sm ghost" data-act="ex-state" data-k="ex-state" aria-pressed="' + invalid + '">' + (invalid ? "Show the valid explainer" : "Mockup: show an invalid explainer") + "</button>";
    if (invalid) return '<section class="ap-sec ap-explainer pl-exp" data-explainer-state="invalid" aria-label="Explainer"><h3>Explainer <span class="chip c-back">Explainer invalid</span></h3><ul><li>the after diagram has a &lt;script&gt; element</li><li>choice 2 has no cons</li></ul><p>Fix it with <code>./zn explain d0331</code>, then reload.</p>' + tog + "</section>";
    return '<section class="ap-sec ap-explainer pl-exp" data-explainer-state="valid" aria-label="Explainer"><h3>What this ticket does, explained</h3>' +
      '<div data-explainer-part="idea"><h4>Idea</h4><p>A worker that stops talking keeps its ticket until you end its session, so no two workers ever write over each other.</p></div>' +
      '<div data-explainer-part="before"><h4>Before</h4>' + svg("Before: a silent worker blocks its ticket unseen", ["worker", "ticket", "board"]) + "</div>" +
      '<div data-explainer-part="changes"><h4>What changes</h4><ul class="exp-changes"><li><span class="mono">z-nile/go/internal/live</span>: a claim records when its worker last spoke</li><li><span class="mono">z-nile/app/live.js</span>: Workers shows a silent worker with an End session button</li></ul></div>' +
      '<div data-explainer-part="after"><h4>After</h4>' + svg("After: the board says the worker is silent and offers End session", ["worker", "silent 25m", "End session"]) + "</div>" +
      '<div data-explainer-part="choices"><h4>Choices</h4><div class="exp-choice"><h5>Keep the ticket until you end the session (chosen)</h5><ul class="exp-pros"><li>work is never done twice</li></ul><ul class="exp-cons"><li>a stuck session waits for you</li></ul></div>' +
      '<div class="exp-choice"><h5>Free the ticket after 5 silent minutes</h5><ul class="exp-pros"><li>a stuck ticket moves on</li></ul><ul class="exp-cons"><li>a slow worker can write over the new one</li></ul></div></div>' + tog + "</section>";
  }
  function act(name) { if (name === "ex-state") invalid = !invalid; return null; }
  return { render, act };
});
//// approvals.staged
MOCK.block("approvals.staged", () => {
  /* f0580 S7 (f0562): the staged banner of a raft whose merge rehearsal passed; "Approve & land" approves its last waiting
     ticket and lands the raft, with f0562's own words. */
  let landed = false;
  function render() {
    if (landed) return '<div class="staged-banner pl-staged is-landed" data-staged-state="landed" role="status"><span class="chip c-ok">' + ic("check") + "Landed</span> Approved d0331 and landed R0093 onto origin/main.</div>";
    return '<div class="staged-banner pl-staged is-ready" data-staged-state="staged"><span class="chip c-ok">Staged · auto-lands on final approval</span>' +
      '<dl class="pl-meta"><dt>main</dt><dd class="mono">a1b2c3d</dd><dt>tree</dt><dd class="mono">9f8e7d6</dd><dt>gate</dt><dd>passed</dd><dt>when</dt><dd>14:05</dd></dl>' +
      "<p>R0093's merge rehearsal passed on main a1b2c3d; d0331 is its last waiting ticket.</p>" +
      '<button type="button" class="btn primary" data-act="land" data-k="land">' + ic("check") + "Approve &amp; land</button></div>";
  }
  function act(name) {
    if (name !== "land" || landed) return null;
    landed = true;
    return { toast: "Approved d0331 and landed R0093 onto origin/main (POST /api/approve)." };
  }
  return { render, act };
});
//// approvals.diff
MOCK.block("approvals.diff", () => {
  /* f0580 S8 (f0565, no design yet: provisional): what changed in a ticket's contract since its approval, in Approvals and in
     the item reader. Only the changes, or the whole contract with the changes marked. */
  const $w = world();
  const s = $w.wsState;
  let whole = false;
  const SECS = [
    ["Solution", [["=", "A silent worker keeps its ticket until you end its session."], ["-", "The ticket is freed after 5 silent minutes."], ["+", "The board shows how long the worker has been silent."]]],
    ["Acceptance criteria", [["=", "AC1: a claim records when its worker last spoke."], ["+", "AC4: End session frees the ticket at once."]]],
  ];
  function render(ctx) {
    const r = ctx.route || {}, reader = r.kind === "reader", id = reader ? r.id : "d0331";
    if (reader && !$w.wsDoc(s, id)) return '<section class="pl-diff" data-diff-of="' + esc(id) + '"><h3>Changed since approval</h3><p>There is no ticket or raft ' + esc(id) + " in this mockup.</p></section>";
    if (reader && r.view === "raftlist") return '<section class="pl-diff" data-diff-of="' + esc(id) + '"><h3>Changed since approval</h3><p>A raft has no approval of its own: open one of its tickets to see what changed.</p></section>';
    const seg = (v, label) => '<button type="button" class="segb" data-act="diff-mode" data-v="' + v + '" data-k="diff-' + v + '" aria-pressed="' + ((v === "whole") === whole) + '">' + label + "</button>";
    return '<section class="pl-diff" data-diff-of="' + esc(id) + '" data-diff-mode="' + (whole ? "whole" : "changes") + '"><h3>Changed since approval</h3><p class="pl-sub">' + esc(id) + ": since your approval on 2026-12-08 (contract <span class=\"mono\">sha256 7c41…</span>)</p>" +
      '<div class="seg" role="group" aria-label="Show">' + seg("changes", "Only what changed") + seg("whole", "Whole contract") + "</div>" +
      SECS.map(([h, ls]) => '<div class="pl-dsec" data-diff-sec="' + esc(h) + '"><h4>' + esc(h) + "</h4>" + ls.filter(l => whole || l[0] !== "=").map(l => l[0] === "+" ? '<p class="pl-dl add"><ins>+ ' + esc(l[1]) + "</ins></p>" : l[0] === "-" ? '<p class="pl-dl del"><del>− ' + esc(l[1]) + "</del></p>" : '<p class="pl-dl same">' + esc(l[1]) + "</p>").join("") + "</div>").join("") + "</section>";
  }
  function act(name, d) { if (name === "diff-mode" && (d.v === "whole" || d.v === "changes")) whole = d.v === "whole"; return null; }
  return { render, act, hear: (name, d) => name === "rafted" && $w.wsApply(s, d) };
});
//// approvals.rulings
MOCK.block("approvals.rulings", () => {
  /* f0580 S9 (f0564, no design yet: provisional): a ruling dropdown on each "Open to the human" bullet. The options are the
     bullet's own lettered options, the author's answer, or the owner's own words; Record ruling writes the Ruled line. */
  const BUL = [
    { k: "F2", text: "design-review-001 F2: a silent worker's ticket is freed only when you end the session. Answer: kept; a slow test looks silent. Decision: how long may a worker be silent?", opts: ["(a) until you end the session", "(b) 15 minutes", "(c) 5 minutes"] },
    { k: "F1", text: "design-review-002 F1: keeping every event grows the history by 200 MB a year. Answer: refuted; 90 days in full, then daily totals. Decision: keep every event, or accept the answer?", opts: ["(a) keep every event"] },
  ];
  const ch = {}, words = {}, ruled = {}, err = {};
  const val = b => (ch[b.k] === "answer" ? "Accept the author's answer" : ch[b.k] === "other" ? (words[b.k] || "").trim() : ch[b.k] || "");
  function render() {
    return '<div class="pl-rules"><h3>Open to the human</h3><ul>' + BUL.map(b => {
      const r = ruled[b.k];
      return '<li class="pl-rule" data-open-bullet="' + b.k + '"><p>' + esc(b.text) + "</p>" + (r ? '<p class="pl-ruled" data-ruled="' + b.k + '">Ruled (user, 2026-12-10): ' + esc(r) + "</p>" :
        '<label>Ruling <select name="rule-' + b.k + '" data-rule="' + b.k + '" data-k="rule-' + b.k + '"><option value="">Choose a ruling…</option>' + b.opts.map(o => '<option value="' + esc(o) + '"' + (ch[b.k] === o ? " selected" : "") + ">" + esc(o) + "</option>").join("") +
        '<option value="answer"' + (ch[b.k] === "answer" ? " selected" : "") + ">Accept the author's answer</option><option value=\"other\"" + (ch[b.k] === "other" ? " selected" : "") + ">Something else (write it)</option></select></label>" +
        (ch[b.k] === "other" ? '<input type="text" name="rule-text-' + b.k + '" data-rule-text="' + b.k + '" data-k="rule-text-' + b.k + '" placeholder="Your ruling in your words" value="' + esc(words[b.k] || "") + '">' : "") +
        '<p class="pl-rule-val" data-region="rule-' + b.k + '">' + (val(b) ? "Ruling to record: " + esc(val(b)) : "No ruling chosen yet.") + "</p>" +
        '<p class="pl-err" role="alert">' + esc(err[b.k] || "") + '</p><button type="button" class="btn sm primary" data-act="rule-record" data-b="' + b.k + '" data-k="rule-rec-' + b.k + '">Record ruling</button>') + "</li>";
    }).join("") + "</ul></div>";
  }
  function act(name, d) {
    if (name === "input") {
      const b = BUL.find(x => x.k === (d.rule || d.ruleText)); if (!b || ruled[b.k]) return null;
      if (d.rule) ch[b.k] = d.value; else words[b.k] = d.value;
      err[b.k] = "";
      return null;
    }
    if (name === "rule-record") {
      const b = BUL.find(x => x.k === d.b); if (!b || ruled[b.k]) return null;
      if (!val(b)) { err[b.k] = ch[b.k] === "other" ? "Write your ruling first." : "Choose a ruling first."; return null; }
      ruled[b.k] = val(b); err[b.k] = "";
      return { toast: "Recorded the ruling on " + b.k + " (POST /api/rule)." };
    }
    return null;
  }
  return { render, act };
});
//// ticket.triage
MOCK.block("ticket.triage", () => {
  /* f0580 S10 (f0564, no design yet: provisional): triage of a backlog ticket on its page: risk, tributary, depends_on and
     fixes, and close as won't do with a one-line reason. Each ticket's made-up values are this block's own. */
  const RISKS = ["easy", "normal", "risky"], TRIBS = ["board-and-provenance", "approval-and-escalation", "delivery-and-landing", "worker", "game-feel"];
  const T = {};
  const of = id => T[id] || (T[id] = { risk: "normal", trib: "board-and-provenance", deps: "", fixes: "", reason: "", closed: "", err: "", saved: "" });
  const ids = s => s.split(/[\s,]+/).filter(Boolean);
  const bad = (s, re) => ids(s).filter(x => !re.test(x));
  const opt = (v, cur) => '<option value="' + v + '"' + (v === cur ? " selected" : "") + ">" + v + "</option>";
  function now(t) {
    const b = bad(t.deps, /^[fdc]\d{4}$/).concat(bad(t.fixes, /^([fdc]\d{4}|R\d{4})$/));
    return "<dl class=\"pl-tr-now\" data-region=\"tr-now\"><dt>risk</dt><dd>" + t.risk + "</dd><dt>tributary</dt><dd>" + esc(t.trib) + "</dd><dt>depends_on</dt><dd>[" + esc(ids(t.deps).join(", ")) + "]</dd><dt>fixes</dt><dd>[" + esc(ids(t.fixes).join(", ")) + "]</dd></dl>" +
      (b.length ? '<p class="pl-err" role="alert" data-region="tr-bad">Not an id: ' + esc(b.join(", ")) + "</p>" : '<p class="pl-err" role="alert" data-region="tr-bad"></p>');
  }
  function render(ctx) {
    const id = (ctx.route && ctx.route.id) || "f0578";
    if (!/^[fdc]\d{4}$/.test(id)) return '<section class="pl-triage" data-triage="' + esc(id) + '"><h3>Triage</h3><p>There is no ticket ' + esc(id) + " to triage: a ticket id is f, d or c and four digits.</p></section>";
    const t = of(id);
    if (t.closed) return '<section class="pl-triage" data-triage="' + esc(id) + '" data-closed="1"><h3>Triage ' + esc(id) + '</h3><p class="pl-done">Closed (won\'t do): ' + esc(t.closed) + "</p></section>";
    return '<section class="pl-triage" data-triage="' + esc(id) + '"><h3>Triage ' + esc(id) + "</h3>" +
      '<div class="pl-row"><label>Risk <select name="tr-risk" data-k="tr-risk">' + RISKS.map(r => opt(r, t.risk)).join("") + '</select></label><label>Tributary <select name="tr-trib" data-k="tr-trib">' + TRIBS.map(r => opt(r, t.trib)).join("") + "</select></label></div>" +
      '<div class="pl-row"><label>depends_on <input type="text" name="tr-deps" data-k="tr-deps" placeholder="f0578, c0582" value="' + esc(t.deps) + '"></label><label>fixes <input type="text" name="tr-fixes" data-k="tr-fixes" placeholder="f0437" value="' + esc(t.fixes) + '"></label></div>' +
      now(t) + '<button type="button" class="btn sm primary" data-act="tr-save" data-k="tr-save">Save triage</button><p class="muted" role="status">' + esc(t.saved) + "</p>" +
      '<div class="pl-row"><label>Reason <input type="text" name="tr-reason" data-k="tr-reason" placeholder="One line: why it will not be done" value="' + esc(t.reason) + '"></label><button type="button" class="btn sm warn" data-act="tr-close" data-k="tr-close">Close as won\'t do</button></div>' +
      '<p class="pl-err" role="alert" data-region="tr-err">' + esc(t.err) + "</p></section>";
  }
  function act(name, d, ctx) {
    const id = (ctx.route && ctx.route.id) || "f0578";
    if (!/^[fdc]\d{4}$/.test(id)) return null;
    const t = of(id);
    if (t.closed) return null;
    if (name === "input") {
      const k = { "tr-risk": "risk", "tr-trib": "trib", "tr-deps": "deps", "tr-fixes": "fixes", "tr-reason": "reason" }[d.name];
      if (!k || (k === "risk" && !RISKS.includes(d.value)) || (k === "trib" && !TRIBS.includes(d.value))) return null;
      t[k] = d.value; if (k === "reason" && d.value.trim()) t.err = "";
      return null;
    }
    if (name === "tr-save") {
      const b = bad(t.deps, /^[fdc]\d{4}$/).concat(bad(t.fixes, /^([fdc]\d{4}|R\d{4})$/));
      if (b.length) { t.err = "Fix the ids first: " + b.join(", "); return null; }
      t.err = ""; t.saved = "Saved: risk " + t.risk + ", tributary " + t.trib + ", depends_on [" + ids(t.deps).join(", ") + "], fixes [" + ids(t.fixes).join(", ") + "].";
      return { toast: "Triaged " + id + " (POST /api/triage)." };
    }
    if (name === "tr-close") {
      const r = t.reason.trim();
      if (!r || /\n/.test(r)) { t.err = "Give a one-line reason to close it."; return null; }
      t.closed = r; t.err = "";
      return { toast: "Closed " + id + " as won't do (POST /api/triage, ./zn close): " + r };
    }
    return null;
  }
  return { render, act };
});
//// approvals.passkey
MOCK.block("approvals.passkey", () => {
  /* f0580 S11 (f0567, no design yet: provisional): the passkey prompt of a signed-only approval. It completes or is cancelled,
     and says which. */
  let s = "idle";
  function render() {
    const start = '<button type="button" class="btn primary" data-act="pk-start" data-k="pk-start">' + (s === "idle" ? "Approve with passkey" : "Try again") + "</button>";
    if (s === "prompt") return '<div class="pl-pk" data-pk="prompt" role="dialog" aria-label="Passkey"><p><strong>Touch your security key</strong> to sign the approval of d0331.</p><p class="muted">Key: YubiKey 5C (ES256), enrolled with <span class="mono">./zn signer enrol</span>.</p>' +
      '<div class="pl-row"><button type="button" class="btn ghost" data-act="pk-cancel" data-k="pk-cancel">Cancel</button><button type="button" class="btn primary" data-act="pk-touch" data-k="pk-touch">Touch the key (mock)</button></div></div>';
    if (s === "signed") return '<div class="pl-pk" data-pk="signed" role="status"><p class="pl-done">' + ic("check") + "Signed: the approval of d0331 carries your passkey's assertion as well as the owner link. Recorded.</p></div>";
    if (s === "cancelled") return '<div class="pl-pk" data-pk="cancelled" role="status"><p>Cancelled: nothing was signed and no approval was recorded.</p>' + start + "</div>";
    return '<div class="pl-pk" data-pk="idle"><p>Signed-only mode is on: an approval needs your passkey as well as the owner link.</p>' + start + "</div>";
  }
  function act(name) {
    if (name === "pk-start" && (s === "idle" || s === "cancelled")) s = "prompt";
    else if (name === "pk-cancel" && s === "prompt") s = "cancelled";
    else if (name === "pk-touch" && s === "prompt") { s = "signed"; return { toast: "Approved d0331 with your passkey (POST /api/approve with a WebAuthn assertion)." }; }
    return null;
  }
  return { render, act };
});
//// workers.claims
MOCK.block("workers.claims", () => {
  /* f0580 S13 (f0566): silent and expired claims, each with Release claim (a preparing or live claim) or Stop raft (an
     active raft), as f0566 labels them; a release takes the row away. */
  const $w = world();
  const rows = [
    { id: "f0571", kind: "preparing-issue", holder: "grok-4·4410@M5-Max", age: "silent 47 min", why: "its worker stopped sending heartbeats", cls: "wk-claim-silent" },
    { id: "R0270", kind: "active-raft", holder: "claude-66554@M5-Max", age: "claim expired 3 h ago", why: "the raft's worker is lost", cls: "wk-claim-expired" },
    { id: "d0588", kind: "live-silent", holder: "local-9913@M5-Max", age: "silent 12 min", why: "a live claim with no heartbeat", cls: "wk-claim-silent" },
    { id: "f0569", kind: "preparing-issue", holder: "nobody (orphaned)", age: "claimed 2 d ago", why: "no worker holds it", cls: "wk-claim-orphaned" },
  ];
  let msg = "";
  const label = r => (r.kind === "active-raft" ? "Stop raft" : "Release claim");
  function render() {
    return '<section class="pl-claims" data-claims-part="stale"><h3>Silent &amp; expired claims</h3>' + (rows.length ? '<ul class="pl-list">' + rows.map(r =>
      '<li class="' + r.cls + '" data-claim-id="' + r.id + '"><span class="mono">' + r.id + '</span> <span class="chip">' + r.kind + "</span> " + esc(r.holder) + " · " + esc(r.age) + ' <span class="muted">' + esc(r.why) + "</span> " +
      $w.talkBtn($w.ref(r.id[0] === "R" ? "raft" : "ticket", r.id)) +
      '<button type="button" class="btn sm warn wk-release-btn" data-act="release" data-claim-id="' + r.id + '" data-claim-kind="' + r.kind + '" data-k="rel-' + r.id + '">' + label(r) + "</button></li>").join("") + "</ul>" : "<p>No silent or expired claims.</p>") +
      '<p role="status" class="muted">' + esc(msg) + "</p></section>";
  }
  function act(name, d) {
    if (name !== "release") return null;
    const i = rows.findIndex(r => r.id === d.claimId); if (i < 0) return null;
    const r = rows.splice(i, 1)[0];
    msg = r.kind === "active-raft" ? "Stopped " + r.id + " back to the backlog." : "Released the " + r.kind + " claim on " + r.id + ".";
    return { toast: msg + " (POST /api/claims/release)" };
  }
  return { render, act };
});
//// workers.spawn
MOCK.block("workers.spawn", () => {
  /* f0580 S14 (f0566): Launch background worker, in the Workers toolbar; the new worker shows as launching in the queue. */
  let n = 0, msg = "";
  function render() { return '<div class="pl-spawn"><button type="button" class="btn wk-action-btn" data-act="spawn" data-k="spawn">' + ic("robot") + 'Launch background worker</button><span role="status" class="muted">' + esc(msg) + "</span></div>"; }
  function act(name) {
    if (name !== "spawn") return null;
    n += 1; msg = "Launched detached background ./zn work worker.";
    return { toast: msg + " (POST /api/workers/spawn)", tell: [{ name: "spawned", data: { id: "background worker " + n } }] };
  }
  return { render, act };
});
//// stats.explorer
MOCK.block("stats.explorer", () => {
  /* f0580 S15 (f0446): the stats explorer: a measure, what it is divided by, a slice, a time bucket (for the time slice) and a
     range; saved views; a KPI strip, a chart and its table, all from made-up numbers that follow the selectors. No raft is a
     measure or a slice (f0446's ruling). */
  const M = ["list_usd", "tokens_in", "tokens_out", "tokens_cached", "tokens_total", "ai_seconds", "wall_seconds", "gate_seconds", "lines_added", "lines_removed", "lines_changed", "tickets_feature", "tickets_chore", "tickets_defect", "review_rounds", "findings", "guesses", "send_backs", "gate_runs", "landings", "cache_hit_pct", "rework_pct", "cost_per_landed_line", "first_round_finding_share", "unchanged_guess_share", "idea_to_landed_seconds", "stage_seconds", "owner_wait_seconds", "worker_wait_seconds"];
  const DIV = ["none", "hour", "day", "week", "month", "year", "ticket_feature", "ticket_chore", "ticket_defect", "ticket_all", "landed_line"];
  const SL = ["time", "ticket_type", "risk", "tributary", "project", "stage", "model", "alias", "cli", "worker", "pass_kind", "skills_sha", "work_profile"];
  const BU = ["hour", "day", "week", "month", "year"], RA = ["24h", "7d", "30d", "90d", "1y", "all"];
  const VALS = { ticket_type: ["feature", "chore", "defect"], risk: ["easy", "normal", "risky"], tributary: ["board-and-provenance", "worker", "delivery-and-landing", "game-feel"], project: ["z-nile", "pickman", "snake"], stage: ["idea", "design", "code", "review", "land"], model: ["claude-opus", "gpt-5", "grok-4"], alias: ["heavy", "light", "xlight"], cli: ["claude", "codex", "agy"], worker: ["claude-66554", "grok-4410", "local-9913"], pass_kind: ["first pass", "rework"], skills_sha: ["3f9c2a1", "7b10e44"], work_profile: ["none", "fast"] };
  let q = { measure: "tokens_total", divide: "none", slice: "time", bucket: "day", range: "30d" }, vname = "", msg = "";
  let views = [{ name: "Cost by model", measure: "list_usd", divide: "none", slice: "model", bucket: "day", range: "30d" }, { name: "Rework by tributary", measure: "rework_pct", divide: "none", slice: "tributary", bucket: "week", range: "90d" }];
  const hash = s => { let h = 2166136261; for (const c of s) h = Math.imul(h ^ c.charCodeAt(0), 16777619) >>> 0; return h; };
  const usd = () => q.measure === "list_usd" || q.measure === "cost_per_landed_line";
  const labels = () => q.slice === "time" ? Array.from({ length: { "24h": 8, "7d": 7, "30d": 10, "90d": 12, "1y": 12, all: 12 }[q.range] }, (_, i) => q.bucket + " " + (i + 1)) : VALS[q.slice];
  const rows = () => labels().map(l => { const h = hash([q.measure, q.slice, q.bucket, q.range, l].join("|")), base = 20 + (h % 980), div = q.divide === "none" ? 1 : 1 + (hash(q.divide) % 9), v = base / div, rw = (h >>> 10) % 40; return { l, v, fp: Math.round(100 - rw), rf: Math.round(rw * 0.5), sb: Math.round(rw * 0.3), df: rw - Math.round(rw * 0.5) - Math.round(rw * 0.3), cache: 40 + ((h >>> 16) % 55) }; });
  const fmt = v => (usd() ? "$" + v.toFixed(2) : v >= 100 ? String(Math.round(v)) : v.toFixed(1));
  const sel = (id, list, cur) => '<label>' + id.replace("st-", "") + ' <select id="' + id + '" name="' + id + '" data-k="' + id + '">' + list.map(v => '<option value="' + v + '"' + (v === cur ? " selected" : "") + ">" + v + "</option>").join("") + "</select></label>";
  function chart(rs) {
    const max = Math.max(...rs.map(r => r.v)), w = 600 / rs.length;
    return '<svg class="pl-chart" role="img" viewBox="0 0 640 220" data-chart="' + esc([q.measure, q.divide, q.slice, q.bucket, q.range].join("|")) + '" aria-label="' + esc(q.measure + " by " + q.slice + (usd() ? " (list price)" : "")) + '">' +
      rs.map((r, i) => { const h = 180 * r.v / max, x = 30 + i * w, fh = h * r.fp / 100; return '<g data-bar="' + esc(r.l) + '"><rect class="pl-b fp" x="' + x.toFixed(1) + '" y="' + (200 - fh).toFixed(1) + '" width="' + (w * 0.7).toFixed(1) + '" height="' + fh.toFixed(1) + '"></rect><rect class="pl-b rw" x="' + x.toFixed(1) + '" y="' + (200 - h).toFixed(1) + '" width="' + (w * 0.7).toFixed(1) + '" height="' + (h - fh).toFixed(1) + '"></rect><text x="' + (x + w * 0.35).toFixed(1) + '" y="' + (196 - h).toFixed(1) + '" text-anchor="middle">' + esc(fmt(r.v)) + "</text></g>"; }).join("") + "</svg>";
  }
  function render() {
    const rs = rows(), tot = rs.reduce((a, r) => a + r.v, 0), rw = Math.round(rs.reduce((a, r) => a + 100 - r.fp, 0) / rs.length);
    return '<section class="pl-stx" data-explorer><h2>Explore the stats</h2>' +
      '<div class="pl-row pl-controls">' + sel("st-measure", M, q.measure) + sel("st-divide", DIV, q.divide) + sel("st-slice", SL, q.slice) + (q.slice === "time" ? sel("st-bucket", BU, q.bucket) : "") + sel("st-range", RA, q.range) + "</div>" +
      '<div class="pl-row pl-views" role="group" aria-label="Saved views">' + views.map(v => '<span class="pl-chip"><button type="button" class="segb" data-act="st-load" data-st-load="' + esc(v.name) + '" data-k="stl-' + esc(v.name) + '">' + esc(v.name) + '</button><button type="button" class="icon-btn" data-act="st-del" data-st-del="' + esc(v.name) + '" data-k="std-' + esc(v.name) + '" aria-label="Delete the view ' + esc(v.name) + '">' + ic("x") + "</button></span>").join("") +
      '<input type="text" id="st-view-name" name="st-view-name" data-k="st-view-name" placeholder="Name this view" value="' + esc(vname) + '"><button type="button" class="btn sm" id="st-view-save" data-act="st-save" data-k="st-save">Save</button><span role="status" class="muted">' + esc(msg) + "</span></div>" +
      '<div class="pl-kpis" data-kpis="' + esc(q.measure) + '"><div><span>' + esc(q.measure) + (usd() ? " (list price)" : "") + "</span><strong>" + esc(fmt(tot)) + "</strong></div><div><span>Cache hit %</span><strong>" + Math.round(rs.reduce((a, r) => a + r.cache, 0) / rs.length) + "%</strong></div><div><span>Rework %</span><strong>" + rw + "%</strong><small>Review findings, Send-backs, Defects apart and summed</small></div><div><span>Cost / landed line (list price)</span><strong>$0.0" + (hash(q.range) % 9 + 1) + "</strong></div><div><span>Idea → Landed</span><strong>" + (2 + hash(q.range + "i") % 5) + " d</strong></div><div><span>Owner wait vs Worker wait</span><strong>" + (10 + hash(q.range + "o") % 30) + "% / " + (20 + hash(q.range + "w") % 30) + "%</strong></div><div><span>1st-round findings %</span><strong>" + (50 + hash(q.range + "f") % 40) + "%</strong></div><div><span>Unchanged guesses %</span><strong>" + (60 + hash(q.range + "g") % 35) + "%</strong></div></div>" +
      chart(rs) +
      '<table class="tk pl-sttab"><thead><tr><th>Slice</th><th>Value</th><th>First pass</th><th>Review finding</th><th>Send-back</th><th>Defect</th><th>Rework total</th><th>Rework %</th><th>Cache hit %</th></tr></thead><tbody>' +
      rs.map(r => '<tr data-slice-row="' + esc(r.l) + '"><td>' + esc(r.l) + "</td><td>" + esc(fmt(r.v)) + "</td><td>" + r.fp + "</td><td>" + r.rf + "</td><td>" + r.sb + "</td><td>" + r.df + "</td><td>" + (r.rf + r.sb + r.df) + "</td><td>" + (100 - r.fp) + "%</td><td>" + r.cache + "%</td></tr>").join("") + "</tbody></table></section>";
  }
  function act(name, d) {
    if (name === "input") {
      const k = { "st-measure": ["measure", M], "st-divide": ["divide", DIV], "st-slice": ["slice", SL], "st-bucket": ["bucket", BU], "st-range": ["range", RA] }[d.name];
      if (k) { if (k[1].includes(d.value)) q = Object.assign({}, q, { [k[0]]: d.value }); return null; }
      if (d.name === "st-view-name") { vname = d.value; return null; }
      return null;
    }
    if (name === "st-save") {
      if (d["st-view-name"] != null) vname = d["st-view-name"];
      const n = vname.trim();
      if (!n) { msg = "Name the view before saving it."; return null; }
      views = views.filter(v => v.name !== n).concat([Object.assign({ name: n }, q)]); vname = ""; msg = "Saved the view " + n + ".";
      return { toast: "Saved the view " + n + " (POST /api/stats/views)." };
    }
    if (name === "st-load") { const v = views.find(x => x.name === d.stLoad); if (v) { q = { measure: v.measure, divide: v.divide, slice: v.slice, bucket: v.bucket, range: v.range }; msg = "Showing " + v.name + "."; } return null; }
    if (name === "st-del") { const n = views.length; views = views.filter(v => v.name !== d.stDel); if (views.length < n) { msg = "Deleted the view " + d.stDel + "."; return { toast: msg + " (POST /api/stats/views)" }; } return null; }
    return null;
  }
  return { render, act };
});
//// ideas.attach
MOCK.block("ideas.attach", () => {
  /* f0580 S17 (f0438, no design yet: provisional): attachments of an idea. A file dropped on the area or pasted into it (the
     shell reads it) is accepted when it is a PNG, JPEG, GIF or WebP picture, a Markdown file or an HTML mockup, and previewed:
     the picture inline, the Markdown rendered, the mockup in a sandbox with no scripts. Three samples show each without a file. */
  const SAMPLE = {
    image: { name: "sketch.png", type: "image/png", size: "68", url: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII=" },
    md: { name: "notes.md", type: "text/markdown", size: "96", text: "# Why\n\nThe board should say **who** holds a ticket.\n\n- silent workers\n- expired claims" },
    html: { name: "mockup.html", type: "text/html", size: "120", text: "<h1>Board</h1><p>Held by grok</p><script>alert(1)<\/script>" },
  };
  const files = []; let err = "";
  const kindOf = f => (/\.(png|jpe?g|gif|webp)$/i.test(f.name) && (!f.type || /^image\/(png|jpeg|gif|webp)$/.test(f.type)) ? "image" : /\.md$/i.test(f.name) ? "md" : /\.html?$/i.test(f.name) ? "html" : null);
  const md = t => String(t).split(/\n{2,}/).map(p => /^#{1,3} /.test(p) ? "<h4>" + esc(p.replace(/^#+ /, "")) + "</h4>" : /^- /m.test(p) ? "<ul>" + p.split("\n").map(l => "<li>" + esc(l.replace(/^- /, "")) + "</li>").join("") + "</ul>" : "<p>" + esc(p).replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>") + "</p>").join("");
  const prev = f => f.kind === "image" ? '<img class="pl-att-img" src="' + esc(f.url) + '" alt="' + esc(f.name) + '">' : f.kind === "md" ? '<div class="pl-md">' + md(f.text) + "</div>" :
    '<iframe class="pl-att-frame" sandbox="" referrerpolicy="no-referrer" title="Mockup preview: ' + esc(f.name) + '" srcdoc="' + esc(f.text) + '"></iframe>';
  function render(ctx) {
    const id = (ctx.route && ctx.route.view === "ideas" && ctx.route.id) || "a new idea";
    return '<section class="pl-attach"><h3>Attachments</h3><p class="pl-sub">For ' + esc(id) + ": drop a file here or paste one, or try a sample.</p>" +
      '<div class="pl-drop" data-files="attach" tabindex="0" role="button" data-k="att-drop" aria-label="Drop or paste a picture, a Markdown file or an HTML mockup">Drop a file here, or click here and paste. Accepted: PNG, JPEG, GIF, WebP, .md, .html</div>' +
      '<div class="pl-row"><button type="button" class="btn sm" data-act="att-sample" data-v="image" data-k="att-s-image">Sample picture</button><button type="button" class="btn sm" data-act="att-sample" data-v="md" data-k="att-s-md">Sample Markdown</button><button type="button" class="btn sm" data-act="att-sample" data-v="html" data-k="att-s-html">Sample mockup</button></div>' +
      '<p class="pl-err" role="alert">' + esc(err) + "</p>" +
      files.map(f => '<figure class="pl-att" data-att="' + esc(f.name) + '" data-kind="' + f.kind + '"><figcaption><span class="mono">' + esc(f.name) + "</span> · " + esc(f.size) + " bytes</figcaption>" + prev(f) + "</figure>").join("") + "</section>";
  }
  function take(f) {
    if (f.big === "true") { err = "Not attached: " + f.name + " is larger than 2 MB."; return null; }
    const kind = kindOf(f);
    if (!kind) { err = "Not attached: " + f.name + ". Attach a PNG, JPEG, GIF or WebP picture, a Markdown file (.md) or an HTML mockup (.html); bring other text documents in with zn import."; return null; }
    if (kind === "image" && !/^(data:image\/(png|jpeg|gif|webp);|blob:)/.test(f.url || "")) { err = "Not attached: " + f.name + " could not be read."; return null; }
    err = ""; files.push({ name: f.name, size: f.size || "0", kind, url: f.url || "", text: f.text || "" });
    return { toast: "Attached " + f.name + " (POST /api/ideas/attach)." };
  }
  function act(name, d) {
    if (name === "file") return take(d);
    if (name === "att-sample" && SAMPLE[d.v]) return take(SAMPLE[d.v]);
    return null;
  }
  return { render, act };
});
