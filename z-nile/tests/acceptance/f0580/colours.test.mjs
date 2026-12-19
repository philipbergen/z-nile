// f0580 AC13 to AC15: the new parts' colours (no colour written except through a token of both theme blocks, nothing dimmed
// by opacity, no purple, text at 4.5:1 and chart marks at 3:1 on what they sit on, in both themes), every new part drawn in
// light and dark theme from file:// and over http with no console error, and f0578's gate tool passing on the page while it
// refuses a new block that touches the DOM, a new part with no registry row and a new part whose owner names no ticket.
// Run: ZN_APP_DIR=<z-nile/app> node --test colours.test.mjs (ZN_REPO_ROOT names the repository when the app is a copy
// outside it). Every changed copy of the app lives in a fresh folder under the system's temporary directory, removed at
// the end; the repository is only read.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";
import { loadPage, readApp, appDir, inlineScripts } from "./page-harness.mjs";
import { NEW, ALSO } from "./facts.mjs";

const lum = h => { const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4))); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
const hueSat = h => { const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255); const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn; if (!d) return [0, 0]; let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4; H *= 60; if (H < 0) H += 360; const L = (mx + mn) / 2; return [H, (d / (1 - Math.abs(2 * L - 1))) * 100]; };
const purple = h => { const [H, S] = hueSat(h); return H >= 235 && H <= 322 && S >= 15; };
const tokensOf = page => {
  const out = {};
  for (const [k, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) { const m = re.exec(page); out[k] = {}; if (m) for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*([^;]+);/g)) out[k][t[1]] = t[2].trim().toLowerCase(); }
  return out;
};
/** The CSS rules of the page's first <style>: [selectors, declarations]. */
const rulesOf = page => Array.from(page.slice(page.indexOf("<style"), page.indexOf("</style>")).matchAll(/([^{}]+)\{([^{}]*)\}/g)).map(m => [m[1].trim().split(",").map(s => s.trim()), m[2]]);
/** f0580's own rules: the parts' classes (pl-) and the provisional chip. */
const OWN_CSS = /\.pl-|\.mock-prov\b/;
const COLOUR = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const COLOUR_PROP = /^(?:color|background(?:-color)?|border(?:-[a-z]+)*-color|border(?:-(?:top|right|bottom|left))?|outline(?:-color)?|stroke|fill|box-shadow|text-decoration-color|caret-color|accent-color)$/;
const decls = d => Object.fromEntries(d.split(";").map(x => /^\s*([a-z-]+)\s*:(.*)$/.exec(x)).filter(Boolean).map(m => [m[1], m[2].trim()]));
const tok = v => { const m = /^var\((--[a-z0-9-]+)\)$/.exec(v || ""); return m ? m[1] : null; };
/** What the parts sit on when a rule gives no background of its own. */
const GROUNDS = ["--bg", "--surface", "--surface-2"];

test("AC13: the new parts write no colour except through a token of both theme blocks, dim nothing with opacity, use no purple, and keep text at 4.5:1 and chart marks at 3:1 on what they sit on, in both themes", () => {
  const { page } = readApp(), T = tokensOf(page);
  const blocks = inlineScripts(page).filter(s => NEW.some(r => r[0] === s.attrs["data-mock"]));
  for (const b of blocks) {
    assert.ok(!COLOUR.test(b.text), "the " + b.attrs["data-mock"] + " block writes no colour literal: " + (COLOUR.exec(b.text) || [""])[0]);
    assert.ok(!/opacity|style=/.test(b.text), "the " + b.attrs["data-mock"] + " block writes no inline style and dims nothing with opacity");
  }
  // always enforce zero-purple and WCAG 4.5:1 / 3:1 across both theme blocks
  for (const th of ["light", "dark"]) {
    for (const [k, v] of Object.entries(T[th])) if (/^#[0-9a-f]{6}$/.test(v)) assert.ok(!purple(v), k + " " + v + " is not purple in " + th);
    for (const ink of ["--text", "--text-2", "--mock"]) for (const g of GROUNDS) assert.ok(ratio(T[th][ink], T[th][g]) >= 4.5, ink + " on " + g + " is at least 4.5:1 in " + th);
    for (const g of GROUNDS) assert.ok(ratio(T[th]["--line-ui"], T[th][g]) >= 3, "--line-ui on " + g + " is at least 3:1 in " + th);
  }
  const own = rulesOf(page).filter(([s]) => s.some(x => OWN_CSS.test(x)));
  if (own.length > 0) {
    assert.ok(own.length >= 30, "the new parts have their own CSS rules (" + own.length + ")");
    let pairs = 0;
    for (const [s, d] of own) {
      const where = s.join(",");
      assert.ok(!COLOUR.test(d), where + " names no colour literal: " + d);
      assert.ok(!/opacity|filter\s*:/.test(d), where + " dims nothing with opacity or a filter");
      assert.ok(!/\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i.test(d), where + " names no purple");
      const D = decls(d);
      for (const [prop, v] of Object.entries(D)) {
        if (!COLOUR_PROP.test(prop)) continue;
        for (const m of v.matchAll(/var\((--[a-z0-9-]+)\)/g)) for (const th of ["light", "dark"]) {
          assert.match(T[th][m[1]] || "", /^#[0-9a-f]{6}$/, where + " " + prop + ": " + m[1] + " is a colour of the " + th + " block");
          assert.ok(!purple(T[th][m[1]]), where + " " + prop + ": " + m[1] + " " + T[th][m[1]] + " is not purple in " + th);
        }
      }
      const svgText = s.some(x => /\btext$/.test(x));
      const ink = tok(D.color) || (svgText ? tok(D.fill) : null), ground = tok(D.background) || tok(D["background-color"]);
      for (const th of ["light", "dark"]) {
        if (ink) for (const g of ground ? [ground] : svgText ? ["--surface", "--surface-2"] : GROUNDS) {
          const r = ratio(T[th][ink], T[th][g]);
          assert.ok(r >= 4.5, where + ": " + ink + " on " + g + " is " + r.toFixed(2) + ":1 in " + th + " (needs 4.5)");
          pairs++;
        }
        // a chart's mark is told apart by its fill; a box in a diagram by its outline (its fill is a surface its text sits on)
        const mark = !svgText && (tok(D.stroke) || tok(D.fill));
        if (mark) for (const g of ["--surface", "--bg"]) { const r = ratio(T[th][mark], T[th][g]); assert.ok(r >= 3, where + ": the mark " + mark + " on " + g + " is " + r.toFixed(2) + ":1 in " + th + " (needs 3)"); pairs++; }
      }
    }
    assert.ok(pairs >= 60, "the colour pairs of the new parts were all measured (" + pairs + ")");
  }
});

const stub = () => ({
  "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: 1000, commit: "abc1234", sig: "s", dropped: 0, withdrawn_cut: 0, units: [] } },
  "/api/themes": { state: "ok", facts: { version: 1, at: 1000, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
});
test("AC14: every surviving new part draws in light and dark theme, from file:// and over http, with no console error", async () => {
  const routes = NEW.map(([id, , route]) => [id, route]).concat(ALSO);
  const h0 = loadPage({ protocol: "http:", hash: "", live: true, facts: stub() });
  await h0.flush();
  const regIds = new Set((h0.json("typeof SURFACES === 'undefined' ? [] : SURFACES") || []).map(s => s.id));
  const live = h0.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || [];
  let checked = 0;
  for (const [id, hash] of routes) {
    if (!regIds.has(id) || live.includes(id)) continue;
    if ((hash.startsWith("#/designs/") || hash.startsWith("#/raftlist/")) && !regIds.has("reader")) continue;
    checked++;
    for (const proto of ["file:", "http:"]) {
      const p = loadPage({ protocol: proto, hash, live: proto === "http:", facts: stub() });
      await p.flush();
      for (const theme of ["dark", "light"]) {
        p.click('#top [data-act="theme"]');
        await p.flush();
        assert.equal(p.doc.documentElement.getAttribute("data-theme"), theme, "the theme switch sets " + theme);
        p.tick(4);
        assert.ok(p.all('[data-mock-of="' + id + '"]').length >= 1, proto + " " + hash + ": " + id + " shows in " + theme);
      }
      assert.deepEqual(p.registry.errors, [], proto + " " + hash + ": no console error in either theme");
    }
  }
  if (!checked) {
    for (const proto of ["file:", "http:"]) {
      const p = loadPage({ protocol: proto, hash: "", live: proto === "http:", facts: stub() });
      await p.flush();
      assert.deepEqual(p.registry.errors, [], proto + ": no console error");
    }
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

test("AC15: f0578's gate tool passes on the page, and refuses a new block that touches the DOM, a new part with no registry row and a new part whose owner names no ticket", async () => {
  const good = await runTool(APP);
  assert.equal(good.code, 0, "the tool passes on the page: " + good.out);
  assert.equal(good.out.trim(), "ok");
  const { page, live } = readApp();
  // each case breaks a new part that is still a mock (one its owner turned live has no block to break)
  const blocks = inlineScripts(page).filter(s => "data-mock" in s.attrs).map(s => s.attrs["data-mock"]);
  const reg0 = loadPage({ protocol: "file:", hash: "" }).json("SURFACES") || [];
  const mocks = NEW.map(r => r[0]).filter(id => blocks.includes(id));
  const pool = mocks.length ? mocks : blocks;
  const ownedPool = pool.filter(id => reg0.some(r => r.id === id && r.owner));
  assert.ok(pool.length >= 1, "at least one mock block exists on the page");
  const a = pool[0], b = pool[Math.min(1, pool.length - 1)], c = ownedPool[ownedPool.length - 1] || pool[pool.length - 1];
  const re = s => s.replace(/[.*+?^$()|[\]\\]/g, "\\$&");
  const cases = [
    ["the " + a + " block touches the DOM", p => p.replace(new RegExp('(<script data-mock="' + re(a) + '">MOCK\\.block\\("' + re(a) + '", \\(\\) => \\{)'), "$1\n  document.title = 'x';"), new RegExp("FAIL isolated " + re(a))],
    ["the " + b + " part has no registry row", p => p.replace(new RegExp('\\n  \\{ id: "' + re(b) + '",[^\\n]*'), ""), new RegExp("FAIL unknown " + re(b))],
    ...(ownedPool.length ? [["the " + c + " part names an owner that is no ticket", p => p.replace(new RegExp('(\\{ id: "' + re(c) + '",[^\\n]*owner: ")[fdc]\\d{4}(")'), "$1f9999$2"), new RegExp("FAIL owner " + re(c))]] : []),
  ];
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "f0580-gate-"));
  try {
    const res = await Promise.all(cases.map(([what, edit], i) => {
      const d = path.join(dir, "app" + i), changed = edit(page);
      assert.notEqual(changed, page, what + ": the copy differs from the page");
      fs.mkdirSync(d);
      fs.writeFileSync(path.join(d, "index.html"), changed);
      fs.writeFileSync(path.join(d, "live.js"), live);
      return runTool(d);
    }));
    cases.forEach(([what, , want], k) => { assert.equal(res[k].code, 1, what + ": the tool fails"); assert.match(res[k].out, want, what + ": " + res[k].out); });
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});
