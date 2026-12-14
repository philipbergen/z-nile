//// flow
MOCK.block("flow", () => {
  /* f0579: the Watershed (f0565's mockup/watershed.html) as the Flow view. Its layout is computed, never measured: cards and
     hulls have fixed sizes, so the dependency lines are drawn from the same numbers. Hover lights a chain through CSS rules
     this block writes (no shell event); a click selects and lights the same chain through classes. */
  const $w = world();
  const s = $w.wsState;
  const ui = { types: { feature: true, chore: true, defect: true }, lens: "time", lines: "key", zoom: 1, sel: null, picked: [] };
  const C = { BANK: 294, COL: 258, GAP: 38, CW: 232, CH: 96, HEAD: 40, PAD: 16, SLOT: 22, TOP: 56, LANE: 214 };
  const TYPES = [["feature", "Feature"], ["chore", "Chore"], ["defect", "Defect"]];
  const segb = (act, v, label, on, k) => '<button type="button" class="segb" data-act="' + act + '" data-v="' + v + '" data-k="' + k + '" aria-pressed="' + (on ? "true" : "false") + '">' + label + "</button>";
  const band = b => (b === -1 ? "Landed" : b === 0 ? "In flight" : b === 1 ? "Workable now" : "After " + (b - 1) + " step" + (b - 1 === 1 ? "" : "s"));
  const lensFig = it => {
    const a = it.activeMin, o = it.ownerMin, q = it.queueMin;
    if (ui.lens === "cost") return '<span class="ws-fig">' + $w.wsUsd(it.listUsd) + " list</span>";
    if (ui.lens === "rework") { const rw = it.rwReviewMin + it.rwSendbackMin + it.rwDefectMin; return '<span class="ws-fig">' + (a ? Math.round((rw / a) * 100) : 0) + "% rework</span>"; }
    if (it.waitingNow === "owner") return '<span class="ws-fig o">on you ' + $w.wsMin(o) + "</span>";
    if (it.waitingNow === "stale") return '<span class="ws-fig d">quiet ' + $w.wsMin(q) + "</span>";
    if (it.waitingNow === "active") return '<span class="ws-fig a">running · ' + $w.wsMin(a) + "</span>";
    if (it.state === "done") return '<span class="ws-fig q">' + $w.wsMin(a + o + q) + " start to land</span>";
    return '<span class="ws-fig q">queued ' + $w.wsMin(q) + "</span>";
  };
  function layout(plan) {
    let maxBand = 2;
    for (const b of plan.band.values()) if (b > maxBand) maxBand = b;
    const bands = [-1, 0];
    for (let b = 1; b <= maxBand; b++) bands.push(b);
    const colX = new Map(bands.map((b, i) => [b, C.BANK + 18 + i * (C.COL + C.GAP)]));
    const lanes = [], units = [], rect = new Map();
    let y = C.TOP;
    for (const t of s.tributaries) {
      const by = new Map(bands.map(b => [b, []]));
      for (const u of plan.units.values()) if (u.trib === t.id && u.members.some(m => ui.types[m.type])) by.get(plan.band.get(u.id)).push(u);
      let h = C.LANE;
      for (const list of by.values()) {
        list.sort((a, b) => (a.isRaft !== b.isRaft ? (a.isRaft ? -1 : 1) : Math.max(...b.members.map(m => plan.unblocks.get(m.id) || 0)) - Math.max(...a.members.map(m => plan.unblocks.get(m.id) || 0)) || a.id.localeCompare(b.id)));
        let ch = 24;
        for (const u of list) ch += (u.isRaft ? C.HEAD + C.PAD + u.members.length * C.CH + (u.members.length - 1) * C.SLOT + 14 : C.CH + 12);
        h = Math.max(h, ch);
      }
      for (const [b, list] of by) {
        let yy = y + 16;
        const x = colX.get(b);
        for (const u of list) {
          if (u.isRaft) {
            const hh = C.HEAD + C.PAD + u.members.length * C.CH + (u.members.length - 1) * C.SLOT;
            units.push({ u, x: x - 2, y: yy, w: C.CW + 20, h: hh, b });
            u.members.forEach((m, i) => rect.set(m.id, { x: x + 8, y: yy + C.HEAD + 8 + i * (C.CH + C.SLOT), w: C.CW, h: C.CH, raft: u.id, i, b }));
            yy += hh + 14;
          } else {
            units.push({ u, x: x + 6, y: yy, w: C.CW, h: C.CH, b });
            rect.set(u.id, { x: x + 6, y: yy, w: C.CW, h: C.CH, raft: null, i: 0, b });
            yy += C.CH + 12;
          }
        }
      }
      lanes.push({ t, y, h });
      y += h + 22;
    }
    return { bands, colX, lanes, units, rect, W: colX.get(maxBand) + C.COL + 80, H: Math.max(y + 40, 600) };
  }
  /* every focus (a ticket or a raft) whose chain holds a node or an edge: the hover rules and the lit classes read the same sets */
  function chains(plan) {
    const nodeIn = new Map(), up = new Map(), down = new Map(), add = (m, k, v) => { if (!m.has(k)) m.set(k, []); m.get(k).push(v); };
    const foci = s.issues.map(i => i.id).concat(s.rafts.map(r => r.id));
    for (const f of foci) {
      const c = $w.wsChain(s, plan, f);
      if (!c) continue;
      for (const id of c.seed) add(nodeIn, id, f);
      for (const id of c.up) add(nodeIn, id, f);
      for (const id of c.down) add(nodeIn, id, f);
      for (const r of c.rafts) add(nodeIn, r, f);
      if (c.raft) add(nodeIn, c.raft, f);
      for (const e of c.upE) add(up, e, f);
      for (const e of c.downE) add(down, e, f);
    }
    return { nodeIn, up, down, foci };
  }
  function litOf(plan) {
    if (!ui.sel) return null;
    if (ui.sel.indexOf("trib:") === 0) return { trib: ui.sel.slice(5) };
    return $w.wsChain(s, plan, ui.sel);
  }
  function nodeClass(id, lit) {
    if (!lit || lit.trib) return "";
    if (lit.seed.has(id) || lit.raft === id) return "";
    if (lit.up.has(id)) return " lit-up";
    if (lit.down.has(id)) return " lit-down";
    if (lit.rafts.has(id)) return "";
    return " dim";
  }
  function card(it, r, plan, ch, lit, step) {
    const open = it.state !== "done" && it.state !== "active", rafted = !!r.raft;
    const cls = "ws-card " + it.type + (it.state === "done" ? " done" : "") + (ui.sel === it.id ? " sel" : "") + (ui.picked.includes(it.id) ? " picked" : "") + nodeClass(it.id, lit);
    const unb = plan.unblocks.get(it.id) || 0;
    return '<div class="' + cls + '" data-node="' + esc(it.id) + '" data-hv="' + esc(it.id) + '" data-in="' + esc((ch.nodeIn.get(it.id) || []).join(" ")) + '" data-deps="' + esc(it.deps.join(" ")) + '" data-type="' + it.type + '" data-trib="' + esc(it.trib) + '" data-band="' + r.b + '" data-act="pick" data-id="' + esc(it.id) + '" data-k="ws-card-' + esc(it.id) + '" role="button" tabindex="0"' +
      (open && !rafted ? ' draggable="true" data-drag="' + esc(it.id) + '" data-drop="' + esc(it.id) + '"' : "") +
      ' style="left:' + (rafted ? r.x - step.x : r.x) + "px;top:" + (rafted ? r.y - step.y : r.y) + "px;width:" + r.w + "px;height:" + r.h + 'px" aria-label="' + esc(it.type + " " + it.id + ": " + it.title + ", " + it.state) + '">' +
      '<span class="ws-top"><span class="ws-id"><span class="ws-glyph" aria-hidden="true">' + $w.wsGlyph(it.type) + "</span>" + esc(it.id) + (rafted ? ' <span class="ws-step">#' + (r.i + 1) + "</span>" : "") + (unb ? ' <span class="ws-unb" title="unblocks ' + unb + '">→' + unb + "</span>" : "") + "</span>" +
      '<span class="ws-st ' + esc(it.state) + '">' + esc(it.state) + '</span><span class="ws-risk ' + esc(it.risk) + '" title="risk ' + esc(it.risk) + '">' + esc(it.risk[0].toUpperCase()) + "</span></span>" +
      '<span class="ws-title">' + esc(it.title) + "</span>" +
      '<span class="ws-foot">' + lensFig(it) + $w.wsBar(it.activeMin, it.ownerMin, it.queueMin) + "</span></div>";
  }
  function edgesSvg(plan, L, ch, lit) {
    const anchor = (id, side) => { const r = L.rect.get(id); return r ? { x: side === "r" ? r.x + r.w : r.x, y: r.y + r.h / 2, r } : null; };
    let out = "";
    for (const it of s.issues) {
      if (!ui.types[it.type]) continue;
      for (const d of it.deps) {
        const dep = plan.by.get(d);
        if (!dep || !ui.types[dep.type]) continue;
        const ra = plan.rOf.get(d), rb = plan.rOf.get(it.id);
        if (ra && rb && ra.id === rb.id) continue;
        const p1 = anchor(d, "r"), p2 = anchor(it.id, "l");
        if (!p1 || !p2) continue;
        const key = d + ">" + it.id, cross = dep.trib !== it.trib, back = p2.x < p1.x + 20;
        let path;
        if (back) {
          const S = p1.r, T = p2.r, dn = T.y + T.h / 2 >= S.y + S.h / 2, sx = S.x + S.w / 2, tx = T.x + T.w / 2, sy = dn ? S.y + S.h : S.y, ty = dn ? T.y : T.y + T.h;
          if (Math.abs(ty - sy) < 30) path = "M " + sx + " " + S.y + " C " + sx + " " + (S.y - 46) + ", " + tx + " " + (T.y - 46) + ", " + tx + " " + T.y;
          else { const k = Math.max(40, Math.abs(ty - sy) * 0.45) * (dn ? 1 : -1); path = "M " + sx + " " + sy + " C " + sx + " " + (sy + k) + ", " + tx + " " + (ty - k) + ", " + tx + " " + ty; }
        } else {
          const dx = Math.max(28, Math.min(130, Math.abs(p2.x - p1.x) * 0.5));
          path = "M " + p1.x + " " + p1.y + " C " + (p1.x + dx) + " " + p1.y + ", " + (p2.x - dx) + " " + p2.y + ", " + p2.x + " " + p2.y;
        }
        let hi = "";
        if (lit && lit.trib) hi = it.trib === lit.trib && dep.trib !== lit.trib ? "hi-up" : dep.trib === lit.trib && it.trib !== lit.trib ? "hi-down" : "dim";
        else if (lit) hi = lit.upE.has(key) ? "hi-up" : lit.downE.has(key) ? "hi-down" : "dim";
        const atRest = ui.lines === "all" || (ui.lines === "key" && cross);
        const hide = !atRest && hi !== "hi-up" && hi !== "hi-down";
        out += '<path class="ws-edge' + (cross ? " cross" : "") + (back ? " back" : "") + (hi ? " " + hi : "") + (hide ? " hide" : "") + '" data-edge="' + esc(key) + '" data-from="' + esc(d) + '" data-to="' + esc(it.id) + '" data-up="' + esc((ch.up.get(key) || []).join(" ")) + '" data-down="' + esc((ch.down.get(key) || []).join(" ")) + '" d="' + path + '"/>';
      }
    }
    return '<svg class="ws-edges" width="' + L.W + '" height="' + L.H + '" viewBox="0 0 ' + L.W + " " + L.H + '" aria-hidden="true">' + out + "</svg>";
  }
  /* the hover rules: hovering a ticket or a raft's header lights its chain and dims the rest, as a click does */
  const hoverCss = ch => ch.foci.map(f => {
    const h = '.ws-canvas:has([data-hv="' + f + '"]:hover) ';
    return h + '[data-node]:not([data-in~="' + f + '"]){border-style:dashed;border-color:var(--line-ui);background:var(--surface-2)}' +
      h + '.ws-edge:not([data-up~="' + f + '"]):not([data-down~="' + f + '"]){stroke:var(--line-ui);stroke-width:1px}' +
      h + '.ws-edge[data-up~="' + f + '"]{visibility:visible;stroke:var(--edge-up);stroke-width:2.6px}' +
      h + '.ws-edge[data-down~="' + f + '"]{visibility:visible;stroke:var(--edge-down);stroke-width:2.6px}';
  }).join("\n");
  function river(t, lane) {
    const R = $w.wsRoll(s, t), open = s.issues.filter(i => i.trib === t.id && i.state !== "done"), n = ty => open.filter(i => i.type === ty).length;
    const head = ui.lens === "cost"
      ? '<span><strong>' + $w.wsUsd(R.usd) + "</strong> list</span><span>$" + R.perKL.toFixed(2) + "/kL</span><span>" + R.cache + "% cached</span>"
      : ui.lens === "rework"
        ? '<span class="' + (R.rework > 20 ? "bad" : "good") + '"><strong>' + R.rework + "%</strong> rework</span><span>target 20%</span><span>" + R.first + "% 1st round</span><span>" + R.kept + "% guesses kept</span>"
        : '<span><strong>' + R.flow + "%</strong> flow</span>" + (R.waiting ? '<span class="warn"><strong>' + R.waiting + "</strong> waiting on you</span>" : "<span>nothing waits on you</span>");
    return '<div class="ws-river' + (ui.sel === "trib:" + t.id ? " sel" : "") + '" data-trib="' + esc(t.id) + '" data-act="pick" data-id="trib:' + esc(t.id) + '" data-k="ws-trib-' + esc(t.id) + '" role="button" tabindex="0" style="left:14px;top:' + (lane.y + 8) + 'px">' +
      "<h3>" + esc(t.title) + '</h3><p class="ws-slug mono">' + esc(t.id) + " · " + esc(t.project) + "</p>" +
      '<p class="ws-pills">' + (n("feature") ? '<span class="ws-pill feature">◆' + n("feature") + "</span>" : "") + (n("chore") ? '<span class="ws-pill chore">⬡' + n("chore") + "</span>" : "") + (n("defect") ? '<span class="ws-pill defect">▲' + n("defect") + "</span>" : "") + "</p>" +
      '<p class="ws-head" data-lens="' + ui.lens + '">' + head + "</p>" +
      '<p class="ws-times"><span class="a">active ' + $w.wsMin(R.act) + '</span> <span class="o">on you ' + $w.wsMin(R.own) + '</span> <span class="q">queued ' + $w.wsMin(R.que) + "</span></p>" + $w.wsBar(R.act, R.own, R.que) +
      '<p class="ws-week">7d throughput: <strong>' + R.landed7 + " landed</strong></p></div>";
  }
  function inspector(plan) {
    const id = ui.sel, link = (h, t) => '<a class="tl-a" href="' + h + '">' + esc(t) + "</a>";
    if (!id) return '<h2>Inspector</h2><p class="ws-muted">Pick a river, a raft or a ticket to see its times, its chain and its rafting controls. Shift-click open tickets to pick several; drag a card onto another card or onto a raft to bundle them.</p>';
    if (id.indexOf("trib:") === 0) {
      const t = s.tributaries.find(x => x.id === id.slice(5)), R = $w.wsRoll(s, t);
      const row = (k, v) => "<dt>" + k + "</dt><dd>" + v + "</dd>";
      return '<p class="ws-kick mono">TRIBUTARY</p><h2>' + esc(t.title) + "</h2><dl class=\"ws-dl\">" + row("Active", $w.wsMin(R.act)) + row("Waiting on you", $w.wsMin(R.own)) + row("Queued", $w.wsMin(R.que)) + row("Flow efficiency", R.flow + "%") + row("List cost", $w.wsUsd(R.usd)) + row("Cost per 1k lines", "$" + R.perKL.toFixed(2)) + row("Cache hit", R.cache + "%") + row("Rework (target 20%)", R.rework + "%") + row("First-round findings", R.first + "%") + row("Guesses kept", R.kept + "%") + row("Landed in 7 days", String(R.landed7)) + row("Open tickets", String(R.open)) + "</dl>" + $w.wsBar(R.act, R.own, R.que);
    }
    const raft = s.rafts.find(r => r.id === id);
    if (raft) {
      const ms = $w.wsLayers(s, raft), still = raft.state === "active";
      return '<p class="ws-kick mono">RAFT · ' + esc(raft.stage) + "</p><h2>" + esc(raft.id + " " + raft.title) + "</h2><p>" + link("#/raftlist/" + raft.id, "Read the raft") + "</p><h3>Members in layer order</h3><ol class=\"ws-list\">" +
        ms.map(m => "<li>" + link("#/designs/" + m.id, m.id) + " " + esc(m.title) + (still ? "" : ' <button type="button" class="btn sm" data-act="unfold" data-raft="' + esc(raft.id) + '" data-id="' + esc(m.id) + '" data-k="ws-unfold-' + esc(m.id) + '">Unfold</button>') + "</li>").join("") + "</ol>" +
        (still ? '<p class="ws-muted">An active raft is stopped before it is changed (./zn stop ' + esc(raft.id) + ").</p>" : '<button type="button" class="btn" data-act="unbundle" data-raft="' + esc(raft.id) + '" data-k="ws-unbundle">Unbundle all members</button>');
    }
    const it = plan.by.get(id);
    if (!it) return "<h2>Inspector</h2><p>There is no " + esc(id) + " in this mockup.</p>";
    const holder = plan.rOf.get(it.id), kids = (plan.kids.get(it.id) || []).map(k => plan.by.get(k)).filter(Boolean);
    return '<p class="ws-kick mono">' + $w.wsGlyph(it.type) + " " + esc(it.type.toUpperCase() + " · " + it.id) + "</p><h2>" + esc(it.title) + '</h2><p class="ws-chips"><span class="ws-st ' + esc(it.state) + '">' + esc(it.state) + "</span> " + esc(it.project + " · " + it.trib + " · risk " + it.risk) + "</p>" +
      '<p class="ws-times"><span class="a">active ' + $w.wsMin(it.activeMin) + '</span> <span class="o">on you ' + $w.wsMin(it.ownerMin) + '</span> <span class="q">queued ' + $w.wsMin(it.queueMin) + "</span></p>" + $w.wsBar(it.activeMin, it.ownerMin, it.queueMin) +
      "<p>" + link("#/designs/" + it.id, "Read the whole ticket") + "</p>" +
      (holder ? "<p>In " + link("#/raftlist/" + holder.id, holder.id) + (holder.state === "active" ? "" : ' <button type="button" class="btn sm" data-act="unfold" data-raft="' + esc(holder.id) + '" data-id="' + esc(it.id) + '" data-k="ws-unfold-' + esc(it.id) + '">Unfold from ' + esc(holder.id) + "</button>") + "</p>" : "") +
      "<h3>Waits on (" + it.deps.length + ")</h3><ul class=\"ws-list\">" + it.deps.map(d => "<li>" + link("#/designs/" + d, d) + " " + esc((plan.by.get(d) || {}).title || "") + "</li>").join("") + "</ul>" +
      "<h3>Unblocks (" + kids.length + ")</h3><ul class=\"ws-list\">" + kids.map(k => "<li>" + link("#/designs/" + k.id, k.id) + " " + esc(k.title) + "</li>").join("") + "</ul>";
  }
  function render() {
    const plan = $w.wsPlan(s), L = layout(plan), ch = chains(plan), lit = litOf(plan), z = ui.zoom;
    const count = ty => s.issues.filter(i => i.type === ty && i.state !== "done").length;
    let nodes = "";
    for (const { u, x, y, w, h } of L.units) {
      if (!u.isRaft) { nodes += card(u.issue, L.rect.get(u.id), plan, ch, lit, null); continue; }
      const r = u.raft, a = u.members.reduce((n, m) => n + m.activeMin, 0), o = u.members.reduce((n, m) => n + m.ownerMin, 0), q = u.members.reduce((n, m) => n + m.queueMin, 0);
      const fig = ui.lens === "cost" ? $w.wsUsd(u.members.reduce((n, m) => n + m.listUsd, 0)) + " list" : ui.lens === "rework" ? (a ? Math.round((u.members.reduce((n, m) => n + m.rwReviewMin + m.rwSendbackMin + m.rwDefectMin, 0) / a) * 100) : 0) + "% rework" : r.stage === "staged" ? "on you " + $w.wsMin(o) : $w.wsMin(a) + " active";
      nodes += '<div class="ws-hull' + (u.active ? " active" : "") + (ui.sel === r.id ? " sel" : "") + nodeClass(r.id, lit) + '" data-node="' + esc(r.id) + '" data-in="' + esc((ch.nodeIn.get(r.id) || []).join(" ")) + '" data-trib="' + esc(r.trib) + '" data-band="' + plan.band.get(r.id) + '" data-drop="' + esc(r.id) + '" style="left:' + x + "px;top:" + y + "px;width:" + w + "px;height:" + h + 'px">' +
        '<div class="ws-rhead" data-hv="' + esc(r.id) + '" data-act="pick" data-id="' + esc(r.id) + '" data-k="ws-raft-' + esc(r.id) + '" role="button" tabindex="0"><span class="ws-rid">' + esc(r.id) + " (" + u.members.length + ')</span><span class="ws-stage ' + esc(r.stage) + '">' + esc(r.stage) + '</span><span class="ws-fig">' + fig + "</span>" + $w.wsBar(a, o, q) + "</div>" +
        u.members.map((m, i) => (i ? '<span class="ws-layer" style="top:' + (C.HEAD + 8 + i * (C.CH + C.SLOT) - C.SLOT + 2) + 'px">↓ layer ' + (i + 1) + " builds on " + esc(u.members[i - 1].id) + "</span>" : "") + card(m, L.rect.get(m.id), plan, ch, lit, { x, y })).join("") + "</div>";
    }
    const rivers = L.lanes.map(l => {
      const xs = L.W - 36, xe = L.colX.get(-1) + 8, m1 = xe + (xs - xe) * 0.33, m2 = xe + (xs - xe) * 0.68;
      return '<path class="ws-lane" d="M ' + xs + " " + (l.y + 4) + " C " + m2 + " " + (l.y - 12) + ", " + m1 + " " + (l.y + 12) + ", " + xe + " " + (l.y + 2) + " L " + xe + " " + (l.y + l.h - 2) + " C " + m1 + " " + (l.y + l.h + 12) + ", " + m2 + " " + (l.y + l.h - 12) + ", " + xs + " " + (l.y + l.h - 4) + ' Z"/>';
    }).join("");
    const heads = L.bands.map(b => { let n = 0; for (const u of plan.units.values()) if (plan.band.get(u.id) === b && u.members.some(m => ui.types[m.type])) n += u.members.length; return '<div class="ws-band' + (b === 1 ? " now" : "") + '" data-band="' + b + '" style="left:' + L.colX.get(b) + "px;width:" + (C.CW + 16) + 'px"><span>' + band(b) + '</span><span class="mono">' + n + "</span></div>"; }).join("");
    const rule = ui.picked.length > 1 ? $w.wsBundleRule(s, ui.picked) : ui.picked.length ? "pick at least two tickets" : null;
    return '<header class="pg-h"><div class="pg-t"><h1>Flow</h1><p>The watershed: one river per tributary, its tickets and rafts in plan order from Landed to After N steps, and the lines between them.</p></div></header>' +
      '<div class="ws-bar" role="toolbar" aria-label="Flow controls">' +
      TYPES.map(([t, l]) => '<button type="button" class="ws-chip ' + t + '" data-act="type" data-v="' + t + '" data-k="ws-type-' + t + '" aria-pressed="' + (ui.types[t] ? "true" : "false") + '"><span class="ws-glyph" aria-hidden="true">' + $w.wsGlyph(t) + "</span>" + l + ' <span class="mono">' + count(t) + "</span></button>").join("") +
      '<span class="lbl-s">Show</span><span class="seg">' + segb("lens", "time", "Time", ui.lens === "time", "ws-lens-time") + segb("lens", "cost", "Cost", ui.lens === "cost", "ws-lens-cost") + segb("lens", "rework", "Rework", ui.lens === "rework", "ws-lens-rework") + "</span>" +
      '<span class="seg">' + segb("lines", "key", "Key lines", ui.lines === "key", "ws-lines-key") + segb("lines", "all", "All lines", ui.lines === "all", "ws-lines-all") + segb("lines", "hover", "On hover", ui.lines === "hover", "ws-lines-hover") + "</span>" +
      '<span class="seg">' + segb("zoom", "out", "−", false, "ws-zoom-out") + segb("zoom", "fit", Math.round(z * 100) + "%", false, "ws-zoom-fit") + segb("zoom", "in", "+", false, "ws-zoom-in") + "</span></div>" +
      '<div class="ws-wrap"><div class="ws-scroll"><div class="ws-size" style="width:' + Math.round(L.W * z) + "px;height:" + Math.round(L.H * z) + 'px"><div class="ws-canvas" data-zoom="' + z.toFixed(1) + '" style="width:' + L.W + "px;height:" + L.H + "px;transform:scale(" + z.toFixed(1) + ')">' +
      '<svg class="ws-rivers" width="' + L.W + '" height="' + L.H + '" aria-hidden="true">' + rivers + "</svg>" + heads +
      L.lanes.map(l => river(l.t, l)).join("") + nodes + edgesSvg(plan, L, ch, lit) + "<style>" + hoverCss(ch) + "</style></div></div></div>" +
      '<aside class="ws-insp" aria-label="Inspector">' + inspector(plan) + "</aside></div>" +
      (ui.picked.length ? '<div class="ws-float" role="status"><span>' + ui.picked.length + " picked: " + esc(ui.picked.join(", ")) + "</span>" + '<button type="button" class="btn primary sm" data-act="bundle" data-k="ws-bundle"' + (rule ? " disabled" : "") + ">Bundle into a new raft</button>" + (rule ? '<span class="ws-muted">' + esc(rule) + "</span>" : "") + '<button type="button" class="btn sm" data-act="clear" data-k="ws-clear">Clear</button></div>' : "");
  }
  const rafted = (d, toast) => { $w.wsApply(s, d); return { toast, tell: [{ name: "rafted", data: d }] }; };
  function bundle(ids) {
    const why = ids.length < 2 ? "pick at least two tickets" : $w.wsBundleRule(s, ids);
    if (why) return { toast: "Not bundled: " + why + "." };
    const by = $w.wsById(s), id = "R0" + s.next, first = by.get(ids[0]);
    ui.picked = []; ui.sel = id;
    return rafted({ op: "new", raft: id, ids: ids.join(" "), trib: first.trib, title: first.title + (ids.length > 1 ? " and " + (ids.length - 1) + " more" : "") }, "Bundled " + ids.join(", ") + " into " + id + " (./zn new raft " + ids.join(" ") + ")");
  }
  function act(name, d) {
    if (name === "type") { ui.types[d.v] = !ui.types[d.v]; return null; }
    if (name === "lens" && ["time", "cost", "rework"].includes(d.v)) { ui.lens = d.v; return null; }
    if (name === "lines" && ["key", "all", "hover"].includes(d.v)) { ui.lines = d.v; return null; }
    if (name === "zoom") { ui.zoom = d.v === "fit" ? 1 : Math.min(1.5, Math.max(0.5, Math.round((ui.zoom + (d.v === "in" ? 0.1 : -0.1)) * 10) / 10)); return null; }
    if (name === "pick") {
      const it = s.issues.find(i => i.id === d.id);
      if (d.shift === "true" && it && it.state !== "done" && it.state !== "active" && !$w.wsRaftOf(s).has(it.id)) { ui.picked = ui.picked.includes(it.id) ? ui.picked.filter(x => x !== it.id) : ui.picked.concat([it.id]); ui.sel = it.id; return null; }
      ui.picked = []; ui.sel = d.id; return null;
    }
    if (name === "clear") { ui.picked = []; return null; }
    if (name === "bundle") return bundle(ui.picked.slice());
    if (name === "drop" && d.from && d.to && d.from !== d.to) {
      const r = s.rafts.find(x => x.id === d.to);
      if (!r) return bundle([d.to, d.from]);
      if (r.state === "active") return { toast: "Not folded: " + r.id + " is active; stop it first." };
      const why = $w.wsBundleRule(s, r.members.concat([d.from]).filter((x, i, a) => a.indexOf(x) === i));
      if (why) return { toast: "Not folded: " + why + "." };
      ui.sel = r.id;
      return rafted({ op: "fold", raft: r.id, ids: d.from }, "Folded " + d.from + " into " + r.id + " (./zn fold " + r.id + " " + d.from + ")");
    }
    if (name === "unfold" && s.rafts.some(r => r.id === d.raft && r.state !== "active" && r.members.includes(d.id))) { ui.sel = d.id; return rafted({ op: "unfold", raft: d.raft, ids: d.id }, "Unfolded " + d.id + " from " + d.raft + " (./zn unfold " + d.raft + " " + d.id + ")"); }
    if (name === "unbundle" && s.rafts.some(r => r.id === d.raft && r.state !== "active")) { const ms = s.rafts.find(r => r.id === d.raft).members.join(" "); ui.sel = null; return rafted({ op: "unbundle", raft: d.raft, ids: ms }, "Unbundled " + d.raft + ": " + ms + " are unrafted cards again"); }
    return null;
  }
  return { render, act };
});
//// designs
MOCK.block("designs", () => {
  /* f0579: the Designs list: every ticket of the mock plan; a row opens the item reader at #/designs/<id> */
  const $w = world();
  const s = $w.wsState;
  function render() {
    const rOf = $w.wsRaftOf(s), rows = s.issues.slice().sort((a, b) => a.id.localeCompare(b.id));
    return '<header class="pg-h"><div class="pg-t"><h1>Designs</h1><p>Every ticket of the plan, with its state and its raft. A row opens the whole ticket in the item reader.</p></div></header>' +
      '<p class="tk-count" role="status">' + rows.length + ' tickets</p><div class="tkw"><table class="tk dl-table"><thead><tr><th scope="col">Ticket</th><th scope="col">Type</th><th scope="col">Title</th><th scope="col">Tributary</th><th scope="col">State</th><th scope="col">Raft</th><th scope="col">Risk</th><th scope="col" class="c-num">Size</th></tr></thead><tbody>' +
      rows.map(it => { const r = rOf.get(it.id); return '<tr data-row="' + esc(it.id) + '"><td class="c-id"><a class="tl-a" href="#/designs/' + esc(it.id) + '">' + esc(it.id) + '</a></td><td><span class="ws-type ' + it.type + '"><span aria-hidden="true">' + $w.wsGlyph(it.type) + "</span> " + it.type + "</span></td><td>" + esc(it.title) + "</td><td>" + esc(it.trib) + '</td><td><span class="ws-st ' + esc(it.state) + '">' + esc(it.state) + "</span></td><td>" + (r ? '<a class="tl-a" href="#/raftlist/' + esc(r.id) + '">' + esc(r.id) + "</a>" : "unrafted") + "</td><td>" + esc(it.risk) + '</td><td class="c-num">' + it.size + "</td></tr>"; }).join("") +
      "</tbody></table></div>";
  }
  return { render, hear: (name, d) => name === "rafted" && $w.wsApply(s, d) };
});
//// raftlist
MOCK.block("raftlist", () => {
  /* f0579: the Rafts list: every raft of the mock plan, its members in layer order; a row opens the raft in the item reader */
  const $w = world();
  const s = $w.wsState;
  function render() {
    const by = $w.wsById(s);
    return '<header class="pg-h"><div class="pg-t"><h1>Rafts</h1><p>Every raft of the plan: the tickets it delivers together, in layer order. A row opens the raft in the item reader.</p></div></header>' +
      '<p class="tk-count" role="status">' + s.rafts.length + ' rafts</p><div class="tkw"><table class="tk dl-table"><thead><tr><th scope="col">Raft</th><th scope="col">Title</th><th scope="col">Tributary</th><th scope="col">State</th><th scope="col">Members in layer order</th><th scope="col">Time</th></tr></thead><tbody>' +
      s.rafts.map(r => { const ms = $w.wsLayers(s, r), sum = k => ms.reduce((n, m) => n + m[k], 0); return '<tr data-row="' + esc(r.id) + '"><td class="c-id"><a class="tl-a" href="#/raftlist/' + esc(r.id) + '">' + esc(r.id) + "</a></td><td>" + esc(r.title) + "</td><td>" + esc(r.trib) + '</td><td><span class="ws-stage ' + esc(r.stage) + '">' + esc(r.state + " · " + r.stage) + '</span></td><td><ol class="dl-members">' + ms.map(m => '<li><a class="tl-a" href="#/designs/' + esc(m.id) + '">' + esc(m.id) + "</a> " + esc((by.get(m.id) || {}).title || "") + "</li>").join("") + "</ol></td><td>" + $w.wsBar(sum("activeMin"), sum("ownerMin"), sum("queueMin")) + "</td></tr>"; }).join("") +
      "</tbody></table></div>";
  }
  return { render, hear: (name, d) => name === "rafted" && $w.wsApply(s, d) };
});
//// reader
MOCK.block("reader", () => {
  /* f0579: the item reader: a mock ticket's whole document (no section is cut short) or a mock raft's document and its
     members in layer order */
  const $w = world();
  const s = $w.wsState;
  function render(ctx) {
    const id = ctx.route.id || "", doc = $w.wsDoc(s, id), back = ctx.route.view === "raftlist" ? ["#/raftlist", "Rafts"] : ["#/designs", "Designs"];
    const crumbs = '<nav class="crumbs" aria-label="Breadcrumb"><a class="tl-a" href="' + back[0] + '">' + back[1] + '</a><span class="sep">/</span><span class="mono">' + esc(id) + "</span></nav>";
    if (!doc) return '<header class="pg-h"><div class="pg-t">' + crumbs + "<h1>Not found</h1><p>There is no ticket or raft " + esc(id) + ' in this mockup.</p><p><a class="tl-a" href="' + back[0] + '">Back to ' + back[1] + "</a></p></div></header>";
    const by = $w.wsById(s);
    return '<header class="pg-h"><div class="pg-t wide">' + crumbs + '<h1><span class="mono">' + esc(id) + "</span> " + esc(doc.title) + "</h1><p>" + (doc.kind === "raft" ? "A raft: its document and its tickets in layer order." : "The whole ticket: every section, guess, review, rework note and provenance row, in full.") + "</p></div></header>" +
      '<article class="rd-doc" data-doc="' + esc(id) + '">' + doc.sections.map(x => '<section class="rd-sec" data-sec="' + esc(x.h) + '"><h2>' + esc(x.h) + '</h2><div class="rd-body">' + esc(x.body) + "</div></section>").join("") +
      (doc.kind === "raft" ? '<section class="rd-sec" data-sec="Members"><h2>Members in layer order</h2><ol class="rd-members">' + doc.members.map(m => { const it = by.get(m); return '<li data-member="' + esc(m) + '"><a class="tl-a" href="#/designs/' + esc(m) + '">' + esc(m) + '</a> <span class="ws-type ' + it.type + '">' + $w.wsGlyph(it.type) + " " + it.type + "</span> " + esc(it.title) + ' <span class="ws-st ' + esc(it.state) + '">' + esc(it.state) + "</span></li>"; }).join("") + "</ol></section>" : "") + "</article>";
  }
  return { render, hear: (name, d) => name === "rafted" && $w.wsApply(s, d) };
});
//// ideas
MOCK.block("ideas", () => {
  /* f0579: the Ideas workspace of f0563 as a mock: ideas across projects with a filter bar, a detail pane and the New idea,
     Edit idea and Re-challenge dialogs. Its made-up ideas live in this block only. */
  const I8 = (id, type, title, project, trib, state, worker, problem, solution, nonGoals, open, reviews) => ({ id, type, title, project, trib, state, worker, problem, solution, nonGoals, open, reviews });
  const ideas = [
    I8("f0590", "feature", "Ideas carry a sketch the owner drew", "z-nile", "approval-and-escalation", "queued", "claude-66554@M5-Max", "The owner explains a layout in words because an idea cannot hold a picture.", "- An idea accepts one sketch and shows it beside its text.", "- No image editing in the app.", [], []),
    I8("f0591", "feature", "Ghost house door animation", "pickman", "game-feel", "queued", null, "Ghosts leave the house through a wall, which reads as a glitch.", "- The house door opens and closes as a ghost leaves.", "- No new ghost behaviour.", [], []),
    I8("c0592", "chore", "Split the stats facts writer", "z-nile", "board-and-provenance", "unchallenged", "grok-4·4410@M5-Max", "One writer builds three stats files, so a slow one delays the others.", "- One writer per stats file.", "- No change to the files' shapes.", [], []),
    I8("d0593", "defect", "Snake speed-up skips a frame", "snake", "game-feel", "needs-ruling", null, "When the snake speeds up the tail jumps one cell.", "- The tail moves one cell per step at every speed.", "- No change to the speed curve.", ["idea-review-001 F2: the Problem does not say which speeds show the jump. Answer: all speeds above 8 cells a second. Decision: is 8 cells a second the line?"], [["idea-review-001", "F1 (revise): the Solution names a fix, not an outcome. F2 (open): which speeds show the jump."], ["idea-refute-001", "F1: revised. F2: open for the owner."]]),
    I8("f0594", "feature", "Approve a whole tributary at once", "z-nile", "approval-and-escalation", "needs-ruling", null, "The owner approves twelve tickets of one tributary one at a time.", "- One control approves every ticket of a tributary whose guesses are ruled.", "- No approval without the guesses ruled.", ["idea-review-001 F1: approving a tributary also approves tickets the owner has not read. Answer: the control lists them first. Decision: is a list enough, or must each be opened?"], [["idea-review-001", "F1 (open): approving unread tickets. F2 (revise): the Non-goals do not fence send-backs."], ["idea-refute-001", "F1: open for the owner. F2: revised."]]),
    I8("f0595", "feature", "Worker page shows its last ten commands", "z-nile", "worker", "challenged", null, "The owner cannot see what a worker just ran without a terminal.", "- The worker page lists its last ten commands with their exit codes.", "- No command is run from the page.", [], [["idea-review-001", "F1 (revise): ten is a number without a reason. F2 (revise): exit codes need a legend."], ["idea-refute-001", "F1: revised: ten fits one screen. F2: revised."]]),
    I8("c0596", "chore", "Tributary names in one file", "z-nile", "unsorted", "challenged", null, "Tributary titles are typed in three places and drift.", "- One file holds every tributary's title.", "- No rename of a tributary.", [], [["idea-review-001", "F1 (revise): the three places are not named."], ["idea-refute-001", "F1: revised: tributaries.toml, the board and the app."]]),
    I8("f0597", "feature", "Asteroid splits leave dust", "asteroids", "game-feel", "challenged", null, "A split asteroid vanishes with no trace, so hits feel weak.", "- A split leaves a short dust cloud.", "- No new scoring.", [], [["idea-review-001", "F1 (disputed): the Problem is a feeling. Answer: disputed: the owner asked for it in playtest."], ["idea-refute-001", "F1: disputed: the owner's playtest note."]]),
    I8("f0598", "feature", "Rafts show their total cost", "z-nile", "board-and-provenance", "in-design", null, "A raft's cost is the sum of its tickets', which the owner adds by hand.", "- Each raft shows its list-price cost.", "- No budget limits.", [], [["idea-review-001", "F1 (revise): list price or paid price."], ["idea-refute-001", "F1: revised: list price, as stats show it."]]),
  ];
  const STATES = ["queued", "unchallenged", "needs-ruling", "challenged", "in-design"];
  const LABEL = { queued: "Queued", unchallenged: "Unchallenged", "needs-ruling": "Needs ruling", challenged: "Challenged", "in-design": "In design" };
  const flt = { project: "", tributary: "", type: "", state: "" };
  let next = 599;
  const uniq = k => Array.from(new Set(ideas.map(i => i[k]))).sort();
  const shown = () => ideas.filter(i => (!flt.project || i.project === flt.project) && (!flt.tributary || i.trib === flt.tributary) && (!flt.type || i.type === flt.type) && (!flt.state || i.state === flt.state));
  const select = (name, label, values, words) => '<label>' + label + '<select name="' + name + '" data-ideas-flt="' + name + '" data-k="ideas-flt-' + name + '"><option value="">All</option>' + values.map(v => '<option value="' + esc(v) + '"' + (flt[name] === v ? " selected" : "") + ">" + esc(words ? words[v] : v) + "</option>").join("") + "</select></label>";
  const editable = i => i.state !== "in-design";
  const field = (label, name, value, area) => '<label class="field">' + label + (area ? '<textarea name="' + name + '" rows="3" data-k="dlg-' + name + '">' + esc(value) + "</textarea>" : '<input type="text" name="' + name + '" value="' + esc(value) + '" data-k="dlg-' + name + '">') + "</label>";
  const dialog = (h, form, body, submit, err) => '<div class="modal" role="dialog" aria-modal="true" aria-labelledby="mt"><h2 id="mt">' + h + '</h2><form data-form="' + form + '">' + (err ? '<p class="ideas-err" role="alert">' + esc(err) + "</p>" : "") + body + '<div class="ideas-dlg-acts"><button type="button" class="btn" data-act="close" data-k="dlg-cancel">Cancel</button><button type="submit" class="btn primary" data-k="dlg-submit">' + submit + "</button></div></form></div>";
  const newDialog = (v, err) => dialog("New idea", "new", '<label class="field">Project<select name="project" data-k="dlg-project">' + uniq("project").map(p => '<option value="' + esc(p) + '"' + (v.project === p ? " selected" : "") + ">" + esc(p) + "</option>").join("") + '</select></label><label class="field">Kind<select name="kind" data-k="dlg-kind">' + ["feature", "chore", "defect"].map(k => '<option value="' + k + '"' + (v.kind === k ? " selected" : "") + ">" + k + "</option>").join("") + "</select></label>" + field("Tributary (optional)", "tributary", v.tributary || "") + field("Title", "title", v.title || "") + field("What you want, in your words", "desc", v.desc || "", true), "Queue the idea", err);
  const editDialog = (i, v, err) => dialog("Edit " + esc(i.id), "edit", field("Title", "title", v.title) + field("Problem", "problem", v.problem, true) + field("Solution", "solution", v.solution, true) + field("Non-goals", "nonGoals", v.nonGoals, true) + field("Scope decision note", "scope", v.scope || ""), "Save the idea", err);
  const challengeDialog = i => dialog("Re-challenge " + esc(i.id), "rechallenge", "<p>A worker runs idea-challenge on " + esc(i.id) + " again and lands its answers; findings it cannot answer come back to you.</p>", "Re-challenge");
  function render(ctx) {
    const list = shown(), id = ctx.route.id, sel = id ? ideas.find(i => i.id === id) : null;
    const card = i => '<li><a class="ideas-card' + (sel === i ? " is-sel" : "") + '" href="#/ideas/' + esc(i.id) + '" data-idea-sel="' + esc(i.id) + '"><span class="mono">' + esc(i.id) + '</span> <span class="ws-type ' + i.type + '">' + i.type + '</span> <span class="ideas-t">' + esc(i.title) + '</span><span class="ideas-chips"><span class="chip">' + esc(i.project) + '</span><span class="chip">' + esc(i.trib) + '</span><span class="idea-st idea-st-' + i.state + '">' + LABEL[i.state] + "</span>" + (i.worker ? '<span class="ideas-maturing">Maturing now · ' + esc(i.worker) + "</span>" : "") + "</span></a></li>";
    let detail;
    if (id && !sel) detail = "<h2>Not found</h2><p>There is no idea " + esc(id) + ' in this mockup.</p><p><a class="tl-a" href="#/ideas">Back to Ideas</a></p>';
    else if (!sel) detail = '<h2>Pick an idea</h2><p class="ws-muted">Its whole text, its open findings and its challenge history show here.</p>';
    else detail = '<p class="mono">' + esc(sel.id + " · " + sel.type + " · " + sel.project + " · " + sel.trib) + '</p><h2>' + esc(sel.title) + '</h2><p><span class="idea-st idea-st-' + sel.state + '">' + LABEL[sel.state] + "</span>" + (sel.worker ? ' <span class="ideas-maturing">Maturing now · ' + esc(sel.worker) + "</span>" : "") + "</p>" +
      '<div class="ideas-acts">' + (editable(sel) ? '<button type="button" class="btn sm" data-act="edit" data-id="' + esc(sel.id) + '" data-k="ideas-edit">Edit idea</button><button type="button" class="btn sm" data-act="rechallenge" data-id="' + esc(sel.id) + '" data-k="ideas-rechallenge">Re-challenge</button>' : '<p class="ws-muted">In design: the idea is no longer edited here.</p>') + "</div>" +
      '<section data-sec="Problem"><h3>Problem</h3><p class="rd-body">' + esc(sel.problem) + '</p></section><section data-sec="Solution"><h3>Solution</h3><p class="rd-body">' + esc(sel.solution) + '</p></section><section data-sec="Non-goals"><h3>Non-goals</h3><p class="rd-body">' + esc(sel.nonGoals) + "</p></section>" +
      '<section data-sec="Open findings"><h3>Open findings (' + sel.open.length + ")</h3>" + (sel.open.length ? '<p class="ws-muted">These wait for your ruling; no worker guesses them.</p><ul>' + sel.open.map(o => "<li>" + esc(o) + "</li>").join("") + "</ul>" : "<p>None open.</p>") + "</section>" +
      '<section data-sec="Review history"><h3>Review history</h3>' + (sel.reviews.length ? "<ul>" + sel.reviews.map(r => '<li><span class="mono">' + esc(r[0]) + "</span>: " + esc(r[1]) + "</li>").join("") + "</ul>" : "<p>Not challenged yet.</p>") + "</section>";
    return '<header class="pg-h"><div class="pg-t"><h1>Ideas</h1><p>Every idea across the registered projects, from queued to in design, with what a worker is maturing now.</p></div><button type="button" class="btn primary" data-act="new" data-k="ideas-new">New idea</button></header>' +
      '<div class="tk-bar ideas-bar">' + select("project", "Project", uniq("project")) + select("tributary", "Tributary", uniq("trib")) + select("type", "Type", ["feature", "chore", "defect"]) + select("state", "State", STATES, LABEL) + "</div>" +
      '<p class="tk-count" role="status">Showing ' + list.length + " of " + ideas.length + " ideas</p>" +
      '<div class="ideas-grid"><ul class="ideas-list">' + list.map(card).join("") + '</ul><section class="ideas-detail" aria-label="Idea">' + detail + "</section></div>";
  }
  function act(name, d, ctx) {
    const sel = ideas.find(i => i.id === (d.id || ctx.route.id));
    if (name === "input" && d.ideasFlt && Object.prototype.hasOwnProperty.call(flt, d.ideasFlt)) { flt[d.ideasFlt] = d.value; return null; }
    if (name === "new") return { modal: newDialog({ project: "z-nile", kind: "feature" }) };
    if (name === "edit" && sel && editable(sel)) return { modal: editDialog(sel, sel) };
    if (name === "rechallenge" && sel && editable(sel)) return { modal: challengeDialog(sel) };
    if (name === "close") return { close: true };
    if (name === "submit" && d.form === "new") {
      if (!String(d.title || "").trim()) return { modal: newDialog(d, "Give the idea a title.") };
      const id = (d.kind === "defect" ? "d" : d.kind === "chore" ? "c" : "f") + "0" + next++;
      ideas.unshift(I8(id, d.kind, d.title.trim(), d.project, d.tributary || "unsorted", "queued", null, d.desc || "", "", "", [], []));
      return { close: true, toast: "Queued " + id + ": a worker matures it next (POST /api/ideas)", route: "#/ideas/" + id };
    }
    if (name === "submit" && d.form === "edit" && sel) {
      const scope = ["title", "problem", "solution", "nonGoals"].some(k => String(d[k]) !== String(sel[k])), captured = sel.state !== "queued" && sel.state !== "unchallenged";
      if (scope && captured && !String(d.scope || "").trim()) return { modal: editDialog(sel, d, "Enter a scope decision note before saving scope changes to a captured idea.") };
      for (const k of ["title", "problem", "solution", "nonGoals"]) sel[k] = String(d[k]);
      return { close: true, toast: "Saved " + sel.id + (scope && captured ? " with your scope decision" : "") + " (POST /api/ideas/edit)" };
    }
    if (name === "submit" && d.form === "rechallenge" && sel) { sel.state = "queued"; return { close: true, toast: "Re-challenge queued for " + sel.id + " (POST /api/ideas/challenge)" }; }
    return null;
  }
  return { render, act };
});
