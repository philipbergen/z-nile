--!strict
-- f0851: Grand Plan UI Units index and Themes facts banners show live loading/progress indicators
-- during active states (loading, warming, refreshing, building) and switch to concise terminal copy
-- with reason and retry action only after confirmed terminal absence or error.
local fixture = require("@tests/lib/fixture")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local NODE_SCRIPT = [[
"use strict";
const assert = loadMod("assert");
const vm = loadMod("vm");
const appDir = process.argv[1];
const harnessPath = process.argv[2];
const H = loadMod(harnessPath);

const NOW_ISO = "2026-12-31T12:00:00Z";
const NOW_MS = Date.parse(NOW_ISO);
const NOW_S = NOW_MS / 1000;

function okApprovals() {
  return { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", projects: ["z-nile"], themes: [], questions: [] } };
}
function okUnits() {
  return {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc1234", sig: "s1", dropped: 0, withdrawn_cut: 0,
      units: [{ id: "f0851", kind: "ticket", title: "Progress indicators", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy" }],
    },
  };
}
function okThemes() {
  return {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc1234", dropped: 0,
      themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] }],
    },
  };
}
function baseFacts(over) {
  return Object.assign({
    "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
    "/api/units": okUnits(),
    "/api/themes": okThemes(),
    "/api/approvals": okApprovals(),
  }, over || {});
}
function pinNow(p, ms) {
  p.box.Date = class extends Date {
    constructor(...a) { super(...(a.length ? a : [ms])); }
    static now() { return ms; }
  };
  return p;
}
function bannerHtmlOf(html) {
  const m = /<div class="gv-banners">[\s\S]*?<\/div>(?=<div class="gv-toolbar">)/.exec(html);
  return m ? m[0] : "";
}
function extractSourceBanner(html, src) {
  const re = new RegExp('<div[^>]*data-banner-source="' + src + '"[^>]*>[\\s\\S]*?<\\/div>');
  const m = re.exec(html);
  return m ? m[0] : "";
}
function defer() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}
function jsonResp(obj, status, etag) {
  const body = JSON.stringify(obj);
  const st = status || 200;
  return {
    ok: st >= 200 && st < 300,
    status: st,
    headers: { get: k => (String(k).toLowerCase() === "etag" ? (etag || "") : "") },
    text: async () => body,
    json: async () => JSON.parse(body),
  };
}

async function main() {
  // 1. Pure helper tests: active vs terminal states, parity, XSS escaping, malformed ok, fail-closed unknown state.
  const h = pinNow(H.loadPage({ dir: appDir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: baseFacts() }), NOW_MS);
  await h.flush();
  const R = vm.runInContext(
    "LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => " + NOW_MS + " })",
    h.box
  );

  assert.strictEqual(typeof R.plan.renderBanners, "function", "R.plan.renderBanners must be exported");
  assert.strictEqual(typeof R.plan.isActiveSourceState, "function", "R.plan.isActiveSourceState must be exported");
  assert.strictEqual(typeof R.plan.isUnitsOk, "function", "R.plan.isUnitsOk must be exported");
  assert.strictEqual(typeof R.plan.isThemesOk, "function", "R.plan.isThemesOk must be exported");
  assert.strictEqual(R.plan.isUnitsOk(okUnits()), true, "isUnitsOk accepts valid units payload");
  assert.strictEqual(R.plan.isUnitsOk({ state: "ok", facts: null }), false, "isUnitsOk rejects null facts");
  assert.strictEqual(R.plan.isUnitsOk({ state: "ok", facts: {} }), false, "isUnitsOk rejects missing units array");
  assert.strictEqual(R.plan.isThemesOk(okThemes()), true, "isThemesOk accepts valid themes payload");
  assert.strictEqual(R.plan.isThemesOk({ state: "ok", facts: null }), false, "isThemesOk rejects null facts");
  assert.strictEqual(R.plan.isThemesOk({ state: "ok", facts: {} }), false, "isThemesOk rejects missing themes array");

  // Both ok -> no banner
  const mOk = R.plan.buildModel({ unitsResp: okUnits(), themesResp: okThemes(), approvalsResp: okApprovals(), stateResp: { seq: 1, now: NOW_S, workers: [], claims: [] }, nowMs: NOW_MS });
  assert.strictEqual(R.plan.renderBanners(mOk), "", "ok sources render no banners");
  assert.strictEqual(bannerHtmlOf(R.plan.renderShell(mOk)), "", "renderShell renders no banners when both sources are ok");

  // Null responses (before first response arrives) -> active loading, not absent
  const mNull = R.plan.buildModel({ unitsResp: null, themesResp: null, approvalsResp: okApprovals(), stateResp: { seq: 1, now: NOW_S, workers: [], claims: [] }, nowMs: NOW_MS });
  assert.strictEqual(mNull.unitsStatus, "loading", "null unitsResp classifies as loading");
  assert.strictEqual(mNull.themesState, "loading", "null themesResp classifies as loading");
  const nullBanners = R.plan.renderBanners(mNull);
  for (const src of ["units", "themes"]) {
    const b = extractSourceBanner(nullBanners, src);
    assert.ok(b.includes('data-banner-kind="active"'), src + " null banner must be active");
    assert.ok(b.includes('aria-busy="true"'), src + " null banner must set aria-busy=true");
    assert.ok(b.includes("gv-banner-spin"), src + " null banner must include spinner");
    assert.ok(b.includes("gv-banner-bar"), src + " null banner must include progress bar");
    assert.ok(!/\babsent\b|\bunavailable\b/i.test(b), src + " loading banner must not say absent/unavailable: " + b);
    assert.ok(!b.includes("lv-err"), src + " loading banner must not use lv-err error styling: " + b);
  }

  // All 4 active backend states: loading, warming, refreshing, building (including case/whitespace, phase, startedAt, retryIn, determinate progress)
  for (const st of ["loading", "warming", "refreshing", "building"]) {
    const stateVal = st === "building" ? " Building " : st;
    const mAct = R.plan.buildModel({
      unitsResp: { state: stateVal, phase: "Scanning tracker", startedAt: NOW_S - 12, retryIn: 5, progress: 42 },
      themesResp: { state: st, phase: "Hydrating themes", started_at: NOW_S - 75 },
      unitsMeta: { busy: false, err: "", old: false, startedAt: null, attempts: 1 },
      themesMeta: { busy: true, err: "", startedAt: null, attempts: 2 },
      approvalsResp: okApprovals(),
      stateResp: { seq: 1, now: NOW_S, workers: [], claims: [] },
      nowMs: NOW_MS,
    });
    assert.strictEqual(mAct.unitsStatus, st, "unitsStatus normalized for " + st);
    assert.strictEqual(mAct.themesState, st, "themesState normalized for " + st);
    const out = R.plan.renderBanners(mAct);
    assert.strictEqual(bannerHtmlOf(R.plan.renderShell(mAct)), out, "renderShell uses renderBanners identically for " + st);
    const ub = extractSourceBanner(out, "units");
    assert.ok(ub.includes('data-banner-kind="active"') && ub.includes('data-banner-state="' + st + '"'), "units active state " + st);
    assert.ok(ub.includes("Scanning tracker"), "units phase displayed for " + st);
    assert.ok(ub.includes('data-lsince="' + (NOW_S - 12) + '"') && ub.includes("12 s"), "units elapsed displayed for " + st);
    assert.ok(ub.includes("retrying in 5 s"), "units retryIn displayed for " + st);
    assert.ok(ub.includes('aria-valuenow="42"') && ub.includes("width:42%"), "units determinate progress displayed for " + st);
    assert.ok(!/\babsent\b|\bunavailable\b/i.test(ub), "units active banner must not say absent/unavailable");

    const tb = extractSourceBanner(out, "themes");
    assert.ok(tb.includes('data-banner-kind="active"') && tb.includes('data-banner-state="' + st + '"'), "themes active state " + st);
    assert.ok(tb.includes("Hydrating themes"), "themes phase displayed for " + st);
    assert.ok(tb.includes('data-lsince="' + (NOW_S - 75) + '"') && tb.includes("1 m 15 s"), "themes elapsed displayed for " + st);
    assert.ok(tb.includes("attempt 2"), "themes attempt count displayed for " + st);
    assert.ok(tb.includes("is-indeterminate"), "themes omits progress -> indeterminate bar");
  }

  // Confirmed terminal states: absent, unavailable, unreadable, error, unknown, malformed ok, fetch error overriding active
  const termCases = [
    { name: "absent", unitsResp: { state: "absent", why: "Run ./zn board" }, themesResp: { state: "absent", why: "No themes file" }, unitsMeta: {}, themesMeta: {}, wantU: "absent", wantT: "absent", wantUMsg: "Run ./zn board", wantTMsg: "No themes file" },
    { name: "unavailable", unitsResp: { state: "unavailable", why: "Index disabled" }, themesResp: { state: "unavailable", why: "Themes off" }, unitsMeta: {}, themesMeta: {}, wantU: "unavailable", wantT: "unavailable", wantUMsg: "Index disabled", wantTMsg: "Themes off" },
    { name: "unreadable", unitsResp: { state: "unreadable", why: "Corrupt JSON" }, themesResp: { state: "unreadable", why: "Bad shape" }, unitsMeta: {}, themesMeta: {}, wantU: "unreadable", wantT: "unreadable", wantUMsg: "Corrupt JSON", wantTMsg: "Bad shape" },
    { name: "malformed-ok", unitsResp: { state: "ok", facts: null }, themesResp: { state: "ok", facts: {} }, unitsMeta: {}, themesMeta: {}, wantU: "unreadable", wantT: "unreadable", wantUMsg: "unreadable", wantTMsg: "unreadable" },
    { name: "fetch-err-on-null", unitsResp: null, themesResp: null, unitsMeta: { err: "HTTP 500" }, themesMeta: { err: "Network down" }, wantU: "error", wantT: "error", wantUMsg: "HTTP 500", wantTMsg: "Network down" },
    { name: "fetch-err-overrides-active", unitsResp: { state: "building", phase: "Parsing" }, themesResp: { state: "warming" }, unitsMeta: { busy: false, err: "HTTP 503" }, themesMeta: { busy: false, err: "Timed out" }, wantU: "error", wantT: "error", wantUMsg: "HTTP 503", wantTMsg: "Timed out" },
    { name: "unknown-fails-closed", unitsResp: { state: "paused", why: "Maintenance" }, themesResp: { state: "frozen", why: "Snapshot" }, unitsMeta: {}, themesMeta: {}, wantU: "paused", wantT: "frozen", wantUMsg: "Maintenance", wantTMsg: "Snapshot" },
    { name: "old-daemon", unitsResp: null, themesResp: { state: "absent" }, unitsMeta: { old: true }, themesMeta: {}, wantU: "old", wantT: "absent", wantUMsg: "older than the page", wantTMsg: "absent" },
  ];
  for (const tc of termCases) {
    const m = R.plan.buildModel({
      unitsResp: tc.unitsResp,
      themesResp: tc.themesResp,
      unitsMeta: tc.unitsMeta,
      themesMeta: tc.themesMeta,
      approvalsResp: okApprovals(),
      stateResp: { seq: 1, now: NOW_S, workers: [], claims: [] },
      nowMs: NOW_MS,
    });
    assert.strictEqual(m.unitsStatus, tc.wantU, tc.name + " unitsStatus");
    assert.strictEqual(m.themesState, tc.wantT, tc.name + " themesState");
    const out = R.plan.renderBanners(m);
    assert.strictEqual(bannerHtmlOf(R.plan.renderShell(m)), out, tc.name + " renderShell matches renderBanners");
    const ub = extractSourceBanner(out, "units");
    const tb = extractSourceBanner(out, "themes");
    assert.ok(ub.includes('data-banner-kind="terminal"') && ub.includes("lv-err"), tc.name + " units terminal class");
    assert.ok(!ub.includes("gv-banner-spin") && !ub.includes("gv-banner-bar"), tc.name + " units terminal has no spinner/bar");
    assert.ok(ub.includes(tc.wantUMsg), tc.name + " units reason shown: " + ub);
    assert.ok(ub.includes('data-gv-act="refresh-units"') && ub.includes("Retry"), tc.name + " units retry button");
    assert.ok(tb.includes('data-banner-kind="terminal"') && tb.includes("lv-err"), tc.name + " themes terminal class");
    assert.ok(!tb.includes("gv-banner-spin") && !tb.includes("gv-banner-bar"), tc.name + " themes terminal has no spinner/bar");
    assert.ok(tb.includes(tc.wantTMsg), tc.name + " themes reason shown: " + tb);
    assert.ok(tb.includes('data-gv-act="refresh-themes"') && tb.includes("Retry"), tc.name + " themes retry button");
  }

  // XSS escaping in active phase, terminal why/err, and unknown state
  const xss = '<img src=x onerror="alert(1)">';
  const mXssAct = R.plan.buildModel({ unitsResp: { state: "building", phase: xss }, themesResp: { state: xss, why: xss }, approvalsResp: okApprovals(), stateResp: { seq: 1, now: NOW_S, workers: [], claims: [] }, nowMs: NOW_MS });
  const xssOut = R.plan.renderBanners(mXssAct);
  assert.ok(!xssOut.includes("<img"), "XSS payload must be escaped");
  assert.ok(xssOut.includes("&lt;img"), "escaped HTML entity must appear");

  // Busy retry over malformed ok and over error-overriding-active classifies as active refreshing
  const mBusyEdge = R.plan.buildModel({
    unitsResp: { state: "ok", facts: null },
    themesResp: { state: "warming", phase: "Stale phase", startedAt: NOW_S - 600 },
    unitsMeta: { busy: true, err: "", old: false, startedAt: NOW_S - 1, attempts: 2 },
    themesMeta: { busy: true, err: "HTTP 503", old: false, startedAt: NOW_S - 2, attempts: 2 },
    approvalsResp: okApprovals(),
    stateResp: { seq: 1, now: NOW_S, workers: [], claims: [] },
    nowMs: NOW_MS,
  });
  assert.strictEqual(mBusyEdge.unitsStatus, "refreshing", "malformed ok while busy classifies as refreshing");
  assert.strictEqual(mBusyEdge.themesState, "refreshing", "error overriding active while busy classifies as refreshing");
  const busyEdgeOut = R.plan.renderBanners(mBusyEdge);
  const tbBusy = extractSourceBanner(busyEdgeOut, "themes");
  assert.ok(!tbBusy.includes("Stale phase"), "stale phase hidden while retrying after fetch error");
  assert.ok(tbBusy.includes("checking for updates") && tbBusy.includes("2 s"), "retry phase and retry elapsed shown instead of stale startedAt");

  // 2. Mounted lifecycle: initial loading -> terminal absent -> Retry (refreshing w/ attempt 2) -> same absent (exits refreshing) -> ok (clears banner).
  const u1 = defer(), t1 = defer();
  let uStep = 0, tStep = 0;
  let u2 = null, u3 = null, t2 = null;
  const hLive = pinNow(H.loadPage({
    dir: appDir,
    protocol: "http:",
    hash: "#/plan",
    live: true,
    now: NOW_MS,
    fetch: url => {
      const key = String(url).split("?")[0];
      if (key === "/api/units") {
        uStep++;
        if (uStep === 1) return u1.promise;
        if (uStep === 2) { u2 = defer(); return u2.promise; }
        u3 = defer(); return u3.promise;
      }
      if (key === "/api/themes") {
        tStep++;
        if (tStep === 1) return t1.promise;
        t2 = defer(); return t2.promise;
      }
      if (key === "/api/approvals") return Promise.resolve(jsonResp(okApprovals()));
      if (key === "/api/state") return Promise.resolve(jsonResp({ seq: 1, now: NOW_S, workers: [], claims: [] }));
      return Promise.resolve(jsonResp({}, 404));
    },
  }), NOW_MS);
  await hLive.flush();

  // Before /api/units and /api/themes resolve -> both show active loading banners, toolbar badge says "units: loading".
  const banInit = hLive.elOf(".gv-banners").outerHTML;
  assert.ok(extractSourceBanner(banInit, "units").includes('data-banner-state="loading"'), "initial mounted units banner is loading");
  assert.ok(extractSourceBanner(banInit, "themes").includes('data-banner-state="loading"'), "initial mounted themes banner is loading");
  assert.strictEqual(hLive.elOf(".gv-idx-badge").textContent, "units: loading", "toolbar badge shows units: loading before response");

  // Unrelated filter repaint keeps identical banner markup intact (no drift between renderShell and paintPlan).
  hLive.click('[data-gv-act="toggle-actions"]');
  await hLive.flush();
  assert.strictEqual(hLive.elOf(".gv-banners").outerHTML, banInit, "incremental paintPlan preserves identical active banner HTML");

  // Resolve to confirmed absent -> both switch to terminal absent banners with Retry buttons.
  u1.resolve(jsonResp({ state: "absent", why: "Run ./zn board" }));
  t1.resolve(jsonResp({ state: "absent", why: "No theme file" }));
  await hLive.flush();
  const banAbs = hLive.elOf(".gv-banners").outerHTML;
  assert.ok(extractSourceBanner(banAbs, "units").includes('data-banner-kind="terminal"') && banAbs.includes("Run ./zn board"), "resolved absent units shows terminal banner");
  assert.ok(extractSourceBanner(banAbs, "themes").includes('data-banner-kind="terminal"') && banAbs.includes("No theme file"), "resolved absent themes shows terminal banner");
  assert.strictEqual(hLive.elOf(".gv-idx-badge").textContent, "units: absent", "toolbar badge shows units: absent once confirmed");

  // Click Retry on units -> immediately switches to active refreshing (attempt 2).
  hLive.click('[data-gv-act="refresh-units"]');
  await hLive.flush();
  const banRef = hLive.elOf(".gv-banners").outerHTML;
  const uRef = extractSourceBanner(banRef, "units");
  assert.ok(uRef.includes('data-banner-kind="active"') && uRef.includes('data-banner-state="refreshing"'), "retry switches units banner to refreshing");
  assert.ok(uRef.includes("attempt 2"), "retry displays attempt 2");
  assert.ok(uRef.includes("gv-banner-spin") && uRef.includes("gv-banner-bar"), "refreshing banner shows spinner and progress bar");
  assert.ok(extractSourceBanner(banRef, "themes").includes('data-banner-kind="terminal"'), "themes banner stays terminal during units retry");

  // Resolve retry with the EXACT SAME absent payload -> must exit refreshing back to terminal absent.
  u2.resolve(jsonResp({ state: "absent", why: "Run ./zn board" }));
  await hLive.flush();
  const banAbsAgain = hLive.elOf(".gv-banners").outerHTML;
  assert.ok(extractSourceBanner(banAbsAgain, "units").includes('data-banner-kind="terminal"'), "same absent response exits refreshing back to terminal");

  // Elapsed timer ticks via existing data-lsince loop when backend reports active building state.
  hLive.click('[data-gv-act="refresh-units"]');
  await hLive.flush();
  u3.resolve(jsonResp({ state: "building", phase: "Indexing refs", startedAt: NOW_S - 5 }));
  await hLive.flush();
  const uBuild = extractSourceBanner(hLive.elOf(".gv-banners").outerHTML, "units");
  assert.ok(uBuild.includes('data-banner-state="building"') && uBuild.includes("Indexing refs") && uBuild.includes("5 s"), "building state shows phase and elapsed time");
  pinNow(hLive, NOW_MS + 10000);
  for (const iv of hLive.registry.intervals) {
    if (iv.ms === 1000) iv.fn();
  }
  await hLive.flush();
  const elElapsed = hLive.elOf('[data-banner-source="units"] .gv-banner-elapsed');
  assert.strictEqual(elElapsed.textContent, "15 s", "elapsed time advances with tick()");

  // Themes Retry -> ok clears themes banner while units stays building.
  hLive.click('[data-gv-act="refresh-themes"]');
  await hLive.flush();
  assert.ok(extractSourceBanner(hLive.elOf(".gv-banners").outerHTML, "themes").includes('data-banner-state="refreshing"'), "themes retry shows refreshing");
  t2.resolve(jsonResp(okThemes()));
  await hLive.flush();
  assert.strictEqual(extractSourceBanner(hLive.elOf(".gv-banners").outerHTML, "themes"), "", "ok themes clears its banner");
  assert.ok(extractSourceBanner(hLive.elOf(".gv-banners").outerHTML, "units").includes('data-banner-state="building"'), "units banner remains while themes cleared");

  // 3. Mounted Retry lifecycle edge cases (F1): malformed ok, fetch error overriding active, and HTTP 404 UN.old.
  async function mountRetry(handlers) {
    const p = pinNow(H.loadPage({
      dir: appDir,
      protocol: "http:",
      hash: "#/plan",
      live: true,
      now: NOW_MS,
      fetch: url => {
        const key = String(url).split("?")[0];
        if (key === "/api/approvals") return Promise.resolve(jsonResp(okApprovals()));
        if (key === "/api/state") return Promise.resolve(jsonResp({ seq: 1, now: NOW_S, workers: [], claims: [] }));
        if (handlers[key]) return handlers[key]();
        return Promise.resolve(jsonResp({}, 404));
      },
    }), NOW_MS);
    await p.flush();
    return p;
  }

  // 3a. Malformed ok -> Retry enters active refreshing -> valid ok clears banner.
  let muStep = 0, mtStep = 0, mu2 = null, mt2 = null;
  const hMal = await mountRetry({
    "/api/units": () => {
      muStep++;
      if (muStep === 1) return Promise.resolve(jsonResp({ state: "ok", facts: null }));
      mu2 = defer(); return mu2.promise;
    },
    "/api/themes": () => {
      mtStep++;
      if (mtStep === 1) return Promise.resolve(jsonResp({ state: "ok", facts: {} }));
      mt2 = defer(); return mt2.promise;
    },
  });
  assert.ok(extractSourceBanner(hMal.elOf(".gv-banners").outerHTML, "units").includes('data-banner-state="unreadable"'), "malformed ok units shows unreadable");
  assert.ok(extractSourceBanner(hMal.elOf(".gv-banners").outerHTML, "themes").includes('data-banner-state="unreadable"'), "malformed ok themes shows unreadable");
  hMal.click('[data-gv-act="refresh-units"]');
  hMal.click('[data-gv-act="refresh-themes"]');
  await hMal.flush();
  const uMalRef = extractSourceBanner(hMal.elOf(".gv-banners").outerHTML, "units");
  const tMalRef = extractSourceBanner(hMal.elOf(".gv-banners").outerHTML, "themes");
  assert.ok(uMalRef.includes('data-banner-kind="active"') && uMalRef.includes('data-banner-state="refreshing"') && uMalRef.includes("gv-banner-spin"), "retry from malformed ok units enters refreshing");
  assert.ok(tMalRef.includes('data-banner-kind="active"') && tMalRef.includes('data-banner-state="refreshing"') && tMalRef.includes("gv-banner-spin"), "retry from malformed ok themes enters refreshing");
  mu2.resolve(jsonResp(okUnits()));
  mt2.resolve(jsonResp(okThemes()));
  await hMal.flush();
  assert.strictEqual(hMal.doc.querySelector(".gv-banners"), null, "valid ok clears malformed-ok retry banners");

  // 3b. Fetch error overriding active backend state (building/warming) -> Retry enters active refreshing -> ok clears.
  let euStep = 0, etStep = 0, eu3 = null, et3 = null;
  const hErrAct = await mountRetry({
    "/api/units": () => {
      euStep++;
      if (euStep === 1) return Promise.resolve(jsonResp({ state: "building", phase: "Parsing" }));
      if (euStep === 2) return Promise.resolve(jsonResp({}, 503));
      eu3 = defer(); return eu3.promise;
    },
    "/api/themes": () => {
      etStep++;
      if (etStep === 1) return Promise.resolve(jsonResp({ state: "warming", phase: "Loading cache" }));
      if (etStep === 2) return Promise.resolve(jsonResp({}, 502));
      et3 = defer(); return et3.promise;
    },
  });
  // Trigger second fetch (while active) so HTTP 503 / 502 overrides building / warming.
  hErrAct.click('[data-gv-act="refresh-plan"]');
  await hErrAct.flush();
  assert.ok(extractSourceBanner(hErrAct.elOf(".gv-banners").outerHTML, "units").includes('data-banner-state="error"'), "units HTTP 503 overrides building");
  assert.ok(extractSourceBanner(hErrAct.elOf(".gv-banners").outerHTML, "themes").includes('data-banner-state="error"'), "themes HTTP 502 overrides warming");
  hErrAct.click('[data-gv-act="refresh-units"]');
  hErrAct.click('[data-gv-act="refresh-themes"]');
  await hErrAct.flush();
  const uErrRef = extractSourceBanner(hErrAct.elOf(".gv-banners").outerHTML, "units");
  const tErrRef = extractSourceBanner(hErrAct.elOf(".gv-banners").outerHTML, "themes");
  assert.ok(uErrRef.includes('data-banner-kind="active"') && uErrRef.includes('data-banner-state="refreshing"') && uErrRef.includes("gv-banner-spin"), "retry from error-overriding-building enters refreshing");
  assert.ok(tErrRef.includes('data-banner-kind="active"') && tErrRef.includes('data-banner-state="refreshing"') && tErrRef.includes("gv-banner-spin"), "retry from error-overriding-warming enters refreshing");
  eu3.resolve(jsonResp(okUnits()));
  et3.resolve(jsonResp(okThemes()));
  await hErrAct.flush();
  assert.strictEqual(hErrAct.doc.querySelector(".gv-banners"), null, "valid ok clears error-overriding-active retry banners");

  // 3c. Older daemon HTTP 404 (UN.old) -> Retry enters active loading -> second 404 returns to terminal old.
  let ouStep = 0, ou2 = null;
  const hOld = await mountRetry({
    "/api/units": () => {
      ouStep++;
      if (ouStep === 1) return Promise.resolve(jsonResp({}, 404));
      ou2 = defer(); return ou2.promise;
    },
    "/api/themes": () => Promise.resolve(jsonResp(okThemes())),
  });
  assert.ok(extractSourceBanner(hOld.elOf(".gv-banners").outerHTML, "units").includes('data-banner-state="old"'), "HTTP 404 sets units terminal old state");
  hOld.click('[data-gv-act="refresh-units"]');
  await hOld.flush();
  const uOldRef = extractSourceBanner(hOld.elOf(".gv-banners").outerHTML, "units");
  assert.ok(uOldRef.includes('data-banner-kind="active"') && uOldRef.includes('data-banner-state="loading"') && uOldRef.includes("gv-banner-spin"), "retry from UN.old enters active loading");
  ou2.resolve(jsonResp({}, 404));
  await hOld.flush();
  const uOldAgain = extractSourceBanner(hOld.elOf(".gv-banners").outerHTML, "units");
  assert.ok(uOldAgain.includes('data-banner-kind="terminal"') && uOldAgain.includes('data-banner-state="old"') && uOldAgain.includes("older than the page"), "second 404 returns to terminal old banner");

  // 4. GV_RULES / GV_CSS safety checks (no literal colors, no purple, no opacity/filter).
  const gvRules = vm.runInContext("LiveApp.GV_RULES", hLive.box);
  const gvCss = String(vm.runInContext("LiveApp.GV_CSS", hLive.box) || "");
  const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
  const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;
  assert.ok(Array.isArray(gvRules) && gvRules.some(r => r.sel === ".gv-banner-loading"), "GV_RULES includes .gv-banner-loading");
  assert.ok(!COLOUR_LIT.test(gvCss), "GV_CSS contains zero color literals");
  assert.ok(!PURPLE_NAME.test(gvCss), "GV_CSS names no purple");
  assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(gvCss), "GV_CSS uses no opacity or filter dimming");

  console.log("ok");
}

main().catch(err => {
  console.error(err && err.stack ? err.stack : String(err));
  process.exit(1);
});
]]

return t.spec("f0851: UI index progress indicators", function(it)
	it(
		"shows live progress indicators for active states and concise terminal copy with retry for absent/error states",
		function()
			if not nodecheck.ok() then
				t.assert(true, "node unavailable")
				return
			end
			local home = fixture.physical(".") :: string
			local r = process.exec("node", {
				"-e",
				"const loadMod = require;\n" .. NODE_SCRIPT,
				home .. "/app",
				home .. "/tests/tooling/app-page-harness.js",
			})
			t.assert(r.ok, `ui-index-progress-indicators failed:\n{r.stdout}{r.stderr}`)
		end
	)
end)
