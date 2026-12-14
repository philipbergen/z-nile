// c0596: the per-surface proof. For each mock surface of the registry, in a copy of the app under the system's temporary directory
// its `data-mock` block is dropped and a stub renderer is registered in live.js (a part for a dotted id, a main painter otherwise),
// as a later ticket that makes the surface live would leave it; then every case of f0578's, f0579's and f0580's promoted specs must
// pass on that copy. The repository is only read. Run, from z-nile/:
//   ZN_APP_DIR=<z-nile/app> node <this file> [surface ids...]      (default: every surface with a block)
// f0579 AC17 and f0580 AC16 compare the page with the merge base: ZN_BASE_APP names the unchanged app for them.
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawn } from "node:child_process";

const APP = process.env.ZN_APP_DIR;
if (!APP) { console.error("set ZN_APP_DIR to the z-nile/app folder"); process.exit(2); }
const HOME = path.resolve(APP, "..");
const SPECS = path.join(HOME, "tests", "acceptance");
/* [file, cases left out]: the gate tool's own cases (they run tests/tooling/app-surfaces.node.js and app-live.node.js, which pin the
   shape of the app with every surface mock: a kit part used by no block, "Board starts simulated") belong to the gate's tooling specs,
   not to the cases of f0578, f0579 and f0580 that name a mock surface */
const ALL = [["f0578/surfaces"], ["f0578/live-table"], ["f0578/gate-checks", "^AC(8|13):"], ["f0579/views"], ["f0579/flow"], ["f0579/colours", "^AC16:"], ["f0580/surfaces"], ["f0580/approvals"], ["f0580/views"], ["f0580/colours", "^AC15:"]]
  .map(([f, skip]) => [path.join(SPECS, f + ".test.mjs"), skip]);
const FILES = process.env.PS_ONLY ? ALL.filter(([f]) => process.env.PS_ONLY.split(",").some(k => f.includes(k))) : ALL;
const page = fs.readFileSync(path.join(APP, "index.html"), "utf8"), live = fs.readFileSync(path.join(APP, "live.js"), "utf8");
const blocks = [...page.matchAll(/<script data-mock="([a-z0-9.]+)">/g)].map(m => m[1]);
const ids = process.argv.length > 2 ? process.argv.slice(2) : blocks;

const dropBlock = id => page.replace(new RegExp('<script data-mock="' + id.replace(/\./g, "\\.") + '">[\\s\\S]*?</script>\\n?'), "");
const stub = id => id.includes(".")
  ? "liveSurface(" + JSON.stringify(id) + ", { part: () => '<p>STUB</p>' });\n"
  : "liveSurface(" + JSON.stringify(id) + ", { paint() { ensurePage(" + JSON.stringify(id) + "); $('#pg-body').innerHTML = '<p>STUB</p>'; }, fetch() {}, err: () => null });\n";

async function one(id) {
  if (!blocks.includes(id)) return { id, ok: false, text: "no data-mock block named " + id };
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "c0596-live-"));
  try {
    const z = path.join(dir, "z-nile");
    fs.mkdirSync(path.join(z, "app"), { recursive: true });
    fs.writeFileSync(path.join(z, "app", "index.html"), dropBlock(id));
    const at = live.indexOf("    /* the page's own start code ran before this script");
    if (at < 0) throw new Error("live.js has no start-code comment to register before");
    fs.writeFileSync(path.join(z, "app", "live.js"), live.slice(0, at) + "    " + stub(id) + live.slice(at));
    for (const e of fs.readdirSync(HOME)) if (!["app"].includes(e)) fs.symlinkSync(path.join(HOME, e), path.join(z, e));
    fs.symlinkSync(path.join(HOME, "..", ".trackers"), path.join(dir, ".trackers"));
    const env = Object.assign({}, process.env, { ZN_APP_DIR: path.join(z, "app"), ZN_BASE_APP: APP });
    for (const k of Object.keys(env)) if (k.startsWith("NODE_TEST")) delete env[k];
    const runs = await Promise.all(FILES.map(([f, skip]) => new Promise(res => {
      const c = spawn(process.execPath, ["--test", "--test-reporter=tap", ...(skip ? ["--test-skip-pattern", skip] : []), f], { env, cwd: z });
      let s = ""; c.stdout.on("data", d => (s += d)); c.stderr.on("data", d => (s += d));
      const t = setTimeout(() => c.kill("SIGKILL"), 600000);
      c.on("close", code => { clearTimeout(t); res({ code, s }); });
    })));
    const out = { code: runs.some(r => r.code !== 0) ? 1 : 0, s: runs.map(r => r.s).join("\n") };
    const n = k => runs.reduce((a, r) => a + Number((r.s.match(new RegExp("^# " + k + " (\\d+)", "m")) || [0, 0])[1]), 0);
    const failed = [...out.s.matchAll(/^\s*not ok \d+ - (.*)$/gm)].map(m => m[1].slice(0, 90));
    return { id, ok: out.code === 0, text: (process.env.PS_VERBOSE ? out.s.split("\n").filter(l => /^\s*(not ok|error:)/.test(l)).join("\n").slice(0, 6000) + "\n" : "") + "pass " + n("pass") + " fail " + n("fail") + (failed.length ? "\n    " + failed.join("\n    ") : "") };
  } finally {
    if (process.env.PS_KEEP) console.log("kept " + dir); else fs.rmSync(dir, { recursive: true, force: true });
  }
}

let bad = 0, next = 0;
const worker = async () => {
  while (next < ids.length) {
    const r = await one(ids[next++]);
    if (!r.ok) bad++;
    console.log((r.ok ? "ok   " : "FAIL ") + r.id + ": " + r.text);
  }
};
await Promise.all(Array.from({ length: Math.min(4, ids.length) }, worker));
console.log(bad ? bad + " of " + ids.length + " surfaces break a case" : "all " + ids.length + " surfaces: every case passes with the surface live");
process.exit(bad ? 1 : 0);
