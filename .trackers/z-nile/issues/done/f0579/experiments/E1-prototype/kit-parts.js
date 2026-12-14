  wsSeed: $w => () => {
    /* f0579: the made-up plan the Flow, Designs, Rafts and item reader blocks share as code; each block's world builds its own
       copy. The tickets and rafts are f0565's watershed.html z-nile set, plus one lane that spans two projects. */
    const T = (id, title, project, weeklyDone, firstRoundShare) => ({ id, title, project, weeklyDone, firstRoundShare });
    const tributaries = [
      T("omarchy", "Omarchy · Go Engine", "z-nile", [2, 3, 4, 2, 5, 6, 4], 88),
      T("approval-and-escalation", "Approval & Escalation", "z-nile", [1, 2, 1, 3, 2, 4, 5], 84),
      T("delivery-and-landing", "Delivery & Landing", "z-nile", [1, 1, 2, 3, 2, 2, 3], 91),
      T("board-and-provenance", "Board, Rivers & Stats", "z-nile", [0, 1, 2, 1, 3, 2, 3], 86),
      T("worker", "Autonomous Workers", "z-nile", [2, 1, 2, 2, 1, 3, 2], 90),
      T("game-feel", "Game feel", "pickman, snake", [0, 1, 1, 0, 2, 1, 1], 93),
    ];
    const rows = [
      // id, type, title, tributary, state, risk, size, deps, active, owner, queue (minutes), waiting now, list $, cache %, rework review, send-back, defect (minutes), guesses, kept, project
      ["c0522", "chore", "Go wave B1 state-mutating cmds", "omarchy", "done", "risky", 5400, [], 118, 45, 90, "done", 14.8, 92, 14, 0, 6, 4, 4],
      ["d0573", "defect", "Fix c0520 legacy tracker literal", "omarchy", "done", "easy", 95, [], 16, 22, 18, "done", 1.45, 89, 0, 0, 16, 1, 1],
      ["f0483", "feature", "Owner setup UI & work --ui launcher", "approval-and-escalation", "done", "normal", 620, [], 54, 110, 60, "done", 6.2, 88, 8, 0, 0, 3, 3],
      ["f0465", "feature", "Structured ./zn rework stage send-backs", "approval-and-escalation", "done", "risky", 1100, [], 92, 75, 120, "done", 11.4, 91, 12, 9, 0, 5, 4],
      ["c0552", "chore", "Go wave B2 spend, who & provenance", "omarchy", "active", "risky", 4200, ["c0522"], 86, 140, 95, "active", 10.9, 93, 11, 0, 0, 3, 3],
      ["c0523", "chore", "Go wave C ready, stop, commit & done", "omarchy", "active", "risky", 7800, ["c0522"], 135, 195, 60, "owner", 18.6, 94, 19, 0, 0, 4, 4],
      ["c0553", "chore", "Go wave B3 sync, land, approve & livefacts", "omarchy", "approved", "risky", 6400, ["c0552"], 64, 50, 310, "queue", 7.4, 91, 9, 0, 0, 4, 4],
      ["c0554", "chore", "Go wave B4 renumber, compact & board", "omarchy", "approved", "risky", 6800, ["c0553"], 58, 40, 340, "queue", 6.8, 90, 6, 0, 0, 3, 3],
      ["c0555", "chore", "Go wave D1 work, idea, watch & hooks", "omarchy", "approved", "risky", 9200, ["c0523", "c0554"], 79, 65, 360, "queue", 9.5, 92, 10, 0, 0, 4, 4],
      ["c0556", "chore", "Go wave D2 native dispatch supervisor", "omarchy", "prepared", "risky", 4100, ["c0555", "d0537"], 48, 210, 180, "owner", 5.7, 89, 5, 0, 0, 3, 3],
      ["c0557", "chore", "Go wave D3 game-spec helper decouple", "omarchy", "approved", "risky", 1700, ["c0556"], 44, 35, 390, "queue", 5.1, 91, 6, 4, 0, 4, 3],
      ["c0524", "chore", "Go wave D4 final cutover (0 Engine Luau)", "omarchy", "approved", "risky", 2400, ["c0557"], 52, 30, 410, "queue", 6.1, 92, 4, 0, 0, 3, 3],
      ["d0537", "defect", "Dispatcher tolerates GitHub PR API lag", "delivery-and-landing", "active", "normal", 210, [], 29, 0, 240, "stale", 3.1, 86, 0, 0, 29, 2, 2],
      ["f0512", "feature", "Optimistic done --stage & merge on approve", "delivery-and-landing", "prepared", "risky", 480, ["c0524", "f0465"], 21, 95, 40, "owner", 2.35, 90, 3, 0, 0, 2, 2],
      ["f0482", "feature", "One-click X-Zn-Token approvals, Q&A & rework", "approval-and-escalation", "prepared", "risky", 1650, ["c0524", "f0483", "f0465"], 39, 115, 45, "owner", 4.65, 91, 5, 0, 0, 3, 3],
      ["f0339", "feature", "Before/After inline SVG explainer pages", "approval-and-escalation", "prepared", "normal", 460, ["c0524"], 22, 75, 30, "owner", 2.8, 88, 3, 0, 0, 3, 3],
      ["f0562", "feature", "Web approve embeds SVG explainers & auto-land", "approval-and-escalation", "prepared", "normal", 520, ["c0524", "f0482", "f0512", "f0339"], 23, 50, 20, "owner", 2.15, 90, 0, 0, 0, 2, 2],
      ["f0563", "feature", "#/ideas workspace & auto z-work maturation", "approval-and-escalation", "approved", "risky", 940, ["c0524", "f0482"], 18, 122, 35, "queue", 2.4, 89, 2, 0, 0, 2, 2],
      ["f0438", "feature", "Paste/drop images & sandboxed HTML mockups", "approval-and-escalation", "prepared", "normal", 610, ["c0524", "f0482", "f0563"], 3, 0, 185, "queue", 0.25, 82, 0, 0, 0, 1, 1],
      ["f0564", "feature", "1-click Open-to-human rulings & triage", "approval-and-escalation", "prepared", "normal", 540, ["c0524", "f0482", "f0563"], 2, 0, 185, "queue", 0.22, 84, 0, 0, 0, 1, 1],
      ["f0567", "feature", "Opt-in WebAuthn Touch ID passkey signing", "approval-and-escalation", "prepared", "risky", 780, ["c0524", "f0482", "f0562", "f0565"], 2, 0, 185, "queue", 0.24, 83, 0, 0, 0, 1, 1],
      ["d0451", "defect", "Unify board.html & live theme waiting counts", "board-and-provenance", "prepared", "easy", 120, ["c0554"], 14, 135, 260, "owner", 1.15, 87, 0, 0, 14, 1, 1],
      ["f0446", "feature", "Live SSE Stats Explorer (list-price USD & rework)", "board-and-provenance", "prepared", "normal", 1350, ["c0524"], 19, 65, 30, "owner", 2.1, 91, 0, 0, 0, 3, 3],
      ["f0432", "feature", "zn talk <address> --window from any UI item", "board-and-provenance", "active", "normal", 680, ["c0524", "f0482"], 14, 0, 150, "active", 1.55, 89, 0, 0, 0, 4, 4],
      ["f0565", "feature", "Watershed/Flow UI, unclipped reader & rafting", "board-and-provenance", "prepared", "risky", 1450, ["c0524", "f0482", "f0562", "f0564"], 3, 0, 180, "queue", 0.28, 85, 0, 0, 0, 1, 1],
      ["f0566", "feature", "Live #/workers queue, claim expiry & spawn", "worker", "prepared", "normal", 590, ["c0524", "f0482"], 2, 0, 180, "queue", 0.2, 84, 0, 0, 0, 1, 1],
      ["c0496", "chore", "Worker heartbeat liveness & orphan reaper", "worker", "prepared", "normal", 410, ["c0555"], 31, 80, 220, "queue", 3.45, 90, 4, 0, 0, 2, 2],
      ["f0640", "feature", "Ghost eyes glow inside the tunnels", "game-feel", "prepared", "easy", 180, [], 12, 30, 60, "owner", 0.9, 90, 0, 0, 0, 1, 1, "pickman"],
      ["f0641", "feature", "Jump pill arc preview", "game-feel", "approved", "normal", 260, ["f0640"], 20, 25, 90, "queue", 1.3, 91, 2, 0, 0, 2, 2, "pickman"],
      ["f0642", "feature", "Tail shimmer when the snake speeds up", "game-feel", "approved", "easy", 150, [], 9, 20, 70, "queue", 0.7, 88, 0, 0, 0, 1, 1, "snake"],
      ["c0643", "chore", "Maze tile atlas cleanup", "game-feel", "prepared", "easy", 120, [], 6, 15, 40, "queue", 0.4, 90, 0, 0, 0, 1, 1, "pickman"],
    ];
    const keys = ["id", "type", "title", "trib", "state", "risk", "size", "deps", "activeMin", "ownerMin", "queueMin", "waitingNow", "listUsd", "cachePct", "rwReviewMin", "rwSendbackMin", "rwDefectMin", "guessesTotal", "guessesKept", "project"];
    const issues = rows.map(r => { const o = {}; keys.forEach((k, i) => { o[k] = r[i]; }); o.project = o.project || "z-nile"; o.deps = o.deps.slice(); return o; });
    const R = (id, title, trib, state, stage, worker, members) => ({ id, title, trib, state, stage, worker, members });
    const rafts = [
      R("R0272", "Go wave B2 spend cmds", "omarchy", "active", "running", "agy · neon-high", ["c0552"]),
      R("R0273", "Go wave C delivery cmds", "omarchy", "active", "staged", "agy · neon-high", ["c0523"]),
      R("R0254", "Dispatcher merge tripwire fix", "delivery-and-landing", "active", "running", "claude", ["d0537"]),
      R("R0281", "Explainers into the web approval", "approval-and-escalation", "bundled", "bundled", null, ["f0562", "f0339"]),
    ];
    return { tributaries, rafts, issues, next: 290 };
  },
  wsState: $w => $w.wsSeed(),
  wsMin: $w => (mins => {
    const m = Math.max(0, Math.round(mins || 0));
    if (m < 60) return m + "m";
    const h = Math.floor(m / 60), r = m % 60;
    if (h < 24) return r ? h + "h " + r + "m" : h + "h";
    const d = Math.floor(h / 24), rh = h % 24;
    return rh ? d + "d " + rh + "h" : d + "d";
  }),
  wsUsd: $w => (v => "$" + (v || 0).toFixed(2)),
  wsGlyph: $w => (t => (t === "feature" ? "◆" : t === "chore" ? "⬡" : "▲")),
  wsById: $w => (s => { const m = new Map(); for (const it of s.issues) m.set(it.id, it); return m; }),
  wsRaftOf: $w => (s => { const m = new Map(); for (const r of s.rafts) for (const id of r.members) m.set(id, r); return m; }),
  /* a raft's members in layer order: a member comes after every member it depends on; ties by id */
  wsLayers: $w => ((s, raft) => {
    const by = $w.wsById(s), left = raft.members.map(id => by.get(id)).filter(Boolean), out = [];
    while (left.length) {
      left.sort((a, b) => a.id.localeCompare(b.id));
      const i = left.findIndex(m => !m.deps.some(d => left.some(o => o.id === d)));
      out.push(left.splice(i < 0 ? 0 : i, 1)[0]);
    }
    return out;
  }),
  /* the plan: each raft and each unrafted ticket is a unit in a band (-1 landed, 0 in flight, 1 workable now, n after n-1 steps) */
  wsPlan: $w => (s => {
    const by = $w.wsById(s), rOf = $w.wsRaftOf(s), unitOf = id => (rOf.get(id) ? rOf.get(id).id : id), units = new Map();
    for (const r of s.rafts) {
      const members = $w.wsLayers(s, r);
      if (!members.length) continue;
      const done = members.every(m => m.state === "done");
      units.set(r.id, { id: r.id, isRaft: true, raft: r, trib: r.trib, members, type: members[0].type, done, active: !done && (r.state === "active" || members.some(m => m.state === "active")) });
    }
    for (const it of s.issues) if (!rOf.has(it.id)) units.set(it.id, { id: it.id, isRaft: false, issue: it, trib: it.trib, members: [it], type: it.type, done: it.state === "done", active: it.state === "active" });
    const deps = new Map();
    for (const [uid, u] of units) {
      const set = new Set();
      for (const m of u.members) for (const d of m.deps) { const di = by.get(d); if (!di || di.state === "done") continue; const du = unitOf(d); if (du !== uid && units.has(du)) set.add(du); }
      deps.set(uid, Array.from(set));
    }
    const band = new Map(), seen = new Set();
    const bandOf = uid => {
      if (band.has(uid)) return band.get(uid);
      const u = units.get(uid);
      if (!u || u.done) { band.set(uid, -1); return -1; }
      if (u.active) { band.set(uid, 0); return 0; }
      if (seen.has(uid)) return 1;
      seen.add(uid);
      let b = 1;
      for (const d of deps.get(uid) || []) { const db = bandOf(d); if (db >= 0) b = Math.max(b, db + 1); }
      seen.delete(uid); band.set(uid, b); return b;
    };
    for (const uid of units.keys()) bandOf(uid);
    const kids = new Map();
    for (const it of s.issues) for (const d of it.deps) { if (!kids.has(d)) kids.set(d, []); kids.get(d).push(it.id); }
    const unblocks = new Map();
    for (const it of s.issues) {
      const got = new Set(), stack = (kids.get(it.id) || []).slice();
      while (stack.length) { const c = stack.pop(); const ci = by.get(c); if (got.has(c) || !ci || ci.state === "done") continue; got.add(c); for (const n of kids.get(c) || []) stack.push(n); }
      unblocks.set(it.id, got.size);
    }
    return { units, band, unblocks, by, rOf, kids };
  }),
  /* a ticket's or a raft's chain: every ticket it waits on (upstream), every ticket that waits on it (downstream), their rafts */
  wsChain: $w => ((s, plan, focus) => {
    if (!focus || focus.indexOf("trib:") === 0) return null;
    const raft = s.rafts.find(r => r.id === focus), seed = raft ? raft.members.slice() : plan.by.has(focus) ? [focus] : [];
    if (!seed.length) return null;
    const walk = next => { const got = new Set(), edges = new Set(), q = seed.slice(), seen = new Set(seed); while (q.length) { const c = q.pop(); for (const [a, b] of next(c)) { const o = a === c ? b : a; if (!plan.by.has(o)) continue; edges.add(a + ">" + b); got.add(o); if (!seen.has(o)) { seen.add(o); q.push(o); } } } return { got, edges }; };
    const up = walk(c => (plan.by.get(c) ? plan.by.get(c).deps.map(d => [d, c]) : []));
    const down = walk(c => (plan.kids.get(c) || []).map(k => [c, k]));
    const rafts = new Set();
    for (const id of seed.concat(Array.from(up.got), Array.from(down.got))) { const r = plan.rOf.get(id); if (r) rafts.add(r.id); }
    return { seed: new Set(seed), up: up.got, down: down.got, upE: up.edges, downE: down.edges, rafts, raft: raft ? raft.id : null };
  }),
  /* a tributary's rollups, over every ticket of its lane, landed ones included */
  wsRoll: $w => ((s, trib) => {
    const all = s.issues.filter(i => i.trib === trib.id), open = all.filter(i => i.state !== "done"), sum = k => all.reduce((n, i) => n + (i[k] || 0), 0);
    const act = sum("activeMin"), own = sum("ownerMin"), que = sum("queueMin"), usd = sum("listUsd"), lines = Math.max(1, sum("size"));
    const rw = sum("rwReviewMin") + sum("rwSendbackMin") + sum("rwDefectMin"), gT = sum("guessesTotal"), gK = sum("guessesKept");
    const wAct = Math.max(1, all.reduce((n, i) => n + (i.activeMin || 1), 0));
    return {
      act, own, que, flow: Math.round((act / Math.max(1, act + own + que)) * 100), usd, perKL: usd / (lines / 1000),
      cache: Math.round(all.reduce((n, i) => n + (i.activeMin || 1) * (i.cachePct || 0), 0) / wAct), rework: act ? Math.round((rw / act) * 100) : 0,
      kept: gT ? Math.round((gK / gT) * 100) : 100, first: trib.firstRoundShare, waiting: open.filter(i => i.waitingNow === "owner").length,
      week: trib.weeklyDone.slice(), landed7: trib.weeklyDone.reduce((a, b) => a + b, 0), open: open.length,
    };
  }),
  /* one proportional bar: active, owner-wait and queued time; a segment with time is at least 6 per cent wide */
  wsBar: $w => ((a, o, q) => {
    const v = [a || 0, o || 0, q || 0], t = Math.max(1, v[0] + v[1] + v[2]), p = v.map(x => (x > 0 ? Math.max(6, Math.round((x / t) * 100)) : 0));
    if (v.some(x => x > 0)) { const big = p.indexOf(Math.max(...p)); p[big] += 100 - p[0] - p[1] - p[2]; }
    const seg = (c, w) => (w ? '<i class="ws-seg ' + c + '" style="width:' + w + '%"></i>' : "");
    return '<span class="ws-tbar" role="img" data-a="' + v[0] + '" data-o="' + v[1] + '" data-q="' + v[2] + '" aria-label="' + esc("Active " + $w.wsMin(v[0]) + ", waiting on you " + $w.wsMin(v[1]) + ", queued " + $w.wsMin(v[2])) + '">' + seg("a", p[0]) + seg("o", p[1]) + seg("q", p[2]) + "</span>";
  }),
  /* the bundling rule: open, unrafted-or-same-raft tickets of one project, one tributary and one type */
  wsBundleRule: $w => ((s, ids) => {
    const by = $w.wsById(s), its = ids.map(id => by.get(id));
    if (its.some(x => !x)) return "an id is not in this mockup";
    if (its.some(x => x.state === "done" || x.state === "active")) return "landed and in-flight tickets cannot be bundled";
    const one = k => new Set(its.map(x => x[k])).size === 1;
    if (!one("project")) return "a raft holds the tickets of one project";
    if (!one("trib")) return "a raft holds the tickets of one tributary";
    if (!one("type")) return "a raft holds the tickets of one type";
    return null;
  }),
  /* a rafting change, applied to a world's own plan: new (ids), fold (raft, id), unfold (raft, id), unbundle (raft) */
  wsApply: $w => ((s, d) => {
    const ids = String(d.ids || "").split(" ").filter(Boolean), r = s.rafts.find(x => x.id === d.raft);
    if (d.op === "new") { for (const x of s.rafts) x.members = x.members.filter(m => !ids.includes(m)); s.rafts = s.rafts.filter(x => x.members.length); s.rafts.push({ id: d.raft, title: d.title, trib: d.trib, state: "bundled", stage: "bundled", worker: null, members: ids }); s.next = Math.max(s.next, +String(d.raft).slice(1) + 1); return true; }
    if (!r) return false;
    if (d.op === "fold") { for (const x of s.rafts) x.members = x.members.filter(m => !ids.includes(m)); r.members = r.members.concat(ids); s.rafts = s.rafts.filter(x => x.members.length); return true; }
    if (d.op === "unfold") { r.members = r.members.filter(m => !ids.includes(m)); s.rafts = s.rafts.filter(x => x.members.length); return true; }
    if (d.op === "unbundle") { s.rafts = s.rafts.filter(x => x !== r); return true; }
    return false;
  }),
  /* the whole document of a mock ticket or raft, never shortened: what the item reader shows */
  wsDoc: $w => ((s, id) => {
    const by = $w.wsById(s), it = by.get(id), raft = s.rafts.find(r => r.id === id);
    const trib = x => (s.tributaries.find(t => t.id === x) || { title: x }).title;
    if (it) {
      const g = [], rv = [];
      for (let k = 1; k <= it.guessesTotal; k++) g.push("G" + k + " (design): " + ["which file holds the new rule", "how the change is tested", "what the owner sees first", "where the old path goes", "which order the layers land in"][(k - 1) % 5] + " for " + it.id + ". Chose: the smallest change that keeps every existing check green. Why: it keeps " + it.title.toLowerCase() + " reviewable in one sitting. " + (k <= it.guessesKept ? "Kept at approval." : "Changed at approval: the owner chose the other option."));
      const findings = Math.max(1, Math.round(it.rwReviewMin / 4));
      for (let k = 1; k <= findings; k++) rv.push("design-review-001 F" + k + " (" + (k === 1 ? "medium" : "low") + "): the Design of " + it.id + " leaves case " + k + " of " + it.title.toLowerCase() + " without a check. Answer (design-refute-001): fixed; the acceptance test gains a case for it and the Design names the rule.");
      const design = [
        "The change keeps the shape of z-nile: a pure core that reads texts and returns values, and one adapter at the edge that reads the tracker and writes nothing else. " + it.id + " adds its rule to that core, so every caller sees the same answer and the gate checks it once.",
        "Data flow: the command reads the item's document and its folder, builds the plan, applies the rule for " + it.title.toLowerCase() + ", and prints one line per result. Nothing is cached between runs; a run on an unchanged tree prints the same lines.",
        "Interfaces: one new function in the core, named for what it decides, taking the parsed plan and returning a list of findings; the command adapter formats them. No existing signature changes, so the callers in the engine and in the app keep working as they are.",
        "Scalability: the rule walks each item once and each dependency edge once, so a tracker of a thousand items costs a few milliseconds. Maintainability: the rule has one home and one test file; a later ticket that changes it edits both. Usability: every line names the item and the next command to run.",
        "Edge cases: an item with no dependencies, an item whose dependency is closed, a cycle (refused with the ids in it), a raft whose members span two tributaries (refused), and an empty tracker (prints nothing and exits 0).",
        "Risk is " + it.risk + ": " + (it.risk === "risky" ? "it touches the path every landing takes, so the review reads the whole diff and the gate runs in full before the merge." : it.risk === "easy" ? "the change is small and reverting it restores the old behaviour exactly." : "the change is contained and its tests pin every rule it adds.") + " Size estimate: " + it.size + " changed lines. End of the Design of " + it.id + ".",
      ].join("\n\n");
      return {
        kind: "ticket", id, title: it.title,
        sections: [
          { h: "Problem", body: "Today, " + it.title.toLowerCase() + " is not possible without terminal steps, so the owner waits on a worker for something the tools could do. The " + trib(it.trib) + " tributary lists it because the tickets after it wait on it." },
          { h: "Solution", body: "- " + it.title + ".\n- Every rule it adds is a sentence in the Design and a case in the acceptance tests.\n- The owner sees the result in the app without a terminal." },
          { h: "Non-goals", body: "- No change to how other tributaries plan their work.\n- No new dependency outside the standard library." },
          { h: "Design", body: design },
          { h: "Acceptance criteria", body: "- AC1: the rule holds for every item of a fixture tracker.\n- AC2: a broken fixture makes the command fail naming the item.\n- AC3: the gate stays green with the change in." },
          { h: "Guesses", body: g.join("\n") },
          { h: "Reviews and refutes", body: rv.join("\n") },
          { h: "Rework notes", body: it.rwSendbackMin ? "Sent back by the owner at code approval (" + $w.wsMin(it.rwSendbackMin) + " of rework): the owner asked for the error line to name the next command. Fixed in the second layer." : it.rwDefectMin ? "A defect fix: " + $w.wsMin(it.rwDefectMin) + " of rework after it landed." : "No rework notes: nothing was sent back." },
          { h: "Provenance", body: ["design · " + $w.wsMin(Math.round(it.activeMin * 0.3)) + " active · " + $w.wsUsd(it.listUsd * 0.3) + " list", "code · " + $w.wsMin(Math.round(it.activeMin * 0.6)) + " active · " + $w.wsUsd(it.listUsd * 0.6) + " list", "review · " + $w.wsMin(it.activeMin - Math.round(it.activeMin * 0.3) - Math.round(it.activeMin * 0.6)) + " active · " + $w.wsUsd(it.listUsd * 0.1) + " list", "cache hit " + it.cachePct + "% of input tokens"].join("\n") },
        ],
      };
    }
    if (raft) {
      const ms = $w.wsLayers(s, raft);
      return {
        kind: "raft", id, title: raft.title, members: ms.map(m => m.id),
        sections: [
          { h: "Theme", body: raft.title + ": " + ms.length + " ticket" + (ms.length === 1 ? "" : "s") + " of the " + trib(raft.trib) + " tributary, delivered together so the owner approves them once." },
          { h: "Order & dependencies", body: ms.map((m, i) => "Layer " + (i + 1) + ": " + m.id + (i ? ", built on " + ms[i - 1].id : ", first") + ".").join("\n") },
          { h: "State", body: "State " + raft.state + ", stage " + raft.stage + (raft.worker ? ", worker " + raft.worker : ", no worker yet") + "." },
        ],
      };
    }
    return null;
  }),
