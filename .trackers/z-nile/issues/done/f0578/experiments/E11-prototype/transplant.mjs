// E11 (round 3, the owner's ruling "Share code, own data"): builds the prototype's kit and its mock blocks from today's page.
// Today's main <script> is parsed (acorn) into its top-level declarations. Each one a block reaches (through its adapter in
// adapters.js, one "//// <id>" section each, in today's order) becomes ONE part of the kit's frozen KIT table, written once:
// `name: $w => <today's declaration>`, where every other part it names is read as `$w.<name>` (scope-aware: a local of the same
// name is left alone). A part is a pure function of the world `$w` it is handed and holds nothing itself. `world()` makes a
// fresh world: each part is built on first use, in that world only. Each block makes its own world (`const $w = world();`),
// so every block holds its own data and the code is shared. The adapter prelude ("//// *") is parts too (the string holders
// that stand in for the DOM); an adapter's own declaration of a part's name is an override of that part in its world only.
// Usage: node transplant.mjs <today's index.html> <proto dir>  (writes <proto dir>/kit.js and <proto dir>/blocks.js).
// Needs acorn: ACORN=<path to acorn.mjs> (default: the one under /opt/homebrew/lib/node_modules/mcporter). An experiment only.
import fs from "node:fs";
const acorn = await import(process.env.ACORN || "/opt/homebrew/lib/node_modules/mcporter/node_modules/acorn/dist/acorn.mjs");
const src = fs.readFileSync(process.argv[2], "utf8"), P = process.argv[3];
const body = src.slice(src.indexOf("<script>\n") + 9, src.indexOf('</script>\n<script src="live.js">'));
const parse = code => acorn.parse(code, { ecmaVersion: "latest", sourceType: "script" });

/* today's top-level declarations, first one of a name wins */
const prog = parse(body), defs = new Map();
prog.body.forEach((s, i) => {
  if (s.type === "FunctionDeclaration") { if (!defs.has(s.id.name)) defs.set(s.id.name, { i, fn: true, text: body.slice(s.start, s.end) }); }
  else if (s.type === "VariableDeclaration") for (const d of s.declarations) if (d.id.type === "Identifier" && !defs.has(d.id.name)) defs.set(d.id.name, { i, fn: false, text: d.init ? body.slice(d.init.start, d.init.end) : "undefined" });
});
/* a top-level statement that completes a declaration comes with it (today: COUNT's statement fills in T's guesses) */
const countAt = defs.get("COUNT").i, fill = prog.body[countAt + 1];
if (!body.slice(fill.start, fill.end).startsWith("Object.keys(COUNT)")) throw new Error("COUNT's statement moved");
const ALSO = { T: body.slice(fill.start, fill.end) };
const KITH = ["esc", "pl", "I", "ic", "mono", "fmtDur", "ptTime", "money", "WSTATE", "prng"];
const GLOBAL = new Set(["document", "window", "location", "localStorage", "navigator", "setTimeout", "setInterval", "clearTimeout", "clearInterval", "Date", "Math", "JSON", "Object", "Array", "String", "Number", "Boolean", "Set", "Map", "WeakMap", "Intl", "Promise", "RegExp", "Error", "Symbol", "Infinity", "NaN", "undefined", "isNaN", "parseInt", "parseFloat", "encodeURIComponent", "decodeURIComponent", "console", "MOCK", "SURFACES", "world", "KIT", "$w", "arguments"]);

/* scope: the names a function binds (its params and every declaration in its body, nested blocks included; a little wide,
   which only ever leaves a name alone) */
function patNames(p, out) {
  if (!p) return out;
  if (p.type === "Identifier") out.add(p.name);
  else if (p.type === "ObjectPattern") p.properties.forEach(q => patNames(q.type === "RestElement" ? q.argument : q.value, out));
  else if (p.type === "ArrayPattern") p.elements.forEach(e => patNames(e, out));
  else if (p.type === "RestElement") patNames(p.argument, out);
  else if (p.type === "AssignmentPattern") patNames(p.left, out);
  return out;
}
const FN = t => t === "FunctionDeclaration" || t === "FunctionExpression" || t === "ArrowFunctionExpression";
function bound(fn) {
  const out = new Set();
  fn.params.forEach(p => patNames(p, out));
  if (fn.type === "FunctionExpression" && fn.id) out.add(fn.id.name);
  const visit = n => {
    if (!n || typeof n.type !== "string") return;
    if (n.type === "VariableDeclaration") n.declarations.forEach(d => patNames(d.id, out));
    if (n.type === "FunctionDeclaration") { out.add(n.id.name); return; }
    if (n.type === "ClassDeclaration" && n.id) out.add(n.id.name);
    if (n.type === "CatchClause") patNames(n.param, out);
    if (FN(n.type)) return;
    for (const k of Object.keys(n)) { const v = n[k]; if (Array.isArray(v)) v.forEach(visit); else if (v && typeof v.type === "string") visit(v); }
  };
  if (fn.body.type === "BlockStatement") fn.body.body.forEach(visit); else visit(fn.body);
  return out;
}
/* free references: [name, node, shorthand property] for every identifier read or written that no enclosing function binds */
function free(code, off) {
  let ast; try { ast = parse("(" + code + ")"); } catch (e) { throw new Error(e.message + " in:\n" + code.split("\n").slice(0, 3).join("\n")); }
  const refs = [];
  const walk = (n, scope, parent, key) => {
    if (!n || typeof n.type !== "string") return;
    if (n.type === "Identifier") {
      if (parent && parent.type === "MemberExpression" && key === "property" && !parent.computed) return;
      if (parent && (parent.type === "Property" || parent.type === "MethodDefinition" || parent.type === "PropertyDefinition") && key === "key" && !parent.computed) return;
      if (parent && /^(LabeledStatement|BreakStatement|ContinueStatement)$/.test(parent.type)) return;
      if (!scope.has(n.name)) refs.push({ name: n.name, start: n.start - 1 + off, end: n.end - 1 + off, short: parent && parent.type === "Property" && parent.shorthand });
      return;
    }
    if (n.type === "Property" && n.shorthand) { walk(n.value, scope, n, "value"); return; }
    let sc = scope;
    if (FN(n.type)) { sc = new Set(scope); bound(n).forEach(x => sc.add(x)); }
    for (const k of Object.keys(n)) { if (k === "id" && FN(n.type)) continue; const v = n[k]; if (Array.isArray(v)) v.forEach(c => walk(c, sc, n, k)); else if (v && typeof v.type === "string") walk(v, sc, n, k); }
  };
  walk(ast, new Set(), null, null);
  return refs;
}
const rewrite = (code, names) => {
  let out = code;
  for (const r of free(code, 0).filter(r => names.has(r.name)).sort((a, b) => b.start - a.start))
    out = out.slice(0, r.start) + (r.short ? r.name + ": $w." + r.name : "$w." + r.name) + out.slice(r.end);
  return out;
};

/* the adapters: a prelude of parts every world has, then one section per block */
const sections = fs.readFileSync(P + "/adapters.js", "utf8").split(/^\/\/\/\/ (\S+)\n/m).slice(1);
const ads = [];
let prelude = "";
for (let k = 0; k < sections.length; k += 2) { if (sections[k] === "*") prelude = sections[k + 1]; else ads.push({ id: sections[k], text: sections[k + 1].trimEnd() }); }
/* a part's source: `$w => <expression>` */
const partSrc = (name, d) => (d.fn ? "$w => " + d.text : ALSO[name] ? "$w => { const " + name + " = " + d.text + ";\n" + ALSO[name] + "\nreturn " + name + "; }" : "$w => (" + d.text + ")");
const pre = new Map();
for (const s of parse(prelude).body) {
  if (s.type === "FunctionDeclaration") pre.set(s.id.name, { fn: true, text: prelude.slice(s.start, s.end) });
  else if (s.type === "VariableDeclaration") for (const d of s.declarations) pre.set(d.id.name, { fn: false, text: d.init ? prelude.slice(d.init.start, d.init.end) : "undefined" });
  else throw new Error("prelude: only declarations");
}
/* each adapter: its top-level statements; a declaration of a name today's page or the prelude has is an override */
const today = n => defs.has(n) || pre.has(n);
function adapter(a) {
  const fn = parse("($w) => {\n" + a.text + "\n}").body[0].expression, stmts = fn.body.body, txt = "($w) => {\n" + a.text + "\n}";
  const ret = stmts.find(s => s.type === "ReturnStatement");
  const local = new Set(ret.argument.properties.map(p => p.value.name));
  const parts = [], own = new Set(), over = new Set();
  for (const s of stmts) {
    const t = txt.slice(s.start, s.end);
    if (s.type === "VariableDeclaration") {
      const keep = s.declarations.filter(d => local.has(d.id.name) || !today(d.id.name)), ov = s.declarations.filter(d => !(local.has(d.id.name) || !today(d.id.name)));
      if (keep.length) { parts.push(s.kind + " " + keep.map(d => txt.slice(d.start, d.end)).join(", ") + ";"); keep.forEach(d => own.add(d.id.name)); }
      for (const d of ov) { parts.push(d.id.name + " = " + (d.init ? txt.slice(d.init.start, d.init.end) : "undefined") + ";"); over.add(d.id.name); }
    } else if (s.type === "FunctionDeclaration" && !local.has(s.id.name) && today(s.id.name)) { parts.push(s.id.name + " = " + t + ";"); over.add(s.id.name); }
    else { parts.push(t); if (s.type === "FunctionDeclaration") own.add(s.id.name); }
  }
  return { id: a.id, code: parts.join("\n"), own, over };
}
const blocks = ads.map(a => { try { return adapter(a); } catch (e) { throw new Error(a.id + ": " + e.message + "\n" + a.text.split("\n").slice(0, 3).join("\n")); } });

/* the parts: what the prelude and the adapters reach, through today's declarations (a prelude name wins over today's) */
const srcOf = n => (pre.has(n) ? partSrc(n, pre.get(n)) : partSrc(n, defs.get(n)));
/* per block: what it reaches, never through a name it overrides (its world has the block's own); the kit is their union, so a
   part every block that reaches it overrides is not in the kit */
const want = new Set();
for (const b of blocks) {
  const got = new Set(), todo = [];
  const reach = code => free(code, 0).forEach(r => { if (!got.has(r.name) && !b.over.has(r.name) && today(r.name) && !KITH.includes(r.name) && !GLOBAL.has(r.name)) { got.add(r.name); todo.push(r.name); } });
  reach("($w) => {\n" + b.code + "\n}");
  while (todo.length) reach(srcOf(todo.pop()));
  got.forEach(n => want.add(n));
}
const names = new Set([...want, ...blocks.flatMap(b => [...b.over])]);
const order = [...want].sort((a, b) => (pre.has(a) ? -1e6 + [...pre.keys()].indexOf(a) : defs.get(a).i) - (pre.has(b) ? -1e6 + [...pre.keys()].indexOf(b) : defs.get(b).i));
const fix = t => t.replace("t0: Date.now()", "t0: EPOCH").replace('chatOpen: !window.matchMedia("(max-width:1180px)").matches', "chatOpen: true");
const KITPARTS = order.map(n => "  " + n + ": " + rewrite(fix(srcOf(n)), names) + ",").join("\n");
const helpers = KITH.map(n => (n === "ptTime" ? 'const ptTime = (() => { const f = new Intl.DateTimeFormat("en-US", { timeZone: "America/Los_Angeles", hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }); return ms => f.format(new Date(ms)).replace(/^24:/, "00:"); })();'
  : defs.get(n).fn ? defs.get(n).text : "const " + n + " = " + defs.get(n).text + ";")).join("\n") + "\n[I, WSTATE].forEach(function deep(o) { Object.freeze(o); Object.values(o).forEach(v => { if (v && typeof v === \"object\" && !Object.isFrozen(v)) deep(v); }); });";
const WORLD = `/* a fresh world: every part of KIT built on first use, in this world only; a block's world is its own */
const world = () => {
  const w = {};
  const put = (n, v) => Object.defineProperty(w, n, { value: v, writable: true, enumerable: true, configurable: true });
  for (const n of Object.keys(KIT)) Object.defineProperty(w, n, { enumerable: true, configurable: true, get() { put(n, undefined); const v = KIT[n](w); put(n, v); return v; }, set(v) { put(n, v); } });
  return w;
};`;
const tail = fs.readFileSync(P + "/kit-tail.js", "utf8");
fs.writeFileSync(P + "/kit.js", '"use strict";\n/* f0578 kit: the code every mock block shares, written once; it holds no made-up data and no state. Today\'s pure helpers;\n   KIT, one part per name, each a pure function of the world it is handed; world(); the registry of surfaces and MOCK. */\n' +
  helpers + "\nconst KIT = Object.freeze({\n" + KITPARTS + "\n});\n" + WORLD + "\n" + tail);
let out = "";
const report = [];
for (const b of blocks) {
  const code = rewrite("($w) => {\n" + b.code + "\n}", new Set([...names].filter(n => !b.own.has(n))));
  const inner = code.slice("($w) => {\n".length, -2).replace(/^(?!$)/gm, "  ");
  const blk = 'MOCK.block("' + b.id + '", () => {\n  const $w = world();\n' + inner + "\n});";
  out += "//// " + b.id + "\n" + blk + "\n";
  report.push([b.id, blk.split("\n").length, [...b.over].join(" ")]);
}
fs.writeFileSync(P + "/blocks.js", out);
for (const [id, n, o] of report) console.log(id.padEnd(18), String(n).padStart(4), "lines; overrides:", o || "-");
console.log("kit parts", order.length, "; kit", fs.readFileSync(P + "/kit.js", "utf8").split("\n").length, "lines; blocks", report.reduce((a, r) => a + r[1], 0), "lines; today's main script", body.split("\n").length, "lines");
