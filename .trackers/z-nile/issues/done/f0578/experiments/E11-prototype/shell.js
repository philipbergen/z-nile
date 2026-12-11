"use strict";
/* f0578 shell: the page's one DOM adapter. It routes, composes each view from marks, not-live lines and slots, hands clicks,
   typed input, choices, forms and Enter to the blocks, applies their effects and ticks them. Typing never redraws the field
   typed in: it redraws only the mark's data-region elements. A tick changes a mark in place, so no control it holds is replaced.
   It holds the one simulation clock (Pause and the speed act on every block) and measures what a block may not: the width of
   each element a block leaves to be filled (a chart) and whether the window is narrow. */
const $ = (s, r = document) => r.querySelector(s);
const $$ = (s, r = document) => Array.from(r.querySelectorAll(s));
const NAV = [["themes", "board", "Themes"], ["approvals", "inbox", "Approvals"], ["workers", "robot", "Workers"], ["stats", "chart", "Stats"], ["tickets", "layers", "Tickets"], ["board", "board", "Board"], ["setup", "gear", "Setup"], ["coverage", "check", "Coverage"]];
let st = { view: "approvals", route: { view: "approvals", kind: null, id: null, x: null }, menu: false };
/* the one clock of every mock simulation, and the window: copied into each block's context by MOCK.set */
const clk = { paused: false, speed: 1 };
const narrowNow = () => ({ chat: window.matchMedia("(max-width:1180px)").matches, queue: window.matchMedia("(max-width:880px)").matches });
const settle = () => MOCK.set({ paused: clk.paused, speed: clk.speed, narrow: narrowNow() });
function parseRoute() {
  const parts = (location.hash || "").replace(/^#\/?/, "").split("/").filter(Boolean).map(s => { try { return decodeURIComponent(s); } catch (e) { return s; } });
  const a = parts[0] || "approvals";
  if (a === "approvals") return { view: "approvals", kind: null, id: parts[1] || null, x: null };
  if (["themes", "workers", "stats", "board", "setup", "coverage"].includes(a)) return { view: a, kind: null, id: null, x: null };
  if (a === "settings") return { view: "setup", kind: null, id: null, x: null };
  if (a === "tickets" || a === "rafts") return { view: "tickets", kind: "list", id: null, x: null, tab: a === "rafts" || parts[1] === "rafts" ? "rafts" : "tickets" };
  const V = { ticket: "tickets", raft: "tickets", tributary: "tickets", guess: "tickets", worker: "workers", queue: "workers", stat: "stats", event: "stats" };
  if (V[a] && parts[1]) return { view: V[a], kind: a, id: parts[1], x: parts[2] || null };
  return { view: "approvals", kind: null, id: null, x: null };
}
/* the registry row on screen: the route's kind when the registry has it, else its view */
function surfaceOf(r) { r = r || {}; return r.kind && SURFACES.some(s => s.id === r.kind) ? r.kind : r.view; }
const partsOf = (main, place) => SURFACES.filter(s => s.id.indexOf(main + ".") === 0 && (s.place || "body") === place).map(s => s.id);
const slot = id => '<div data-slot="' + id + '"></div>';
function fillSlots(html, route) { return String(html).replace(/<div data-slot="([a-z0-9.-]+)"><\/div>/g, (all, id) => '<div data-slot="' + id + '">' + MOCK.render(id, route) + "</div>"); }
function liveIds() { return []; }
const TYPED = f => f.localName === "textarea" || (f.localName === "input" && !/^(checkbox|radio|button|submit|reset|range|color|file|image)$/.test(f.type));
const FIELD = el => /^(input|select|textarea)$/.test(el.localName || "");
/* focus, and in a text field its selection, go back to the element with the same data-k */
function withFocus(f) {
  const a = document.activeElement, k = a && a.dataset ? a.dataset.k : null, sel = a && FIELD(a) && TYPED(a) ? [a.selectionStart, a.selectionEnd] : null;
  f();
  if (!k) return;
  const b = $('[data-k="' + k + '"]');
  if (b && b !== a) { b.focus({ preventScroll: true }); if (sel && FIELD(b) && TYPED(b)) b.setSelectionRange(sel[0], sel[1]); }
}
function ensurePage(kind) {
  const v = $("#view");
  if (v.dataset.page !== kind || !$("#pg-body")) { v.className = "view v-other"; v.dataset.page = kind; v.innerHTML = '<div class="page"><header class="pg-h" id="pg-h"></header><div id="pg-body"></div></div>'; }
}
function liveText() { return ["Workers: f0437 not live yet", "?"]; }
function updateLive() { const b = $(".live"); if (!b) return; const [full, short] = liveText(); b.setAttribute("aria-label", full + ". Open Workers"); const a = $(".lbl", b), s = $(".lbl2", b); if (a) a.textContent = full; if (s) s.textContent = short; }
function renderRail() {
  const live = liveIds().filter(id => SURFACES.some(s => s.id === id)).length, total = SURFACES.length;
  $("#rail").innerHTML = '<div class="logo" aria-hidden="true">' + ic("merge") + "</div>" + NAV.map(([v, i, l]) => '<button class="navb" data-act="nav" data-v="' + v + '" data-k="nav-' + v + '"' + (st.view === v ? ' aria-current="page"' : "") + ' aria-label="' + l + (v === "coverage" ? ", " + live + " of " + total + " surfaces live" : "") + '">' + ic(i) + "<span>" + l + "</span>" + (v === "coverage" ? '<span class="cov-n">' + live + "/" + total + "</span>" : "") + "</button>").join("");
}
function renderTop() {
  const light = document.documentElement.dataset.theme !== "dark", nav = NAV.find(x => x[0] === st.view);
  $("#top").innerHTML = '<div class="brand"><span class="repo">pickman</span><span class="here">/ ' + (nav ? nav[2] : esc(st.view)) + "</span></div>" +
    fillSlots(partsOf(surfaceOf(st.route), "top").map(slot).join(""), st.route) +
    '<button class="live" data-act="nav" data-v="workers" data-k="live"><span class="live-dot" aria-hidden="true"></span><span class="lbl">' + esc(liveText()[0]) + '</span><span class="lbl2" aria-hidden="true">' + esc(liveText()[1]) + "</span></button>" +
    '<button class="icon-btn" data-act="theme" data-k="theme" aria-label="Switch to ' + (light ? "dark" : "light") + ' theme">' + ic(light ? "moon" : "sun") + "</button>" +
    '<div class="ctl"><button class="btn ghost sm" data-act="menu" data-k="menu" aria-haspopup="true" aria-expanded="' + st.menu + '">' + ic("sliders") + '<span class="lbl">Mockup controls</span></button>' +
    (st.menu ? '<div class="ctl-menu" role="group" aria-label="Mockup controls"><h2>Mockup controls</h2><button data-act="theme">' + ic(light ? "moon" : "sun") + "<span>Theme: " + (light ? "light" : "dark") + "<small>Switch to " + (light ? "dark" : "light") + "</small></span></button>" +
      '<button data-act="ctl-reset" data-k="ctl-reset">' + ic("reset") + "<span>Reset made-up data<small>Back to the start, all made-up data restored</small></span></button></div>" : "") + "</div>";
}
function renderView() {
  const r = st.route || {}, main = surfaceOf(r), row = SURFACES.find(s => s.id === main);
  ensurePage(main);
  $("#pg-h").innerHTML = MOCK.has(main) ? "" : '<div class="pg-t"><h1>' + esc(row ? row.title : main) + "</h1></div>";
  $("#pg-body").innerHTML = fillSlots(MOCK.render(main, r) + partsOf(main, "body").map(slot).join(""), r);
  fillIn();
}
function renderWorkers() { renderView(); }
function render() { withFocus(renderRail); withFocus(renderTop); withFocus(renderView); }
function applyRoute() { const r = parseRoute(); st.route = r; st.view = r.view; st.menu = false; closeOverlay(); closeModal(); $("#view").innerHTML = ""; render(); }

/* marks on screen: a block's sections in the view, the top bar and the overlays (the dialog's and a toast's are not redrawn) */
const marksOf = id => $$('[data-mock-of="' + id + '"]').filter(el => !el.closest("#modal") && !el.classList.contains("toast"));
const allMarks = () => $$("[data-mock-of]").filter(el => !el.closest("#modal") && !el.classList.contains("toast"));
/* what a block leaves to be filled (data-fill: a chart, a graph) is drawn at the width of its element, as today's page did */
function fillIn(root) {
  for (const el of $$("[data-fill]", root || document)) {
    const m = el.closest("[data-mock-of]"); if (!m) continue;
    const html = MOCK.fill(m.dataset.mockOf, el.dataset.fill, el.clientWidth, st.route);
    if (el.innerHTML !== html) el.innerHTML = html;
  }
}
function redrawWhole(el) { const id = el.dataset.mockOf; withFocus(() => { el.outerHTML = MOCK.render(id, st.route); }); fillIn(); }
/* a tick's redraw: the mark keeps its elements; each changed text or attribute is written in place, an element whose tag or
   data-k changed is replaced, a focused field is left alone and a filled element keeps what was drawn in it */
function morph(a, b) {
  if (a === document.activeElement && FIELD(a)) return;
  for (const n of Array.from(a.attributes)) if (!b.hasAttribute(n.name)) a.removeAttribute(n.name);
  for (const n of Array.from(b.attributes)) if (a.getAttribute(n.name) !== n.value) a.setAttribute(n.name, n.value);
  if (a.hasAttribute("data-fill")) return;
  const ak = Array.from(a.childNodes), bk = Array.from(b.childNodes);
  bk.forEach((y, i) => {
    const x = ak[i];
    const same = x && x.nodeType === y.nodeType && (y.nodeType !== 1 || (x.localName === y.localName && (x.getAttribute("data-k") || "") === (y.getAttribute("data-k") || "")));
    if (!same) { if (x) a.replaceChild(y, x); else a.appendChild(y); }
    else if (y.nodeType === 1) morph(x, y);
    else if (x.data !== y.data) x.data = y.data;
  });
  for (const x of ak.slice(bk.length)) x.remove();
}
function morphMark(el) { const box = document.createElement("div"); box.innerHTML = MOCK.render(el.dataset.mockOf, st.route); if (box.firstElementChild) morph(el, box.firstElementChild); fillIn(el); }
function redrawRegions(el, html) {
  const box = document.createElement("div"); box.innerHTML = html;
  for (const r of $$("[data-region]", el)) { const n = $('[data-region="' + r.dataset.region + '"]', box); if (n && n.innerHTML !== r.innerHTML) r.innerHTML = n.innerHTML; }
}
let overlay = null;
const boxOf = id => (id === "terminal" ? $("#term") : $("#pop"));
function openOverlay(id, data) {
  if (overlay && overlay !== id) closeOverlay();
  apply(id, MOCK.act(id, "open", data || {}, st.route), true);
  const box = boxOf(id); box.innerHTML = MOCK.render(id, st.route); fillIn(box); box.hidden = false; box.classList.add("open"); box.removeAttribute("inert"); overlay = id;
  const f = $("[data-k]", box); if (f) f.focus();
}
function closeOverlay() { if (!overlay) return; const box = boxOf(overlay); box.innerHTML = ""; box.hidden = true; box.classList.remove("open"); box.setAttribute("inert", ""); overlay = null; }
let modalOf = null;
function showModal(id, html) {
  const m = $("#modal"); modalOf = id;
  withFocus(() => { m.innerHTML = MOCK.mark(id, html); });
  m.hidden = false;
  if (!m.contains(document.activeElement)) { const f = $("[data-autofocus]", m) || $("textarea, input, button", m); if (f) f.focus(); }
}
function closeModal() { const m = $("#modal"); m.hidden = true; m.innerHTML = ""; modalOf = null; }
/* a toast from a mock act carries its mark's label, so it never reads as real */
function toast(text, id) {
  const d = document.createElement("div");
  if (id) { d.className = "toast mock-mark"; d.setAttribute("data-mock-of", id); d.setAttribute("data-owner", (SURFACES.find(s => s.id === id) || {}).owner || "none"); d.innerHTML = '<p class="mock-label">' + esc(MOCK.label(id)) + "</p>" + ic("check") + "<span>" + esc(text) + "</span>"; }
  else { d.className = "toast"; d.innerHTML = ic("check") + "<span>" + esc(text) + "</span>"; }
  $("#toasts").appendChild(d); setTimeout(() => d.remove(), 5200);
}
/* an act's effect: tell the other blocks, then a toast, the dialog, the overlay, the route */
function apply(id, eff, quiet) {
  if (!eff) return;
  if (eff.tell) for (const t of eff.tell) for (const other of MOCK.tell(t.name, t.data, st.route)) marksOf(other).forEach(redrawWhole);
  if (eff.toast) toast(eff.toast, id);
  if (eff.close) { if (modalOf === id) closeModal(); if (overlay === id && !quiet) closeOverlay(); }
  if (eff.modal) showModal(id, eff.modal);
  if (eff.open) openOverlay(eff.open.id, eff.open.data);
  if (eff.route) location.hash = eff.route;
}
function fieldsOf(root) { const o = {}; for (const f of $$("input, select, textarea", root)) { const k = f.name || f.id; if (!k) continue; if (f.type === "radio") { if (f.checked) o[k] = f.value; } else o[k] = f.type === "checkbox" ? String(f.checked) : f.value; } return o; }
function dataOf(el) { const o = {}; for (const k of Object.keys(el.dataset)) if (k !== "act" && k !== "k") o[k] = el.dataset[k]; return o; }
function actOn(mark, name, data) {
  const id = mark.dataset.mockOf, eff = MOCK.act(id, name, data, st.route);
  marksOf(id).forEach(redrawWhole);
  apply(id, eff);
}
document.addEventListener("click", e => {
  const b = e.target.closest("[data-act]");
  if (!b) { if (st.menu && !e.target.closest(".ctl")) { st.menu = false; renderTop(); } return; }
  const a = b.dataset.act;
  if (a === "nav") { location.hash = "#/" + b.dataset.v; return; }
  if (a === "theme") { const d = document.documentElement; d.dataset.theme = d.dataset.theme === "dark" ? "light" : "dark"; st.menu = false; renderTop(); return; }
  if (a === "menu") { st.menu = !st.menu; renderTop(); return; }
  if (a === "ctl-reset") { MOCK.reset(); clk.paused = false; clk.speed = 1; settle(); st.menu = false; closeOverlay(); closeModal(); render(); return; }
  if (a === "talk") { openOverlay("talk", { ref: b.dataset.ref, opt: b.dataset.opt || "" }); return; }
  /* Pause and the speed are the shell's: one clock for every mock simulation, as today */
  if (a === "sim-toggle" || a === "sim-speed") { if (a === "sim-toggle") clk.paused = !clk.paused; else clk.speed = +b.dataset.v || 1; settle(); allMarks().forEach(redrawWhole); updateLive(); return; }
  if (FIELD(b)) return; /* a click on a field is never an act: typing and choosing are */
  if (b.type === "submit" && b.closest("form")) return; /* the form's submit does it */
  const mark = b.closest("[data-mock-of]"); if (!mark) return;
  actOn(mark, a, Object.assign(fieldsOf(mark), dataOf(b)));
});
document.addEventListener("input", e => {
  const f = e.target; if (!f || !FIELD(f)) return;
  const mark = f.closest("[data-mock-of]"); if (!mark) return;
  const id = mark.dataset.mockOf, eff = MOCK.act(id, "input", Object.assign(dataOf(f), { name: f.name || f.id, id: f.id, value: f.value, checked: String(!!f.checked) }), st.route);
  if (TYPED(f)) {
    /* typing: the field is never redrawn; only the regions of the block's marks are, and the dialog's from its new html */
    const fresh = MOCK.render(id, st.route);
    marksOf(id).forEach(m => redrawRegions(m, fresh));
    if (eff && eff.modal && modalOf === id) redrawRegions($("#modal"), MOCK.mark(id, eff.modal));
    apply(id, Object.assign({}, eff, { modal: null }));
  } else {
    /* a choice: the marks are drawn again and focus goes back to the field */
    marksOf(id).forEach(redrawWhole);
    apply(id, eff);
  }
});
document.addEventListener("submit", e => {
  const form = e.target, mark = form.closest("[data-mock-of]"); if (!mark) return;
  e.preventDefault();
  actOn(mark, "submit", Object.assign(fieldsOf(form), { form: form.dataset.form || "" }));
});
document.addEventListener("keydown", e => {
  const f = e.target;
  if (e.key === "Escape") { if (modalOf) closeModal(); else if (overlay) closeOverlay(); else if (st.menu) { st.menu = false; renderTop(); } return; }
  if (e.key !== "Enter" || e.shiftKey || e.isComposing || !f || !f.dataset || !f.dataset.enter) return;
  const mark = f.closest("[data-mock-of]"); if (!mark) return;
  e.preventDefault();
  actOn(mark, f.dataset.enter, fieldsOf(mark));
});
window.addEventListener("hashchange", applyRoute);
/* a resize: the narrow state is read again and every mark changed in place, its charts drawn at their new widths */
window.addEventListener("resize", () => { settle(); allMarks().forEach(morphMark); });
/* the one tick: each block steps; only the marks of the blocks that changed are changed, in place, so no live element, no
   control and no field being typed in is replaced */
function tickMock() { for (const id of MOCK.tick(500)) for (const m of marksOf(id)) morphMark(m); }
settle();
st.route = parseRoute(); st.view = st.route.view;
render();
setInterval(tickMock, 500);
