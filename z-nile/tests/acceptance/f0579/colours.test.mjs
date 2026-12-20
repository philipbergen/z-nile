// f0579 AC13, AC14 and AC16: the views' colours (eight tokens in both theme blocks, readable, not purple, each mark drawn
// with its token), no colour written into the views except through a token and nothing dimmed by opacity, and f0578's gate
// tool passing on the page while it refuses a block that touches the DOM, a block with no registry row and each kind of bad
// token. Run: ZN_APP_DIR=<z-nile/app> node --test colours.test.mjs (ZN_REPO_ROOT names the repository when the app is a
// copy outside it). Every changed copy of the app lives in a fresh folder under the system's temporary directory, removed
// at the end; the repository is only read.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";
import { loadPage, readApp, appDir, inlineScripts } from "./page-harness.mjs";
import { NEW, ROUTES, TOKENS, SURFACE_COLOURS, MARKS, VIEW_CSS } from "./facts.mjs";

const stub = () => ({
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
});
const REG_IDS = new Set((loadPage({ protocol: "file:", hash: "" }).json("typeof SURFACES === 'undefined' ? [] : SURFACES") || []).map(s => s.id));
const LIVE = await (async () => { const p = loadPage({ protocol: "http:", hash: "", live: true, facts: stub() }); await p.flush(); return p.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || []; })();
const stillNew = () => NEW.filter(r => REG_IDS.has(r[0]) && !LIVE.includes(r[0]));


const lum = h => { const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4))); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const hueSat = h => { const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255); const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn; if (!d) return [0, 0]; let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4; H *= 60; if (H < 0) H += 360; const L = (mx + mn) / 2; return [H, (d / (1 - Math.abs(2 * L - 1))) * 100]; };
const purple = h => { const [H, S] = hueSat(h); return H >= 235 && H <= 322 && S >= 15; };
const hueGap = (a, b) => { const d = Math.abs(hueSat(a)[0] - hueSat(b)[0]); return Math.min(d, 360 - d); };
const tokensOf = page => {
  const out = {};
  for (const [k, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) { const m = re.exec(page); out[k] = {}; if (m) for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g)) out[k][t[1]] = t[2].trim().toLowerCase(); }
  return out;
};
/** The CSS rules of the page's first <style>: [selectors, declarations]. */
const rulesOf = page => Array.from(page.slice(page.indexOf("<style"), page.indexOf("</style>")).matchAll(/([^{}]+)\{([^{}]*)\}/g)).map(m => [m[1].trim().split(",").map(s => s.trim()), m[2]]);
const COLOUR = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const COLOUR_PROP = /^(?:color|background(?:-color)?|border(?:-[a-z]+)*-color|border(?:-(?:top|right|bottom|left))?|outline(?:-color)?|stroke|fill|box-shadow|text-decoration-color|caret-color|accent-color)$/;

test("AC13: the eight view tokens are in both theme blocks, readable as text on every surface, not purple and told apart by hue, and each mark is drawn with its token", () => {
  const { page } = readApp(), T = tokensOf(page);
  for (const theme of ["light", "dark"]) {
    const t = T[theme];
    for (const n of TOKENS) {
      assert.match(t[n] || "", /^#[0-9a-f]{6}$/, n + " is six-digit hex in the " + theme + " block");
      for (const b of SURFACE_COLOURS) assert.ok(ratio(t[n], t[b]) >= 4.5, n + " on " + b + " is " + ratio(t[n], t[b]).toFixed(2) + ":1 in " + theme + " (needs 4.5)");
      assert.ok(!purple(t[n]), n + " " + t[n] + " is not purple in " + theme);
    }
    for (const b of SURFACE_COLOURS) assert.ok(ratio(t["--line-ui"], t[b]) >= 3, "--line-ui (lines at rest, dimmed borders) on " + b + " is " + ratio(t["--line-ui"], t[b]).toFixed(2) + ":1 in " + theme + " (needs 3)");
    for (const ink of ["--text", "--text-2"]) for (const b of ["--surface-2", "--tint"]) assert.ok(ratio(t[ink], t[b]) >= 4.5, ink + " on " + b + " (a dimmed card, a picked idea) is " + ratio(t[ink], t[b]).toFixed(2) + ":1 in " + theme);
    for (const [a, b] of [["--feat", "--chore"], ["--feat", "--defect"], ["--chore", "--defect"], ["--edge-up", "--edge-down"], ["--tm-active", "--tm-owner"]]) assert.ok(hueGap(t[a], t[b]) >= 30, a + " and " + b + " differ in hue by " + Math.round(hueGap(t[a], t[b])) + " degrees in " + theme + " (needs 30)");
  }
  const rules = rulesOf(page);
  const viewCss = rules.filter(([s]) => s.some(x => VIEW_CSS.test(x)));
  if (viewCss.length > 0) {
    for (const [sel, prop, tok] of MARKS) {
      const hit = rules.filter(([s, d]) => s.includes(sel) && new RegExp("(?:^|;)\\s*" + prop + ":[^;]*var\\(" + tok + "\\)").test(d));
      assert.ok(hit.length, sel + " draws its " + prop + " with var(" + tok + ")");
    }
  }
  // every token the views' CSS and blocks name exists; every colour they name is in both theme blocks
  const blocks = inlineScripts(page).filter(s => NEW.some(r => r[0] === s.attrs["data-mock"])).map(s => s.text).join("\n");
  const defined = new Set(Array.from(page.matchAll(/(--[a-z0-9-]+)\s*:/g)).map(m => m[1]));
  for (const n of new Set(Array.from((viewCss.map(r => r[1]).join(";") + blocks).matchAll(/var\((--[a-z0-9-]+)\)/g)).map(m => m[1]))) assert.ok(defined.has(n), "var(" + n + ") is defined");
  for (const [s, d] of viewCss) for (const decl of d.split(";")) {
    const m = /^\s*([a-z-]+)\s*:(.*)$/.exec(decl);
    if (!m || !COLOUR_PROP.test(m[1])) continue;
    for (const v of m[2].matchAll(/var\((--[a-z0-9-]+)\)/g)) assert.ok(T.light[v[1]] && T.dark[v[1]], s.join(",") + " " + m[1] + ": " + v[1] + " is in both theme blocks");
  }
});

test("AC14: the new views write no colour except through a token, and dim nothing with opacity", () => {
  const { page } = readApp();
  const expect = stillNew();
  const blocks = inlineScripts(page).filter(s => expect.some(r => r[0] === s.attrs["data-mock"]));
  assert.equal(blocks.length, expect.length, "every still-mock new block is on the page");
  for (const b of blocks) {
    assert.ok(!COLOUR.test(b.text), "the " + b.attrs["data-mock"] + " block writes no colour literal: " + (COLOUR.exec(b.text) || [""])[0]);
    assert.ok(!/opacity/.test(b.text), "the " + b.attrs["data-mock"] + " block dims nothing with opacity");
  }
  const viewCss = rulesOf(page).filter(([s]) => s.some(x => VIEW_CSS.test(x)));
  if (viewCss.length > 0) {
    assert.ok(viewCss.length >= 20, "the views have their own CSS rules (" + viewCss.length + ")");
    for (const [s, d] of viewCss) {
      assert.ok(!COLOUR.test(d), s.join(",") + " names no colour literal: " + d);
      assert.ok(!/opacity|filter\s*:/.test(d), s.join(",") + " dims nothing with opacity or a filter");
      assert.ok(!/\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i.test(d), s.join(",") + " names no purple");
    }
  } else {
    for (const b of inlineScripts(page).filter(s => "data-mock" in s.attrs)) {
      assert.ok(!COLOUR.test(b.text), "the " + b.attrs["data-mock"] + " block writes no colour literal: " + (COLOUR.exec(b.text) || [""])[0]);
      assert.ok(!/opacity/.test(b.text), "the " + b.attrs["data-mock"] + " block dims nothing with opacity");
    }
  }
  for (const [hash, id] of ROUTES) {
    if (!REG_IDS.has(id) || LIVE.includes(id)) continue;
    const p = loadPage({ protocol: "file:", hash });
    const m = p.all('[data-mock-of="' + id + '"]')[0];
    assert.ok(m, hash + " shows its mark");
    const styles = Array.from(m.innerHTML.matchAll(/ style="([^"]*)"/g)).map(x => x[1]).concat(m.querySelectorAll("style").map(s => s.textContent));
    for (const st of styles) { assert.ok(!COLOUR.test(st), hash + ": no colour literal in the view's styles: " + (COLOUR.exec(st) || [""])[0]); assert.ok(!/opacity/.test(st), hash + ": no opacity in the view's styles"); }
  }
});

const APP = appDir();
const HOME = path.resolve(APP, "..");
const ROOT = process.env.ZN_REPO_ROOT || path.resolve(HOME, "..");
const TOOL = path.join(HOME, "tests", "tooling", "app-surfaces.node.js");
const runTool = app => new Promise(done => {
  const c = spawn(process.execPath, [TOOL, app, ROOT]);
  let out = "";
  c.stdout.on("data", d => { out += d; }); c.stderr.on("data", d => { out += d; });
  const t = setTimeout(() => c.kill(), 60000);
  c.on("close", code => { clearTimeout(t); done({ code, out }); });
});

test("AC16: f0578's gate tool passes on the page, and refuses a block that touches the DOM, a block with no registry row, and a view token that is missing, faint or purple", async () => {
  const good = await runTool(APP);
  assert.equal(good.code, 0, "the tool passes on the page: " + good.out);
  assert.equal(good.out.trim(), "ok");
  const { page, live } = readApp();
  const tok = (theme, name, value) => p => { const re = theme === "light" ? /:root\{[^}]*\}/ : /\[data-theme="dark"\]\{[^}]*\}/, blk = re.exec(p)[0]; return p.replace(blk, blk.replace(new RegExp(name + ":#[0-9a-fA-F]{6};"), value == null ? "" : name + ":" + value + ";")); };
  const allBlocks = inlineScripts(page).filter(s => "data-mock" in s.attrs).map(s => s.attrs["data-mock"]);
  const domId = allBlocks.includes("flow") ? "flow" : allBlocks[0];
  const regId = allBlocks.includes("ideas") ? "ideas" : allBlocks[0];
  const escRe = s => s.replace(/[.*+?^$()|[\]\\]/g, "\\$&");
  const cases = [
    ...(domId ? [["the " + domId + " block touches the DOM", p => p.replace(new RegExp('(<script data-mock="' + escRe(domId) + '">MOCK\\.block\\("' + escRe(domId) + '", \\(\\) => \\{)'), "$1\n  document.title = 'Flow';"), new RegExp("FAIL isolated " + escRe(domId))]] : []),
    ...(regId ? [["the " + regId + " block has no registry row", p => p.replace(new RegExp('\\n  \\{ id: "' + escRe(regId) + '",[^\\n]*'), ""), new RegExp("FAIL unknown " + escRe(regId))]] : []),
    ["--edge-up is missing from the dark block", tok("dark", "--edge-up", null), /FAIL colours --edge-up: missing from the dark block/],
    ["--feat is faint in the light block", tok("light", "--feat", "#7fd4c8"), /FAIL colours --feat on --bg: [\d.]+ < 4\.5 in the root block/],
    ["--tm-queue is purple in the dark block", tok("dark", "--tm-queue", "#c4b5fd"), /FAIL colours --tm-queue: #c4b5fd is purple/],
  ];
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "f0579-gate-"));
  try {
    const jobs = cases.map(([what, edit], i) => () => {
      const d = path.join(dir, "app" + i), changed = edit(page);
      assert.notEqual(changed, page, what + ": the copy differs from the page");
      fs.mkdirSync(d);
      fs.writeFileSync(path.join(d, "index.html"), changed);
      fs.writeFileSync(path.join(d, "live.js"), live);
      return runTool(d);
    });
    const res = []; let i = 0;
    await Promise.all([0, 1, 2, 3].map(async () => { while (i < jobs.length) { const k = i++; res[k] = await jobs[k](); } }));
    cases.forEach(([what, , want], k) => { assert.equal(res[k].code, 1, what + ": the tool fails"); assert.match(res[k].out, want, what + ": " + res[k].out); });
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
