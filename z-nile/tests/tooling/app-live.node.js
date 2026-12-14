"use strict";
// f0437: runs z-nile/app/live.js against a stub page. Called by app-cli.spec.luau: node app-live.node.js <z-nile/app folder> [<repository root>] (the root defaults to ZN_REPO_ROOT, else the folder above holding .trackers).
// Exits 0 when every case holds; prints the failing case and exits 1 otherwise.
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dir = process.argv[2];
const code = fs.readFileSync(path.join(dir, "live.js"), "utf8");
const page = fs.readFileSync(path.join(dir, "index.html"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
if (!escLine) { console.error("index.html no longer defines esc the way live.js expects"); process.exit(1); }

let failed = 0;
function check(name, ok, detail) { if (!ok) { failed++; console.error("FAIL " + name + (detail ? ": " + detail : "")); } }

// a sandbox that looks enough like the mockup's page
function sandbox(protocol, drop) {
  const els = {}, calls = { fetch: [], es: [], intervals: 0 };
  const box = {
    location: { protocol, hash: "" },
    parseRoute() { return { view: "approvals", kind: null, id: null }; }, applyRoute() { box.routed = true; },
    console: { error() {} },
    st: { view: "workers", route: {} }, sim: { sel: "x" }, NAV: [["workers", "robot", "Workers"], ["approvals", "inbox", "Approvals"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc: eval(escLine[1]), mono: s => '<span class="mono">' + box.esc(s) + "</span>", ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => Math.floor(ms / 1000) + " s", ptTime: ms => "00:00:00", pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: () => ({ scrollTop: 0, innerHTML: "" }), $$: () => [], withFocus: f => f(), ensurePage() {}, renderDetail() {}, updateLive() {},
    queue: () => ({}), queueHtml: () => '<aside><h2 id="qph">Queue</h2></aside>',
    renderWorkers() { box.simulated = true; }, renderView() { box.viewSimulated = true; }, liveText: () => ["sim", "0"],
    fetch(u) { calls.fetch.push(u); return new Promise(() => {}); },
    EventSource: function (u) { calls.es.push(u); this.readyState = 1; },
    setInterval() { calls.intervals++; }, setTimeout() {}, addEventListener() {},
    document: {
      body: { appendChild(e) { if (e.id) els[e.id] = e; } },
      getElementById: id => els[id] || null,
      createElement: () => ({ dataset: {}, className: "", innerHTML: "", setAttribute() {} }),
      addEventListener() {},
    },
  };
  for (const d of drop || []) delete box[d];
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);
  return { box, calls, els };
}

const HOSTILE = '"><img src=x onerror=1>';
const state = {
  seq: 3, now: 1, claims: [{ unit: HOSTILE, activity: HOSTILE, worker: HOSTILE, since: 5 }],
  workers: [
    { id: "claude-1", cli: "claude", state: "working", mode: "session", started: 1, heard: 2, can: ["code/heavy"], holds: { unit: "c0001", activity: "code", step: HOSTILE, since: 3 } },
    { id: HOSTILE, cli: HOSTILE, state: "idle", mode: HOSTILE, started: 1, heard: 2, can: [HOSTILE], holds: null },
    { id: "lost-1", cli: "grok", state: "lost", mode: "run", started: 1, heard: 2, can: [], holds: { unit: HOSTILE, activity: "code", step: HOSTILE, since: 3 } },
  ],
};

// over http: a real worker renders, hostile strings only escaped, the fetch and the stream start
{
  const { box, calls, els } = sandbox("http:");
  check("http: state is fetched", calls.fetch.length === 1 && calls.fetch[0] === "/api/state", JSON.stringify(calls.fetch));
  check("http: the event stream is opened", calls.es.length === 1 && calls.es[0] === "/api/events");
  box.renderWorkers();
  check("http: renderWorkers is replaced by the live one", box.simulated !== true);
  const R = box.LiveApp.make({ esc: box.esc, mono: box.mono, ic: box.ic, WSTATE: box.WSTATE, fmtDur: box.fmtDur, ptTime: box.ptTime, pl: box.pl, now: () => 10000 });
  const html = R.header(state) + R.body(state, null);
  check("a real worker renders", html.includes("claude-1") && html.includes("c0001") && html.includes("code/heavy") && html.includes("Working"));
  check("hostile strings never become markup", !html.includes("<img"));
  check("hostile strings appear escaped", html.includes("&quot;&gt;&lt;img src=x onerror=1&gt;"));
  const working = R.card(state.workers[0]), lostOne = R.card(state.workers[2]);
  check("a working worker's step is escaped", working.includes("(&quot;&gt;&lt;img") && !working.includes("<img"), working.slice(0, 400));
  check("a lost worker's unit and step are escaped", !lostOne.includes("<img"));
  // f0420: the account label is free text from the environment: shown on the card, and only ever as escaped text
  const labelled = Object.assign({}, state.workers[1], { account: '"><img src=x onerror=2>' });
  const labelHtml = R.card(labelled);
  check("the account label is escaped on the card", labelHtml.includes("&quot;&gt;&lt;img src=x onerror=2&gt;") && !labelHtml.includes("<img"), labelHtml.slice(0, 500));
  check("a worker with no label shows none", !R.card(Object.assign({}, state.workers[1], { account: undefined })).includes("account"));
  check("a good label is shown as the account", R.card(Object.assign({}, state.workers[1], { account: "work-2" })).includes("account work-2"));
  // f0420: a worker the daemon calls lost that holds a claim has a live process: it is shown working and quiet, never lost
  const quietHtml = R.card(Object.assign({}, state.workers[2], { state: "lost", lost_since: 9000 }));
  check("a quiet worker that holds a claim is not shown as lost", quietHtml.includes("quiet since") && !quietHtml.includes("Lost"), quietHtml.slice(0, 500));
  check("no workers says so and names the command", R.body({ workers: [], claims: [] }, null).includes("No workers are registered") && R.body({ workers: [], claims: [] }, null).includes("./zn live register"));
  check("an unreachable daemon names ./zn app", R.body(state, "x").includes("./zn app"));
  const bd = a => R.badge(Object.assign({ on: true, live: true, name: "Workers", err: null, needsStream: true, stream: true }, a));
  check("badge: workers is live", bd({}).text === "Workers: live" && bd({}).cls === "live");
  check("badge: a view with no live renderer is simulated", bd({ live: false, name: "Approvals" }).text === "Approvals: simulated");
  check("badge: from file: a registered view is simulated", bd({ on: false }).text === "Workers: simulated");
  check("badge: a view that needs no stream is live without it", bd({ needsStream: false, stream: false, name: "Themes" }).text === "Themes: live");
  // f0578: Coverage is drawn with the page's own list table and link class, so no link takes the browser's default (visited purple)
  const cov = R.coverage({ surfaces: [{ id: "stats", title: "Stats", where: "rail", route: "#/stats", owner: "f0446" }, { id: "talk", title: "Talk", where: "any item", route: null, owner: null }], live: [], units: null, approvals: null });
  const anchors = Array.from(cov.matchAll(/<a\b[^>]*>/g), m => m[0]);
  const colouredBy = cls => new RegExp("(^|[},\\s])(a)?\\." + cls + "\\{[^}]*\\bcolor:var\\(--").test(page);
  check("coverage: every link carries a page class that sets its colour", anchors.length === 2 && anchors.every(a => { const c = /\sclass="([\w-]+)/.exec(a); return !!c && colouredBy(c[1]); }), anchors.join(" "));
  check("coverage: its table is the page's list table", /<div class="tkw"><table class="tk">/.test(cov) && /<th scope="col">/.test(cov), cov.slice(0, 300));
  // f0578 review F9: an owner id, a unit's state and the index's own failure words are shown as text, never as markup
  const covUnits = { resp: { state: "ok", facts: { version: 1, at: 1, units: [{ id: HOSTILE, kind: "ticket", title: "t", state: HOSTILE }] } } };
  const covH = R.coverage({ surfaces: [{ id: "stats", title: "Stats", where: "rail", route: "#/stats", owner: HOSTILE }], live: [], units: covUnits, approvals: null });
  check("coverage: a hostile owner id and unit state are escaped", !covH.includes("<img") && (covH.split("&lt;img src=x onerror=1&gt;").length - 1) >= 3, covH);
  const covF = R.coverage({ surfaces: [{ id: "stats", title: "Stats", where: "rail", route: "#/stats", owner: "f0446" }], live: [], units: { resp: { state: HOSTILE } }, approvals: null });
  check("coverage: a hostile index state is escaped", !covF.includes("<img") && covF.includes("&lt;img src=x onerror=1&gt;"), covF);
  check("badge: reconnecting says why", bd({ stream: false, why: "too many tabs" }).text.includes("too many tabs"));
  check("badge: unreachable names ./zn app", bd({ err: "HTTP 500" }).text.includes("./zn app"));
  check("the badge element exists and says live or reconnecting", /Workers: live/.test(els.srcbadge.innerHTML));
}

// from file: nothing is fetched, nothing is subscribed, every view says simulated
{
  const { box, calls, els } = sandbox("file:");
  check("file: no fetch", calls.fetch.length === 0);
  check("file: no event stream", calls.es.length === 0);
  check("file: badge says simulated", /Workers: simulated/.test(els.srcbadge.innerHTML), els.srcbadge.innerHTML);
  box.renderWorkers();
  check("file: the simulated renderer still runs", box.simulated === true);
}

// the mockup's function names are missing: the layer says so visibly and starts nothing
for (const gone of ["renderWorkers", "withFocus", "NAV"]) {
  const { calls, els, box } = sandbox("http:", [gone]);
  const t = els.srcbadge && els.srcbadge.innerHTML;
  check("missing " + gone + " is reported in the badge", !!t && t.includes(gone) && t.includes("simulated"), String(t));
  check("missing " + gone + ": nothing is fetched", calls.fetch.length === 0 && calls.es.length === 0);
  check("missing " + gone + ": the result lists it", box.LiveApp.result.missing.some(m => m.startsWith(gone)));
  check("missing " + gone + ": no surface is live", Array.isArray(box.LiveApp.result.surfaces) && box.LiveApp.result.surfaces.length === 0);
}


const esc2 = eval(escLine[1]);
// f0437 step 4: the Approvals view. One ticket at a time in the order the facts give; Approve and Send back only show the
// command the person runs in their own terminal (the page never records anything: it has no POST and no form)
{
  const { box, calls } = sandbox("http:");
  const R = box.LiveApp.make({ esc: box.esc, mono: box.mono, ic: box.ic, WSTATE: box.WSTATE, fmtDur: box.fmtDur, ptTime: box.ptTime, pl: box.pl, now: () => 10000 });
  const A = R.approvals;
  const tk = (id, extra) => Object.assign({
    id, title: "Title " + id, why: "no approval (1 guesses)", place: "origin/main",
    idea: { problem: "P " + id, solution: "S " + id }, design: [{ heading: "Slim design", text: "D " + id }],
    guesses: [{ id: "G1", step: "design", when: "2026-11-20", open: "which way", chose: "the first", why: "simpler" }],
    reviews: [{ name: "design-review-001", verdict: "pass" }], hash: "0123456789abcdef0123456789abcdef", cost: { tokens: 1200, minutes: 14 }, links: { pr: "https://example.test/pr/1", branch: "x-branch" },
  }, extra || {});
  const facts = {
    version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [
      { id: "alpha", title: "Alpha", purpose: "first", rafts: [{ id: "R0001", title: "Raft one", single: false, tickets: [tk("c0001"), tk("c0002")] }, { id: "R0002", title: "Raft two", single: false, tickets: [tk("c0003")] }] },
      { id: "beta", title: "Beta", purpose: "", rafts: [{ id: "c0009", title: "Alone", single: true, tickets: [tk("c0009")] }] },
    ],
  };
  const ok = { state: "ok", facts };
  const flat = A.flat(facts);
  check("approvals: flat order is theme, raft, ticket", flat.map(x => x.ticket.id).join(",") === "c0001,c0002,c0003,c0009", flat.map(x => x.ticket.id).join(","));
  check("approvals: positions", A.position(flat[1]) === "theme 1 of 2, raft 1 of 2, ticket 2 of 2", A.position(flat[1]));
  check("approvals: positions across a theme", A.position(flat[3]) === "theme 2 of 2, raft 1 of 1, ticket 1 of 1", A.position(flat[3]));
  const page = A.view({ resp: ok, err: null, idx: 1, stage: "design", msg: "" });
  for (const need of ["c0002", "P c0002", "S c0002", "Slim design", "D c0002", "G1", "which way", "the first", "simpler", "design-review-001", "pass", "example.test/pr/1", "x-branch", "theme 1 of 2"])
    check("approvals: the page shows " + need, page.includes(need), page.slice(0, 300));
  check("approvals: the outline lists every ticket", ["c0001", "c0002", "c0003", "c0009"].every(id => page.includes('data-ap-go="' + ["c0001", "c0002", "c0003", "c0009"].indexOf(id) + '"')));
  check("approvals: previous and next exist", page.includes('data-ap="prev"') && page.includes('data-ap="next"'));
  check("approvals: the first ticket has no previous", A.view({ resp: ok, err: null, idx: 0, stage: "design", msg: "" }).includes('data-ap="prev" disabled'));
  const RUN = "20261122T010203Z-a1b2";
  check("approvals: approve is the ruling form bound to the run", A.approveCmd(RUN, "c0002") === "./zn approve --ruling " + RUN + " c0002 approve" && page.includes('data-copy="./zn approve --ruling ' + RUN + ' c0002 approve"'), page.slice(-1500));
  check("approvals: approve then applies the run in the person's terminal", page.includes("./zn approve --apply " + RUN));
  const BARE = /\.\/zn approve (?:--check )?[fdc]\d{4}(?![\w])/;
  const everyView = [page, A.view({ resp: ok, err: null, idx: 0, stage: "code", msg: "x" }), A.view({ resp: ok, err: null, idx: 3, stage: "idea", msg: "" })];
  check("approvals: a bare ./zn approve <id> is never produced", everyView.every(h => !BARE.test(h)) && A.approveCmd("not a run", "c0001") === null && A.approveCmd(RUN, "c0001; rm") === null, everyView.map(h => (BARE.exec(h) || [""])[0]).join("|"));
  check("approvals: the contract hash is shown short", page.includes("contract 0123456789ab") && !page.includes("0123456789abcdef0123456789abcdef"), page.slice(0, 200));
  // f0437 step 6, slice 1: every section whole and formatted; the pull request is text with a Copy, never a link; comments counted
  {
    const full = tk("c0007", {
      idea: { problem: "A **bold** problem\n\n- one\n- two\n\n" + "long ".repeat(2000), solution: "`code` solution" },
      design: [{ heading: "Part A", text: "| h |\n|---|\n| c |\n" }],
      extra: [{ heading: "Acceptance criteria", text: "AC1 **kept**" }, { heading: "Test plan", text: "TP1" }],
      comments: 3,
      guesses: [{ id: "G1", step: "design", when: "2026-11-20", open: "**which**", chose: "`this`", why: "<script>x</script>" }],
      links: { pr: "https://example.test/pr/1", branch: "x-branch" },
    });
    const f2 = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [{ id: "alpha", title: "Alpha", purpose: "", rafts: [{ id: "c0007", title: "Alone", single: true, tickets: [full] }] }] };
    const pg = A.view({ resp: { state: "ok", facts: f2 }, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: the idea is formatted, not raw dashes and stars", pg.includes("<strong>bold</strong>") && pg.includes("<li>one</li>") && !pg.includes("**bold**"), pg.slice(0, 400));
    check("approvals md: a table in the design is a table", pg.includes("<table>") && pg.includes("<th>h</th>"));
    check("approvals md: the whole idea is shown, far past the old 1,500", (pg.match(/long /g) || []).length === 2000);
    check("approvals md: Acceptance criteria and Test plan are shown", pg.includes("Acceptance criteria") && pg.includes("AC1 <strong>kept</strong>") && pg.includes("Test plan") && pg.includes("TP1"));
    check("approvals md: each section says its size in characters", /Problem <span class="muted count">[\d,]+ characters<\/span>/.test(pg) && /Part A <span class="muted count">\d+ characters/.test(pg));
    check("approvals md: dropped template comments are counted in words", pg.includes("3 template comments not shown"));
    check("approvals md: no count line when none were dropped", !A.view({ resp: ok, err: null, idx: 0, stage: "design", msg: "" }).includes("template comment"));
    check("approvals md: guesses are formatted and hostile text is escaped", pg.includes("<strong>which</strong>") && pg.includes("<code>this</code>") && !pg.includes("<script>x"));
    check("approvals md: the pull request is text with a Copy control, not a link", !/<a [^>]*example\.test/.test(pg) && pg.includes('data-copy="https://example.test/pr/1"') && pg.includes("example.test/pr/1"));
    const cred = A.view({ resp: { state: "ok", facts: { version: 1, at: 5, run: "r", scope: "", themes: [{ id: "alpha", title: "A", purpose: "", rafts: [{ id: "c0007", title: "x", single: true, tickets: [tk("c0007", { links: { pr: "https://user:secret@example.test/pr/1" } })] }] }] } }, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: a pull request address with credentials is shown without them", !cred.includes("secret") && cred.includes("https://example.test/pr/1"));
    const old = A.view({ resp: ok, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: an older facts file (version 1) is said to be older, in place", (() => { const v1 = A.view({ resp: { state: "ok", facts: Object.assign({}, facts, { version: 1 }) }, err: null, idx: 0, stage: "design", msg: "" }); return v1.includes("made by an older engine: texts are clipped and Acceptance criteria and Test plan are missing; run ./zn approve --queue") && v1.includes("P c0001"); })());
    check("approvals md: a version 2 file carries no such notice", !old.includes("made by an older engine"));
    // F6: a section that ends at a heading inside a code block says so, at its place, with the engine's count
    const fen = A.view({ resp: { state: "ok", facts: { version: 2, at: 5, run: "r", scope: "", themes: [{ id: "alpha", title: "A", purpose: "", rafts: [{ id: "c0007", title: "x", single: true, tickets: [tk("c0007", { fenced: [{ heading: "Design", lines: 71 }] })] }] }] } }, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: a section that ends inside a code block says so with the count", fen.includes("this section ends at a heading inside a code block; 71 lines after it are outside what you approve"), fen.slice(0, 200));
    check("approvals md: no such notice when the engine found none", !old.includes("ends at a heading inside a code block"));
    // F13: every ticket text outside the renderer is marked for invisible characters too
    const BIDI = String.fromCharCode(0x202e), TAG = String.fromCodePoint(0xE0041);
    const inv = A.view({ resp: { state: "ok", facts: { version: 2, at: 5, run: "r", scope: "", themes: [{ id: "alpha", title: "Th" + BIDI, purpose: "", rafts: [{ id: "R9", title: "Ra" + BIDI, single: false, tickets: [tk("c0007", { title: "Ti" + BIDI + "tle", why: "wh" + BIDI, place: "pl" + BIDI, design: [{ heading: "He" + BIDI + "ad", text: "x" }], guesses: [{ id: "G" + TAG, step: "st" + BIDI, when: "wn" + BIDI, open: "o", chose: "c", why: "w" }], reviews: [{ name: "rv" + BIDI, verdict: "vd" + BIDI }], links: { pr: "https://e.test/p" + BIDI, branch: "br" + BIDI } })] }] }] } }, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: headings, titles, guess and review names, addresses and branch names are marked too", !/[\u202e\u{e0041}]/u.test(inv) && (inv.match(/\u2039U\+202E\u203a/g) || []).length >= 9 && inv.includes("\u2039U+E0041\u203a"), (inv.match(/\u2039U\+[0-9A-F]+\u203a/g) || []).length + " marks");
    const cr = A.view({ resp: { state: "ok", facts: { version: 2, at: 5, run: "r", scope: "", themes: [{ id: "alpha", title: "A", purpose: "", rafts: [{ id: "c0007", title: "x", single: true, tickets: [tk("c0007", { links: { pr: "HTTPS://user:pw1@e.test/p", branch: "b" } }), ] }] }] } }, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: credentials are not shown for an uppercase scheme", !cr.includes("pw1") && cr.includes("e.test/p"));
    const ssh = A.view({ resp: { state: "ok", facts: { version: 2, at: 5, run: "r", scope: "", themes: [{ id: "alpha", title: "A", purpose: "", rafts: [{ id: "c0007", title: "x", single: true, tickets: [tk("c0007", { links: { pr: "ssh://user:pw2@e.test/p", branch: "b" } })] }] }] } }, err: null, idx: 0, stage: "design", msg: "" });
    check("approvals md: credentials are not shown for a non-http scheme", !ssh.includes("pw2") && ssh.includes("e.test/p"));
    check("approvals md: the copy button of an address says address when it fails", pg.includes('data-copy-kind="address"'));
    // every ticket string is escaped, at every site the escape-removal mutants found (ids, hashes, reasons, theme and scope names, runs)
    {
      const HB = '"><img src=x onerror=1><script>x</script>';
      const clean = h => !/<img|<script/.test(h) && h.includes("&lt;img");
      const facts2 = (over, extra) => Object.assign({ version: 2, at: 5, run: "r", scope: "", themes: [{ id: "alpha", title: "A", purpose: "", rafts: [{ id: "c0007", title: "x", single: true, tickets: [tk("c0007", extra || {})] }] }] }, over || {});
      const view = (f, a) => A.view(Object.assign({ resp: { state: "ok", facts: f }, err: null, idx: 0, stage: "design", msg: "" }, a || {}));
      check("approvals esc: a hostile ticket id", clean(view(facts2({}, { id: HB }))));
      check("approvals esc: a hostile contract hash", clean(view(facts2({}, { hash: HB }))));
      check("approvals esc: a hostile reason for no facts", clean(A.view({ resp: { state: "unreadable", facts: null, why: HB }, err: null, idx: 0 })));
      check("approvals esc: a hostile run", clean(view(facts2({ run: HB }))));
      check("approvals esc: a hostile scope", clean(view(facts2({ scope: HB }))));
      check("approvals esc: a hostile theme name in the filter line", clean(view(facts2({}), { theme: HB })));
      check("approvals esc: a hostile theme name when the facts do not cover it", clean(view(facts2({ scope: HB, run: HB }), { theme: HB })));
      check("approvals esc: a hostile theme name when nothing waits there", clean(view(facts2({ themes: [], run: HB }), { theme: HB })));
      check("approvals esc: a hostile scope when nothing waits", clean(view(facts2({ themes: [], scope: "", run: HB }))));
    }
    check("approvals md: a failed copy of an address says address, of a command says command", R.copyFail("address") === "Select the address and copy it" && R.copyFail(undefined) === "Select the command and copy it" && R.copyFail("x") === "Select the command and copy it");
    check("approvals md: an older facts file (no extra, no comments) still renders", old.includes("P c0001") && !old.includes("Acceptance criteria"));
  }
  check("approvals: what you approve is what the terminal shows", page.includes("what you approve is what the terminal shows"));
  check("approvals: a scoped queue says what it shows", A.view({ resp: { state: "ok", facts: Object.assign({}, facts, { scope: "R0002" }) }, err: null, idx: 0 }).includes("showing: R0002 only"));
  check("approvals: the unscoped view has no scope line", !page.includes("showing:"));
  const scopedEmpty = A.view({ resp: { state: "ok", facts: { version: 1, at: 1, run: "", scope: "c0006", themes: [] } }, err: null, idx: 0 });
  check("approvals: an empty scoped queue names its scope", scopedEmpty.includes("Nothing waits in c0006") && !scopedEmpty.includes("Nothing waits for your approval"), scopedEmpty.slice(0, 400));
  check("approvals: an uppercase run id is accepted like validRun", A.sendBackCmd("20261122T010203Z-A1B2", "c0001", "code", "x") !== null);
  const cred = A.view({ resp: { state: "ok", facts: { version: 1, at: 1, run: RUN, scope: "", themes: [{ id: "a", title: "A", purpose: "", rafts: [{ id: "c0001", title: "t", single: true, tickets: [tk("c0001", { links: { pr: "https://user:secret@example.test/pr/1", branch: "b" } })] }] }] } }, err: null, idx: 0 });
  check("approvals: a PR url with credentials is shown without them and never linked", !cred.includes("secret") && !cred.includes("user:") && cred.includes("example.test/pr/1") && !/href="https?:\/\/[^"]*example/.test(cred), cred.slice(-1200));
  check("approvals: approve says it records nothing here", /nothing is recorded/i.test(page));
  check("approvals: no form, no talk button", !page.includes("<form") && !/zn talk/.test(page) && !/data-talk/.test(page));
  const hasMsg = A.view({ resp: ok, err: null, idx: 0, stage: "code", msg: "it's \"wrong\"" });
  check("approvals: send back builds the ruling command with the quoted message", hasMsg.includes(esc2("./zn approve --ruling 20261122T010203Z-a1b2 c0001 change --stage code --note 'it'\\''s \"wrong\"'")), hasMsg.slice(-900));
  check("approvals: send back with no message copies nothing", A.sendBackCmd("20261122T010203Z-a1b2", "c0001", "code", "  ") === null);
  check("approvals: send back with a bad stage copies nothing", A.sendBackCmd("20261122T010203Z-a1b2", "c0001", "deploy", "x") === null);
  check("approvals: a bad run id gives no command", A.sendBackCmd("../x", "c0001", "code", "x") === null && A.approveCmd("c0001; rm -rf /") === null);
  check("approvals: a send back says to apply as the person", A.view({ resp: ok, err: null, idx: 0, stage: "code", msg: "x" }).includes("./zn approve --apply 20261122T010203Z-a1b2"));
  const hostile = { state: "ok", facts: { version: 1, at: 1, run: "20261122T010203Z-a1b2", themes: [{ id: HOSTILE, title: HOSTILE, purpose: HOSTILE, rafts: [{ id: HOSTILE, title: HOSTILE, single: false, tickets: [tk("c0001", { title: HOSTILE, why: HOSTILE, idea: { problem: HOSTILE, solution: HOSTILE }, design: [{ heading: HOSTILE, text: HOSTILE }], guesses: [{ id: HOSTILE, step: HOSTILE, when: HOSTILE, open: HOSTILE, chose: HOSTILE, why: HOSTILE }], reviews: [{ name: HOSTILE, verdict: HOSTILE }], links: { pr: HOSTILE, branch: HOSTILE } })] }] }] } };
  const hp = A.view({ resp: hostile, err: null, idx: 0, stage: "idea", msg: HOSTILE });
  check("approvals: hostile strings never become markup", !hp.includes("<img") && hp.includes("&lt;img"), hp.slice(0, 300));
  check("approvals: a link that is not http(s) is text, never an href", !/href="[^"]*onerror/.test(hp) && !/href="(?!https?:|#\/approvals")/.test(hp));
  const empty = A.view({ resp: { state: "ok", facts: { version: 1, at: 1, run: "r", themes: [] } }, err: null, idx: 0 });
  check("approvals: nothing waiting says so", empty.includes("Nothing waits for your approval"));
  const absent = A.view({ resp: { state: "absent", facts: null, why: "run ./zn approve --queue" }, err: null, idx: 0 });
  check("approvals: absent facts name the command", absent.includes("./zn approve --queue") && !absent.includes("Nothing waits"));
  check("approvals: unreadable facts say why", A.view({ resp: { state: "unreadable", facts: null, why: "bad version 9" }, err: null, idx: 0 }).includes("bad version 9"));
  check("approvals: an unreachable daemon names ./zn app", A.view({ resp: null, err: "HTTP 500", idx: 0 }).includes("./zn app"));
  check("approvals: not loaded yet says loading", A.view({ resp: null, err: null, idx: 0 }).includes("Loading"));
  check("approvals: old facts show their age", A.view({ resp: ok, err: null, idx: 0, stage: "idea", msg: "" }).includes("facts read"));
  check("approvals: an out-of-range index is clamped", A.view({ resp: ok, err: null, idx: 99, stage: "idea", msg: "" }).includes("c0009"));
  const key = (k, extra) => A.keyAction(Object.assign({ key: k, target: { tagName: "BODY" } }, extra || {}));
  check("approvals: keys", key("ArrowRight") === "next" && key("j") === "next" && key("ArrowLeft") === "prev" && key("k") === "prev" && key("x") === null);
  check("approvals: keys are ignored while typing or with a modifier", key("j", { target: { tagName: "TEXTAREA" } }) === null && key("j", { target: { tagName: "SELECT" } }) === null && key("j", { metaKey: true }) === null && key("j", { ctrlKey: true }) === null);
  // the page sends mutations only via authenticated POST /api/setup (Setup view); all other routes stay GET-only
  const src = fs.readFileSync(path.join(dir, "live.js"), "utf8");
  const badMut = /method\s*:/.test(src) && !src.includes('g.fetch("/api/setup", {\n        method: "POST",');
  check("live.js sends mutations only to /api/setup POST", !badMut && !/method\s*:\s*["'](?!POST["'])/i.test(src) && (src.match(/method\s*:/g) || []).length <= 1 && !/XMLHttpRequest|sendBeacon|\.submit\(/.test(src));
  check("the Approvals view is not fetched before it is shown", calls.fetch.every(u => u === "/api/state"), JSON.stringify(calls.fetch));
  box.st.view = "approvals";
  box.renderView();
  check("renderView is replaced and fetches /api/approvals once shown", box.viewSimulated !== true && calls.fetch.includes("/api/approvals"), JSON.stringify(calls.fetch));
  // f0437 slice 2 (F13): the fetch list of the Approvals view is pinned: the state at the start, then the themes, the units index and the approvals
  check("showing the Approvals view fetches exactly the themes, the units and the approvals after the state", JSON.stringify(calls.fetch.slice().sort()) === JSON.stringify(["/api/approvals", "/api/state", "/api/themes", "/api/units"]), JSON.stringify(calls.fetch));
}

// f0437 step 5: the themes overview (the home view) and the "what is coming" strip on the Approvals view. Both only display
// facts the engine wrote (themes.json); the copyable commands are the person's own to run, and the copied text is the text shown.
{
  const { box, calls } = sandbox("http:");
  const R = box.LiveApp.make({ esc: box.esc, mono: box.mono, ic: box.ic, WSTATE: box.WSTATE, fmtDur: box.fmtDur, ptTime: box.ptTime, pl: box.pl, now: () => 200000 });
  const T = R.themes, A = R.approvals;
  const th = (id, extra) => Object.assign({ id, project: "p", title: id, purpose: "Purpose of " + id, counts: { done: 0, flight: 0, approval: 0, owner: 0, open: 0 }, workers: [], units: [] }, extra || {});
  const facts = {
    version: 1, at: 100, live: true, approvalsAt: 90, approvalsScope: "", themes: [
      th("alpha", { counts: { done: 6, flight: 2, approval: 1, owner: 1, open: 2 }, workers: ["claude w1", "kimi w2"], units: [
        { id: "R0001", title: "Raft one", stage: "code", phase: "flight", holder: "claude w1", since: 100 },
        { id: "c0004", title: "Needs an answer", stage: "idea", phase: "owner", holder: "" },
        { id: "c0005", title: "Designing", stage: "design", phase: "flight", holder: "kimi w2" }] }),
      th("beta", { counts: { done: 1, flight: 0, approval: 0, owner: 0, open: 3 } }),
      th("gamma"),
    ],
  };
  const ok = { state: "ok", facts };
  const view = T.view({ resp: ok, err: null, now: 200000 });
  check("themes: one row per theme in the facts' order", ["alpha", "beta", "gamma"].every(n => view.includes(">" + n + "<")) && view.indexOf(">alpha<") < view.indexOf(">beta<") && view.indexOf(">beta<") < view.indexOf(">gamma<"), view.slice(0, 400));
  check("themes: one project shows no project chip, several do", !view.includes('title="the project that defines this theme"') && T.view({ resp: { state: "ok", facts: Object.assign({}, facts, { themes: [th("alpha"), th("alpha", { project: "q" })] }) }, err: null, now: 5 }).includes(">q<"));
  check("themes: each purpose is shown", view.includes("Purpose of alpha") && view.includes("Purpose of gamma"));
  for (const need of ["6 done", "2 in flight", "1 waiting for your approval", "1 waiting on you for something else", "2 not started"])
    check("themes: the count in words: " + need, view.includes(need), view.slice(0, 600));
  check("themes: the bar is proportional to the counts", view.includes("width:50%"), view.slice(0, 1200));
  check("themes: the workers are named by label", view.includes("claude w1") && view.includes("kimi w2"));
  check("themes: a theme with no worker says so", view.includes("no worker"));
  check("themes: work this theme is a copyable command, the copy equal to the shown text", T.workCmd("alpha") === "./zn work alpha" && view.includes('data-copy="./zn work alpha"') && view.includes("<code>./zn work alpha</code>"));
  check("themes: review what waits is a copyable command", T.reviewCmd() === "./zn approve --queue" && view.includes('data-copy="./zn approve --queue"') && view.includes("<code>./zn approve --queue</code>"));
  check("themes: clicking a theme goes to its approvals", view.includes('data-theme-go="alpha"') && view.includes('data-theme-go="beta"'));
  check("themes: facts age and the refreshing command are plain", /facts made/.test(view) && view.includes("./zn board") && view.includes("./zn sync"), view.slice(-900));
  check("themes: the approval counts say where they come from", view.includes("Every board refresh") && view.includes("./zn approve --queue remakes them"));
  const noApprovals = T.view({ resp: { state: "ok", facts: Object.assign({}, facts, { approvalsAt: undefined }) }, err: null, now: 200000 });
  check("themes: unknown approval counts are not shown as zero", noApprovals.includes("no approval queue has been read yet") && noApprovals.includes("./zn approve --queue"));
  check("themes: unknown approval counts say not known, never a number", noApprovals.includes("waiting for your approval: not known yet") && !/>\d+ waiting for your approval</.test(noApprovals) && /<li><span class="sw bar-approval" aria-hidden="true"><\/span>1 waiting for your approval<\/li>/.test(view), noApprovals.slice(0, 700));
  check("themes: a name with a double hyphen gets no command", T.workCmd("a--b") === null && T.workCmd("a-b") === "./zn work a-b");
  const noLive = T.view({ resp: { state: "ok", facts: Object.assign({}, facts, { live: false }) }, err: null, now: 200000 });
  check("themes: unknown workers are not shown as none", noLive.includes("who holds what is unknown") && !noLive.includes("no worker"), noLive.slice(0, 500));
  check("themes: a bad theme name gets no command", !T.view({ resp: { state: "ok", facts: { version: 1, at: 1, live: true, themes: [th("x; rm -rf /")] } }, err: null, now: 5 }).includes("data-copy=\"./zn work") && T.workCmd("x; rm -rf /") === null && T.workCmd("-x") === null && T.workCmd("A") === null && T.workCmd("") === null);
  const hostileFacts = { version: 1, at: 1, live: true, approvalsAt: 1, approvalsScope: HOSTILE, themes: [th(HOSTILE, { title: HOSTILE, purpose: HOSTILE, workers: [HOSTILE], units: [{ id: HOSTILE, title: HOSTILE, stage: HOSTILE, phase: "flight", holder: HOSTILE, since: 1 }] })] };
  const hv = T.view({ resp: { state: "ok", facts: hostileFacts }, err: null, now: 5 }) + A.list({ themes: { state: "ok", facts: hostileFacts }, theme: null, now: 5 });
  check("themes: hostile strings never become markup", !hv.includes("<img") && hv.includes("&lt;img"), hv.slice(0, 300));
  {
    // N3: every string of the theme facts, in the themes view and in the strip, is marked for invisible characters too
    const B = String.fromCharCode(0x202e);
    const bf = { version: 1, at: 1, live: true, approvalsAt: 1, approvalsScope: "sc" + B, themes: [
      th("alpha", { title: "Ti" + B + "tle", purpose: "pu" + B, workers: ["wo" + B], units: [
        { id: "c0001", title: "un" + B + "it", stage: "st" + B, phase: "claimed", holder: "ho" + B, since: 1, claimedAt: "cl" + B },
        { id: "c0002", title: "u2" + B, stage: "st2" + B, phase: "flight", holder: "ho2" + B, since: 1 } ] }),
      th("beta" + B, { title: "be" + B, purpose: "p2", units: [] }) ] };
    const nv = T.view({ resp: { state: "ok", facts: bf }, err: null, now: 5 }) + A.list({ themes: { state: "ok", facts: bf }, theme: null, now: 5 }) + A.list({ themes: { state: "ok", facts: bf }, theme: "beta" + B, now: 5 });
    check("themes: invisible characters in any theme string are marked, in the view and in the strip", !nv.includes(B) && (nv.match(/\u2039U\+202E\u203a/g) || []).length >= 14, (nv.match(/\u2039U\+202E\u203a/g) || []).length + " marks; raw " + nv.includes(B));
  }
  check("themes: absent facts say there are none yet", T.view({ resp: { state: "absent", facts: null, why: "run ./zn board" }, err: null }).includes("No theme facts yet."));
  check("themes: absent facts name the command", T.view({ resp: { state: "absent", facts: null, why: "run ./zn board" }, err: null }).includes("./zn board"));
  check("themes: unreadable facts say why", T.view({ resp: { state: "unreadable", facts: null, why: "bad version 9" }, err: null }).includes("bad version 9"));
  check("themes: loading and unreachable", T.view({ resp: null, err: null }).includes("Loading") && T.view({ resp: null, err: "HTTP 500" }).includes("./zn app"));
  check("themes: no theme at all says so", T.view({ resp: { state: "ok", facts: { version: 1, at: 1, live: true, themes: [] } }, err: null }).includes("No themes"));
  check("themes: the page has no form and no talk button", !view.includes("<form") && !/zn talk/.test(view));


  // Approvals filtered to a theme
  const tk = (id) => ({ id, title: "Title " + id, why: "w", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], guesses: [], reviews: [], hash: "0123456789abcdef", links: {} });
  const afacts = { version: 1, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [
    { id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "c0001", title: "A", single: true, tickets: [tk("c0001")] }] },
    { id: "beta", title: "beta", purpose: "", rafts: [{ id: "c0009", title: "B", single: true, tickets: [tk("c0009")] }] }] };
  const filtered = A.view({ resp: { state: "ok", facts: afacts }, err: null, idx: 0, stage: "idea", msg: "", theme: "beta", themes: ok, now: 5 });
  check("approvals: a theme filter shows only that theme's tickets and says so", filtered.includes("c0009") && !filtered.includes("Title c0001") && filtered.includes("showing theme: beta") && filtered.includes('data-theme-go=""'), filtered.slice(0, 500));
  const none = A.view({ resp: { state: "ok", facts: afacts }, err: null, idx: 0, theme: "gamma", themes: ok, now: 5 });
  check("approvals: a theme with nothing waiting says so (the facts are for everything)", none.includes("Nothing waits in theme gamma"), none.slice(0, 400));
  const unscoped = A.view({ resp: { state: "ok", facts: Object.assign({}, afacts, { scope: "R0002" }) }, err: null, idx: 0, theme: "gamma", themes: ok, now: 5 });
  check("approvals: facts made for another scope name the refreshing command", unscoped.includes("./zn approve --queue") && !unscoped.includes("Nothing waits in theme gamma"), unscoped.slice(0, 500));

  // f0588: the list on small facts: what a row unblocks (R5), what it waits on (R9), the lanes (R10), no units index (R16)
  {
    const U = (id, dep, state) => ({ id, kind: "ticket", title: "T " + id, project: "p", state: state || "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: dep || [], risk: "normal", since: 1000 });
    const units = { resp: { state: "ok", facts: { version: 1, at: 5, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [U("c0001"), U("c0002", ["c0001"]), U("c0003", ["c0002"]), U("c0004", ["c0001"], "done")] } } };
    const lf = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [{ id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "c0003", title: "x", single: true, tickets: [tk("c0003"), tk("c0001"), tk("c0002")] }] }] };
    const noThemes = { state: "ok", facts: { version: 1, at: 1, live: true, themes: [th("alpha")] } };
    const m = A.chain({ resp: { state: "ok", facts: lf }, themes: noThemes, units, state: null, now: 2000000 });
    const sec = m.sections[0];
    check("list: the order is by what each unblocks, through any chain, done tickets not counted (R5, R6)", sec.rows.map(r => r.id + ":" + r.unblocks).join(" ") === "c0001:2 c0002:1 c0003:0", sec.rows.map(r => r.id + ":" + r.unblocks).join(" "));
    check("list: a row waits on the rows its tickets depend on, directly (R9)", sec.rows.map(r => r.deps.map(d => d.id).join("+")).join("|") === "|c0001|c0002");
    check("list: two overlapping lines take two lanes, the lowest free (R10)", sec.lanes === 2 && sec.spans.map(x => x.lane).join(",") === "0,1", JSON.stringify(sec.spans.map(x => x.lane)));
    const html = A.list({ resp: { state: "ok", facts: lf }, themes: noThemes, units, state: null, now: 1988200000 });
    check("list: each row has its gutter, one dot and one tick per line, and its five facts", (html.match(/class="ap-dot"/g) || []).length === 2 && (html.match(/class="ap-k"/g) || []).length === 2 && (html.match(/data-fact=/g) || []).length === 15, html.slice(0, 400));
    check("list: waited is whole days, ticking", /data-ldays="1000">23 days</.test(html), (html.match(/data-ldays[^<]*</) || [""])[0]);
    const bare = A.list({ resp: { state: "ok", facts: lf }, themes: noThemes, units: null, state: null, now: 2000000 });
    check("list: with no units index the rows show with no lines and no counts, and one line says so (R16)", /not known until the units index has loaded/.test(bare) && !/data-deps="[^"]/.test(bare) && /data-unblocks=""/.test(bare) && !/class="ap-dot"/.test(bare), bare.slice(0, 300));
    const noTh = A.list({ resp: { state: "ok", facts: lf }, themes: { state: "absent", facts: null, why: "run ./zn board" }, units, state: null, now: 2000000 });
    check("list: with no theme facts the waiting rows show and one line says what is not known (R16)", /What is on its way is not known/.test(noTh) && noTh.includes("./zn board") && noTh.includes("c0001"), noTh.slice(0, 300));
    // R1: a ticket the approval facts list under two themes is one row, under the first
    const twice = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [
      { id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "c0001", title: "x", single: true, tickets: [tk("c0001")] }] },
      { id: "beta", title: "beta", purpose: "", rafts: [{ id: "c0001", title: "x", single: true, tickets: [tk("c0001"), tk("c0002")] }] }] };
    const tw = A.chain({ resp: { state: "ok", facts: twice }, themes: noThemes, units, state: null, now: 5 });
    check("list: a ticket listed under two themes is one row, under the first (R1)", tw.sections.reduce((n, x) => n + x.rows.filter(r => r.id === "c0001").length, 0) === 1 && tw.sections[0].id === "alpha" && tw.sections[0].rows[0].id === "c0001", JSON.stringify(tw.sections.map(x => x.id + ":" + x.rows.map(r => r.id))));
    // final review f0588 F4: a tie between tributaries keeps the theme facts' order (R8)
    {
      const one = (id, ids) => ({ id, project: "p", title: id, purpose: "", rafts: ids.map(i => ({ id: i, title: "x", single: true, tickets: [tk(i)] })) });
      const flat = { resp: { state: "ok", facts: { version: 1, at: 5, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [U("c0001"), U("c0002")] } } };
      const two = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [one("beta", ["c0002"]), one("alpha", ["c0001"])] };
      const order = { state: "ok", facts: { version: 1, at: 1, live: true, themes: [th("alpha"), th("beta")] } };
      const tie = A.chain({ resp: { state: "ok", facts: two }, themes: order, units: flat, state: null, now: 5 });
      check("list: two tributaries whose top rows tie keep the theme facts' order (R8)", tie.sections.map(x => x.id).join(" ") === "alpha beta", tie.sections.map(x => x.id).join(" "));
    }
    // F4: a waiting member is held by a claim that names its raft, as the unit or beside another unit (R15)
    {
      const member = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [{ id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "R0009", title: "x", single: false, tickets: [tk("c0001")] }] }] };
      const held = claim => A.chain({ resp: { state: "ok", facts: member }, themes: noThemes, units, state: { workers: [{ id: "w9", cli: "grok" }], claims: [claim] }, now: 5 }).sections[0].rows[0].holder.text;
      check("list: a claim on the raft holds its waiting member (R15)", held({ unit: "R0009", worker: "w9", activity: "review" }) === "grok w9 (review)", held({ unit: "R0009", worker: "w9", activity: "review" }));
      check("list: a claim that only names the raft holds its waiting member (R15)", held({ unit: "c0099", raft: "R0009", worker: "w9", activity: "code" }) === "grok w9 (code)", held({ unit: "c0099", raft: "R0009", worker: "w9", activity: "code" }));
    }
    // F1, F4: two projects that each have an `unsorted` stay two sections, and the filter from Themes takes its own project's
    {
      const un = (project, id) => ({ id: "unsorted", project, title: "unsorted", purpose: "", rafts: [{ id, title: "x", single: true, tickets: [tk(id)] }] });
      const both = { resp: { state: "ok", facts: { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [un("p1", "c0001"), un("p2", "c0002")] } }, themes: { state: "ok", facts: { version: 1, at: 1, live: true, themes: [] } }, units, state: null, now: 5 };
      const all = A.chain(both);
      check("list: two projects with one tributary name are two sections", all.sections.map(x => x.project + "/" + x.id).join(" ") === "p1/unsorted p2/unsorted", all.sections.map(x => x.project + "/" + x.id).join(" "));
      const only = A.chain(Object.assign({}, both, { theme: "unsorted", project: "p2" }));
      check("list: the theme filter keeps the named project's section only (R17)", only.sections.map(x => x.project + ":" + x.rows.map(r => r.id).join("+")).join(" ") === "p2:c0002", JSON.stringify(only.sections.map(x => x.project)));
    }
    // R4: a raft's own depends_on holds for each member, and a raft named in depends_on means its members
    const U2 = (id, o) => Object.assign(U(id), o);
    const rUnits = { resp: { state: "ok", facts: { version: 1, at: 5, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [U("c0001"), U2("c0002", { raft: "R0001" }), U2("c0003", { depends_on: ["R0001"] }), { id: "R0001", kind: "raft", title: "R", project: "p", state: "active", tributary: "alpha", themes: ["alpha"], raft: "", members: ["c0002"], depends_on: ["c0001"] }] } } };
    const rl = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [{ id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "c0001", title: "x", single: true, tickets: [tk("c0001")] }] }] };
    const rr = A.chain({ resp: { state: "ok", facts: rl }, themes: noThemes, units: rUnits, state: null, now: 5 }).sections[0].rows[0];
    check("list: a raft's own depends_on holds for its members, and a raft in depends_on is its members (R4)", rr.id === "c0001" && rr.unblocks === 2, String(rr.unblocks));
    // R10: a line that starts below another's last row takes the same lane
    const U4 = (id, dep) => U(id, dep);
    const sep = { resp: { state: "ok", facts: { version: 1, at: 5, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [U("c0001"), U("c0002", ["c0001"]), U("c0003"), U("c0004", ["c0003"]), U("c0091", ["c0002"])] } } };
    const sf = { version: 2, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [{ id: "alpha", title: "alpha", purpose: "", rafts: [{ id: "c0001", title: "x", single: true, tickets: ["c0001", "c0002", "c0003", "c0004"].map(tk) }] }] };
    const ss = A.chain({ resp: { state: "ok", facts: sf }, themes: noThemes, units: sep, state: null, now: 5 }).sections[0];
    check("list: two lines that never overlap share lane 0 (R10)", ss.lanes === 1 && ss.spans.every(x => x.lane === 0), JSON.stringify(ss.spans.map(x => x.lane)));
    check("list: a line that starts on another's last row takes the next lane (R10)", sec.spans[1].lane === 1);
    check("list: days round down (R12)", A.days(1.9 * 86400000) === "1 day" && A.days(86399999) === "under a day");
    check("list: the days read under a day, 1 day, N days", A.days(0) === "under a day" && A.days(86400000) === "1 day" && A.days(3 * 86400000 + 5) === "3 days");
    const held = A.chain({ resp: { state: "ok", facts: lf }, themes: noThemes, units, state: { workers: [{ id: "w1", cli: "claude" }], claims: [{ unit: "c0002", worker: "w1", activity: "review" }] }, now: 5 }).sections[0].rows;
    check("list: the holder is the live claim, else none (R15)", held.find(r => r.id === "c0002").holder.text === "claude w1 (review)" && held.find(r => r.id === "c0001").holder.text === "");
  }

  // wiring: the home view, the nav entry, nothing fetched until shown
  check("themes: the nav gets a Themes entry first, and the route defaults to it", box.NAV[0][0] === "themes" && box.parseRoute().view === "themes");
  box.location.hash = "#/workers";
  check("themes: another hash keeps the page's own route", box.parseRoute().view === "approvals");
  box.location.hash = "#/themes";
  check("themes: #/themes is the view", box.parseRoute().view === "themes");
  check("themes: nothing is fetched before the view shows", calls.fetch.every(u => u === "/api/state"), JSON.stringify(calls.fetch));
  box.st.view = "themes";
  box.renderView();
  check("themes: showing it fetches /api/themes only", calls.fetch.includes("/api/themes") && !calls.fetch.includes("/api/approvals") && !calls.fetch.includes("/api/units"), JSON.stringify(calls.fetch));
  check("themes: the page's own start code ran first, so the home route is applied once", box.routed === true);
  // round 2 (f0437 review): live holders, the facts' age on every figure, claimed units, one theme rule, the commit
  const unitsOn = [{ id: "R0001", title: "Raft one", stage: "code", phase: "flight", holder: "claude w1", ids: ["R0001", "c0001", "c0002"] },
    { id: "c0180", title: "Taken", stage: "design", phase: "claimed", holder: "", claimedAt: "2026-10-31", ids: ["c0180"] }];
  const live2 = { version: 1, at: 100, live: true, commit: "abc1234", approvalsAt: 90, approvalsScope: "", themes: [th("alpha", { counts: { done: 0, flight: 1, approval: 0, owner: 0, open: 1 }, workers: ["claude w1"], units: unitsOn }), th("beta")] };
  const stateNow = { workers: [{ id: "w7", cli: "kimi" }, { id: "w6", cli: "grok" }], claims: [{ unit: "c0002", worker: "w7", raft: "R0001" }, { unit: "c7777", worker: "w6", raft: "R0001" }, { unit: "c9999", worker: "w8" }] };
  const withLive = T.view({ resp: { state: "ok", facts: live2 }, err: null, state: stateNow, now: 200000 });
  check("themes: who holds what comes from the live claims joined to the listed unit ids", withLive.includes("kimi w7") && withLive.includes("grok w6") && !withLive.includes("claude w1") && !withLive.includes("w8") && withLive.includes("Workers here now"), withLive.slice(0, 700));
  const noState = T.view({ resp: { state: "ok", facts: live2 }, err: null, state: null, now: 200000 });
  check("themes: with no live state the facts' workers are labelled with the facts' age", noState.includes("claude w1") && noState.includes("when these facts were made, 100 s ago") && noState.includes("Workers when the facts were made"), noState.slice(0, 900));
  check("themes: every row says its counts are as of the facts' age", (withLive.match(/These counts are as they were when these facts were made, 100 s ago/g) || []).length === 2, withLive.slice(0, 300));
  check("themes: the commit the facts were read at is shown beside the age", /read at commit[^<]*abc1234/.test(withLive.replace(/<[^>]*>/g, "")), withLive.slice(0, 500));
  const nq = T.view({ resp: { state: "ok", facts: Object.assign({}, live2, { approvalsAt: undefined }) }, err: null, state: null, now: 200000 });
  check("themes: with no approval queue read it says approving units are counted as in flight or not started", /counted as in flight or not started/.test(nq), nq.slice(0, 600));
  const narrow = T.view({ resp: { state: "ok", facts: Object.assign({}, live2, { approvalsScope: "R0002" }) }, err: null, state: null, now: 200000 });
  check("themes: a narrower approval scope says the other counts include units whose approval state is unknown", /approval state is unknown/.test(narrow) && narrow.includes("R0002 only"), narrow.slice(0, 700));
  // one theme rule: what a click shows is what the overview counts
  const aprFacts = { version: 1, at: 5, run: "20261122T010203Z-a1b2", scope: "", themes: [
    { id: "alpha", project: "p", title: "alpha", purpose: "", rafts: [
      { id: "R0001", title: "Raft one", single: false, themes: ["alpha", "beta"], tickets: [{ id: "c0001", title: "T1", hash: "h", why: "", place: "", idea: { problem: "", solution: "" }, design: [], guesses: [], reviews: [], links: {} }] },
      { id: "R0002", title: "Raft two", single: false, themes: ["alpha"], tickets: [{ id: "c0002", title: "T2", hash: "h", why: "", place: "", idea: { problem: "", solution: "" }, design: [], guesses: [], reviews: [], links: {} }] }] },
    { id: "alpha", project: "q", title: "alpha", purpose: "", rafts: [
      { id: "R0100", title: "Other project", single: false, themes: ["alpha"], tickets: [{ id: "c0100", title: "T3", hash: "h", why: "", place: "", idea: { problem: "", solution: "" }, design: [], guesses: [], reviews: [], links: {} }] }] }] };
  const raftsIn = (theme, project) => new Set(A.flat(A.scoped(aprFacts, theme, project)).map(x => x.raft.id));
  check("approvals: a raft shows under every theme it belongs to, and the project keys the theme", [...raftsIn("beta", "p")].join() === "R0001" && [...raftsIn("alpha", "p")].sort().join() === "R0001,R0002" && [...raftsIn("alpha", "q")].join() === "R0100");
  const overview = { version: 1, at: 1, live: true, themes: [th("alpha", { project: "p", counts: { done: 0, flight: 0, approval: 2, owner: 0, open: 0 } }), th("beta", { project: "p", counts: { done: 0, flight: 0, approval: 1, owner: 0, open: 0 } })] };
  check("approvals: a theme's approval count equals the rafts its click shows", ["alpha", "beta"].every(n => raftsIn(n, "p").size === overview.themes.find(x => x.id === n).counts.approval));
  const cl = T.view({ resp: { state: "ok", facts: overview }, err: null, now: 5 });
  check("themes: the theme button carries its project", cl.includes('data-theme-go="alpha" data-theme-project="p"'));
  // N4: a raft with no tributary line whose waiting members sit in two themes is two raft objects in the facts; the filter lists it once
  const mkTk = id => ({ id, title: "T" + id, hash: "h", why: "", place: "", idea: { problem: "", solution: "" }, design: [], guesses: [], reviews: [], links: {} });
  const splitFacts = { version: 1, at: 5, run: "r", scope: "", themes: [
    { id: "alpha", project: "p", title: "alpha", purpose: "", rafts: [{ id: "R0300", title: "Split", single: false, themes: ["alpha", "beta"], tickets: [mkTk("c0301")] }] },
    { id: "beta", project: "p", title: "beta", purpose: "", rafts: [{ id: "R0300", title: "Split", single: false, themes: ["alpha", "beta"], tickets: [mkTk("c0302")] }] }] };
  const splitList = A.flat(A.scoped(splitFacts, "beta", "p"));
  check("approvals: a raft in two theme objects is listed once, its tickets joined in order", splitList.length === 2 && splitList.every(x => x.rafts === 1 && x.tickets === 2) && splitList.map(x => x.ticketN).join() === "1,2" && splitList.map(x => x.ticket.id).join() === "c0301,c0302", JSON.stringify(splitList.map(x => [x.raft.id, x.ticket.id])));
  // N7: no commit in the facts says so
  const noCommit = T.view({ resp: { state: "ok", facts: Object.assign({}, live2, { commit: "" }) }, err: null, state: null, now: 200000 });
  check("themes: facts with no commit say the commit is unknown", noCommit.includes("commit unknown") && !noCommit.includes("read at commit"), noCommit.slice(0, 400));
  // the Approvals pane must not run off the edge: the layout column may shrink, long tokens wrap, code scrolls on its own (css rules only; not seen in a browser)
  const css = code;
  check("css: the narrow layout column can shrink (minmax(0,1fr))", /@media\(max-width:880px\)\{\.ap-layout\{grid-template-columns:minmax\(0,1fr\)\}\}/.test(css));
  check("css: the main column wraps long tokens and does not widen", /\.ap-main\{min-width:0;overflow-wrap:anywhere\}/.test(css) && /\.ap-sec p,\.ap-card dd,\.ap-crumb\{overflow-wrap:anywhere\}/.test(css));
  check("css: code blocks scroll on their own", /\.ap-main pre\{overflow-x:auto/.test(css));
  const f = sandbox("file:");
  check("file: the route and nav stay the mockup's", f.box.NAV.length === 2 && f.box.parseRoute().view === "approvals" && f.box.routed !== true);
}

// f0483 Setup view DOM: #su-save POSTs /api/setup with X-Zn-Token, displays effort on bindings, and updates xhigh / same-family warnings live.
{
  const els = { "pg-h": { innerHTML: "" }, "pg-body": { innerHTML: "" }, "su-warnings": { innerHTML: "" } };
  const listeners = {};
  const fetches = [];
  const initData = {
    mode: "in-repo",
    recommended_mode: "in-repo",
    project: "demo",
    gitignore: true,
    test_command: "go test ./...",
    webhook_url: "",
    preset: "custom",
    clis: [{ name: "claude", installed: true, models: [] }],
    bindings: [
      { activity: "code", level: "normal", cli: "claude", model: "claude-opus-5-5", effort: "xhigh" },
      { activity: "final-review", level: "normal", cli: "claude", model: "claude-fable-5-2", effort: "high" },
    ],
    warnings: {
      xhigh: [{ activity: "code", level: "normal", cli: "claude", model: "claude-opus-5-5" }],
      same_family: [],
    },
  };
  let savedResp = Object.assign({}, initData, {
    bindings: [
      { activity: "code", level: "normal", cli: "claude", model: "claude-sonnet-5-5", effort: "medium" },
      { activity: "final-review", level: "normal", cli: "claude", model: "claude-sonnet-5-5", effort: "high" },
    ],
    warnings: { xhigh: [], same_family: [{ writer: "code", reviewer: "final-review", level: "normal", family: "claude-sonnet-5-5" }] },
  });
  const box = {
    location: { protocol: "http:", hash: "#t=" + "ab".repeat(32), href: "http://127.0.0.1:45555/#t=" + "ab".repeat(32) },
    history: { replaceState(_s, _t, u) { box.replacedUrl = u; } },
    parseRoute() { return { view: "setup", kind: null, id: null }; }, applyRoute() {},
    console: { error() {} },
    st: { view: "setup", route: {} }, sim: { sel: "x" }, NAV: [["workers", "robot", "Workers"], ["approvals", "inbox", "Approvals"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc: esc2, mono: s => '<span class="mono">' + esc2(s) + "</span>", ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => Math.floor(ms / 1000) + " s", ptTime: ms => "00:00:00", pl: (n, w) => n + " " + w,
    $: sel => sel === "#view" ? { scrollTop: 0 } : (els[sel.slice(1)] || { innerHTML: "" }),
    $$: () => [], withFocus: f => f(), ensurePage() {}, renderDetail() {}, updateLive() {},
    queue: () => ({}), queueHtml: () => "",
    renderWorkers() {}, renderView() {}, liveText: () => ["sim", "0"],
    fetch(u, opts) {
      fetches.push({ url: u, opts: opts || {} });
      if (u === "/api/setup" && (!opts || !opts.method)) {
        return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(initData) });
      }
      if (u === "/api/setup" && opts && opts.method === "POST") {
        return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(savedResp) });
      }
      return new Promise(() => {});
    },
    EventSource: function () { this.readyState = 1; },
    setInterval() {}, setTimeout() {}, addEventListener() {},
    document: {
      body: { appendChild(e) { if (e.id) els[e.id] = e; } },
      getElementById: id => els[id] || null,
      createElement: () => ({ dataset: {}, className: "", innerHTML: "", setAttribute() {} }),
      addEventListener(type, fn) { (listeners[type] = listeners[type] || []).push(fn); },
    },
  };
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);

  // Trigger GET /api/setup and render Setup view.
  box.renderView();
  setImmediate(() => {
    const html = els["pg-body"].innerHTML;
    check("setup DOM: displays claude model with effort suffix", html.includes('value="claude-opus-5-5-xhigh"') && html.includes('value="claude-fable-5-2-high"'), html.slice(0, 800));
    check("setup DOM: shows initial xhigh warning", html.includes("xhigh reasoning effort warning"));

    // Edit code/normal model to non-xhigh claude-sonnet-5-5-medium and final-review/normal to claude-sonnet-5-5-high.
    for (const fn of listeners.input || []) {
      fn({ target: { classList: { contains: c => c === "su-bind-model" }, dataset: { idx: "0" }, value: "claude-sonnet-5-5-medium" } });
      fn({ target: { classList: { contains: c => c === "su-bind-model" }, dataset: { idx: "1" }, value: "claude-sonnet-5-5-high" } });
    }
    check("setup DOM: clearing xhigh removes xhigh warning and adds same-model=yes live", !els["su-warnings"].innerHTML.includes("xhigh reasoning effort warning") && els["su-warnings"].innerHTML.includes("same-model=yes"), els["su-warnings"].innerHTML);

    // Re-render Setup via su-mode change and confirm setupView reflects draft warnings (not stale d.warnings).
    for (const fn of listeners.change || []) {
      fn({ target: { name: "su-mode", value: "local" } });
    }
    check("setup DOM: setupView re-render reflects draft warnings without stale xhigh", !els["pg-body"].innerHTML.includes("xhigh reasoning effort warning") && els["pg-body"].innerHTML.includes("same-model=yes"), els["pg-body"].innerHTML.slice(0, 800));

    // Click #su-save and verify authenticated POST /api/setup payload.
    for (const fn of listeners.click || []) {
      fn({ target: { closest: sel => sel === "#su-save" ? {} : null } });
    }
    setImmediate(() => {
      const post = fetches.find(f => f.url === "/api/setup" && f.opts && f.opts.method === "POST");
      check("setup DOM: #su-save sends POST /api/setup with X-Zn-Token", !!post && post.opts.headers["X-Zn-Token"] === "ab".repeat(32), JSON.stringify(fetches));
      if (post) {
        const body = JSON.parse(post.opts.body);
        check("setup DOM: POST body preserves parsed model and effort", body.bindings[0].model === "claude-sonnet-5-5" && body.bindings[0].effort === "medium" && body.bindings[1].effort === "high", post.opts.body);
      }

      // Switch .su-bind-cli from claude to agent and verify -<effort> stays in model while effort clears.
      for (const fn of listeners.input || []) {
        fn({ target: { classList: { contains: c => c === "su-bind-cli" }, dataset: { idx: "1" }, value: "agent" } });
      }
      fetches.length = 0;
      for (const fn of listeners.click || []) {
        fn({ target: { closest: sel => sel === "#su-save" ? {} : null } });
      }
      setImmediate(() => {
        const post2 = fetches.find(f => f.url === "/api/setup" && f.opts && f.opts.method === "POST");
        check("setup DOM: switching su-bind-cli from claude to agent sends POST /api/setup", !!post2, JSON.stringify(fetches));
        if (post2) {
          const body2 = JSON.parse(post2.opts.body);
          check("setup DOM: switching su-bind-cli from claude to agent keeps -<effort> in model and clears effort", body2.bindings[1].cli === "agent" && body2.bindings[1].model === "claude-sonnet-5-5-high" && body2.bindings[1].effort === "", post2.opts.body);
        }
        pageCases().then(() => process.exit(failed ? 1 : 0), e => { console.error("FAIL the page cases crashed: " + (e && e.stack)); process.exit(1); });
      });
    });
  });
}


/* f0578 (final review 001): the page and live.js together, in the acceptance harness's small DOM, as the browser runs them. Each case
   here is one the review found broken in a browser or unguarded; the gate runs this file, so they hold after the ticket lands. */
async function pageCases() {
  const H = require("./app-page-harness.js");
  /* a throw inside the page's promise chains (a refresh's then) is an unhandled rejection: kept here, so the case that caused it fails */
  const rejected = [];
  process.on("unhandledRejection", e => rejected.push(String((e && e.message) || e)));
  const tkp = id => ({ id, title: "Title " + id, why: "no approval", place: "origin/main", idea: { problem: "P " + id, solution: "S " + id }, design: [], guesses: [], reviews: [], hash: "0123456789abcdef0123456789abcdef", cost: { tokens: 1, minutes: 1 }, links: {} });
  const apFacts = ids => ({ state: "ok", facts: { version: 2, at: 5, run: "r1", scope: "", themes: [{ id: "alpha", title: "Alpha", purpose: "", rafts: [{ id: "R0001", title: "Raft one", single: false, tickets: ids.map(tkp) }] }] } });
  const facts = () => ({
    "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [{ id: "alpha", title: "Alpha", purpose: "", units: [] }] } },
    "/api/approvals": apFacts(["c0001", "c0002"]),
  });
  const http = async (hash, f, opts) => { const p = H.loadPage(Object.assign({ dir, protocol: "http:", hash, live: true, facts: f || facts() }, opts || {})); await p.flush(); return p; };
  const file = (hash, opts) => H.loadPage(Object.assign({ dir, protocol: "file:", hash, live: true }, opts || {}));
  /* one daemon event: the page's intervals run once (live.js's refresh among them), then what they asked for answers */
  const event = async p => { p.tick(1); await p.flush(); };
  const badge = p => p.elOf("#srcbadge").textContent;
  const slotsMarked = p => ["approvals.actions", "approvals.chat"].every(id => p.all('#pg-body [data-slot="' + id + '"] [data-mock-of="' + id + '"]').length === 1);
  const errs = p => p.registry.errors.join(" | ");

  // F1: typing in the live view keeps its field, focus and text across a repaint; the mock chat's field is never rebuilt by it
  {
    const f = facts(), p = await http("#/approvals/c0001", f);
    p.click("#ap-msg"); p.type("hello");
    f["/api/approvals"] = apFacts(["c0001", "c0002", "c0003"]);
    await event(p);
    const a = p.doc.activeElement;
    check("live approvals: the message box keeps focus and text across a repaint", a.id === "ap-msg" && a.value === "hello", a.localName + "#" + a.id + " " + JSON.stringify(a.value));
    if (a.id === "ap-msg") { p.type(" world"); check("live approvals: typing goes on after the repaint", p.doc.activeElement.value === "hello world"); }
    const chat = p.elOf('[data-slot="approvals.chat"] #chat-in');
    p.click(chat); p.type("hi");
    f["/api/approvals"] = apFacts(["c0001", "c0002"]);
    await event(p);
    check("live approvals: a live repaint leaves the mock chat's field as it is (same element, focused, its text)", p.doc.activeElement === chat && chat.isConnected && chat.value === "hi", p.doc.activeElement.localName + "#" + p.doc.activeElement.id);
    check("live approvals: no errors", !p.registry.errors.length, errs(p));
  }
  // f0588: the list keeps its address and its parts' slots, a row's link is reached and kept by keyboard focus across a live repaint, and its keys do nothing
  {
    const f = facts(), p = await http("#/approvals", f);
    check("list: #/approvals keeps its address and shows rows, not the walk", p.box.location.hash === "#/approvals" && p.all("li[data-row]").length === 2 && p.all('[data-ap="next"]').length === 0, p.box.location.hash);
    check("list: the parts' marked slots are on the list too (G14)", slotsMarked(p), p.elOf("#pg-body").innerHTML.slice(0, 200));
    const link = p.elOf('[data-k="ap-t-c0001"]');
    link.focus();
    f["/api/approvals"] = apFacts(["c0001", "c0002", "c0003"]);
    await event(p);
    const a = p.doc.activeElement;
    check("list: a row's link keeps keyboard focus across a repaint", a && a.getAttribute("data-k") === "ap-t-c0001" && p.all("li[data-row]").length === 3, a ? a.localName + " " + a.getAttribute("data-k") : "none");
    const w0 = p.registry.writes.length;
    p.press("j");
    check("list: the walk's keys do nothing on the list: no repaint, no new address", p.registry.writes.length === w0 && p.box.location.hash === "#/approvals", p.registry.writes.length + " writes after " + w0 + " " + p.box.location.hash);
  }
  // f0588 final review F2: a walk address opened again applies its route again, whatever the list did in between
  {
    const f = facts(), p = await http("#/approvals/c0002", f);
    const head = () => p.elOf("#pg-body").textContent;
    const shows = id => p.box.location.hash === "#/approvals/" + id && head().includes("Title " + id);
    const go = async h => { p.go(h); await p.flush(); };
    check("walk again: opens on its ticket", shows("c0002"), p.box.location.hash);
    await go("#/approvals");
    p.run("LIVE.ap.idx = 0"); // what a theme button does
    await go("#/approvals/c0002");
    check("walk again: the same ticket opens after the list moved the walk's place", shows("c0002"), p.box.location.hash);
    await go("#/approvals");
    f["/api/approvals"] = apFacts(["c0001"]);
    await event(p);
    await go("#/approvals/c0002");
    check("walk again: a ticket that left meanwhile is said to be gone", /No ticket c0002 waits for your approval/.test(head()), p.box.location.hash + " " + head().slice(0, 200));
    check("walk again: no errors", !p.registry.errors.length, errs(p));
  }
  // f0588 final review F3: the list's holders follow the claims; a state answer that changes no holder writes nothing
  {
    const f = facts(), p = await http("#/approvals", f);
    const holder = () => p.elOf('li[data-row="c0002"] [data-fact="holder"]').textContent;
    check("list holders: none at first", /no worker/.test(holder()), holder());
    f["/api/state"] = { seq: 2, now: 2000, workers: [{ id: "w2", cli: "grok", state: "working", mode: "session", started: 1, heard: 2, can: [], holds: null }], claims: [{ unit: "c0002", worker: "w2", activity: "review", since: 3 }] };
    await event(p);
    check("list holders: a new claim shows on the list", /grok w2 \(review\)/.test(holder()), holder());
    const w0 = p.registry.writes.length;
    f["/api/state"] = Object.assign({}, f["/api/state"], { seq: 3, now: 3000, workers: [Object.assign({}, f["/api/state"].workers[0], { heard: 9 })] });
    await event(p);
    check("list holders: an answer that only differs in its times writes nothing", p.registry.writes.length === w0, p.registry.writes.length + " writes after " + w0);
    f["/api/state"] = { seq: 4, now: 4000, workers: [], claims: [] };
    await event(p);
    check("list holders: a released claim leaves the row", /no worker/.test(holder()), holder());
  }
  // f0588 final review round 2: each thing the list shows of a claim or a worker repaints it when it alone changes; the walk is left alone
  {
    const f = facts(), p = await http("#/approvals", f);
    const holder = () => p.elOf('li[data-row="c0002"] [data-fact="holder"]').textContent;
    const w = (id, cli) => ({ id, cli, state: "working", mode: "session", started: 1, heard: 2, can: [], holds: null });
    let seq = 1;
    const state = async (cli2, claim) => { seq++; f["/api/state"] = { seq, now: seq * 1000, workers: [w("w2", cli2), w("w3", "kimi")], claims: [Object.assign({ unit: "c0002", worker: "w2", activity: "review", since: 3 }, claim)] }; await event(p); };
    await state("grok", {});
    check("list holders: the claim to change is on the row", /grok w2 \(review\)/.test(holder()), holder());
    await state("grok", { worker: "w3" });
    check("list holders: a claim given to another worker", /kimi w3 \(review\)/.test(holder()), holder());
    await state("grok", {});
    await state("grok", { activity: "final-answer" });
    check("list holders: a claim moved to another activity", /grok w2 \(final-answer\)/.test(holder()), holder());
    await state("claude", { activity: "final-answer" });
    check("list holders: a worker whose CLI changes", /claude w2 \(final-answer\)/.test(holder()), holder());
    await state("claude", {});
    check("list holders: the claim that is about to move is on the row", /claude w2 \(review\)/.test(holder()), holder());
    await state("claude", { unit: "R0099" });
    check("list holders: a claim whose unit alone changes leaves the row", /no worker/.test(holder()), holder());
    await state("claude", { unit: "R0099", raft: "c0002" });
    check("list holders: a claim whose raft alone changes", /claude w2/.test(holder()), holder());
  }
  {
    const f = facts(), p = await http("#/approvals/c0002", f), w0 = p.registry.writes.length;
    f["/api/state"] = { seq: 2, now: 2000, workers: [{ id: "w2", cli: "grok", state: "working", mode: "session", started: 1, heard: 2, can: [], holds: null }], claims: [{ unit: "c0002", worker: "w2", activity: "review", since: 3 }] };
    await event(p);
    check("list holders: a claim made while the walk is open writes nothing", p.registry.writes.length === w0, p.registry.writes.length + " writes after " + w0);
  }
  // f0588 final review F4: a day that turns over shows on the next tick, with no new facts
  {
    const f = facts(), now = Math.floor(Date.now() / 1000);
    f["/api/units"].facts.units = [{ id: "c0001", kind: "ticket", title: "T", project: "p", state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "", members: [], depends_on: [], risk: "normal", since: now - 3 * 86400 - 60 }];
    const p = await http("#/approvals", f);
    const el = p.elOf('li[data-row="c0001"] [data-ldays]');
    check("list tick: the waited days at first", el.textContent === "3 days", el.textContent);
    el.setAttribute("data-ldays", String(now - 10 * 86400 - 60));
    p.tick(1);
    check("list tick: the tick rewrites the waited days (R12)", el.textContent === "10 days", el.textContent);
  }
  // F2: the parts' marked slots stay after Next, Previous, an outline link and a theme's Go
  {
    const p = await http("#/approvals/c0001");
    check("live approvals: the parts' slots are there, marked, on load", slotsMarked(p), p.elOf("#pg-body").innerHTML.slice(0, 300));
    p.click('[data-ap="next"]');
    check("live approvals: Next keeps the parts' marked slots", slotsMarked(p) && /2 of 2/.test(p.elOf("#pg-body").textContent));
    p.click('[data-ap="prev"]');
    check("live approvals: Previous keeps them", slotsMarked(p));
    p.click('[data-ap-go="1"]');
    check("live approvals: an outline link keeps them", slotsMarked(p));
    p.run("LIVE.ap.theme = 'alpha'"); p.click('[data-ap-go="0"]');
    p.click('[data-k="th-all"]');
    check("live approvals: a theme's Go keeps them", p.json("LIVE.ap.theme") === null && slotsMarked(p));
  }
  // F6: a surface registered with the Design's smallest spec ({ paint }) works, and a late register redraws rail, badge and view
  {
    const p = await http("#/board");
    check("register: Board starts simulated", /Board: simulated/.test(badge(p)), badge(p));
    try { p.run('LiveApp.result.register("board", { paint() { ensurePage("board-live"); document.getElementById("pg-body").innerHTML = "<p>live board</p>"; } })'); } catch (e) { p.registry.errors.push("register: " + e.message); }
    check("register: a late register paints the surface on screen", /live board/.test(p.elOf("#pg-body").innerHTML), p.elOf("#pg-body").innerHTML.slice(0, 200));
    check("register: a late register redraws the rail's count", p.elOf(".cov-n").textContent === "9/" + p.json("SURFACES.length"), p.elOf(".cov-n").textContent);
    check("register: a late register redraws the badge", /^Board: live(, banners off)?$/.test(badge(p)), badge(p));
    p.tick(2); await p.flush(); await new Promise(r => setImmediate(r));
    check("register: a spec with no err ticks without errors", !p.registry.errors.length && !rejected.length && /^Board: live(, banners off)?$/.test(badge(p)), errs(p) + " " + rejected.join(" | ") + " / " + badge(p));
    check("register: the mockup tag is hidden on it", p.elOf("#mocktag").hidden === true);
  }
  // final review 002, F1: a live part is drawn again by every paint of its surface (it follows Next, Previous and an event), and its
  // focused field gets its focus back; a mock part's slot is left as it is
  {
    const f = facts(), p = await http("#/approvals/c0001", f);
    p.run('globalThis.__calls = 0; LiveApp.result.register("approvals.actions", { part: r => { __calls++; return \'<p class="lp">actions for \' + location.hash + " " + (r && r.id) + \'</p><input data-k="lp-in" id="lp-in">\'; } })');
    const lp = () => p.elOf('#pg-body [data-slot="approvals.actions"] .lp').textContent;
    check("live part: drawn for the ticket on show", lp() === "actions for #/approvals/c0001 c0001", lp());
    const chat = p.elOf('[data-slot="approvals.chat"] #chat-in');
    p.click(chat); p.type("hi");
    p.click('[data-ap="next"]');
    check("live part: Next draws it again for the next ticket", lp() === "actions for #/approvals/c0002 c0002", lp());
    check("live part: the mock part beside it keeps its field (same element, its text)", chat.isConnected && chat.value === "hi" && p.elOf('[data-slot="approvals.chat"] #chat-in') === chat);
    p.click('[data-ap="prev"]');
    check("live part: Previous draws it again", lp() === "actions for #/approvals/c0001 c0001", lp());
    p.click("#lp-in");
    const n = p.json("__calls");
    f["/api/approvals"] = apFacts(["c0001", "c0002", "c0003"]);
    await event(p);
    check("live part: an event draws it again", p.json("__calls") > n, p.json("__calls") + " after " + n);
    check("live part: its focused field gets its focus back after the repaint", p.doc.activeElement.getAttribute("data-k") === "lp-in" && p.doc.activeElement.isConnected, p.doc.activeElement.outerHTML.slice(0, 120));
    check("live part: no errors", !p.registry.errors.length, errs(p));
  }
  // final review 002, F3: a repaint writes the slots again when they are not the surface's parts any more (one was taken away)
  {
    const p = await http("#/approvals/c0001");
    p.elOf('#pg-body [data-slot="approvals.chat"]').remove();
    p.click('[data-ap="next"]');
    check("paintBody: a repaint puts a missing part's slot back, marked", slotsMarked(p), p.elOf("#pg-body").innerHTML.slice(0, 200));
  }
  // final review 002, F3: a live painter that places no slot for a part gets it appended, and what it wrote is not written again
  {
    const row = '  { id: "stats", title: "Stats and the event feed", where: "rail", route: "#/stats", owner: "f0446" },\n';
    const p = await http("#/stats", null, { page: page.replace(row, row + '  { id: "stats.extra", title: "Extra", where: "under Stats", route: null, owner: null },\n') });
    check("withParts: the page holds the stats row the case adds a part after", page.includes(row));
    p.run('LiveApp.result.register("stats.extra", { part: () => "<p>extra</p>" });');
    p.run('LiveApp.result.register("stats", { paint() { ensurePage("stats-live"); document.getElementById("pg-body").innerHTML = \'<div class="st-root"><input data-k="st-in" id="st-in"></div>\'; globalThis.__in = document.getElementById("st-in"); } })');
    const b = p.elOf("#pg-body"), last = Array.from(b.children).find(x => x.getAttribute("data-slot") === "stats.extra");
    check("withParts: a part the painter did not place gets its slot, appended after what it wrote", !!last && /extra/.test(last.innerHTML) && Array.from(b.children).indexOf(last) > Array.from(b.children).indexOf(p.elOf(".st-root")), b.innerHTML.slice(0, 200));
    check("withParts: what the painter wrote is the same element after it (never written again)", p.elOf("#st-in") === p.box.__in && p.box.__in.isConnected);
  }
  // f0580 final review 001, F1 to F3 and F6 to F8: what the sequestered acceptance specs do not pin, pinned where the gate runs it
  {
    const mk = (id, p) => p.all('[data-mock-of="' + id + '"]')[0];
    const reader = (p, url) => { p.box.FileReader = function () { this.readAsText = f => { this.result = f.text; this.onload(); }; this.readAsDataURL = f => { this.result = url || "data:" + f.type + ";base64,AAAA"; this.onload(); }; }; };
    const fileOf = (name, type, body) => ({ name, type, size: (body || "x").length, text: body || "" });
    // F1 and F2: a file drag is stopped everywhere, taken on the area, and only data: pictures attach
    {
      const p = file("#/ideas"); reader(p);
      const area = () => p.elOf('[data-mock-of="ideas.attach"] [data-files]'), figs = () => p.all('[data-mock-of="ideas.attach"] [data-att]').length;
      const heading = p.elOf("#view h1, #view h2, #view h3");
      check("files: dragover on the area is prevented", p.fire("dragover", area(), { dataTransfer: { types: ["Files"], files: [] } }).defaultPrevented === true);
      check("files: a file dragged over anything else is prevented too (a missed drop must not open it)", p.fire("dragover", heading, { dataTransfer: { types: ["Files"], files: [] } }).defaultPrevented === true);
      check("files: a text drag over a heading is left alone", p.fire("dragover", heading, { dataTransfer: { types: ["text/plain"], files: [] } }).defaultPrevented === false);
      const n = figs();
      check("files: a file dropped outside the area is prevented and attaches nothing", p.fire("drop", heading, { dataTransfer: { types: ["Files"], files: [fileOf("s.png", "image/png")] } }).defaultPrevented === true && figs() === n);
      check("files: a text drop is not prevented", p.fire("drop", heading, { dataTransfer: { types: ["text/plain"], files: [] } }).defaultPrevented === false);
      check("files: a drop on the area is prevented", p.fire("drop", area(), { dataTransfer: { types: ["Files"], files: [fileOf("a.png", "image/png")] } }).defaultPrevented === true && figs() === n + 1);
      for (const [name, type] of [["a.gif", "image/gif"], ["a.webp", "image/webp"], ["a.jpg", "image/jpeg"]]) { p.fire("drop", area(), { dataTransfer: { types: ["Files"], files: [fileOf(name, type)] } }); check("files: " + name + " is attached", !!p.all('[data-mock-of="ideas.attach"] [data-att="' + name + '"]').length); }
      for (const bad of ["blob:http://x/1", "https://x/y.png"]) {
        const q = file("#/ideas"); reader(q, bad);
        q.fire("drop", q.elOf('[data-mock-of="ideas.attach"] [data-files]'), { dataTransfer: { types: ["Files"], files: [fileOf("u.png", "image/png")] } });
        check("files: a picture whose URL is " + bad.slice(0, 5) + " is refused, not attached", !q.all('[data-mock-of="ideas.attach"] [data-att]').length && /could not be read/.test(q.elOf('[data-mock-of="ideas.attach"]').textContent));
      }
    }
    // F2: triage checks fixes, a saved view's load sets its bucket
    {
      const p = file("#/ticket/f0578"), t = () => mk("ticket.triage", p);
      p.click('[data-mock-of="ticket.triage"] [data-k="tr-fixes"]'); p.type("zz9");
      p.click('[data-mock-of="ticket.triage"] [data-act="tr-save"]');
      check("triage: a fixes id that is not an id is named and refuses Save", /Fix the ids first: zz9/.test(t().textContent) && !/Saved: risk/.test(t().textContent), t().textContent.slice(0, 200));
      const q = file("#/stats");
      q.choose('[data-mock-of="stats.explorer"] #st-slice', "time"); q.choose('[data-mock-of="stats.explorer"] #st-bucket', "month");
      q.click('[data-mock-of="stats.explorer"] [data-st-load="Rework by tributary"]');
      const svg = () => q.elOf('[data-mock-of="stats.explorer"] svg[data-chart]').getAttribute("data-chart");
      check("stats: loading a saved view sets every selector, its bucket too", svg().split("|")[3] === "week", svg());
      check("stats: the chart has a legend naming first pass and rework", /First pass/.test(q.elOf('[data-mock-of="stats.explorer"] [data-legend="chart"]').textContent) && /Rework/.test(q.elOf('[data-mock-of="stats.explorer"] [data-legend="chart"]').textContent));
    }
    // F2: the one key, while composing, with the menu open, in a contentEditable; F3: with a passkey prompt open
    {
      const p = file("#/approvals"), drawer = () => p.elOf('[data-mock-of="approvals.rework"] [data-drawer]').getAttribute("data-drawer");
      p.press("r", { isComposing: true }); check("keys: r while composing does nothing", drawer() === "closed");
      p.click('#top [data-act="menu"]'); p.press("r"); check("keys: r with the menu open does nothing", drawer() === "closed");
      p.press("Escape");
      const ce = p.elOf('[data-mock-of="approvals.idea"] .pl-strip'); ce.isContentEditable = true; p.fire("keydown", ce, { key: "r" });
      check("keys: r in a contentEditable does nothing", drawer() === "closed"); ce.isContentEditable = false;
      p.click('[data-mock-of="approvals.passkey"] [data-act="pk-start"]');
      check("passkey: the prompt takes focus", p.doc.activeElement.getAttribute("data-k") === "pk-touch", p.doc.activeElement.outerHTML.slice(0, 100));
      p.press("r"); check("passkey: a key does nothing behind the open prompt", drawer() === "closed");
      p.press("Escape");
      check("passkey: Escape cancels the prompt and says nothing was signed", p.elOf('[data-mock-of="approvals.passkey"] [data-pk]').getAttribute("data-pk") === "cancelled" && /nothing was signed/.test(p.elOf('[data-mock-of="approvals.passkey"]').textContent));
      check("passkey: focus goes back to the control that opened it", p.doc.activeElement.getAttribute("data-k") === "pk-start", p.doc.activeElement.outerHTML.slice(0, 100));
      p.click('[data-mock-of="approvals.rework"] [data-act="rw-open"]');
      check("drawer: it takes focus into its note", p.doc.activeElement.getAttribute("data-k") === "rw-note", p.doc.activeElement.outerHTML.slice(0, 100));
      p.press("Escape");
      check("drawer: Escape closes it and focus returns to Send back", drawer() === "closed" && p.doc.activeElement.getAttribute("data-k") === "rw-open", p.doc.activeElement.outerHTML.slice(0, 100));
      // final review 002 F1: each inline prompt is followed by its own mark
      {
        const q = file("#/approvals"), K = id => '[data-mock-of="' + id + '"] ', fk = () => q.doc.activeElement.getAttribute("data-k");
        const pk = () => q.elOf(K("approvals.passkey") + "[data-pk]").getAttribute("data-pk"), dr = () => q.elOf(K("approvals.rework") + "[data-drawer]").getAttribute("data-drawer");
        q.click(K("approvals.rework") + '[data-act="rw-open"]');
        q.click(K("approvals.passkey") + '[data-act="pk-start"]');
        check("prompts: with the drawer open, the passkey prompt takes focus", fk() === "pk-touch" && dr() === "open", fk());
        q.click(K("approvals.passkey") + '[data-act="pk-cancel"]');
        check("prompts: cancelling the passkey with the drawer open gives focus back to its own opener", fk() === "pk-start" && dr() === "open", fk());
        q.click(K("approvals.passkey") + '[data-act="pk-start"]');
        q.press("Escape");
        check("prompts: Escape with both open closes only the one opened last, focus on its opener", pk() === "cancelled" && dr() === "open" && fk() === "pk-start", pk() + " " + dr() + " " + fk());
        q.press("Escape");
        check("prompts: the next Escape closes the drawer, focus on Send back", dr() === "closed" && fk() === "rw-open", dr() + " " + fk());
        q.click(K("approvals.passkey") + '[data-act="pk-start"]');
        q.click(K("approvals.rework") + '[data-act="rw-open"]');
        check("prompts: the drawer opened over the passkey prompt takes focus", fk() === "rw-note", fk());
        q.click(K("approvals.rework") + '[data-act="rw-cancel"]');
        check("prompts: cancelling the drawer with the passkey prompt open leaves focus on Send back, never the body", fk() === "rw-open" && pk() === "prompt", fk());
        q.click(K("approvals.passkey") + '[data-act="pk-touch"]');
        check("prompts: after Touch the key, focus is on the signed status", pk() === "signed" && q.doc.activeElement.hasAttribute("data-focus-rest"), q.doc.activeElement.outerHTML.slice(0, 80));
        const r = file("#/approvals");
        r.click(K("approvals.rework") + '[data-act="rw-open"]');
        r.click(K("approvals.guesses") + '[data-k="gpick-1"]');
        check("prompts: another act while the drawer is open does not pull focus into its note", /^gpick-/.test(r.doc.activeElement.getAttribute("data-k") || ""), r.doc.activeElement.getAttribute("data-k"));
      }
    }
    // F2 and F6: the Talk note comes before the hand-over, is empty on reopening and is cut at 300; ruled takes a G<n> only
    {
      const p = file("#/approvals");
      p.click('[data-mock-of="approvals.guesses"] [data-act="talk"]');
      const order = () => { const h = p.elOf("#pop").innerHTML; return h.indexOf("data-talk-note") > 0 && h.indexOf("data-talk-note") < h.indexOf('data-k="pop-term"'); };
      check("talk: the note comes before Open in terminal", order());
      p.run('MOCK.act("talk", "input", { talkNote: "1", value: "x".repeat(301) }, st.route)');
      check("talk: the note is cut at 300", /<textarea[^>]*>x{300}<\/textarea>/.test(p.json('MOCK.render("talk", st.route)')), "");
      p.press("Escape"); p.click('[data-mock-of="approvals.guesses"] [data-act="talk"]');
      check("talk: the note is empty when the popover opens again", /<textarea[^>]*><\/textarea>/.test(p.elOf("#pop").innerHTML), p.elOf("#pop").innerHTML.slice(0, 300));
      p.press("Escape");
      p.run('MOCK.tell("ruled", { tid: "d0331", g: "bogus", state: "approved" }, st.route); allMarks().forEach(redrawWhole)');
      const ap = () => p.elOf('[data-mock-of="approvals.actions"]').textContent + p.elOf('[data-mock-of="approvals.guesses"]').textContent;
      check("ruled: a g that is not G<n> is ignored by the strip and the guess cards (no Last ruling names it)", !/bogus/.test(ap()) && !p.all("[data-last-ruling]").length, ap().slice(0, 200));
    }
  }
  // seen in round 2: over http, before the first state, the pill says it is loading (never "not live yet", never a made-up count)
  {
    const p = H.loadPage({ dir, protocol: "http:", hash: "#/stats", live: true, facts: Object.assign(facts(), { "/api/state": undefined }) });
    const t = p.elOf("#top .live .lbl").textContent;
    check("pill: over http before the first state it says loading", t === "Workers: loading", t);
  }
  {
    const p = await http("#/stats", null, { after: (sc, box) => { if (sc.attrs.id === "shell") { const f0 = box.fetch; box.fetch = (u, i) => (u === "/api/state" ? Promise.reject(new Error("HTTP 503")) : f0(u, i)); } } });
    const t = p.elOf("#top .live .lbl").textContent;
    check("pill: over http with no state to be had it says it cannot reach the daemon", t === "Workers: cannot reach the daemon", t);
  }
  // F7: every live part of the surface on screen is refreshed, a top part as well as a body part
  {
    const p = await http("#/approvals");
    p.run('globalThis.__n = { f: 0, c: 0 }; LiveApp.result.register("approvals.filter", { part: () => "<p>filter</p>", refresh() { __n.f++; } }); LiveApp.result.register("approvals.chat", { part: () => "<p>chat</p>", refresh() { __n.c++; } });');
    check("parts: a late part register fills its slot", /<p>filter<\/p>/.test(p.elOf('#top [data-slot="approvals.filter"]').innerHTML) && /<p>chat<\/p>/.test(p.elOf('#pg-body [data-slot="approvals.chat"]').innerHTML));
    await event(p);
    const n = p.json("__n");
    check("parts: an event refreshes the top part and the body part once each", n.f === 1 && n.c === 1, JSON.stringify(n));
  }
  // F9: the stream state, a surface's error and the facts each surface asks for again
  {
    const es = { now: null };
    const p = await http("#/workers", null, { after: (s, box) => { if (s.attrs.id === "shell") box.EventSource = function () { this.readyState = 1; this.close = () => {}; es.now = this; }; } });
    es.now.onerror();
    check("badge: Workers says reconnecting when its stream drops", /^Workers: live, reconnecting/.test(badge(p)), badge(p));
    p.go("#/themes"); await p.flush();
    check("badge: a surface that needs no stream stays live without it", /^Themes: live(, banners off)?$/.test(badge(p)), badge(p));
    p.go("#/stats"); await p.flush();
    check("tag: a mock view after a live one shows the mockup tag again", p.elOf("#mocktag").hidden === false);
  }
  {
    const p = await http("#/themes", null, { after: (s, box) => { if (s.attrs.id === "shell") { const f0 = box.fetch; box.fetch = (u, i) => (u === "/api/themes" ? Promise.reject(new Error("HTTP 503")) : f0(u, i)); } } });
    check("badge: a surface's error reaches the badge (Themes cannot reach the daemon)", /^Themes: live, cannot reach the daemon/.test(badge(p)), badge(p));
  }
  {
    const p = await http("#/ticket/c0001");
    const n0 = p.registry.fetches.filter(x => x.url === "/api/units").length;
    await event(p);
    check("detail: an event asks for the units index again", p.registry.fetches.filter(x => x.url === "/api/units").length > n0);
  }
  {
    const f = facts(), p = await http("#/workers", f);
    f["/api/state"] = { seq: 2, now: 1000, workers: [{ id: "claude-9", cli: "claude", state: "working", mode: "session", started: 1, heard: 2, can: [], holds: null }], claims: [] };
    await event(p);
    check("workers: an event redraws the workers from the new state", p.elOf("#pg-body").innerHTML.includes("claude-9"));
  }
  // F11 (c): Coverage in a box with no registry lists the registered ids
  {
    const { box } = sandbox("http:");
    const pg = {};
    box.$ = s => (pg[s] = pg[s] || { innerHTML: "", scrollTop: 0 });
    box.st.view = "coverage"; box.st.route = { view: "coverage" };
    box.renderView();
    const b = (pg["#pg-body"] || {}).innerHTML || "";
    check("coverage: with no registry it lists the registered ids", /data-surface="workers"/.test(b) && /data-surface="coverage"/.test(b) && /8 of 8 surfaces are live/.test(b), b.slice(0, 300));
  }

  /* ---- the shell (from file://): keys, the dialog, the overlay, the menu, the clock, toasts */
  // F10: an empty hash is Approvals
  check("shell: an empty hash from file:// opens Approvals", file("").json("st.view") === "approvals");
  // F10 + F4: Escape closes the dialog, then the overlay, then the menu; Tab stays inside the dialog and the popover
  {
    const p = file("#/approvals");
    p.click('[data-mock-of="approvals.actions"] [data-act="sendback"]');
    check("dialog: the send-back dialog opens", p.elOf("#modal").hidden === false);
    /* the grid of #modal centres its one child, the dialog's mark: the mark takes the dialog's width (640 px, a wide one 900) and the
       dialog fills it, so the dialog is centred and the outline is its own (a layout the small DOM cannot measure: its rules are read) */
    const dlg = p.elOf("#modal").firstElementChild, css = page.replace(/\s+/g, "");
    check("dialog: one mark holds the dialog, sized as the dialog so the grid centres it", !!dlg && dlg.getAttribute("data-mock-of") === "approvals.actions" && dlg.querySelectorAll(".modal.wide").length === 1 &&
      css.includes("#modal>.mock-mark{width:min(640px,100%)}") && css.includes("#modal>.mock-mark:has(>.modal.wide){width:min(900px,100%)}") && css.includes("#modal>.mock-mark>.modal{width:100%}"), dlg ? dlg.outerHTML.slice(0, 160) : "none");
    /* a browser's Tab stops: of a radio group only its checked radio (final review 002, F3) */
    const fs1 = p.all("#modal button, #modal input, #modal select, #modal textarea").filter(e => !e.disabled && !(e.type === "radio" && !e.checked));
    check("dialog: it opens with focus in the message box, as today", p.doc.activeElement.id === "sb-msg", p.doc.activeElement.outerHTML.slice(0, 120));
    check("dialog: its first Tab stop is the checked stage, not the first radio", fs1[0].getAttribute("data-k") === "sbs-design" && fs1[0].checked, fs1[0].outerHTML.slice(0, 120));
    fs1[fs1.length - 1].focus();
    const e1 = p.press("Tab");
    check("dialog: Tab from its last control wraps to its first", e1.defaultPrevented && p.doc.activeElement === fs1[0], p.doc.activeElement.outerHTML.slice(0, 120));
    const e2 = p.press("Tab", { shiftKey: true });
    check("dialog: Shift+Tab from its first control wraps to its last", e2.defaultPrevented && p.doc.activeElement === fs1[fs1.length - 1]);
    p.press("Escape");
    check("keys: Escape closes the dialog", p.elOf("#modal").hidden === true);
    check("dialog: closing gives focus back to the control that opened it", p.doc.activeElement.getAttribute("data-k") === "sendback", p.doc.activeElement.outerHTML.slice(0, 120));
  }
  // final review 002, F2: the layer on top takes Tab and Escape, and each gives focus back to what opened it
  {
    const p = file("#/approvals");
    p.click('[data-mock-of="approvals.actions"] [data-act="sendback"]');
    p.click('#modal [data-act="sb-talk"]');
    const pop = p.elOf("#pop");
    check("layers: Talk from the dialog opens over it", pop.hidden === false && p.elOf("#modal").hidden === false);
    check("talk: it opens with focus on Copy, as today", p.doc.activeElement.getAttribute("data-k") === "pop-copy", p.doc.activeElement.outerHTML.slice(0, 120));
    p.click('#pop [data-k="pop-copy"]');
    check("talk: Copy says Copied, as today", /Copied/.test(p.elOf('#pop [data-k="pop-copy"]').textContent), p.elOf('#pop [data-k="pop-copy"]').textContent);
    const fs = p.all("#pop button, #pop select").filter(e => !e.disabled);
    fs[fs.length - 1].focus();
    const e = p.press("Tab");
    check("layers: Tab from the popover's last control stays in the popover, over the dialog", e.defaultPrevented && p.doc.activeElement === fs[0], p.doc.activeElement.outerHTML.slice(0, 120));
    p.press("Escape");
    check("layers: the first Escape closes the popover, not the dialog behind it", pop.hidden === true && p.elOf("#modal").hidden === false);
    check("layers: focus goes back to the dialog's Talk control", p.doc.activeElement.getAttribute("data-k") === "sb-talk", p.doc.activeElement.outerHTML.slice(0, 120));
    p.press("Escape");
    check("layers: the second Escape closes the dialog, focus back on Send back", p.elOf("#modal").hidden === true && p.doc.activeElement.getAttribute("data-k") === "sendback", p.doc.activeElement.outerHTML.slice(0, 120));
  }
  {
    /* the dialog closed under the popover (by its "Not yet", with the mouse): the popover's opener went with it, so focus goes to the
       dialog's own opener */
    const p = file("#/approvals");
    p.click('[data-mock-of="approvals.actions"] [data-act="sendback"]');
    p.click('#modal [data-act="sb-talk"]');
    p.click('#modal [data-act="close"]');
    check("layers: the dialog's Not yet closes it under the popover", p.elOf("#modal").hidden === true && p.elOf("#pop").hidden === false);
    p.elOf('#pop [data-k="pop-copy"]').focus();
    p.press("Escape");
    check("layers: then Escape closes the popover and focus goes to the dialog's opener", p.elOf("#pop").hidden === true && p.doc.activeElement.getAttribute("data-k") === "sendback", p.doc.activeElement.outerHTML.slice(0, 120));
  }
  {
    const p = file("#/tickets");
    const opener = p.all('[data-act="talk"]')[0], ok = opener.getAttribute("data-k");
    p.click(opener); p.click('#pop [data-act="term-open"]');
    check("layers: Open in terminal opens the terminal in the popover's place", p.elOf("#term").hidden === false && p.elOf("#pop").hidden === true && !!p.elOf('#term [data-mock-of="terminal"]').localName);
    p.press("Escape");
    check("layers: Escape on the terminal gives focus back to the Talk control", p.elOf("#term").hidden === true && p.doc.activeElement.getAttribute("data-k") === ok, p.doc.activeElement.outerHTML.slice(0, 120));
  }
  {
    const p = file("#/workers");
    p.go("#/worker/claude-66554@M5-Max"); p.runTimers(0);
    check("worker: the panel opens with focus on its close button, as today", p.doc.activeElement.getAttribute("data-k") === "wclose", p.doc.activeElement.outerHTML.slice(0, 120));
    p.press("Escape"); p.runTimers(0);
    /* today it went to the worker's row; the Workers view here is f0437's and has none, so to its heading, today's fallback */
    check("worker: Escape puts focus on the page's heading (no worker row here: today's fallback)", p.box.location.hash === "#/workers" && p.doc.activeElement === p.elOf("#pg-h h1"), p.doc.activeElement.outerHTML.slice(0, 120));
  }
  // final review 002, F3: the popover is placed again on resize and on scroll, goes above a control at the bottom edge, and a route
  // change closes it without moving focus
  {
    const p = file("#/tickets");
    const opener = p.all('[data-act="talk"]')[0], pop = p.elOf("#pop");
    p.click(opener);
    const at = (l, t) => { opener.getBoundingClientRect = () => ({ left: l, top: t, right: l + 100, bottom: t + 20, width: 100, height: 20, x: l, y: t }); };
    at(300, 100); p.resize({});
    check("talk: a resize places the popover again", pop.style.left === "300px" && pop.style.top === "128px", JSON.stringify(pop.style));
    at(500, 200); p.fire("scroll", p.doc.body);
    check("talk: a scroll places the popover again", pop.style.left === "500px" && pop.style.top === "228px", JSON.stringify(pop.style));
    at(500, 700); p.resize({});
    check("talk: a control at the bottom edge gets the popover above it", pop.style.top === "432px", JSON.stringify(pop.style));
    const n = p.registry.focuses.length;
    p.go("#/stats"); p.runTimers(0);
    check("talk: a route change closes it and moves no focus to its opener", pop.hidden === true && !p.registry.focuses.slice(n).some(x => /talk-/.test(x)), p.registry.focuses.slice(n).join(" "));
  }
  {
    const p = file("#/tickets");
    const opener = p.all('[data-act="talk"]')[0], ok = opener.getAttribute("data-k");
    p.click(opener);
    const pop = p.elOf("#pop");
    check("talk: the popover opens", pop.hidden === false && !!pop.querySelector('[data-mock-of="talk"]'));
    // F3: placed beside its opener and inside the window, as today (the harness's opener box is 0,0 to 100,20 in 1280 by 800; the
    // popover's own size is not measured there, so today's fallback 440 by 260 applies)
    check("talk: the popover is placed below its opener, inside the window", pop.style.left === "12px" && pop.style.top === "28px", JSON.stringify(pop.style));
    const fs2 = p.all("#pop button, #pop select").filter(e => !e.disabled);
    fs2[fs2.length - 1].focus();
    const e3 = p.press("Tab");
    check("talk: Tab from its last control wraps to its first", e3.defaultPrevented && p.doc.activeElement === fs2[0], p.doc.activeElement.outerHTML.slice(0, 120));
    p.press("Escape");
    check("keys: Escape closes the overlay", pop.hidden === true);
    check("talk: closing gives focus back to the Talk control that opened it", p.doc.activeElement.getAttribute("data-k") === ok, p.doc.activeElement.outerHTML.slice(0, 120));
    p.run('openOverlay("talk", { ref: "ticket:f0421" })');
    check("talk: opened with no control (from a dialog) it sits centred near the top", pop.style.left === "420px" && pop.style.top === "80px", JSON.stringify(pop.style));
    p.run("closeOverlay()");
  }
  {
    const p = file("#/stats");
    p.click('[data-act="menu"]');
    check("menu: it opens with focus on its first button", !!p.elOf(".ctl-menu").localName && p.elOf(".ctl-menu button") === p.doc.activeElement, p.doc.activeElement.outerHTML.slice(0, 120));
    p.press("Escape");
    check("keys: Escape closes the menu and gives focus back to its button", p.all(".ctl-menu").length === 0 && p.doc.activeElement.getAttribute("data-k") === "menu", p.doc.activeElement.outerHTML.slice(0, 120));
    // F10: one clock, and the menu's Reset sets it back to running at speed 1
    p.click('[data-act="sim-toggle"]'); p.click('[data-act="sim-speed"][data-v="4"]');
    const was = p.json("clk");
    p.click('[data-act="menu"]'); p.click('[data-act="ctl-reset"]');
    const now = p.json("clk");
    check("menu: Reset sets the clock back to running at speed 1", was.paused === true && was.speed === 4 && now.paused === false && now.speed === 1, JSON.stringify([was, now]));
    // F5: with no top part, a spacer keeps the worker pill, theme and menu at the right
    check("top: a view with no top part has the spacer", p.all("#top > .top-sp").length === 1 && p.all("#top > [data-slot]").length === 0);
    check("top: a view with a top part has its slot and no spacer", file("#/approvals").all("#top > .top-sp").length === 0);
  }
  {
    const p = file("#/worker/claude-66554@M5-Max");
    check("worker: the panel is open", !!p.elOf('[data-mock-of="worker"]').localName);
    p.press("Escape"); p.runTimers(0);
    check("keys: Escape closes the worker panel (its mark's Escape act)", p.box.location.hash === "#/workers", p.box.location.hash);
  }
  {
    const p = file("#/approvals");
    const box = p.elOf("#chat-in"), his = () => p.elOf('[data-mock-of="approvals.chat"]').textContent.split("hi").length;
    p.click(box); p.type("hi");
    const n0 = his();
    p.press("Enter", { shiftKey: true });
    check("keys: Shift+Enter in the chat does not send", p.elOf("#chat-in").value === "hi");
    p.press("Enter", { isComposing: true });
    check("keys: Enter while composing does not send", p.elOf("#chat-in").value === "hi");
    p.press("Enter");
    check("keys: Enter sends (the box is emptied and the text joins the thread)", p.elOf("#chat-in").value === "" && his() > n0);
  }
  {
    const p = file("#/stats");
    p.run('toast("<img src=x onerror=1>"); toast("<b>x</b>", "talk")');
    const t = p.elOf("#toasts").innerHTML;
    check("toast: its text is escaped, the shell's and a mark's", !/<img|<b>/.test(t) && t.includes("&lt;img"), t.slice(0, 300));
  }
  // F11 (b): focus goes back by data-k whatever the key holds
  {
    const p = file("#/stats");
    p.run('try { document.getElementById("pg-h").innerHTML = "<button data-k=\\"q&quot;k\\">q</button>"; document.querySelector("#pg-h button").focus(); withFocus(() => { document.getElementById("pg-h").innerHTML = "<button data-k=\\"q&quot;k\\">q</button>"; }); } catch (e) { console.error("withFocus: " + e.message); }');
    check("withFocus: a data-k holding a quote gets its focus back", p.doc.activeElement.getAttribute("data-k") === 'q"k' && !p.registry.errors.length, p.doc.activeElement.outerHTML + " " + errs(p));
  }
  await flowCases(H);
  await toolCases(H);
}
/* f0578 (final review 001, F8 and F11): the gate tool's own rules, each held by a case that breaks the page the way the review did and
   one that leaves it whole. They call the tool's exported rules on the page in memory (no copy of the app is written), so they are fast. */

/* f0579 (final review 001): the Flow, Designs, Rafts, reader and Ideas views as the shell and the gate tool see them. The sequestered
   acceptance tests cannot change, so what they let through (a wrong band, a fold that skips the bundling rule, a line that is not
   dashed, a reader that runs its lines together, a blank title) is held here, in a file the gate runs. */
async function flowCases(H) {
  const file = hash => H.loadPage({ dir, protocol: "file:", hash, live: true });
  const mark = (p, id) => p.all('[data-mock-of="' + id + '"]').filter(e => !e.classList.contains("toast"))[0];
  const q = (p, sel, id) => mark(p, id || "flow").querySelectorAll(sel);
  const at = (el, k) => el.getAttribute(k) || "";
  const px = (el, k) => { const m = new RegExp("(?:^|;)\\s*" + k + ":\\s*(-?[\\d.]+)px").exec(at(el, "style")); return m ? +m[1] : NaN; };
  const card = (p, id) => q(p, '.ws-card[data-node="' + id + '"]')[0];
  const box = c => { const h = c.parentNode && c.parentNode.classList && c.parentNode.classList.contains("ws-hull") ? c.parentNode : null; return { x: px(c, "left") + (h ? px(h, "left") : 0), y: px(c, "top") + (h ? px(h, "top") : 0), w: px(c, "width"), h: px(c, "height") }; };
  const insp = p => mark(p, "flow").querySelector(".ws-insp").textContent.replace(/\s+/g, " ");
  const picked = p => { const f = mark(p, "flow").querySelector(".ws-float"); return f ? f.textContent.replace(/\s+/g, " ") : ""; };
  const toasts = p => p.all("#toasts > *").map(t => t.textContent.replace(/\s+/g, " "));
  const members = (p, r) => q(p, '.ws-hull[data-node="' + r + '"] .ws-card[data-node]').map(c => at(c, "data-node"));
  const press = (p, id, key, extra) => { const c = card(p, id) || q(p, '[data-node="' + id + '"] .ws-rhead')[0]; c.focus(); return p.press(key, extra); };
  const css = (sel, from) => { const i = page.indexOf(sel + "{", from || 0); return i < 0 ? "" : page.slice(i, page.indexOf("}", i) + 1); };

  // F1: Enter and Space press a role="button" element of a mark, Shift picks; a native button is left to the browser; a field is never acted on
  {
    const p = file("#/flow");
    press(p, "c0553", "Enter");
    check("flow keys: Enter on a card selects it", /CHORE · c0553/.test(insp(p)) && card(p, "c0553").classList.contains("sel"), insp(p).slice(0, 120));
    check("flow keys: focus stays on the pressed card after the repaint", p.doc.activeElement.getAttribute("data-k") === "ws-card-c0553", p.doc.activeElement.outerHTML.slice(0, 100));
    const sp = press(p, "c0554", " ");
    check("flow keys: Space selects a card and does not scroll the page", /c0554/.test(insp(p)) && sp.defaultPrevented === true);
    press(p, "c0553", "Enter", { shiftKey: true });
    press(p, "c0554", " ", { shiftKey: true });
    check("flow keys: Shift+Enter and Shift+Space pick two tickets", /2 picked: c0553, c0554/.test(picked(p)), picked(p));
    press(p, "c0553", "Enter", { isComposing: true });
    press(p, "c0553", "Enter", { shiftKey: true, repeat: true });
    check("flow keys: a composing or repeated key picks nothing more", /2 picked/.test(picked(p)), picked(p));
    const zoom = () => q(p, '[data-act="zoom"][data-v="fit"]')[0].textContent.trim();
    const inBtn = q(p, '[data-act="zoom"][data-v="in"]')[0]; inBtn.focus(); p.press("Enter");
    check("flow keys: Enter on a native button is the browser's click, not the shell's (no double fire)", zoom() === "100%", zoom());
    p.click(inBtn);
    check("flow keys: the click on that button acts once", zoom() === "110%", zoom());
    press(p, "R0281", "Enter");
    check("flow keys: Enter on a raft header selects the raft", /RAFT · /.test(insp(p)) && /R0281/.test(insp(p)));
    const river = q(p, ".ws-river")[0]; river.focus(); p.press("Enter");
    check("flow keys: Enter on a river card opens the river's rollups", /TRIBUTARY/.test(insp(p)), insp(p).slice(0, 80));
    const ap = file("#/approvals"), box0 = ap.elOf("#chat-in");
    box0.focus(); ap.type(" "); ap.press("Enter", { shiftKey: true });
    check("flow keys: typing a space in a field is the field's, not a press", ap.elOf("#chat-in").value === " ", ap.elOf("#chat-in").value);
  }
  // F1: the inspector folds a ticket or the picked tickets into a raft under the drop's rules
  {
    const p = file("#/flow");
    p.click(card(p, "c0553"));
    check("fold: an open ticket's inspector offers Fold only into rafts a fold can succeed into (not the active ones)", q(p, '[data-act="fold"]').map(b => at(b, "data-raft")).join() === "R0281", q(p, '[data-act="fold"]').map(b => at(b, "data-raft")).join());
    p.click(q(p, '[data-act="fold"][data-raft="R0281"]')[0]);
    check("fold: a chore of another tributary folded into R0281 is refused for its tributary", toasts(p).join(" | ").endsWith("Not folded: a raft holds the tickets of one tributary.") && members(p, "R0281").join() === "f0339,f0562", toasts(p).join(" | ") + " / " + members(p, "R0281"));
    const fp = file("#/flow");
    const dtf = { data: {}, setData(k, v) { this.data[k] = v; }, getData(k) { return this.data[k]; }, effectAllowed: "", dropEffect: "" };
    const dragf = (pg, from, to) => { const s0 = q(pg, '[data-drag="' + from + '"]')[0], d0 = q(pg, '[data-drop="' + to + '"]')[0]; pg.fire("dragstart", s0, { dataTransfer: dtf }); pg.fire("dragover", d0, { dataTransfer: dtf }); pg.fire("drop", d0, { dataTransfer: dtf }); pg.fire("dragend", s0, { dataTransfer: dtf }); };
    dragf(fp, "f0567", "R0272");
    check("fold: a drop on an active raft is refused", toasts(fp).join(" | ").endsWith("Not folded: R0272 is active; stop it first."), toasts(fp).join(" | "));
    // each of the bundling rule's three reasons, exactly, on a new raft (a drop on a card) and on a fold (the inspector), with tickets the plan has
    const last = pg => toasts(pg).slice(-1)[0] || "";
    const reasons = [
      ["new raft, one type", pg => dragf(pg, "c0643", "f0640"), "Not bundled: a raft holds the tickets of one type."],
      ["new raft, one project", pg => dragf(pg, "f0640", "f0642"), "Not bundled: a raft holds the tickets of one project."],
      ["new raft, one tributary", pg => dragf(pg, "f0512", "f0482"), "Not bundled: a raft holds the tickets of one tributary."],
      ["fold, one tributary", pg => { pg.click(card(pg, "c0553")); pg.click(q(pg, '[data-act="fold"][data-raft="R0281"]')[0]); }, "Not folded: a raft holds the tickets of one tributary."],
      ["fold, one project", pg => { dragf(pg, "f0640", "f0641"); pg.click(card(pg, "f0642")); pg.click(q(pg, '[data-act="fold"][data-raft="R0290"]')[0]); }, "Not folded: a raft holds the tickets of one project."],
      ["fold, one type", pg => { dragf(pg, "f0446", "f0565"); pg.click(card(pg, "d0451")); pg.click(q(pg, '[data-act="fold"][data-raft="R0290"]')[0]); }, "Not folded: a raft holds the tickets of one type."],
    ];
    for (const [what, run, want] of reasons) { const pg = file("#/flow"); run(pg); check("rule: " + what + " is refused with exactly " + want.replace(/^Not \w+: /, ""), last(pg).endsWith(want), last(pg)); }
    const g = file("#/flow");
    g.click(card(g, "f0567"));
    g.click(q(g, '[data-act="fold"][data-raft="R0281"]')[0]);
    check("fold: a feature of the raft's project and tributary folds in as its last layer", members(g, "R0281").slice(-1)[0] === "f0567" && /Folded f0567 into R0281 \(\.\/zn fold R0281 f0567\)/.test(toasts(g).join(" ")), members(g, "R0281") + " " + toasts(g));
    const h = file("#/flow");
    h.fire("click", card(h, "f0567"), { shiftKey: true });
    h.fire("click", q(h, '.ws-hull[data-node="R0281"] .ws-rhead')[0], { shiftKey: true });
    check("fold: Shift-clicking a raft header keeps the picks and offers to fold them", /1 picked/.test(picked(h)) && q(h, '[data-act="foldpicked"][data-raft="R0281"]').length === 1, picked(h));
    h.click(q(h, '[data-act="foldpicked"]')[0]);
    check("fold: the picked tickets fold in and the picks are cleared", members(h, "R0281").slice(-1)[0] === "f0567" && picked(h) === "", members(h, "R0281") + " " + picked(h));
  }
  // F3: a Shift-click on what cannot be picked passes over it and keeps the picks
  {
    const p = file("#/flow");
    p.fire("click", card(p, "c0553"), { shiftKey: true });
    p.fire("click", card(p, "c0554"), { shiftKey: true });
    for (const [what, el] of [["a landed ticket", card(p, "c0522")], ["a ticket in a raft", card(p, "f0562")], ["a raft header", q(p, '.ws-hull[data-node="R0281"] .ws-rhead')[0]], ["a river", q(p, ".ws-river")[0]]]) {
      p.fire("click", el, { shiftKey: true });
      check("pick: a Shift-click on " + what + " keeps both picks", /2 picked: c0553, c0554/.test(picked(p)), picked(p));
    }
    const act = q(p, ".ws-card").map(c => at(c, "data-node")).find(id => /active/.test(card(p, id).textContent) && !q(p, '.ws-hull .ws-card[data-node="' + id + '"]').length);
    if (act) { p.fire("click", card(p, act), { shiftKey: true }); check("pick: a Shift-click on a ticket in flight keeps both picks", /2 picked/.test(picked(p)), act + " " + picked(p)); }
    p.fire("click", card(p, "c0553"), { shiftKey: true });
    check("pick: Shift-click on a picked ticket unpicks it", /1 picked: c0554/.test(picked(p)), picked(p));
  }
  // F2: a card is as tall as its content (the title's two lines whole), worked out from the page's own CSS
  {
    const p = file("#/flow"), title = css(".ws-title"), num = (rule, k) => { const m = new RegExp("(?:^|[{;])" + k + ":([\\d.]+)").exec(rule); return m ? +m[1] : NaN; };
    const lines = num(title, "-webkit-line-clamp"), fs = num(title, "font-size"), lh = num(title, "line-height");
    const card0 = css(".ws-card"), pad = /padding:(\d+)px/.exec(card0), gap = num(card0, "gap");
    const need = 2 * (+pad[1]) + 2 + 2 * gap + 1.6 * num(css(".ws-top"), "font-size") + lines * fs * lh + 1.6 * num(css(".ws-foot"), "font-size") + (num(css(".ws-tbar"), "height") + 7);
    const heights = new Set(q(p, ".ws-card").map(c => px(c, "height")));
    check("card: every card has one height", heights.size === 1, [...heights].join());
    check("card: the height holds padding, the top row, two title lines, the footer and the bar", [...heights][0] >= Math.ceil(need), "height " + [...heights][0] + " < " + need.toFixed(1));
    check("card: the title keeps its two lines (flex none, clamp 2)", /flex:none/.test(title) && lines === 2, title);
    const hull = q(p, ".ws-hull")[0], n = q(p, '.ws-hull[data-node="' + at(hull, "data-node") + '"] .ws-card').length;
    check("card: a hull is as tall as its header, its cards and the gaps between its layers", px(hull, "height") >= 40 + n * [...heights][0] + (n - 1) * 22, at(hull, "style"));
  }
  // F8: a river card ends inside its lane in every lens
  {
    const p = file("#/flow");
    for (const lens of ["time", "cost", "rework"]) {
      p.click(q(p, '[data-act="lens"][data-v="' + lens + '"]')[0]);
      const lanes = q(p, "path.ws-lane").map(l => +/ L [\d.]+ ([\d.]+) /.exec(at(l, "d"))[1]);
      const rivers = q(p, ".ws-river").map(r => px(r, "top") + px(r, "height"));
      check("river: in the " + lens + " lens every river card ends inside its lane", lanes.length === rivers.length && rivers.every((b, i) => b <= lanes[i]), rivers.join() + " vs " + lanes.join());
    }
  }
  // F5: bands, folding under the rule, backward lines, the reader's line breaks and a blank title
  {
    const p = file("#/flow"), cs = q(p, ".ws-card[data-node]"), by = {}, unit = {}, state = {};
    for (const c of cs) { const id = at(c, "data-node"); by[id] = { deps: at(c, "data-deps").split(" ").filter(Boolean), band: +at(c, "data-band") }; state[id] = (c.querySelector(".ws-st") || {}).textContent; }
    for (const h of q(p, ".ws-hull[data-node]")) for (const m of h.querySelectorAll(".ws-card[data-node]")) unit[at(m, "data-node")] = at(h, "data-node");
    const ub = {}, uOf = id => unit[id] || id, msOf = id => Object.keys(by).filter(k => uOf(k) === id);
    for (const id of Object.keys(by)) { const u = uOf(id); if (!ub[u]) ub[u] = by[id].band; }
    let bad = [];
    for (const u of Object.keys(ub)) {
      const ms = msOf(u), done = ms.every(m => state[m] === "done"), active = ms.some(m => state[m] === "active") || false;
      const want = done ? -1 : active ? 0 : Math.max(1, ...ms.flatMap(m => by[m].deps.filter(d => d in by && state[d] !== "done" && uOf(d) !== u).map(d => ub[uOf(d)] + 1)));
      if (want !== ub[u] && !(active && ub[u] === 0)) bad.push(u + " is in band " + ub[u] + ", want " + want);
    }
    check("bands: a unit sits one band after its latest open blocker (landed -1, in flight 0, workable 1)", bad.length === 0, bad.join("; "));
    const cols = new Set(); for (const c of cs) { const b = at(c, "data-band"); cols.add(b); }
    check("bands: the made-up plan spans Landed through After 4 steps", ["-1", "0", "1", "2", "3", "4", "5"].every(b => cols.has(b) || b === "5"), [...cols].join());
    // a drop on a raft goes through the bundling rule
    const dt = { data: {}, setData(k, v) { this.data[k] = v; }, getData(k) { return this.data[k]; }, effectAllowed: "", dropEffect: "" };
    const drag = (from, to) => { const s = q(p, '[data-drag="' + from + '"]')[0], d = q(p, '[data-drop="' + to + '"]')[0]; p.fire("dragstart", s, { dataTransfer: dt }); p.fire("dragover", d, { dataTransfer: dt }); p.fire("drop", d, { dataTransfer: dt }); p.fire("dragend", s, { dataTransfer: dt }); };
    drag("c0553", "R0281");
    check("drop: a chore of another tributary dropped on R0281 is refused by the bundling rule and the raft is unchanged", /Not folded: a raft holds the tickets of one tributary\./.test(toasts(p).join(" ")) && members(p, "R0281").join() === "f0339,f0562", toasts(p).join(" | "));
    // every line that runs backward is dashed, every forward line is not
    let back = 0;
    for (const e of q(p, "path.ws-edge")) {
      const a = box(card(p, at(e, "data-from"))), b = box(card(p, at(e, "data-to"))), isBack = b.x < a.x + a.w + 20;
      if (isBack) back++;
      if (e.classList.contains("back") !== isBack) bad.push(at(e, "data-edge") + (isBack ? " runs backward and is not marked back" : " is marked back and runs forward"));
    }
    check("lines: a line that runs backward is marked back, a forward line is not", back > 0 && bad.length === 0, back + " backward; " + bad.join("; "));
    check("lines: a back line is dashed by the page's CSS", /stroke-dasharray:\s*\d/.test(css(".ws-edge.back")), css(".ws-edge.back"));
  }
  // F7: no line passes through a card that is neither of its ends
  {
    const p = file("#/flow"), cards = q(p, ".ws-card[data-node]").map(c => [at(c, "data-node"), box(c)]);
    const hit = (pt, b) => pt[0] > b.x + 1 && pt[0] < b.x + b.w - 1 && pt[1] > b.y + 1 && pt[1] < b.y + b.h - 1;
    const through = [];
    for (const e of q(p, "path.ws-edge")) {
      const n = at(e, "d").match(/-?[\d.]+/g).map(Number), pts = [];
      for (let i = 0; i < n.length; i += 2) pts.push([n[i], n[i + 1]]);
      for (let i = 1; i < pts.length; i++) for (let t = 0; t <= 20; t++) {
        const pt = [pts[i - 1][0] + (pts[i][0] - pts[i - 1][0]) * t / 20, pts[i - 1][1] + (pts[i][1] - pts[i - 1][1]) * t / 20];
        for (const [id, b] of cards) if (id !== at(e, "data-from") && id !== at(e, "data-to") && hit(pt, b) && !through.includes(at(e, "data-edge") + " under " + id)) through.push(at(e, "data-edge") + " under " + id);
      }
    }
    check("lines: no line passes under a card that is neither its blocker nor its dependent", through.length === 0, through.join("; "));
  }
  // F5: the reader keeps its line breaks; a blank title is refused
  {
    const p = file("#/designs/c0553"), g = p.all('.rd-sec[data-sec="Guesses"] .rd-body')[0];
    check("reader: a section's body is shown with its line breaks (pre-wrap) and holds more than one line", /white-space:\s*pre-wrap/.test(css(".rd-body")) && !!g && g.textContent.indexOf("\n") > 0, css(".rd-body"));
    const n = file("#/ideas");
    n.click(n.elOf('[data-act="new"]'));
    const form = n.elOf("#modal form"); form.querySelector('[name="title"]').value = "   ";
    n.fire("submit", form);
    check("ideas: a title of spaces is refused", /Give the idea a title\./.test(n.elOf("#modal").textContent) && n.all(".ideas-card").length === 9, n.elOf("#modal").textContent.slice(0, 120));
  }
  // F13: a hover undoes only the dim a click gave, to each member's own colours (a landed card, an active raft and a lit card are never repainted)
  {
    const p = file("#/flow"), style = q(p, "style").map(t => t.textContent).join("\n"), rules = style.split("}").map(r => r.trim()).filter(Boolean);
    const pos = rules.filter(r => /\.ws-(card|hull)[^{]*\[data-in~="[^"]+"\]/.test(r.split("{")[0]) && !/:not\(/.test(r.split("{")[0]));
    check("hover restore: it exists for every focus", pos.length >= 7 * q(p, "[data-hv]").length / 2, pos.length + " rules");
    check("hover restore: every rule that restores a chain member is scoped to what a click dimmed (.dim)", pos.every(r => /\.ws-(card|hull)\.dim[.\[]/.test(r.split("{")[0])), pos.filter(r => !/\.dim[.\[]/.test(r.split("{")[0])).slice(0, 2).join(" ; "));
    check("hover restore: a landed card goes back to its own background, an active raft to its own border, a card to its type's edge", /\.ws-card\.dim\.done\[data-in~="c0522"\]\{background:var\(--surface-2\)\}/.test(style) && /\.ws-hull\.dim\.active\[data-in~="R0272"\]\{border-color:var\(--tm-active\)\}/.test(style) && /\.ws-card\.dim\.chore\[data-in~="c0553"\]\{border-left-color:var\(--chore\)\}/.test(style), "");
    check("hover restore: it never touches a lit card's colours (no restore rule sets border-top, -right or -bottom colours, or a lit class)", !pos.some(r => /lit-(up|down)|border-(top|right|bottom)-color|\.sel/.test(r)), "");
    p.click(card(p, "c0556"));
    const both = q(p, ".ws-card, .ws-hull").filter(e => e.classList.contains("dim") && ["lit-up", "lit-down", "sel"].some(c => e.classList.contains(c)));
    check("hover restore: after a click no card or hull is both dimmed and lit or selected", both.length === 0, both.map(e => at(e, "data-node")).join());
  }
  // F15: an act that selects asks the shell to bring the inspector into view; the shell does it only when it is (nearly) off screen and takes no focus
  {
    const proto = Object.getPrototypeOf(file("#/flow").elOf("body")), keep = proto.scrollIntoView, calls = [];
    proto.scrollIntoView = function (o) { calls.push(this.className + ":" + (o && o.block)); };
    try {
      const p = file("#/flow"); p.run("window.innerHeight = 100");
      const c = card(p, "c0553"); c.focus(); p.press("Enter");
      check("reveal: a pick scrolls the off-screen inspector into view, nearest", calls.length === 1 && /^ws-insp:nearest$/.test(calls[0]), calls.join());
      check("reveal: it takes no focus (the pressed card keeps it)", p.doc.activeElement.getAttribute("data-k") === "ws-card-c0553", p.doc.activeElement.outerHTML.slice(0, 80));
      calls.length = 0;
      p.click(q(p, '[data-act="zoom"][data-v="in"]')[0]);
      check("reveal: an act that selects nothing does not scroll", calls.length === 0, calls.join());
      const w = file("#/flow"); calls.length = 0;
      w.click(card(w, "c0553"));
      check("reveal: an inspector already on screen (beside the canvas) is not scrolled", calls.length === 0, calls.join());
    } finally { proto.scrollIntoView = keep; }
  }
  // F17: lines of different blockers do not lie on top of one another (no two share more than 40 px of one straight run)
  {
    const p = file("#/flow"), segs = [];
    for (const e of q(p, "path.ws-edge")) {
      const toks = at(e, "d").match(/[MLQC]|-?[\d.]+/g); let cur = null, i = 0;
      while (i < toks.length) {
        const c = toks[i++];
        if (c === "M") { cur = [+toks[i++], +toks[i++]]; }
        else if (c === "L") { const nx = [+toks[i++], +toks[i++]]; segs.push({ from: at(e, "data-from"), key: at(e, "data-edge"), a: cur, b: nx }); cur = nx; }
        else if (c === "Q") { i += 2; cur = [+toks[i++], +toks[i++]]; }
        else if (c === "C") { i += 4; cur = [+toks[i++], +toks[i++]]; }
        else i++;
      }
    }
    const overlap = [];
    for (let m = 0; m < segs.length; m++) for (let n = m + 1; n < segs.length; n++) {
      const A = segs[m], B = segs[n];
      if (A.from === B.from) continue;
      for (const [ix, iy] of [[0, 1], [1, 0]]) {
        if (A.a[ix] === A.b[ix] && B.a[ix] === B.b[ix] && Math.abs(A.a[ix] - B.a[ix]) < 1.5) {
          const lo = Math.max(Math.min(A.a[iy], A.b[iy]), Math.min(B.a[iy], B.b[iy])), hi = Math.min(Math.max(A.a[iy], A.b[iy]), Math.max(B.a[iy], B.b[iy]));
          if (hi - lo > 40) overlap.push(A.key + " and " + B.key + " share " + Math.round(hi - lo) + " px");
        }
      }
    }
    check("lines: lines of different blockers share no straight run longer than 40 px", segs.length > 50 && overlap.length === 0, overlap.slice(0, 4).join("; "));
  }
  // F6, F9, F10: the inspector stacks under 1180 px, the tables label their cells, hover wins over a click
  {
    check("narrow: under 1180 px Flow's inspector stacks below the canvas", /@media \(max-width:1180px\)\{[^}]*\.ws-wrap\{grid-template-columns:minmax\(0,1fr\)\}/.test(page), "");
    for (const [hash, id] of [["#/designs", "designs"], ["#/raftlist", "raftlist"]]) {
      const p = file(hash), heads = q(p, "thead th", id).map(t => t.textContent.trim()), rows = q(p, "tbody tr", id);
      check("table: every cell of " + hash + " carries its column's label (data-l) for the narrow layout", rows.length > 0 && rows.every(r => r.querySelectorAll("td").map(c => at(c, "data-l")).join("|") === heads.join("|")), heads.join("|") + " vs " + rows[0].querySelectorAll("td").map(c => at(c, "data-l")).join("|"));
    }
    const p = file("#/flow"), style = q(p, "style").map(s => s.textContent).join("\n");
    check("hover: a hover rule per focus restores what a click dimmed in the chain's cards and hulls", style.includes('.ws-card.dim[data-in~="c0522"]{border-style:solid') && style.includes('.ws-hull.dim[data-in~="R0281"]{border-style:solid'), "");
  }
  // F4: a token the colour rule measures against is needed itself; "missing" is a failure, never a skipped pair
  {
    const T = require("./app-surfaces.node.js"), run = pg => { const out = []; T.checkPage(pg, m => out.push(m)); return out.join("\n"); };
    check("tool: the page's colours pass the rule", !/FAIL colours/.test(run(page)), run(page));
    const noLine = run(page.replace(/--line-ui:#[0-9a-fA-F]{6};/g, ""));
    check("tool: a page with no --line-ui fails in both blocks", /FAIL colours --line-ui: missing from the root block/.test(noLine) && /FAIL colours --line-ui: missing from the dark block/.test(noLine), noLine);
    const noSurf = run(page.replace(/:root\{[^}]*\}/, b => b.replace(/--surface-2:#[0-9a-fA-F]{6};/, "")));
    check("tool: a page with no --surface-2 in :root fails", /FAIL colours --surface-2: missing from the root block/.test(noSurf), noSurf);
    for (const t of ["--bg", "--surface", "--tint"]) check("tool: a page with no " + t + " in the dark block fails", new RegExp("FAIL colours " + t + ": missing from the dark block").test(run(page.replace(/\[data-theme="dark"\]\{[^}]*\}/, b => b.replace(new RegExp(t + ":#[0-9a-fA-F]{6};"), "")))));
  }
}

async function toolCases(H) {
  const T = require("./app-surfaces.node.js");
  const cp = require("child_process");
  /* the repository whose tracker holds the owners: the second argument, else ZN_REPO_ROOT, else the nearest folder above the app (then
     above the working folder) that has a .trackers folder, so a copy of the app elsewhere is checked against the right tracker */
  const up = from => { for (let d = path.resolve(from); ; d = path.dirname(d)) { if (fs.existsSync(path.join(d, ".trackers"))) return d; if (path.dirname(d) === d) return null; } };
  const root = process.argv[3] || process.env.ZN_REPO_ROOT || up(dir) || up(process.cwd()) || path.resolve(dir, "..", "..");
  const kitText = /<script id="kit">([\s\S]*?)<\/script>/.exec(page)[1];
  const lines = a => a.join("\n");
  // (6) a third argument that is not a part is a usage error, never an "ok" that ran nothing
  const u = cp.spawnSync(process.execPath, [path.join(__dirname, "app-surfaces.node.js"), dir, root, "typo"], { encoding: "utf8", timeout: 30000 });
  check("tool: an unknown part is a usage error", u.status === 2 && !/^ok$/m.test(u.stdout), u.status + " " + u.stdout + u.stderr);
  // (2) and (3): the scripts as a browser runs them, and nothing else loaded or wired in the markup
  const stats = /<script data-mock="stats">[\s\S]*?<\/script>/.exec(page)[0];
  check("tool: the page's scripts break no script rule", T.scriptFails(page).length === 0, lines(T.scriptFails(page)));
  const commented = page.replace(stats, "<!-- " + stats + " -->");
  check("tool: a block inside an HTML comment never runs, and is not counted", /^FAIL script \d+: the data-mock="stats" block never runs in a browser \(it is inside an HTML comment\)/m.test(lines(T.scriptFails(commented))) &&
    T.browserScripts(commented).filter(x => x.s.attrs["data-mock"] === "stats").every(x => !x.runs), lines(T.scriptFails(commented)));
  check("tool: a block of type text/plain never runs", /^FAIL script \d+: the data-mock="stats" block never runs in a browser \(its type is "text\/plain"\)/m.test(lines(T.scriptFails(page.replace('<script data-mock="stats">', '<script type="text/plain" data-mock="stats">')))));
  check("tool: a block given twice fails", /^FAIL script \d+: a second data-mock="stats" block/m.test(lines(T.scriptFails(page.replace(stats, stats + "\n" + stats)))));
  check("tool: an external script other than live.js fails", /^FAIL script src https:\/\/cdn\.example\/x\.js:/m.test(lines(T.scriptFails(page.replace('<script src="live.js">', '<script src="https://cdn.example/x.js"></script>\n<script src="live.js">')))));
  check("tool: an inline handler in the markup fails", /^FAIL script onclick:/m.test(lines(T.scriptFails(page.replace('id="mocktag"', 'id="mocktag" onclick="x()"')))));
  // (5) every row is complete and an owner is a ticket id (a tracker folder's name is not)
  const f = H.loadPage({ dir, protocol: "file:" }), reg = f.json("SURFACES"), blockIds = f.json("MOCK.ids()");
  check("tool: the registry's rows pass", T.registryFails(reg, root).length === 0, lines(T.registryFails(reg, root)));
  const row = Object.assign({}, reg.find(r => r.id === "stats"));
  for (const o of ["done", "active", "../issues"]) check("tool: owner " + o + " is not a ticket", /^FAIL owner stats \(.* is not a ticket id\)/m.test(lines(T.registryFails([Object.assign({}, row, { owner: o })], root))));
  check("tool: a row with only id and route fails", /^FAIL registry ghost: no title, no where, no owner/m.test(lines(T.registryFails([{ id: "ghost", route: "#/ghost" }], root))), lines(T.registryFails([{ id: "ghost", route: "#/ghost" }], root)));
  // (1) a block run alone reaches neither the page, the clock nor a random source in its acts and hear, guarded by typeof or not
  const ctx = () => Object.freeze({ route: Object.freeze({ view: "stats", kind: null, id: null, x: null }), now: 0, owner: null, paused: false, speed: 1, narrow: Object.freeze({ chat: false, queue: false }) });
  const mk = body => 'MOCK.block("zz", () => { ' + body + " });";
  const actRun = body => { const B = T.alone(kitText, mk(body), "zz"), tells = []; const out = T.actFails(B, "zz", B.render(ctx()), ctx, tells); return { out: lines(out), hear: lines(T.hearFails(B, "zz", tells, ctx)) }; };
  check("tool: an act that writes to the page fails isolated", /^FAIL isolated zz: its act go it reached document/m.test(actRun("return { render: () => '<button data-act=\"go\">x</button>', act(n) { if (n === 'go') document.title = 'x'; } };").out));
  check("tool: an act behind a typeof guard fails isolated", /^FAIL isolated zz: its act go it reached window/m.test(actRun("return { render: () => '<button data-act=\"go\">x</button>', act() { if (typeof window !== 'undefined') window.x = 1; } };").out));
  check("tool: an act that asks the clock fails isolated", /^FAIL isolated zz: its act go it asked the clock/m.test(actRun("return { render: () => '<button data-act=\"go\">x</button>', act() { return { toast: String(Date.now()) }; } };").out));
  check("tool: a hear that asks a random source fails isolated", /^FAIL isolated zz: its hear ping it asked a random source/m.test(actRun("return { render: () => '<button data-act=\"go\">x</button>', act() { return { tell: [{ name: 'ping', data: {} }] }; }, hear() { return Math.random() > 0.5; } };").hear));
  check("tool: a submit and an Enter act are called too", /its act send it reached document/.test(actRun("return { render: () => '<textarea data-enter=\"send\"></textarea>', act(n) { if (n === 'send') document.x = 1; } };").out) &&
    /its act submit it reached document/.test(actRun("return { render: () => '<form data-form=\"f\"></form>', act(n) { if (n === 'submit') document.x = 1; } };").out));
  check("tool: an act that reads the shell's state (a name not its own) fails isolated", /^FAIL isolated zz: its act go names st, which is not its own/m.test(actRun("return { render: () => '<button data-act=\"go\">x</button>', act() { return { toast: st.view }; } };").out), actRun("return { render: () => '<button data-act=\"go\">x</button>', act() { return { toast: st.view }; } };").out);
  check("tool: a hear that reads a name not its own fails isolated", /^FAIL isolated zz: its hear ping names shellOnly/m.test(actRun("return { render: () => '<button data-act=\"go\">x</button>', act() { return { tell: [{ name: 'ping', data: {} }] }; }, hear() { return shellOnly(); } };").hear));
  check("tool: an act that throws on its made-up data is left to the block", actRun("return { render: () => '<button data-act=\"go\">x</button>', act(n, d) { return { toast: d.missing.length }; } };").out === "");
  let guarded = "";
  try { T.alone(kitText, mk("return { render: () => (typeof document !== 'undefined' ? document.title : '') + '<p>x</p>' };"), "zz").render(ctx()); } catch (e) { guarded = e.message; }
  check("tool: a render behind a typeof guard reaches the trap", guarded === "it reached document", guarded);
  {
    const B = T.alone(kitText, stats.replace(/^<script[^>]*>|<\/script>$/g, ""), "stats"), tells = [];
    check("tool: the page's stats block runs alone through its acts", T.actFails(B, "stats", B.render(ctx()), ctx, tells).length === 0);
  }
  // (4) the shell draws nothing made up around the view: #pg-h and the top bar hold only its chrome, the title or marks
  {
    const st = reg.find(r => r.id === "stats");
    const ok = H.loadPage({ dir, protocol: "file:", hash: "#/stats", live: true });
    check("tool: the shell's chrome passes from file://", T.chromeFails(ok, reg, blockIds, st).length === 0, lines(T.chromeFails(ok, reg, blockIds, st)));
    const ph = H.loadPage({ dir, protocol: "file:", hash: "#/stats", live: true });
    ph.run('document.getElementById("pg-h").innerHTML = "<p>3 tickets waiting</p>"');
    check("tool: made-up text in #pg-h fails unmarked", /^FAIL unmarked stats: .*#pg-h/m.test(lines(T.chromeFails(ph, reg, blockIds, st))));
    const tp = H.loadPage({ dir, protocol: "file:", hash: "#/stats", live: true });
    tp.run('document.getElementById("top").insertAdjacentHTML("beforeend", "<span>12 waiting</span>")');
    check("tool: made-up content in the top bar fails unmarked", /^FAIL unmarked stats: from file:\/\/ the top bar holds <span>/m.test(lines(T.chromeFails(tp, reg, blockIds, st))));
  }
  // live.js registers at install only, and a live view keeps its parts' slots after a click on each of its controls
  {
    const facts = T.stubFacts(reg);
    const p = H.loadPage({ dir, protocol: "http:", hash: "#/themes", live: true, facts }); await p.flush();
    const registered = p.json("Array.from(LiveApp.result.surfaces)");
    p.run('addEventListener("hashchange", () => LiveApp.result.register("board", { paint() {} }))');
    check("tool: a surface registered after a route change fails register-late", /^FAIL register-late board:/m.test(lines(await T.lateFails(p, reg, registered))));
    const q = H.loadPage({ dir, protocol: "http:", hash: "#/themes", live: true, facts }); await q.flush();
    check("tool: live.js registers nothing late", (await T.lateFails(q, reg, registered)).length === 0);
    const parts = ["approvals.actions", "approvals.chat"];
    const a = H.loadPage({ dir, protocol: "http:", hash: "#/approvals/c0001", live: true, facts: T.waitingFacts(facts) }); await a.flush();
    check("tool: live Approvals keeps its parts' slots after each click", (await T.slotFails(a, "approvals", parts, registered)).length === 0, lines(await T.slotFails(a, "approvals", parts, registered)));
    const b = H.loadPage({ dir, protocol: "http:", hash: "#/approvals/c0001", live: true, facts: T.waitingFacts(facts) }); await b.flush();
    b.run('document.addEventListener("click", e => { if (e.target.closest && e.target.closest("[data-ap]")) document.getElementById("pg-body").innerHTML = "<div class=\\"ap-root\\">x</div>"; })');
    check("tool: a click that drops the parts' slots fails slots", /^FAIL slots approvals: after a click on its control ap-(next|prev)/m.test(lines(await T.slotFails(b, "approvals", parts, registered))));
  }
  // F11 (a): the worker pill names the owner the registry gives the workers surface
  {
    const wrow = /(\{ id: "workers", [^}]*owner: )"f\d+"/;
    const p = H.loadPage({ dir, page: page.replace(wrow, '$1"f0999"'), protocol: "file:", hash: "#/stats" });
    check("pill: from file:// it names the registry's owner of workers", wrow.test(page) && p.elOf("#top .live .lbl").textContent === "Workers: f0999 not live yet", p.elOf("#top .live .lbl").textContent);
  }
  // F11 (e): the gate stage fails when any of its five runs fails, not only the first or the last
  {
    const gate = path.join(dir, "..", "check.sh");
    if (fs.existsSync(gate)) {
      const t = fs.readFileSync(gate, "utf8"), body = (/\napp_page\(\) \{\n([\s\S]*?)\n\}\n/.exec(t) || [])[1] || "";
      const runs = body.split("\n").filter(l => /^\s*node /.test(l));
      check("gate: the app page stage runs five checks and each run's failure fails it", runs.length === 5 && runs.every(l => /\|\| rc=1\s*$/.test(l)), runs.join("\n"));
    }
  }
}

if (typeof setImmediate !== "function") {
  process.exit(failed ? 1 : 0);
}
