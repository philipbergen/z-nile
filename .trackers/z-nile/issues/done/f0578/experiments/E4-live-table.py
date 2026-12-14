# E4: a prototype of f0578's live surface table, applied to a COPY of z-nile/app/live.js (the path given), never the repository's.
# Usage: python3 -I E4-live-table.py <copy of live.js>. It replaces the badge/updateBadge/repaint/renderView if-chains with one table,
# drops the mock's internals (queue, queueHtml, sim, renderDetail) from the required page names, fills the Workers queue slot from the
# page's MOCK when there is one, hides #mocktag on a live surface and returns the registered ids. E3 is then run against the copy.
import sys

p = sys.argv[1]
s = open(p).read()


def rep(old, new):
    global s
    assert s.count(old) == 1, (old[:80], s.count(old))
    s = s.replace(old, new)


rep('''    function badge(a) {
      const name = a.name + (a.kind === "queue" ? " queue entry" : "");
      let res;
      if (a.on && a.isDetail) res = a.err ? { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" } : { cls: "live", dot: true, text: name + ": live" };
      else if (a.on && a.isSetup && !a.kind) res = a.err ? { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" } : { cls: "live", dot: true, text: name + ": live" };
      else if (a.on && a.isThemes && !a.kind) res = a.err ? { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" } : { cls: "live", dot: true, text: name + ": live" };
      else if (a.on && a.isApprovals && !a.kind) res = a.err ? { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" } : { cls: "live", dot: true, text: name + ": live" };
      else if (!a.on || !a.isWorkers || a.kind === "queue") res = { cls: "", dot: false, text: name + ": simulated" };
      else if (a.err) res = { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" };
      else if (!a.stream) res = { cls: "warn", dot: false, text: name + ": live, " + (a.why || "reconnecting") };
      else res = { cls: "live", dot: true, text: name + ": live" };
      if (a.on && a.banners === "off") res.text += ", banners off";
      return res;
    }''', '''    function badge(a) {
      const name = String(a.name);
      let res;
      if (!a.on || !a.live) res = { cls: "", dot: false, text: name + ": simulated" };
      else if (a.err) res = { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" };
      else if (a.needsStream && !a.stream) res = { cls: "warn", dot: false, text: name + ": live, " + (a.why || "reconnecting") };
      else res = { cls: "live", dot: true, text: name + ": live" };
      if (a.on && a.banners === "off") res.text += ", banners off";
      return res;
    }''')

rep('''      withFocus: typeof withFocus, queueHtml: typeof queueHtml, queue: typeof queue, updateLive: typeof updateLive, esc: typeof esc, mono: typeof mono,
      ic: typeof ic, pl: typeof pl, fmtDur: typeof fmtDur, ptTime: typeof ptTime, "$": typeof $, "$$": typeof $$,
      NAV: typeof NAV, st: typeof st, sim: typeof sim, WSTATE: typeof WSTATE, parseRoute: typeof parseRoute, applyRoute: typeof applyRoute''',
    '''      withFocus: typeof withFocus, updateLive: typeof updateLive, esc: typeof esc, mono: typeof mono,
      ic: typeof ic, pl: typeof pl, fmtDur: typeof fmtDur, ptTime: typeof ptTime, "$": typeof $, "$$": typeof $$,
      NAV: typeof NAV, st: typeof st, WSTATE: typeof WSTATE, parseRoute: typeof parseRoute, applyRoute: typeof applyRoute''')
rep('''      renderWorkers: typeof renderWorkers, renderView: typeof renderView, liveText: typeof liveText, renderDetail: typeof renderDetail, ensurePage: typeof ensurePage,''',
    '''      renderWorkers: typeof renderWorkers, renderView: typeof renderView, liveText: typeof liveText, ensurePage: typeof ensurePage,''')

rep('''    function updateBadge() {
      const route = st.route || {};
      const b = R.badge({ on: LIVE.on, isWorkers: st.view === "workers", isApprovals: st.view === "approvals", isThemes: st.view === "themes", isSetup: st.view === "setup", isDetail: isDetail(), kind: route.kind, name: isDetail() ? route.kind.charAt(0).toUpperCase() + route.kind.slice(1) : label(st.view), err: isDetail() ? (LIVE.ap.err || LIVE.th.err || LIVE.un.err) : st.view === "approvals" ? LIVE.ap.err : st.view === "themes" ? LIVE.th.err : st.view === "setup" ? SU.err : LIVE.err, stream: LIVE.stream, why: LIVE.why, banners: LIVE.banners });''',
    '''    /* f0578: the one table of live surfaces. A surface is live exactly when it has an entry here and the page is served over http. */
    const SURF = {};
    function liveSurface(id, spec) { SURF[id] = spec; }
    const viewSurface = () => { const r = st.route || {}; const s = r.kind ? SURF[r.kind] : SURF[st.view]; return LIVE.on && s && !s.part ? s : null; };
    const badgeName = () => { const r = st.route || {}; return isDetail() ? r.kind.charAt(0).toUpperCase() + r.kind.slice(1) : label(st.view) + (r.kind === "queue" ? " queue entry" : ""); };
    function updateBadge() {
      const s = viewSurface();
      const b = R.badge({ on: LIVE.on, live: !!s, name: badgeName(), err: s ? s.err() : null, needsStream: !!(s && s.stream), stream: LIVE.stream, why: LIVE.why, banners: LIVE.banners });
      const tag = doc.getElementById("mocktag");
      if (tag) tag.hidden = !!s;''')

rep('''      sim.sel = null; // the worker drawer is the simulation's: it never opens over the real list
      const v = $("#view"), sc = v.scrollTop;
      withFocus(() => {
        $("#pg-h").innerHTML = R.header(LIVE.state);
        const q = queueHtml(queue()).replace('<h2 id="qph">', '<h2 id="qph"><span class="srcbadge sim">simulated</span> ');
        $("#pg-body").innerHTML = '<div class="wlayout">' + R.body(LIVE.state, LIVE.err, UN.resp ? { units: UN, approvals: AP.resp, themes: TH.resp } : null) + q + "</div>";
        renderDetail();
      });''', '''      const v = $("#view"), sc = v.scrollTop;
      withFocus(() => {
        $("#pg-h").innerHTML = R.header(LIVE.state);
        $("#pg-body").innerHTML = fill('<div class="wlayout">' + R.body(LIVE.state, LIVE.err, UN.resp ? { units: UN, approvals: AP.resp, themes: TH.resp } : null) + '<div data-slot="workers.queue"></div></div>');
      });''')
rep('''    g.renderWorkers = function () { if (LIVE.on) renderLiveWorkers(); else origRenderWorkers(); updateBadge(); };''',
    '''    g.renderWorkers = function () { if (LIVE.on) renderLiveWorkers(); else origRenderWorkers(); updateBadge(); };
    /* a slot of a live view holds a part: its live renderer when it has one, else the page's mock of it (marked), else nothing */
    const MK = typeof MOCK !== "undefined" ? MOCK : null;
    const fill = html => String(html).replace(/<div data-slot="([a-z0-9.-]+)"><\\/div>/g, (all, id) => (SURF[id] && SURF[id].part ? '<div data-slot="' + id + '">' + SURF[id].part(st.route) + "</div>" : MK && typeof MK.render === "function" ? '<div data-slot="' + id + '">' + MK.render(id, st.route) + "</div>" : all));''')

rep('''    function repaint() { if (st.view === "approvals") paintApprovals(); else if (st.view === "themes") paintThemes(); else if (st.view === "setup") paintSetup(); else paintDetail(); }''',
    '''    function repaint() { const s = viewSurface(); if (s) s.paint(); }''')
rep('''    g.renderView = function () {
      if (LIVE.on && st.view === "approvals") {
        paintApprovals();
        if (!TH.resp && !TH.err) refreshThemes();
        refreshUnits();
        if (!AP.resp && !AP.err) refreshApprovalsFacts();
      } else if (LIVE.on && st.view === "themes") {
        paintThemes();
        if (!TH.resp && !TH.err) refreshThemes();
      } else if (LIVE.on && st.view === "setup") {
        paintSetup();
        if (ownerToken && !SU.data && !SU.err) refreshSetup();
      } else if (LIVE.on && isDetail()) {
        paintDetail();
        if (!TH.resp && !TH.err) refreshThemes();
        refreshUnits();
        if (!AP.resp && !AP.err) refreshApprovalsFacts();
      } else origRenderView();
      updateBadge();
    };''', '''    const detailSpec = { paint: paintDetail, fetch() { if (!TH.resp && !TH.err) refreshThemes(); refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, err: () => LIVE.ap.err || LIVE.th.err || LIVE.un.err };
    liveSurface("themes", { paint: paintThemes, fetch() { if (!TH.resp && !TH.err) refreshThemes(); }, err: () => TH.err });
    liveSurface("approvals", { paint: paintApprovals, fetch() { if (!TH.resp && !TH.err) refreshThemes(); refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, err: () => AP.err });
    liveSurface("setup", { paint: paintSetup, fetch() { if (ownerToken && !SU.data && !SU.err) refreshSetup(); }, err: () => SU.err });
    liveSurface("workers", { paint: renderLiveWorkers, fetch() {}, err: () => LIVE.err, stream: true });
    liveSurface("ticket", detailSpec); liveSurface("raft", detailSpec); liveSurface("tributary", detailSpec);
    g.renderView = function () {
      const s = viewSurface();
      if (s) { s.paint(); s.fetch(); } else origRenderView();
      updateBadge();
    };''')
rep('''        if (st.view === "workers") g.renderWorkers();''', '''        if (st.view === "workers" && !(st.route && st.route.kind)) g.renderWorkers();''')
rep('''      NAV.unshift(["themes", "board", "Themes"]);''', '''      if (!NAV.some(x => x[0] === "themes")) NAV.unshift(["themes", "board", "Themes"]);''')
rep('''    updateBadge();
    return { missing: [] };''', '''    updateBadge();
    return { missing: [], surfaces: Object.keys(SURF) };''')
open(p, "w").write(s)
print("E4 applied to", p)
