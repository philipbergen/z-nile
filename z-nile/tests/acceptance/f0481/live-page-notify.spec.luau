--!strict
-- f0481 AC4: live.js updates the three refresh sentences, shows (N) in the tab title (0 -> no prefix),
-- shows desktop notifications only for newly appearing waiting keys after permission grant, focuses the ticket
-- in the Approvals walk on click, and shows "banners off" once in the badge line when unsupported/denied/dismissed.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local DIR = ".cache/f0481-page-notify"

local NODE_TEST = [=[
"use strict";
const req = require;
const fs = req("fs");
const path = req("path");
const vm = req("vm");

const appDir = process.argv[2];
const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
if (!escLine) { console.error("missing esc in index.html"); process.exit(1); }

let failed = 0;
function check(name, ok, detail) {
  if (!ok) { failed++; console.error("FAIL " + name + (detail ? ": " + detail : "")); }
}

function flush() { return new Promise(r => setImmediate(r)); }

function makeSandbox(opts) {
  const els = {};
  const listeners = { click: [] };
  const notifCalls = [];
  let focusCalls = 0;
  let esInstance = null;
  let apPayload = opts.initialAp;
  let thPayload = opts.initialTh;

  const doc = {
    title: "z-nile app",
    body: { appendChild(e) { if (e.id) els[e.id] = e; } },
    getElementById: id => els[id] || null,
    createElement: () => ({ dataset: {}, className: "", innerHTML: "", textContent: "", setAttribute() {} }),
    addEventListener(type, fn) { if (listeners[type]) listeners[type].push(fn); },
  };
  const box = {
    location: { protocol: opts.protocol || "http:", hash: opts.hash || "" },
    history: { replaceState(_s, _t, u) { box.location.hash = u; } },
    focus() { focusCalls++; },
    parseRoute() {
      const m = /^#\/approvals\/([^/?#]+)$/.exec(box.location.hash || "");
      return m ? { view: "approvals", kind: null, id: decodeURIComponent(m[1]) } : { view: "approvals", kind: null, id: null };
    },
    applyRoute() { box.routed = true; },
    console: { error() {} },
    st: { view: opts.view || "workers", route: {} },
    sim: { sel: "x" },
    NAV: [["workers", "robot", "Workers"], ["approvals", "inbox", "Approvals"]],
    WSTATE: { working: ["c-ok", "spark", "Working"], idle: ["c-trib", "moon", "Idle"], lost: ["c-risky", "alert", "Lost"] },
    esc: eval(escLine[1]),
    mono: s => '<span class="mono">' + box.esc(s) + "</span>",
    ic: n => '<svg class="' + n + '"/>',
    fmtDur: ms => Math.floor(ms / 1000) + " s",
    ptTime: () => "00:00:00",
    pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    $: () => ({ scrollTop: 0, innerHTML: "" }),
    $$: () => [],
    withFocus: f => f(),
    ensurePage() {},
    renderDetail() {},
    updateLive() {},
    queue: () => ({}),
    queueHtml: () => '<aside><h2 id="qph">Queue</h2></aside>',
    renderWorkers() {},
    renderView() {},
    liveText: () => ["sim", "0"],
    setInterval() {},
    setTimeout() {},
    addEventListener() {},
    document: doc,
    fetch(u) {
      let body = null;
      if (u === "/api/state") body = { seq: 1, now: 1, workers: [], claims: [] };
      else if (u === "/api/approvals") body = apPayload();
      else if (u === "/api/themes") body = thPayload();
      else body = { state: "ok", facts: { version: 1, at: 1, units: [] } };
      return Promise.resolve({
        ok: true,
        status: 200,
        headers: { get: () => null },
        text: () => Promise.resolve(JSON.stringify(body)),
        json: () => Promise.resolve(body),
      });
    },
    EventSource: function () {
      this.readyState = 1;
      esInstance = this;
    },
  };
  if (opts.notification !== undefined) {
    function FakeNotification(title, options) {
      this.title = title;
      this.options = options || {};
      this.close = () => {};
      notifCalls.push(this);
    }
    FakeNotification.permission = opts.notification.permission;
    FakeNotification.requestPermission = opts.notification.requestPermission;
    box.Notification = FakeNotification;
  }
  vm.createContext(box);
  box.globalThis = box;
  vm.runInContext(code, box);
  return {
    box,
    doc,
    els,
    notifCalls,
    getFocusCalls: () => focusCalls,
    setAp(v) { apPayload = () => v; },
    setTh(v) { thPayload = () => v; },
    pushStream() { if (esInstance && esInstance.onmessage) esInstance.onmessage({ data: "{}" }); },
    clickShowBanners() {
      const target = { closest: sel => (sel === "[data-banners]" ? { dataset: { banners: "ask" } } : null) };
      for (const fn of listeners.click) fn({ target });
    },
  };
}

const apOne = (id, hash) => ({
  state: "ok",
  facts: {
    version: 2, at: 5, run: "20261129T010203Z-a1b2", scope: "",
    themes: [{ id: "alpha", title: "Alpha", purpose: "", rafts: [{ id: "R0001", title: "R1", single: false, tickets: [{ id, title: "Title " + id, hash, why: "no approval (1 guesses)", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], guesses: [], reviews: [], links: {} }] }] }],
  },
});
const apTwo = {
  state: "ok",
  facts: {
    version: 2, at: 6, run: "20261129T010204Z-a1b2", scope: "",
    themes: [{ id: "alpha", title: "Alpha", purpose: "", rafts: [{ id: "R0001", title: "R1", single: false, tickets: [
      { id: "c0001", title: "Title c0001", hash: "h1", why: "no approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], guesses: [], reviews: [], links: {} },
      { id: "c0003", title: "Title c0003", hash: "h3", why: "changed: design", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], guesses: [], reviews: [], links: {} },
    ] }] }],
  },
};
const apEmpty = { state: "ok", facts: { version: 2, at: 7, run: "", scope: "", themes: [] } };
const thDupOwner = {
  state: "ok",
  facts: {
    version: 1, at: 5, live: true, approvalsAt: 5, approvalsScope: "",
    themes: [
      { id: "alpha", title: "Alpha", purpose: "", counts: {}, workers: [], units: [{ id: "R0002", title: "Blocked", stage: "design", phase: "owner", holder: "" }] },
      { id: "beta", title: "Beta", purpose: "", counts: {}, workers: [], units: [{ id: "R0002", title: "Blocked", stage: "design", phase: "owner", holder: "" }] },
    ],
  },
};
const thEmpty = { state: "ok", facts: { version: 1, at: 7, live: true, approvalsAt: 7, approvalsScope: "", themes: [] } };

(async () => {
  // 1. Refresh sentences (checked when separate themes/approvals views exist)
  {
    const s = makeSandbox({ initialAp: () => apEmpty, initialTh: () => thEmpty });
    const R = s.box.LiveApp.make({ esc: s.box.esc, mono: s.box.mono, ic: s.box.ic, WSTATE: s.box.WSTATE, fmtDur: s.box.fmtDur, ptTime: s.box.ptTime, pl: s.box.pl, now: () => 10000 });
    if (R.themes && typeof R.themes.view === "function") {
      const tv = R.themes.view({ resp: thDupOwner, err: null, now: 10000 });
      check("themes view sentence updated", !tv.includes("run it again to refresh them") && tv.includes("board refresh"), tv.slice(0, 600));
    }
    if (R.approvals && typeof R.approvals.view === "function") {
      const av = R.approvals.view({ resp: apOne("c0001", "h1"), err: null, idx: 0, stage: "design", msg: "", themes: thEmpty, now: 10000 });
      check("approvals sub sentence updated", !av.includes("run it again to refresh") && av.includes("board refresh"), av.slice(0, 600));
      const ae = R.approvals.view({ resp: apEmpty, err: null, idx: 0, stage: "design", msg: "", themes: thEmpty, now: 10000 });
      check("approvals empty sentence updated", !ae.includes("When a worker finishes a ticket that needs you, run") && ae.includes("board refresh"), ae.slice(0, 600));
    }
  }

  // 2. Title count, grant flow, baseline suppression, dedupe, click focus
  {
    let perm = "default";
    const s = makeSandbox({
      initialAp: () => apOne("c0001", "h1"),
      initialTh: () => thDupOwner,
      notification: {
        get permission() { return perm; },
        requestPermission() { perm = "granted"; return Promise.resolve("granted"); },
      },
    });
    await flush(); await flush();
    check("title shows deduped count (2)", s.doc.title.startsWith("(2) "), s.doc.title);
    check("no banner for initial fetch keys", s.notifCalls.length === 0);
    check("Show banners button rendered when permission is default", s.els.srcbadge.innerHTML.includes("Show banners"), s.els.srcbadge.innerHTML);

    s.clickShowBanners();
    await flush(); await flush();
    check("granting permission still does not notify initial keys", s.notifCalls.length === 0);

    s.setAp(apTwo);
    s.pushStream();
    await flush(); await flush();
    check("title updates to (3)", s.doc.title.startsWith("(3) "), s.doc.title);
    check("exactly 1 notification for newly appearing c0003", s.notifCalls.length === 1 && s.notifCalls[0].title.includes("c0003") && String(s.notifCalls[0].options.body || "").includes("changed: design"), JSON.stringify(s.notifCalls));

    // Another SSE message with unchanged waiting keys must not notify again
    s.pushStream();
    await flush(); await flush();
    check("no duplicate notification on second stream message", s.notifCalls.length === 1);

    // Click notification focuses tab and navigates to the waiting ticket
    if (s.notifCalls[0] && s.notifCalls[0].onclick) s.notifCalls[0].onclick();
    check("clicking notification focuses tab and navigates to c0003", s.getFocusCalls() === 1 && s.box.location.hash.includes("c0003"), s.box.location.hash);

    // Contract hash change triggers one new notification
    s.setAp(apOne("c0003", "h4"));
    s.setTh(thEmpty);
    s.pushStream();
    await flush(); await flush();
    check("hash change notifies once", s.notifCalls.length === 2 && s.doc.title.startsWith("(1) "), s.doc.title);

    // Zero waiting removes (N) prefix
    s.setAp(apEmpty);
    s.pushStream();
    await flush(); await flush();
    check("zero waiting clears title count", s.doc.title === "z-nile app", s.doc.title);
  }

  // 3. Unsupported, denied, and dismissed states
  {
    const noApi = makeSandbox({ initialAp: () => apOne("c0001", "h1"), initialTh: () => thEmpty });
    await flush(); await flush();
    check("no Notification API: title count kept and badge says banners off once", noApi.doc.title.startsWith("(1) ") && (noApi.els.srcbadge.innerHTML.match(/banners off/g) || []).length === 1, noApi.els.srcbadge.innerHTML);

    const denied = makeSandbox({
      initialAp: () => apOne("c0001", "h1"),
      initialTh: () => thEmpty,
      notification: { permission: "denied", requestPermission: () => Promise.resolve("denied") },
    });
    await flush(); await flush();
    check("denied: no banner, title count kept, badge says banners off once", denied.notifCalls.length === 0 && denied.doc.title.startsWith("(1) ") && (denied.els.srcbadge.innerHTML.match(/banners off/g) || []).length === 1, denied.els.srcbadge.innerHTML);

    const dismissed = makeSandbox({
      initialAp: () => apOne("c0001", "h1"),
      initialTh: () => thEmpty,
      notification: { permission: "default", requestPermission: () => Promise.resolve("default") },
    });
    await flush(); await flush();
    dismissed.clickShowBanners();
    await flush(); await flush();
    dismissed.setAp(apTwo);
    dismissed.pushStream();
    await flush(); await flush();
    check("dismissed: no banner, title count kept, badge says banners off once", dismissed.notifCalls.length === 0 && dismissed.doc.title.startsWith("(2) ") && (dismissed.els.srcbadge.innerHTML.match(/banners off/g) || []).length === 1, dismissed.els.srcbadge.innerHTML);
  }

  process.exit(failed ? 1 : 0);
})();
]=]

return t.spec("f0481 live.js refresh sentences, title count, and desktop banners", function(it)
	it("passes all page notification and refresh-sentence assertions in node", function()
		if not nodecheck.ok() then
			return
		end
		local home = fixture.physical(".") :: string
		if fs.isDir(DIR) then
			fs.removeDir(DIR)
		end
		fs.writeDir(DIR)
		local script = `{DIR}/check.js`
		fs.writeFile(script, NODE_TEST)
		local r = process.exec("node", { script, `{home}/app` })
		fs.removeDir(DIR)
		if not r.ok then
			error(`live-page-notify node harness failed:\n{r.stdout}{r.stderr}`, 0)
		end
	end)
end)
