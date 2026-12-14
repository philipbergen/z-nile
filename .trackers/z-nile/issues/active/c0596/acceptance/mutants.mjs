// c0596: each rewritten case of f0578's specs still fails on the wrong build it targets. Every mutant is a changed copy of the app
// (or, for the gate's two cases, of a home with the gate tool changed) in a fresh folder under the system's temporary directory,
// removed at the end; the repository is only read. Run: ZN_APP_DIR=<z-nile/app> F0578_SPECS=<f0578's specs folder> node mutants.mjs <page|live|gate>
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";

const APP = process.env.ZN_APP_DIR, SPECS = process.env.F0578_SPECS, GROUP = process.argv[2];
if (!APP || !SPECS || !["page", "live", "gate"].includes(GROUP)) { console.error("usage: ZN_APP_DIR=<app> F0578_SPECS=<folder> node mutants.mjs <page|live|gate>"); process.exit(2); }
const HOME = path.resolve(APP, "..");
const read = f => fs.readFileSync(path.join(APP, f), "utf8");
const once = (s, a, b) => {
  const n = typeof a === "string" ? s.split(a).length - 1 : (s.match(new RegExp(a.source, "g")) || []).length;
  if (n !== 1) throw new Error("the mutant's target is found " + n + " times, not once: " + a);
  return s.replace(a, b);
};
const dropBlock = (page, id) => once(page, new RegExp('<script data-mock="' + id.replace(/\./g, "\\.") + '">[\\s\\S]*?</script>\\n?'), "");

/* ac: [spec file, case prefix]; page/live/tool: the edit of the copy; want: what the failing case says */
const MUTANTS = {
  page: [
    { name: "AC1 a registry without f0578's board row", ac: ["surfaces.test.mjs", "AC1"], page: p => once(p, /\n  \{ id: "board", [^\n]*\n/, "\n"), want: /the registry lists f0578's surface board/ },
    { name: "AC2 a later surface left without its block", ac: ["surfaces.test.mjs", "AC2"], page: p => dropBlock(p, "designs"), want: /per registered surface that is not live/ },
    { name: "AC11 f0578's tickets block loses a button", ac: ["surfaces.test.mjs", "AC11"], page: p => once(p, "Clear filters", "Clear"), want: /keep today's button 'Clear filters'/ },
    { name: "AC7 a rail that counts every surface live from file://", ac: ["live-table.test.mjs", "AC7"], page: p => once(p, "const live = liveIds().filter(id => SURFACES.some(s => s.id === id)).length,", "const live = SURFACES.length,"), want: /the rail counts no live surface/ },
    { name: "AC5 a rail that counts one surface too few", ac: ["live-table.test.mjs", "AC5"], page: p => once(p, "total = SURFACES.length;", "total = SURFACES.length - 1;"), want: /the Coverage entry shows/ },
  ],
  live: [
    { name: "AC3 a later register of an id does not win", ac: ["live-table.test.mjs", "AC3"], live: l => once(l, /spec = spec \|\| \{\};\s*SURF\[id\] =/, "spec = spec || {}; if (SURF[id]) return; SURF[id] ="), want: /replaces the earlier one/ },
    { name: "AC5 Coverage counts one live surface too many", ac: ["live-table.test.mjs", "AC5"], live: l => once(l, "const n = rows.filter(r => live.has(r.id)).length;", "const n = rows.filter(r => live.has(r.id)).length + 1;"), want: /Coverage says how many are live/ },
  ],
  gate: [
    { name: "AC8 the gate tool never fails an owner no ticket holds", ac: ["gate-checks.test.mjs", "AC8"], tool: t => once(t, "else if (!KNOWN(root, r.owner)) out.push(", "else if (false) out.push("), want: /owner stats: the check fails/ },
    { name: "AC13 the stage never fails an owner no ticket holds", ac: ["gate-checks.test.mjs", "AC13"], tool: t => once(t, "else if (!KNOWN(root, r.owner)) out.push(", "else if (false) out.push("), want: /and shows the check's line/ },
  ],
};

/** A copy of the home: the app edited, the tooling folder with the tool edited, everything else linked to the real one. */
function build(dir, m) {
  const z = path.join(dir, "z-nile");
  fs.mkdirSync(path.join(z, "app"), { recursive: true });
  fs.writeFileSync(path.join(z, "app", "index.html"), m.page ? m.page(read("index.html")) : read("index.html"));
  fs.writeFileSync(path.join(z, "app", "live.js"), m.live ? m.live(read("live.js")) : read("live.js"));
  if (!m.tool) return z;
  const link = (from, to, skip) => { fs.mkdirSync(to, { recursive: true }); for (const e of fs.readdirSync(from)) if (!skip.includes(e)) fs.symlinkSync(path.join(from, e), path.join(to, e)); };
  link(HOME, z, ["app", "tests"]);
  link(path.join(HOME, "tests"), path.join(z, "tests"), ["tooling"]);
  link(path.join(HOME, "tests", "tooling"), path.join(z, "tests", "tooling"), ["app-surfaces.node.js"]);
  const tool = path.join(HOME, "tests", "tooling", "app-surfaces.node.js");
  fs.writeFileSync(path.join(z, "tests", "tooling", "app-surfaces.node.js"), m.tool(fs.readFileSync(tool, "utf8")));
  fs.symlinkSync(path.join(HOME, "..", ".trackers"), path.join(dir, ".trackers"));
  return z;
}

const env = Object.assign({}, process.env);
for (const k of Object.keys(env)) if (k.startsWith("NODE_TEST")) delete env[k];
let survived = 0;
for (const m of MUTANTS[GROUP]) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "c0596-mutant-"));
  try {
    const z = build(dir, m);
    const r = spawnSync(process.execPath, ["--test", "--test-name-pattern", "^" + m.ac[1] + ":", path.join(SPECS, m.ac[0])], { encoding: "utf8", timeout: 240000, env: Object.assign({}, env, { ZN_APP_DIR: path.join(z, "app") }) });
    const out = (r.stdout || "") + (r.stderr || "");
    if (r.status !== 0 && m.want.test(out)) console.log("killed: " + m.name);
    else { survived++; console.log("SURVIVED: " + m.name + (r.status === 0 ? " (the case passed)" : " (it failed, but not as the case says: " + m.want + ")\n" + out.slice(0, 1500))); }
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}
process.exit(survived ? 1 : 0);
