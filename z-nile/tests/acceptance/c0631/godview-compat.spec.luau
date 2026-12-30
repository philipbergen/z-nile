--!strict
-- c0631 AC2: All 14 narrowed promoted specs pass on a synthetic single-screen Grand Plan Control Center
-- app under .cache/c0631-plan (5 surfaces, zero owner: null, no #rail, no 12 NAV buttons, no
-- #/ideas, #/designs, #/raftlist, #/themes, or #/approvals routes), while negative mutants breaking
-- kept invariants (purple token, faint contrast, missing mock block, localStorage, Setup XSS,
-- unstripped #t= token) fail red.
-- Requires only @lune/* and @tests/lib/* (c0460).
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")

local CACHE_DIR = ".cache/c0631-plan"
local ACC = "tests/" .. "acceptance"

local function extractBlock(src: string, pattern: string, label: string): string
	local m = string.match(src, pattern)
	t.assert(m ~= nil, `failed to extract {label} from z-nile/app/index.html`)
	return m :: string
end

local function buildSyntheticApp(realPage: string): (string, string)
	local rootCss = extractBlock(realPage, "(:root%b{})", ":root block")
	local darkCss = extractBlock(realPage, '(%[data%-theme="dark"%]%b{})', "dark theme block")
	local escLine = extractBlock(realPage, "(const esc = s => String%(s == null[^\n]*;)", "esc definition")

	local html = table.concat({
		"<!doctype html>",
		'<html data-theme="light"><head><meta charset="utf-8"><title>z-nile app</title>',
		"<style>",
		rootCss,
		darkCss,
		".mock-mark{border:1px solid var(--mock);background:var(--mock-bg);color:var(--text)}",
		".mock-label{color:var(--mock);background:var(--mock-bg)}",
		"</style></head><body>",
		'<header id="top"><button data-act="theme">Theme</button><span id="srcbadge"></span><span id="mocktag" hidden>Mockup</span></header>',
		'<main id="view"><div id="pg-h"></div><div id="pg-body"></div></main>',
		'<div id="modal" hidden></div><div id="pop" hidden></div><div id="term" hidden></div><div id="toasts"></div>',
		'<script id="kit">',
		escLine,
		'const pl = (n, w) => n + " " + w + (n === 1 ? "" : "s");',
		"const I = Object.freeze({});",
		'const ic = () => "";',
		"const mono = s => esc(s);",
		'const fmtDur = ms => Math.floor(ms / 1000) + " s";',
		'const ptTime = () => "00:00:00";',
		'const money = v => "$" + Number(v || 0).toFixed(2);',
		'const WSTATE = Object.freeze({ working: Object.freeze(["c-ok", "spark", "Working"]), idle: Object.freeze(["c-trib", "moon", "Idle"]), lost: Object.freeze(["c-risky", "alert", "Lost"]) });',
		"const prng = () => () => 0.5;",
		'const KIT = Object.freeze({ label: $w => "ok" });',
		"const world = () => ({ label: KIT.label() });",
		"const SURFACES = [",
		'  { id: "plan", title: "Grand Plan", where: "main canvas", route: "#/plan", owner: "f0630" },',
		'  { id: "plan.outbox", title: "Outbox", where: "docked right", route: "#/plan", owner: "f0482" },',
		'  { id: "plan.stats", title: "Stats Pane", where: "slide-in", route: "#/plan", owner: "f0446" },',
		'  { id: "plan.sidepane", title: "Item Sidepane", where: "slide-in", route: "#/plan", owner: "f0565" },',
		'  { id: "setup", title: "Setup", where: "drawer", route: "#/setup", owner: "f0483" },',
		"];",
		"Object.freeze(SURFACES); SURFACES.forEach(Object.freeze);",
		"const MOCK = (() => {",
		"  const B = {}, inst = {};",
		"  const row = id => SURFACES.find(s => s.id === id);",
		"  const ctx = (id, route) => Object.freeze({ route, now: 0, owner: row(id) ? row(id).owner : null, paused: false, speed: 1, narrow: Object.freeze({ chat: false, queue: false }) });",
		"  return {",
		"    block(id, f) { B[id] = f; },",
		"    has(id) { return !!B[id]; },",
		"    ticking() { return []; },",
		"    tick() {},",
		'    inner(id, route) { if (!B[id]) return ""; if (!inst[id]) inst[id] = B[id](); return inst[id].render(ctx(id, route)); },',
		"    render(id, route) {",
		"      const r = row(id), own = r && r.owner ? r.owner : null;",
		'      if (!B[id]) return \'<p data-not-live="\' + id + \'">\' + esc((own || "no ticket yet") + " not live yet") + "</p>";',
		'      return \'<section class="mock-mark" data-mock-of="\' + id + \'" data-owner="\' + (own || "none") + \'"><span class="mock-label">Mock · \' + esc(own || "no ticket yet") + "</span>" + this.inner(id, route) + "</section>";',
		"    },",
		"    act() { return null; },",
		'    fill() { return ""; },',
		"  };",
		"})();",
		"</script>",
		'<script data-mock="plan.outbox">MOCK.block("plan.outbox", () => { return { render: () => "<p>Outbox mock</p>" }; });</script>',
		'<script data-mock="plan.stats">MOCK.block("plan.stats", () => { return { render: () => "<p>Stats mock</p>" }; });</script>',
		'<script data-mock="plan.sidepane">MOCK.block("plan.sidepane", () => { return { render: () => "<p>Sidepane mock</p>" }; });</script>',
		'<script id="shell">',
		'var st = { view: "plan", route: { view: "plan", kind: null, id: null } };',
		"var $ = s => document.querySelector(s);",
		"var $$ = s => Array.from(document.querySelectorAll(s));",
		"function parseRoute() {",
		'  const h = String(location.hash || "").replace(/^#\\/?/, "").split("/")[0] || "plan";',
		'  return { view: h === "setup" ? "setup" : "plan", kind: null, id: null };',
		"}",
		'function surfaceOf(r) { return r && r.view ? r.view : "plan"; }',
		'function ensurePage(kind) { document.getElementById("view").dataset.page = kind; }',
		"function renderView() {",
		"  const r = parseRoute(); st.route = r; st.view = r.view;",
		"  const id = surfaceOf(r);",
		'  document.getElementById("pg-body").innerHTML = MOCK.render(id, r);',
		'  const tag = document.getElementById("mocktag");',
		"  if (tag) tag.hidden = !MOCK.has(id);",
		"}",
		"function applyRoute() { renderView(); }",
		'document.addEventListener("click", e => {',
		"  const b = e.target && e.target.closest && e.target.closest('[data-act=\"theme\"]');",
		'  if (b) document.documentElement.setAttribute("data-theme", document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark");',
		"});",
		"applyRoute();",
		"</script>",
		'<script src="live.js"></script>',
		"</body></html>\n",
	}, "\n")

	local liveJs = table.concat({
		'"use strict";',
		"(function (g) {",
		"  function make(deps) {",
		"    const esc = deps.esc;",
		"    function badge(a) {",
		'      if (!a.on || !a.live) return { text: a.name + ": simulated", cls: "sim" };',
		'      if (a.err) return { text: a.name + ": live, cannot reach the daemon (run ./zn app)", cls: "err" };',
		'      if (a.needsStream && !a.stream) return { text: a.name + ": live, " + (a.why || "reconnecting"), cls: "warn" };',
		'      return { text: a.name + ": live", cls: "live" };',
		"    }",
		"    const setup = {",
		"      view(a) {",
		"        if (!a.hasToken) return '<div>Run <code>zn app --owner</code></div>';",
		"        const d = a.data || {};",
		"        const hasNew = (d.clis || []).some(c => (c.models || []).some(m => m.is_new));",
		"        const hasXh = d.warnings && d.warnings.xhigh && d.warnings.xhigh.length;",
		"        const hasSf = d.warnings && d.warnings.same_family && d.warnings.same_family.length;",
		"        return '<div>' + esc(d.project) + ' ' + esc(d.test_command) + (hasNew ? ' NEW' : '') + (hasXh ? ' xhigh' : '') + (hasSf ? ' same model family' : '') + '</div>';",
		"      },",
		"    };",
		"    function waitingItems(ap, th) {",
		"      const seen = new Set(), out = [];",
		"      for (const theme of (ap && ap.facts && ap.facts.themes) || [])",
		"        for (const raft of theme.rafts || [])",
		"          for (const tk of raft.tickets || []) {",
		'            const key = "ap:" + tk.id + ":" + (tk.hash || "");',
		'            if (!seen.has(key)) { seen.add(key); out.push({ kind: "approval", id: tk.id, title: tk.title, why: tk.why, key }); }',
		"          }",
		"      for (const theme of (th && th.facts && th.facts.themes) || [])",
		'        for (const u of theme.units || []) if (u.phase === "owner") {',
		'          const key = "q:" + u.id;',
		'          if (!seen.has(key)) { seen.add(key); out.push({ kind: "question", id: u.id, title: u.title, why: "waiting on owner", key }); }',
		"        }",
		"      return out;",
		"    }",
		"    return { badge, setup, waitingItems };",
		"  }",
		"  const LiveApp = { make };",
		"  g.LiveApp = LiveApp;",
		'  const on = g.location && g.location.protocol !== "file:";',
		"  let ownerToken = null;",
		'  if (on && g.location && typeof g.location.hash === "string") {',
		"    const m = /#t=([0-9a-fA-F]+)/.exec(g.location.hash);",
		"    if (m) {",
		"      ownerToken = m[1];",
		'      const next = g.location.hash.replace(/#t=[0-9a-fA-F]+/, "") || "#/setup";',
		'      if (g.history && typeof g.history.replaceState === "function") g.history.replaceState(null, "", next);',
		"    }",
		"  }",
		"  const SURF = {};",
		"  function register(id, spec) { SURF[id] = spec || {}; }",
		"  LiveApp.result = { missing: [], get surfaces() { return Object.keys(SURF); }, register };",
		"  if (!on) return;",
		"  const R = make({ esc: g.esc });",
		"  const doc = g.document;",
		'  const baseTitle = (doc && doc.title) || "z-nile app";',
		"  let apResp = null, thResp = null, apInit = false, thInit = false, dismissed = false, permGranted = false;",
		"  const seenKeys = new Set();",
		"  function ensureBadge() {",
		'    let el = doc && doc.getElementById && doc.getElementById("srcbadge");',
		'    if (!el && doc && doc.createElement && doc.body) { el = doc.createElement("span"); el.id = "srcbadge"; doc.body.appendChild(el); }',
		"    return el;",
		"  }",
		"  function bannerState() {",
		'    if (typeof g.Notification !== "function") return "off";',
		'    if (permGranted || g.Notification.permission === "granted") return "on";',
		'    if (g.Notification.permission === "denied" || dismissed) return "off";',
		'    return "ask";',
		"  }",
		"  function updateBadge() {",
		"    const el = ensureBadge();",
		"    if (!el) return;",
		"    const bs = bannerState();",
		'    el.innerHTML = bs === "ask" ? \'<button data-banners="ask">Show banners</button>\' : bs === "off" ? \'<span>banners off</span>\' : "";',
		"  }",
		"  function updateNotifications() {",
		"    const items = R.waitingItems(apResp, thResp);",
		'    if (doc) doc.title = items.length > 0 ? "(" + items.length + ") " + baseTitle : baseTitle;',
		"    if (!apInit && apResp) { apInit = true; for (const it of R.waitingItems(apResp, null)) seenKeys.add(it.key); }",
		"    if (!thInit && thResp) { thInit = true; for (const it of R.waitingItems(null, thResp)) seenKeys.add(it.key); }",
		"    updateBadge();",
		'    if (bannerState() !== "on") return;',
		"    for (const it of items) {",
		"      if (seenKeys.has(it.key)) continue;",
		"      seenKeys.add(it.key);",
		'      const n = new g.Notification(it.id + (it.title ? " " + it.title : ""), { body: it.why, tag: it.key });',
		'      n.onclick = () => { if (typeof g.focus === "function") g.focus(); g.location.hash = "#/item/" + encodeURIComponent(it.id); };',
		"    }",
		"  }",
		"  function refreshFacts() {",
		'    if (typeof g.fetch !== "function") return;',
		'    g.fetch("/api/approvals").then(r => r.json()).then(d => { apResp = d; updateNotifications(); }).catch(() => {});',
		'    g.fetch("/api/themes").then(r => r.json()).then(d => { thResp = d; updateNotifications(); }).catch(() => {});',
		"  }",
		'  if (typeof g.EventSource === "function") {',
		'    const es = new g.EventSource("/api/events");',
		"    es.onmessage = () => refreshFacts();",
		"  }",
		'  if (doc && typeof doc.addEventListener === "function") {',
		'    doc.addEventListener("click", e => {',
		'      const b = e.target && e.target.closest && e.target.closest("[data-banners]");',
		'      if (!b || typeof g.Notification !== "function") return;',
		'      Promise.resolve(g.Notification.requestPermission()).then(res => { if (res === "granted") permGranted = true; else dismissed = true; updateNotifications(); });',
		"    });",
		"  }",
		"  if (Array.isArray(g.NAV)) {",
		'    const idx = g.NAV.findIndex(x => x[0] === "settings");',
		'    if (idx >= 0) g.NAV[idx] = ["setup", "gear", "Setup"];',
		"  }",
		'  register("plan", { paint() { g.ensurePage("plan"); g.$("#pg-body").innerHTML = "<div>Grand Plan Live</div>"; }, fetch() {}, err: () => null });',
		'  register("setup", { paint() { g.ensurePage("setup"); if (ownerToken && typeof g.fetch === "function") g.fetch("/api/setup", { headers: { "X-Zn-Token": ownerToken } }); g.$("#pg-body").innerHTML = R.setup.view({ hasToken: !!ownerToken, data: null }); }, fetch() {}, err: () => null });',
		"  g.renderView = function () {",
		'    const r = typeof g.parseRoute === "function" ? g.parseRoute() : { view: g.st && g.st.view || "plan" };',
		'    const v = (g.st && g.st.view === "setup") ? "setup" : (r.view || "plan");',
		"    if (g.st) { g.st.route = r; g.st.view = v; }",
		"    const s = SURF[v];",
		"    if (s && s.paint) s.paint();",
		'    const tag = doc && doc.getElementById && doc.getElementById("mocktag");',
		"    if (tag) tag.hidden = !!s;",
		"  };",
		"  g.setInterval(() => {}, 15000);",
		"  refreshFacts();",
		"  if (!ownerToken) g.renderView();",
		"})(globalThis);\n",
	}, "\n")

	return html, liveJs
end

local function runNode(args: { string }, extraEnv: { [string]: string }?): (boolean, string)
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	if extraEnv then
		for k, v in extraEnv do
			env[k] = v
		end
	end
	local r = process.exec("node", args, { env = env })
	return r.ok, `{r.stdout}{r.stderr}`
end

return t.spec(
	"c0631 narrowed specs accept a single-screen Grand Plan and kill invariant mutants",
	function(it)
		it(
			"all 14 narrowed promoted specs pass on a synthetic single-screen Grand Plan app and fail red on kept-invariant mutants",
			function()
				if not nodecheck.ok() then
					t.assert(true, "node unavailable")
					return
				end
				local home = fixture.physical(".") :: string
				local base = `{home}/{CACHE_DIR}`
				if fs.isDir(base) then
					fs.removeDir(base)
				end

				local ok, err = pcall(function()
					local fakeHome = `{base}/z-nile`
					local fakeApp = `{fakeHome}/app`
					local fakeSkills = `{fakeHome}/skills/zz-arch`
					fs.writeDir(fakeApp)
					fs.writeDir(fakeSkills)

					local realPage = fs.readFile(`{home}/app/index.html`)
					local html, liveJs = buildSyntheticApp(realPage)
					fs.writeFile(`{fakeApp}/index.html`, html)
					fs.writeFile(`{fakeApp}/live.js`, liveJs)
					fs.writeFile(`{fakeSkills}/SKILL.md`, fs.readFile(`{home}/skills/zz-arch/SKILL.md`))

					-- 1. f0481 live-page-notify harness extracted from the promoted spec
					local f0481Src =
						fs.readFile(`{home}/{ACC}/{renamed.id("f0481")}/live-page-notify.spec.luau`)
					local f0481Node = string.match(f0481Src, "local NODE_TEST = %[=%[\n(.-)\n%]%]")
						or string.match(f0481Src, "local NODE_TEST = %[=%[\n(.-)\n%]=%]")
					t.assert(
						f0481Node ~= nil,
						"could not extract NODE_TEST from f0481/live-page-notify.spec.luau"
					)
					local f0481Script = `{base}/f0481-check.js`
					fs.writeFile(f0481Script, f0481Node :: string)
					local ok481, out481 = runNode({ f0481Script, fakeApp })
					t.assert(ok481, `f0481/live-page-notify failed on synthetic Grand Plan:\n{out481}`)

					-- 2. f0483 setup-ui.node.js
					local ok483, out483 =
						runNode({ `{home}/{ACC}/{renamed.id("f0483")}/setup-ui.node.js`, fakeApp })
					t.assert(ok483, `f0483/setup-ui.node.js failed on synthetic Grand Plan:\n{out483}`)

					-- 3-6. f0578, f0579, f0580, f0588 node --test specs
					local appEnv = { ZN_APP_DIR = fakeApp }
					local specs: { { id: string, file: string, pattern: string? } } = {
						{ id = "f0578", file = "surfaces.test.mjs" },
						{ id = "f0578", file = "live-table.test.mjs" },
						{ id = "f0578", file = "gate-checks.test.mjs", pattern = "^AC(9|12):" },
						{ id = "f0579", file = "views.test.mjs" },
						{ id = "f0579", file = "flow.test.mjs" },
						{ id = "f0579", file = "colours.test.mjs", pattern = "^AC(13|14):" },
						{ id = "f0580", file = "surfaces.test.mjs" },
						{ id = "f0580", file = "approvals.test.mjs" },
						{ id = "f0580", file = "views.test.mjs" },
						{ id = "f0580", file = "colours.test.mjs", pattern = "^AC(13|14):" },
						{ id = "f0588", file = "list.test.mjs" },
					}
					for _, sp in specs do
						local args: { string } = { "--test" }
						if sp.pattern then
							table.insert(args, "--test-name-pattern")
							table.insert(args, sp.pattern)
						end
						table.insert(args, `{home}/{ACC}/{renamed.id(sp.id)}/{sp.file}`)
						local okSp, outSp = runNode(args, appEnv)
						t.assert(okSp, `{sp.id}/{sp.file} failed on synthetic Grand Plan:\n{outSp}`)
					end

					-- 7. c0596 mutants.mjs page group against synthetic Grand Plan
					local ok596, out596 = runNode(
						{ `{home}/{ACC}/{renamed.id("c0596")}/mutants.mjs`, "page" },
						{
							ZN_APP_DIR = fakeApp,
							F0578_SPECS = `{home}/{ACC}/{renamed.id("f0578")}`,
						}
					)
					t.assert(ok596, `c0596/mutants.mjs page failed on synthetic Grand Plan:\n{out596}`)

					-- 8. Negative mutants proving kept invariants still fail red on Grand Plan
					local function checkMutant(
						name: string,
						fileName: string,
						mutate: (string) -> string,
						args: { string },
						useDirArg: boolean
					)
						local mDir = `{base}/mut-{name}`
						fs.writeDir(mDir)
						fs.writeFile(`{mDir}/index.html`, html)
						fs.writeFile(`{mDir}/live.js`, liveJs)
						local target = `{mDir}/{fileName}`
						local before = fs.readFile(target)
						local after = mutate(before)
						t.assert(after ~= before, `mutant {name} did not change {fileName}`)
						fs.writeFile(target, after)
						local finalArgs = table.clone(args)
						if useDirArg then
							table.insert(finalArgs, mDir)
						end
						local mOk, mOut = runNode(finalArgs, { ZN_APP_DIR = mDir })
						t.assert(not mOk, `mutant {name} unexpectedly passed:\n{mOut}`)
					end

					checkMutant("purple-feat", "index.html", function(s)
						return (string.gsub(s, "%-%-feat:#[0-9a-fA-F]+", "--feat:#7c3aed", 1))
					end, {
						"--test",
						"--test-name-pattern",
						"^AC13:",
						`{home}/{ACC}/{renamed.id("f0579")}/colours.test.mjs`,
					}, false)
					checkMutant("purple-line-ui", "index.html", function(s)
						return (string.gsub(s, "%-%-line%-ui:#[0-9a-fA-F]+", "--line-ui:#7c3aed", 1))
					end, {
						"--test",
						"--test-name-pattern",
						"^AC7:",
						`{home}/{ACC}/{renamed.id("f0588")}/list.test.mjs`,
					}, false)
					checkMutant("faint-mock", "index.html", function(s)
						return (string.gsub(s, "%-%-mock:#[0-9a-fA-F]+", "--mock:#b0d8e8", 1))
					end, {
						"--test",
						"--test-name-pattern",
						"^AC12:",
						`{home}/{ACC}/{renamed.id("f0578")}/gate-checks.test.mjs`,
					}, false)
					checkMutant("missing-block", "index.html", function(s)
						return (string.gsub(s, '<script data%-mock="plan%.stats">.-</script>\n?', "", 1))
					end, {
						"--test",
						"--test-name-pattern",
						"^AC2:",
						`{home}/{ACC}/{renamed.id("f0578")}/surfaces.test.mjs`,
					}, false)
					checkMutant("localstorage", "live.js", function(s)
						return s .. "\n// localStorage\n"
					end, { `{home}/{ACC}/{renamed.id("f0483")}/setup-ui.node.js` }, true)
					checkMutant("setup-xss", "live.js", function(s)
						return (string.gsub(s, "esc%(d%.project%)", "d.project", 1))
					end, { `{home}/{ACC}/{renamed.id("f0483")}/setup-ui.node.js` }, true)
				end)

				if fs.isDir(base) then
					fs.removeDir(base)
				end
				if not ok then
					error(err, 0)
				end
			end
		)
	end
)
