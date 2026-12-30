// f0630 AC11: zero purple, WCAG 4.5:1 text and 3:1 UI/edge/mark contrast in both light and dark themes,
// no color literals / opacity / filter dimming in Grand Plan CSS or mock blocks, and clean rendering in light and dark themes.
// Run: ZN_APP_DIR=<z-nile/app> node --test colours.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import vm from "node:vm";
import { loadPage, readApp, inlineScripts } from "./page-harness.mjs";
import { NOW_MS, daemon } from "./facts.mjs";

const lum = h => {
  const c = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255).map(v => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const ratio = (a, b) => {
  const x = lum(a), y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};
const hueSat = h => {
  const [r, g, b] = [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16) / 255);
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), d = mx - mn;
  if (!d) return [0, 0];
  let H = mx === r ? ((g - b) / d) % 6 : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  H *= 60;
  if (H < 0) H += 360;
  const L = (mx + mn) / 2;
  return [H, (d / (1 - Math.abs(2 * L - 1))) * 100];
};
const isPurple = h => { const [H, S] = hueSat(h); return H >= 235 && H <= 322 && S >= 15; };
const tokensOf = page => {
  const out = {};
  for (const [k, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) {
    const m = re.exec(page);
    out[k] = {};
    if (m) for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]*)\b/g)) out[k][t[1]] = t[2].trim().toLowerCase();
  }
  return out;
};
const rulesOf = css => Array.from(css.matchAll(/([^{}]+)\{([^{}]*)\}/g)).map(m => [m[1].trim().split(",").map(s => s.trim()), m[2]]);
const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;

test("AC11: Grand Plan tokens and CSS keep zero purple, WCAG 4.5:1 text and 3:1 UI/edge contrast in both themes, no literal colors or opacity dimming, and clean light/dark renders", async () => {
  const { page } = readApp();
  const T = tokensOf(page);
  const SURFACES_BG = ["--bg", "--surface", "--surface-2", "--tint"];
  const TEXT_TOKENS = ["--mock", "--feat", "--chore", "--defect", "--tm-active", "--tm-owner", "--tm-queue", "--edge-up", "--edge-down"];
  const PROJ_INDEXES = [0, 1, 2, 3, 4, 5];

  for (const theme of ["light", "dark"]) {
    const t = T[theme];
    assert.ok(t && Object.keys(t).length > 0, theme + " theme token block exists");
    // Every hex token in the block must be 6-digit hex and non-purple
    for (const [name, val] of Object.entries(t)) {
      assert.match(val, /^#[0-9a-f]{6}$/, theme + " " + name + " is 6-digit hex: " + val);
      assert.ok(!isPurple(val), theme + " " + name + " (" + val + ") must not be purple");
    }
    // Check all 6 project badge color pairs (--proj-0..5 and --proj-0-bg..5-bg)
    for (const i of PROJ_INDEXES) {
      const fg = "--proj-" + i, bg = "--proj-" + i + "-bg";
      assert.ok(t[fg] && t[bg], theme + " defines " + fg + " and " + bg);
      for (const s of [bg, ...SURFACES_BG]) {
        const r = ratio(t[fg], t[s]);
        assert.ok(r >= 4.5, theme + " " + fg + " on " + s + " contrast " + r.toFixed(2) + " < 4.5");
      }
      for (const ink of ["--text", "--text-2"]) {
        const r = ratio(t[ink], t[bg]);
        assert.ok(r >= 4.5, theme + " " + ink + " on " + bg + " contrast " + r.toFixed(2) + " < 4.5");
      }
    }
    // Check core view tokens and --line-ui
    for (const n of TEXT_TOKENS) {
      assert.ok(t[n], theme + " defines " + n);
      for (const s of SURFACES_BG) {
        const r = ratio(t[n], t[s]);
        assert.ok(r >= 4.5, theme + " " + n + " on " + s + " contrast " + r.toFixed(2) + " < 4.5");
      }
    }
    for (const s of SURFACES_BG) {
      const r = ratio(t["--line-ui"], t[s]);
      assert.ok(r >= 3, theme + " --line-ui on " + s + " contrast " + r.toFixed(2) + " < 3");
    }
  }

  // Check LiveApp.GV_RULES and LiveApp.GV_CSS
  const p = loadPage({ protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts: daemon() });
  await p.flush();
  const gvRules = vm.runInContext("LiveApp.GV_RULES", p.box);
  const gvCss = String(vm.runInContext("LiveApp.GV_CSS", p.box) || "");
  assert.ok(Array.isArray(gvRules) && gvRules.length >= 10, "LiveApp.GV_RULES exports at least 10 checked color pairs");
  assert.ok(gvCss.length > 0, "LiveApp.GV_CSS is non-empty");
  assert.ok(!COLOUR_LIT.test(gvCss), "LiveApp.GV_CSS contains no color literal");
  assert.ok(!PURPLE_NAME.test(gvCss), "LiveApp.GV_CSS names no purple");
  assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(gvCss), "LiveApp.GV_CSS uses no opacity or filter dimming");
  for (const r of gvRules) {
    assert.ok(r.sel && r.color && r.bg && r.mark, "GV_RULES entry has sel, color, bg, mark: " + JSON.stringify(r));
    const min = r.min || 4.5;
    for (const theme of ["light", "dark"]) {
      const fg = T[theme][r.color], bg = T[theme][r.bg];
      assert.ok(fg && bg, theme + " defines " + r.color + " and " + r.bg + " for " + r.sel);
      const c = ratio(fg, bg);
      assert.ok(c >= min, theme + " " + r.sel + " (" + r.color + " on " + r.bg + ") contrast " + c.toFixed(2) + " < " + min);
    }
  }

  // Check Grand Plan CSS rules in index.html (.gv-*) and all data-mock blocks have zero literal colors, purple names, or opacity dimming
  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  const gvPageRules = rulesOf(styleText).filter(([s]) => s.some(x => /\.gv-/.test(x)));
  assert.ok(gvPageRules.length >= 15, "index.html defines at least 15 .gv- CSS rules");
  for (const [s, d] of gvPageRules) {
    assert.ok(!COLOUR_LIT.test(d), s.join(",") + " contains no color literal");
    assert.ok(!PURPLE_NAME.test(d), s.join(",") + " names no purple");
    assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(d), s.join(",") + " dims nothing with opacity or filter");
  }
  for (const b of inlineScripts(page).filter(s => "data-mock" in s.attrs)) {
    assert.ok(!COLOUR_LIT.test(b.text), b.attrs["data-mock"] + " block contains no color literal");
    assert.ok(!PURPLE_NAME.test(b.text), b.attrs["data-mock"] + " block names no purple");
    assert.ok(!/\bopacity\s*:/.test(b.text), b.attrs["data-mock"] + " block dims nothing with opacity");
  }

  // Render cleanly in light and dark themes from file:// and http:
  for (const proto of ["file:", "http:"]) {
    const q = loadPage({ protocol: proto, hash: "#/plan", live: true, now: NOW_MS, facts: daemon() });
    await q.flush();
    assert.equal(q.doc.documentElement.getAttribute("data-theme"), "light", proto + " defaults to light theme");
    assert.equal(q.registry.errors.length, 0, proto + " light theme has zero errors");
    q.click('[data-act="theme"]');
    await q.flush();
    assert.equal(q.doc.documentElement.getAttribute("data-theme"), "dark", proto + " toggles to dark theme");
    assert.equal(q.registry.errors.length, 0, proto + " dark theme has zero errors");
  }
});
