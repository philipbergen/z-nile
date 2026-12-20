// f0588 acceptance harness, f0578's copied unchanged below this line (sequestered with the tests that import it): runs z-nile/app/index.html's inline scripts, and
// live.js when asked, in a node vm over a small DOM that behaves as a browser's does for what the page uses. Nothing here
// writes a file or opens a port: fetch is a stub that answers from the facts a case hands it, EventSource never connects,
// and every timer is captured and run only when a case asks (tick, runTimers).
//
// The DOM is built from the page's own <body> markup. innerHTML and outerHTML parse and serialise; querySelector and
// querySelectorAll match tags, ids, classes, attributes, :not() and :checked with descendant and child combinators;
// a field keeps its own value, checked state and selection; focus() sets document.activeElement, and an element that leaves
// the document loses it (activeElement is then body), as in a browser. Every innerHTML and outerHTML write (with whether
// the element written was in the document), every focus()
// and every setSelectionRange() is recorded. type() types into whatever has focus, one character at a time, firing input
// after each, so a page that redraws the field it is typed in shows here what it shows in a browser.
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

export function appDir() {
  const d = process.env.ZN_APP_DIR;
  if (!d) throw new Error("set ZN_APP_DIR to the z-nile/app folder");
  return d;
}

export function readApp(dir) {
  dir = dir || appDir();
  return { dir, page: fs.readFileSync(path.join(dir, "index.html"), "utf8"), live: fs.readFileSync(path.join(dir, "live.js"), "utf8") };
}

/** The inline scripts of the page, in order, each with its attributes. */
export function inlineScripts(page) {
  const out = [];
  const re = /<script(\s[^>]*)?>([\s\S]*?)<\/script>/g;
  let m;
  while ((m = re.exec(page))) {
    const attrs = m[1] || "";
    if (/\ssrc=/.test(attrs)) continue;
    const a = {};
    for (const x of attrs.matchAll(/([a-zA-Z-]+)(?:="([^"]*)")?/g)) a[x[1]] = x[2] ?? "";
    out.push({ attrs: a, text: m[2], start: m.index });
  }
  return out;
}

/* ------------------------------------------------------------------ the DOM */
const VOID = new Set(["br", "img", "input", "hr", "meta", "link", "area", "base", "col", "embed", "source", "track", "wbr"]);
const RAW = new Set(["script", "style", "textarea", "title"]);
const FIELD = new Set(["input", "select", "textarea"]);
const ENT = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'", nbsp: " " };
const decode = s => s.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (m, e) => (e[0] === "#" ? String.fromCodePoint(e[1] === "x" || e[1] === "X" ? parseInt(e.slice(2), 16) : +e.slice(1)) : ENT[e.toLowerCase()] ?? m));
const escText = s => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/ /g, "&nbsp;");
const escAttr = s => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/ /g, "&nbsp;");
const camel = s => s.replace(/-([a-z])/g, (m, c) => c.toUpperCase());
const kebab = s => s.replace(/[A-Z]/g, c => "-" + c.toLowerCase());

class Text {
  constructor(doc, data) { this.nodeType = 3; this.ownerDocument = doc; this.data = data; this.parentNode = null; }
  get textContent() { return this.data; }
  set textContent(v) { this.data = String(v); }
  remove() { if (this.parentNode) this.parentNode.removeChild(this); }
}

function parseInto(doc, html, parent) {
  const re = /<!--[\s\S]*?-->|<!doctype[^>]*>|<\/([a-zA-Z][a-zA-Z0-9-]*)\s*>|<([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^\s=>\/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?)*)\s*(\/?)>|([^<]+|<)/gi;
  let cur = parent, m;
  while ((m = re.exec(html))) {
    if (m[1]) {
      const t = m[1].toLowerCase();
      let n = cur;
      while (n && n !== parent && n.localName !== t) n = n.parentNode;
      if (n && n !== parent) cur = n.parentNode;
    } else if (m[2]) {
      const tag = m[2].toLowerCase(), el = doc.createElement(tag, true);
      for (const a of (m[3] || "").matchAll(/([^\s=>\/]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?/g)) el.attrs.set(a[1].toLowerCase(), decode(a[2] ?? a[3] ?? a[4] ?? ""));
      if (tag === "p" && cur.localName === "p") cur = cur.parentNode;
      cur.appendChild(el);
      if (RAW.has(tag)) {
        const end = html.toLowerCase().indexOf("</" + tag, re.lastIndex), stop = end < 0 ? html.length : end;
        const raw = html.slice(re.lastIndex, stop);
        if (raw) el.appendChild(new Text(doc, tag === "textarea" || tag === "title" ? decode(raw) : raw));
        re.lastIndex = stop; const close = /<\/[a-z]+\s*>/iy; close.lastIndex = stop; if (close.exec(html)) re.lastIndex = close.lastIndex;
      } else if (!m[4] && !VOID.has(tag)) cur = el;
    } else if (m[5]) {
      cur.appendChild(new Text(doc, decode(m[5])));
    }
  }
}

function serialise(n) {
  if (n.nodeType === 3) return n.parentNode && RAW.has(n.parentNode.localName) && n.parentNode.localName !== "textarea" ? n.data : escText(n.data);
  let s = "<" + n.localName;
  for (const [k, v] of n.attrs) s += v === "" && k !== "value" ? " " + k : " " + k + '="' + escAttr(v) + '"';
  s += ">";
  if (VOID.has(n.localName)) return s;
  return s + n.childNodes.map(serialise).join("") + "</" + n.localName + ">";
}

/* selectors: compounds of tag, #id, .class, [attr], [attr="v"], [attr^="v"], [attr*="v"], :not(...), :checked, joined by " " and ">" */
const selCache = new Map();
function parseSelector(sel) {
  if (selCache.has(sel)) return selCache.get(sel);
  const groups = [];
  for (const g of splitTop(sel, ",")) {
    const seq = [];
    let s = g.trim(), comb = " ";
    while (s) {
      if (s[0] === ">") { comb = ">"; s = s.slice(1).trim(); continue; }
      const m = /^(\*|[a-zA-Z][\w-]*)?((?:#[\w-]+|\.[\w-]+|\[[^\]]+\]|:not\((?:[^()]|\([^()]*\))*\)|:[\w-]+)*)/.exec(s);
      if (!m || !m[0]) throw new Error("selector not understood: " + sel);
      const simple = [];
      if (m[1] && m[1] !== "*") simple.push(["tag", m[1].toLowerCase()]);
      for (const t of m[2].matchAll(/#([\w-]+)|\.([\w-]+)|\[\s*([\w-]+)\s*(?:([\^*$]?=)\s*(?:"([^"]*)"|'([^']*)'|([^\]\s]*)))?\s*\]|:not\(((?:[^()]|\([^()]*\))*)\)|:([\w-]+)/g)) {
        if (t[1]) simple.push(["id", t[1]]);
        else if (t[2]) simple.push(["class", t[2]]);
        else if (t[3]) simple.push(["attr", t[3].toLowerCase(), t[4] || null, t[5] ?? t[6] ?? t[7] ?? null]);
        else if (t[8] !== undefined) simple.push(["not", parseSelector(t[8])]);
        else simple.push(["pseudo", t[9]]);
      }
      seq.push({ comb, simple });
      comb = " ";
      s = s.slice(m[0].length);
      if (/^\s/.test(s)) { s = s.trim(); comb = " "; }
    }
    groups.push(seq);
  }
  selCache.set(sel, groups);
  return groups;
}
function splitTop(s, ch) { const out = []; let depth = 0, q = null, cur = ""; for (const c of s) { if (q) { if (c === q) q = null; } else if (c === '"' || c === "'") q = c; else if (c === "(" || c === "[") depth++; else if (c === ")" || c === "]") depth--; else if (c === ch && !depth) { out.push(cur); cur = ""; continue; } cur += c; } out.push(cur); return out; }
function matchSimple(el, simple) {
  for (const t of simple) {
    if (t[0] === "tag" && el.localName !== t[1]) return false;
    if (t[0] === "id" && el.getAttribute("id") !== t[1]) return false;
    if (t[0] === "class" && !el.classList.contains(t[1])) return false;
    if (t[0] === "attr") {
      const v = el.getAttribute(t[1]);
      if (v === null) return false;
      if (t[2] === "=" && v !== t[3]) return false;
      if (t[2] === "^=" && !v.startsWith(t[3])) return false;
      if (t[2] === "*=" && !v.includes(t[3])) return false;
      if (t[2] === "$=" && !v.endsWith(t[3])) return false;
    }
    if (t[0] === "not" && matchGroups(el, t[1])) return false;
    if (t[0] === "pseudo") {
      if (t[1] === "checked" && !(el.checked || (el.localName === "option" && el.selected))) return false;
      if (t[1] === "disabled" && !el.hasAttribute("disabled")) return false;
    }
  }
  return true;
}
function matchSeq(el, seq, i) {
  if (!matchSimple(el, seq[i].simple)) return false;
  if (i === 0) return true;
  if (seq[i].comb === ">") { const p = el.parentElement; return !!p && matchSeq(p, seq, i - 1); }
  for (let p = el.parentElement; p; p = p.parentElement) if (matchSeq(p, seq, i - 1)) return true;
  return false;
}
const matchGroups = (el, groups) => groups.some(seq => matchSeq(el, seq, seq.length - 1));

class El {
  constructor(doc, tag) {
    this.nodeType = 1; this.ownerDocument = doc; this.localName = tag; this.tagName = tag.toUpperCase(); this.attrs = new Map(); this.childNodes = []; this.parentNode = null;
    this.style = {}; this._ls = []; this.scrollTop = 0; this.scrollLeft = 0; this.clientWidth = 640; this.clientHeight = 400; this.offsetWidth = 0; this.offsetHeight = 0;
    this._value = null; this._checked = null; this._sel = null;
  }
  get children() { return this.childNodes.filter(n => n.nodeType === 1); }
  get firstElementChild() { return this.children[0] || null; }
  get parentElement() { return this.parentNode && this.parentNode.nodeType === 1 ? this.parentNode : null; }
  get isConnected() { let n = this; while (n.parentNode) n = n.parentNode; return n === this.ownerDocument.documentElement; }
  getAttribute(n) { n = n.toLowerCase(); return this.attrs.has(n) ? this.attrs.get(n) : null; }
  setAttribute(n, v) { this.attrs.set(n.toLowerCase(), String(v)); }
  removeAttribute(n) { this.attrs.delete(n.toLowerCase()); }
  get attributes() { return Array.from(this.attrs, ([name, value]) => ({ name, value })); }
  hasAttribute(n) { return this.attrs.has(n.toLowerCase()); }
  toggleAttribute(n, on) { const want = on === undefined ? !this.hasAttribute(n) : !!on; if (want) this.setAttribute(n, ""); else this.removeAttribute(n); return want; }
  get id() { return this.getAttribute("id") || ""; }
  set id(v) { this.setAttribute("id", v); }
  get className() { return this.getAttribute("class") || ""; }
  set className(v) { this.setAttribute("class", v); }
  get classList() {
    const el = this, list = () => el.className.split(/\s+/).filter(Boolean), put = a => el.setAttribute("class", a.join(" "));
    return {
      add: (...c) => put(Array.from(new Set(list().concat(c)))), remove: (...c) => put(list().filter(x => !c.includes(x))),
      toggle: (c, on) => { const has = list().includes(c), want = on === undefined ? !has : !!on; if (want && !has) put(list().concat([c])); if (!want && has) put(list().filter(x => x !== c)); return want; },
      contains: c => list().includes(c),
    };
  }
  get hidden() { return this.hasAttribute("hidden"); }
  set hidden(v) { this.toggleAttribute("hidden", !!v); }
  get disabled() { return this.hasAttribute("disabled"); }
  set disabled(v) { this.toggleAttribute("disabled", !!v); }
  get inert() { return this.hasAttribute("inert"); }
  set inert(v) { this.toggleAttribute("inert", !!v); }
  get title() { return this.getAttribute("title") || ""; }
  get href() { return this.getAttribute("href") || ""; }
  get tabIndex() { const t = this.getAttribute("tabindex"); return t === null ? (/^(a|button|input|select|textarea)$/.test(this.localName) ? 0 : -1) : +t; }
  set tabIndex(v) { this.setAttribute("tabindex", v); }
  get dataset() {
    const el = this;
    return new Proxy({}, {
      get: (o, k) => (typeof k === "string" ? el.getAttribute("data-" + kebab(k)) ?? undefined : undefined),
      set: (o, k, v) => { el.setAttribute("data-" + kebab(k), v); return true; },
      deleteProperty: (o, k) => { el.removeAttribute("data-" + kebab(k)); return true; },
      has: (o, k) => el.hasAttribute("data-" + kebab(String(k))),
      ownKeys: () => Array.from(el.attrs.keys()).filter(a => a.startsWith("data-")).map(a => camel(a.slice(5))),
      getOwnPropertyDescriptor: (o, k) => (el.hasAttribute("data-" + kebab(String(k))) ? { value: el.getAttribute("data-" + kebab(String(k))), enumerable: true, configurable: true, writable: true } : undefined),
    });
  }
  get name() { return this.getAttribute("name") || ""; }
  get type() { const t = this.getAttribute("type"); return (t || (this.localName === "button" ? "submit" : this.localName === "input" ? "text" : this.localName === "select" ? "select-one" : this.localName)).toLowerCase(); }
  get options() { return this.querySelectorAll("option"); }
  get selected() { if (this._checked !== null) return this._checked; const sel = this.closest("select"); if (!sel) return this.hasAttribute("selected"); const opts = sel.options, mark = opts.find(o => o._checked); if (mark) return mark === this; const pre = opts.filter(o => o.hasAttribute("selected")).pop(); return pre ? pre === this : opts[0] === this; }
  set selected(v) { const sel = this.closest("select"); if (sel && v) sel.options.forEach(o => { o._checked = o === this; }); else this._checked = !!v; }
  get value() {
    if (this.localName === "select") { const o = this.options.find(x => x.selected); return o ? o.value : ""; }
    if (this.localName === "option") return this.getAttribute("value") ?? this.textContent;
    if (this.localName === "textarea") return this._value ?? this.textContent;
    if (this.localName === "input") return this._value ?? (this.getAttribute("value") ?? (this.type === "checkbox" || this.type === "radio" ? "on" : ""));
    return this.getAttribute("value") || "";
  }
  set value(v) {
    v = String(v);
    if (this.localName === "select") { this.options.forEach(o => { o._checked = o.value === v; }); return; }
    if (this.localName === "input" || this.localName === "textarea") { this._value = v; this._sel = [v.length, v.length]; return; }
    this.setAttribute("value", v);
  }
  get checked() { return this._checked ?? this.hasAttribute("checked"); }
  set checked(v) { if (v && this.type === "radio" && this.name) { const form = this.closest("form") || this.ownerDocument.documentElement; form.querySelectorAll('input[type="radio"][name="' + this.name + '"]').forEach(r => { r._checked = false; }); } this._checked = !!v; }
  get selectionStart() { return this._sel ? this._sel[0] : 0; }
  get selectionEnd() { return this._sel ? this._sel[1] : 0; }
  set selectionStart(v) { this._sel = [v, Math.max(v, this.selectionEnd)]; }
  set selectionEnd(v) { this._sel = [Math.min(this.selectionStart, v), v]; }
  setSelectionRange(a, b) { const n = this.value.length; this._sel = [Math.min(a, n), Math.min(b, n)]; this.ownerDocument._reg.selections.push({ el: describe(this), start: this._sel[0], end: this._sel[1] }); }
  select() { this._sel = [0, this.value.length]; }
  focus() { if (!this.isConnected) return; this.ownerDocument._active = this; this.ownerDocument._reg.focuses.push(describe(this)); }
  blur() { if (this.ownerDocument._active === this) this.ownerDocument._active = null; }
  get textContent() { return this.childNodes.map(n => n.textContent).join(""); }
  set textContent(v) { this.childNodes.forEach(n => { n.parentNode = null; }); this.childNodes = []; if (String(v)) this.appendChild(new Text(this.ownerDocument, String(v))); }
  get innerText() { return this.textContent; }
  set innerText(v) { this.textContent = v; }
  get innerHTML() { return this.childNodes.map(serialise).join(""); }
  set innerHTML(v) { this.childNodes.forEach(n => { n.parentNode = null; }); this.childNodes = []; parseInto(this.ownerDocument, String(v), this); this.ownerDocument._reg.writes.push({ key: describe(this), how: "innerHTML", html: String(v), connected: this.isConnected }); }
  get outerHTML() { return serialise(this); }
  set outerHTML(v) {
    const p = this.parentNode; if (!p) return;
    const connected = this.isConnected;
    const tmp = this.ownerDocument.createElement("div", true); parseInto(this.ownerDocument, String(v), tmp);
    const i = p.childNodes.indexOf(this), kids = tmp.childNodes.slice();
    kids.forEach(k => { k.parentNode = p; });
    p.childNodes.splice(i, 1, ...kids); this.parentNode = null;
    this.ownerDocument._reg.writes.push({ key: describe(this), how: "outerHTML", html: String(v), connected });
  }
  insertAdjacentHTML(pos, html) { const tmp = this.ownerDocument.createElement("div", true); parseInto(this.ownerDocument, html, tmp); const kids = tmp.childNodes.slice(); if (pos === "beforeend") kids.forEach(k => this.appendChild(k)); else if (pos === "afterbegin") kids.reverse().forEach(k => this.insertBefore(k, this.childNodes[0] || null)); else if (pos === "beforebegin" && this.parentNode) kids.forEach(k => this.parentNode.insertBefore(k, this)); else if (pos === "afterend" && this.parentNode) { const nx = this.parentNode.childNodes[this.parentNode.childNodes.indexOf(this) + 1] || null; kids.forEach(k => this.parentNode.insertBefore(k, nx)); } this.ownerDocument._reg.writes.push({ key: describe(this), how: "insertAdjacentHTML", html }); }
  appendChild(n) { if (n.parentNode) n.parentNode.removeChild(n); n.parentNode = this; this.childNodes.push(n); return n; }
  append(...ns) { for (const n of ns) this.appendChild(typeof n === "string" ? new Text(this.ownerDocument, n) : n); }
  prepend(...ns) { for (const n of ns.reverse()) this.insertBefore(typeof n === "string" ? new Text(this.ownerDocument, n) : n, this.childNodes[0] || null); }
  insertBefore(n, ref) { if (n.parentNode) n.parentNode.removeChild(n); const i = ref ? this.childNodes.indexOf(ref) : -1; n.parentNode = this; if (i < 0) this.childNodes.push(n); else this.childNodes.splice(i, 0, n); return n; }
  removeChild(n) { const i = this.childNodes.indexOf(n); if (i >= 0) this.childNodes.splice(i, 1); n.parentNode = null; return n; }
  replaceChildren(...ns) { this.childNodes.forEach(n => { n.parentNode = null; }); this.childNodes = []; this.append(...ns); }
  replaceChild(n, old) { const i = this.childNodes.indexOf(old); if (i < 0) return old; if (n.parentNode) n.parentNode.removeChild(n); const j = this.childNodes.indexOf(old); n.parentNode = this; this.childNodes[j] = n; old.parentNode = null; return old; }
  remove() { if (this.parentNode) this.parentNode.removeChild(this); }
  contains(n) { for (let x = n; x; x = x.parentNode) if (x === this) return true; return false; }
  matches(sel) { return matchGroups(this, parseSelector(sel)); }
  closest(sel) { const g = parseSelector(sel); for (let x = this; x && x.nodeType === 1; x = x.parentNode) if (matchGroups(x, g)) return x; return null; }
  querySelectorAll(sel) { const g = parseSelector(sel), out = []; const walkEl = n => { for (const k of n.childNodes) if (k.nodeType === 1) { if (matchGroups(k, g)) out.push(k); walkEl(k); } }; walkEl(this); return out; }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  getElementsByTagName(t) { return this.querySelectorAll(t); }
  addEventListener(type, fn) { this._ls.push({ type, fn }); }
  removeEventListener(type, fn) { this._ls = this._ls.filter(l => l.type !== type || l.fn !== fn); }
  scrollIntoView() {}
  scrollTo() {}
  getBoundingClientRect() { return { left: 0, top: 0, right: 100, bottom: 20, width: 100, height: 20, x: 0, y: 0 }; }
  click() { this.ownerDocument._click(this); }
}
function describe(el) {
  for (const a of ["data-region", "data-mock-of", "data-slot"]) if (el.hasAttribute(a)) return "[" + a + '="' + el.getAttribute(a) + '"]';
  if (el.id) return "#" + el.id;
  if (el.hasAttribute("data-k")) return '[data-k="' + el.getAttribute("data-k") + '"]';
  return el.localName + (el.className ? "." + el.className.split(/\s+/).join(".") : "");
}

/* ------------------------------------------------------------------ the page */
/**
 * Loads the page. opts: { dir (default ZN_APP_DIR), protocol: "file:"|"http:", hash, live: bool (also run live.js),
 * facts: { "/api/units": body, ... }, drop: [script indexes to leave out], only: (script) => bool,
 * after: (script, box) => void (run after each script), media: { "(max-width:1180px)": true, ... } (the queries that match) }
 */
export function loadPage(opts = {}) {
  const { page, live } = readApp(opts.dir);
  const registry = { writes: [], focuses: [], selections: [], timers: [], intervals: [], fetches: [], errors: [], listeners: [], created: [] };
  const facts = opts.facts || {};
  const doc = {
    _reg: registry, _active: null, title: "z-nile app", nodeType: 9,
    createElement(tag, quiet) { const e = new El(doc, String(tag).toLowerCase()); if (!quiet) registry.created.push(e); return e; },
    createTextNode: t => new Text(doc, String(t)),
    get activeElement() { return doc._active && doc._active.isConnected ? doc._active : doc.body; },
    getElementById: id => doc.documentElement.querySelector("#" + id),
    querySelector: sel => doc.documentElement.matches(sel) ? doc.documentElement : doc.documentElement.querySelector(sel),
    querySelectorAll: sel => doc.documentElement.querySelectorAll(sel),
    addEventListener(type, fn) { registry.listeners.push({ on: "document", type, fn }); },
    removeEventListener() {},
    contains: n => doc.documentElement.contains(n),
    execCommand: () => true,
  };
  const html = doc.createElement("html", true); doc.documentElement = html;
  const pm = /<html([^>]*)>/i.exec(page); if (pm) for (const a of pm[1].matchAll(/([\w-]+)="([^"]*)"/g)) html.setAttribute(a[1], a[2]);
  if (!html.hasAttribute("data-theme")) html.setAttribute("data-theme", "light");
  doc.head = html.appendChild(doc.createElement("head", true));
  doc.body = html.appendChild(doc.createElement("body", true));
  const bm = /<body[^>]*>([\s\S]*)<\/body>/i.exec(page);
  parseInto(doc, (bm ? bm[1] : "").replace(/<script[\s\S]*?<\/script>/gi, ""), doc.body);
  registry.writes.length = 0;

  const winLs = [];
  const media = Object.assign({}, opts.media || {});
  let hash = opts.hash || "";
  const RealDate = Date;
  const FakeDate = opts.now !== undefined ? class extends RealDate {
    constructor(...a) { super(...(a.length ? a : [opts.now])); }
    static now() { return opts.now; }
  } : RealDate;
  const box = {
    console: { error: (...a) => registry.errors.push(a.join(" ")), log() {}, warn() {}, info() {} },
    Intl, Date: FakeDate, Math, JSON, Promise, Object, Array, String, Number, Boolean, Set, Map, WeakMap, WeakSet, RegExp, Error, TypeError, Symbol, Proxy, Reflect,
    encodeURIComponent, decodeURIComponent, unescape, escape, parseInt, parseFloat, isNaN, isFinite, Infinity, NaN, undefined,
    location: {
      protocol: opts.protocol || "file:", pathname: "/",
      get hash() { return hash; },
      set hash(v) { v = String(v); v = v && v[0] !== "#" ? "#" + v : v; if (v === hash) return; hash = v; registry.timers.push({ fn: () => dispatchWin("hashchange"), ms: 0, hashchange: true }); },
      get href() { return (box.location.protocol === "http:" ? "http://127.0.0.1:1/" : "file:///app/index.html") + hash; },
    },
    history: { replaceState(_s, _t, url) { const i = String(url).indexOf("#"); hash = i >= 0 ? String(url).slice(i) : ""; }, pushState() {} },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    navigator: { clipboard: { writeText: () => Promise.resolve() } },
    innerWidth: 1280, innerHeight: 800,
    matchMedia: q => ({ matches: !!media[String(q).replace(/\s+/g, "")], addEventListener() {}, addListener() {} }),
    getComputedStyle: () => ({ getPropertyValue: () => "" }),
    requestAnimationFrame: fn => { registry.timers.push({ fn, ms: 16 }); return registry.timers.length; },
    setInterval(fn, ms) { registry.intervals.push({ fn, ms }); return registry.intervals.length; },
    setTimeout(fn, ms) { registry.timers.push({ fn, ms: ms || 0 }); return registry.timers.length; },
    clearTimeout(h) { if (registry.timers[h - 1]) registry.timers[h - 1].fn = () => {}; }, clearInterval(h) { if (registry.intervals[h - 1]) registry.intervals[h - 1].fn = () => {}; },
    addEventListener(type, fn) { winLs.push({ type, fn }); registry.listeners.push({ on: "window", type, fn }); }, removeEventListener() {},
    fetch(u, init) {
      registry.fetches.push({ url: u, init: init || {} });
      if (!Object.prototype.hasOwnProperty.call(facts, u)) return new Promise(() => {});
      const body = typeof facts[u] === "string" ? facts[u] : JSON.stringify(facts[u]);
      return Promise.resolve({ ok: true, status: 200, headers: { get: () => null }, text: () => Promise.resolve(body), json: () => Promise.resolve(JSON.parse(body)) });
    },
    EventSource: function () { this.readyState = 1; this.close = () => {}; this.addEventListener = () => {}; },
    document: doc,
  };
  if (opts.notification) box.Notification = opts.notification;
  if (opts.focus) box.focus = opts.focus;
  box.window = box; box.globalThis = box; box.self = box;
  function dispatchWin(type, extra) { const e = mkEvent(type, box, extra); for (const l of winLs.slice()) if (l.type === type) l.fn(e); return e; }
  function mkEvent(type, target, extra) { const e = Object.assign({ type, target, key: "", shiftKey: false, isComposing: false, bubbles: true, defaultPrevented: false, prevented: false, stopped: false, preventDefault() { e.defaultPrevented = true; e.prevented = true; }, stopPropagation() { e.stopped = true; } }, extra || {}); e.currentTarget = target; return e; }
  /** Fires an event at a target as the browser would: on the target and its ancestors, then document, then window. */
  function fire(type, target, extra) {
    const e = mkEvent(type, target, extra);
    for (let n = target; n && n.nodeType === 1 && !e.stopped; n = n.parentNode) for (const l of n._ls.slice()) if (l.type === type) { e.currentTarget = n; l.fn(e); }
    if (!e.stopped) for (const l of registry.listeners.slice()) if (l.on === "document" && l.type === type) l.fn(e);
    if (!e.stopped && e.bubbles !== false) for (const l of winLs.slice()) if (l.type === type) l.fn(e);
    return e;
  }
  const focusable = el => el.closest("button, input, select, textarea, a[href], [tabindex]");
  doc._click = el => {
    const f = focusable(el); if (f) f.focus();
    if (el.localName === "input" && (el.type === "checkbox" || el.type === "radio")) el.checked = el.type === "radio" ? true : !el.checked;
    const e = fire("click", el);
    if (el.localName === "input" && (el.type === "checkbox" || el.type === "radio")) { fire("input", el); fire("change", el); }
    const sub = el.closest("button, input[type=submit]");
    if (!e.defaultPrevented && sub && sub.type === "submit") { const form = sub.closest("form"); if (form) fire("submit", form); }
    return e;
  };
  vm.createContext(box);
  const scripts = inlineScripts(page);
  scripts.forEach((s, i) => {
    if (opts.drop && opts.drop.includes(i)) return;
    if (opts.only && !opts.only(s)) return;
    try { vm.runInContext(s.text, box, { filename: "index.html#script" + i }); } catch (e) { registry.errors.push("script " + i + ": " + (e && e.message)); }
    if (opts.after) opts.after(s, box);
  });
  if (opts.live) { try { vm.runInContext(live, box, { filename: "live.js" }); } catch (e) { registry.errors.push("live.js: " + (e && e.message)); } }

  const EMPTY = doc.createElement("div", true);
  const elOf = sel => doc.querySelector(sel) || EMPTY;
  const all = sel => doc.querySelectorAll(sel);
  const htmlOf = () => doc.body.innerHTML;
  const guard = fn => { try { fn(); } catch (e) { registry.errors.push("event: " + (e && e.message)); } };
  /** Runs the page's intervals n times (each is the page's own interval function), then the timers they queued. */
  const tick = n => { for (let k = 0; k < (n || 1); k++) for (const t of registry.intervals.slice()) guard(t.fn); };
  /** Runs the timers queued so far (route changes, toasts' removal, ...), in order, up to `upTo` ms each. */
  const runTimers = (upTo = Infinity) => { for (let round = 0; round < 10; round++) { const due = registry.timers.filter(t => !t.done && t.ms <= upTo); if (!due.length) break; for (const t of due) { t.done = true; guard(t.fn); } } };
  const flush = async () => { for (let i = 0; i < 20; i++) { runTimers(0); await new Promise(r => setImmediate(r)); } };
  /** A value of the page, copied into this realm (a vm array is not deepStrictEqual to one of ours). */
  const json = code => JSON.parse(vm.runInContext("JSON.stringify(" + code + ")", box) || "null");
  const run = code => vm.runInContext(code, box);
  /** Clicks an element (a selector or an element): it takes focus, a box toggles, click fires, a submit button submits. */
  const click = target => { const el = typeof target === "string" ? doc.querySelector(target) : target; if (!el) throw new Error("nothing to click: " + target); let e; guard(() => { e = doc._click(el); }); return e; };
  /** Types text into whatever has focus, one character at a time at its caret, firing input after each (as a keyboard does). */
  const type = text => { for (const ch of text) { const f = doc.activeElement; if (!f || !FIELD.has(f.localName) || f.localName === "select") throw new Error("typing with no field focused (focus is on " + (f ? describe(f) : "nothing") + ")"); const v = f.value, a = f.selectionStart, b = f.selectionEnd; f._value = v.slice(0, a) + ch + v.slice(b); f._sel = [a + 1, a + 1]; guard(() => fire("input", f, { data: ch, inputType: "insertText" })); } };
  /** Chooses an option of a select (a selector or the element) and fires input and change. */
  const choose = (target, value) => { const el = typeof target === "string" ? doc.querySelector(target) : target; el.focus(); el.value = value; guard(() => { fire("input", el); fire("change", el); }); };
  /** Presses a key on whatever has focus: keydown, and Enter in a form's input submits it when nothing prevented it. */
  const press = (key, extra) => { const f = doc.activeElement; let e; guard(() => { e = fire("keydown", f, Object.assign({ key }, extra || {})); if (key === "Enter" && !e.defaultPrevented && f.localName === "input") { const form = f.closest("form"); if (form) fire("submit", form); } }); return e; };
  /** Navigates as the browser does: the hash changes and hashchange fires. */
  const go = h => { box.location.hash = h; runTimers(0); };
  /** Resizes the window: the media queries that now match (e.g. { "(max-width:1180px)": true }), then resize fires. */
  const resize = m => { for (const k of Object.keys(media)) delete media[k]; Object.assign(media, m || {}); guard(() => dispatchWin("resize")); };
  return { box, doc, registry, elOf, all, html: htmlOf, tick, runTimers, flush, scripts, json, run, fire: (type, target, extra) => fire(type, typeof target === "string" ? doc.querySelector(target) : target, extra), click, type, choose, press, go, resize };
}

/** Parses HTML into a light tree: tags with attributes, text kept per element. Enough for containment questions. */
export function parse(html) {
  const root = { tag: "#root", attrs: {}, kids: [], text: "", parent: null };
  let cur = root;
  const VOIDS = new Set(["br", "img", "input", "hr", "meta", "link", "area", "base", "col", "embed", "source", "track", "wbr", "path", "circle", "rect", "line", "polyline", "polygon", "ellipse", "stop", "use"]);
  const re = /<!--[\s\S]*?-->|<\/([a-zA-Z0-9-]+)\s*>|<([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^\s=>\/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?)*)\s*(\/?)>|([^<]+)/g;
  let m;
  while ((m = re.exec(html))) {
    if (m[1]) {
      const t = m[1].toLowerCase();
      let n = cur;
      while (n && n.tag !== t) n = n.parent;
      if (n && n.parent) cur = n.parent;
    } else if (m[2]) {
      const tag = m[2].toLowerCase(), attrs = {};
      for (const a of (m[3] || "").matchAll(/([^\s=>\/]+)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+)))?/g)) attrs[a[1].toLowerCase()] = decode(a[2] ?? a[3] ?? a[4] ?? "");
      const node = { tag, attrs, kids: [], text: "", parent: cur };
      cur.kids.push(node);
      if (!m[4] && !VOIDS.has(tag)) cur = node;
    } else if (m[5]) {
      cur.text += decode(m[5]);
    }
  }
  return root;
}

export function walk(node, fn) { fn(node); for (const k of node.kids) walk(k, fn); }

export function within(node, pred) { for (let n = node; n; n = n.parent) if (pred(n)) return n; return null; }

export function textOf(node) { let t = node.text || ""; for (const k of node.kids) t += " " + textOf(k); return t.replace(/\s+/g, " ").trim(); }

/**
 * What a region of a page holds, as measures that survive a rewrite of the code that draws it (facts.mjs KEEPS is this,
 * read off today's page): heading texts, column headers, button labels, the data-act names, the fields by kind and name,
 * the table rows and the visible text's length. Digits are folded to "#" so times and made-up counts do not matter.
 */
export function measure(html) {
  const tree = parse(html), fold = s => s.replace(/\d/g, "#").replace(/\s+/g, " ").trim();
  const m = { headings: [], columns: [], buttons: [], acts: [], fields: [], rows: 0, text: 0 };
  walk(tree, n => {
    if (/^h[1-4]$/.test(n.tag)) m.headings.push(fold(textOf(n)));
    if (n.tag === "th" && n.attrs.scope !== "row") m.columns.push(fold(textOf(n)));
    if (n.tag === "button") m.buttons.push(fold(textOf(n)));
    if (n.attrs && n.attrs["data-act"]) m.acts.push(n.attrs["data-act"]);
    if (n.tag === "input" || n.tag === "select" || n.tag === "textarea") m.fields.push(n.tag + (n.attrs.type ? ":" + n.attrs.type : ""));
    if (n.tag === "tr") m.rows++;
  });
  m.text = fold(textOf(tree)).length;
  for (const k of ["headings", "columns", "buttons", "acts", "fields"]) m[k] = Array.from(new Set(m[k].filter(Boolean))).sort();
  return m;
}

/** The route kinds a piece of HTML links to: the first part of each `#/` link's hash ("ticket" for #/ticket/f0001), sorted. */
export function linksOf(html) {
  const out = new Set();
  walk(parse(html), n => { const h = n.attrs && n.attrs.href; if (h && h.startsWith("#/")) out.add(h.slice(2).split("/")[0] || "approvals"); });
  return Array.from(out).sort();
}

/**
 * What one click does on a page, once the timers it set for now and its promises have run: the kinds of change it makes, sorted
 * and joined by "+": "route:<first part of the new hash>", "dialog" (a dialog opened or its content changed), "close" (the
 * dialog closed), "overlay:pop" or "overlay:term" (an overlay opened), "toast" (a toast appeared), and, when the route stayed,
 * "region" (region() gives other HTML) and "other" (the rest of the view, the top bar or an overlay changed, classes aside:
 * an animation's class is not a change); or "none".
 */
export async function effectOf(p, region, el) {
  const rest = r => ["#view", "#top", "#pop", "#term"].map(x => p.elOf(x).innerHTML).join("\n").split(r).join("").replace(/ class="[^"]*"/g, "");
  const snap = () => { const r = region(); return { hash: p.box.location.hash, modal: p.elOf("#modal").hidden === false, mh: p.elOf("#modal").innerHTML, pop: p.elOf("#pop").hidden === false, term: p.elOf("#term").hidden === false, toasts: p.all("#toasts > *").length, region: r, rest: r ? rest(r) : rest("\u0000") }; };
  const a = snap();
  p.click(el);
  await p.flush();
  const b = snap(), k = [];
  if (b.hash !== a.hash) k.push("route:" + (b.hash.replace(/^#\/?/, "").split("/")[0] || "approvals"));
  if (b.modal && (!a.modal || b.mh !== a.mh)) k.push("dialog");
  if (a.modal && !b.modal) k.push("close");
  if (b.pop && !a.pop) k.push("overlay:pop");
  if (b.term && !a.term) k.push("overlay:term");
  if (b.toasts > a.toasts) k.push("toast");
  if (b.hash === a.hash && b.region !== a.region) k.push("region");
  if (b.hash === a.hash && !b.pop === !a.pop && !b.term === !a.term && b.rest !== a.rest) k.push("other");
  return k.sort().join("+") || "none";
}
