// f0580 E3: runs f0580's acceptance tests on the prototype page, on wrong builds of it (each must turn at least one AC red)
// and on correct variants a later ticket may make (each must keep every AC green), and on any other app folders named
// (today's page, f0579's prototype: reported per AC). Usage, under `./zn run --time 900 --`:
//   node E3-variants.mjs <f0580 prototype app dir> <folder holding app-surfaces.node.js and app-page-harness.js> <repository root> [<other app dir> ...]
// Each page is written to a fresh folder under <repository root>/.cache/ (removed at the end) laid out as z-nile/app beside
// z-nile/tests/tooling, so the tests find f0578's gate tool; nothing else in the repository is written.
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const [good, tools, root, ...others] = process.argv.slice(2);
if (!good || !tools || !root) { console.error("usage: node E3-variants.mjs <app dir> <tools dir> <repo root> [<other app dir> ...]"); process.exit(2); }
const ACC = path.join(path.dirname(fileURLToPath(import.meta.url)), "..", "acceptance");
const FILES = ["surfaces", "approvals", "views", "colours"].map(f => path.join(ACC, f + ".test.mjs"));
const page0 = fs.readFileSync(path.join(good, "index.html"), "utf8"), live0 = fs.readFileSync(path.join(good, "live.js"), "utf8");
const sub = (s, from, to) => { const n = s.split(from).length - 1; if (n !== 1) throw new Error("variant anchor found " + n + " times: " + String(from).slice(0, 80)); return s.replace(from, to); };
const block = (s, id, f) => { const a = s.indexOf('<script data-mock="' + id + '">'), b = s.indexOf("</script>", a); if (a < 0) throw new Error("no block " + id); return s.slice(0, a) + f(s.slice(a, b)) + s.slice(b); };
const dropBlock = (s, id) => s.replace(new RegExp('<script data-mock="' + id.replace(/\./g, "\\.") + '">[\\s\\S]*?</script>\\n?'), "");
/* a part turned live as f0578's gate checks do it: registered in live.js's table, and the rail drawn again with it counted */
const livePart = (id, html) => "\n;LiveApp.result.register(" + JSON.stringify(id) + ", { part: () => " + JSON.stringify(html) + ", fetch() {}, err: () => null });\n;renderRail();\n";

const WRONG = [
  ["a hollow block: stats.explorer draws only its heading", p => block(p, "stats.explorer", t => sub(t, "  function render() {\n", "  function render() {\n    return '<section class=\"pl-stx\"><h2>Explore the stats</h2></section>';\n"))],
  ["a dead control: Release claim does nothing", p => block(p, "workers.claims", t => sub(t, '    if (name !== "release") return null;\n', "    return null;\n"))],
  ["an unmarked part: the shell draws workers.spawn without its mark", p => sub(p, "'<div data-slot=\"' + id + '\">' + MOCK.render(id, route) + \"</div>\"", "'<div data-slot=\"' + id + '\">' + (id === \"workers.spawn\" ? MOCK.inner(id, route) : MOCK.render(id, route)) + \"</div>\"")],
  ["a missing registry row: approvals.passkey", p => p.replace(/\n  \{ id: "approvals\.passkey",[^\n]*/, "")],
  ["a block touching the DOM: approvals.rulings sets the title", p => block(p, "approvals.rulings", t => sub(t, "  function render() {\n", "  function render() {\n    document.title = 'Rulings';\n"))],
  ["a contrast failure: refusals in --line-ui", p => sub(p, ".pl-err{color:var(--risky)", ".pl-err{color:var(--line-ui)")],
  ["a purple literal on the provisional chip", p => sub(p, ".mock-prov{display:inline-block;margin-left:6px;color:var(--text-2)", ".mock-prov{display:inline-block;margin-left:6px;color:#7c3aed")],
  ["a new part's owner changed: approvals.idea to f0563", p => sub(p, '{ id: "approvals.idea", title: "New idea", where: "in Approvals, with its dialog", route: "#/approvals", owner: "f0482" }', '{ id: "approvals.idea", title: "New idea", where: "in Approvals, with its dialog", route: "#/approvals", owner: "f0563" }')],
  ["an existing surface's owner changed: workers.queue to f0437", p => sub(p, '{ id: "workers.queue", title: "Work queue", where: "in Workers", route: "#/workers", owner: "f0566" }', '{ id: "workers.queue", title: "Work queue", where: "in Workers", route: "#/workers", owner: "f0437" }')],
  ["a key acts while a field has focus", p => sub(p, " || (f && (FIELD(f) || f.isContentEditable))) return;", ") return;")],
  ["the reader ignores `also`: no diff in the item reader", p => sub(p, '(s.id.indexOf(main + ".") === 0 || String(s.also || "").split(" ").includes(main))', 's.id.indexOf(main + ".") === 0')],
  ["Coverage has no 'No ticket yet' list", p => p, l => sub(l, '"</tbody></table>" + noTicket(rows);', '"</tbody></table>";')],
  ["the workers stream repaint drops the parts it did not place", p => p, l => sub(l, "      v.scrollTop = sc;\n      withParts();\n    }\n    g.renderWorkers", "      v.scrollTop = sc;\n    }\n    g.renderWorkers")],
  ["the talk note is not handed over", p => block(p, "talk", t => sub(t, '(note.trim() ? " with your note: " + note.trim() : " with no note")', '" with no note"'))],
  ["the Escape key no longer closes New idea", p => sub(p, 'if (e.key === "Escape") { if (modalOf) closeModal();', 'if (e.key === "Escape") { if (modalOf) {}')],
];
const CORRECT = [
  ["a later ticket adds another part to Workers", p => sub(p, "\n];\nSURFACES.forEach", '\n  { id: "workers.extra", title: "Extra", where: "in Workers", route: "#/workers", owner: "f0566" },\n];\nSURFACES.forEach').replace('<script id="shell">', '<script data-mock="workers.extra">MOCK.block("workers.extra", () => {\n  return { render: () => "<p>An extra part of Workers, owned by f0566.</p>" };\n});</script>\n<script id="shell">')],
  ["f0446 turns stats.explorer live: its block deleted, a live part registered", p => dropBlock(p, "stats.explorer"), l => l + livePart("stats.explorer", "<section><h2>Explore the stats</h2><p>live</p></section>")],
  ["f0482 turns approvals.guesses live", p => dropBlock(p, "approvals.guesses"), l => l + livePart("approvals.guesses", "<section><h3>Guesses</h3><p>live</p></section>")],
  ["f0566 turns workers.claims live", p => dropBlock(p, "workers.claims"), l => l + livePart("workers.claims", "<section><h3>Silent &amp; expired claims</h3><p>live</p></section>")],
];

fs.mkdirSync(path.join(root, ".cache"), { recursive: true });
const tmp = fs.mkdtempSync(path.join(root, ".cache", "f0580-e3-"));
let n = 0;
function run(page, live) {
  const d = path.join(tmp, "v" + n++), app = path.join(d, "z-nile", "app"), tt = path.join(d, "z-nile", "tests", "tooling");
  fs.mkdirSync(app, { recursive: true }); fs.mkdirSync(tt, { recursive: true });
  fs.writeFileSync(path.join(app, "index.html"), page); fs.writeFileSync(path.join(app, "live.js"), live);
  for (const f of ["app-surfaces.node.js", "app-page-harness.js"]) fs.copyFileSync(path.join(tools, f), path.join(tt, f));
  const r = spawnSync(process.execPath, ["--test", "--test-reporter=spec", ...FILES], { encoding: "utf8", env: Object.assign({}, process.env, { ZN_APP_DIR: app, ZN_REPO_ROOT: root }), maxBuffer: 64 << 20, timeout: 600000 });
  const out = (r.stdout || "") + (r.stderr || "");
  const res = {};
  for (const m of out.matchAll(/^(✔|✖) (AC\d+):/gm)) if (!(m[2] in res) || m[1] === "✖") res[m[2]] = m[1] === "✔";
  return { code: r.status, res };
}
const red = r => Object.keys(r.res).filter(k => !r.res[k]).sort((a, b) => +a.slice(2) - +b.slice(2));
let bad = 0;
try {
  const g = run(page0, live0);
  console.log("prototype: " + (g.code === 0 && !red(g).length ? "all " + Object.keys(g.res).length + " ACs pass" : "FAILS " + red(g).join(" ")));
  if (g.code !== 0) bad++;
  for (const [what, ep, el] of WRONG) {
    const r = run(ep(page0), el ? el(live0) : live0);
    const ok = r.code !== 0 && red(r).length > 0;
    console.log((ok ? "caught  " : "MISSED  ") + what + ": red " + (red(r).join(" ") || "none"));
    if (!ok) bad++;
  }
  for (const [what, ep, el] of CORRECT) {
    const r = run(ep(page0), el ? el(live0) : live0);
    const ok = r.code === 0 && !red(r).length;
    console.log((ok ? "green   " : "BROKEN  ") + what + (ok ? "" : ": red " + red(r).join(" ")));
    if (!ok) bad++;
  }
  for (const o of others) {
    const r = run(fs.readFileSync(path.join(o, "index.html"), "utf8"), fs.readFileSync(path.join(o, "live.js"), "utf8"));
    const all = Object.keys(r.res).sort((a, b) => +a.slice(2) - +b.slice(2));
    console.log("other " + o + ": red " + (red(r).join(" ") || "none") + "; green " + (all.filter(k => r.res[k]).join(" ") || "none"));
  }
} finally { fs.rmSync(tmp, { recursive: true, force: true }); }
console.log(bad ? bad + " variant(s) not as expected" : "every wrong build caught, every correct variant green");
process.exit(bad ? 1 : 0);
