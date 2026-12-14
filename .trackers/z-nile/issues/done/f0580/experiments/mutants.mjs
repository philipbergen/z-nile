// f0580 mutants: one mutant per rule on a copy of the built page, run against the named spec case. Usage (under ./zn run):
//   node mut.mjs <repo root>. Copies live under <root>/.cache/f0580-mut-*, removed at the end. Prints one line per mutant.
import fs from "node:fs";
import path from "node:path";
import { spawnSync } from "node:child_process";
const root = process.argv[2];
const ACC = path.join(root, ".trackers/z-nile/issues/active/f0580/acceptance");
const T = path.join(root, "z-nile/tests/tooling");
const page0 = fs.readFileSync(path.join(root, "z-nile/app/index.html"), "utf8"), live0 = fs.readFileSync(path.join(root, "z-nile/app/live.js"), "utf8");
const sub = (s, a, b) => { const n = s.split(a).length - 1; if (n !== 1) throw new Error("anchor " + n + "x: " + a.slice(0, 70)); return s.replace(a, () => b); };
const block = (s, id, f) => { const a = s.indexOf('<script data-mock="' + id + '">'), b = s.indexOf("</script>", a); if (a < 0) throw new Error("no block " + id); return s.slice(0, a) + f(s.slice(a, b)) + s.slice(b); };
const M = [
  ["R1", "approvals.passkey row removed", "surfaces AC1", p => p.replace(/\n  \{ id: "approvals\.passkey",[^\n]*/, "")],
  ["R2", "the provisional chip never shows", "surfaces AC1", p => sub(p, 'const prov = id => row(id).layout === "provisional";', "const prov = id => false;")],
  ["R3", "the drawer sends an empty note", "approvals AC2", p => sub(p, "if (!note.trim()) { err = \"Write a note for the worker before sending it back.\"", "if (false) { err = \"\"")],
  ["R4", "Approve never tells ruled", "approvals AC2", p => sub(p, 'if (name === "yes-approve" && was !== "approved" && $w.st.status[tid] === "approved")', 'if (false)')],
  ["R5", "a key acts while a field has focus", "approvals AC3", p => sub(p, " || (f && (FIELD(f) || f.isContentEditable))) return;", ") return;")],
  ["R5", "the shortcut ignores data-keys-off (keys act behind the passkey prompt)", "app-live", p => sub(p, '$("[data-keys-off]", k)', "false")],
  ["R3", "every act focuses the first prompt (the newly-opened guard dropped)", "app-live", p => sub(p, "opened = ids.filter(id => !(id in was))", "opened = ids")],
  ["R3", "Escape closes the first prompt, not the one opened last", "app-live", p => sub(p, "rank(x) > rank(b)", "false")],
  ["R4", "approvals.guesses takes a ruled for any g", "app-live", p => sub(p, 'if (name === "ruled" && /^G\\d+$/.test(d.g || "")) { const t', 'if (name === "ruled") { const t')],
  ["R6", "the staged banner does not land", "approvals AC4", p => block(p, "approvals.staged", t => sub(t, 'if (name !== "land" || landed) return null;', "return null;"))],
  ["R7", "the diff says nothing for an unknown id", "approvals AC5", p => p.replaceAll("There is no ticket or raft", "Nothing for")],
  ["R8", "triage Save does not check fixes", "app-live", p => sub(p, "const b = bad(t.deps, /^[fdc]\\d{4}$/).concat(bad(t.fixes, /^([fdc]\\d{4}|R\\d{4})$/));\n      if (b.length) { t.err", "const b = bad(t.deps, /^[fdc]\\d{4}$/);\n      if (b.length) { t.err")],
  ["R9", "Next up is empty", "views AC7", p => sub(p, "next = q.work.slice(0, 6)", "next = q.work.slice(0, 0)")],
  ["R10", "Release claim does nothing", "views AC7", p => block(p, "workers.claims", t => sub(t, 'if (name !== "release") return null;', "return null;"))],
  ["R11", "loading a saved view keeps the bucket", "app-live", p => sub(p, "slice: v.slice, bucket: v.bucket, range: v.range }; msg", "slice: v.slice, bucket: q.bucket, range: v.range }; msg")],
  ["R12", "the Talk note is not cut at 300", "app-live", p => sub(p, "note = d.value.slice(0, 300);", "note = d.value;")],
  ["R13", "a blob: picture URL is accepted", "app-live", p => sub(p, "/^data:image\\/(png|jpeg|gif|webp);/.test(f.url", "/^(data:image\\/(png|jpeg|gif|webp);|blob:)/.test(f.url")],
  ["R14", "Launch background worker does nothing", "surfaces AC11", p => block(p, "workers.spawn", t => sub(t, 'if (name !== "spawn") return null;', "return null;"))],
  ["R15", "Coverage has no No ticket yet list", "surfaces AC12", p => p, l => sub(l, '"</tbody></table></div>" + noTicket(rows);', '"</tbody></table></div>";')],
  ["R16", "refusals in --line-ui (contrast)", "colours AC13", p => sub(p, ".pl-err{color:var(--risky)", ".pl-err{color:var(--line-ui)")],
  ["R17", "the workers repaint drops the parts it did not place", "colours AC14", p => p, l => sub(l, 'paintBody("workers", "wlayout", fill(', '(b => { $("#pg-body").innerHTML = b; })(fill(')],
  ["R18", "approvals.rulings sets document.title", "colours AC15", p => block(p, "approvals.rulings", t => sub(t, "  function render() {\n", "  function render() {\n    document.title = 'Rulings';\n"))],
  ["R19", "workers.queue owner changed to f0437", "surfaces AC16", p => sub(p, '{ id: "workers.queue", title: "Work queue", where: "in Workers", route: "#/workers", owner: "f0566" }', '{ id: "workers.queue", title: "Work queue", where: "in Workers", route: "#/workers", owner: "f0437" }')],
  ["R20", "the No ticket yet list holds owned rows too", "surfaces AC12", p => p, l => sub(l, "const none = rows.filter(r => !r.owner);", "const none = rows;")],
  ["R21", "the kit holds a state every block would share (a plain array in KIT)", "colours AC15", p => sub(p, "const KIT = Object.freeze({", "const KIT = Object.freeze({\n  shared: [],")],
  ["R22", "a block fetches", "colours AC15", p => block(p, "approvals.rulings", t => sub(t, "  function render() {\n", "  function render() {\n    fetch('/api/x');\n"))],
  ["R23", "stats.explorer block deleted and no live part registered", "surfaces AC1", p => p.replace(/<script data-mock="stats\.explorer">[\s\S]*?<\/script>\n?/, "")],
  ["R24", "a part row added with no block", "colours AC15", p => sub(p, "\n];\nSURFACES.forEach", '\n  { id: "workers.extra", title: "Extra", where: "in Workers", route: "#/workers", owner: "f0566" },\n];\nSURFACES.forEach')],
];
const tmp = fs.mkdtempSync(path.join(root, ".cache", "f0580-mut-"));
let n = 0, survived = 0;
const run = (page, live, spec) => {
  const d = path.join(tmp, "v" + n++), app = path.join(d, "z-nile", "app"), tt = path.join(d, "z-nile", "tests", "tooling");
  fs.mkdirSync(app, { recursive: true }); fs.mkdirSync(tt, { recursive: true });
  fs.writeFileSync(path.join(app, "index.html"), page); fs.writeFileSync(path.join(app, "live.js"), live);
  for (const f of ["app-surfaces.node.js", "app-page-harness.js"]) fs.copyFileSync(path.join(T, f), path.join(tt, f));
  const env = Object.assign({}, process.env, { ZN_APP_DIR: app, ZN_REPO_ROOT: root });
  let r;
  if (spec === "app-live") r = spawnSync(process.execPath, [path.join(T, "app-live.node.js"), app], { encoding: "utf8", env, timeout: 300000 });
  else { const [f, ac] = spec.split(" "); r = spawnSync(process.execPath, ["--test", "--test-name-pattern", "^" + ac + ":", path.join(ACC, f + ".test.mjs")], { encoding: "utf8", env, timeout: 300000 }); }
  const out = (r.stdout || "") + (r.stderr || "");
  const ls = out.split("\n"), ei = ls.findIndex(l => /^\s*error: /.test(l));
  const line = spec === "app-live" ? (ls.find(l => /^FAIL/.test(l)) || "") : ei >= 0 ? (/\|-$/.test(ls[ei]) ? ls[ei + 1] : ls[ei]) : (ls.find(l => /^# fail/.test(l)) || "");
  return { code: r.status, line: line.trim().slice(0, 150) };
};
try {
  const g = [run(page0, live0, "surfaces AC1"), run(page0, live0, "app-live")];
  console.log("unmutated: surfaces AC1 exit " + g[0].code + ", app-live exit " + g[1].code);
  for (const [rule, what, spec, ep, el] of M) {
    const r = run(ep(page0), el ? el(live0) : live0, spec);
    const killed = r.code !== 0;
    if (!killed) survived++;
    console.log("| " + rule + " | " + spec + " | " + what + " | " + (killed ? "killed" : "survived") + " | exit " + r.code + ": " + r.line);
  }
} finally { fs.rmSync(tmp, { recursive: true, force: true }); }
console.log(survived ? survived + " survived" : "all killed");
