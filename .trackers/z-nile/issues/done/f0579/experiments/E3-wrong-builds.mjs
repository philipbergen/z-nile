// f0579 E3: the acceptance tests against wrong builds of the prototype page. Each mutant is a copy of the page with one fault;
// every test file runs on it and the failing ACs are printed. Usage: node wrong-builds.mjs <proto app dir> <tooling dir>
// <acceptance dir> <repo root> <out dir> [base app dir]. Writes only <out dir>.
import fs from "node:fs"; import path from "node:path"; import { spawnSync } from "node:child_process";
const [app, tooling, acc, root, out, baseApp] = process.argv.slice(2);
const page = fs.readFileSync(path.join(app, "index.html"), "utf8"), live = fs.readFileSync(path.join(app, "live.js"), "utf8");
const sub = (a, b) => p => { if (!p.includes(a)) throw new Error("anchor: " + a.slice(0, 50)); return p.replace(a, b); };
const M = {
  good: p => p,
  "hollow designs block": sub('  return { render, hear: (name, d) => name === "rafted" && $w.wsApply(s, d) };\n});</script>\n<script data-mock="raftlist">', '  return { render: () => "<p>Designs</p>", hear: (name, d) => name === "rafted" && $w.wsApply(s, d) };\n});</script>\n<script data-mock="raftlist">'),
  "flow block touches the DOM": sub("  function render() {\n    const plan = $w.wsPlan(s)", "  function render() {\n    document.title = 'Flow';\n    const plan = $w.wsPlan(s)"),
  "no registry row for ideas": p => p.replace(/\n  \{ id: "ideas",[^\n]*/, ""),
  "dead lens control": sub('if (name === "lens" && ["time", "cost", "rework"].includes(d.v)) { ui.lens = d.v; return null; }', ""),
  "dead drop (no shell drag)": sub('document.addEventListener("drop", e => {', 'document.addEventListener("x-drop", e => {'),
  "faint --feat in light": sub("--feat:#0b6156;", "--feat:#5fb3a8;"),
  "colour literal in the views' CSS": sub(".ws-seg.q{background:var(--tm-queue)}", ".ws-seg.q{background:#6b6255}"),
  "reader clips the Design": sub(".rd-body{white-space:pre-wrap;", ".rd-body{max-height:20em;overflow:hidden;white-space:pre-wrap;"),
  "rafted not told": sub('const rafted = (d, toast) => { $w.wsApply(s, d); return { toast, tell: [{ name: "rafted", data: d }] }; };', 'const rafted = (d, toast) => { $w.wsApply(s, d); return { toast }; };'),
  "an existing view edited": p => p.replace(/(<script data-mock="tickets">[\s\S]*?)(<\/script>)/, "$1\n/* edited */$2"),
};
const files = ["views.test.mjs", "flow.test.mjs", "colours.test.mjs"];
const runAll = dir => {
  const failed = [];
  for (const f of files) {
    const r = spawnSync(process.execPath, ["--test", path.join(acc, f)], { encoding: "utf8", env: Object.assign({}, process.env, { ZN_APP_DIR: dir, ZN_REPO_ROOT: root, ZN_BASE_APP: baseApp || "" }), timeout: 240000 });
    for (const m of (r.stdout || "").matchAll(/^not ok \d+ - (AC\d+)/gm)) failed.push(m[1]);
  }
  return failed;
};
for (const [k, f] of Object.entries(M)) {
  const d = path.join(out, k.replace(/\W+/g, "-"), "z-nile");
  fs.mkdirSync(path.join(d, "app"), { recursive: true }); fs.mkdirSync(path.join(d, "tests"), { recursive: true });
  if (!fs.existsSync(path.join(d, "tests", "tooling"))) fs.symlinkSync(tooling, path.join(d, "tests", "tooling"));
  fs.writeFileSync(path.join(d, "app", "index.html"), f(page)); fs.writeFileSync(path.join(d, "app", "live.js"), live);
  const t = Date.now(), failed = runAll(path.join(d, "app"));
  console.log((k + ":").padEnd(36), failed.length ? "fails " + failed.join(" ") : "all pass", "(" + ((Date.now() - t) / 1000).toFixed(1) + "s)");
}
