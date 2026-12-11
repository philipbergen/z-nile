// f0579 E1: builds f0579's prototype page on top of f0578's E11 prototype page: the eight colour tokens in both theme blocks, the
// views' CSS, the kit's ws* parts, five registry rows, five mock blocks, and the shell's NAV, routes, Shift on a click and
// drag-and-drop. Usage: node build.mjs <f0578 E11 app dir> <this folder> <out app dir>. Writes only <out app dir>.
import fs from "node:fs";
import path from "node:path";
const [base, src, out] = process.argv.slice(2);
let page = fs.readFileSync(path.join(base, "index.html"), "utf8");
const read = f => fs.readFileSync(path.join(src, f), "utf8");
const once = (what, from, to) => { const i = page.indexOf(from); if (i < 0 || page.indexOf(from, i + 1) >= 0 && what !== "first") throw new Error("anchor " + what + " not found once: " + from.slice(0, 60)); page = page.slice(0, i) + to + page.slice(i + from.length); };
const TOK = {
  light: "--feat:#0b6156; --chore:#824b00; --defect:#a61b1b; --tm-active:#0b6b4f; --tm-owner:#9c4a00; --tm-queue:#6b6255; --edge-up:#9c4a00; --edge-down:#0b6e63;",
  dark: "--feat:#6ee7d8; --chore:#fde073; --defect:#fecaca; --tm-active:#34d399; --tm-owner:#fb923c; --tm-queue:#b3a796; --edge-up:#fbbf24; --edge-down:#2dd4bf;",
};
once("first", "  color-scheme:light;\n}", "  " + TOK.light + "\n  color-scheme:light;\n}");
once("first", "  color-scheme:dark;\n}", "  " + TOK.dark + "\n  color-scheme:dark;\n}");
once("first", "</style>", read("views.css") + "</style>");
once("kit", "\nconst KIT = Object.freeze({\n", "\nconst KIT = Object.freeze({\n" + read("kit-parts.js"));
const reg = page.indexOf("\nconst SURFACES = [\n"), end = page.indexOf("\n];", reg);
page = page.slice(0, end) + "\n" + [
  '  { id: "ideas", title: "Ideas", where: "rail; #/ideas/<id> opens one idea", route: "#/ideas", owner: "f0563" },',
  '  { id: "flow", title: "Flow: the watershed of tributaries, rafts and tickets", where: "rail", route: "#/flow", owner: "f0565" },',
  '  { id: "designs", title: "Designs list", where: "rail", route: "#/designs", owner: "f0565" },',
  '  { id: "raftlist", title: "Rafts list", where: "rail", route: "#/raftlist", owner: "f0565" },',
  '  { id: "reader", title: "Item reader", where: "a row of Designs or Rafts, or an id in Flow\'s inspector; #/raftlist/<id> for a raft", route: "#/designs/c0553", owner: "f0565" },',
].join("\n") + page.slice(end);
const blocks = read("blocks.js").split(/^\/\/\/\/ (\S+)\n/m).slice(1);
let tags = "";
for (let i = 0; i < blocks.length; i += 2) tags += '<script data-mock="' + blocks[i] + '">' + blocks[i + 1].trim() + "</script>\n";
once("shell", '<script id="shell">', tags + '<script id="shell">');
once("nav", /const NAV = \[[^\n]*\];/.exec(page)[0], 'const NAV = [["themes", "board", "Themes"], ["ideas", "spark", "Ideas"], ["approvals", "inbox", "Approvals"], ["workers", "robot", "Workers"], ["stats", "chart", "Stats"], ["flow", "merge", "Flow"], ["designs", "image", "Designs"], ["raftlist", "layers", "Rafts"], ["tickets", "layers", "Tickets"], ["board", "board", "Board"], ["setup", "gear", "Setup"], ["coverage", "check", "Coverage"]];');
once("routes", '  if (a === "settings") return { view: "setup", kind: null, id: null, x: null };\n',
  '  if (a === "settings") return { view: "setup", kind: null, id: null, x: null };\n' +
  '  /* f0579: Ideas (one idea at #/ideas/<id>), Flow, and the Designs and Rafts lists, whose #/<list>/<id> is the item reader */\n' +
  '  if (a === "ideas") return { view: "ideas", kind: null, id: parts[1] || null, x: null };\n' +
  '  if (a === "flow") return { view: "flow", kind: null, id: null, x: null };\n' +
  '  if (a === "designs" || a === "raftlist") return { view: a, kind: parts[1] ? "reader" : null, id: parts[1] || null, x: null };\n');
once("shift", "  actOn(mark, a, Object.assign(fieldsOf(mark), dataOf(b)));", '  actOn(mark, a, Object.assign(fieldsOf(mark), dataOf(b), e.shiftKey ? { shift: "true" } : {}));');
once("drag", 'window.addEventListener("hashchange", applyRoute);',
  "/* f0579: drag and drop inside one mark: an element with data-drag dropped on an element with data-drop acts \"drop\" { from, to } */\n" +
  "let dragging = null;\n" +
  'const dropOf = e => { const t = dragging && e.target && e.target.closest ? e.target.closest("[data-drop]") : null, m = t && t.closest("[data-mock-of]"); return m && m.dataset.mockOf === dragging.id ? [t, m] : null; };\n' +
  'document.addEventListener("dragstart", e => { const el = e.target && e.target.closest ? e.target.closest("[data-drag]") : null, m = el && el.closest("[data-mock-of]"); dragging = m ? { id: m.dataset.mockOf, from: el.dataset.drag } : null; if (dragging && e.dataTransfer) { e.dataTransfer.setData("text/plain", dragging.from); e.dataTransfer.effectAllowed = "move"; } });\n' +
  'document.addEventListener("dragover", e => { if (dropOf(e)) e.preventDefault(); });\n' +
  'document.addEventListener("drop", e => { const hit = dropOf(e); if (!hit) return; e.preventDefault(); const from = dragging.from; dragging = null; actOn(hit[1], "drop", { from, to: hit[0].dataset.drop }); });\n' +
  'document.addEventListener("dragend", () => { dragging = null; });\n' +
  'window.addEventListener("hashchange", applyRoute);');
fs.mkdirSync(out, { recursive: true });
fs.writeFileSync(path.join(out, "index.html"), page);
fs.copyFileSync(path.join(base, "live.js"), path.join(out, "live.js"));
console.log("f0579 prototype page", page.length, "bytes,", page.split("\n").length, "lines");
