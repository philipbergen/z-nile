#!/usr/bin/env python3
"""E5: apply f0588's prototype to a copy of f0578's z-nile/app/live.js. Usage: E5-apply.py <live.js in> <live.js out>.
Every edit names the exact text it replaces and fails when that text is not there once."""
import sys

src = open(sys.argv[1], encoding="utf-8").read()


def sub(old, new, count=1):
    global src
    n = src.count(old)
    if n != count:
        raise SystemExit(f"expected {count} of {old[:80]!r}, found {n}")
    src = src.replace(old, new)


# 1. the units index carries risk and since (normUnit)
sub(
    "raft: S(u.raft), members: L(u.members), depends_on: L(u.depends_on),",
    "raft: S(u.raft), members: L(u.members), depends_on: L(u.depends_on), risk: S(u.risk), since: typeof u.since === \"number\" && Number.isFinite(u.since) && u.since >= 0 ? u.since : null,",
)

# 2. the list: pure model and renderer, before the walk
LIST = r'''
    /* ---------------- f0588: the Approvals list (#/approvals). By tributary: the tickets that wait for the owner's approval as one
       chain, the ones that unblock the most work first, then a dotted break, then what is on its way. Pure: the approval facts, the
       theme facts, the units index and the live claims in; a model (chain) and its HTML (list) out. Nothing is measured: the lines
       are lanes the model numbers, drawn by each row's own gutter. */
    const RISK_CHIP = { easy: "c-easy", normal: "c-normal", risky: "c-risky" };
    const OPEN_STATE = { backlog: true, active: true };
    /* lower id first: the four digits as a number, then the id's text */
    const idCmp = (p, q) => { const a = +String(p).slice(1), b = +String(q).slice(1); return (a - b) || (String(p) < String(q) ? -1 : String(p) > String(q) ? 1 : 0); };
    const byImportance = (p, q) => ((q.unblocks == null ? -1 : q.unblocks) - (p.unblocks == null ? -1 : p.unblocks)) || idCmp(p.id, q.id);
    const days = ms => { const d = Math.floor(Math.max(0, ms) / 86400000); return d < 1 ? "under a day" : d === 1 ? "1 day" : d + " days"; };
    /* the ticket graph of the units index, built once per index: each ticket's dependencies (a raft named in depends_on is its
       members; a raft's own depends_on holds for every member) and who depends on it */
    function graphOf(ctx) {
      if (!ctx || ctx.status !== "ok") return null;
      return memo(ctx.facts, () => {
        const by = ctx.byId, deps = new Map(), rev = new Map();
        const exp = id => { const u = by.get(id); return !u ? [] : u.kind === "raft" ? u.members : u.kind === "ticket" ? [id] : []; };
        for (const u of ctx.units) {
          if (u.kind !== "ticket") continue;
          const s = new Set(), add = l => l.forEach(d => exp(d).forEach(x => { if (x !== u.id) s.add(x); }));
          add(u.depends_on);
          const r = u.raft ? by.get(u.raft) : null;
          if (r && r.kind === "raft") add(r.depends_on);
          deps.set(u.id, s);
        }
        for (const [t, s] of deps) for (const d of s) { if (!rev.has(d)) rev.set(d, new Set()); rev.get(d).add(t); }
        const isOpenTicket = id => { const u = by.get(id); return !!u && u.kind === "ticket" && OPEN_STATE[u.state] === true; };
        /* every ticket that depends on one of `ids`, directly or through others */
        const above = ids => { const seen = new Set(), st = ids.slice(); while (st.length) { const n = st.pop(); for (const m of rev.get(n) || []) if (!seen.has(m)) { seen.add(m); st.push(m); } } return seen; };
        /* the open tickets outside `ids` that depend on one of them */
        const unblocks = ids => { const own = new Set(ids); let n = 0; for (const t of above(ids)) if (!own.has(t) && isOpenTicket(t)) n++; return n; };
        return { deps, rev, above, unblocks };
      });
    }
    const ticketsOf = (ctx, id, ids) => {
      const u = ctx && ctx.byId ? ctx.byId.get(id) : null;
      if (u && u.kind === "raft") return u.members.slice();
      if (u) return [id];
      return (ids || [id]).filter(x => MD_ID.test(x) && x[0] !== "R");
    };
    /* the model: { known, sections: [{ id, project, title, purpose, rows, brk, lanes }], quiet } */
    function chain(a) {
      const ctx = a.ctx || linkCtx({ units: a.units, approvals: a.resp, themes: a.themes, now: a.now });
      const g = graphOf(ctx), now = a.now == null ? env.now() : a.now;
      const ap = a.resp && a.resp.state === "ok" && isObj(a.resp.facts) ? a.resp.facts : null;
      const th = isObj(a.themes) && a.themes.state === "ok" && isObj(a.themes.facts) ? a.themes.facts : null;
      const secs = new Map(), order = [];
      const keyOf = (project, id) => S(project) + "\u0000" + S(id);
      const sec = (project, id, meta) => {
        const k = keyOf(project, id);
        if (!secs.has(k)) { secs.set(k, { id: S(id), project: S(project), title: S(meta && meta.title) || S(id), purpose: S(meta && meta.purpose), rows: [], brk: 0, lanes: 0, n: order.length }); order.push(k); }
        return secs.get(k);
      };
      const thRows = th && Array.isArray(th.themes) ? th.themes.filter(isObj) : [];
      thRows.forEach(t => sec(t.project, t.id, t)); // the tributaries' own order
      const claims = a.state && Array.isArray(a.state.claims) ? a.state.claims.filter(isObj) : [];
      const cli = {};
      (a.state && Array.isArray(a.state.workers) ? a.state.workers : []).forEach(w => { if (isObj(w)) cli[S(w.id)] = S(w.cli); });
      const holderOf = (ids, facts) => {
        const hit = claims.filter(c => ids.indexOf(S(c.unit)) >= 0 || (c.raft && ids.indexOf(S(c.raft)) >= 0)).map(c => (cli[S(c.worker)] || "worker") + " " + S(c.worker) + " (" + S(c.activity) + ")");
        if (hit.length) return { text: hit.filter((v, i, l) => l.indexOf(v) === i).join(", "), from: "live" };
        if (facts) return { text: facts, from: "facts" };
        return { text: "", from: "" };
      };
      const rows = [], seen = new Set();
      /* the tickets that wait for the owner's approval, each once, in the section the approval facts list it under */
      if (ap) for (const t of Array.isArray(ap.themes) ? ap.themes : []) {
        if (!isObj(t)) continue;
        for (const rf of Array.isArray(t.rafts) ? t.rafts : []) for (const tk of isObj(rf) && Array.isArray(rf.tickets) ? rf.tickets : []) {
          if (!isObj(tk) || typeof tk.id !== "string" || seen.has(tk.id)) continue;
          seen.add(tk.id);
          const u = ctx.byId ? ctx.byId.get(tk.id) : null;
          const ids = [tk.id].concat(rf.single || !rf.id ? [] : [S(rf.id)]);
          rows.push({ id: tk.id, kind: "wait", unit: "ticket", title: S(tk.title), why: S(tk.why), sec: sec(t.project, t.id, t), tickets: [tk.id],
            guesses: Array.isArray(tk.guesses) ? tk.guesses.length : 0, risk: u && u.risk ? u.risk : null, since: u && u.since != null ? u.since : null, sinceFrom: u && u.since != null ? "units" : "",
            holder: holderOf(ids, "") });
        }
      }
      /* what is on its way: a unit the theme facts list as in flight or waiting on the owner for something else, each once, under the
         row of its own tributary when one lists it, else the first row that does; a stored claim with no worker is not on its way */
      const way = new Set();
      const listed = new Map();
      thRows.forEach(t => (Array.isArray(t.units) ? t.units : []).forEach(x => { if (isObj(x) && (x.phase === "flight" || x.phase === "owner") && typeof x.id === "string") { if (!listed.has(x.id)) listed.set(x.id, []); listed.get(x.id).push({ t, x }); } }));
      for (const [id, at] of listed) {
        if (seen.has(id)) continue;
        seen.add(id);
        const u = ctx.byId ? ctx.byId.get(id) : null;
        const pick = (u && at.find(p => p.t.id === u.tributary)) || at[0], x = pick.x;
        const ids = Array.isArray(x.ids) ? x.ids.filter(v => typeof v === "string") : [id];
        const tks = ticketsOf(ctx, id, ids);
        tks.forEach(k => way.add(k));
        const fromFacts = typeof x.since === "number" ? x.since : null;
        rows.push({ id, kind: "way", unit: id[0] === "R" ? "raft" : "ticket", title: S(x.title), stage: S(x.stage), phase: S(x.phase), sec: sec(pick.t.project, pick.t.id, pick.t), tickets: tks,
          guesses: 0, risk: u && u.risk ? u.risk : null, since: fromFacts != null ? fromFacts : u && u.since != null ? u.since : null, sinceFrom: fromFacts != null ? "facts" : u && u.since != null ? "units" : "",
          holder: holderOf(ids.concat([id]), S(x.holder)) });
      }
      /* on its way too: every ticket that depends on one that is (through any tickets) */
      const onWay = g ? new Set([...way, ...g.above([...way])]) : way;
      for (const r of rows) {
        r.below = r.kind === "way" || r.tickets.some(k => onWay.has(k));
        r.unblocks = g ? g.unblocks(r.tickets) : null;
      }
      /* the rows each row waits on: through the graph, up to the first ticket that is a row (a ticket's own row first) */
      const rowOf = new Map();
      rows.filter(r => r.kind === "wait").forEach(r => rowOf.set(r.id, r));
      rows.filter(r => r.kind === "way").forEach(r => r.tickets.forEach(k => { if (!rowOf.has(k)) rowOf.set(k, r); }));
      for (const r of rows) {
        r.deps = []; r.cross = [];
        if (!g) continue;
        const seenT = new Set(r.tickets), st = r.tickets.slice(), found = new Set();
        while (st.length) {
          const n = st.pop();
          for (const d of g.deps.get(n) || []) {
            if (seenT.has(d)) continue;
            seenT.add(d);
            const o = rowOf.get(d);
            if (o && o !== r) found.add(o); else st.push(d);
          }
        }
        for (const o of found) (o.sec === r.sec ? r.deps : r.cross).push(o);
        r.deps.sort((p, q) => idCmp(p.id, q.id)); r.cross.sort((p, q) => idCmp(p.id, q.id));
      }
      rows.forEach(r => r.sec.rows.push(r));
      let list = order.map(k => secs.get(k)).filter(s => s.rows.length || true);
      if (a.theme) list = list.filter(s => s.id === a.theme && (a.project == null || a.project === "" || s.project === a.project));
      for (const s of list) {
        const up = s.rows.filter(r => !r.below), down = s.rows.filter(r => r.below);
        if (g) { up.sort(byImportance); down.sort(byImportance); }
        s.rows = up.concat(down); s.brk = up.length;
        s.rows.forEach((r, i) => { r.at = i; });
        lanes(s);
      }
      const full = list.filter(s => s.rows.length), quiet = list.filter(s => !s.rows.length).map(s => s.title);
      const top = s => (s.brk > 0 ? s.rows[0] : null);
      full.sort((p, q) => {
        const a1 = top(p), b1 = top(q);
        if (a1 && b1) return ((b1.unblocks || 0) - (a1.unblocks || 0)) || (p.n - q.n);
        if (a1 || b1) return a1 ? -1 : 1;
        return p.n - q.n;
      });
      return { known: !!g, ctx, now, sections: full, quiet };
    }
    /* lanes: one per row that others in its section wait on, from that row to its farthest dependent, the lowest lane free over
       the whole span; each row's gutter then knows, per lane, whether the line runs up, down, starts (a dot) or joins it (a tick) */
    function lanes(s) {
      const spans = [];
      for (const r of s.rows) for (const d of r.deps) {
        let sp = spans.find(x => x.from === d);
        if (!sp) { sp = { from: d, to: [], lo: d.at, hi: d.at }; spans.push(sp); }
        sp.to.push(r); sp.lo = Math.min(sp.lo, r.at); sp.hi = Math.max(sp.hi, r.at);
      }
      spans.sort((p, q) => (p.lo - q.lo) || (p.hi - q.hi) || idCmp(p.from.id, q.from.id));
      const ends = [];
      for (const sp of spans) {
        let l = ends.findIndex(e => e < sp.lo);
        if (l < 0) { l = ends.length; ends.push(sp.hi); } else ends[l] = sp.hi;
        sp.lane = l;
      }
      s.lanes = ends.length; s.spans = spans;
      s.rows.forEach(r => { r.marks = []; });
      for (const sp of spans) for (let i = sp.lo; i <= sp.hi; i++) {
        const r = s.rows[i];
        r.marks.push({ lane: sp.lane, up: sp.lo < i, down: i < sp.hi, dot: r === sp.from, tick: sp.to.indexOf(r) >= 0 });
      }
      s.through = spans.filter(sp => sp.lo < s.brk && sp.hi >= s.brk).map(sp => sp.lane); // the lanes that cross the break
    }
    function gutter(marks, lanesN) {
      return '<span class="ap-g" aria-hidden="true">' + marks.map(m => {
        const st = ' style="--l:' + m.lane + '"';
        return (m.up || m.down ? '<i class="ap-v ' + (m.up && m.down ? "ud" : m.up ? "u" : "d") + '" data-lane="' + m.lane + '"' + st + "></i>" : "") +
          (m.dot ? '<i class="ap-dot" data-lane="' + m.lane + '"' + st + "></i>" : "") + (m.tick ? '<i class="ap-k" data-lane="' + m.lane + '"' + st + "></i>" : "");
      }).join("") + "</span>";
    }
    function rowHtml(r, m) {
      const fact = (k, label, v) => '<li data-fact="' + k + '"><span class="ap-fl">' + label + "</span> " + v + "</li>";
      const unb = r.unblocks == null ? '<span class="ap-fl">not known</span>' : "<strong>" + nf(r.unblocks) + "</strong> " + (r.unblocks === 1 ? "ticket" : "tickets");
      const waited = r.since == null ? '<span class="ap-fl">not recorded</span>' : '<span data-ldays="' + num(r.since) + '">' + tx(days(m.now - num(r.since) * 1000)) + "</span>";
      const risk = r.risk && RISK_CHIP[r.risk] ? '<span class="chip ' + RISK_CHIP[r.risk] + '">' + tx(r.risk) + "</span>" : '<span class="ap-fl">not recorded</span>';
      const gs = r.kind === "wait" ? "<strong>" + nf(r.guesses) + "</strong>" : '<strong>0</strong> <span class="ap-fl" title="its guesses come to you when it waits for your approval">until it waits for you</span>';
      const holder = r.holder.text ? tx(r.holder.text) + (r.holder.from === "facts" ? ' <span class="ap-fl">(when the facts were made)</span>' : "") : '<span class="ap-fl">no worker</span>';
      const state = r.kind === "wait" ? '<span class="chip c-wait">waits for your approval</span>' + (r.why ? ' <span class="ap-fl">' + tx(r.why) + "</span>" : "")
        : r.phase === "owner" ? '<span class="chip c-back">waits on you: a question</span>' : '<span class="chip c-land">in ' + tx(r.stage || "flight") + "</span>";
      const href = r.kind === "wait" ? "#/approvals/" + encodeURIComponent(r.id) : null;
      const title = href ? '<a class="ap-tl" href="' + esc(href) + '">' + tx(r.title) + "</a>" : tx(r.title);
      const ids = href ? '<a href="' + esc(href) + '">' + monoV(r.id) + "</a>" : idLink(r.id);
      const after = r.deps.length ? '<span class="sr">waits on ' + r.deps.map(d => tx(d.id)).join(", ") + ". </span>" : "";
      const cross = r.cross.length ? '<p class="ap-x">after ' + r.cross.map(o => idLink(o.id) + " in " + tx(o.sec.title)).join(", ") + "</p>" : "";
      return '<li class="ap-row' + (r.below ? " below" : "") + '" data-row="' + tx(r.id) + '" data-kind="' + r.kind + '" data-below="' + (r.below ? 1 : 0) + '" data-unblocks="' + (r.unblocks == null ? "" : r.unblocks) + '" data-deps="' + tx(r.deps.map(d => d.id).join(" ")) + '" data-cross="' + tx(r.cross.map(d => d.id).join(" ")) + '">' +
        gutter(r.marks || []) + '<div class="ap-rm"><p class="ap-t">' + ids + " " + title + " " + state + "</p>" + after +
        '<ul class="ap-facts">' + fact("unblocks", "unblocks", unb) + fact("waited", "waited", waited) + fact("risk", "risk", risk) + fact("guesses", "open guesses", gs) + fact("holder", "holder", holder) + "</ul>" + cross + "</div></li>";
    }
    function sectionHtml(s, m, i) {
      const up = s.brk, down = s.rows.length - s.brk;
      const brk = down ? '<li class="ap-break" role="separator" aria-label="On its way: not waiting for your approval yet" data-break="1">' + gutter(s.through.map(l => ({ lane: l, up: true, down: true }))) +
        '<span class="ap-bl">On its way: not waiting for your approval yet</span></li>' : "";
      return '<section class="ap-trib" data-tributary="' + tx(s.id) + '" data-project="' + tx(s.project) + '" aria-labelledby="apt-' + i + '"><div class="ap-th"><h2 id="apt-' + i + '">' + tx(s.title) + "</h2>" +
        (s.purpose ? '<span class="ap-fl">' + tx(s.purpose) + "</span>" : "") + '<span class="ap-fl">' + nf(up) + " waiting for you, " + nf(down) + " on the way</span></div>" +
        (up ? "" : '<p class="ap-note">Nothing in ' + tx(s.title) + " waits for your approval.</p>") +
        '<ol class="ap-chain" style="--lanes:' + s.lanes + '">' + s.rows.slice(0, s.brk).map(r => rowHtml(r, m)).join("") + brk + s.rows.slice(s.brk).map(r => rowHtml(r, m)).join("") + "</ol></section>";
    }
    function listView(a) {
      const ctx = linkCtx({ units: a.units, approvals: a.resp, themes: a.themes, now: a.now });
      return withLinks(ctx, () => listBody(a, ctx));
    }
    function listBody(a, ctx) {
      const head = '<div class="pg-t"><h1>Approvals</h1><p class="muted">By tributary: what waits for your approval, the ticket that unblocks the most work first; below the dotted line, what is on its way.</p></div>' + idsLine(ctx);
      const err = a.err ? '<p class="lv-err" role="alert">' + esc(UNREACHABLE) + " Showing the last facts it sent.</p>" : "";
      const r = a.resp;
      if (!r && !a.themes) return head + (a.err ? err : '<p class="muted">Loading…</p>');
      const m = chain(Object.assign({}, a, { ctx }));
      const themeLine = a.theme ? '<p class="lv-err" role="status"><strong>showing theme: ' + tx(a.theme) + '</strong>. <button class="btn sm" data-theme-go="" data-k="th-all">Show every theme</button></p>' : "";
      const ok = r && r.state === "ok";
      const scope = ok && r.facts.scope ? String(r.facts.scope) : "";
      const sub = ok ? "approval facts read " + pt(num(r.facts.at)) + (r.facts.run ? ", run " + r.facts.run : "") + ". Every board refresh (./zn sync, every landing, ./zn board) or ./zn approve --queue remakes them." : "";
      const thf = a.themes && a.themes.state === "ok" && isObj(a.themes.facts) ? a.themes.facts : null;
      const ages = (sub ? '<p class="muted ap-read">' + tx(sub) + "</p>" : "") + (thf ? themeAge(thf, { now: m.now }) : "");
      const apNote = !r ? "" : r.state !== "ok" ? '<div class="lv-empty"><h2>' + (r.state === "absent" ? "No approval facts yet." : "The approval facts cannot be read.") + '</h2><p class="muted">' + tx(r.why || "") + "</p><p>Ask for them in a terminal: <code>./zn approve --queue</code></p></div>" : "";
      const scopeLine = scope ? '<p class="lv-err" role="status"><strong>showing: ' + tx(scope) + ' only</strong>. This queue was made for that scope; run ./zn approve --queue for everything.</p>' : "";
      const unknown = !m.known && m.sections.length ? '<p class="lv-err" role="status">What each ticket unblocks, the lines between them, the risk and the time waited are not known until the units index has loaded.</p>' : "";
      const thNote = a.themes && a.themes.state !== "ok" ? '<p class="lv-err" role="status">What is on its way is not known: ' + tx(a.themes.why || "no theme facts") + ". Write the theme facts in a terminal: <code>./zn board</code></p>" : "";
      if (!m.sections.length) return head + err + themeLine + apNote + scopeLine + thNote + '<div class="lv-empty"><h2>' + (a.theme ? "Nothing waits and nothing is on its way in theme " + tx(a.theme) + "." : "Nothing waits for your approval, and nothing is on its way.") + '</h2><p class="muted">When a ticket newly waits, every board refresh (<code>./zn sync</code>, every landing, <code>./zn board</code>) or <code>./zn approve --queue</code> remakes the facts and it appears here. ' + tx(sub) + "</p></div>" + ages;
      const quiet = m.quiet.length ? '<p class="ap-note" data-quiet="1">Nothing waits and nothing is on its way in: ' + m.quiet.map(tx).join(", ") + ".</p>" : "";
      return head + err + themeLine + apNote + scopeLine + thNote + unknown + ages + '<div class="ap-list">' + m.sections.map((s, i) => sectionHtml(s, m, i)).join("") + "</div>" + quiet;
    }
'''
sub("    function approvalsView(a) {", LIST + "    function approvalsView(a) {")

# 3. the walk: the card is gone and a link goes back to the list
sub(
    "      const r = a.resp, coming = strip({ themes: a.themes, theme: a.theme, project: a.project, now: a.now });",
    "      const r = a.resp, coming = '<p class=\"muted ap-crumb\"><a href=\"#/approvals\">All approvals, by tributary</a></p>';",
)
# 4. the strip is no longer made: remove it and its unit row
start = src.index("    function stripUnit(u) {")
end = src.index("    const themes = { view: themesView, workCmd, reviewCmd, COUNTS };")
src = src[:start] + src[end:]

sub(
    "    const approvals = { view: approvalsView, flat, scoped, position, keyAction, approveCmd, sendBackCmd, sendBackBlock, strip, STAGES };",
    "    const approvals = { view: approvalsView, list: listView, chain, days, flat, scoped, position, keyAction, approveCmd, sendBackCmd, sendBackBlock, STAGES };",
)

# 5. CSS: AP_RULES (colour pairs, checked for contrast) and the layout
AP = r'''  /* f0588: the colour pairs of the Approvals list, as data: the css is made from them and a test checks each pair in both themes
     (text 4.5:1, a line 3:1). Every colour is a token of the page's two theme blocks. */
  const LANE = 14, LANE_Y = 18; // px: one lane's width, and where a row's line meets it (the middle of its first line)
  /* prop: the css property the colour is; kind: text (4.5:1) or line (3:1); mark: what tells the thing apart without colour */
  const AP_RULES = [
    { sel: ".ap-row", prop: "color", color: "--text", bg: "--surface", kind: "text", paint: true, css: "display:grid;grid-template-columns:auto minmax(0,1fr);border-top:1px solid var(--line-soft)", mark: "text" },
    { sel: ".ap-row.below", prop: "color", color: "--text", bg: "--surface-2", kind: "text", paint: true, css: "", mark: "it sits under the dotted line" },
    { sel: ".ap-row .ap-fl", prop: "color", color: "--text-2", bg: "--surface", kind: "text", css: "font-size:12px", mark: "the words" },
    { sel: ".ap-row.below .ap-fl", prop: "color", color: "--text-2", bg: "--surface-2", kind: "text", css: "", mark: "the words" },
    { sel: ".ap-row a", prop: "color", color: "--accent", bg: "--surface", kind: "text", css: "text-decoration:underline", mark: "underline" },
    { sel: ".ap-row.below a", prop: "color", color: "--accent", bg: "--surface-2", kind: "text", css: "", mark: "underline" },
    { sel: ".ap-x", prop: "color", color: "--text-2", bg: "--surface", kind: "text", css: "grid-column:1/-1;margin:0;font-size:13px", mark: "the words: after <id> in <tributary>" },
    { sel: ".ap-row.below .ap-x", prop: "color", color: "--text-2", bg: "--surface-2", kind: "text", css: "", mark: "the words" },
    { sel: ".ap-bl", prop: "color", color: "--text-2", bg: "--surface", kind: "text", css: "padding:4px 14px 4px 4px;font-size:12.5px;font-weight:600", mark: "the words: on its way" },
    { sel: ".ap-th .ap-fl", prop: "color", color: "--text-2", bg: "--bg", kind: "text", css: "font-size:13px", mark: "the words" },
    { sel: ".ap-note", prop: "color", color: "--text-2", bg: "--bg", kind: "text", css: "margin:0 0 6px;font-size:13px", mark: "the words" },
    { sel: ".ap-v", prop: "border-left-color", color: "--accent", bg: "--surface", kind: "line", css: "position:absolute;width:0;border-left-width:2px;border-left-style:solid", mark: "a line that ends in a dot (waited on) and a tick (waits)" },
    { sel: ".ap-row.below .ap-v", prop: "border-left-color", color: "--accent", bg: "--surface-2", kind: "line", css: "", mark: "the same" },
    { sel: ".ap-k", prop: "border-top-color", color: "--accent", bg: "--surface", kind: "line", css: "position:absolute;height:0;border-top-width:2px;border-top-style:solid;right:0", mark: "a tick into the row" },
    { sel: ".ap-row.below .ap-k", prop: "border-top-color", color: "--accent", bg: "--surface-2", kind: "line", css: "", mark: "the same" },
    { sel: ".ap-dot", prop: "background", color: "--accent", bg: "--surface", kind: "line", css: "position:absolute;width:10px;height:10px;border-radius:50%", mark: "a dot" },
    { sel: ".ap-row.below .ap-dot", prop: "background", color: "--accent", bg: "--surface-2", kind: "line", css: "", mark: "a dot" },
    { sel: ".ap-break", prop: "border-top-color", color: "--line-ui", bg: "--surface", kind: "line", paint: true, css: "display:grid;grid-template-columns:auto minmax(0,1fr);border-top-width:2px;border-top-style:dotted", mark: "dotted, and the words on it" },
  ];
  const AP_CSS = AP_RULES.map(r => r.sel + "{" + r.prop + ":var(" + r.color + ");" + (r.paint ? "background:var(" + r.bg + ");" : "") + r.css + "}").join("") +
    ".ap-list{display:grid;gap:18px;min-width:0}.ap-trib{min-width:0}.ap-th{display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 14px;margin:0 0 6px}.ap-th h2{margin:0;font-size:18px}" +
    ".ap-chain{list-style:none;margin:0;padding:0;border:1px solid var(--line);border-radius:14px;overflow:hidden}.ap-row:first-child{border-top:0}" +
    ".ap-g{position:relative;display:block;width:calc(var(--lanes,0) * " + LANE + "px + 12px);min-height:100%}" +
    ".ap-v{left:calc(var(--l) * " + LANE + "px + 8px)}.ap-v.u{top:0;height:" + LANE_Y + "px}.ap-v.d{top:" + LANE_Y + "px;bottom:0}.ap-v.ud{top:0;bottom:0}" +
    ".ap-dot{top:" + (LANE_Y - 4) + "px;left:calc(var(--l) * " + LANE + "px + 4px)}.ap-k{top:" + LANE_Y + "px;left:calc(var(--l) * " + LANE + "px + 8px)}" +
    ".ap-rm{display:grid;grid-template-columns:minmax(14rem,1fr) auto;gap:4px 18px;align-items:baseline;padding:8px 14px 8px 4px;min-width:0;overflow-wrap:anywhere}" +
    ".ap-t{margin:0;display:flex;flex-wrap:wrap;gap:4px 8px;align-items:baseline}.ap-facts{list-style:none;margin:0;padding:0;display:grid;grid-template-columns:repeat(5,minmax(6.5rem,auto));gap:2px 14px;font-size:13.5px}" +
    "@media(max-width:1100px){.ap-rm{grid-template-columns:minmax(0,1fr)}.ap-facts{display:flex;flex-wrap:wrap;gap:2px 16px}}";
'''
sub("  function install(g) {", AP + "\n  function install(g) {")
sub("background:var(--back-bg);color:var(--back);border-radius:12px;padding:10px 14px;margin-bottom:12px;font-weight:600}\" + MD_CSS;", "background:var(--back-bg);color:var(--back);border-radius:12px;padding:10px 14px;margin-bottom:12px;font-weight:600}\" + MD_CSS + AP_CSS;")
# the CSS const is defined before AP_CSS: move AP block above CSS
cssAt = src.index("  /* ------------------------------------------------------------------ wiring into the page */")
apAt = src.index("  /* f0588: the colour pairs")
apEnd = src.index("\n  function install(g) {")
block = src[apAt:apEnd]
src = src[:apAt] + src[apEnd:]
src = src[:cssAt] + block + "\n" + src[cssAt:]

# 6. the painter: the list on #/approvals, the walk on #/approvals/<id>
sub(
    """      syncWalkRoute();
      const x = apCurrent();""",
    """      if (!st.route || !st.route.id) {
        const v0 = $("#view"), sc0 = v0.scrollTop;
        withFocus(() => { $("#pg-h").innerHTML = ""; $("#pg-body").innerHTML = '<div class="ap-root">' + A.list({ resp: AP.resp, err: AP.err, theme: AP.theme, project: AP.project, themes: TH.resp, units: UN, state: LIVE.state, now: Date.now() }) + "</div>"; });
        v0.scrollTop = sc0;
        return;
      }
      syncWalkRoute();
      const x = apCurrent();""",
)
# keys and the walk's moves only on the walk
sub("      if (!LIVE.on || st.view !== \"approvals\") return;\n      const w = doc.getElementById(\"modal\");", "      if (!LIVE.on || st.view !== \"approvals\" || !st.route || !st.route.id) return;\n      const w = doc.getElementById(\"modal\");")
# the page's tick keeps the days current
sub(
    """      $$("[data-lheard]").forEach(el => { const t = fmtDur(Date.now() - (+el.dataset.lheard) * 1000) + " ago"; if (el.textContent !== t) el.textContent = t; });""",
    """      $$("[data-lheard]").forEach(el => { const t = fmtDur(Date.now() - (+el.dataset.lheard) * 1000) + " ago"; if (el.textContent !== t) el.textContent = t; });
      $$("[data-ldays]").forEach(el => { const t = A.days(Date.now() - (+el.dataset.ldays) * 1000); if (el.textContent !== t) el.textContent = t; });""",
)
sub("  root.LiveApp = { make, install, MD_RULES, MD_CSS };", "  root.LiveApp = { make, install, MD_RULES, MD_CSS, AP_RULES, AP_CSS };")
open(sys.argv[2], "w", encoding="utf-8").write(src)
print("applied")
