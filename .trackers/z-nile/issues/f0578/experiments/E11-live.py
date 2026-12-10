# E11 (live.js half of the prototype): applied after E4 to a COPY of z-nile/app/live.js, never the repository's.
# Usage: python3 -I E11-live.py <copy of live.js, E4 already applied>. Adds what the Design names beyond E4: the page's surfaceOf for
# the surface on screen, register() and its result, the parts of a live view in kept slots through the page's fillSlots, liveIds,
# a refresh hook that refresh() calls (no view named), the rail and the surface on screen painted at install without fetching,
# and the Coverage view (R.coverage, pure, and its painter).
import sys

p = sys.argv[1]
s = open(p).read()


def rep0(old, new):
    global s
    assert s.count(old) == 1, (old[:90], s.count(old))
    s = s.replace(old, new)


# the NAV patch: Setup once (round 3, F4): settings is renamed, setup is added only when NAV has neither
rep0('''      else NAV.push(["setup", "gear", "Setup"]);''', '''      else if (!NAV.some(x => x[0] === "setup")) NAV.push(["setup", "gear", "Setup"]);''')


def rep(old, new):
    global s
    assert s.count(old) == 1, (old[:90], s.count(old))
    s = s.replace(old, new)


rep('''/* f0437 data layer of the app page (served by the live daemon at /live.js, loaded by one <script src> in index.html).
   Over http the Workers view shows the daemon's real workers and claims (/api/state), redrawn when /api/events says
   something changed. Every other view keeps the simulation and says so in the badge. Opened from file:// nothing is fetched
   and every view says "simulated". If the mockup's global functions this layer replaces are missing, it says so in the badge
   and leaves the simulation alone.''',
    '''/* f0437 data layer of the app page (served by the live daemon at /live.js, loaded by one <script src> in index.html).
   f0578: one table (SURF) holds a live renderer per surface of the page's registry (SURFACES in index.html); over http a
   registered surface is painted from the daemon's facts and every other surface keeps its marked mock block. Opened from
   file:// nothing is fetched and nothing is live. If the page's global functions this layer replaces are missing, it says so
   in the badge and leaves the page alone.''')

# the surface on screen: the page's surfaceOf when it has one, else the route's kind or view (other tickets' boxes)
rep('''    const viewSurface = () => { const r = st.route || {}; const s = r.kind ? SURF[r.kind] : SURF[st.view]; return LIVE.on && s && !s.part ? s : null; };''',
    '''    const onScreen = () => { const r = st.route || { view: st.view }; return typeof g.surfaceOf === "function" ? g.surfaceOf(r) : r.kind ? r.kind : st.view; };
    const viewSurface = () => { const s = SURF[onScreen()]; return LIVE.on && s && !s.part ? s : null; };
    const REG = () => (typeof SURFACES !== "undefined" && Array.isArray(SURFACES) ? SURFACES : []);
    const partIds = (main, place) => REG().filter(x => x.id.indexOf(main + ".") === 0 && (x.place || "body") === (place || "body")).map(x => x.id);''')

# slots: a live part fills its slot; else the page's fillSlots (its marked mock); else the slot stays empty
rep('''    const MK = typeof MOCK !== "undefined" ? MOCK : null;
    const fill = html => String(html).replace(/<div data-slot="([a-z0-9.-]+)"><\\/div>/g, (all, id) => (SURF[id] && SURF[id].part ? '<div data-slot="' + id + '">' + SURF[id].part(st.route) + "</div>" : MK && typeof MK.render === "function" ? '<div data-slot="' + id + '">' + MK.render(id, st.route) + "</div>" : all));''',
    '''    const pageFill = typeof g.fillSlots === "function" ? g.fillSlots : null;
    const fill = (html, route) => String(html).replace(/<div data-slot="([a-z0-9.-]+)"><\\/div>/g, (all, id) => (LIVE.on && SURF[id] && SURF[id].part ? '<div data-slot="' + id + '">' + SURF[id].part(route || st.route) + "</div>" : pageFill ? pageFill(all, route || st.route) : all));
    if (pageFill) g.fillSlots = fill;
    if (typeof g.liveIds === "function") g.liveIds = () => (LIVE.on ? Object.keys(SURF) : []);
    /* after a live main surface paints, the parts the registry gives it that its painter did not place get their slots */
    function withParts() {
      const b = $("#pg-body"); if (!b) return;
      const want = partIds(onScreen()).filter(id => String(b.innerHTML).indexOf('data-slot="' + id + '"') < 0);
      if (want.length) b.innerHTML = b.innerHTML + fill(want.map(id => '<div data-slot="' + id + '"></div>').join(""));
    }''')

rep('''    function repaint() { const s = viewSurface(); if (s) s.paint(); }''',
    '''    function repaint() { const s = viewSurface(); if (s) { s.paint(); withParts(); } }''')

rep('''    const detailSpec = { paint: paintDetail, fetch() { if (!TH.resp && !TH.err) refreshThemes(); refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, err: () => LIVE.ap.err || LIVE.th.err || LIVE.un.err };
    liveSurface("themes", { paint: paintThemes, fetch() { if (!TH.resp && !TH.err) refreshThemes(); }, err: () => TH.err });
    liveSurface("approvals", { paint: paintApprovals, fetch() { if (!TH.resp && !TH.err) refreshThemes(); refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, err: () => AP.err });
    liveSurface("setup", { paint: paintSetup, fetch() { if (ownerToken && !SU.data && !SU.err) refreshSetup(); }, err: () => SU.err });
    liveSurface("workers", { paint: renderLiveWorkers, fetch() {}, err: () => LIVE.err, stream: true });
    liveSurface("ticket", detailSpec); liveSurface("raft", detailSpec); liveSurface("tributary", detailSpec);
    g.renderView = function () {
      const s = viewSurface();
      if (s) { s.paint(); s.fetch(); } else origRenderView();
      updateBadge();
    };''',
    '''    const background = () => { refreshThemes(); refreshApprovalsFacts(); }; // the title count and banners (f0481) need these on every view
    const detailSpec = { paint: paintDetail, fetch() { if (!TH.resp && !TH.err) refreshThemes(); refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, refresh: refreshApprovals, err: () => LIVE.ap.err || LIVE.th.err || LIVE.un.err };
    liveSurface("themes", { paint: paintThemes, fetch() { if (!TH.resp && !TH.err) refreshThemes(); }, err: () => TH.err });
    liveSurface("approvals", { paint: paintApprovals, fetch() { if (!TH.resp && !TH.err) refreshThemes(); refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, refresh: refreshApprovals, err: () => AP.err });
    liveSurface("setup", { paint: paintSetup, fetch() { if (ownerToken && !SU.data && !SU.err) refreshSetup(); }, err: () => SU.err });
    liveSurface("workers", { paint: renderLiveWorkers, fetch() {}, refresh() { g.renderWorkers(); background(); }, err: () => LIVE.err, stream: true });
    liveSurface("ticket", detailSpec); liveSurface("raft", detailSpec); liveSurface("tributary", detailSpec);
    function paintCoverage() {
      ensurePage("coverage-live");
      withFocus(() => { $("#pg-h").innerHTML = '<div class="pg-t"><h1>Coverage</h1></div>'; $("#pg-body").innerHTML = R.coverage({ surfaces: REG(), live: Object.keys(SURF), units: UN, approvals: AP.resp }); });
    }
    liveSurface("coverage", { paint: paintCoverage, fetch() { refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); }, refresh() { refreshUnits(); background(); }, err: () => UN.err || AP.err });
    g.renderView = function () {
      const s = viewSurface();
      if (s) { s.paint(); withParts(); if (s.fetch) s.fetch(); } else origRenderView();
      updateBadge();
    };''')

rep('''        LIVE.busy = false;
        if (st.view === "workers" && !(st.route && st.route.kind)) g.renderWorkers();
        if (st.view === "approvals" || isDetail()) refreshApprovals();
        else { refreshThemes(); refreshApprovalsFacts(); }''',
    '''        LIVE.busy = false;
        const s = viewSurface();
        if (s && s.refresh) s.refresh(); else background();
        for (const id of partIds(onScreen())) if (LIVE.on && SURF[id] && SURF[id].refresh) SURF[id].refresh();''')

rep('''    if (LIVE.on && (!String(g.location.hash || "").replace(/^#\\/?/, "") || (capturedStartupToken && st.view !== "setup"))) applyRoute();
    updateBadge();
    return { missing: [], surfaces: Object.keys(SURF) };''',
    '''    if (LIVE.on && (!String(g.location.hash || "").replace(/^#\\/?/, "") || (capturedStartupToken && st.view !== "setup"))) applyRoute();
    else if (LIVE.on) {
      /* a direct load: the page drew its rail and view before this script; draw the rail's count and the live surface now, asking nothing */
      if (typeof g.renderRail === "function") g.renderRail();
      const s = viewSurface();
      if (s) { s.paint(); withParts(); }
    }
    updateBadge();
    return { missing: [], get surfaces() { return Object.keys(SURF); }, register: liveSurface };''')

# Coverage, pure: the registry, the live ids, the units and approvals facts in; HTML out
rep('''    return { card, claims, header, body, badge, empty, UNREACHABLE, approvals, themes, detail, links, md, copyFail, waitingItems, setup };''',
    '''    function coverage(a) {
      const rows = Array.isArray(a.surfaces) ? a.surfaces : [], live = new Set(a.live || []);
      const ctx = links.ctx({ units: a.units, approvals: a.approvals });
      const status = owner => {
        if (!owner) return "no ticket yet";
        if (ctx.status !== "ok") return ctx.status === "loading" ? "loading" : "the units index is " + ctx.status;
        if (ctx.waiting.has(owner)) return "waiting for your approval";
        const u = ctx.byId.get(owner);
        return u ? (COVER_WORDS[u.state] || u.state) : "not in the units index";
      };
      const n = rows.filter(r => live.has(r.id)).length;
      return '<p class="lead">' + n + " of " + rows.length + ' surfaces are live</p><table class="cov"><thead><tr><th>Surface</th><th>Where</th><th>Owner</th><th>Owner status</th><th>State</th></tr></thead><tbody>' +
        rows.map(r => { const on = live.has(r.id); return '<tr data-surface="' + esc(r.id) + '" data-state="' + (on ? "live" : "mock") + '"><td>' + esc(r.title) + " " + mono(r.id) + "</td><td>" + (r.route ? '<a href="' + esc(r.route) + '">' + esc(r.where) + "</a>" : esc(r.where)) + "</td><td>" + (r.owner ? '<a href="#/ticket/' + esc(r.owner) + '">' + esc(r.owner) + "</a>" : "none") + "</td><td>" + esc(status(r.owner)) + "</td><td>" + (on ? "live" : "mock") + "</td></tr>"; }).join("") + "</tbody></table>";
    }
    const COVER_WORDS = { backlog: "in the backlog", active: "in code (active)", done: "done", closed: "closed (it will not be done)", retired: "retired (folded into another raft)", withdrawn: "withdrawn" };
    return { card, claims, header, body, badge, empty, UNREACHABLE, approvals, themes, detail, links, md, copyFail, waitingItems, setup, coverage };''')
open(p, "w").write(s)
print("E11 applied to", p)
