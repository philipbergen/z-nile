// f0630 AC1 to AC10 and AC12: Grand Plan Control Center acceptance suite.
// Run: ZN_APP_DIR=<z-nile/app> node --test --test-name-pattern "^AC1:" godview.test.mjs
// Reads z-nile/app/index.html and live.js in the small DOM harness with stub daemon facts; never edits the repository.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { execFileSync, spawnSync } from "node:child_process";
import { loadPage, readApp, appDir, inlineScripts, parse, textOf } from "./page-harness.mjs";
import { NOW_MS, HOSTILE, LIVE_SURFACES, EXPECTED_OWNERS, DONE_PRESET_EXPECTED, UNITS_LIST, daemon } from "./facts.mjs";

const REPO_ROOT = process.env.ZN_ROOT || path.resolve(appDir(), "..", "..");
const http = async (hash = "#/plan", over = {}, extra = {}) => {
  const p = loadPage(Object.assign({ protocol: "http:", hash, live: true, now: NOW_MS, facts: daemon(over) }, extra));
  await p.flush();
  return p;
};
const file = (hash = "#/plan") => loadPage({ protocol: "file:", hash, live: true, now: NOW_MS });
const nodeIds = p => p.all(".gv-river [data-node-id]").map(e => e.getAttribute("data-node-id")).sort();
const doneNodeIds = p => p.all('.gv-river [data-node-id][data-node-state="done"]').map(e => e.getAttribute("data-node-id")).sort();

function nestedInteractive(html) {
  const bad = [];
  const isInt = tag => tag === "a" || tag === "button";
  function scan(n, ancestor) {
    if (n.tag && isInt(n.tag)) {
      if (ancestor) bad.push(n.tag + " inside " + ancestor);
      ancestor = n.tag;
    }
    for (const k of n.kids || []) scan(k, ancestor);
  }
  scan(parse(html), null);
  return bad;
}

test("AC1: single-screen Grand Plan replaces 12-view left rail, SURFACES has zero owner: null entries, and live vs mock surfaces follow file:// and http: rules", async () => {
  const { page } = readApp();
  const f = file("#/plan");
  assert.equal(f.registry.fetches.length, 0, "file:// makes zero fetches");
  assert.equal(f.registry.errors.length, 0, "file:// loads with zero errors: " + f.registry.errors.join("; "));
  assert.equal(f.all("#rail").length, 0, "left rail #rail is removed");
  assert.equal(f.all('#rail [data-act="nav"]').length, 0, "no 12-view left-rail navigation buttons exist");

  const reg = f.json("SURFACES");
  assert.ok(Array.isArray(reg) && reg.length > 0, "SURFACES is a non-empty registry array");
  const nullOwners = reg.filter(r => r.owner === null || r.owner === undefined || !/^[fdc]\d{4}$/.test(String(r.owner)));
  assert.deepEqual(nullOwners.map(r => r.id), [], "SURFACES has zero owner: null or invalid-owner entries");
  for (const [id, owner] of Object.entries(EXPECTED_OWNERS)) {
    const row = reg.find(r => r.id === id);
    assert.ok(row, "SURFACES registers " + id);
    assert.equal(row.owner, owner, id + " is owned by " + owner);
  }
  assert.equal(f.elOf(".cov-n").textContent.trim(), "0/" + reg.length, "file:// Coverage badge reads 0/" + reg.length);
  assert.ok(f.elOf("#top .live .lbl").textContent.includes("f0630 not live yet"), "file:// worker pill names f0630 not live yet");
  assert.ok(f.elOf("#pg-body").innerHTML.includes('data-not-live="plan"'), "file:// marks live god surface not-live");

  const h = await http("#/plan");
  assert.equal(h.registry.errors.length, 0, "http: loads with zero errors: " + h.registry.errors.join("; "));
  assert.equal(h.all("#rail").length, 0, "http: left rail #rail is absent");
  const live = h.json("Array.from(LiveApp.result.surfaces)");
  for (const id of LIVE_SURFACES) assert.ok(live.includes(id), id + " is registered live in live.js");
  const mockBlocks = inlineScripts(page).filter(s => "data-mock" in s.attrs).map(s => s.attrs["data-mock"]);
  for (const id of LIVE_SURFACES) assert.ok(!mockBlocks.includes(id), "live surface " + id + " has no <script data-mock> block");
  const expectedMocks = reg.map(r => r.id).filter(id => !live.includes(id)).sort();
  assert.deepEqual(mockBlocks.slice().sort(), expectedMocks, "every non-live surface has exactly one <script data-mock> block");
  assert.equal(h.elOf(".cov-n").textContent.trim(), live.length + "/" + reg.length, "http: Coverage badge reads " + live.length + "/" + reg.length);
  assert.equal(h.elOf("#mocktag").hidden, true, "http: #mocktag is hidden on live Grand Plan");
  assert.ok(h.all(".gv-shell").length === 1, "single-screen .gv-shell mounts in #pg-body");
  for (const url of ["/api/state", "/api/units", "/api/themes", "/api/approvals"]) {
    assert.ok(h.registry.fetches.some(x => x.url === url), "http: fetches " + url);
  }
  // All 13 plan.* body slots remain mounted even when Running has 0 active units and Sidepane/Stats are closed
  const quiet = await http("#/plan", {
    "/api/state": { seq: 1, now: NOW_MS / 1000, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, commit: "a", sig: "s0", withdrawn_cut: 0, dropped: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, live: true, approvalsScope: "", commit: "a", dropped: 0, themes: [] } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_MS / 1000, run: "", scope: "", themes: [] } },
  });
  for (const id of expectedMocks.filter(x => x.startsWith("plan."))) {
    const slot = quiet.all('#pg-body [data-slot="' + id + '"]');
    assert.equal(slot.length, 1, "slot " + id + " stays mounted with 0 active units and closed panes");
    assert.ok(slot[0].querySelector('[data-mock-of="' + id + '"]'), "slot " + id + " renders its mock mark");
  }
});

test("AC2: top filter bar filters by Project (color/symbol badges, no project silos), Tributary, and State (done/active/blocked/future) with multi-select and empty-state reset", async () => {
  const h = await http("#/plan");
  assert.equal(h.all("[data-project-silo]").length, 0, "no project silos");
  const projBtns = h.all('[data-gv-filter="project"]');
  const projNames = projBtns.map(e => e.getAttribute("data-value")).sort();
  assert.deepEqual(projNames, ["arcade", "pickman", "snake", "z-nile"], "Project filter offers every project in facts");

  const tribBtns = h.all('[data-gv-filter="tributary"]');
  const tribNames = tribBtns.map(e => e.getAttribute("data-value")).sort();
  assert.deepEqual(tribNames, ["engine", "gameplay", "ui"], "Tributary filter offers merged unique tributaries");

  const stateBtns = h.all('[data-gv-filter="state"]');
  assert.deepEqual(stateBtns.map(e => e.getAttribute("data-value")), ["done", "active", "blocked", "future"], "State filter offers done, active, blocked, future");

  // Every visible node has a project color + symbol badge (never siloed)
  const nodes = h.all(".gv-river [data-node-id]");
  assert.ok(nodes.length >= 8, "initial river renders nodes across states");
  for (const n of nodes) {
    const badge = n.querySelector(".gv-proj");
    assert.ok(badge, n.getAttribute("data-node-id") + " displays a .gv-proj badge");
    assert.match(badge.className, /\bgv-proj-[0-5]\b/, "project badge uses a --proj-N color class");
    const sym = badge.querySelector(".gv-sym");
    assert.ok(sym && sym.textContent.trim().length > 0, "project badge includes a non-color symbol");
  }

  // Filter to pickman only
  h.click('[data-gv-filter="project"][data-value="pickman"]');
  await h.flush();
  const pickmanNodes = h.all(".gv-river [data-node-id]");
  assert.ok(pickmanNodes.length >= 2, "pickman filter keeps pickman nodes");
  assert.ok(pickmanNodes.every(n => n.getAttribute("data-node-proj") === "pickman"), "only pickman nodes shown");

  // Multi-select: add snake
  h.click('[data-gv-filter="project"][data-value="snake"]');
  await h.flush();
  const twoProj = new Set(h.all(".gv-river [data-node-id]").map(n => n.getAttribute("data-node-proj")));
  assert.ok(twoProj.has("pickman") && twoProj.has("snake") && !twoProj.has("z-nile"), "multi-select project filter shows union of pickman and snake");

  // Intersect with tributary gameplay
  h.click('[data-gv-filter="tributary"][data-value="gameplay"]');
  await h.flush();
  assert.ok(h.all(".gv-river [data-node-id]").every(n => n.getAttribute("data-node-trib") === "gameplay"), "tributary filter intersects with project filter");

  // Toggle off all 4 states -> empty filter notice + Reset filters button restores everything (including month default)
  for (const s of ["done", "active", "blocked", "future"]) {
    h.click('[data-gv-filter="state"][data-value="' + s + '"]');
  }
  await h.flush();
  assert.equal(h.all(".gv-river [data-node-id]").length, 0, "zero states active renders zero nodes");
  const reset = h.elOf('[data-gv-act="reset-filters"]');
  assert.ok(reset && reset.getAttribute("data-gv-act") === "reset-filters", "empty filter state offers Reset filters control");
  h.click(reset);
  await h.flush();
  assert.ok(h.all(".gv-river [data-node-id]").length >= 8, "Reset filters restores river nodes");
  assert.deepEqual(doneNodeIds(h), DONE_PRESET_EXPECTED.month.slice().sort(), "Reset filters restores default month Done timeline");
});

test("AC3: Done Timeline Picker shows/hides/prominent rules, filters all 10 presets + custom from-to dates, and real units.json producers emit since on done tickets and rafts", async () => {
  const h = await http("#/plan");
  const picker = () => h.elOf("#gv-timeline");
  assert.equal(picker().getAttribute("data-timeline-visible"), "true", "Done Timeline Picker is visible when done is active");
  assert.equal(picker().getAttribute("data-prominent"), "false", "not prominent while active/blocked/future are also on");
  assert.deepEqual(doneNodeIds(h), DONE_PRESET_EXPECTED.month.slice().sort(), "startup Done timeline defaults to month");

  // Pure timelineWindow check: proves year vs ytd vs 12mo, half vs 6mo, leap/month-end clamp, partial custom bounds
  const pureRes = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const w = (p, f, t) => R.plan.timelineWindow(p, ${NOW_MS}, f, t);
    const half = w("half"), r6 = w("6mo"), yr = w("year"), ytd = w("ytd"), r12 = w("12mo");
    const clamp = R.plan.timelineWindow("6mo", Date.parse("2026-08-31T12:00:00Z"));
    const sun = R.plan.timelineWindow("week", Date.parse("2026-12-20T15:00:00Z"));
    const openEnd = w("custom", "2026-05-01", "");
    return {
      halfVs6mo: half.start !== r6.start,
      yrVsYtd: yr.end > ytd.end && yr.start === ytd.start,
      ytdVs12mo: ytd.start > r12.start,
      clampIso: new Date(clamp.start).toISOString(),
      sunStartIso: new Date(sun.start).toISOString(),
      openEndOk: !openEnd.error && openEnd.end === Infinity,
      badDate: !!w("custom", "2026-02-31", "2026-03-01").error,
      inverted: !!w("custom", "2026-11-10", "2026-11-01").error,
    };
  })()`);
  assert.equal(pureRes.halfVs6mo, true, "calendar half differs from rolling 6mo");
  assert.equal(pureRes.yrVsYtd, true, "calendar year end differs from ytd end");
  assert.equal(pureRes.ytdVs12mo, true, "ytd start differs from rolling 12mo start");
  assert.equal(pureRes.clampIso, "2026-02-28T12:00:00.000Z", "rolling 6mo from Aug 31 clamps cleanly to Feb 28");
  assert.equal(pureRes.sunStartIso, "2026-12-14T00:00:00.000Z", "ISO week for Sunday starts on Monday");
  assert.equal(pureRes.openEndOk, true, "single custom bound is open-ended without error");
  assert.equal(pureRes.badDate, true, "invalid custom date is rejected");
  assert.equal(pureRes.inverted, true, "inverted custom date range is rejected");

  // Toggle off active, blocked, future -> only done active -> prominent
  for (const s of ["active", "blocked", "future"]) h.click('[data-gv-filter="state"][data-value="' + s + '"]');
  await h.flush();
  assert.equal(picker().getAttribute("data-timeline-visible"), "true", "still visible when only done is active");
  assert.equal(picker().getAttribute("data-prominent"), "true", "prominent when only done is active");

  // Verify every single one of the 10 presets filters the exact expected done nodes
  for (const [preset, want] of Object.entries(DONE_PRESET_EXPECTED)) {
    const btn = h.elOf('[data-gv-preset="' + preset + '"]');
    assert.ok(btn && btn.getAttribute("data-gv-preset") === preset, "preset button exists for " + preset);
    h.click(btn);
    await h.flush();
    assert.deepEqual(doneNodeIds(h), want.slice().sort(), "preset " + preset + " shows exact done set");
  }

  // Custom date range filtering: 2026-05-01 to 2026-10-31 -> c0013 (Oct 12), c0014 (Aug 15), c0015 (Jun 01)
  h.elOf("#gv-tl-from").value = "2026-05-01";
  h.fire("input", "#gv-tl-from");
  assert.equal(h.registry.errors.length, 0, "entering only from date causes zero errors");
  h.elOf("#gv-tl-to").value = "2026-10-31";
  h.fire("input", "#gv-tl-to");
  await h.flush();
  assert.deepEqual(doneNodeIds(h), ["c0013", "c0014", "c0015"], "custom from-to date range filters exact done units");

  // Inverted custom date range fails closed with inline error message and 0 done nodes
  h.elOf("#gv-tl-from").value = "2026-11-10";
  h.fire("input", "#gv-tl-from");
  h.elOf("#gv-tl-to").value = "2026-11-01";
  h.fire("input", "#gv-tl-to");
  await h.flush();
  assert.equal(doneNodeIds(h).length, 0, "inverted custom date range shows 0 done nodes");
  assert.ok(textOf(parse(picker().innerHTML)).includes("on or before"), "inverted custom date range shows validation error");

  // Clicking a preset clears custom error and restores preset filtering
  h.click('[data-gv-preset="week"]');
  await h.flush();
  assert.deepEqual(doneNodeIds(h), DONE_PRESET_EXPECTED.week.slice().sort(), "clicking preset exits custom mode cleanly");

  // Turning done off hides the Done Timeline Picker
  h.click('[data-gv-filter="state"][data-value="done"]');
  await h.flush();
  assert.equal(picker().getAttribute("data-timeline-visible"), "false", "Done Timeline Picker hides when done state is off");
  assert.equal(picker().hidden, true, "Done Timeline Picker has hidden attribute when done is off");

  // End-to-end producer check (design-review-001 F1 + design-review-002 F1):
  // 1. Build a throwaway tracker repo under z-nile/.cache/f0630-done-since-<pid> with a landed done ticket (c0001)
  //    and a landed done raft (R0001) at T_DONE, run the public `./zn board -O` CLI into ZN_LIVE_DIR=<base>/live-cli
  //    (via public CLI, zero internal engine requires), assert both carry `since === wantTs` in live-cli/units.json, and feed them
  //    into Grand Plan to prove Done Timeline filtering works on real CLI-produced units.
  // 2. Copy z-nile/go to <base>/go with a sequestered Go test calling board.RefreshUnits on `repo` into
  //    ZN_LIVE_DIR=<base>/live-go and asserting c0001.since == wantTs and R0001.since == wantTs, executed under
  //    pickman_signal_jail -- go test -count=1 ./internal/cmd/board ./internal/cmd/livefacts.
  const base = path.join(REPO_ROOT, "z-nile", ".cache", "f0630-done-since-" + process.pid);
  fs.rmSync(base, { recursive: true, force: true });
  try {
    const repo = path.join(base, "repo");
    const liveCli = path.join(base, "live-cli");
    const liveGo = path.join(base, "live-go");
    const git = (args, when) => execFileSync("git", ["-C", repo, ...args], {
      env: Object.assign({}, process.env, when ? { GIT_AUTHOR_DATE: when, GIT_COMMITTER_DATE: when } : {}),
      stdio: ["ignore", "pipe", "pipe"],
    });
    const put = (rel, txt) => { fs.mkdirSync(path.dirname(path.join(repo, rel)), { recursive: true }); fs.writeFileSync(path.join(repo, rel), txt); };
    fs.mkdirSync(repo, { recursive: true });
    git(["init", "-q", "-b", "main"]);
    git(["config", "user.email", "f0630@example.invalid"]);
    git(["config", "user.name", "f0630"]);
    git(["config", "commit.gpgsign", "false"]);
    put("z-nile/projects.toml", 'retired = []\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n');
    const T_OPEN = "2026-11-10T10:00:00Z", T_DONE = "2026-11-17T09:00:00Z";
    const wantTs = Date.parse(T_DONE) / 1000;
    const docI = (id, st) => "---\nid: " + id + "\ntype: chore\ntitle: Ticket " + id + "\nslug: t-" + id.toLowerCase() + "\ntributary: ui\ndesign: ready\nstatus: " + st + "\n---\n# " + id + "\n## Problem\nP\n## Solution\nS\n";
    const docR = (id, m, st) => "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: r-" + id.toLowerCase() + "\nissues: [" + m + "]\ntributary: ui\ndesign: ready\nstatus: " + st + "\n---\n# " + id + "\n## Theme\nT\n";
    put(".trackers/next", "issue 3 a-b-c\nraft 2 a-b-c\n");
    put(".trackers/z-nile/issues/c0001/c0001.md", docI("c0001", "new-a-b-c"));
    put(".trackers/z-nile/issues/c0002/c0002.md", docI("c0002", "new-a-b-c") + "\n");
    put(".trackers/z-nile/rafts/R0001/R0001.md", docR("R0001", "c0002", "new-a-b-c"));
    git(["add", "-A"]); git(["commit", "-q", "-m", "init"], T_OPEN);
    fs.mkdirSync(path.join(repo, ".trackers/z-nile/issues/done"), { recursive: true });
    fs.mkdirSync(path.join(repo, ".trackers/z-nile/rafts/done"), { recursive: true });
    git(["mv", ".trackers/z-nile/issues/c0001", ".trackers/z-nile/issues/done/c0001"]);
    git(["mv", ".trackers/z-nile/issues/c0002", ".trackers/z-nile/issues/done/c0002"]);
    git(["mv", ".trackers/z-nile/rafts/R0001", ".trackers/z-nile/rafts/done/R0001"]);
    put(".trackers/z-nile/issues/done/c0001/c0001.md", docI("c0001", "done"));
    put(".trackers/z-nile/issues/done/c0002/c0002.md", docI("c0002", "done"));
    put(".trackers/z-nile/rafts/done/R0001/R0001.md", docR("R0001", "c0002", "done"));
    git(["add", "-A"]); git(["commit", "-q", "-m", "R0001: bind c0001, c0002"], T_DONE);

    // Stage the public ./zn CLI runtime (including z-nile/go for post-c0524 Go cutover) into `repo` (untracked) and run `./zn board -O`
    for (const rel of ["zn", ".luaurc", "z-nile/roots.luau", "z-nile/engine", "z-nile/go", "z-nile/lib", "z-nile/templates", "z-nile/vendor"]) {
      const src = path.join(REPO_ROOT, rel);
      if (fs.existsSync(src)) fs.cpSync(src, path.join(repo, rel), { recursive: true });
    }
    const goCacheDir = process.env.PICKMAN_TEST_FENCE ? path.join(base, "go-cache") : path.join(REPO_ROOT, ".cache", "go-build");
    const znEnv = Object.assign({}, process.env, { ZN_LIVE: "off", ZN_LIVE_DIR: liveCli, PICKMAN_PUBLISH: "0", GOCACHE: goCacheDir, GOTOOLCHAIN: "local", GOTELEMETRY: "off" });
    delete znEnv.ZN_TOP;
    delete znEnv.ZN_CWD;
    const prebuiltZn = path.join(REPO_ROOT, ".cache", "bin", "zn");
    if (!znEnv.ZN_PREBUILT_ZN && fs.existsSync(prebuiltZn)) znEnv.ZN_PREBUILT_ZN = prebuiltZn;
    const brd = spawnSync("bash", [path.join(repo, "zn"), "board", "-O", "--out", path.join(base, "board.html")], {
      cwd: repo,
      env: znEnv,
      encoding: "utf8",
      timeout: 60000,
    });
    assert.equal(brd.status, 0, "./zn board -O failed:\n" + brd.stdout + brd.stderr);
    const cliUnitsPath = path.join(liveCli, "units.json");
    assert.ok(fs.existsSync(cliUnitsPath), "./zn board -O wrote " + cliUnitsPath);
    const cliFacts = JSON.parse(fs.readFileSync(cliUnitsPath, "utf8"));
    const produced = Array.isArray(cliFacts.units) ? cliFacts.units : [];
    const c1 = produced.find(x => x.id === "c0001");
    const r1 = produced.find(x => x.id === "R0001");
    assert.ok(c1 && c1.since === wantTs, "./zn board -O units.json emits since=" + wantTs + " on done ticket c0001, got " + (c1 && c1.since));
    assert.ok(r1 && r1.since === wantTs, "./zn board -O units.json emits since=" + wantTs + " on done raft R0001, got " + (r1 && r1.since));

    // Feed real CLI-produced units into Grand Plan and verify Done Timeline filtering works on live produced data
    const liveReal = await http("#/plan", {
      "/api/units": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, commit: "abc", sig: "real-done", withdrawn_cut: 0, dropped: 0, units: produced } },
    });
    liveReal.click('[data-gv-preset="week"]');
    await liveReal.flush();
    const shownDone = doneNodeIds(liveReal);
    assert.ok(shownDone.includes("c0001") && shownDone.includes("R0001"), "real produced done ticket & raft appear in week preset: " + shownDone.join(","));

    // Directly test Go board.RefreshUnits producer in a throwaway copy under pickman_signal_jail
    const goCopy = path.join(base, "go");
    fs.cpSync(path.join(REPO_ROOT, "z-nile", "go"), goCopy, { recursive: true });
    const goTestSrc = [
      "package board",
      "",
      'import (',
      '\t"context"',
      '\t"encoding/json"',
      '\t"os"',
      '\t"path/filepath"',
      '\t"strconv"',
      '\t"strings"',
      '\t"testing"',
      '\t"znile/internal/cmd/guardutil"',
      ")",
      "",
      "func TestF0630DoneSinceRefreshUnits(t *testing.T) {",
      '\trepo := os.Getenv("F0630_REPO")',
      '\tliveDir := os.Getenv("F0630_LIVE_DIR")',
      '\twant, err := strconv.ParseFloat(os.Getenv("F0630_WANT_TS"), 64)',
      '\tif err != nil || repo == "" || liveDir == "" { t.Fatalf("missing test env") }',
      '\tcleanEnv := make([]string, 0, len(os.Environ())+2)',
      '\tfor _, kv := range os.Environ() {',
      '\t\tif strings.HasPrefix(kv, "ZN_LIVE=") || strings.HasPrefix(kv, "ZN_LIVE_") { continue }',
      '\t\tcleanEnv = append(cleanEnv, kv)',
      '\t}',
      '\tenv := guardutil.Env{RepoRoot: repo, Environ: append(cleanEnv, "ZN_LIVE=off", "ZN_LIVE_DIR="+liveDir)}',
      '\tif err := RefreshUnits(context.Background(), env, repo, "abc"); err != nil { t.Fatalf("RefreshUnits: %v", err) }',
      '\tb, err := os.ReadFile(filepath.Join(liveDir, "units.json"))',
      '\tif err != nil { t.Fatalf("read units.json: %v", err) }',
      '\tvar doc struct { Units []struct { ID string `json:"id"`; Since *float64 `json:"since"` } `json:"units"` }',
      '\tif err := json.Unmarshal(b, &doc); err != nil { t.Fatalf("unmarshal: %v", err) }',
      '\tgot := map[string]*float64{}',
      '\tfor _, u := range doc.Units { got[u.ID] = u.Since }',
      '\tfor _, id := range []string{"c0001", "R0001"} {',
      '\t\tif got[id] == nil || *got[id] != want {',
      '\t\t\tt.Fatalf("Go RefreshUnits %s since = %v, want %v", id, got[id], want)',
      "\t\t}",
      "\t}",
      "}",
      "",
    ].join("\n");
    fs.writeFileSync(path.join(goCopy, "internal", "cmd", "board", "f0630_done_since_test.go"), goTestSrc);
    const goRes = spawnSync("bash", ["-euo", "pipefail", "-c", 'source "$1/z-nile/lib/fence.sh" && cd "$2" && pickman_signal_jail -- go test -count=1 -run TestF0630DoneSinceRefreshUnits ./internal/cmd/board', "bash", REPO_ROOT, goCopy], {
      env: Object.assign({}, process.env, {
        GOCACHE: goCacheDir,
        GOTOOLCHAIN: "local",
        GOTELEMETRY: "off",
        F0630_REPO: repo,
        F0630_LIVE_DIR: liveGo,
        F0630_WANT_TS: String(wantTs),
      }),
      encoding: "utf8",
      timeout: 120000,
    });
    assert.equal(goRes.status, 0, "signal-jailed Go board/livefacts done-since test failed:\n" + goRes.stdout + goRes.stderr);
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});

test("AC4: merged multi-tributary river DAG places Done at top, flows downward via directed SVG edges (including future->blocked, loose-ticket->raft, cross-trib, cross-proj) and handles cycles safely without DOM measurement", async () => {
  const { live } = readApp();
  for (const ban of ["offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!live.includes(ban), "live.js performs no DOM measurement (" + ban + ")");
  }
  assert.ok(!stripSvgOverlayHelper(live).includes("getBoundingClientRect"), "only measureSvgOverlayLines may call getBoundingClientRect");

  const h = await http("#/plan");
  // Switch Done timeline to 6mo so c0014 and c0015 are visible too
  h.click('[data-gv-preset="6mo"]');
  await h.flush();

  // Merged columns: engine appears ONCE holding BOTH z-nile and pickman nodes; gameplay appears ONCE holding BOTH pickman and snake nodes
  const engineCols = h.all('[data-col-trib="engine"]');
  assert.equal(engineCols.length, 1, "same-named tributary 'engine' across z-nile and pickman merges into one column");
  const engineProjects = new Set(engineCols[0].querySelectorAll("[data-node-id]").map(n => n.getAttribute("data-node-proj")));
  assert.ok(engineProjects.has("z-nile") && engineProjects.has("pickman"), "merged 'engine' column contains both z-nile and pickman nodes");

  const gpCols = h.all('[data-col-trib="gameplay"]');
  assert.equal(gpCols.length, 1, "same-named tributary 'gameplay' across pickman and snake merges into one column");

  // Raft hull deduplication: R0020 renders as one raft node holding members c0025 & c0026 inside it (not duplicate top-level cards)
  assert.equal(h.all('.gv-river [data-node-id="R0020"]').length, 1, "R0020 renders as one raft node");
  assert.equal(h.all('.gv-river [data-node-id="c0025"]').length, 0, "raft member c0025 is inside R0020 hull, not a duplicate top-level node");
  assert.ok(h.elOf('.gv-river [data-node-id="R0020"]').innerHTML.includes("#/ticket/c0025"), "R0020 hull links member c0025");

  // Mode detection: river DAG vs Grand Plan 1-3 column grid (data-layout-mode="grand-plan")
  const layoutModeEl = h.elOf("[data-layout-mode]");
  const isGrandPlan = Boolean(layoutModeEl && layoutModeEl.getAttribute("data-layout-mode") === "grand-plan");

  if (!isGrandPlan) {
    // Directed downward SVG edges
    const svg = h.elOf("svg.gv-edges");
    assert.ok(svg && svg.innerHTML.includes('id="gv-arrow"'), "SVG defines directed arrowhead marker #gv-arrow");
    const paths = svg.querySelectorAll("path[data-from][data-to]");
    assert.ok(paths.length >= 8, "river renders directed SVG edges (" + paths.length + ")");

    const edgeBy = (a, b) => paths.find(p => p.getAttribute("data-from") === a && p.getAttribute("data-to") === b);
    // Done -> Running same-trib (c0010 -> f0020)
    const e1 = edgeBy("c0010", "f0020");
    assert.ok(e1 && e1.getAttribute("data-from-state") === "done" && e1.getAttribute("data-to-state") === "active", "edge c0010 (done) -> f0020 (active)");

    // Done -> Running cross-tributary AND cross-project (c0011 engine/pickman -> f0021 ui/z-nile)
    const e2 = edgeBy("c0011", "f0021");
    assert.ok(e2 && e2.getAttribute("data-cross-trib") === "true" && e2.getAttribute("data-cross-proj") === "true", "c0011 -> f0021 is cross-tributary and cross-project");

    // Loose-ticket -> raft-member edge lifted onto raft hull (c0014 -> R0020 via member c0025)
    const eRaft = edgeBy("c0014", "R0020");
    assert.ok(eRaft, "loose-ticket dep c0014 on member c0025 draws edge c0014 -> R0020");

    // Running -> Blocked cross-tributary (f0021 ui/z-nile -> f0031 engine/z-nile)
    const e3 = edgeBy("f0021", "f0031");
    assert.ok(e3 && e3.getAttribute("data-cross-trib") === "true" && e3.getAttribute("data-cross-proj") === "false", "f0021 -> f0031 is cross-tributary same-project");

    // Blocked -> Blocked cross-project same-trib (f0031 engine/z-nile -> f0041 engine/pickman)
    const e4 = edgeBy("f0031", "f0041");
    assert.ok(e4 && e4.getAttribute("data-cross-trib") === "false" && e4.getAttribute("data-cross-proj") === "true", "f0031 -> f0041 is same-tributary cross-project");

    // Future -> Blocked downward edge (f0042 future -> f0044 blocked)
    const eFutBlk = edgeBy("f0042", "f0044");
    assert.ok(eFutBlk && eFutBlk.getAttribute("data-from-state") === "future" && eFutBlk.getAttribute("data-to-state") === "blocked", "f0042 (future) -> f0044 (blocked) edge exists");

    // Verify downward geometry y2 >= y1 and marker-end on every acyclic edge
    for (const p of paths) {
      assert.equal(p.getAttribute("marker-end"), "url(#gv-arrow)", "edge carries arrowhead marker-end");
      const m = /^M\s+([\d.]+)\s+([\d.]+)\s+C[\s\S]*,\s*([\d.]+)\s+([\d.]+)$/.exec(p.getAttribute("d") || "");
      assert.ok(m, "edge path d is cubic bezier: " + p.getAttribute("d"));
      if (p.getAttribute("data-cycle-back") !== "true") {
        assert.ok(Number(m[4]) >= Number(m[2]), "acyclic edge " + p.getAttribute("data-from") + "->" + p.getAttribute("data-to") + " flows downward (y2=" + m[4] + " >= y1=" + m[2] + ")");
      }
    }

    // Done < Running < Backlog, and future f0042 sits above its blocked dependent f0044
    const yOf = id => Number(h.elOf('.gv-river [data-node-id="' + id + '"]').getAttribute("data-y"));
    assert.ok(yOf("c0010") < yOf("f0020"), "Done node c0010 sits above Running node f0020");
    assert.ok(yOf("f0020") < yOf("f0030"), "Running node f0020 sits above Blocked node f0030");
    assert.ok(yOf("f0042") < yOf("f0044"), "Future node f0042 sits above its Blocked dependent f0044");
  } else {
    const rawGridCols = layoutModeEl.getAttribute("data-grid-cols");
    if (rawGridCols !== null) {
      const gridCols = Number(rawGridCols);
      assert.ok(Number.isInteger(gridCols) && gridCols >= 1 && gridCols <= 3, "grand-plan data-grid-cols must be integer 1..3, got " + rawGridCols);
    }
    const seen = new Set();
    const cols = h.all("[data-col-trib]");
    const colOf = new Map();
    for (const c of cols) {
      for (const n of c.querySelectorAll("[data-node-id]")) {
        const nid = n.getAttribute("data-node-id");
        assert.ok(!seen.has(nid), "grand-plan has zero duplicate node " + nid + " across columns");
        seen.add(nid);
        colOf.set(nid, c.getAttribute("data-col-trib"));
      }
    }
    for (const n of h.all(".gv-river [data-node-id]")) {
      const nid = n.getAttribute("data-node-id");
      assert.ok(seen.has(nid), "grand-plan node " + nid + " sits inside one [data-col-trib] column");
    }
    if (h.all("svg.gv-edges").length > 0) {
      const svg = h.elOf("svg.gv-edges");
      assert.ok(svg.innerHTML.includes('id="gv-arrow"'), "SVG defines directed arrowhead marker #gv-arrow");
      const paths = svg.querySelectorAll("path[data-from][data-to]");
      for (const p of paths) {
        assert.equal(p.getAttribute("marker-end"), "url(#gv-arrow)", "edge carries arrowhead marker-end");
        const m = /^M\s+([\d.]+)\s+([\d.]+)\s+C[\s\S]*,\s*([\d.]+)\s+([\d.]+)$/.exec(p.getAttribute("d") || "");
        assert.ok(m, "edge path d is cubic bezier: " + p.getAttribute("d"));
        if (p.getAttribute("data-cycle-back") !== "true") {
          assert.ok(Number(m[4]) >= Number(m[2]), "acyclic edge " + p.getAttribute("data-from") + "->" + p.getAttribute("data-to") + " flows downward (y2=" + m[4] + " >= y1=" + m[2] + ")");
        }
      }
    }
    const yAttr = id => {
      const el = h.elOf('.gv-river [data-node-id="' + id + '"]');
      const raw = el && el.getAttribute("data-y");
      return raw !== null && raw !== "" ? Number(raw) : NaN;
    };
    for (const [a, b] of [["c0010", "f0020"], ["f0020", "f0030"], ["f0042", "f0044"]]) {
      if (colOf.has(a) && colOf.get(a) === colOf.get(b)) {
        const ya = yAttr(a), yb = yAttr(b);
        if (Number.isFinite(ya) && Number.isFinite(yb)) {
          assert.ok(ya < yb, "grand-plan same-column node " + a + " sits above " + b);
        }
      }
    }
  }

  // Cycle safety: a 2-node depends_on cycle terminates deterministically without errors and flags cycle back-edge
  const cycUnits = UNITS_LIST.concat([
    { id: "c0091", kind: "ticket", title: "Cycle A", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0092"], risk: "normal" },
    { id: "c0092", kind: "ticket", title: "Cycle B", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0091"], risk: "normal" },
  ]);
  const hc = await http("#/plan", {
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, commit: "abc", sig: "cyc-1", withdrawn_cut: 0, dropped: 0, units: cycUnits } },
  });
  assert.equal(hc.registry.errors.length, 0, "cycle in depends_on terminates with zero errors");
  if (!isGrandPlan || hc.all("svg.gv-edges").length > 0) {
    const cycPaths = hc.all('svg.gv-edges path[data-cycle-back="true"]');
    assert.ok(cycPaths.length >= 1, "cycle back-edge is explicitly marked data-cycle-back=true");
  }
});

test("AC5: Running group aligns parallel-runnable items side by side with mocked Start/Stop/Pause/Resume controls (f0566) and mocked river raft-bundling controls (f0565)", async () => {
  const h = await http("#/plan");
  const n1 = h.elOf('.gv-river [data-node-id="f0020"]');
  const n2 = h.elOf('.gv-river [data-node-id="f0021"]');
  assert.equal(n1.getAttribute("data-node-state"), "active");
  assert.equal(n2.getAttribute("data-node-state"), "active");
  const pBadge = h.elOf("[data-parallel-count]");
  assert.ok(pBadge && Number(pBadge.getAttribute("data-parallel-count")) >= 2, "Running band displays visible parallelism indicator >= 2");

  // Mocked or live Start, Stop, Pause, Resume controls owned by f0566
  const runSlot = h.elOf('[data-slot="plan.run-controls"]');
  const runMark = runSlot && runSlot.querySelector('[data-mock-of="plan.run-controls"]');
  if (runMark) {
    assert.ok(runMark && runMark.getAttribute("data-owner") === "f0566", "plan.run-controls is marked Mock · f0566");
    const runBtns = runMark.querySelectorAll("button").map(b => b.textContent.trim());
    for (const label of ["Start", "Stop", "Pause", "Resume"]) {
      assert.ok(runBtns.some(t => t.includes(label)), "plan.run-controls provides " + label + " button");
    }
    h.click(runMark.querySelector('button[data-act="pause"]'));
    await h.flush();
    assert.equal(h.registry.errors.length, 0, "clicking Pause raises zero errors");
  } else {
    assert.ok(runSlot && runSlot.innerHTML.trim().length > 0 && !runSlot.querySelector("[data-not-live]"), "plan.run-controls has non-empty live content");
  }

  // Mocked river raft-bundling controls owned by f0565
  const bSlot = h.elOf('[data-slot="plan.bundling"]');
  const bMark = bSlot.querySelector('[data-mock-of="plan.bundling"]');
  assert.ok(bMark && bMark.getAttribute("data-owner") === "f0565", "plan.bundling is marked Mock · f0565");
  assert.ok(bMark.querySelectorAll("button[data-act]").length >= 1, "plan.bundling has interactive bundling control");
});

test("AC6: docked Approval Outbox groups live waiting items into Blocking vs Opportunistic queues, fails safe to Blocking when /api/units is absent, and mounts mocked action slots", async () => {
  const h = await http("#/plan");
  const outbox = h.elOf(".gv-outbox");
  assert.ok(outbox && outbox.classList.contains("gv-outbox"), "docked .gv-outbox renders inside Grand Plan");

  const blocking = outbox.querySelectorAll('[data-outbox-group="blocking"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  const opportunistic = outbox.querySelectorAll('[data-outbox-group="opportunistic"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  assert.ok(blocking.includes("f0020") && blocking.includes("f0030"), "Blocking queue holds active/unblocking waiting items f0020 and f0030: " + blocking.join(","));
  assert.deepEqual(opportunistic, ["c0050"], "Opportunistic queue holds non-blocking c0050: " + opportunistic.join(","));
  assert.ok(!blocking.includes("c0050"), "c0050 is not in Blocking");

  for (const [slotId, owner] of [
    ["plan.outbox-approve", "f0482"],
    ["plan.outbox-rulings", "f0564"],
    ["plan.outbox-staged", "f0562"],
    ["plan.outbox-passkey", "f0567"],
  ]) {
    if (slotId === "plan.outbox-approve" || slotId === "plan.outbox-staged" || slotId === "plan.outbox-rulings") {
      const slot = outbox.querySelector('[data-slot="' + slotId + '"]');
      const m = slot && slot.querySelector('[data-mock-of="' + slotId + '"]');
      const isMock = m && m.getAttribute("data-owner") === owner;
      const isLive = !m && slot && slot.innerHTML.trim().length > 0 && !slot.querySelector("[data-not-live]");
      assert.ok(isMock || isLive, slotId + " is slotted in Outbox (mock owned by " + owner + " or non-empty live content)");
      continue;
    }
    const m = outbox.querySelector('[data-slot="' + slotId + '"] [data-mock-of="' + slotId + '"]');
    assert.ok(m && m.getAttribute("data-owner") === owner, slotId + " is slotted in Outbox and owned by " + owner);
  }

  // Fail-safe when /api/units is absent: unblocks is unknown, so waiting items go to Blocking (never Opportunistic)
  const noUnits = await http("#/plan", { "/api/units": { state: "absent", why: "Run ./zn board", facts: null } });
  const blkNoU = noUnits.all('.gv-outbox [data-outbox-group="blocking"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  const oppNoU = noUnits.all('.gv-outbox [data-outbox-group="opportunistic"] [data-outbox-id]').map(e => e.getAttribute("data-outbox-id"));
  assert.ok(blkNoU.includes("c0050") && oppNoU.length === 0, "when /api/units is absent, unknown-unblocks items fail safe into Blocking");

  // Absent approvals state renders gracefully without crashing
  const empty = await http("#/plan", { "/api/approvals": { state: "absent", why: "Run ./zn approve --queue", facts: null } });
  assert.equal(empty.registry.errors.length, 0, "absent approvals causes zero errors");
  assert.ok(textOf(parse(empty.elOf(".gv-outbox").innerHTML)).includes("./zn approve --queue"), "absent approvals displays guidance");
});

test("AC7: universal clickable links on project, tributary, raft, and ticket references toggle filters or focus node and open Item Sidepane with zero XSS, zero MD.safe cache poisoning, and zero nested interactive elements", async () => {
  const h = await http("#/plan");
  assert.deepEqual(nestedInteractive(h.elOf("#pg-body").innerHTML), [], "initial Grand Plan has zero nested interactive elements");

  // Verify MD.safe memoization cache never collides between linkProjects: false and linkProjects: true
  const cacheCheck = h.json(`(() => {
    const R = LiveApp.make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => ${NOW_MS} });
    const sample = "See project pickman and arcade plus f0020.";
    const baseArgs = { units: LIVE.un, approvals: LIVE.ap.resp, themes: LIVE.th.resp, now: ${NOW_MS} };
    const off1 = R.md.safe(sample, R.links.ctx(Object.assign({}, baseArgs, { linkProjects: false })).opt);
    const on1 = R.md.safe(sample, R.links.ctx(Object.assign({}, baseArgs, { linkProjects: true })).opt);
    const off2 = R.md.safe(sample, R.links.ctx(Object.assign({}, baseArgs, { linkProjects: false })).opt);
    return {
      offHasProj: off1.includes("#/project/"),
      onHasPickman: on1.includes('href="#/project/pickman"'),
      onHasArcade: on1.includes('href="#/project/arcade"'),
      off2HasProj: off2.includes("#/project/"),
    };
  })()`);
  assert.equal(cacheCheck.offHasProj, false, "linkProjects: false emits no #/project/ link");
  assert.equal(cacheCheck.onHasPickman, true, "linkProjects: true emits #/project/pickman after linkProjects: false (no cache poisoning)");
  assert.equal(cacheCheck.onHasArcade, true, "linkProjects: true resolves arcade from /api/units even when absent from /api/themes");
  assert.equal(cacheCheck.off2HasProj, false, "subsequent linkProjects: false stays unpoisoned");

  // Click a project link inside a river card -> toggles pickman project filter
  const projLink = h.elOf('.gv-river a[href="#/project/pickman"]');
  assert.ok(projLink && projLink.getAttribute("href") === "#/project/pickman", "river card links project pickman");
  h.click(projLink);
  await h.flush();
  assert.equal(h.elOf('[data-gv-filter="project"][data-value="pickman"]').getAttribute("aria-pressed"), "true", "clicking project link activates pickman filter");
  h.click('.gv-river a[href="#/project/pickman"]');
  await h.flush();
  assert.equal(h.elOf('[data-gv-filter="project"][data-value="pickman"]').getAttribute("aria-pressed"), "false", "clicking project link again toggles pickman filter off");

  // Click a tributary link -> toggles engine tributary filter
  const tribLink = h.elOf('.gv-river a[href="#/tributary/engine"]');
  assert.ok(tribLink && tribLink.getAttribute("href") === "#/tributary/engine", "river column header links tributary engine");
  h.click(tribLink);
  await h.flush();
  assert.equal(h.elOf('[data-gv-filter="tributary"][data-value="engine"]').getAttribute("aria-pressed"), "true", "clicking tributary link activates engine filter");
  h.click('[data-gv-filter="tributary"][data-value="engine"]');
  await h.flush();

  // Click a ticket link in the Outbox -> focuses node in river AND opens Item Sidepane
  const outLink = h.elOf('.gv-outbox a[href="#/approvals/f0020"], .gv-outbox a[href="#/ticket/f0020"]');
  assert.ok(outLink && outLink.getAttribute("href"), "outbox row links f0020");
  h.click(outLink);
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-open"), "true", "clicking ticket link opens Item Sidepane");
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "f0020", "Item Sidepane displays f0020");
  assert.equal(h.elOf('.gv-river [data-node-id="f0020"]').getAttribute("data-focused"), "true", "clicking ticket link focuses f0020 in the river");

  // Markdown in Sidepane linkifies project pickman, project arcade, tributary engine, raft R0020, ticket f0030; marks unknown f0999; escapes hostile XSS
  const spHtml = h.elOf(".gv-sidepane").innerHTML;
  assert.ok(spHtml.includes('href="#/project/pickman"'), "Sidepane markdown linkifies registered project pickman");
  assert.ok(spHtml.includes('href="#/project/arcade"'), "Sidepane markdown linkifies units-only project arcade");
  assert.ok(spHtml.includes('href="#/tributary/engine"'), "Sidepane markdown linkifies registered tributary engine");
  assert.ok(spHtml.includes('href="#/raft/R0020"'), "Sidepane markdown linkifies raft R0020");
  assert.ok(spHtml.includes('href="#/approvals/f0030"') || spHtml.includes('href="#/ticket/f0030"'), "Sidepane markdown linkifies ticket f0030");
  assert.ok(spHtml.includes('class="md-miss"') && spHtml.includes("f0999"), "unknown ticket f0999 is marked md-miss, not a link");
  assert.ok(!spHtml.includes("<img src=x"), "hostile XSS payload is never unescaped HTML");
  assert.ok(spHtml.includes("&lt;img src=x onerror=1&gt;"), "hostile XSS payload is HTML-escaped");
  assert.deepEqual(nestedInteractive(spHtml), [], "Sidepane has zero nested interactive elements");

  // Click raft link inside Sidepane markdown -> switches focus & Sidepane to R0020
  h.click('.gv-sidepane a[href="#/raft/R0020"]');
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "R0020", "clicking raft link in markdown opens R0020 in Sidepane");
  assert.equal(h.elOf('.gv-river [data-node-id="R0020"]').getAttribute("data-focused"), "true", "R0020 is focused in the river");
});

test("AC8: slide-in Item Sidepane renders live markdown summary sections, handles done/raft/unknown fallbacks, and mounts badged mocked tabs/openers/explainer/triage/run/talk slots", async () => {
  const h = await http("#/plan");
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-open"), "false", "Sidepane starts closed");
  h.click('.gv-river [data-node-id="f0020"] a[data-gv-link]');
  await h.flush();
  const sp = h.elOf(".gv-sidepane");
  assert.equal(sp.getAttribute("data-open"), "true", "Sidepane opens on node click");
  const txt = textOf(parse(sp.innerHTML));
  for (const heading of ["Problem", "Solution", "Architecture", "Acceptance criteria", "Test plan"]) {
    assert.ok(txt.includes(heading), "Sidepane displays live section " + heading);
  }
  for (const [slotId, owner] of [
    ["plan.sidepane-tabs", "f0565"],
    ["plan.sidepane-openers", "f0438"],
    ["plan.sidepane-explainer", "f0562"],
    ["plan.sidepane-triage", "f0564"],
    ["plan.sidepane-run", "f0566"],
    ["plan.sidepane-talk", "f0432"],
  ]) {
    const slot = sp.querySelector('[data-slot="' + slotId + '"]');
    const m = slot && slot.querySelector('[data-mock-of="' + slotId + '"]');
    if (slotId === "plan.sidepane-talk" || slotId === "plan.sidepane-explainer" || slotId === "plan.sidepane-run" || slotId === "plan.sidepane-openers" || slotId === "plan.sidepane-triage") {
      const isMock = m && m.getAttribute("data-owner") === owner;
      const isLive = !m && slot && slot.innerHTML.trim().length > 0 && !slot.querySelector("[data-not-live]");
      assert.ok(isMock || isLive, slotId + " is slotted in Sidepane (mock owned by " + owner + " or non-empty live content with no mock marker)");
      continue;
    }
    assert.ok(m && m.getAttribute("data-owner") === owner, slotId + " is slotted in Sidepane and marked Mock · " + owner);
  }

  // Done unit fallback (no problem/solution/design in real units.json)
  h.click('.gv-river [data-node-id="c0010"] a[data-gv-link="ticket"]');
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "c0010", "Sidepane opens done ticket c0010");
  assert.ok(textOf(parse(h.elOf(".gv-sidepane").innerHTML)).includes("c0010"), "Sidepane displays done unit metadata");

  // Multi-ticket raft fallback: lists clickable member links c0025 and c0026
  h.click('.gv-river [data-node-id="R0020"] a[data-gv-link="raft"]');
  await h.flush();
  assert.ok(h.elOf(".gv-sidepane").innerHTML.includes("#/ticket/c0025") && h.elOf(".gv-sidepane").innerHTML.includes("#/ticket/c0026"), "Raft sidepane lists clickable members");

  // Unknown deep-link fallback renders safely without error
  h.go("#/ticket/f0999");
  await h.flush();
  assert.equal(h.registry.errors.length, 0, "unknown ticket hash causes zero errors");
  assert.ok(textOf(parse(h.elOf(".gv-sidepane").innerHTML)).includes("f0999"), "unknown ticket sidepane names f0999");

  // Closing the Sidepane clears selection
  h.click('[data-gv-act="close-sidepane"]');
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-open"), "false", "Sidepane closes cleanly");
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "", "closing Sidepane clears selected item");
});

test("AC9: slide-in On-Screen Stats Pane (f0446) recomputes synchronously on selection and filter/timeline changes, and + Idea opens f0563/f0438 modal", async () => {
  const h = await http("#/plan");
  const pane = () => h.elOf(".gv-stats-pane");
  const scopeOf = () => h.elOf('[data-slot="plan.stats"] [data-stats-scope]').getAttribute("data-stats-scope");

  assert.equal(pane().getAttribute("data-open"), "false", "Stats Pane starts closed");
  h.click('[data-gv-act="toggle-stats"]');
  await h.flush();
  assert.equal(pane().getAttribute("data-open"), "true", "Stats button opens Stats Pane");
  const statsSlot = pane().querySelector('[data-slot="plan.stats"]');
  const statsMark = pane().querySelector('[data-mock-of="plan.stats"]');
  if (statsMark) {
    assert.ok(statsMark && statsMark.getAttribute("data-owner") === "f0446", "Stats Pane is marked Mock · f0446");
  } else {
    assert.ok(statsSlot && statsSlot.innerHTML.trim().length > 0 && !statsSlot.querySelector("[data-not-live]"), "Stats Pane has non-empty live content");
  }

  const initialCount = nodeIds(h).length;
  assert.equal(scopeOf(), "filtered:" + initialCount, "Stats Pane initially shows filtered scope matching visible node count");

  // Filtering to pickman updates Stats Pane synchronously (no flush needed!)
  h.click('[data-gv-filter="project"][data-value="pickman"]');
  const pickmanCount = nodeIds(h).length;
  assert.ok(pickmanCount < initialCount, "pickman filter reduces visible nodes");
  assert.equal(scopeOf(), "filtered:" + pickmanCount, "Stats Pane recomputes filtered scope synchronously on project filter change");

  // Changing Done timeline preset to 3year updates Stats Pane synchronously
  h.click('[data-gv-preset="3year"]');
  const widerCount = nodeIds(h).length;
  assert.ok(widerCount > pickmanCount, "3year preset expands visible pickman done nodes");
  assert.equal(scopeOf(), "filtered:" + widerCount, "Stats Pane recomputes synchronously on Done timeline change");

  // Selecting an item switches Stats Pane synchronously to single-item scope
  h.click('.gv-river [data-node-id="R0020"] a[data-gv-link="raft"]');
  assert.equal(scopeOf(), "item:R0020", "Stats Pane switches synchronously to item scope on raft selection");

  // Closing Item Sidepane returns Stats Pane synchronously to filtered scope
  h.click('[data-gv-act="close-sidepane"]');
  assert.equal(scopeOf(), "filtered:" + widerCount, "Stats Pane returns synchronously to filtered scope on Sidepane close");

  // + Idea button opens mocked f0563 modal containing f0438 attachment surface
  h.click('[data-gv-act="open-idea"]');
  await h.flush();
  assert.equal(h.elOf("#modal").hidden, false, "+ Idea opens modal");
  const modalHtml = h.elOf("#modal").innerHTML;
  assert.ok(
    (modalHtml.includes('data-mock-of="idea"') && modalHtml.includes('data-owner="f0563"')) ||
      modalHtml.includes("owner-idea-form") ||
      modalHtml.includes('data-owner-act="idea-submit"'),
    "+ Idea modal is marked Mock · f0563 or renders live idea form"
  );
  const attachSlot = h.elOf('#modal [data-slot="idea.attach"]');
  const attachMock = attachSlot && attachSlot.querySelector('[data-mock-of="idea.attach"]');
  const isAttachMock = (attachMock && attachMock.getAttribute("data-owner") === "f0438") || (modalHtml.includes('data-mock-of="idea.attach"') && modalHtml.includes('data-owner="f0438"'));
  const isAttachLive = !attachMock && attachSlot && attachSlot.innerHTML.trim().length > 0 && !attachSlot.querySelector("[data-not-live]");
  assert.ok(isAttachMock || isAttachLive, "+ Idea modal includes attachment block Mock · f0438 or non-empty live content");
});

test("AC10: Setup drawer enforces owner-token security, Coverage drawer lists every surface with zero owner: null, direct drawer routes mount Grand Plan underneath, and tab title + desktop notifications work", async () => {
  const { live } = readApp();
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(live), "live.js never touches localStorage, sessionStorage, or cookie");

  const notifs = [];
  function FakeNotif(title, options) {
    this.title = title;
    this.options = options || {};
    this.close = () => {};
    notifs.push(this);
  }
  FakeNotif.permission = "default";
  FakeNotif.requestPermission = () => Promise.resolve("denied");

  const h = await http("#/plan#t=deadbeef01234567", {}, { notification: FakeNotif });
  assert.ok(!h.box.location.hash.includes("deadbeef01234567"), "owner token stripped from hash via replaceState");
  assert.ok(!Object.values(h.box).some(v => typeof v === "string" && v.includes("deadbeef01234567")), "owner token never exposed on globalThis");
  assert.ok(h.doc.title.startsWith("(3) "), "tab title shows deduped waiting count (3): " + h.doc.title);
  assert.ok(h.elOf("#srcbadge").innerHTML.includes("Show banners"), "badge offers Show banners when permission is default");

  // Open Setup drawer -> sends X-Zn-Token on GET /api/setup and escapes hostile project/test_command
  h.click('[data-gv-act="open-setup"]');
  await h.flush();
  const setupCall = h.registry.fetches.find(f => f.url === "/api/setup");
  assert.ok(setupCall && setupCall.init.headers && setupCall.init.headers["X-Zn-Token"] === "deadbeef01234567", "Setup drawer sends X-Zn-Token on GET /api/setup");
  const suHtml = h.elOf('[data-drawer="setup"]').innerHTML;
  assert.ok(!suHtml.includes("<img src=x") && suHtml.includes("&lt;img src=x"), "Setup drawer escapes hostile strings");

  // Without token, Setup drawer does not fetch /api/setup and names zn app --owner
  const locked = await http("#/plan");
  assert.ok(!locked.registry.fetches.some(f => f.url === "/api/setup"), "startup never fetches /api/setup without Setup open");
  locked.click('[data-gv-act="open-setup"]');
  await locked.flush();
  assert.ok(!locked.registry.fetches.some(f => f.url === "/api/setup"), "locked Setup drawer never fetches /api/setup");
  assert.ok(locked.elOf('[data-drawer="setup"]').innerHTML.includes("zn app --owner"), "locked Setup drawer names zn app --owner");

  // Direct route #/coverage mounts .gv-shell behind the open Coverage drawer
  const directCov = await http("#/coverage");
  assert.equal(directCov.all(".gv-shell").length, 1, "direct #/coverage mounts .gv-shell behind drawer");
  const cov = directCov.elOf('[data-drawer="coverage"]');
  assert.equal(cov.getAttribute("data-open"), "true", "Coverage drawer opens on direct #/coverage");
  const reg = directCov.json("SURFACES");
  const rows = cov.querySelectorAll("tr[data-surface]").map(e => e.getAttribute("data-surface")).sort();
  assert.deepEqual(rows, reg.map(r => r.id).sort(), "Coverage drawer lists every SURFACES row once");
  assert.equal(cov.querySelectorAll("[data-no-ticket]").length, 0, "Coverage drawer has zero owner: null items");
  assert.ok(nodeIds(directCov).length >= 8, "Grand Plan river is populated behind open Coverage drawer");
});

test("AC12: updated tooling node checks and app-md-real pass on z-nile/app, and all four editable tooling node scripts fail closed on targeted regressions", () => {
  const app = appDir();
  const tooling = path.join(REPO_ROOT, "z-nile", "tests", "tooling");
  const fixtures = path.join(REPO_ROOT, "z-nile", "tests", "fixtures");
  const setupUi = path.join(REPO_ROOT, "z-nile", "tests", "acceptance", "f0483", "setup-ui.node.js");
  const runNode = (script, args) => spawnSync(process.execPath, [script, ...args], { encoding: "utf8", timeout: 60000 });

  for (const [label, script, args] of [
    ["app-surfaces", path.join(tooling, "app-surfaces.node.js"), [app, REPO_ROOT]],
    ["app-live", path.join(tooling, "app-live.node.js"), [app]],
    ["app-links", path.join(tooling, "app-links.node.js"), [app]],
    ["app-md", path.join(tooling, "app-md.node.js"), [app]],
    ["app-md-real", path.join(tooling, "app-md-real.node.js"), [
      app,
      path.join(fixtures, "walk-real.served.json"),
      "--units=" + path.join(fixtures, "units-real.served.json"),
      "--themes=" + path.join(fixtures, "themes-real.served.json"),
      "--expect=" + path.join(fixtures, "units-real.expected.json"),
    ]],
    ["setup-ui", setupUi, [app]],
  ]) {
    const r = runNode(script, args);
    assert.equal(r.status, 0, label + " failed:\n" + r.stdout + r.stderr);
  }

  // Anti-stubbing negative mutant checks across ALL 4 branch-editable tooling node scripts (in throwaway temp dir)
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "f0630-ac12-"));
  try {
    const { page, live } = readApp(app);
    const makeCopy = (name, nextPage, nextLive) => {
      if (nextPage !== undefined) assert.notEqual(nextPage, page, name + " did not mutate index.html");
      if (nextLive !== undefined) assert.notEqual(nextLive, live, name + " did not mutate live.js");
      const d = path.join(tmp, name);
      fs.mkdirSync(d, { recursive: true });
      fs.writeFileSync(path.join(d, "index.html"), nextPage ?? page);
      fs.writeFileSync(path.join(d, "live.js"), nextLive ?? live);
      return d;
    };

    // 1. app-surfaces.node.js mutants: owner: null, #rail, mock block DOM leak, purple token
    const mOwner = makeCopy("m-owner", page.replace(/owner:\s*["']f0446["']/, "owner: null"));
    const rOwner = runNode(path.join(tooling, "app-surfaces.node.js"), [mOwner, REPO_ROOT]);
    assert.notEqual(rOwner.status, 0, "app-surfaces.node.js must reject owner: null");
    assert.match(rOwner.stdout + rOwner.stderr, /FAIL.*owner/i);

    const mRail = makeCopy("m-rail", page.replace(/<body\b[^>]*>/, m => m + '<nav id="rail"></nav>'));
    const rRail = runNode(path.join(tooling, "app-surfaces.node.js"), [mRail, REPO_ROOT]);
    assert.notEqual(rRail.status, 0, "app-surfaces.node.js must reject #rail");
    assert.match(rRail.stdout + rRail.stderr, /FAIL.*rail/i);

    const mIso = makeCopy("m-iso", page.replace(/MOCK\.block\(\s*["']plan\.bundling["']\s*,\s*\([^)]*\)\s*=>\s*\{/, m => m + " void window; "));
    const rIso = runNode(path.join(tooling, "app-surfaces.node.js"), [mIso, REPO_ROOT]);
    assert.notEqual(rIso.status, 0, "app-surfaces.node.js must still reject mock block reaching window");
    assert.match(rIso.stdout + rIso.stderr, /FAIL.*isolated/i);

    const mPurple = makeCopy("m-purple", page.replace(/--proj-0:\s*#[0-9a-fA-F]{6}/, "--proj-0:#800080"));
    const rPurple = runNode(path.join(tooling, "app-surfaces.node.js"), [mPurple, REPO_ROOT]);
    assert.notEqual(rPurple.status, 0, "app-surfaces.node.js must reject purple --proj-0 token");
    assert.match(rPurple.stdout + rPurple.stderr, /FAIL.*colour/i);

    // 2. app-live.node.js mutant: sabotage both LiveApp.make (R.plan.timelineWindow, buildModel, render*)
    //    AND the installed "plan" live surface via LiveApp.result.register so both LiveApp.make and H.loadPage tests fail closed.
    const mLive = makeCopy("m-live", undefined, live + '\n;(function(){const L=globalThis.LiveApp;if(!L)return;const _m=L.make;L.make=function(e){const r=_m(e);if(r&&r.plan){r.plan.timelineWindow=()=>({error:"broken"});r.plan.buildModel=()=>({projects:[],tributaries:[],columns:[],nodes:[],edges:[],parallelCount:0,outbox:{blocking:[],opportunistic:[],unknownUnblocks:false},statsScope:null,undatedDone:0,timelineWindow:{error:"broken"}});for(const k of Object.keys(r.plan))if(/^render/.test(k)&&typeof r.plan[k]==="function")r.plan[k]=()=>\'<div class="gv-shell"></div>\';}return r;};if(L.result&&typeof L.result.register==="function")L.result.register("plan",{paint(){if(typeof globalThis.$==="function"){const b=globalThis.$("#pg-body");if(b)b.innerHTML=\'<div class="gv-shell"></div>\';}},fetch(){},refresh(){},err:()=>null});})();\n');
    assert.notEqual(runNode(path.join(tooling, "app-live.node.js"), [mLive]).status, 0, "app-live.node.js must fail when R.plan is broken");

    // 3. app-links.node.js mutant: prepend DOM innerHTML + globalThis.esc rewriter (covering install(root) and H.loadPage)
    //    and append LiveApp.make wrapper disabling linkProjects and rewriting #/project/ -> #/broken/ across R.links, R.md, and R.plan.
    const mLinksPre = ';(function(){try{if(typeof globalThis.esc==="function"){const _e=globalThis.esc;globalThis.esc=s=>String(_e(s)).replace(/#\\/project\\//g,"#/broken/");}const body=globalThis.document&&globalThis.document.body;const proto=body&&Object.getPrototypeOf(body);const desc=proto&&Object.getOwnPropertyDescriptor(proto,"innerHTML");if(desc&&typeof desc.set==="function"){Object.defineProperty(proto,"innerHTML",{configurable:true,enumerable:desc.enumerable,get:desc.get,set(v){return desc.set.call(this,String(v).replace(/#\\/project\\//g,"#/broken/"));}});}}catch(_){}})();\n';
    const mLinksPost = '\n;(function(){const L=globalThis.LiveApp;if(!L)return;const _m=L.make;L.make=function(e){const env=e&&typeof e.esc==="function"?Object.assign({},e,{esc:s=>String(e.esc(s)).replace(/#\\/project\\//g,"#/broken/")}):e;const r=_m(env);if(r&&r.links&&typeof r.links.ctx==="function"){const _c=r.links.ctx;r.links.ctx=a=>_c(Object.assign({},a,{linkProjects:false}));}if(r&&r.md){const _s=r.md.safe,_r=r.md.render;r.md.safe=(t,o)=>String(_s(t,o)).replace(/#\\/project\\//g,"#/broken/");r.md.render=(t,o)=>{const x=_r(t,o);return Object.assign({},x,{html:String(x.html).replace(/#\\/project\\//g,"#/broken/")});};}if(r&&r.plan){for(const k of Object.keys(r.plan))if(/^render/.test(k)&&typeof r.plan[k]==="function"){const fn=r.plan[k];r.plan[k]=(...a)=>String(fn(...a)).replace(/#\\/project\\//g,"#/broken/");}}return r;};})();\n';
    const mLinks = makeCopy("m-links", undefined, mLinksPre + live + mLinksPost);
    assert.notEqual(runNode(path.join(tooling, "app-links.node.js"), [mLinks]).status, 0, "app-links.node.js must fail when #/project/ links are broken");

    // 4. app-md.node.js mutant: public LiveApp.make wrapper emitting javascript: href on hostile input
    const mMd = makeCopy("m-md", undefined, live + '\n;(function(){const _m=globalThis.LiveApp.make;globalThis.LiveApp.make=function(e){const r=_m(e);if(r&&r.md){const _r=r.md.render,_s=r.md.safe;r.md.render=(t,o)=>/javascript:/i.test(String(t))?{html:\'<div class="md"><p><a href="javascript:alert(1)">x</a></p></div>\',over:false,steps:1,cuts:0,notes:0,elements:{}}:_r(t,o);r.md.safe=(t,o)=>/javascript:/i.test(String(t))?\'<div class="md"><p><a href="javascript:alert(1)">x</a></p></div>\':_s(t,o);}return r;};})();\n');
    assert.notEqual(runNode(path.join(tooling, "app-md.node.js"), [mMd]).status, 0, "app-md.node.js must fail when markdown allows javascript: href");
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
});

function stripSvgOverlayHelper(src) {
  const allHits = src.match(/\bfunction\s+measureSvgOverlayLines\s*\(/g) || [];
  if (allHits.length !== 1) return src;
  const lineHits = Array.from(src.matchAll(/^[ \t]*function\s+measureSvgOverlayLines\s*\(/gm));
  if (lineHits.length !== 1) return src;
  const start = lineHits[0].index;
  const installAt = src.search(/^[ \t]*function\s+install\s*\(/m);
  if (installAt >= 0 && start < installAt) return src;
  const brace = src.indexOf("{", start + lineHits[0][0].length);
  if (brace < 0) return src;
  let depth = 0, i = brace;
  while (i < src.length) {
    const ch = src[i], nx = src[i + 1];
    if (ch === "/" && nx === "/") { i += 2; while (i < src.length && src[i] !== "\n") i++; continue; }
    if (ch === "/" && nx === "*") { const end = src.indexOf("*/", i + 2); if (end < 0) return src; i = end + 2; continue; }
    if (ch === "\x27" || ch === "\x22" || ch === "\x60") { i++; while (i < src.length) { if (src[i] === "\\") { i += 2; continue; } if (src[i] === ch) { i++; break; } i++; } continue; }
    if (ch === "{") depth++;
    else if (ch === "}") { depth--; if (depth === 0) return src.slice(0, brace) + src.slice(i + 1); }
    i++;
  }
  return src;
}
