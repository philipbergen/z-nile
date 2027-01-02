"use strict";
/* f0437 data layer of the app page (served by the live daemon at /live.js, loaded by one <script src> in index.html).
   f0578: one table (SURF) holds a live renderer per surface of the page's registry (SURFACES in index.html); over http a
   registered surface is painted from the daemon's facts and every other surface keeps its marked mock block. Opened from
   file:// nothing is fetched and nothing is live. If the page's global functions this layer replaces are missing, it says so
   in the badge and leaves the page alone.

   make(env) holds the pure renderers (state in, HTML out; every daemon string goes through env.esc). install(g) wires
   them into the page's globals. tests/tooling/app-live.node.js runs both against a stub document. */
(function (root) {
  /* ------------------------------------------------------------------ markdown (f0437 step 6)
     Ticket text is untrusted. mdMake(esc).render(text, opt) builds HTML from a fixed set of elements only: p h3-h6 ul ol li
     strong em code pre table thead tbody tr th td blockquote hr a br div span. The only attributes are `class` (fixed words),
     `start` and `value` (digits) and `href` (an in-app route built here from an id or a name that opt.known says exists). Every
     string from the text goes through esc (after visible(), which marks invisible characters). No raw html is interpreted; an
     outside address is shown as text and is never clickable. Nothing is dropped, cut or collapsed without a visible notice. The
     bounds are step counts, not clocks, and every regular expression run on text is linear (see the review in the ticket: a
     step budget does not bound a regular expression): block expressions only see lines up to blockLine long. */
  const MD_LIMITS = { input: 400000, line: 20000, blockLine: 2000, depth: 8, emph: 256, rows: 200, cols: 40, steps: 2000000, nodes: 20000 };
  /* the colour pairs the renderer defines, as data: the css is made from them and a test checks every pair for contrast in
     both themes. `mark` is the non-colour carrier that tells the thing apart without colour. */
  const MD_RULES = [
    { sel: ".md code", color: "--text", bg: "--surface-2", css: "font-family:var(--mono);font-size:.92em;padding:0 4px;border-radius:5px;overflow-wrap:anywhere", mark: "monospace" },
    { sel: ".md pre", color: "--text", bg: "--surface-2", css: "margin:6px 0;padding:10px 12px;border:1px solid var(--line);border-radius:10px;overflow-x:auto;overflow-wrap:normal;max-width:100%;tab-size:4", mark: "a box with a border" },
    { sel: ".md th", color: "--text", bg: "--surface-2", css: "text-align:left;border:1px solid var(--line);padding:4px 8px;vertical-align:top", mark: "bold" },
    { sel: ".md-note", color: "--text", bg: "--tint", css: "margin:8px 0;border:1px dashed var(--tint-line);border-radius:10px;padding:6px 10px", mark: "dashed border and the label text" },
    { sel: ".md-label", color: "--text", bg: "--tint", css: "display:block;font-size:12px;font-weight:700;margin-bottom:2px", mark: "the words: a note hidden in the document" },
    { sel: ".md-cut", color: "--back", bg: "--back-bg", css: "margin:6px 0;border:1px solid var(--back);border-radius:8px;padding:4px 10px;font-weight:600", mark: "border and the words of the notice" },
    { sel: ".md-addr", color: "--text", bg: "--surface-2", css: "font-family:var(--mono);font-size:.9em;padding:0 4px;border-radius:5px;overflow-wrap:anywhere", mark: "parentheses and monospace" },
    { sel: ".md-lang", color: "--text-2", bg: "--surface", css: "display:block;font-size:12px;font-family:var(--mono)", mark: "the words" },
    { sel: ".md-open", color: "--text-2", bg: "--surface", css: "display:block;font-size:12px", mark: "the words" },
    { sel: ".md", color: "--text", bg: "--surface", css: "min-width:0;overflow-wrap:anywhere", mark: "text" },
    { sel: ".md a", color: "--accent", bg: "--surface", css: "text-decoration:underline", mark: "underline" },
    { sel: ".md-miss", color: "--text", bg: "--surface", css: "border-bottom:1px dotted var(--text-2);cursor:help", mark: "dotted underline and the tooltip" },
    { sel: ".md blockquote", color: "--text-2", bg: "--surface", css: "margin:6px 0;padding:2px 12px;border-left:3px solid var(--line-ui)", mark: "left bar" },
  ];
  const MD_CSS = MD_RULES.map(r => r.sel + "{color:var(" + r.color + ");" + (r.sel === ".md pre" || r.sel === ".md code" || r.sel === ".md th" || r.sel === ".md-note" || r.sel === ".md-cut" || r.sel === ".md-addr" ? "background:var(" + r.bg + ");" : "") + r.css + "}").join("") +
    ".md p{margin:6px 0}.md h3,.md h4,.md h5,.md h6{margin:12px 0 4px}.md ul,.md ol{margin:4px 0;padding-left:22px}.md li{margin:2px 0}.md hr{border:0;border-top:1px solid var(--line);margin:10px 0}" +
    ".md pre code{background:transparent;padding:0;display:block;white-space:pre}.md-scroll{max-width:100%;overflow-x:auto;margin:6px 0}.md-scroll table{border-collapse:collapse;min-width:100%}.md td{border:1px solid var(--line);padding:4px 8px;vertical-align:top;min-width:12ch;overflow-wrap:break-word}.md th{font-weight:700;min-width:12ch;overflow-wrap:break-word}.md-fence{margin:6px 0}.md-fence pre{margin:2px 0}";

  const MD_ID = /^(?:[cfd]\d{4}|R\d{4})$/;
  const MD_NAME = /^[a-z0-9][a-z0-9-]{0,63}$/;
  /* the in-app address of a unit that is an id: the walk when the unit waits for approval (G30), else its detail view; null when
     the index does not hold it. Built only from a checked id and the route word, never from text. */
  function idHref(id, known) {
    if (typeof known !== "function" || !MD_ID.test(id)) return null;
    const kind = id[0] === "R" ? "raft" : "ticket";
    if (kind === "ticket" && known("approvals", id)) return "#/approvals/" + encodeURIComponent(id);
    return known(kind, id) ? "#/" + kind + "/" + encodeURIComponent(id) : null;
  }
  /* the in-app address of a link's target, or null. A target is an id or a route word and an id or name that opt.known says
     exists; any other address (and every other `#/...`) is not an in-app link. */
  function mdHref(dest, known) {
    if (typeof known !== "function") return null;
    let word = "", key = dest;
    const m = /^#\/(ticket|raft|approvals|tributary|project)\/([^\/?#]+)$/.exec(dest);
    if (m) { word = m[1]; key = m[2]; }
    let id = key;
    try { id = decodeURIComponent(key); } catch (e) { return null; }
    if (MD_ID.test(id)) {
      if (word === "tributary" || word === "project") return null;
      const kind = id[0] === "R" ? "raft" : "ticket";
      if (word && word !== "approvals" && word !== kind) return null;
      if (!word) return idHref(id, known);
      if (!known(word === "approvals" ? "approvals" : kind, id)) return null;
      return "#/" + (word === "approvals" ? "approvals" : kind) + "/" + encodeURIComponent(id);
    }
    if (word === "tributary" && MD_NAME.test(id) && known("tributary", id)) return "#/tributary/" + encodeURIComponent(id);
    if (word === "project" && MD_NAME.test(id) && known("project", id)) return "#/project/" + encodeURIComponent(id);
    return null;
  }

  function mdMake(esc) {
    const L = MD_LIMITS;
    const OVER = { over: true };
    const hex = n => "‹U+" + n.toString(16).toUpperCase().padStart(4, "0") + "›";
    /* every invisible or default-ignorable character becomes a visible mark: text cannot reorder, hide or smuggle. Newline and tab
       stay. A joiner between two pictographs, and a variation selector after a pictograph or a keycap base, stay unmarked so
       that emoji sequences read right; anywhere else they are marked. */
    const INVIS = /[\p{Cc}\p{Cf}\p{Co}\p{Cn}\p{Cs}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]/gu;
    const PICT = /^[\p{Extended_Pictographic}\u{1F3FB}-\u{1F3FF}]$/u;
    const cpBefore = (s, off) => { if (off <= 0) return -1; const lo = s.charCodeAt(off - 1); if (lo >= 0xDC00 && lo <= 0xDFFF && off >= 2) { const hi = s.charCodeAt(off - 2); if (hi >= 0xD800 && hi <= 0xDBFF) return s.codePointAt(off - 2); } return lo; };
    const cpAt = (s, off) => (off < s.length ? s.codePointAt(off) : -1);
    const isPict = cp => cp >= 0 && PICT.test(String.fromCodePoint(cp));
    /* review N7: where the browser can tell (Intl.Segmenter for grapheme clusters, the v flag for RGI_Emoji), a joiner or a variation selector
       stays unmarked only when its whole cluster is a real emoji; elsewhere the pictograph rule below is the fallback */
    const SEG = typeof Intl !== "undefined" && Intl.Segmenter ? new Intl.Segmenter(undefined, { granularity: "grapheme" }) : null;
    let RGI = null;
    try { RGI = new RegExp("^\\p{RGI_Emoji}$", "v"); } catch (e) { RGI = null; }
    const JOINERS = new RegExp("[" + String.fromCharCode(0x200D, 0xFE0F) + "]");
    function visible(s) {
      if (SEG && RGI && JOINERS.test(s)) {
        let out = "";
        for (const g of SEG.segment(s)) { const c = g.segment; out += JOINERS.test(c) && RGI.test(c) ? c : c.replace(INVIS, m => { const cc = m.codePointAt(0); return cc === 10 || cc === 9 ? m : hex(cc); }); }
        return out;
      }
      return s.replace(INVIS, (m, off) => {
        const c = m.codePointAt(0);
        if (c === 10 || c === 9) return m;
        if (c === 0x200D) {
          let p = cpBefore(s, off), back = off;
          while (p === 0xFE0F) { back -= 1; p = cpBefore(s, back); }
          if (isPict(p) && isPict(cpAt(s, off + 1))) return m;
        } else if (c === 0xFE0F) {
          const p = cpBefore(s, off);
          if (isPict(p) || ((p >= 48 && p <= 57 || p === 35 || p === 42) && cpAt(s, off + 1) === 0x20E3)) return m;
        }
        return hex(c);
      });
    }
    const decodeEntities = t => t.replace(/&(amp|lt|gt|quot|#39);/g, (_, e) => ({ amp: "&", lt: "<", gt: ">", quot: '"', "#39": "'" }[e]));
    const FENCE = /^( {0,3})(`{3,}|~{3,})(.*)$/;
    const FENCECLOSE = /^ {0,3}(`{3,}|~{3,})[ ]*$/;
    const HEAD = /^ {0,3}(#{1,6})(?:[ ]+(.*))?$/;
    const LISTMARK = /^( {0,3})([-*+]|\d{1,9}[.)])(?: |$)/;
    const QUOTE = /^ {0,3}>(?!=)/;
    const blank = s => !/\S/.test(s);
    /* a line over blockLine characters is a paragraph's text, never a block start: block expressions only see short lines */
    function leadW(l) { let c = 0; for (let i = 0; i < l.length; i++) { const ch = l[i]; if (ch === " ") c++; else if (ch === "\t") c += 4 - (c % 4); else break; } return c; }
    function norm(l) {
      if (l.indexOf("\t") < 0) return l;
      let i = 0, c = 0, out = "";
      while (i < l.length && (l[i] === " " || l[i] === "\t")) { if (l[i] === "\t") { const w = 4 - (c % 4); out += " ".repeat(w); c += w; } else { out += " "; c++; } i++; }
      return out + l.slice(i);
    }
    function stripCols(l, n) {
      let i = 0, c = 0;
      while (i < l.length && c < n) {
        const ch = l[i];
        if (ch === " ") { c++; i++; } else if (ch === "\t") { const w = 4 - (c % 4); if (c + w > n) return " ".repeat(c + w - n) + l.slice(i + 1); c += w; i++; } else break;
      }
      return l.slice(i);
    }
    /* block expressions only ever see the first blockLine characters of a line: a marker is at the start, so a long list item or
       heading is still one, and what follows the marker is cut from the whole line, not from what the expression saw */
    const bl = l => norm(l);
    const H = b => (b.length > L.blockLine ? b.slice(0, L.blockLine) : b);
    const QUOTEH = b => QUOTE.test(H(b));
    /* the window decides the KIND of a line (a list marker followed by a space), never what text it holds: the content and the
       spaces before it are read from the whole line. Returns [line, indent, marker, spaces, content] (spaces and content
       undefined for an empty item). */
    const LISTH = b => {
      const m = LISTMARK.exec(H(b));
      if (!m) return null;
      const after = b.slice(m[1].length + m[2].length);
      let sp = 0; while (sp < after.length && after[sp] === " ") sp++;
      return sp === after.length ? [b, m[1], m[2], undefined, undefined] : [b, m[1], m[2], after.slice(0, sp), after.slice(sp)];
    };
    const tailAfter = (b, m, k) => (m[k] === undefined ? "" : b.slice(H(b).length - m[k].length));
    function fenceOpen(b) {
      const m = FENCE.exec(H(b));
      if (!m) return null;
      const info = b.slice(m[1].length + m[2].length).trim(); // the whole line: the window never cuts an info string
      if (m[2][0] === "`" && info.indexOf("`") >= 0) return null;
      return { indent: m[1].length, ch: m[2][0], len: m[2].length, info };
    }
    function fenceClose(b, f) { const tb = b.trimEnd(); if (tb.length > L.blockLine) return false; const m = FENCECLOSE.exec(tb); return !!m && m[1][0] === f.ch && m[1].length >= f.len; }
    function isHr(b) {
      const m = /^ {0,3}([-*_])/.exec(b);
      if (!m) return false;
      let n = 0;
      for (let i = 0; i < b.length; i++) { const c = b[i]; if (c === m[1]) n++; else if (c !== " ") return false; }
      return n >= 3;
    }
    function isDelim(b) {
      let s = b.trim();
      if (s[0] === "|") s = s.slice(1);
      if (s.length && s[s.length - 1] === "|") s = s.slice(0, -1);
      if (!s.length) return false;
      const cells = s.split("|");
      for (const c of cells) { const t = c.trim(); if (!/^:?-+:?$/.test(t)) return false; }
      return true;
    }
    const isWord = c => c !== undefined && /[A-Za-z0-9_]/.test(c);
    const isPath = c => c !== undefined && /[\/\\.]/.test(c);

    let renders = 0;
    function render(src, opt) {
      renders++;
      opt = opt || {};
      const st = { steps: 0, nodes: 0, cuts: 0, notes: 0, flat: 0, elements: {}, free: false, longs: [] };
      const tick = n => { st.steps += n; if (!st.free && st.steps > L.steps) throw OVER; };
      const node = tag => { st.nodes++; st.elements[tag] = (st.elements[tag] || 0) + 1; if (!st.free && st.nodes > L.nodes) throw OVER; };
      const cut = msg => { st.cuts++; node("p"); return '<p class="md-cut">' + esc(msg) + "</p>"; };
      let text = String(src == null ? "" : src);
      let tail = "";
      if (text.length > L.input) {
        const cps = Array.from(text);
        if (cps.length > L.input) {
          const keep = L.input - 200;
          tail = cut("Text cut here: the first " + keep + " of " + cps.length + " characters are shown; the rest is in the ticket file.");
          text = cps.slice(0, keep).join("");
        }
      }
      text = visible(text.replace(/\r\n?/g, "\n"));
      const lines = text.split("\n");
      let at = 0; // the top-level line the current block began at
      /* ---- inline */
      /* the code spans of s, found first so that no other delimiter ever opens or closes inside one */
      function codeSpans(s) {
        const spans = [], noClose = {};
        let i = 0;
        while (i < s.length) {
          const q = s.indexOf("`", i);
          if (q < 0) break;
          let r = q; while (s[r] === "`") r++;
          tick(r - i);
          if (q > 0 && s[q - 1] === "\\") { i = q + 1; continue; }
          const n = r - q;
          if (noClose[n]) { i = r; continue; }
          let k = r, close = -1;
          while (k < s.length) {
            const x = s.indexOf("`", k);
            if (x < 0) { tick(s.length - k); break; }
            tick(x - k + 1);
            let y = x; while (s[y] === "`") y++;
            if (y - x === n) { close = x; break; }
            k = y;
          }
          if (close < 0) { noClose[n] = true; i = r; continue; }
          spans.push({ a: q, b: close + n, n, inner: s.slice(r, close) });
          i = close + n;
        }
        return spans;
      }
      function spanAt(spans, pos) {
        let lo = 0, hi = spans.length - 1;
        while (lo <= hi) { const mid = (lo + hi) >> 1; if (spans[mid].b <= pos) lo = mid + 1; else if (spans[mid].a > pos) hi = mid - 1; else return mid; }
        return -1;
      }
      /* ---- f0437 slice 2: ids and tributary names in running text. Linear: every character is ticked. An id is `[cfd]` or `R` and four
         digits, bounded on both sides by anything that is not a letter, digit or underscore (the lead's ruling, 2026-11-24, G58):
         `c0250-c0306`, `c0250/c0306`, `R0100/5/c0277`, `c0250.md` and `(c0250)` link every id. It links when opt.known says the index
         holds it, and is marked (a dotted underline and a tooltip) when it does not and opt.missing says there is an index. No id
         links inside a URL (a `scheme:` token to the next white space) or a token holding `@`, inside link text, or inside a longer
         token (`xc0250`, `c0250c0306`). Ids inside inline code link too; code keeps its text. A tributary name links only directly
         after the word tributary or theme (any case, a colon or quotes allowed), or when it is hyphenated and a theme's exactly; never
         in code (79 of 80 such links on the real tracker were ordinary words). Nothing is read into an href but a checked id or name. */
      const known = typeof opt.known === "function" ? opt.known : null;
      const linkProjects = opt.linkProjects === true;
      const isRun = c => c !== undefined && ((c >= "a" && c <= "z") || (c >= "A" && c <= "Z") || (c >= "0" && c <= "9") || c === "_" || c === "-");
      const WORDCH = /[\p{L}\p{N}\p{M}_]/u;
      const touchBefore = (s, i) => { const cp = cpBefore(s, i); return cp >= 0 && WORDCH.test(String.fromCodePoint(cp)); };
      const touchAfter = (s, j) => j < s.length && WORDCH.test(String.fromCodePoint(s.codePointAt(j)));
      const idShape = r => r.length === 5 && (r[0] === "c" || r[0] === "f" || r[0] === "d" || r[0] === "R") && r[1] >= "0" && r[1] <= "9" && r[2] >= "0" && r[2] <= "9" && r[3] >= "0" && r[3] <= "9" && r[4] >= "0" && r[4] <= "9";
      const isWs = c => c === " " || c === "\n" || c === "\t" || c === "\r";
      const SCHEMES = ["http", "https", "mailto", "file", "ftp", "sftp", "ssh", "git", "data", "javascript", "tel", "ws", "wss"];
      /* the characters of every white-space-delimited token that holds an `@`, from the start of any `scheme://` or known `scheme:` inside it
         (after any punctuation: `{https://x/c0250}`, `foo,https://...`, `URL:https://...`) to the token's end: one pass, each token read once,
         the colons of a token found while it is read. null when the text has no `@` and no `:`. The map is made once per text and handed
         down, with an offset, to emphasis and code inside it. */
      function blocked(s) {
        if (s.indexOf("@") < 0 && s.indexOf(":") < 0) return null;
        const n = s.length, m = new Uint8Array(n);
        tick(n);
        let i = 0;
        while (i < n) {
          if (isWs(s[i])) { i++; continue; }
          let j = i, at = false;
          const colons = [];
          while (j < n && !isWs(s[j])) { if (s[j] === "@") at = true; else if (s[j] === ":") colons.push(j); j++; }
          if (at) m.fill(1, i, j);
          else {
            for (const c of colons) {
              let b = c; while (b > i && c - b < 32 && /[A-Za-z0-9+.-]/.test(s[b - 1])) b--;
              if (b < c && (s.slice(c + 1, c + 3) === "//" || SCHEMES.indexOf(s.slice(b, c).toLowerCase()) >= 0)) { m.fill(1, b, j); break; }
            }
          }
          i = j;
        }
        return m;
      }
      const aTag = (href, inner) => { node("a"); return '<a href="' + esc(href) + '">' + inner + "</a>"; };
      const idHtml = (id, ctx) => {
        if (opt.selfId && id === opt.selfId) return null;
        const href = idHref(id, known);
        if (href) return aTag(href, esc(id));
        if (typeof opt.missing === "string" && opt.missing) { node("span"); return '<span class="md-miss" title="' + esc(opt.missing) + '">' + esc(id) + "</span>"; }
        return null;
      };
      /* the word before position i inside [a, i): tributary, theme, or project, in any case, after spaces, a colon or quotes */
      const afterWordKind = (s, a, i) => {
        let k = i; while (k > a && (s[k - 1] === '"' || s[k - 1] === "'")) k--;
        while (k > a && s[k - 1] === " ") k--;
        if (k > a && s[k - 1] === ":") { k--; while (k > a && s[k - 1] === " ") k--; }
        if (k === i) return "";
        let e = k; while (e > a && isRun(s[e - 1])) e--;
        tick(i - e); // the separators and the word, each read once
        const w = s.slice(e, k).toLowerCase();
        if (w === "project") return "project";
        if (w === "tributary" || w === "theme") return "tributary";
        return "";
      };
      function plain(s, a, b, ctx, bm) {
        if (!known || ctx.noIds) return esc(s.slice(a, b));
        let out = "", ps = a, i = a;
        while (i < b) {
          if (!isRun(s[i])) { tick(1); i++; continue; }
          let j = i; while (j < b && isRun(s[j])) j++;
          tick(j - i);
          let p = i;
          for (let q = i; q <= j; q++) {
            if (q !== j && s[q] !== "-") continue;
            if (q - p === 5 && idShape(s.slice(p, q)) && !touchBefore(s, p) && !touchAfter(s, q) && !(bm && bm[p])) {
              const html = idHtml(s.slice(p, q), ctx);
              if (html !== null) { if (p > ps) out += esc(s.slice(ps, p)); out += html; ps = q; }
            }
            p = q + 1;
          }
          if (!ctx.idsOnly && ps <= i && j - i <= 64) {
            const run = s.slice(i, j);
            if (MD_NAME.test(run) && !(i > 0 && isRun(s[i - 1])) && !touchBefore(s, i) && !touchAfter(s, j) && !(bm && bm[i])) {
              const aw = afterWordKind(s, a, i);
              if (linkProjects && aw === "project" && known("project", run)) {
                if (i > ps) out += esc(s.slice(ps, i));
                out += aTag("#/project/" + encodeURIComponent(run), esc(run)); ps = j;
              } else if (known("tributary", run) && (aw === "tributary" || run.indexOf("-") >= 0)) {
                if (i > ps) out += esc(s.slice(ps, i));
                out += aTag("#/tributary/" + encodeURIComponent(run), esc(run)); ps = j;
              } else if (linkProjects && known("project", run)) {
                if (i > ps) out += esc(s.slice(ps, i));
                out += aTag("#/project/" + encodeURIComponent(run), esc(run)); ps = j;
              }
            }
          }
          i = j;
        }
        if (b > ps) out += esc(s.slice(ps, b));
        return out;
      }
      function inline(s, depth, ctx, bmIn) {
        if (s.length > L.line) { node("span"); st.longs.push(s.length); return esc(s); }
        const spans = codeSpans(s);
        const bm = bmIn !== undefined ? bmIn : known && !ctx.noIds ? blocked(s) : null;
        let out = "", i = 0, ps = 0;
        const flush = to => { if (to > ps) out += plain(s, ps, to, ctx, bm); };
        while (i < s.length) {
          tick(1);
          const c = s[i];
          if (c === "\\") {
            const n = s[i + 1];
            if (n === "\n") { flush(i); node("br"); out += "<br>"; i += 2; ps = i; continue; }
            if (n !== undefined && /[!-\/:-@\[-`{-~]/.test(n)) { flush(i); out += esc(n); i += 2; ps = i; continue; }
            i++; continue;
          }
          if (c === "\n") {
            const piece = s.slice(ps, i);
            let e = piece.length; while (e > 0 && piece[e - 1] === " ") e--;
            if (piece.length - e >= 2) { out += plain(s, ps, ps + e, ctx, bm); node("br"); out += "<br>"; } else out += plain(s, ps, i, ctx, bm) + " ";
            i++; ps = i; continue;
          }
          if (c === "`") {
            const si = spanAt(spans, i);
            if (si >= 0 && spans[si].a === i) {
              flush(i);
              const sp = spans[si];
              let code = sp.inner.replace(/\n/g, " ");
              if (code.length > 2 && code[0] === " " && code[code.length - 1] === " " && /\S/.test(code)) code = code.slice(1, -1);
              node("code");
              let cb = null;
              if (known && !ctx.noIds) {
                cb = blocked(code);
                if (bm) { const off = sp.a + sp.n + (code.length < sp.inner.length ? 1 : 0), pm = bm.subarray(off, off + code.length), merged = new Uint8Array(code.length); tick(code.length); for (let x = 0; x < code.length; x++) merged[x] = pm[x] | (cb ? cb[x] : 0); cb = merged; }
              }
              const codeHtml = "<code>" + (known && !ctx.noIds ? plain(code, 0, code.length, { idsOnly: true }, cb) : esc(code)) + "</code>";
              out += codeHtml;
              i = sp.b; ps = i; continue;
            }
            while (s[i] === "`") i++;
            continue;
          }
          if (c === "*" && depth < L.depth) {
            let j = i; while (s[j] === "*") j++;
            const run = j - i, after = s[j], before = s[i - 1];
            const canOpen = run <= 3 && after !== undefined && /\S/.test(after) && !(isWord(before) && isWord(after)) && !(isPath(before) && (isWord(after) || isPath(after)));
            if (canOpen && ctx.emph.n < L.emph) {
              ctx.emph.n++;
              let pos = j, close = -1;
              while (pos < s.length) {
                const q = s.indexOf("*", pos);
                if (q < 0) { tick(s.length - pos); break; }
                tick(q - pos + 1);
                const sp = spanAt(spans, q);
                if (sp >= 0) { pos = spans[sp].b; continue; }
                let r = q; while (s[r] === "*") r++;
                const pb = s[q - 1], na = s[r];
                if (r - q === run && q > j && /\S/.test(pb) && pb !== "\\" && !(isWord(pb) && isWord(na)) && !(isPath(pb) && (isWord(na) || isPath(na)))) { close = q; break; }
                pos = r;
              }
              if (close >= 0) {
                flush(i);
                const inner = inline(s.slice(j, close), depth + 1, ctx, bm ? bm.subarray(j, close) : bm);
                if (run === 1) { node("em"); out += "<em>" + inner + "</em>"; }
                else if (run === 2) { node("strong"); out += "<strong>" + inner + "</strong>"; }
                else { node("strong"); node("em"); out += "<strong><em>" + inner + "</em></strong>"; }
                i = close + run; ps = i; continue;
              }
            }
            i = j; continue;
          }
          if (c === "[" && !ctx.noLink) {
            let d = 0, k = i;
            for (; k < s.length; k++) {
              if (s[k] === "\\") { k++; continue; }
              if (s[k] === "[") d++;
              else if (s[k] === "]") { d--; if (d === 0) break; }
              if (d > 3) { k = s.length; break; }
            }
            tick(k - i + 1);
            if (k < s.length && s[k + 1] === "(") {
              const m = /^\(([^()\n]{0,2000})\)/.exec(s.slice(k + 1, k + 2004));
              if (m) {
                flush(i);
                const label = s.slice(i + 1, k), address = m[1].trim(), token = address.split(/\s+/)[0] || "";
                const innerHtml = inline(label, depth + 1, { emph: ctx.emph, noLink: true, noIds: true });
                let href = address === token ? mdHref(token, opt.known) : null;
                /* a label that is an id never links to another unit: the text and the target would disagree */
                const shown = decodeEntities(innerHtml.replace(/<[^>]*>/g, "")).replace(/\u2039U\+[0-9A-F]+\u203A/g, "").trim(); /* the text the reader sees */
                const idLabel = MD_ID.test(shown) ? shown : MD_ID.test(label.trim()) ? label.trim() : "";
                if (href && idLabel) { let tail = ""; try { tail = decodeURIComponent(href.slice(href.lastIndexOf("/") + 1)); } catch (e) { tail = ""; } if (tail !== idLabel) href = null; }
                if (href) {
                  node("a"); out += '<a href="' + esc(href) + '">' + innerHtml + "</a>";
                  node("span"); out += label.trim() !== token ? ' <span class="md-addr">(' + esc(token) + ")</span>" : ' <span class="md-addr">' + esc(token) + "</span>";
                } else {
                  out += innerHtml;
                  if (label.trim() !== address) { node("span"); out += ' <span class="md-addr">(' + esc(address) + ")</span>"; }
                  else { node("span"); out += ' <span class="md-addr">' + esc(address) + "</span>"; }
                }
                i = k + 1 + m[0].length; ps = i; continue;
              }
            }
            i++; continue;
          }
          i++;
        }
        flush(s.length);
        return out;
      }
      const para = (s, depth) => {
        node("p");
        const before = st.longs.length, body = inline(s, depth, { emph: { n: 0 }, noLink: false });
        const notice = st.longs.length > before ? cut("This paragraph is too long to format; shown unformatted: " + st.longs[before] + " characters.") : "";
        if (notice) st.longs.length = before;
        return notice + "<p>" + body + "</p>";
      };
      /* ---- tables */
      function splitRow(line) {
        tick(line.length);
        let s = line.trim();
        if (s[0] === "|") s = s.slice(1);
        if (s.length && s[s.length - 1] === "|" && s[s.length - 2] !== "\\") s = s.slice(0, -1);
        const spans = s.indexOf("`") >= 0 ? codeSpans(s) : [];
        const cells = []; let cur = "";
        for (let i = 0; i < s.length; i++) {
          const si = spans.length ? spanAt(spans, i) : -1;
          if (si >= 0 && spans[si].a === i) { cur += s.slice(spans[si].a, spans[si].b).replace(/\\\|/g, "|"); i = spans[si].b - 1; continue; }
          const c = s[i];
          if (c === "\\" && s[i + 1] === "|") { cur += "|"; i++; continue; }
          if (c === "|") { cells.push(cur.trim()); cur = ""; continue; }
          cur += c;
        }
        cells.push(cur.trim());
        return cells;
      }
      const isTableAt = (ls, B, i) => i + 1 < ls.length && ls[i].indexOf("|") >= 0 && isDelim(B[i + 1]) && splitRow(ls[i]).length === splitRow(ls[i + 1]).length;
      function table(ls, B, i, depth) {
        let joined = 0;
        const cellsOf = row => { const c = splitRow(row); if (c.length > L.cols) { joined = Math.max(joined, c.length - (L.cols - 1)); const keep = c.slice(0, L.cols - 1); keep.push(c.slice(L.cols - 1).join(" | ")); return keep; } return c; };
        const cell = (tag, t) => { node(tag); return "<" + tag + ">" + inline(t, depth + 1, { emph: { n: 0 }, noLink: false }) + "</" + tag + ">"; };
        node("div"); node("table"); node("thead"); node("tr");
        let out = '<div class="md-scroll"><table><thead><tr>' + cellsOf(ls[i]).map(c => cell("th", c)).join("") + "</tr></thead>";
        let j = i + 2, rows = "", n = 0;
        while (j < ls.length && !blank(ls[j]) && ls[j].indexOf("|") >= 0) {
          if (n >= L.rows) break;
          node("tr"); rows += "<tr>" + cellsOf(ls[j]).map(c => cell("td", c)).join("") + "</tr>"; n++; j++;
        }
        if (rows) { node("tbody"); out += "<tbody>" + rows + "</tbody>"; }
        out += "</table></div>";
        if (joined) out += cut("Columns past " + L.cols + ": " + joined + " columns are joined into the last cell.");
        if (j < ls.length && !blank(ls[j]) && ls[j].indexOf("|") >= 0) {
          const rest = []; while (j < ls.length && !blank(ls[j]) && ls[j].indexOf("|") >= 0) { rest.push(ls[j]); j++; }
          node("pre"); node("code");
          out += cut("Table cut after " + L.rows + " rows: the " + rest.length + " rows that follow are shown as text.") + '<pre class="md-rest"><code>' + esc(rest.join("\n")) + "</code></pre>";
        }
        return [out, j];
      }
      /* ---- blocks */
      /* the closer of every comment is found once per line array (one linear pass), not once per question asked: the first line at or
         after each line that holds a closing mark, and where. Each answer is remembered. */
      const noteInfo = new WeakMap();
      const noteEnd = (ls, i) => {
        let info = noteInfo.get(ls);
        if (!info) { info = { memo: new Array(ls.length), nextClose: null, pos: null }; noteInfo.set(ls, info); }
        if (info.memo[i] !== undefined) return info.memo[i];
        const s = ls[i];
        let a = 0; while (a < s.length && (s[a] === " " || s[a] === "\t")) a++;
        let res = -1;
        if (s.slice(a, a + 4) === "<!--") {
          let k = s.indexOf("-->", a + 4), e = i;
          if (k < 0) {
            if (!info.nextClose) {
              tick(ls.length);
              info.nextClose = new Array(ls.length + 1); info.pos = new Array(ls.length); info.nextClose[ls.length] = -1;
              for (let j = ls.length - 1; j >= 0; j--) { info.pos[j] = ls[j].indexOf("-->"); tick(ls[j].length); info.nextClose[j] = info.pos[j] >= 0 ? j : info.nextClose[j + 1]; }
            }
            e = info.nextClose[i + 1]; k = e >= 0 ? info.pos[e] : -1;
          }
          if (k >= 0 && e >= 0) res = blank(ls[e].slice(k + 3)) ? e : -1;
        }
        tick(s.length);
        info.memo[i] = res;
        return res;
      };
      const headOf = b => { const m = HEAD.exec(H(b)); return m && m[2] !== undefined ? { level: m[1].length, text: tailAfter(b, m, 2).trim() } : null; };
      const startsBlock = (ls, B, i) => { const b = B[i]; tick(b.length); return !!fenceOpen(b) || !!headOf(b) || isHr(b) || QUOTEH(b) || LISTH(b) || (ls[i].indexOf("|") >= 0 && isTableAt(ls, B, i)) || noteEnd(ls, i) >= 0; };
      function blocks(ls, depth) {
        if (depth >= L.depth) {
          st.flat++; node("pre"); node("code");
          return cut("Nesting deeper than " + L.depth + " levels: " + ls.length + (ls.length === 1 ? " line is" : " lines are") + " shown as plain text.") + '<pre class="md-flat"><code>' + esc(ls.join("\n")) + "</code></pre>";
        }
        { let n = ls.length; for (const l of ls) n += l.length; tick(n); } // work: every character of every line, at every nesting level
        const B = ls.map(bl);
        let out = "", i = 0;
        while (i < ls.length) {
          tick(1);
          if (depth === 0) at = i;
          const raw = ls[i], b = B[i];
          if (blank(raw)) { i++; continue; }
          let m;
          const fo = fenceOpen(b);
          if (fo) {
            const body = []; let j = i + 1, closed = false;
            while (j < ls.length) { tick(1); if (fenceClose(B[j], fo)) { closed = true; break; } body.push(stripCols(ls[j], fo.indent)); j++; }
            node("div"); node("pre"); node("code");
            out += '<div class="md-fence">' + (fo.info ? (node("span"), '<span class="md-lang">' + esc(fo.info) + "</span>") : "") + "<pre><code>" + esc(body.join("\n")) + "</code></pre>" + (closed ? "" : (node("span"), '<span class="md-open">No closing fence: the rest of the text is shown as code.</span>')) + "</div>";
            i = closed ? j + 1 : j; continue;
          }
          const ne = noteEnd(ls, i);
          if (ne >= 0) {
            st.notes++; node("div"); node("span"); node("pre"); node("code");
            out += '<div class="md-note"><span class="md-label">A note hidden in the document:</span><pre><code>' + esc(ls.slice(i, ne + 1).join("\n").trim()) + "</code></pre></div>";
            i = ne + 1; continue;
          }
          if ((m = headOf(b))) {
            const tag = "h" + Math.min(6, m.level + 2); node(tag);
            out += "<" + tag + ">" + inline(m.text, depth + 1, { emph: { n: 0 }, noLink: true }) + "</" + tag + ">"; i++; continue;
          }
          if (isHr(b)) { node("hr"); out += "<hr>"; i++; continue; }
          if (QUOTEH(b)) {
            const q = []; while (i < ls.length && QUOTEH(B[i])) { tick(1); q.push(B[i].replace(/^ {0,3}> ?/, "")); i++; }
            node("blockquote"); out += "<blockquote>" + blocks(q, depth + 1) + "</blockquote>"; continue;
          }
          if (raw.indexOf("|") >= 0 && isTableAt(ls, B, i)) { const r = table(ls, B, i, depth); out += r[0]; i = r[1]; continue; }
          if ((m = LISTH(b))) {
            const ordered = /\d/.test(m[2][0]);
            const kindKey = ordered ? m[2].slice(-1) : m[2];
            const base = m[1].length;
            let items = "", first = true, startNum = ordered ? parseInt(m[2], 10) : 1, prevNum = startNum - 1;
            while (i < ls.length) {
              tick(1);
              const mm = LISTH(B[i]);
              if (!mm) break;
              const od = /\d/.test(mm[2][0]), key = od ? mm[2].slice(-1) : mm[2], ind = mm[1].length;
              if (od !== ordered || key !== kindKey || ind < base || (!first && ind >= base + 4)) break;
              first = false;
              const sp = mm[3] ? mm[3].length : 1;
              const off = ind + mm[2].length + (sp >= 5 || !mm[4] ? 1 : sp);
              const body = [mm[4] || ""];
              let fs = null;
              { const o = fenceOpen(bl(body[0])); if (o) fs = o; }
              let j = i + 1;
              while (j < ls.length) {
                tick(1);
                const l = ls[j];
                if (fs) { // inside a fence the item goes on whatever the indent, a blank line included
                  const s2 = stripCols(l, off);
                  body.push(s2);
                  if (fenceClose(bl(s2), fs)) fs = null;
                  j++; continue;
                }
                if (blank(l)) {
                  let k = j + 1; while (k < ls.length && blank(ls[k])) k++;
                  if (k < ls.length && leadW(ls[k]) >= off) { for (let z = j; z < k; z++) body.push(""); j = k; continue; }
                  break;
                }
                const lead = leadW(l);
                if (lead >= off) {
                  const s2 = stripCols(l, off);
                  body.push(s2);
                  const o = fenceOpen(bl(s2)); if (o) fs = o;
                  j++; continue;
                }
                if (LISTH(B[j])) break;
                if (!blank(body[body.length - 1]) && !fenceOpen(B[j]) && !headOf(B[j]) && !isHr(B[j]) && !QUOTEH(B[j])) { body.push(l.trim()); j++; continue; }
                break;
              }
              let inner = blocks(body, depth + 1);
              if (inner.slice(0, 3) === "<p>" && inner.slice(-4) === "</p>" && inner.indexOf("</p>") === inner.length - 4) inner = inner.slice(3, -4);
              node("li");
              let attr = "";
              if (ordered) { const num = parseInt(mm[2], 10); if (num !== prevNum + 1) attr = ' value="' + String(num) + '"'; prevNum = num; }
              items += "<li" + attr + ">" + inner + "</li>";
              i = j;
              while (i < ls.length && blank(ls[i])) { const nx = i + 1; if (nx < ls.length && LISTH(B[nx])) { i = nx; break; } break; }
            }
            if (ordered) { node("ol"); out += "<ol" + (startNum !== 1 ? ' start="' + String(startNum) + '"' : "") + ">" + items + "</ol>"; }
            else { node("ul"); out += "<ul>" + items + "</ul>"; }
            continue;
          }
          if (leadW(b) >= 4) {
            const code = [];
            while (i < ls.length && ((!blank(ls[i]) && leadW(B[i]) >= 4) || (blank(ls[i]) && i + 1 < ls.length && !blank(ls[i + 1]) && leadW(B[i + 1]) >= 4))) { tick(1); code.push(stripCols(ls[i], 4)); i++; }
            node("pre"); node("code"); out += "<pre><code>" + esc(code.join("\n")) + "</code></pre>"; continue;
          }
          const pl = [raw.replace(/^[ \t]+/, "")]; i++;
          while (i < ls.length && !blank(ls[i]) && !startsBlock(ls, B, i)) { tick(1); pl.push(ls[i].replace(/^[ \t]+/, "")); i++; }
          out += para(pl.join("\n"), depth);
        }
        return out;
      }
      let html = "", over = false, spent = 0;
      try { html = blocks(lines, 0); }
      catch (e) {
        if (e !== OVER) throw e;
        /* the budget or the element cap ran out: the blocks before the one in progress are rebuilt (they fitted before), and the
           rest is shown as escaped text with a notice. Nothing throws from here on. */
        over = true; spent = Math.min(st.steps, L.steps);
        st.free = true; st.steps = 0; st.nodes = 0; st.elements = {}; st.cuts = 0; st.notes = 0; st.flat = 0;
        const rest = lines.slice(at).join("\n");
        html = blocks(lines.slice(0, at), 0);
        html += cut("The text is too large to format: from here on " + (lines.length - at) + ((lines.length - at) === 1 ? " line is" : " lines are") + " shown as plain text.") + '<pre class="md-rest"><code>' + esc(rest) + "</code></pre>";
      }
      st.free = true;
      for (const n of st.longs) html += cut("A heading or cell is too long to format; shown unformatted: " + n + " characters.");
      node("div");
      return { html: '<div class="md">' + html + tail + "</div>", over, steps: over ? spent : st.steps, nodes: st.nodes, cuts: st.cuts + (over && tail ? 1 : 0), notes: st.notes, flat: st.flat, elements: st.elements };
    }
    /* the one way the page uses the renderer: whatever goes wrong, the escaped source is shown with a visible notice */
    const cache = new Map(); let cacheChars = 0;
    function safe(text, opt) {
      /* memoised per section text and, when ids are linked, per index signature (opt.sig): a repaint renders nothing again, and a new
         index renders again. A link context with no signature is never cached. */
      const key = typeof text !== "string" ? null : !opt ? text : typeof opt.sig === "string" ? opt.sig + "\u0000" + text : null;
      if (key !== null && cache.has(key)) return cache.get(key);
      try {
        const html = render(text, opt).html;
        if (key !== null && key.length <= 600000) {
          cache.set(key, html); cacheChars += key.length + html.length;
          while (cacheChars > 16000000 || cache.size > 400) { const old = cache.keys().next().value; cacheChars -= old.length + cache.get(old).length; cache.delete(old); }
        }
        return html;
      }
      catch (e) {
        let src = "";
        try { src = visible(String(text == null ? "" : text)); } catch (e2) { src = ""; }
        return '<div class="md"><p class="md-cut">This text could not be formatted; it is shown as plain text.</p><pre class="md-rest"><code>' + esc(src) + "</code></pre></div>";
      }
    }
    return { render, safe, visible, hrefOf: mdHref, idHref, LIMITS: MD_LIMITS, get renders() { return renders; }, get cacheChars() { return cacheChars; } };
  }

  /* ------------------------------------------------------------------ pure renderers */
  function make(env) {
    const { esc, mono, ic, WSTATE, fmtDur, ptTime, pl } = env;
    const md = mdMake(esc);
    const since = sec => fmtDur(env.now() - sec * 1000);
    const pt = sec => ptTime(sec * 1000) + " PT";
    const num = n => (Number.isFinite(+n) ? +n : 0);

    const caps = w => (w.can && w.can.length
      ? w.can.map(c => '<span class="chip c-alias" title="' + tx("can deliver " + c) + '">' + tx(c) + "</span>").join("")
      : '<span class="chip c-none">no capabilities declared</span>');
    function now(w) {
      const h = w.holds;
      /* the daemon calls a worker whose process lives but who said nothing for a while "lost": nobody is lost while its process lives */
      if (w.state === "lost") {
        const q = pt(num(w.lost_since || w.heard));
        return h ? '<p class="now"><strong>Working, quiet since ' + q + ".</strong> Still holds " + idLink(h.unit) + " (" + tx(h.activity) + ") since " + pt(num(h.since)) + ". Nobody else can take it; if it is gone, free it with <code>./zn live release --worker " + tx(w.id) + "</code>.</p>"
          : '<p class="now"><strong>Quiet since ' + q + ".</strong> It holds nothing.</p>";
      }
      if (h) {
        return '<p class="now"><strong>Working</strong> on ' + tx(h.activity) + " for " + idLink(h.unit) + (h.step ? " (" + tx(h.step) + ")" : "") + '</p><p class="elapsed">' + ic("clock") +
          '<span data-lsince="' + num(h.since) + '">' + since(num(h.since)) + "</span> so far, since " + pt(num(h.since)) + '</p><div class="bar" aria-hidden="true"><i></i></div>';
      }
      return '<p class="now"><strong>Idle</strong> and ready for work it can deliver.</p><p class="elapsed">' + ic("moon") + 'registered <span data-lsince="' + num(w.started) + '">' + since(num(w.started)) + "</span> ago, at " + pt(num(w.started)) + "</p>";
    }
    function card(w) {
      const S = WSTATE[w.state === "lost" && w.holds ? "working" : w.state] || WSTATE.idle;
      return '<li><article class="wcard s-' + tx(w.state) + '" aria-label="' + tx(w.id + ", " + S[2]) + '"><div class="wc-h"><div class="wc-id"><span class="cliav" aria-hidden="true">' + tx(String(w.cli).slice(0, 2).toUpperCase()) +
        '</span><div><h3>' + tx(w.id) + '</h3><p class="wc-cli">' + tx(w.cli + " CLI, " + w.mode + (w.account ? ", account " + w.account : "") + (w.stop ? ", asked to stop" : "")) + '</p></div></div><span class="chip ' + S[0] + '">' + ic(S[1]) + S[2] + "</span></div>" +
        now(w) + '<dl class="wmeta"><div><dt>Last heard</dt><dd><span data-lheard="' + num(w.heard) + '">' + since(num(w.heard)) + " ago</span></dd></div></dl>" +
        '<div class="caps" role="group" aria-label="What it can deliver">' + caps(w) + "</div></article></li>";
    }
    const empty = () => '<div class="lv-empty"><h2>No workers are registered.</h2><p class="muted">A worker registers when it starts. To add one by hand: <code>./zn live register --cli claude --pid &lt;pid&gt;</code>. This page updates by itself when one does.</p></div>';
    function claims(cs) {
      return '<section class="lv-claims" aria-labelledby="lvc"><h2 id="lvc">Claims <span class="count">' + cs.length + "</span></h2>" + (cs.length
        ? '<ul class="steps">' + cs.map(c => "<li><span>" + idLink(c.unit) + " " + tx(c.activity) + " held by " + monoV(c.worker) + '</span><span class="muted">since ' + pt(num(c.since)) + ", " + '<span data-lsince="' + num(c.since) + '">' + since(num(c.since)) + "</span></span></li>").join("") + "</ul>"
        : '<p class="muted">Nothing is claimed.</p>') + "</section>";
    }
    function header(state) {
      const ws = state ? state.workers : [];
      const n = s => ws.filter(w => w.state === s).length;
      const sub = state ? pl(n("working"), "worker") + " working, " + n("idle") + " idle, " + n("lost") + " lost. Every row is the live daemon's own record of registrations, claims and heartbeats." : "Waiting for the live daemon…";
      return '<div class="pg-t"><h1>Workers</h1><p class="muted">' + tx(sub) + '</p></div><div class="simbar"><span class="sim-state live"><span class="live-dot" aria-hidden="true"></span>Live</span></div>';
    }
    const UNREACHABLE = "Cannot reach the live daemon. It stopped or restarted: run ./zn app for its new address.";
    /* the part of the Workers view that is real: the cards and the claims (the queue panel beside it is still simulated) */
    function body(state, err, linkArgs) {
      return withLinks(linkArgs ? linkCtx(linkArgs) : null, () => bodyOf(state, err));
    }
    function bodyOf(state, err) {
      return (err ? '<p class="lv-err" role="alert">' + tx(UNREACHABLE) + " Showing the last state it sent.</p>" : "") +
        '<section aria-label="Workers">' + (!state ? '<p class="muted">Loading…</p>' : state.workers.length ? '<ul class="wgrid">' + state.workers.map(card).join("") + "</ul>" : empty()) +
        (state ? claims(state.claims) : "") + "</section>";
    }
    /* the badge: live (real data) or simulated, per view */
    function badge(a) {
      const name = String(a.name);
      let res;
      if (!a.on || !a.live) res = { cls: "", dot: false, text: name + ": simulated" };
      else if (a.err) res = { cls: "warn", dot: false, text: name + ": live, cannot reach the daemon (run ./zn app)" };
      else if (a.needsStream && !a.stream) res = { cls: "warn", dot: false, text: name + ": live, " + (a.why || "reconnecting") };
      else res = { cls: "live", dot: true, text: name + ": live" };
      if (a.on && a.banners === "off") res.text += ", banners off";
      return res;
    }

    /* ---------------- f0437 step 5: the themes overview (the home view) and the "what is coming" strip. Both only show facts
       the engine wrote (themes.json, at the board refresh); the commands are shown for the person's own terminal and
       this page records nothing. */
    /* the shape of a tributary name (tributaries.nameOk: lowercase words joined by single hyphens), checked before a name goes into a command */
    const NAME_RE = /^(?:[a-z]|[a-z][a-z0-9-]*[a-z0-9])$/;
    const workCmd = name => (typeof name === "string" && NAME_RE.test(name) && name.indexOf("--") < 0 ? "./zn work " + name : null);
    const reviewCmd = () => "./zn approve --queue";
    const COUNTS = [["done", "done", "bar-done"], ["flight", "in flight", "bar-flight"], ["approval", "waiting for your approval", "bar-approval"], ["owner", "waiting on you for something else", "bar-owner"], ["open", "not started", "bar-open"]];
    const WHEN = "The facts are made again whenever the board is rebuilt (./zn sync, which every merge or landing runs, or ./zn board).";
    function themeAge(f, a) {
      return '<p class="muted th-age">facts made ' + pt(num(f.at)) + " (" + fmtDur((a.now == null ? env.now() : a.now) - num(f.at) * 1000) + " ago)" + (f.commit ? ", read at commit " + monoV(f.commit) : ", commit unknown") + ". " + tx(WHEN) + "</p>";
    }
    /* who holds a unit of this theme now, from the live claims (/api/state) joined to the unit ids the facts list; nil when the live state is not known */
    function liveHolders(th, state) {
      if (!state || !Array.isArray(state.claims)) return null;
      const ids = new Set();
      (th.units || []).forEach(u => (u.ids || [u.id]).forEach(i => ids.add(i)));
      const cli = {};
      (state.workers || []).forEach(w => { cli[w.id] = w.cli; });
      const out = [];
      state.claims.forEach(c => {
        if (ids.has(c.unit) || (c.raft && ids.has(c.raft))) { const l = (cli[c.worker] || "worker") + " " + c.worker; if (out.indexOf(l) < 0) out.push(l); }
      });
      return out.sort();
    }
    function bar(c) {
      const total = COUNTS.reduce((n, k) => n + num(c[k[0]]), 0);
      const label = COUNTS.map(k => num(c[k[0]]) + " " + k[1]).join(", ");
      if (!total) return '<div class="th-bar" role="img" aria-label="no units"><i class="bar-none" style="width:100%"></i></div>';
      return '<div class="th-bar" role="img" aria-label="' + tx(label) + '">' + COUNTS.filter(k => num(c[k[0]]) > 0).map(k => '<i class="' + k[2] + '" style="width:' + Math.round(1000 * num(c[k[0]]) / total) / 10 + '%"></i>').join("") + "</div>";
    }
    function themeRow(th, f, multi, a) {
      const c = th.counts || {}, known = f.approvalsAt != null;
      const wc = workCmd(th.id), ws = th.workers || [];
      const words = COUNTS.map(k => (k[0] === "approval" && !known ? '<li><span class="sw bar-approval" aria-hidden="true"></span>waiting for your approval: not known yet</li>'
        : '<li><span class="sw ' + k[2] + '" aria-hidden="true"></span>' + num(c[k[0]]) + " " + tx(k[1]) + "</li>")).join("");
      const ago = fmtDur((a && a.now != null ? a.now : env.now()) - num(f.at) * 1000) + " ago";
      const nowHold = liveHolders(th, a && a.state);
      const chips = l => l.map(w => '<span class="chip c-trib">' + tx(w) + "</span>").join(" ");
      const who = nowHold
        ? (nowHold.length ? chips(nowHold) : '<span class="muted">no worker holds a unit listed here now</span>') + ' <span class="muted">(live; only units the facts list are joined)</span>'
        : !f.live ? '<span class="muted">who holds what is unknown: the live layer did not answer when these facts were made, ' + tx(ago) + "</span>"
        : (ws.length ? chips(ws) : '<span class="muted">no worker holds a unit here</span>') + ' <span class="muted">(when these facts were made, ' + tx(ago) + ")</span>";
      return '<li><article class="th-row" aria-label="' + tx("Theme " + th.title) + '"><div class="th-h"><h2><button class="th-go" data-theme-go="' + tx(th.id) + '" data-theme-project="' + tx(th.project || "") + '" data-k="th-' + tx(th.id) + '">' + tx(th.title) + "</button></h2>" + (multi ? '<span class="chip c-trib" title="the project that defines this theme">' + tx(th.project) + "</span>" : "") +
        '<span class="muted th-p">' + tx(th.purpose) + "</span></div>" + bar(c) + '<ul class="th-counts">' + words + '</ul><p class="muted th-asof">These counts are as they were when these facts were made, ' + tx(ago) + ".</p>" +
        '<p class="th-who"><strong>' + (nowHold ? "Workers here now" : "Workers when the facts were made") + ':</strong> ' + who + "</p>" +
        '<div class="th-cmds"><div><h3>Work this theme</h3>' + (wc ? cmdBox(wc, "tw-" + th.id) : '<p class="muted">No command: this name is not a theme name.</p>') + "</div>" +
        "<div><h3>Review what waits</h3>" + cmdBox(reviewCmd(), "tr-" + th.id) + '<p class="muted">Then open the theme above to see its approvals.</p></div></div></article></li>';
    }
    function themesView(a) {
      const head = '<div class="pg-t"><h1>Themes</h1><p class="muted">Where everything stands, one theme at a time. Pick a theme to go through what waits for you in it.</p></div>';
      const err = a.err ? '<p class="lv-err" role="alert">' + tx(UNREACHABLE) + " Showing the last facts it sent.</p>" : "";
      const r = a.resp;
      if (!r) return head + (a.err ? err : '<p class="muted">Loading…</p>');
      if (r.state !== "ok") return head + err + '<div class="lv-empty"><h2>' + (r.state === "absent" ? "No theme facts yet." : "The theme facts cannot be read.") + '</h2><p class="muted">' + tx(r.why || "") + "</p><p>Write them in a terminal: <code>./zn board</code></p></div>";
      const f = r.facts, themes = f.themes || [];
      if (!themes.length) return head + err + '<div class="lv-empty"><h2>No themes are defined.</h2><p class="muted">A project lists its themes in tributaries.toml. ' + tx(WHEN) + "</p></div>";
      const approvals = f.approvalsAt != null
        ? "Approval counts come from the approval facts, read " + pt(num(f.approvalsAt)) + (f.approvalsScope ? " for " + f.approvalsScope + " only, so the counts of every other unit include units whose approval state is unknown" : "") + ". Every board refresh (./zn sync, every merge or landing, ./zn board) or ./zn approve --queue remakes them."
        : "Approval counts are not known: no approval queue has been read yet. Run ./zn approve --queue. Until then, units that wait for your approval are counted as in flight or not started.";
      return head + err + droppedLine(Z(f.dropped)) + themeAge(f, a) + '<p class="muted th-age">' + tx(approvals) + '</p><ul class="th-list">' + themes.map(th => themeRow(th, f, themes.some(o => o.project !== themes[0].project), a)).join("") + "</ul>";
    }
    const themes = { view: themesView, workCmd, reviewCmd, COUNTS };

    /* ---------------- f0437 step 4: the Approvals view. One ticket at a time, in the order the facts give (theme, raft bottom
       first, ticket). Approve and Send back only SHOW the command the person types in their own terminal: this page sends
       nothing that changes state, because approving is the person's own act. */
    const STAGES = ["idea", "design", "code"];
    /* these two shapes are the engine's: ID_RE is store.isIssueId (four digits), RUN_RE is approverun.validRun (%x: either case); change them together */
    const ID_RE = /^[fdc]\d{4}$/, RUN_RE = /^\d{8}T\d{6}Z-[0-9a-fA-F]{4}$/;
    const shq = s => "'" + String(s).replace(/'/g, "'\\''") + "'";
    /* Approve is the RULING form bound to the run (its queue hash, checked again by --apply), never a bare ./zn approve <id>, which records at once with no check */
    const approveCmd = (run, id) => (RUN_RE.test(String(run)) && ID_RE.test(String(id)) ? "./zn approve --ruling " + run + " " + id + " approve" : null);
    function sendBackCmd(run, id, stage, msg) {
      const note = String(msg == null ? "" : msg).replace(/\s+/g, " ").trim();
      if (!RUN_RE.test(String(run)) || !ID_RE.test(String(id)) || STAGES.indexOf(stage) < 0 || !note) return null;
      return "./zn approve --ruling " + run + " " + id + " change --stage " + stage + " --note " + shq(note);
    }
    function flat(facts) {
      const out = [], themes = (facts && facts.themes) || [];
      themes.forEach((th, ti) => (th.rafts || []).forEach((rf, ri) => (rf.tickets || []).forEach((tk, ki) => out.push({
        theme: th, raft: rf, ticket: tk, themeN: ti + 1, themes: themes.length, raftN: ri + 1, rafts: th.rafts.length, ticketN: ki + 1, tickets: rf.tickets.length }))));
      return out;
    }
    /* the facts of one theme (all of them when no theme is asked for), so positions and the outline count only what is shown */
    /* the rafts of one theme: a raft belongs to its own theme and every one its members name (raft.themes), the one rule the overview counts by; project and name key a theme */
    const scoped = (facts, theme, project) => {
      if (!theme || !facts) return facts;
      const all = facts.themes || [], rafts = [];
      const here = t => project == null || project === "" || t.project == null || t.project === project;
      const byId = {};
      /* one raft may sit under several theme objects (its waiting members sit in different themes): it is listed once, its tickets joined in order */
      all.forEach(t => { if (here(t)) (t.rafts || []).forEach(r => {
        if ((Array.isArray(r.themes) && r.themes.length ? r.themes : [t.id]).indexOf(theme) < 0) return;
        if (byId[r.id]) byId[r.id].tickets = byId[r.id].tickets.concat(r.tickets || []);
        else { byId[r.id] = Object.assign({}, r, { tickets: (r.tickets || []).slice() }); rafts.push(byId[r.id]); }
      }); });
      const home = all.find(t => t.id === theme && here(t)) || { id: theme, title: theme, purpose: "", project: project || "" };
      return Object.assign({}, facts, { themes: rafts.length ? [Object.assign({}, home, { rafts })] : [] });
    };
    const position = x => "theme " + x.themeN + " of " + x.themes + ", raft " + x.raftN + " of " + x.rafts + ", ticket " + x.ticketN + " of " + x.tickets;
    function keyAction(e) {
      if (e.metaKey || e.ctrlKey || e.altKey) return null;
      const tag = e.target && e.target.tagName;
      if (tag === "TEXTAREA" || tag === "INPUT" || tag === "SELECT") return null;
      if (e.key === "ArrowRight" || e.key === "j") return "next";
      if (e.key === "ArrowLeft" || e.key === "k") return "prev";
      return null;
    }
    /* ---------------- f0437 step 6, slice 2: the link context. A view sets it for the length of one render (withLinks); every text the
       renderer is given and every id the page shows outside the renderer reads it. It holds what the units index, the approval
       facts and the theme facts say exists, and how old the index is; with no index it is "not ok", ids stay plain, and one line
       says why. Nothing in it comes from a ticket's text but the ids the index lists. */
    let CUR = null;
    const lookups = new WeakMap(); // a response -> the sets built from it (built once per response, never per paint)
    const memo = (resp, build) => { if (!resp || typeof resp !== "object") return build(null); let m = lookups.get(resp); if (!m) { m = build(resp); lookups.set(resp, m); } return m; };
    const ageWords = ms => { const s = Math.max(0, Math.floor(ms / 1000)); return s < 60 ? "less than a minute" : s < 3600 ? Math.floor(s / 60) + " min" : s < 172800 ? Math.floor(s / 3600) + " h" : Math.floor(s / 86400) + " days"; };
    const isObj = v => v !== null && typeof v === "object" && !Array.isArray(v);
    const own = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
    const S = v => (typeof v === "string" ? v : "");
    const L = v => (Array.isArray(v) ? v.filter(x => typeof x === "string") : []);
    const Z = v => (typeof v === "number" && Number.isFinite(v) && v >= 0 ? Math.floor(v) : 0);
    /* one unit of the index, whatever the file held: every field has its type, so no view can throw on a hostile or confused index */
    function normUnit(u) {
      return { id: S(u.id), kind: S(u.kind), title: S(u.title), project: S(u.project), state: S(u.state), tributary: S(u.tributary), themes: L(u.themes), raft: S(u.raft), members: L(u.members), depends_on: L(u.depends_on), risk: S(u.risk), since: typeof u.since === "number" && Number.isFinite(u.since) && u.since >= 0 ? u.since : null,
        design_stage: S(u.design_stage), idea_stage: S(u.idea_stage), has_questions: u.has_questions === true, has_open_human: u.has_open_human === true, open_human: L(u.open_human),
        problem: S(u.problem), solution: S(u.solution), problem_size: Z(u.problem_size), solution_size: Z(u.solution_size), clipped: u.clipped === true, when: S(u.when), subject: S(u.subject), fate: S(u.fate), to: S(u.to),
        assignees: L(u.assignees), worked_by: L(u.worked_by), decisions_count: Z(u.decisions_count), decisions_none: u.decisions_none === true,
        design: (Array.isArray(u.design) ? u.design : []).filter(isObj).map(d => ({ heading: S(d.heading), text: S(d.text), size: Z(d.size) })) };
    }
    function linkCtx(a) {
      const un = isObj(a.units) ? a.units : {}, resp = isObj(un.resp) ? un.resp : null;
      const okResp = resp && resp.state === "ok" && isObj(resp.facts) && Array.isArray(resp.facts.units);
      const status = un.old ? "old" : okResp ? "ok" : resp && typeof resp.state === "string" ? (resp.state === "ok" ? "unreadable" : resp.state) : un.err ? "error" : "loading";
      const now = a.now == null ? env.now() : a.now;
      const ap = isObj(a.approvals) && a.approvals.state === "ok" && isObj(a.approvals.facts) ? a.approvals : null, th = isObj(a.themes) && a.themes.state === "ok" && isObj(a.themes.facts) ? a.themes : null;
      const ctx = { status, why: status === "old" ? "" : status === "error" ? String(un.err) : resp ? S(resp.why) : "", facts: status === "ok" ? resp.facts : null, now, ap, th, dropped: 0, cut: 0, dup: 0 };
      const linkProjects = a.linkProjects === true;
      const rows0 = th ? memo(th, r => (Array.isArray(r.facts.themes) ? r.facts.themes : []).filter(x => isObj(x) && typeof x.id === "string")) : [];
      const projects = new Set();
      const addProj = p => { const s = S(p); if (MD_NAME.test(s)) projects.add(s); };
      rows0.forEach(x => addProj(x.project));
      if (ap) for (const t of Array.isArray(ap.facts.themes) ? ap.facts.themes : []) if (isObj(t)) addProj(t.project);
      ctx.rows = rows0; ctx.units = []; ctx.byId = new Map(); ctx.waiting = new Set(); ctx.names = new Set(rows0.map(x => x.id)); ctx.projects = projects;
      if (status !== "ok") { ctx.known = () => false; ctx.opt = undefined; return ctx; }
      const f = resp.facts;
      const idx = memo(resp, r => { const m = new Map(), list = []; let dup = 0; for (const u of r.facts.units) { if (!isObj(u) || typeof u.id !== "string") continue; if (m.has(u.id)) { dup++; continue; } const n = normUnit(u); m.set(n.id, n); list.push(n); } return { m, list, dup }; });
      idx.list.forEach(u => addProj(u.project));
      const waiting = ap ? memo(ap, r => { const set = new Set(); for (const t of Array.isArray(r.facts.themes) ? r.facts.themes : []) for (const rf of isObj(t) && Array.isArray(t.rafts) ? t.rafts : []) for (const k of isObj(rf) && Array.isArray(rf.tickets) ? rf.tickets : []) if (isObj(k) && typeof k.id === "string") set.add(k.id); return set; }) : new Set();
      const names = ctx.names;
      ctx.byId = idx.m; ctx.units = idx.list; ctx.waiting = waiting;
      ctx.dropped = Z(f.dropped); ctx.cut = Z(f.withdrawn_cut); ctx.dup = idx.dup;
      ctx.known = (kind, id) => {
        if (kind === "project") return linkProjects && projects.has(id);
        if (kind === "approvals") return waiting.has(id);
        if (kind === "tributary") return names.has(id);
        const u = idx.m.get(id);
        return !!u && u.kind === kind;
      };
      /* the tooltip holds the clock time the index was made, never an age: an age in a tooltip would freeze (a 304 repaints nothing) */
      ctx.missing = "not in the units index made at " + pt(num(f.at));
      ctx.opt = { known: ctx.known, missing: ctx.missing, linkProjects, sig: [S(f.sig), ap ? S(ap.facts.run) + "/" + S(ap.facts.at) : "-", th ? S(th.facts.at) : "-", ctx.missing, linkProjects ? "p" : ""].join("|") };
      return ctx;
    }
    function withLinks(ctx, fn) { const was = CUR; CUR = ctx; try { return fn(); } finally { CUR = was; } }
    const mdh = text => md.safe(text, CUR ? CUR.opt : undefined);
    /* the line that says why ids are plain text, or "" when they are links */
    const IDS_WHY = { old: "this daemon is older than the page: restart it with ./zn app.", loading: "" };
    const droppedLine = n => (n > 0 ? '<p class="lv-err" role="status">' + nf(n) + " theme rows were not understood and are left out (the daemon counted them).</p>" : "");
    function idsLine(ctx) {
      return (ctx && ctx.th ? droppedLine(Z(ctx.th.facts.dropped)) : "") + idsLineCore(ctx);
    }
    function idsLineCore(ctx) {
      if (ctx && ctx.status === "ok") {
        const left = ctx.dropped + ctx.dup;
        return (left > 0 ? '<p class="lv-err" role="status">' + nf(left) + " units of the index were not understood and are left out (the daemon counted them).</p>" : "") +
          (ctx.cut > 0 ? '<p class="lv-err" role="status">' + nf(ctx.cut) + " more withdrawn ids are not listed.</p>" : "");
      }
      if (!ctx) return "";
      if (ctx.status === "loading") return '<p class="lv-err" role="status" data-k="ids-note">Ids are plain text until the units index has loaded.</p>';
      const why = ctx.status === "old" ? IDS_WHY.old : ctx.status === "error" ? "the units index could not be fetched (" + ctx.why + ")." : ctx.why;
      return '<p class="lv-err" role="status" data-k="ids-note">Ids are plain text: ' + tx(why) + "</p>";
    }
    /* an id the page shows outside the renderer: a link when the index holds it, else as it was */
    function idLink(id, shown) {
      const href = CUR && CUR.status === "ok" ? md.idHref(String(id), CUR.known) : null;
      return href ? '<a href="' + esc(href) + '">' + monoV(shown == null ? id : shown) + "</a>" : monoV(shown == null ? id : shown);
    }
    /* every string of the facts that is shown outside the renderer: invisible characters are marked, then it is escaped (review F13) */
    const tx = s => esc(md.visible(String(s == null ? "" : s)));
    const monoV = s => mono(md.visible(String(s == null ? "" : s)));
    const sized = (heading, text) => "<h4>" + tx(heading) + ' <span class="muted count">' + nf(String(text).length) + " characters</span></h4>" + mdh(text);
    /* the pull request address is text with a Copy control, never a clickable outside link (G43); credentials are not shown */
    const link = u => {
      const m = /^([a-z][a-z0-9+.-]*:\/\/)([^\/?#]*@)?(.*)$/i.exec(String(u));
      const shown = m && m[2] ? m[1] + m[3] : String(u);
      return '<code class="md-addr">' + tx(shown) + '</code> <button class="btn sm" data-copy="' + tx(shown) + '" data-copy-kind="address" data-k="copy-pr">Copy</button>';
    };
    const copyFail = kind => (kind === "address" ? "Select the address and copy it" : "Select the command and copy it");
    const nf = n => (Number.isFinite(+n) ? Math.round(+n).toLocaleString("en-US") : "0");
    function cmdBox(cmd, what) {
      return '<div class="ap-cmd"><code>' + esc(cmd) + '</code><button class="btn sm" data-copy="' + esc(cmd) + '" data-k="copy-' + tx(what) + '">Copy</button></div>';
    }
    function sendBackBlock(a, tk, run) {
      const cmd = sendBackCmd(run, tk.id, a.stage, a.msg);
      return cmd
        ? "<p>Copy this, paste it in a terminal of your own, then apply it there:</p>" + cmdBox(cmd, "sb") + "<p class=\"muted\">Then run <code>./zn approve --apply " + tx(run) + "</code> and answer its question. The ruling is only words until you do.</p>"
        : '<p class="muted">' + (run ? "Choose where it goes back to and write what to change; the command appears here." : "There is no approval run yet: run <code>./zn approve --queue</code> first.") + "</p>";
    }
    function ticketHtml(x, a, run) {
      const tk = x.ticket, ap = approveCmd(run, tk.id);
      const guess = g => '<li class="ap-card"><h4>' + tx(g.id) + ' <span class="muted">(' + tx(g.step) + ", " + tx(g.when) + ')</span></h4><dl><dt>What was open</dt><dd>' + mdh(g.open) + "</dd><dt>What was chosen</dt><dd>" + mdh(g.chose) + "</dd><dt>Why</dt><dd>" + mdh(g.why) + "</dd></dl></li>";
      const rv = tk.reviews || [];
      const cost = tk.cost ? nf(tk.cost.tokens) + " tokens, " + nf(tk.cost.minutes) + " min" : "no cost recorded";
      const links = [tk.links && tk.links.pr ? "pull request " + link(tk.links.pr) : "", tk.links && tk.links.branch ? "branch " + monoV(tk.links.branch) : ""].filter(Boolean);
      /* review F6: the contract ends a section at any `## ` line, even inside a code block; the engine counts what is left outside */
      const fenced = h => (tk.fenced || []).filter(f => f.heading === h).map(f => '<p class="lv-err" role="status">this section ends at a heading inside a code block; ' + nf(num(f.lines)) + " lines after it are outside what you approve</p>").join("");
      const extraFenced = fenced("Acceptance criteria") + fenced("Test plan");
      return '<p class="muted ap-crumb">' + tx(x.theme.title) + " &rsaquo; " + (x.raft.single ? tx("on its own") : idLink(x.raft.id) + " " + tx(x.raft.title)) + " &rsaquo; <strong>" + tx(position(x)) + "</strong></p>" +
        "<h2>" + monoV(tk.id) + " " + tx(tk.title) + '</h2><p><span class="chip c-wait">' + tx(tk.why) + '</span> <span class="muted">read at ' + tx(tk.place) + ", contract " + tx(String(tk.hash || "-").slice(0, 12)) + "</span></p>" +
        '<section class="ap-sec" aria-labelledby="ap-idea"><h3 id="ap-idea">The idea</h3>' + (tk.idea.problem ? sized("Problem", tk.idea.problem) : "<h4>Problem</h4><p class=\"muted\">(none written)</p>") + fenced("Problem") + (tk.idea.solution ? sized("Solution", tk.idea.solution) : "<h4>Solution</h4><p class=\"muted\">(none written)</p>") + fenced("Solution") + (num(tk.comments) > 0 ? '<p class="muted" role="status">' + pl(num(tk.comments), "template comment") + " not shown (they are the template's own notes).</p>" : "") + "</section>" +
        '<section class="ap-sec" aria-labelledby="ap-design"><h3 id="ap-design">The design</h3>' + ((tk.design || []).length ? tk.design.map(d => sized(d.heading, d.text)).join("") : '<p class="muted">No design text yet.</p>') + fenced("Design") + "</section>" +
        ((tk.extra || []).length || extraFenced ? '<section class="ap-sec" aria-labelledby="ap-extra"><h3 id="ap-extra">Acceptance criteria and test plan</h3>' + (tk.extra || []).map(d => sized(d.heading, d.text) + fenced(d.heading)).join("") + ((tk.extra || []).some(d => d.heading === "Acceptance criteria") ? "" : fenced("Acceptance criteria")) + ((tk.extra || []).some(d => d.heading === "Test plan") ? "" : fenced("Test plan")) + "</section>" : "") +
        '<section class="ap-sec" aria-labelledby="ap-guess"><h3 id="ap-guess">Guesses <span class="count">' + (tk.guesses || []).length + '</span></h3>' + ((tk.guesses || []).length ? '<ul class="ap-cards">' + tk.guesses.map(guess).join("") + "</ul>" : '<p class="muted">No guesses were recorded.</p>') + "</section>" +
        '<section class="ap-sec" aria-labelledby="ap-rev"><h3 id="ap-rev">Reviews, cost and links</h3>' +
        (rv.length ? '<ul class="steps">' + rv.map(r => "<li><span>" + tx(r.name) + '</span><span class="chip c-trib">' + tx(r.verdict) + "</span></li>").join("") + "</ul>" : '<p class="muted">No review rounds are recorded in this folder.</p>') +
        "<p>Cost: " + tx(cost) + ".</p><p>" + (links.length ? links.join(", ") : '<span class="muted">No pull request or branch yet.</span>') + "</p></section>" +
        '<section class="ap-sec ap-decide" aria-labelledby="ap-dec"><h3 id="ap-dec">Your ruling</h3>' +
        "<h4>Approve</h4><p>Run these in a terminal of your own. Nothing is recorded by this page: approving is yours alone. The first writes your ruling; the second asks you, shows the title and the guesses, and refuses if the contract changed since this queue.</p>" +
        (ap ? cmdBox(ap, "ap") + "<p>Then <code>./zn approve --apply " + tx(run) + "</code></p>" : '<p class="muted">There is no approval run yet: run <code>./zn approve --queue</code> first.</p>') +
        '<p class="muted">This page is display only: what you approve is what the terminal shows. Compare the contract hash above with the line <code>--apply</code> prints before you answer y.</p>' +
        '<h4>Send back</h4><div class="ap-sb"><label for="ap-stage">Back to</label> <select id="ap-stage" data-k="ap-stage">' + STAGES.map(s => '<option value="' + s + '"' + (a.stage === s ? " selected" : "") + ">" + s + "</option>").join("") + "</select>" +
        '<label for="ap-msg">What to change (required)</label><textarea id="ap-msg" data-k="ap-msg" rows="3">' + esc(a.msg || "") + '</textarea><div id="ap-sbcmd">' + sendBackBlock(a, tk, run) + "</div></div></section>";
    }
    /* the note that says what a route id did: the filter was cleared for it, or it no longer waits */
    function noteLine(note, ctx) {
      if (!note) return "";
      if (note.kind === "cleared") return '<p class="lv-err" role="status"><strong>' + tx(note.id) + " is not in theme " + tx(note.theme) + ", so the theme filter was cleared.</strong></p>";
      const link = ctx && ctx.status === "ok" && MD_ID.test(String(note.id)) && ctx.known(String(note.id)[0] === "R" ? "raft" : "ticket", note.id) ? ' It is in the tracker: <a href="' + esc("#/" + (String(note.id)[0] === "R" ? "raft" : "ticket") + "/" + encodeURIComponent(note.id)) + '">open its page</a>.' : "";
      const wasUnit = ctx && ctx.status === "ok" && ctx.byId && ctx.byId.has(String(note.id));
      return '<p class="lv-err" role="status"><strong>' + (wasUnit ? tx(note.id) + " no longer waits for your approval." : "No ticket " + tx(note.id) + " waits for your approval.") + "</strong>" + link + " Showing the first ticket that does.</p>";
    }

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
        return { deps, above, unblocks };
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
      let list = order.map(k => secs.get(k));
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
    function gutter(marks) {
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
      /* a link carries data-k, so the page's own focus keeper (withFocus) gives focus back to it after a live repaint */
      const title = href ? '<a class="ap-tl" data-k="ap-t-' + tx(r.id) + '" href="' + esc(href) + '">' + tx(r.title) + "</a>" : tx(r.title);
      const ids = (href ? '<a href="' + esc(href) + '">' + monoV(r.id) + "</a>" : idLink(r.id)).replace(/^<a /, '<a data-k="ap-i-' + tx(r.id) + '" ');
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
      const sub = ok ? "approval facts read " + pt(num(r.facts.at)) + (r.facts.run ? ", run " + r.facts.run : "") + ". Every board refresh (./zn sync, every merge or landing, ./zn board) or ./zn approve --queue remakes them." : "";
      const thf = a.themes && a.themes.state === "ok" && isObj(a.themes.facts) ? a.themes.facts : null;
      const ages = (sub ? '<p class="muted ap-read">' + tx(sub) + "</p>" : "") + (thf ? themeAge(thf, { now: m.now }) : "");
      const apNote = !r ? "" : r.state !== "ok" ? '<div class="lv-empty"><h2>' + (r.state === "absent" ? "No approval facts yet." : "The approval facts cannot be read.") + '</h2><p class="muted">' + tx(r.why || "") + "</p><p>Ask for them in a terminal: <code>./zn approve --queue</code></p></div>" : "";
      const scopeLine = scope ? '<p class="lv-err" role="status"><strong>showing: ' + tx(scope) + ' only</strong>. This queue was made for that scope; run ./zn approve --queue for everything.</p>' : "";
      const unknown = !m.known && m.sections.length ? '<p class="lv-err" role="status">What each ticket unblocks, the lines between them, the risk and the time waited are not known until the units index has loaded.</p>' : "";
      const thNote = a.themes && a.themes.state !== "ok" ? '<p class="lv-err" role="status">What is on its way is not known: ' + tx(a.themes.why || "no theme facts") + ". Write the theme facts in a terminal: <code>./zn board</code></p>" : "";
      if (!m.sections.length) return head + err + themeLine + apNote + scopeLine + thNote + '<div class="lv-empty"><h2>' + (a.theme ? "Nothing waits and nothing is on its way in theme " + tx(a.theme) + "." : "Nothing waits for your approval, and nothing is on its way.") + '</h2><p class="muted">When a ticket newly waits, every board refresh (<code>./zn sync</code>, every merge or landing, <code>./zn board</code>) or <code>./zn approve --queue</code> remakes the facts and it appears here. ' + tx(sub) + "</p></div>" + ages;
      const quiet = m.quiet.length ? '<p class="ap-note" data-quiet="1">Nothing waits and nothing is on its way in: ' + m.quiet.map(tx).join(", ") + ".</p>" : "";
      return head + err + themeLine + apNote + scopeLine + thNote + unknown + ages + '<div class="ap-list">' + m.sections.map((s, i) => sectionHtml(s, m, i)).join("") + "</div>" + quiet;
    }
    function approvalsView(a) {
      const ctx = linkCtx({ units: a.units, approvals: a.resp, themes: a.themes, now: a.now });
      return withLinks(ctx, () => approvalsBody(a, ctx));
    }
    function approvalsBody(a, ctx) {
      const head = '<div class="pg-t"><h1>Approvals</h1><p class="muted">One ticket at a time: a theme, then a raft (the bottom of a stack first), then a ticket.</p></div>' + idsLine(ctx) + noteLine(a.note, ctx);
      const err = a.err ? '<p class="lv-err" role="alert">' + esc(UNREACHABLE) + " Showing the last facts it sent.</p>" : "";
      const r = a.resp, coming = '<p class="muted ap-crumb"><a href="#/approvals">All approvals, by tributary</a></p>';
      if (!r) return head + (a.err ? err : '<p class="muted">Loading…</p>');
      if (r.state !== "ok") return head + err + coming + '<div class="lv-empty"><h2>' + (r.state === "absent" ? "No approval facts yet." : "The approval facts cannot be read.") + '</h2><p class="muted">' + tx(r.why || "") + "</p><p>Ask for them in a terminal: <code>./zn approve --queue</code></p></div>";
      const list = flat(scoped(r.facts, a.theme, a.project));
      const scope = r.facts.scope ? String(r.facts.scope) : "";
      const themeLine = a.theme ? '<p class="lv-err" role="status"><strong>showing theme: ' + tx(a.theme) + '</strong>. <button class="btn sm" data-theme-go="" data-k="th-all">Show every theme</button></p>' : "";
      const sub = "facts read " + pt(num(r.facts.at)) + (r.facts.run ? ", run " + r.facts.run : "") + ". Every board refresh (./zn sync, every merge or landing, ./zn board) or ./zn approve --queue remakes them.";
      if (!list.length && a.theme && scope) return head + err + themeLine + coming + '<div class="lv-empty"><h2>These approval facts do not cover theme ' + tx(a.theme) + '.</h2><p class="muted">They were made for ' + tx(scope) + ' only, so they say nothing about this theme. Refresh them for everything: <code>./zn approve --queue</code>. ' + tx(sub) + "</p></div>";
      if (!list.length) return head + err + themeLine + coming + '<div class="lv-empty"><h2>' + (a.theme ? "Nothing waits in theme " + tx(a.theme) + "." : scope ? "Nothing waits in " + tx(scope) + "." : "Nothing waits for your approval.") + '</h2><p class="muted">' + (scope ? "This was a scoped queue; run ./zn approve --queue for everything. " : "") + 'When a ticket newly waits, every board refresh (<code>./zn sync</code>, every merge or landing, <code>./zn board</code>) or <code>./zn approve --queue</code> remakes them and it appears here. ' + tx(sub) + "</p></div>";
      const idx = Math.max(0, Math.min(list.length - 1, a.idx | 0)), x = list[idx];
      let outline = "", cur = null, curRaft = null;
      list.forEach((y, i) => {
        if (cur !== y.theme) { cur = y.theme; curRaft = null; outline += "<h3>" + tx(y.theme.title) + "</h3>"; }
        if (curRaft !== y.raft) { curRaft = y.raft; outline += "<h4>" + tx(y.raft.single ? "on its own" : y.raft.id) + "</h4>"; }
        outline += '<button class="ap-o" data-ap-go="' + i + '" data-k="apo-' + i + '"' + (i === idx ? ' aria-current="true"' : "") + ">" + tx(y.ticket.id + " " + y.ticket.title) + "</button>";
      });
      const nav = '<div class="ap-nav" role="group" aria-label="Move between tickets"><button class="btn sm" data-k="ap-prev" data-ap="prev"' + (idx === 0 ? " disabled" : "") + '>Previous</button><span class="muted">' + (idx + 1) + " of " + list.length + '. Keys: j or right arrow for next, k or left arrow for previous.</span><button class="btn sm" data-k="ap-next" data-ap="next"' + (idx === list.length - 1 ? " disabled" : "") + ">Next</button></div>";
      const olderNote = num(r.facts.version) < 2 ? '<p class="lv-err" role="status"><strong>made by an older engine: texts are clipped and Acceptance criteria and Test plan are missing; run ./zn approve --queue</strong></p>' : "";
      return head + err + olderNote + themeLine + coming + (scope ? '<p class="lv-err" role="status"><strong>showing: ' + tx(scope) + ' only</strong>. This queue was made for that scope; run ./zn approve --queue for everything.</p>' : "") + '<p class="muted ap-read">' + tx(sub) + '</p><div class="ap-layout"><nav class="ap-outline" aria-label="Outline of what waits">' + outline + '</nav><div class="ap-main">' + nav + ticketHtml(x, a, r.facts.run) + "</div></div>";
    }
    /* ---------------- f0437 step 6, slice 2: the detail view of one unit, read only. A ticket, a raft, a tributary, a done unit, a
       withdrawn id (a stub) or an id the index does not hold. Each source says its own age; nothing here is a request or a button. */
    const STATE_WORDS = { backlog: "in the backlog", active: "in code (active)", done: "done", closed: "closed (it will not be done)", retired: "retired (folded into another raft)", withdrawn: "withdrawn" };
    const OPEN = { backlog: true, active: true };
    const isOpen = u => own(OPEN, u.state);
    const DETAIL_KINDS = ["ticket", "raft", "tributary"];
    const DETAIL_MAX = 200;
    const crumb = tail => '<p class="muted ap-crumb"><a href="#/themes">Themes</a> &rsaquo; <a href="#/approvals">Approvals</a> &rsaquo; <strong>' + tail + "</strong></p>";
    const stateChip = u => '<span class="chip c-land">' + tx(own(STATE_WORDS, u.state) ? STATE_WORDS[u.state] : u.state) + "</span>";
    /* an age is a span the page's own tick keeps current (data-lheard), never text fixed at paint */
    const age = (verb, sec, now) => verb + ' <span data-lheard="' + num(sec) + '">' + tx(fmtDur(Math.max(0, now - num(sec) * 1000)) + " ago") + "</span>";
    function sourcesLine(ctx, a) {
      const f = ctx.facts, ap = ctx.ap && ctx.ap.facts, th = ctx.th && ctx.th.facts;
      return '<p class="muted th-age">Sources, each with its own age: units index ' + (f ? age("made", f.at, ctx.now) + (S(f.commit) ? ", read at commit " + monoV(f.commit) : "") : "not read") +
        "; approval facts " + (ap ? age("read", ap.at, ctx.now) : "not read") + "; theme facts " + (th ? age("made", th.at, ctx.now) : "not read") +
        "; live claims " + (a.state && Array.isArray(a.state.claims) ? "as of now" : "not known") + ".</p>";
    }
    const idItem = (id, ctx) => {
      const u = ctx.byId && ctx.byId.get(id);
      return "<li>" + idLink(id) + (u && u.title ? " " + tx(u.title) : "") + (u ? " " + stateChip(u) : "") + "</li>";
    };
    const bytesOf = t => { try { return unescape(encodeURIComponent(t)).length; } catch (e) { return t.length; } };
    const CONT = /\n(?:`{3,}|~{3,})\n\n\(the code continues in the ticket file\)$/;
    /* one part of a preview: the text as the index clipped it, and how much of the whole it is ("first N of M bytes") */
    function partHtml(text, size) {
      if (text === "" && size === 0) return '<p class="muted">empty</p>';
      const whole = bytesOf(text) === size;
      const shown = whole ? size : bytesOf(text.replace(CONT, "").replace(/\.\.\.$/, ""));
      return mdh(text) + (whole ? "" : '<p class="muted" role="status">first ' + nf(shown) + " of " + nf(size) + " bytes; the full text is in the ticket file.</p>");
    }
    function preview(u) {
      let out = '<section class="ap-sec"><h3>The idea and the design (a clipped preview)</h3>';
      out += "<h4>Problem</h4>" + (u.problem || u.problem_size ? partHtml(u.problem, u.problem_size) : '<p class="muted">(none written)</p>');
      out += "<h4>Solution</h4>" + (u.solution || u.solution_size ? partHtml(u.solution, u.solution_size) : '<p class="muted">(none written)</p>');
      const omitted = [];
      for (const d of u.design) {
        if (d.text === "" && d.size > 0) { omitted.push(d); continue; }
        out += "<h4>" + tx(d.heading) + "</h4>" + partHtml(d.text, d.size);
      }
      if (omitted.length) out += '<p class="muted" role="status">' + nf(omitted.length) + (omitted.length === 1 ? " more part" : " more parts") + " not shown (" + nf(omitted.reduce((n, d) => n + d.size, 0)) + " bytes): " + omitted.map(d => tx(d.heading)).join(", ") + "; they are in the ticket file.</p>";
      return out + "</section>";
    }
    const tribLink = name => (CUR && CUR.status === "ok" && MD_NAME.test(String(name)) && CUR.known("tributary", name) ? '<a href="' + esc("#/tributary/" + encodeURIComponent(name)) + '">' + tx(name) + "</a>" : tx(name));
    function unitBody(u, ctx, a) {
      const wait = ctx.waiting && ctx.waiting.has(u.id) && MD_ID.test(u.id);
      const held = (Array.isArray(a.state && a.state.claims) ? a.state.claims : []).filter(c => isObj(c) && (c.unit === u.id || c.raft === u.id)).map(c => tx(c.worker) + " (" + tx(c.activity) + ")");
      let out = crumb(monoV(u.id)) + "<h2>" + monoV(u.id) + " " + tx(u.title) + '</h2><p><span class="chip c-trib">' + tx(u.kind) + "</span> " + stateChip(u) + (u.project ? ' <span class="muted">project ' + tx(u.project) + "</span>" : "") + "</p>";
      out += "<p>" + (wait ? '<strong>Waits for your approval.</strong> <a href="' + esc("#/approvals/" + encodeURIComponent(u.id)) + '">Open it in the walk</a> at its place.' : isOpen(u) ? "Does not wait for your approval now (by the approval facts below)." : "Nothing is asked of you here.") +
        (held.length ? " Held now by " + held.join(", ") + "." : "") + "</p>";
      if (u.raft) out += "<p>Raft: " + idLink(u.raft) + "</p>";
      if (u.tributary) out += "<p>Tributary: " + tribLink(u.tributary) + (u.themes.length > 1 || (u.themes.length === 1 && u.themes[0] !== u.tributary) ? " (themes: " + u.themes.map(tribLink).join(", ") + ")" : "") + "</p>";
      const firstOf = (l, h) => "<h3>" + h + "</h3>" + (l.length > DETAIL_MAX ? '<p class="muted">first ' + nf(DETAIL_MAX) + " of " + nf(l.length) + "; the rest are in the ticket file.</p>" : "") + "<ul>" + l.slice(0, DETAIL_MAX).map(id => idItem(id, ctx)).join("") + "</ul>";
      if (u.depends_on.length) out += firstOf(u.depends_on, "Depends on");
      if (u.members.length) out += firstOf(u.members, "Tickets, in order");
      else if (u.kind === "raft" && isOpen(u)) out += '<p class="muted">This raft holds no tickets.</p>';
      if (isOpen(u)) out += preview(u);
      else out += '<p class="muted">A ' + tx(u.state === "done" ? "done" : u.state) + " unit's text is not in the index: its title and place are all this page holds. The ticket file has the rest.</p>";
      return out;
    }
    /* what became of an id whose document is gone: withdrawn only when the commit's subject says so, renumbered when the compaction map names it */
    function stubBody(u) {
      const day = tx(u.when), subj = tx(u.subject);
      const what = u.fate === "renumbered" && MD_ID.test(u.to) ? '<span class="chip c-back">renumbered</span> <strong>Renumbered to</strong> ' + idLink(u.to) + " on " + day + ": " + subj
        : u.fate === "withdrawn" ? '<span class="chip c-back">withdrawn</span> <strong>Withdrawn</strong> on ' + day + ": " + subj
        : '<span class="chip c-back">removed</span> <strong>Removed</strong> on ' + day + ": " + subj;
      return crumb(monoV(u.id)) + "<h2>" + monoV(u.id) + "</h2><p>" + what + '</p><p class="muted">No ticket file exists for it now; git remembers it. This is a stub: only the day and the subject of the commit that removed it are known.</p>';
    }
    function tributaryBody(name, ctx, a) {
      const rows = ctx.rows.filter(t => t.id === name);
      const all = ctx.units ? ctx.units.filter(u => u.state !== "withdrawn" && u.themes.indexOf(name) >= 0) : [];
      if (!rows.length && !all.length) return crumb(tx(name)) + "<h2>No tributary " + tx(name) + " in the themes</h2><p>No theme facts and no unit of the index name it. <a href=\"#/themes\">Back to the themes</a>.</p>";
      const section = (row, units) => {
        units = units.slice().sort((p, q) => (isOpen(q) ? 1 : 0) - (isOpen(p) ? 1 : 0));
        const c = row && isObj(row.counts) ? row.counts : null;
        return (row ? '<p class="muted">' + (rows.length > 1 ? "project " + tx(S(row.project)) + ": " : "") + tx(S(row.purpose)) + "</p>" + (c ? "<p>" + nf(c.done) + " done, " + nf(c.flight) + " in flight, " + nf(c.approval) + " waiting for your approval, " + nf(c.owner) + " waiting on you for something else, " + nf(c.open) + " not started.</p>" : "") : '<p class="muted">No theme facts hold this name (the index names it).</p>') +
          "<h3>Units</h3>" + (units.length ? '<p class="muted">' + (units.length > DETAIL_MAX ? "first " + nf(DETAIL_MAX) + " of " + nf(units.length) + " (open ones first); the rest are in the ticket files." : nf(units.length) + " units (open ones first).") + "</p><ul>" + units.slice(0, DETAIL_MAX).map(u => idItem(u.id, ctx)).join("") + "</ul>" : '<p class="muted">The units index holds none.</p>');
      };
      /* a tributary is a project's own: each row lists the units of its project; with no row the units are all there is */
      const rest = rows.length >= 2 ? all.filter(u => !rows.some(r => S(r.project) === u.project)) : [];
      const restHtml = rest.length ? "<h3>Units of projects with no row for this name</h3>" + '<p class="muted">' + nf(rest.length) + (rest.length === 1 ? " unit" : " units") + " of projects with no row for this name" + (rest.length > DETAIL_MAX ? "; first " + nf(DETAIL_MAX) + " of " + nf(rest.length) : "") + ".</p><ul>" + rest.slice(0, DETAIL_MAX).map(u => idItem(u.id, ctx)).join("") + "</ul>" : "";
      return crumb(tx(name)) + "<h2>Tributary " + tx(name) + "</h2>" + (rows.length ? rows.map(r => section(r, all.filter(u => rows.length < 2 || u.project === S(r.project)))).join("") : section(null, all)) + restHtml;
    }
    function detailView(a) {
      const ctx = linkCtx({ units: a.units, approvals: a.approvals, themes: a.themes, now: a.now });
      return withLinks(ctx, () => {
        const id = String(a.id == null ? "" : a.id), kind = a.kind;
        let body;
        if (kind === "tributary") body = tributaryBody(id, ctx, a);
        else if (ctx.status !== "ok") body = crumb(monoV(id)) + "<h2>" + monoV(id) + "</h2>";
        else {
          const u = ctx.byId.get(id);
          if (!u) body = crumb(monoV(id)) + "<h2>No unit " + tx(id) + " in the tracker now</h2><p>The units index does not hold it. If it was made after the index, it appears when the board is rebuilt.</p><p><a href=\"#/themes\">Back to the themes</a></p>";
          else if (u.state === "withdrawn") body = stubBody(u);
          else {
            body = unitBody(u, ctx, a);
            if (u.kind !== kind) body = '<p class="lv-err" role="status"><strong>' + tx(id) + " is a " + tx(u.kind) + ", not a " + tx(kind) + ".</strong> " + idLink(id) + "</p>" + body;
          }
        }
        return '<div class="pg-t"><h1>' + tx(kind === "tributary" ? "Tributary" : kind === "raft" ? "Raft" : "Ticket") + '</h1></div>' + idsLine(ctx) + body + sourcesLine(ctx, a);
      });
    }
    /* f0481: unique items waiting for the owner across approval facts and theme questions */
    function waitingItems(apResp, thResp, unResp) {
      const out = [], seen = new Set();
      if (apResp && apResp.state === "ok" && isObj(apResp.facts) && Array.isArray(apResp.facts.themes)) {
        for (const th of apResp.facts.themes) {
          for (const rf of (isObj(th) && Array.isArray(th.rafts)) ? th.rafts : []) {
            for (const tk of (isObj(rf) && Array.isArray(rf.tickets)) ? rf.tickets : []) {
              if (!isObj(tk) || typeof tk.id !== "string" || !tk.id) continue;
              const hash = typeof tk.hash === "string" && tk.hash ? tk.hash : "-";
              const key = tk.id + ":" + hash;
              if (seen.has(key)) continue;
              seen.add(key);
              out.push({ key, kind: "approval", id: tk.id, title: S(tk.title), why: S(tk.why) || "waiting for approval" });
            }
          }
        }
      }
      if (apResp && apResp.state === "ok" && isObj(apResp.facts) && Array.isArray(apResp.facts.questions)) {
        for (const q of apResp.facts.questions) {
          if (!isObj(q) || q.answered || typeof q.id !== "string" || !q.id) continue;
          const key = q.id + ":question";
          if (seen.has(key)) continue;
          seen.add(key);
          out.push({ key, kind: "question", id: q.id, title: S(q.title) || q.id, why: "waiting on you (questions.md)" });
        }
      }
      if (unResp && unResp.state === "ok" && isObj(unResp.facts) && Array.isArray(unResp.facts.units)) {
        for (const u of unResp.facts.units) {
          if (!isObj(u) || typeof u.id !== "string" || !u.id) continue;
          if (u.state !== "backlog" && u.state !== "active") continue;
          const openSec = Array.isArray(u.design) && u.design.find(d => isObj(d) && /^open to the human$/i.test(S(d.heading).trim()) && S(d.text).trim().length > 0);
          if (!u.has_questions && !u.has_open_human && !openSec) continue;
          const key = u.id + ":question";
          if (seen.has(key)) continue;
          seen.add(key);
          const ohList = Array.isArray(u.open_human) ? u.open_human.filter(Boolean) : [];
          const ohText = ohList.length
            ? "Open to the human: " + ohList.slice(0, 2).join(", ") + (ohList.length > 2 ? " (+" + (ohList.length - 2) + ")" : "")
            : "";
          const why = u.has_questions && ohText
            ? "questions.md · " + ohText
            : u.has_questions
              ? "waiting on you (questions.md)"
              : (ohText || "open ruling needed (Open to the human)");
          out.push({ key, kind: "question", id: u.id, title: S(u.title), why });
        }
      }
      if (thResp && thResp.state === "ok" && isObj(thResp.facts) && Array.isArray(thResp.facts.themes)) {
        for (const th of thResp.facts.themes) {
          for (const u of (isObj(th) && Array.isArray(th.units)) ? th.units : []) {
            if (!isObj(u) || u.phase !== "owner" || typeof u.id !== "string" || !u.id) continue;
            const key = u.id + ":question";
            if (seen.has(key)) continue;
            seen.add(key);
            out.push({ key, kind: "question", id: u.id, title: S(u.title), why: "waiting on you (questions.md)" });
          }
        }
      }
      return out;
    }
    const SETUP_MODES = [
      ["in-repo", "In-repo", "Keep .trackers inside this repository (recommended when you own origin)."],
      ["separate", "Separate", "Clone an external empty tracker repository into .trackers."],
      ["local", "Local", "Store a private bare tracker in your user data directory."],
    ];
    const EFFORT_WORDS = ["none", "minimal", "low", "medium", "high", "xhigh", "max"];
    const REVIEW_PAIRS = [["idea", "idea-challenge"], ["design", "design-review"], ["raft", "raft-review"], ["code", "final-review"]];
    function splitModelFamily(id, explicitEffort) {
      let s = String(id || "").trim().toLowerCase();
      if (s.endsWith("-fast") && s.length > 5) s = s.slice(0, -5);
      let family = "";
      let effort = "";
      for (const w of EFFORT_WORDS) {
        const suf = "-" + w;
        if (s.length > suf.length && s.endsWith(suf)) {
          family = s.slice(0, -suf.length);
          effort = w;
          break;
        }
      }
      if (!family) family = s;
      const exp = String(explicitEffort || "").trim().toLowerCase();
      if (exp) effort = exp;
      const isXHigh = effort === "xhigh" || String(id || "").toLowerCase().includes("-xhigh");
      return { family, effort, isXHigh };
    }
    function splitModelAndEffort(cli, raw) {
      const val = String(raw || "").trim();
      if (cli === "claude" || cli === "grok") {
        for (const w of ["low", "medium", "high", "xhigh", "max"]) {
          const suf = "-" + w;
          if (val.length > suf.length && val.toLowerCase().endsWith(suf)) {
            return { model: val.slice(0, -suf.length), effort: w };
          }
        }
      }
      return { model: val, effort: "" };
    }
    function bindDisplayModel(b) {
      const m = String((b && b.model) || "");
      const eff = String((b && b.effort) || "").trim();
      if (eff && !m.toLowerCase().endsWith("-" + eff.toLowerCase())) return m + "-" + eff;
      return m;
    }
    function checkSetupWarnings(bindings) {
      const xhigh = [];
      const same_family = [];
      const byKey = Object.create(null);
      for (const b of bindings || []) {
        if (!b || !b.model) continue;
        byKey[b.activity + "/" + b.level] = b;
        if (splitModelFamily(b.model, b.effort).isXHigh) {
          xhigh.push({ activity: b.activity, level: b.level, cli: b.cli, model: bindDisplayModel(b) });
        }
      }
      for (const pair of REVIEW_PAIRS) {
        const writer = pair[0], reviewer = pair[1];
        const lvls = writer === "idea" ? ["all"] : ["easy", "normal", "risky"];
        for (const lvl of lvls) {
          const wb = byKey[writer + "/" + lvl], rb = byKey[reviewer + "/" + lvl];
          if (!wb || !rb || !wb.model || !rb.model) continue;
          const wf = splitModelFamily(wb.model, wb.effort).family;
          const rf = splitModelFamily(rb.model, rb.effort).family;
          if (wf && wf === rf) same_family.push({ writer, reviewer, level: lvl, family: wf });
        }
      }
      return { xhigh, same_family };
    }
    function setupWarningsHtml(xhList, sfList, confirmXHigh) {
      const xhHtml = xhList.length === 0 ? "" :
        '<div class="lv-err" role="alert"><strong>xhigh reasoning effort warning:</strong> high token cost on ' +
        xhList.map(w => esc(w.activity) + "/" + esc(w.level) + " (" + esc(w.cli) + " " + esc(w.model) + ")").join(", ") +
        '. <label class="su-inline"><input type="checkbox" id="su-confirm-xhigh"' + (confirmXHigh ? " checked" : "") + "> Confirm xhigh model choice</label></div>";
      const sfHtml = sfList.length === 0 ? "" :
        '<div class="su-warn"><strong>Review independence warning (same model family, same-model=yes):</strong> ' +
        sfList.map(s => esc(s.writer) + "/" + esc(s.level) + " and " + esc(s.reviewer) + " share family " + esc(s.family)).join("; ") + ".</div>";
      return xhHtml + sfHtml;
    }
    function setupView(a) {
      if (!a || !a.hasToken) {
        return '<div class="lv-empty"><h2>Setup locked</h2>' +
          "<p>Setup changes require an owner token minted from your own interactive terminal. Run <code>zn app --owner</code> (or <code>zn work --ui</code> from a clean terminal) and open the URL it prints.</p>" +
          '<p class="muted">The browser never stores the setup token on disk or inside an agent session.</p></div>';
      }
      if (a.err) {
        return '<div class="lv-err" role="alert">Setup error: ' + esc(a.err) + "</div>" +
          '<p class="muted">Re-open Setup with <code>zn app --owner</code> if this daemon restarted and issued a new session token.</p>';
      }
      if (!a.data) return empty("Loading setup configuration...");
      const d = a.data;
      const draft = a.draft || d;
      const curMode = String(draft.mode || d.mode || d.recommended_mode || "in-repo");
      const recMode = String(d.recommended_mode || "");
      const project = String(draft.project != null ? draft.project : (d.project || d.default_project || ""));
      const trackerAddr = String(draft.tracker_address != null ? draft.tracker_address : (d.tracker_address || ""));
      const gitignore = !!(draft.gitignore != null ? draft.gitignore : d.gitignore);
      const testCmd = String(draft.test_command != null ? draft.test_command : (d.test_command || ""));
      const webhookUrl = String(draft.webhook_url != null ? draft.webhook_url : (d.webhook_url || ""));
      const preset = String(draft.preset != null ? draft.preset : (d.preset || ""));
      const clis = Array.isArray(d.clis) ? d.clis : [];
      const bindings = Array.isArray(draft.bindings) ? draft.bindings : (Array.isArray(d.bindings) ? d.bindings : []);
      const computed = checkSetupWarnings(bindings);
      const warns = a.draft ? computed : (d.warnings || computed);
      const xhList = Array.isArray(warns.xhigh) ? warns.xhigh : computed.xhigh;
      const sfList = Array.isArray(warns.same_family) ? warns.same_family : computed.same_family;
      const confirmXHigh = !!draft.confirm_xhigh;

      const modeCards = SETUP_MODES.map(m => {
        const checked = curMode === m[0] ? " checked" : "";
        const rec = recMode === m[0] ? ' <span class="srcbadge">Recommended</span>' : "";
        return '<label class="su-mode"><input type="radio" name="su-mode" value="' + esc(m[0]) + '"' + checked + "> " +
          "<strong>" + esc(m[1]) + "</strong>" + rec + '<span class="muted">' + esc(m[2]) + "</span></label>";
      }).join("");

      const cliHtml = clis.map(c => {
        const models = Array.isArray(c.models) ? c.models : [];
        const status = !c.installed ? '<span class="muted">not installed</span>'
          : c.error ? '<span class="muted">scan error: ' + esc(c.error) + "</span>"
          : models.map(m => {
              const badge = m.is_new ? ' <span class="su-new">NEW</span>' : "";
              const lbl = m.label ? " (" + esc(m.label) + ")" : "";
              return '<span class="su-chip"><code>' + esc(m.id) + "</code>" + lbl + badge + "</span>";
            }).join(" ");
        return '<div class="su-cli"><strong>' + esc(c.name) + ":</strong> " + (status || '<span class="muted">no models</span>') + "</div>";
      }).join("");

      const presetOpts = [
        ["keep", "Keep current .models.toml"],
        ["agy", "Gemini 4 Cost-Optimal (recommended when agy installed)"],
        ["claude", "Claude Cost-Optimal"],
        ["custom", "Custom bindings"],
      ].map(p => '<option value="' + esc(p[0]) + '"' + (preset === p[0] ? " selected" : "") + ">" + esc(p[1]) + "</option>").join("");

      const bindRows = bindings.map((b, i) =>
        '<div class="su-bind"><span>' + esc(b.activity) + "/" + esc(b.level) + "</span>" +
        '<input type="text" class="su-bind-cli" data-idx="' + i + '" value="' + esc(b.cli) + '" aria-label="CLI for ' + esc(b.activity + " " + b.level) + '">' +
        '<input type="text" class="su-bind-model" data-idx="' + i + '" value="' + esc(bindDisplayModel(b)) + '" aria-label="Model for ' + esc(b.activity + " " + b.level) + '">' +
        "</div>"
      ).join("");

      const warnHtml = '<div id="su-warnings">' + setupWarningsHtml(xhList, sfList, confirmXHigh) + "</div>";

      const notice = d.lookup_notice ? '<p class="muted">' + esc(d.lookup_notice) + "</p>" : "";
      const saveErr = a.saveErr ? '<div class="lv-err" role="alert">' + esc(a.saveErr) + "</div>" : "";
      const saveMsg = a.saveMsg ? '<p class="su-ok" role="status">' + esc(a.saveMsg) + "</p>" : "";

      return '<section class="su-root"><div class="su-head"><h1>Setup</h1><p class="muted">Configure tracker mode, installed AI CLIs, test command and webhook notifications.</p>' + notice + "</div>" +
        saveErr + saveMsg +
        '<div class="su-card"><h2>Tracker &amp; Repository</h2><div class="su-modes">' + modeCards + "</div>" +
        '<label class="su-field"><span>Project name</span><input type="text" id="su-project" value="' + esc(project) + '"></label>' +
        (curMode === "separate" ? '<label class="su-field"><span>Tracker address</span><input type="text" id="su-tracker" value="' + esc(trackerAddr) + '"></label>' : "") +
        '<label class="su-inline"><input type="checkbox" id="su-gitignore"' + (gitignore ? " checked" : "") + "> Add ignore rules to tracked .gitignore</label></div>" +
        '<div class="su-card"><h2>AI CLIs &amp; Models</h2>' + cliHtml +
        '<label class="su-field"><span>Preset</span><select id="su-preset">' + presetOpts + "</select></label>" +
        warnHtml +
        (bindRows ? '<details class="su-details"><summary>Activity bindings (' + bindings.length + ")</summary>" + bindRows + "</details>" : "") +
        "</div>" +
        '<div class="su-card"><h2>Verification &amp; Webhook</h2>' +
        '<label class="su-field"><span>Test command</span><input type="text" id="su-test" value="' + esc(testCmd) + '"></label>' +
        '<label class="su-field"><span>Webhook URL (https://)</span><input type="url" id="su-webhook" placeholder="https://..." value="' + esc(webhookUrl) + '"></label></div>' +
        '<div class="su-actions"><button type="button" class="btn" id="su-save"' + (a.saving ? " disabled" : "") + ">" + (a.saving ? "Saving..." : "Save setup") + "</button></div>" +
        "</section>";
    }

    /* ------------------------------------------------------------------ f0630 Grand Plan pure engine */
    const GV_PRESETS = Object.freeze(["week", "month", "quarter", "half", "year", "6mo", "12mo", "ytd", "2year", "3year"]);
    const GV_STATES = Object.freeze(["done", "active", "blocked", "future"]);
    const GV_STATE_LABEL = Object.freeze({ done: "Done", active: "Running", blocked: "Blocked", future: "Future" });
    const GV_PROJ_SYMS = ["◆", "▲", "●", "■", "✦", "⬡"];
    const GV_PROJ_MAP = Object.freeze({
      "z-nile": Object.freeze({ idx: 0, sym: "◆", cls: "gv-proj-0" }),
      pickman: Object.freeze({ idx: 1, sym: "▲", cls: "gv-proj-1" }),
      arcade: Object.freeze({ idx: 2, sym: "●", cls: "gv-proj-2" }),
      portal: Object.freeze({ idx: 3, sym: "■", cls: "gv-proj-3" }),
      snake: Object.freeze({ idx: 4, sym: "✦", cls: "gv-proj-4" }),
      invaders: Object.freeze({ idx: 5, sym: "⬡", cls: "gv-proj-5" }),
      asteroids: Object.freeze({ idx: 0, sym: "◈", cls: "gv-proj-0" }),
      artillery: Object.freeze({ idx: 1, sym: "△", cls: "gv-proj-1" }),
    });
    function projectBadge(name) {
      const key = S(name);
      if (own(GV_PROJ_MAP, key)) return GV_PROJ_MAP[key];
      let h = 2166136261 >>> 0;
      for (let i = 0; i < key.length; i++) {
        h ^= key.charCodeAt(i);
        h = Math.imul(h, 16777619) >>> 0;
      }
      const idx = h % 6;
      return { idx, sym: GV_PROJ_SYMS[idx], cls: "gv-proj-" + idx };
    }
    function addUtcMonths(ms, delta) {
      const d = new Date(ms);
      const y = d.getUTCFullYear();
      const m = d.getUTCMonth() + delta;
      const ty = y + Math.floor(m / 12);
      const tm = ((m % 12) + 12) % 12;
      const lastDay = new Date(Date.UTC(ty, tm + 1, 0)).getUTCDate();
      const day = Math.min(d.getUTCDate(), lastDay);
      return Date.UTC(ty, tm, day, d.getUTCHours(), d.getUTCMinutes(), d.getUTCSeconds(), d.getUTCMilliseconds());
    }
    function parseYmd(raw, endOfDay) {
      const s = S(raw).trim();
      const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
      if (!m) return null;
      const y = +m[1], mo = +m[2], day = +m[3];
      const dt = new Date(Date.UTC(y, mo - 1, day, endOfDay ? 23 : 0, endOfDay ? 59 : 0, endOfDay ? 59 : 0, endOfDay ? 999 : 0));
      if (dt.getUTCFullYear() !== y || dt.getUTCMonth() !== mo - 1 || dt.getUTCDate() !== day) return null;
      return dt.getTime();
    }
    function timelineWindow(preset, nowMs, fromStr, toStr) {
      const now = Number.isFinite(+nowMs) ? +nowMs : env.now();
      const d = new Date(now);
      const y = d.getUTCFullYear(), mo = d.getUTCMonth(), day = d.getUTCDate();
      const p = S(preset) || "month";
      if (p === "custom") {
        const fs = S(fromStr).trim(), ts = S(toStr).trim();
        let start = -Infinity, end = Infinity;
        if (fs !== "") {
          const v = parseYmd(fs, false);
          if (v === null) return { error: "Invalid start date (use YYYY-MM-DD)" };
          start = v;
        }
        if (ts !== "") {
          const v = parseYmd(ts, true);
          if (v === null) return { error: "Invalid end date (use YYYY-MM-DD)" };
          end = v;
        }
        if (Number.isFinite(start) && Number.isFinite(end) && start > end) {
          return { error: "Start date must be on or before end date" };
        }
        return { start, end, label: (fs || "...") + " to " + (ts || "...") };
      }
      if (p === "week") {
        const dow = (d.getUTCDay() + 6) % 7;
        const start = Date.UTC(y, mo, day - dow, 0, 0, 0, 0);
        const end = Date.UTC(y, mo, day - dow + 6, 23, 59, 59, 999);
        return { start, end, label: "Week" };
      }
      if (p === "month") {
        const start = Date.UTC(y, mo, 1, 0, 0, 0, 0);
        const end = Date.UTC(y, mo + 1, 0, 23, 59, 59, 999);
        return { start, end, label: "Month" };
      }
      if (p === "quarter") {
        const q = Math.floor(mo / 3) * 3;
        const start = Date.UTC(y, q, 1, 0, 0, 0, 0);
        const end = Date.UTC(y, q + 3, 0, 23, 59, 59, 999);
        return { start, end, label: "Quarter" };
      }
      if (p === "half") {
        const h = mo < 6 ? 0 : 6;
        const start = Date.UTC(y, h, 1, 0, 0, 0, 0);
        const end = Date.UTC(y, h + 6, 0, 23, 59, 59, 999);
        return { start, end, label: "Half" };
      }
      if (p === "year") {
        return { start: Date.UTC(y, 0, 1, 0, 0, 0, 0), end: Date.UTC(y, 11, 31, 23, 59, 59, 999), label: "Year" };
      }
      if (p === "ytd") {
        return { start: Date.UTC(y, 0, 1, 0, 0, 0, 0), end: now, label: "YTD" };
      }
      if (p === "6mo") return { start: addUtcMonths(now, -6), end: now, label: "6mo" };
      if (p === "12mo") return { start: addUtcMonths(now, -12), end: now, label: "12mo" };
      if (p === "2year") return { start: addUtcMonths(now, -24), end: now, label: "2year" };
      if (p === "3year") return { start: addUtcMonths(now, -36), end: now, label: "3year" };
      if (p === "all") return { start: -Infinity, end: Infinity, label: "All" };
      return { error: "Unknown timeline preset: " + p };
    }
    function effectiveDeps(unit, indexById, raftOfMember) {
      if (!unit) return [];
      const raw = (unit.depends_on || []).slice();
      const memberSet = new Set(unit.kind === "raft" ? (unit.members || []) : []);
      if (unit.kind === "raft") {
        for (const mid of unit.members || []) {
          const mu = indexById && indexById.get(mid);
          if (mu && Array.isArray(mu.depends_on)) {
            for (const d of mu.depends_on) raw.push(d);
          }
        }
      }
      const out = new Set();
      for (const d of raw) {
        if (!d || d === unit.id) continue;
        if (memberSet.has(d)) continue;
        const mapped = raftOfMember && raftOfMember.has(d) ? raftOfMember.get(d) : d;
        if (!mapped || mapped === unit.id) continue;
        out.add(mapped);
      }
      return Array.from(out).sort();
    }
    function classifyState(unit, indexById, activeSet, effectiveDepsOf) {
      if (!unit) return null;
      if (unit.state === "closed" || unit.state === "retired" || unit.state === "withdrawn") return null;
      if (unit.state === "done") return "done";
      if (unit.state === "active" || (activeSet && activeSet.has(unit.id))) return "active";
      if (unit.kind === "raft" && activeSet && (unit.members || []).some(m => activeSet.has(m))) return "active";
      const deps = typeof effectiveDepsOf === "function" ? effectiveDepsOf(unit) : [];
      for (const d of deps) {
        const du = indexById && indexById.get(d);
        if (du && (du.state === "backlog" || du.state === "active")) return "blocked";
      }
      return "future";
    }
    const GV_TIERS = Object.freeze(["past", "current", "blocking", "blocked", "future"]);
    const GV_TIER_LABEL = Object.freeze({ past: "Past", current: "Current", blocking: "Blocking", blocked: "Blocked", future: "Future" });
    const GV_RUNGS = Object.freeze(["past", "current", "blocking", "blocked", "future", "backlog"]);
    const GV_RUNG_LABEL = Object.freeze({ past: "Recently Done", current: "Running", blocking: "Blocking", blocked: "Blocked", future: "Future", backlog: "Backlog" });
    const GV_PLACEMENTS = Object.freeze(["running", "blocked", "blocking", "ready", "recent"]);
    const GV_PLACEMENT_LABEL = Object.freeze({ running: "Running Now", blocked: "Blocked", blocking: "Blocking Critical Path", ready: "Ready", recent: "Most Recent" });
    const GV_AXIS_STATE = Object.freeze({ running: "active", blocked: "active", blocking: "active", ready: "upcoming", recent: "completed", done: "completed" });
    const GV_RISKS = Object.freeze(["easy", "normal", "risky"]);
    const GP_RECENT_DAYS = 7;
    function deadlineStatus(deadlineStr, nowMs, isDone) {
      const d = S(deadlineStr).trim();
      const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(d);
      if (!m) return { deadline: "", daysLeft: null, urgency: "none", label: "" };
      const yy = Number(m[1]), mm = Number(m[2]), dd = Number(m[3]);
      const dt = new Date(Date.UTC(yy, mm - 1, dd));
      if (dt.getUTCFullYear() !== yy || dt.getUTCMonth() + 1 !== mm || dt.getUTCDate() !== dd) {
        return { deadline: "", daysLeft: null, urgency: "none", label: "" };
      }
      const nowDate = new Date(nowMs == null ? env.now() : nowMs);
      const todayUTC = Date.UTC(nowDate.getUTCFullYear(), nowDate.getUTCMonth(), nowDate.getUTCDate());
      const dueUTC = Date.UTC(yy, mm - 1, dd);
      const daysLeft = Math.floor((dueUTC - todayUTC) / 86400000);
      if (isDone === true) {
        return { deadline: d, daysLeft, urgency: "done", label: "due " + d };
      }
      if (daysLeft < 0) {
        return { deadline: d, daysLeft, urgency: "overdue", label: "overdue " + (-daysLeft) + "d" };
      }
      if (daysLeft <= 3) {
        return { deadline: d, daysLeft, urgency: "urgent", label: daysLeft === 0 ? "due today" : "due in " + daysLeft + "d" };
      }
      if (daysLeft <= 7) {
        return { deadline: d, daysLeft, urgency: "soon", label: "due in " + daysLeft + "d" };
      }
      return { deadline: d, daysLeft, urgency: "on-track", label: "due " + d };
    }
    function unitDecisionsSummary(u, indexById) {
      if (!u) return { count: 0, none: false };
      const ownCount = Z(u.decisions_count);
      const ownNone = u.decisions_none === true;
      if (u.kind !== "raft" || !Array.isArray(u.members) || !u.members.length || !indexById) {
        return { count: ownCount, none: ownCount === 0 && ownNone };
      }
      let memberCount = 0;
      let memberNone = false;
      for (const mid of u.members) {
        const mu = indexById.get(mid);
        if (!mu) continue;
        memberCount += Z(mu.decisions_count);
        if (mu.decisions_none === true) memberNone = true;
      }
      const count = ownCount > 0 ? ownCount : memberCount;
      return { count, none: count === 0 && (ownNone || memberNone) };
    }
    function buildWalkthroughSteps(fullItem) {
      if (!isObj(fullItem)) return { state: "missing", steps: [], errors: [] };
      const errors = [];
      const steps = [];
      let sawNone = false;
      const collect = (itemId, dec) => {
        if (!isObj(dec)) return;
        if (Array.isArray(dec.errors) && dec.errors.length) {
          for (const e of dec.errors) {
            const msg = S(e);
            if (msg) errors.push(itemId && itemId !== S(fullItem.id) ? itemId + ": " + msg : msg);
          }
          return;
        }
        if (dec.none === true) sawNone = true;
        if (Array.isArray(dec.entries)) {
          for (const e of dec.entries) {
            if (!isObj(e)) continue;
            steps.push({
              itemId: S(itemId),
              id: S(e.id),
              stage: S(e.stage),
              date: S(e.date),
              title: S(e.title),
              trigger: S(e.trigger),
              choice: S(e.choice),
              alternatives: S(e.alternatives),
              pros: S(e.pros),
              cons: S(e.cons),
              ref: S(e.ref),
            });
          }
        }
      };
      collect(S(fullItem.id), fullItem.decisions);
      if (Array.isArray(fullItem.member_items)) {
        for (const mi of fullItem.member_items) {
          if (isObj(mi)) collect(S(mi.id), mi.decisions);
        }
      }
      if (errors.length) return { state: "error", steps, errors };
      if (steps.length > 0) return { state: "ok", steps, errors: [] };
      if (sawNone) return { state: "none", steps: [], errors: [] };
      return { state: "missing", steps: [], errors: [] };
    }
    const GV_TIER_RANK = Object.freeze({ past: 0, current: 1, blocking: 2, blocked: 3, future: 4, backlog: 5 });
    const GV_CFD_LAYERS = Object.freeze([
      Object.freeze({ key: "done", rung: "past", label: "Done", token: "--cfd-done" }),
      Object.freeze({ key: "running", rung: "current", label: "Run", token: "--cfd-run" }),
      Object.freeze({ key: "blocking", rung: "blocking", label: "Blk'ing", token: "--cfd-blocking" }),
      Object.freeze({ key: "blocked", rung: "blocked", label: "Blkd", token: "--cfd-blocked" }),
      Object.freeze({ key: "ready", rung: "future", label: "Ready", token: "--cfd-ready" }),
      Object.freeze({ key: "draft", rung: "backlog", label: "Draft", token: "--cfd-draft" }),
    ]);
    const GV_CFD_RUNG_KEY = Object.freeze({
      past: "done",
      current: "running",
      blocking: "blocking",
      blocked: "blocked",
      future: "ready",
      backlog: "draft",
    });
    function normCfdCount(v) {
      const n = Number(v);
      return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
    }
    function emptyCfdCounts() {
      return { done: 0, running: 0, blocking: 0, blocked: 0, ready: 0, draft: 0 };
    }
    function formatCfdDate(sec) {
      return typeof sec === "number" && Number.isFinite(sec) && sec > 0
        ? new Date(sec * 1000).toISOString().slice(5, 10)
        : "—";
    }
    function buildCfdSeries(counts, startSec, endSec, points) {
      const src = isObj(counts) ? counts : {};
      const live = {
        done: normCfdCount(src.done),
        running: normCfdCount(src.running),
        blocking: normCfdCount(src.blocking),
        blocked: normCfdCount(src.blocked),
        ready: normCfdCount(src.ready),
        draft: normCfdCount(src.draft),
      };
      const total = live.done + live.running + live.blocking + live.blocked + live.ready + live.draft;
      const nPts = Math.max(2, Math.floor(Number(points) || 8));
      const sRaw = Number(startSec);
      const eRaw = Number(endSec);
      const sOk = Number.isFinite(sRaw) && sRaw > 0;
      const eOk = Number.isFinite(eRaw) && eRaw > 0;
      const sSec = sOk ? sRaw : (eOk ? eRaw : 0);
      const eSec = eOk ? Math.max(sSec, eRaw) : sSec;
      const out = [];
      for (let i = 0; i < nPts; i++) {
        const t = i / (nPts - 1);
        const date = (sSec > 0 || eSec > 0) ? formatCfdDate(sSec + (eSec - sSec) * t) : "—";
        if (i === nPts - 1) {
          out.push({
            date,
            done: live.done,
            running: live.running,
            blocking: live.blocking,
            blocked: live.blocked,
            ready: live.ready,
            draft: live.draft,
          });
          continue;
        }
        const done = Math.min(total, Math.round(live.done * t));
        const rem = total - done;
        const running = Math.min(rem, Math.round(live.running * (0.25 + 0.75 * t)));
        const blocking = Math.min(rem - running, Math.round(live.blocking * t));
        const blocked = Math.min(rem - running - blocking, Math.round(live.blocked * t));
        const ready = Math.min(rem - running - blocking - blocked, Math.round(live.ready * (0.2 + 0.8 * t)));
        const draft = rem - running - blocking - blocked - ready;
        out.push({ date, done, running, blocking, blocked, ready, draft });
      }
      return out;
    }
    function roundTenth(v) {
      return Math.round(v * 10) / 10;
    }
    function estimatePhaseHours(counts) {
      const src = isObj(counts) ? counts : {};
      const done = normCfdCount(src.done);
      const running = normCfdCount(src.running);
      const blocking = normCfdCount(src.blocking);
      const blocked = normCfdCount(src.blocked);
      const ready = normCfdCount(src.ready);
      const draft = normCfdCount(src.draft);
      if (done + running + blocking + blocked + ready + draft === 0) {
        return { waiting: 0, designing: 0, implementing: 0, reviewing: 0, estimated: true };
      }
      return {
        waiting: roundTenth(blocked * 2.5 + blocking * 1.5 + ready * 0.5 + done * 0.4),
        designing: roundTenth(ready * 0.8 + done * 0.6 + running * 0.5 + blocked * 0.4 + blocking * 0.4),
        implementing: roundTenth(done * 1.2 + running * 0.9 + blocking * 0.6),
        reviewing: roundTenth(done * 0.5 + running * 0.3 + blocking * 0.2),
        estimated: true,
      };
    }
    function isPreparedUnit(u) {
      if (!u) return false;
      if (u.kind === "raft") return true;
      if (u.design_stage) return u.design_stage === "ready" || u.design_stage === "reviewed";
      return Array.isArray(u.design) && u.design.length > 0;
    }
    function classifyTier(unit, indexById, activeSet, waitingSet, effectiveDepsOf, unlandedDepCountOf) {
      if (!unit) return null;
      if (unit.state === "closed" || unit.state === "retired" || unit.state === "withdrawn") return null;
      if (unit.state === "done") return "past";
      const isWaiting = !!(waitingSet && (waitingSet.has(unit.id) || (unit.kind === "raft" && (unit.members || []).some(m => waitingSet.has(m)))));
      const deps = typeof effectiveDepsOf === "function" ? effectiveDepsOf(unit) : [];
      let hasUnmetDep = false;
      for (const d of deps) {
        const du = indexById && indexById.get(d);
        if (du && (du.state === "backlog" || du.state === "active")) { hasUnmetDep = true; break; }
      }
      if (hasUnmetDep || isWaiting) return "blocked";
      if (typeof unlandedDepCountOf === "function" && unlandedDepCountOf(unit.id) > 0) return "blocking";
      const isActive = unit.state === "active" || !!(activeSet && (activeSet.has(unit.id) || (unit.kind === "raft" && (unit.members || []).some(m => activeSet.has(m)))));
      if (isActive) return "current";
      return "future";
    }
    function classifyRung(unit, indexById, activeSet, waitingSet, effectiveDepsOf, unlandedDepCountOf) {
      if (!unit) return null;
      if (unit.state === "closed" || unit.state === "retired" || unit.state === "withdrawn") return null;
      if (unit.state === "done") return "past";
      const isActive = unit.state === "active" || !!(activeSet && (activeSet.has(unit.id) || (unit.kind === "raft" && (unit.members || []).some(m => activeSet.has(m)))));
      const isWaiting = !!(waitingSet && (waitingSet.has(unit.id) || (unit.kind === "raft" && (unit.members || []).some(m => waitingSet.has(m)))));
      const deps = typeof effectiveDepsOf === "function" ? effectiveDepsOf(unit) : [];
      let hasUnmetDep = false;
      for (const d of deps) {
        const du = indexById && indexById.get(d);
        if (du && (du.state === "backlog" || du.state === "active")) { hasUnmetDep = true; break; }
      }
      if (isActive && !isWaiting) return "current";
      if (hasUnmetDep || isWaiting) return "blocked";
      if (typeof unlandedDepCountOf === "function" && unlandedDepCountOf(unit.id) > 0) return "blocking";
      return isPreparedUnit(unit) ? "future" : "backlog";
    }
    const GV_ACTIVE_STATES = new Set(["loading", "warming", "refreshing", "building"]);
    const isActiveSourceState = s => typeof s === "string" && GV_ACTIVE_STATES.has(s.trim().toLowerCase());
    const isUnitsOk = resp => !!(resp && resp.state === "ok" && isObj(resp.facts) && Array.isArray(resp.facts.units));
    const isThemesOk = resp => !!(resp && resp.state === "ok" && isObj(resp.facts) && Array.isArray(resp.facts.themes));
    function normSourceInfo(resp, ok, meta, kindLabel) {
      meta = isObj(meta) ? meta : {};
      const busy = meta.busy === true;
      const err = S(meta.err).trim();
      const old = meta.old === true;
      const why = resp ? S(resp.why).trim() : "";
      const rawPhase = resp && typeof resp.phase === "string" ? resp.phase.trim() : "";
      const respStarted = resp && Number.isFinite(resp.startedAt) && resp.startedAt > 0 ? resp.startedAt : (resp && Number.isFinite(resp.started_at) && resp.started_at > 0 ? resp.started_at : null);
      const metaStarted = Number.isFinite(meta.startedAt) && meta.startedAt > 0 ? meta.startedAt : null;
      const attempts = Number.isFinite(meta.attempts) && meta.attempts > 0 ? Math.floor(meta.attempts) : 0;
      const retryRaw = resp ? (Number.isFinite(resp.retryIn) ? resp.retryIn : Number.isFinite(resp.retry_in) ? resp.retry_in : Number.isFinite(resp.retryAfter) ? resp.retryAfter : Number.isFinite(resp.retry_after) ? resp.retry_after : null) : null;
      const retryAfter = retryRaw !== null && retryRaw > 0 ? retryRaw : null;
      const progress = resp && Number.isFinite(resp.progress) && resp.progress >= 0 && resp.progress <= 100 ? Math.round(resp.progress) : null;
      let status = "loading";
      if (ok) {
        status = "ok";
      } else if (old) {
        status = "old";
      } else if (resp && typeof resp.state === "string") {
        const rawSt = resp.state.trim().toLowerCase();
        if (rawSt === "ok") status = busy ? "refreshing" : "unreadable";
        else if (GV_ACTIVE_STATES.has(rawSt)) status = err ? (busy ? "refreshing" : "error") : rawSt;
        else status = busy ? "refreshing" : (rawSt || "absent");
      } else {
        status = err && !busy ? "error" : "loading";
      }
      const active = GV_ACTIVE_STATES.has(status);
      const retryingAfterErr = active && busy && !!err && status === "refreshing";
      const defaultPhase = status === "loading" ? "fetching data" : status === "warming" ? "warming cache" : status === "refreshing" ? "checking for updates" : status === "building" ? (kindLabel === "Themes facts" ? "building theme facts" : "building index") : "";
      return {
        status,
        active,
        phase: active ? ((retryingAfterErr ? "" : rawPhase) || defaultPhase) : "",
        why,
        err,
        startedAt: active ? (retryingAfterErr ? metaStarted : (respStarted != null ? respStarted : metaStarted)) : null,
        attempts,
        retryAfter,
        progress,
      };
    }
    function buildModel(a) {
      a = a || {};
      const nowMs = a.nowMs == null ? env.now() : a.nowMs;
      const unitsResp = isObj(a.unitsResp) ? a.unitsResp : null;
      const themesResp = isObj(a.themesResp) ? a.themesResp : null;
      const approvalsResp = isObj(a.approvalsResp) ? a.approvalsResp : null;
      const stateResp = isObj(a.stateResp) ? a.stateResp : null;
      const flt = isObj(a.filter) ? a.filter : {};
      const tl = isObj(a.timeline) ? a.timeline : { preset: "month", from: "", to: "" };
      const selectedId = S(a.selectedId);
      const sixRungs = a.sixRungs === true;
      const doneScope = a.doneScope === "related" ? "related" : "all";
      const sortColumns = a.sortColumns === "activity" ? "activity" : "alpha";
      const tierList = sixRungs ? GV_RUNGS : GV_TIERS;
      const tierLabels = sixRungs ? GV_RUNG_LABEL : GV_TIER_LABEL;

      const unitsOk = isUnitsOk(unitsResp);
      const thOk = isThemesOk(themesResp);
      const unitsInfo = normSourceInfo(unitsResp, unitsOk, a.unitsMeta, "Units index");
      const themesInfo = normSourceInfo(themesResp, thOk, a.themesMeta, "Themes facts");
      const unitsStatus = unitsInfo.status;
      const apOk = !!(approvalsResp && approvalsResp.state === "ok" && isObj(approvalsResp.facts) && Array.isArray(approvalsResp.facts.themes));

      const indexById = new Map();
      const allUnits = [];
      if (unitsOk) {
        for (const raw of unitsResp.facts.units) {
          if (!isObj(raw) || typeof raw.id !== "string" || indexById.has(raw.id)) continue;
          const u = normUnit(raw);
          indexById.set(u.id, u);
          allUnits.push(u);
        }
      }
      const raftOfMember = new Map();
      for (const u of allUnits) {
        if (u.kind === "raft") {
          for (const m of u.members) if (indexById.has(m)) raftOfMember.set(m, u.id);
        }
      }
      const activeSet = new Set();
      const holderOf = new Map();
      const workerHandleOf = new Map();
      const shortHolderOf = new Map();
      const activityOfClaim = new Map();
      if (stateResp) {
        for (const c of Array.isArray(stateResp.claims) ? stateResp.claims : []) {
          if (isObj(c) && typeof c.unit === "string") {
            activeSet.add(c.unit);
            const rawW = S(c.worker).trim();
            const shortW = rawW.split("@")[0];
            holderOf.set(c.unit, shortW + (c.activity ? " · " + S(c.activity) : ""));
            if (rawW) workerHandleOf.set(c.unit, rawW);
            shortHolderOf.set(c.unit, shortW);
            if (c.activity) activityOfClaim.set(c.unit, S(c.activity));
          }
        }
        for (const w of Array.isArray(stateResp.workers) ? stateResp.workers : []) {
          if (isObj(w) && isObj(w.holds) && typeof w.holds.unit === "string") {
            activeSet.add(w.holds.unit);
            const rawW = S(w.id).trim();
            const shortW = rawW.split("@")[0];
            holderOf.set(w.holds.unit, shortW + (w.holds.activity ? " · " + S(w.holds.activity) : ""));
            if (rawW) workerHandleOf.set(w.holds.unit, rawW);
            shortHolderOf.set(w.holds.unit, shortW);
            if (w.holds.activity) activityOfClaim.set(w.holds.unit, S(w.holds.activity));
          }
        }
      }
      if (thOk) {
        for (const t of themesResp.facts.themes) {
          if (!isObj(t)) continue;
          for (const tu of Array.isArray(t.units) ? t.units : []) {
            if (isObj(tu) && tu.phase === "flight" && typeof tu.id === "string") activeSet.add(tu.id);
          }
        }
      }

      const effCache = new Map();
      const effOf = u => {
        if (!effCache.has(u.id)) effCache.set(u.id, effectiveDeps(u, indexById, raftOfMember));
        return effCache.get(u.id);
      };

      const projSet = new Set();
      const tribSet = new Set();
      for (const u of allUnits) {
        if (u.project) projSet.add(u.project);
        if (u.tributary && (u.state === "backlog" || u.state === "active" || u.state === "done")) tribSet.add(u.tributary);
      }
      if (thOk) {
        for (const t of themesResp.facts.themes) {
          if (!isObj(t)) continue;
          if (t.project) projSet.add(S(t.project));
          if (t.id) tribSet.add(S(t.id));
        }
      }
      const approvalTickets = new Map();
      if (apOk) {
        for (const t of approvalsResp.facts.themes) {
          if (!isObj(t)) continue;
          if (t.project) projSet.add(S(t.project));
          if (t.id) tribSet.add(S(t.id));
          for (const rf of Array.isArray(t.rafts) ? t.rafts : []) {
            for (const tk of isObj(rf) && Array.isArray(rf.tickets) ? rf.tickets : []) {
              if (isObj(tk) && typeof tk.id === "string" && !approvalTickets.has(tk.id)) {
                approvalTickets.set(tk.id, { ticket: tk, raft: rf, theme: t });
              }
            }
          }
        }
      }

      const waitingSet = new Set();
      const waitKindOf = new Map();
      const waitList = waitingItems(approvalsResp, themesResp, unitsResp);
      for (const w of waitList) {
        waitingSet.add(w.id);
        if (w.kind === "question" || !waitKindOf.has(w.id)) waitKindOf.set(w.id, w.kind);
      }

      const tw = timelineWindow(tl.preset || "month", nowMs, tl.from || "", tl.to || "");
      const selProjects = new Set(Array.isArray(flt.projects) ? flt.projects : []);
      const selTribs = new Set(Array.isArray(flt.tributaries) ? flt.tributaries : []);
      const selStates = new Set(Array.isArray(flt.states) ? flt.states : GV_STATES);
      const waitingOnly = flt.waitingOnly === true;
      const selRisks = new Set(Array.isArray(flt.risks) ? flt.risks : []);
      const selAssignees = new Set(Array.isArray(flt.assignees) ? flt.assignees : []);
      const selPocs = new Set(Array.isArray(flt.pocs) ? flt.pocs : []);
      const selWorkedBy = new Set(Array.isArray(flt.workedBy) ? flt.workedBy : []);
      const searchQ = S(flt.query || "").trim().toLowerCase();
      const layoutName = S(a.layout || "grand-plan");

      const allTopUnits = allUnits.filter(u => !raftOfMember.has(u.id));
      const blockedByTribsMap = new Map();
      const blockingTribsMap = new Map();
      const globalXUpMap = new Map();
      const globalXDownMap = new Map();
      const tribLastRun = new Map();
      const tribFirstSince = new Map();
      const cfdCountsByTrib = new Map();
      const addTribEdge = (map, k, v) => {
        if (!map.has(k)) map.set(k, new Set());
        map.get(k).add(v);
      };
      const addXRef = (map, id, ref) => {
        if (!map.has(id)) map.set(id, []);
        const list = map.get(id);
        if (!list.some(x => x.trib === ref.trib)) list.push(ref);
      };
      const bumpLastRun = (trib, sec) => {
        if (typeof sec !== "number" || !Number.isFinite(sec) || sec < 0) return;
        const prev = tribLastRun.get(trib) || 0;
        if (sec > prev) tribLastRun.set(trib, sec);
        if (sec > 0) {
          const prevMin = tribFirstSince.get(trib) || 0;
          if (!prevMin || sec < prevMin) tribFirstSince.set(trib, sec);
        }
      };
      for (const u of allTopUnits) {
        if (u.state === "closed" || u.state === "retired" || u.state === "withdrawn") continue;
        const uTrib = u.tributary || "unsorted";
        bumpLastRun(uTrib, u.since);
        if (u.state !== "backlog" && u.state !== "active") continue;
        for (const d of effOf(u)) {
          const du = indexById.get(d);
          if (!du || (du.state !== "backlog" && du.state !== "active")) continue;
          const dTrib = du.tributary || "unsorted";
          if (dTrib !== uTrib) {
            addTribEdge(blockedByTribsMap, uTrib, dTrib);
            addTribEdge(blockingTribsMap, dTrib, uTrib);
            addXRef(globalXUpMap, u.id, { trib: dTrib, id: du.id, proj: du.project || "" });
            addXRef(globalXDownMap, du.id, { trib: uTrib, id: u.id, proj: u.project || "" });
          }
        }
      }
      if (thOk) {
        for (const t of themesResp.facts.themes) {
          if (!isObj(t) || !t.id) continue;
          const tTrib = S(t.id);
          for (const tu of Array.isArray(t.units) ? t.units : []) {
            if (isObj(tu)) bumpLastRun(tTrib, tu.since);
          }
        }
      }
      const tribPurposes = new Map();
      const tribMetaMap = new Map();
      if (thOk) {
        const sortedThemes = themesResp.facts.themes.filter(t => isObj(t) && t.id).slice().sort((p, q) => {
          const pa = S(p.project), pb = S(q.project);
          return pa < pb ? -1 : pa > pb ? 1 : 0;
        });
        for (const t of sortedThemes) {
          const tid = S(t.id);
          if (!tribMetaMap.has(tid)) tribMetaMap.set(tid, { deadline: "", poc: "", assignees: new Set() });
          const tm = tribMetaMap.get(tid);
          const dl = S(t.deadline).trim();
          if (!tm.deadline && dl) tm.deadline = dl;
          const poc = S(t.poc).trim();
          if (!tm.poc && poc) tm.poc = poc;
          for (const aName of L(t.assignees)) {
            const s = aName.trim();
            if (s) tm.assignees.add(s);
          }
          const pText = S(t.purpose).trim();
          if (!pText) continue;
          if (!tribPurposes.has(tid)) tribPurposes.set(tid, []);
          const list = tribPurposes.get(tid);
          const proj = S(t.project);
          if (!list.some(x => x.project === proj && x.text === pText)) {
            list.push({ project: proj, text: pText });
          }
        }
      }
      const tribMetaOf = tid => {
        const m = tribMetaMap.get(tid);
        if (!m) return { deadline: "", poc: "", assignees: [] };
        return { deadline: m.deadline, poc: m.poc, assignees: Array.from(m.assignees).sort() };
      };
      const unitWorkedByOf = u => {
        const set = new Set();
        for (const w of L(u.worked_by)) { const s = w.trim(); if (s) set.add(s); }
        const wh = workerHandleOf.get(u.id);
        if (wh) set.add(wh);
        return Array.from(set).sort();
      };
      const unitMatchAssignees = u => {
        const set = new Set();
        for (const h of L(u.assignees)) { const s = h.trim(); if (s) set.add(s); }
        const tm = tribMetaMap.get(u.tributary || "unsorted");
        if (tm) for (const h of tm.assignees) set.add(h);
        if (u.kind === "raft") {
          for (const mid of u.members || []) {
            const mu = indexById.get(mid);
            if (!mu) continue;
            for (const h of L(mu.assignees)) { const s = h.trim(); if (s) set.add(s); }
          }
        }
        return set;
      };
      const unitMatchWorkedBy = u => {
        const set = new Set(unitWorkedByOf(u));
        if (u.kind === "raft") {
          for (const mid of u.members || []) {
            const mu = indexById.get(mid);
            if (!mu) continue;
            for (const h of unitWorkedByOf(mu)) set.add(h);
          }
        }
        return set;
      };
      const unitIsWaiting = u => {
        if (waitingSet.has(u.id) || waitKindOf.has(u.id) || u.has_open_human || u.has_questions) return true;
        if (u.kind === "raft") {
          return (u.members || []).some(mid => {
            const mu = indexById.get(mid);
            return waitingSet.has(mid) || waitKindOf.has(mid) || (mu && (mu.has_open_human || mu.has_questions));
          });
        }
        return false;
      };
      const allAssigneesSet = new Set();
      const allPocsSet = new Set();
      const allWorkedBySet = new Set();
      for (const tm of tribMetaMap.values()) {
        if (tm.poc) allPocsSet.add(tm.poc);
        for (const h of tm.assignees) allAssigneesSet.add(h);
      }
      for (const u of allUnits) {
        if (u.state === "closed" || u.state === "retired" || u.state === "withdrawn") continue;
        for (const h of L(u.assignees)) { const s = h.trim(); if (s) allAssigneesSet.add(s); }
        for (const h of unitWorkedByOf(u)) allWorkedBySet.add(h);
      }
      const unlandedDepCount = new Map();
      for (const u of allTopUnits) {
        if (u.state !== "backlog" && u.state !== "active") continue;
        for (const d of effOf(u)) {
          unlandedDepCount.set(d, (unlandedDepCount.get(d) || 0) + 1);
        }
      }
      const unlandedDepCountOf = id => unlandedDepCount.get(id) || 0;
      let undatedDone = 0;
      const stateOf = new Map();
      const tierOf = new Map();
      const tierFn = sixRungs ? classifyRung : classifyTier;
      for (const u of allUnits) {
        stateOf.set(u.id, classifyState(u, indexById, activeSet, effOf));
        tierOf.set(u.id, tierFn(u, indexById, activeSet, waitingSet, effOf, unlandedDepCountOf));
      }
      for (const u of allTopUnits) {
        if (stateOf.get(u.id) === "done" && u.since == null) undatedDone++;
        if (u.state === "closed" || u.state === "retired" || u.state === "withdrawn") continue;
        const uTrib = u.tributary || "unsorted";
        const rung = classifyRung(u, indexById, activeSet, waitingSet, effOf, unlandedDepCountOf);
        const key = GV_CFD_RUNG_KEY[rung];
        if (!key) continue;
        let bucket = cfdCountsByTrib.get(uTrib);
        if (!bucket) { bucket = emptyCfdCounts(); cfdCountsByTrib.set(uTrib, bucket); }
        bucket[key]++;
      }

      const matchesSearch = u => {
        if (!searchQ) return true;
        if (S(u.id).toLowerCase().indexOf(searchQ) >= 0) return true;
        if (S(u.title).toLowerCase().indexOf(searchQ) >= 0) return true;
        if (S(u.project).toLowerCase().indexOf(searchQ) >= 0) return true;
        if (S(u.tributary).toLowerCase().indexOf(searchQ) >= 0) return true;
        if (Array.isArray(u.members) && u.members.some(m => S(m).toLowerCase().indexOf(searchQ) >= 0)) return true;
        return false;
      };
      const baseVisible = allTopUnits.filter(u => {
        const st = stateOf.get(u.id);
        if (!st || !selStates.has(st)) return false;
        if (selProjects.size > 0 && !selProjects.has(u.project)) return false;
        if (selTribs.size > 0 && !selTribs.has(u.tributary)) return false;
        if (waitingOnly && !unitIsWaiting(u)) return false;
        if (selRisks.size > 0 && !selRisks.has(u.risk)) return false;
        if (selAssignees.size > 0) {
          const ma = unitMatchAssignees(u);
          let ok = false;
          for (const h of selAssignees) if (ma.has(h)) { ok = true; break; }
          if (!ok) return false;
        }
        if (selPocs.size > 0) {
          const tm = tribMetaMap.get(u.tributary || "unsorted");
          const poc = tm ? tm.poc : "";
          if (!poc || !selPocs.has(poc)) return false;
        }
        if (selWorkedBy.size > 0) {
          const mw = unitMatchWorkedBy(u);
          let ok = false;
          for (const h of selWorkedBy) if (mw.has(h)) { ok = true; break; }
          if (!ok) return false;
        }
        if (searchQ && !matchesSearch(u)) return false;
        if (st === "done") {
          if (tw.error) return false;
          if (u.since == null) {
            if (!(layoutName === "grand-plan" && (tl.preset || "month") === "all")) return false;
          } else {
            const ms = u.since * 1000;
            if (ms < tw.start || ms > tw.end) return false;
          }
        }
        return true;
      });
      // When doneScope === "related" and non-done units are shown, keep up to 2 most relevant Done units per active
      // tributary (prioritizing direct dependencies of visible open units first, newest first) so Recently Done stays
      // crisp at the top while Running & Blocking remain visible above the fold.
      let visibleUnits = baseVisible;
      const hiddenDoneCount = { n: 0 };
      if (doneScope === "related" && selStates.has("done") && selStates.size > 1) {
        const openVis = baseVisible.filter(u => stateOf.get(u.id) !== "done");
        if (openVis.length > 0) {
          const directDeps = new Set();
          const activeTribs = new Set();
          for (const u of openVis) {
            activeTribs.add(u.tributary || "unsorted");
            for (const d of effOf(u)) directDeps.add(d);
          }
          const doneVis = baseVisible
            .filter(u => stateOf.get(u.id) === "done")
            .sort((p, q) => ((directDeps.has(q.id) ? 1 : 0) - (directDeps.has(p.id) ? 1 : 0)) || ((q.since || 0) - (p.since || 0)));
          const keptIds = new Set();
          const countByTrib = new Map();
          for (const u of doneVis) {
            const tr = u.tributary || "unsorted";
            if (!activeTribs.has(tr) && !directDeps.has(u.id)) continue;
            const c = countByTrib.get(tr) || 0;
            if (c < 2) { keptIds.add(u.id); countByTrib.set(tr, c + 1); }
          }
          visibleUnits = baseVisible.filter(u => {
            if (stateOf.get(u.id) !== "done") return true;
            if (keptIds.has(u.id)) return true;
            hiddenDoneCount.n++;
            return false;
          });
        }
      }

      const topoMembers = (mids) => {
        const list = Array.isArray(mids) ? mids.slice() : [];
        const inSet = new Set(list);
        const mAdj = new Map();
        const mIn = new Map();
        for (const id of list) { mAdj.set(id, []); mIn.set(id, 0); }
        for (const id of list) {
          const mu = indexById.get(id);
          if (!mu) continue;
          const seenD = new Set();
          for (const d of mu.depends_on || []) {
            if (!inSet.has(d) || d === id || seenD.has(d)) continue;
            seenD.add(d);
            mAdj.get(d).push(id);
            mIn.set(id, mIn.get(id) + 1);
          }
        }
        const q = list.filter(id => mIn.get(id) === 0).sort();
        const out = [];
        const placed = new Set();
        while (q.length) {
          const cur = q.shift();
          if (placed.has(cur)) continue;
          placed.add(cur);
          out.push(cur);
          for (const nxt of mAdj.get(cur) || []) {
            mIn.set(nxt, mIn.get(nxt) - 1);
            if (mIn.get(nxt) === 0) { q.push(nxt); q.sort(); }
          }
        }
        for (const id of list.slice().sort()) if (!placed.has(id)) out.push(id);
        return out;
      };

      const visibleById = new Map();
      const nodeMap = new Map();
      for (const u of visibleUnits) {
        visibleById.set(u.id, u);
        const deps = effOf(u);
        let unmetCount = 0;
        for (const d of deps) {
          const du = indexById.get(d);
          if (du && (du.state === "backlog" || du.state === "active")) unmetCount++;
        }
        const isWaiting = waitingSet.has(u.id) || (u.kind === "raft" && (u.members || []).some(m => waitingSet.has(m)));
        let wKind = waitKindOf.get(u.id) || "";
        if (!wKind && u.kind === "raft") {
          for (const m of u.members || []) {
            if (waitKindOf.get(m) === "question") { wKind = "question"; break; }
            if (waitKindOf.has(m)) wKind = waitKindOf.get(m);
          }
        }
        let worker = holderOf.get(u.id) || "";
        let workerShort = shortHolderOf.get(u.id) || "";
        let workerActivity = activityOfClaim.get(u.id) || "";
        if (!worker && u.kind === "raft") {
          for (const m of u.members || []) if (holderOf.has(m)) { worker = holderOf.get(m); workerShort = shortHolderOf.get(m) || ""; workerActivity = activityOfClaim.get(m) || ""; break; }
        }
        const tmNode = tribMetaOf(u.tributary || "unsorted");
        const nodeAssignees = Array.from(new Set(L(u.assignees).map(x => x.trim()).filter(Boolean))).sort();
        const nodeWorkedBy = unitWorkedByOf(u);
        const uDec = unitDecisionsSummary(u, indexById);
        nodeMap.set(u.id, {
          id: u.id,
          unit: u,
          kind: u.kind,
          title: u.title,
          project: u.project,
          tributary: u.tributary || "unsorted",
          state: stateOf.get(u.id),
          tier: tierOf.get(u.id),
          waiting: isWaiting,
          waitKind: wKind,
          worker,
          workerShort,
          workerActivity,
          idea: S(u.idea),
          ideaStage: S(u.idea_stage),
          assignees: nodeAssignees,
          workedBy: nodeWorkedBy,
          tribPoc: tmNode.poc,
          tribAssignees: tmNode.assignees,
          decisionsCount: uDec.count,
          decisionsNone: uDec.none,
          unblocks: unlandedDepCountOf(u.id),
          unmetCount,
          xUpTribs: (globalXUpMap.get(u.id) || []).slice(),
          xDownTribs: (globalXDownMap.get(u.id) || []).slice(),
          chain: "",
          members: u.kind === "raft" ? topoMembers(u.members) : [],
          deps,
          x: 0,
          y: 0,
          depth: 0,
        });
      }

      const rawTribs = Array.from(new Set(visibleUnits.map(u => u.tributary || "unsorted")));
      const colStats = new Map();
      for (const tr of rawTribs) colStats.set(tr, { run: 0, wait: 0, blocking: 0, open: 0, total: 0 });
      for (const n of nodeMap.values()) {
        const cs = colStats.get(n.tributary);
        cs.total++;
        if (n.tier !== "past") cs.open++;
        if (n.tier === "current" || n.state === "active") cs.run++;
        if (n.waiting) cs.wait++;
        if (n.tier === "blocking") cs.blocking++;
      }
      const colOrder = sortColumns === "activity"
        ? rawTribs.slice().sort((p, q) => {
            const a = colStats.get(p), b = colStats.get(q);
            const scoreA = a.run * 1000 + a.wait * 100 + a.blocking * 20 + a.open;
            const scoreB = b.run * 1000 + b.wait * 100 + b.blocking * 20 + b.open;
            return (scoreB - scoreA) || (p < q ? -1 : p > q ? 1 : 0);
          })
        : rawTribs.sort();
      const colIndex = new Map();
      colOrder.forEach((t, i) => colIndex.set(t, i));

      // Build visible edges
      const edges = [];
      const edgeSeen = new Set();
      const adj = new Map();
      const revVis = new Map();
      for (const n of nodeMap.values()) { adj.set(n.id, []); revVis.set(n.id, []); }
      for (const n of nodeMap.values()) {
        for (const d of n.deps) {
          const fromNode = nodeMap.get(d);
          if (!fromNode) continue;
          const ek = fromNode.id + "\u0000" + n.id;
          if (edgeSeen.has(ek)) continue;
          edgeSeen.add(ek);
          const e = {
            from: fromNode.id,
            to: n.id,
            fromTrib: fromNode.tributary,
            toTrib: n.tributary,
            fromProj: fromNode.project,
            toProj: n.project,
            crossTrib: fromNode.tributary !== n.tributary,
            crossProj: fromNode.project !== n.project,
            fromState: fromNode.state,
            toState: n.state,
            fromTier: fromNode.tier,
            toTier: n.tier,
            cycleBack: false,
            highlight: "",
            d: "",
          };
          edges.push(e);
          adj.get(fromNode.id).push(e);
          revVis.get(n.id).push(e);
          if (e.crossTrib) {
            if (!n.xUpTribs.some(x => x.trib === fromNode.tributary)) n.xUpTribs.push({ trib: fromNode.tributary, id: fromNode.id });
            if (!fromNode.xDownTribs.some(x => x.trib === n.tributary)) fromNode.xDownTribs.push({ trib: n.tributary, id: n.id });
          }
        }
      }
      // Deterministic DFS cycle back-edge detection (ascending lexical ID order)
      const sortedIds = Array.from(nodeMap.keys()).sort();
      const color = new Map(); // 0/undefined=unvisited, 1=visiting, 2=done
      const dfs = id => {
        color.set(id, 1);
        const outs = (adj.get(id) || []).slice().sort((p, q) => p.to < q.to ? -1 : p.to > q.to ? 1 : 0);
        for (const e of outs) {
          const c = color.get(e.to) || 0;
          if (c === 1) e.cycleBack = true;
          else if (c === 0) dfs(e.to);
        }
        color.set(id, 2);
      };
      for (const id of sortedIds) if (!color.get(id)) dfs(id);

      // Compute intra-tier topological depths (acyclic edges only)
      const depthMemo = new Map();
      const depthOf = id => {
        if (depthMemo.has(id)) return depthMemo.get(id);
        const tier = nodeMap.get(id).tier;
        let d = 0;
        for (const e of revVis.get(id) || []) {
          if (e.cycleBack) continue;
          if (nodeMap.get(e.from).tier === tier) d = Math.max(d, depthOf(e.from) + 1);
        }
        depthMemo.set(id, d);
        return d;
      };
      for (const id of sortedIds) nodeMap.get(id).depth = depthOf(id);

      const NODE_W = 240, NODE_H = 104;
      const BOX_PAD = 8, BOX_HEAD_H = 22, STACK_GAP = 8;
      const COL_PAD = 16, COL_W = COL_PAD * 2 + BOX_PAD * 2 + NODE_W;
      const COL_GAP = 20, CANVAS_PAD = 16, HEAD_H = 44, BAND_HEAD_H = 26, BAND_GAP = 32, DEPTH_GAP = 20;

      let parallelCount = 0;
      for (const n of nodeMap.values()) {
        if (n.state !== "active") continue;
        const hasActiveDep = (revVis.get(n.id) || []).some(e => !e.cycleBack && nodeMap.get(e.from).state === "active");
        if (!hasActiveDep) parallelCount++;
      }

      // Deterministic fixed-width column geometry (zero DOM measurement; cards align with SVG edges)
      const colMeta = new Map();
      let curX = CANVAS_PAD;
      for (const trib of colOrder) {
        colMeta.set(trib, { x: curX, w: COL_W });
        curX += COL_W + COL_GAP;
      }

      // Shared cross-tributary tier bands and compact vertical depth boxes
      const bands = [];
      const depthBoxes = [];
      let bandTop = HEAD_H + BAND_HEAD_H;
      for (const tier of tierList) {
        const tierNodes = sortedIds.map(id => nodeMap.get(id)).filter(n => n.tier === tier);
        if (!tierNodes.length) continue;
        const maxDepth = tierNodes.reduce((m, n) => Math.max(m, n.depth), 0);
        let rowY = bandTop;
        for (let d = 0; d <= maxDepth; d++) {
          const cellMap = new Map();
          for (const n of tierNodes) {
            if (n.depth !== d) continue;
            if (!cellMap.has(n.tributary)) cellMap.set(n.tributary, []);
            cellMap.get(n.tributary).push(n);
          }
          let maxStack = 1;
          for (const list of cellMap.values()) {
            if (list.length > maxStack) maxStack = list.length;
          }
          const rowH = BOX_HEAD_H + BOX_PAD + maxStack * NODE_H + (maxStack - 1) * STACK_GAP + BOX_PAD;
          for (const trib of colOrder) {
            const list = cellMap.get(trib);
            if (!list || !list.length) continue;
            list.sort((p, q) => (p.id < q.id ? -1 : p.id > q.id ? 1 : 0));
            const cm = colMeta.get(trib);
            const boxH = BOX_HEAD_H + BOX_PAD + list.length * NODE_H + (list.length - 1) * STACK_GAP + BOX_PAD;
            depthBoxes.push({
              tributary: trib,
              tier,
              depth: d,
              x: cm.x + COL_PAD,
              y: rowY,
              w: NODE_W + BOX_PAD * 2,
              h: boxH,
              nodeIds: list.map(n => n.id),
              count: list.length,
            });
            for (let i = 0; i < list.length; i++) {
              list[i].x = cm.x + COL_PAD + BOX_PAD;
              list[i].y = rowY + BOX_HEAD_H + BOX_PAD + i * (NODE_H + STACK_GAP);
            }
          }
          rowY += rowH + (d < maxDepth ? DEPTH_GAP : 0);
        }
        const bandHeight = rowY - bandTop;
        bands.push({ id: tier, tier, label: tierLabels[tier] || tier, count: tierNodes.length, y: bandTop - BAND_HEAD_H, h: bandHeight + BAND_HEAD_H });
        bandTop = rowY + BAND_GAP + BAND_HEAD_H;
      }

      // Cycle-safe upstream/downstream edge highlighting for focused node
      const focusNodeId = selectedId ? (nodeMap.has(selectedId) ? selectedId : (raftOfMember.has(selectedId) && nodeMap.has(raftOfMember.get(selectedId)) ? raftOfMember.get(selectedId) : "")) : "";
      if (focusNodeId) {
        const upSeen = new Set([focusNodeId]);
        const upStack = [focusNodeId];
        while (upStack.length) {
          const cur = upStack.pop();
          for (const e of revVis.get(cur) || []) {
            e.highlight = "up";
            if (!upSeen.has(e.from)) {
              upSeen.add(e.from);
              const fn = nodeMap.get(e.from);
              if (fn) fn.chain = "up";
              upStack.push(e.from);
            }
          }
        }
        const downSeen = new Set([focusNodeId]);
        const downStack = [focusNodeId];
        while (downStack.length) {
          const cur = downStack.pop();
          for (const e of adj.get(cur) || []) {
            if (!e.highlight) e.highlight = "down";
            if (!downSeen.has(e.to)) {
              downSeen.add(e.to);
              const tn = nodeMap.get(e.to);
              if (tn && !tn.chain) tn.chain = "down";
              downStack.push(e.to);
            }
          }
        }
      }

      const gutterLane = new Map();
      for (const e of edges) {
        const f = nodeMap.get(e.from), t = nodeMap.get(e.to);
        if (!f || !t) continue;
        const sameCol = f.x === t.x;
        const adjacentDown = sameCol && t.y > f.y && (t.y - (f.y + NODE_H)) <= 24;
        if (adjacentDown) {
          const x = f.x + NODE_W / 2;
          const y1 = f.y + NODE_H, y2 = t.y, my = Math.round((y1 + y2) / 2);
          e.d = "M " + x + " " + y1 + " C " + x + " " + my + ", " + x + " " + my + ", " + x + " " + y2;
          continue;
        }
        const lane = gutterLane.get(f.tributary) || 0;
        gutterLane.set(f.tributary, lane + 1);
        const offset = (lane % 4) * 3;
        if (sameCol) {
          // Route long same-column edges around intermediate cards via the right gutter (cubic bezier).
          const xSide = f.x + NODE_W;
          const gx = xSide + 4 + offset;
          const y1 = f.y + NODE_H / 2;
          const y2 = t.y + NODE_H / 2;
          e.d = "M " + xSide + " " + y1 + " C " + gx + " " + y1 + ", " + gx + " " + y2 + ", " + xSide + " " + y2;
          continue;
        }
        // Cross-column: route smoothly out through the gutter gap below `f` into `t`'s side port.
        const goingRight = t.x > f.x;
        const x1 = goingRight ? f.x + NODE_W : f.x;
        const y1 = f.y + NODE_H - 14;
        const x2 = goingRight ? t.x : t.x + NODE_W;
        const y2 = t.y + NODE_H / 2;
        const midX = Math.round((x1 + x2) / 2) + (goingRight ? offset : -offset);
        e.d = "M " + x1 + " " + y1 + " C " + midX + " " + y1 + ", " + midX + " " + y2 + ", " + x2 + " " + y2;
      }

      const nodes = sortedIds.map(id => nodeMap.get(id));
      const formatUtcDate = sec => (sec > 0 ? new Date(sec * 1000).toISOString().slice(0, 10) : "—");
      const nowS = (nowMs == null ? env.now() : nowMs) / 1000;
      const columns = colOrder.map(trib => {
        const cm = colMeta.get(trib);
        const colNodes = nodes.filter(n => n.tributary === trib).sort((p, q) => (p.y - q.y) || (p.x - q.x));
        const colBoxes = depthBoxes.filter(b => b.tributary === trib).sort((p, q) => p.y - q.y);
        const cs = colStats.get(trib) || { run: 0, wait: 0, blocking: 0, open: 0, total: colNodes.length };
        const blockedByTribs = Array.from(blockedByTribsMap.get(trib) || []).sort();
        const blockingTribs = Array.from(blockingTribsMap.get(trib) || []).sort();
        const hasActiveNode = colNodes.some(n => n.state === "active");
        const isDone = colNodes.length > 0 && !colNodes.some(n => n.state !== "done");
        const lastRun = tribLastRun.get(trib) || 0;
        const lastRunLabel = formatUtcDate(lastRun);
        const placement = hasActiveNode
          ? "running"
          : blockedByTribs.length > 0
            ? "blocked"
            : blockingTribs.length > 0
              ? "blocking"
              : !isDone
                ? "ready"
                : (lastRun > 0 && (nowS - lastRun) <= GP_RECENT_DAYS * 86400)
                  ? "recent"
                  : "done";
        const tm = tribMetaOf(trib);
        const deadlineInfo = deadlineStatus(tm.deadline, nowMs, isDone);
        const cfdCounts = cfdCountsByTrib.get(trib) || emptyCfdCounts();
        const cfdStart = tribFirstSince.get(trib) || 0;
        const cfdEnd = lastRun > 0 ? lastRun : cfdStart;
        const cfd = buildCfdSeries(cfdCounts, cfdStart, cfdEnd, 8);
        const phaseHours = estimatePhaseHours(cfdCounts);
        const projects = Array.from(new Set(colNodes.map(n => n.project).filter(Boolean))).sort();
        const rawPurposes = tribPurposes.get(trib) || [];
        const distinctTexts = [];
        for (const p of rawPurposes) {
          if (distinctTexts.indexOf(p.text) < 0) distinctTexts.push(p.text);
        }
        const purposes = distinctTexts.length === 1 ? [{ project: "", text: distinctTexts[0] }] : rawPurposes.slice();
        const purpose = distinctTexts.join("\n\n");
        return { tributary: trib, x: cm.x, w: cm.w, nodes: colNodes, depthBoxes: colBoxes, stats: cs, placement, isDone, blockedByTribs, blockingTribs, lastRun, lastRunLabel, deadline: deadlineInfo.deadline, deadlineInfo, poc: tm.poc, assignees: tm.assignees, projects, purpose, purposes, cfdCounts, cfd, phaseHours };
      });
      const sortGpCols = (p, q) => (q.lastRun - p.lastRun) || (p.tributary < q.tributary ? -1 : p.tributary > q.tributary ? 1 : 0);
      const grandPlan = {
        running: columns.filter(c => c.placement === "running").sort(sortGpCols),
        blocked: columns.filter(c => c.placement === "blocked").sort(sortGpCols),
        blocking: columns.filter(c => c.placement === "blocking").sort(sortGpCols),
        ready: columns.filter(c => c.placement === "ready").sort(sortGpCols),
        recent: columns.filter(c => c.placement === "recent").sort(sortGpCols),
        done: columns.filter(c => c.placement === "done").sort(sortGpCols),
      };

      // Global unblocks counts over all units for Outbox classification
      let unblocksMap = null;
      if (unitsOk) {
        const revAll = new Map();
        for (const u of allTopUnits) {
          for (const d of effOf(u)) {
            if (!revAll.has(d)) revAll.set(d, []);
            revAll.get(d).push(u.id);
          }
        }
        unblocksMap = new Map();
        for (const u of allUnits) {
          const startId = raftOfMember.has(u.id) ? raftOfMember.get(u.id) : u.id;
          const seen = new Set(), stack = [startId];
          let count = 0;
          while (stack.length) {
            const cur = stack.pop();
            for (const nxt of revAll.get(cur) || []) {
              if (seen.has(nxt)) continue;
              seen.add(nxt);
              const nu = indexById.get(nxt);
              if (nu && (nu.state === "backlog" || nu.state === "active")) count++;
              stack.push(nxt);
            }
          }
          unblocksMap.set(u.id, count);
        }
        // Align visible river node unblocks counts with global transitive unblocksMap so card and Outbox badges always agree.
        for (const n of nodeMap.values()) {
          if (unblocksMap.has(n.id)) n.unblocks = unblocksMap.get(n.id);
        }
      }

      const blocking = [], opportunistic = [], questions = [];
      const outById = new Map();
      for (const w of waitList) {
        const prev = outById.get(w.id);
        if (prev) {
          if (prev.kind !== "question" && w.kind === "question") {
            prev.kind = "question";
            prev.why = w.why && prev.why && prev.why !== w.why ? w.why + "; " + prev.why : (w.why || prev.why);
          } else if (prev.kind === "question" && w.kind !== "question" && w.why && !prev.why.includes(w.why)) {
            prev.why = prev.why ? prev.why + "; " + w.why : w.why;
          }
          continue;
        }
        const u = indexById.get(w.id) || null;
        const st = u ? stateOf.get(u.id) : null;
        const ub = unitsOk ? (unblocksMap.get(w.id) || 0) : null;
        const item = {
          id: w.id,
          kind: w.kind,
          title: w.title || (u ? u.title : w.id),
          why: w.why || "",
          project: u ? u.project : "",
          tributary: u ? u.tributary : "",
          unblocks: ub,
          state: st,
          isRaft: w.id[0] === "R" || (u && u.kind === "raft"),
        };
        outById.set(w.id, item);
      }
      for (const item of outById.values()) {
        if (item.kind === "question") questions.push(item);
        const isBlk = item.unblocks === null || item.unblocks > 0 || item.state === "active" || item.kind === "question" || /\b(rework|question|active|blocks|unblocks)\b/i.test(item.why);
        if (isBlk) blocking.push(item);
        else opportunistic.push(item);
      }
      const sortOut = (p, q) => ((q.unblocks == null ? -1 : q.unblocks) - (p.unblocks == null ? -1 : p.unblocks)) || (p.id < q.id ? -1 : p.id > q.id ? 1 : 0);
      questions.sort(sortOut);
      blocking.sort(sortOut);
      opportunistic.sort(sortOut);

      // Compute synchronous stats scope
      let statsScope;
      if (selectedId) {
        const su = indexById.get(selectedId) || null;
        const sst = su ? stateOf.get(su.id) : null;
        statsScope = {
          key: "item:" + selectedId,
          label: "Item " + selectedId + (su && su.title ? " — " + su.title : ""),
          selectedId,
          count: 1,
          done: sst === "done" ? 1 : 0,
          active: sst === "active" ? 1 : 0,
          blocked: sst === "blocked" ? 1 : 0,
          future: sst === "future" ? 1 : 0,
        };
      } else {
        let done = 0, active = 0, blocked = 0, future = 0;
        for (const n of nodes) {
          if (n.state === "done") done++;
          else if (n.state === "active") active++;
          else if (n.state === "blocked") blocked++;
          else if (n.state === "future") future++;
        }
        statsScope = {
          key: "filtered:" + nodes.length,
          label: "Filtered view (" + nodes.length + " units)",
          selectedId: null,
          count: nodes.length,
          done, active, blocked, future,
        };
      }

      const maxX = Math.max(nodes.reduce((m, n) => Math.max(m, n.x + NODE_W + CANVAS_PAD), 600), colOrder.length ? curX - COL_GAP + CANVAS_PAD : 600);
      const bandBottom = bands.length ? bands[bands.length - 1].y + bands[bands.length - 1].h : 0;
      const maxY = Math.max(nodes.reduce((m, n) => Math.max(m, n.y + NODE_H + 40), 360), bandBottom + 24);

      return {
        projects: Array.from(projSet).sort(),
        tributaries: Array.from(tribSet).sort(),
        risks: GV_RISKS.slice(),
        assignees: Array.from(allAssigneesSet).sort(),
        pocs: Array.from(allPocsSet).sort(),
        workedBy: Array.from(allWorkedBySet).sort(),
        tribMetaMap,
        nowMs,
        columns,
        grandPlan,
        bands,
        depthBoxes,
        tiers: tierList,
        sixRungs,
        doneScope,
        hiddenDoneCount: hiddenDoneCount.n,
        colW: COL_W,
        nodes,
        edges,
        parallelCount,
        outbox: { questions, blocking, opportunistic, unknownUnblocks: !unitsOk },
        statsScope,
        undatedDone,
        timelineWindow: tw,
        timeline: { preset: tl.preset || "month", from: tl.from || "", to: tl.to || "" },
        filter: {
          projects: Array.from(selProjects).sort(),
          tributaries: Array.from(selTribs).sort(),
          states: Array.from(selStates),
          waitingOnly,
          risks: Array.from(selRisks).sort(),
          assignees: Array.from(selAssignees).sort(),
          pocs: Array.from(selPocs).sort(),
          workedBy: Array.from(selWorkedBy).sort(),
          query: S(flt.query || ""),
        },
        selectedId,
        nowMs,
        unitsStatus,
        unitsInfo,
        unitsCount: allUnits.length,
        unitsCommit: unitsOk && unitsResp.facts && typeof unitsResp.facts.commit === "string" ? unitsResp.facts.commit : "",
        unitsAt: unitsOk && unitsResp.facts && typeof unitsResp.facts.at === "number" ? unitsResp.facts.at : null,
        unitsWhy: unitsInfo.why,
        approvalsState: approvalsResp ? S(approvalsResp.state) : "absent",
        approvalsWhy: approvalsResp ? S(approvalsResp.why) : "",
        themesState: themesInfo.status,
        themesWhy: themesInfo.why,
        themesInfo,
        indexById,
        raftOfMember,
        workerHandleOf,
        approvalTickets,
        waitKindOf,
        effOf,
        stateOf,
        tierOf,
        tribPurposes,
        topoMembers,
        nodeW: NODE_W,
        nodeH: NODE_H,
        svgW: maxX,
        svgH: maxY,
      };
    }

    function projBadgeLink(project) {
      const p = S(project);
      if (!p) return "";
      const b = projectBadge(p);
      return '<a class="gv-proj ' + b.cls + '" href="#/project/' + esc(encodeURIComponent(p)) + '" data-gv-link="project" data-value="' + esc(p) + '" title="Project: ' + esc(p) + ' (click to filter)"><span class="gv-sym" aria-hidden="true">' + b.sym + "</span>" + esc(p) + "</a>";
    }

    function renderTopFilters(model, opts) {
      opts = opts || {};
      const f = model.filter;
      const tl = model.timeline;
      const hasDone = f.states.indexOf("done") >= 0;
      const onlyDone = hasDone && f.states.length === 1;
      const tw = model.timelineWindow;
      const pBtns = model.projects.map(p => {
        const on = f.projects.indexOf(p) >= 0;
        const b = projectBadge(p);
        return '<button type="button" class="gv-chip ' + b.cls + '" data-gv-filter="project" data-value="' + esc(p) + '" data-k="gvf-p-' + esc(p) + '" aria-pressed="' + (on ? "true" : "false") + '"><span class="gv-sym" aria-hidden="true">' + b.sym + "</span> " + esc(p) + "</button>";
      }).join("");
      const tBtns = model.tributaries.map(t => {
        const on = f.tributaries.indexOf(t) >= 0;
        return '<button type="button" class="gv-chip" data-gv-filter="tributary" data-value="' + esc(t) + '" data-k="gvf-t-' + esc(t) + '" aria-pressed="' + (on ? "true" : "false") + '">' + esc(t) + "</button>";
      }).join("");
      const sBtns = GV_STATES.map(s => {
        const on = f.states.indexOf(s) >= 0;
        return '<button type="button" class="gv-chip" data-gv-filter="state" data-value="' + s + '" data-k="gvf-s-' + s + '" aria-pressed="' + (on ? "true" : "false") + '">' + GV_STATE_LABEL[s] + "</button>";
      }).join("");
      const waitOn = f.waitingOnly === true;
      const riskSel = Array.isArray(f.risks) ? f.risks : [];
      const assigneeSel = Array.isArray(f.assignees) ? f.assignees : [];
      const pocSel = Array.isArray(f.pocs) ? f.pocs : [];
      const workedBySel = Array.isArray(f.workedBy) ? f.workedBy : [];
      const riskBtns = (model.risks || GV_RISKS).map(rk => {
        const on = riskSel.indexOf(rk) >= 0;
        return '<button type="button" class="gv-chip" data-gv-filter="risk" data-value="' + esc(rk) + '" data-k="gvf-r-' + esc(rk) + '" aria-pressed="' + (on ? "true" : "false") + '">' + esc(rk) + "</button>";
      }).join("");
      const aBtns = (model.assignees || []).map(h => {
        const on = assigneeSel.indexOf(h) >= 0;
        return '<button type="button" class="gv-chip" data-gv-filter="assignee" data-value="' + esc(h) + '" data-k="gvf-a-' + esc(h) + '" aria-pressed="' + (on ? "true" : "false") + '">' + esc(h) + "</button>";
      }).join("");
      const pocBtns = (model.pocs || []).map(h => {
        const on = pocSel.indexOf(h) >= 0;
        return '<button type="button" class="gv-chip" data-gv-filter="poc" data-value="' + esc(h) + '" data-k="gvf-poc-' + esc(h) + '" aria-pressed="' + (on ? "true" : "false") + '">' + esc(h) + "</button>";
      }).join("");
      const wbBtns = (model.workedBy || []).map(h => {
        const on = workedBySel.indexOf(h) >= 0;
        return '<button type="button" class="gv-chip" data-gv-filter="worked-by" data-value="' + esc(h) + '" data-k="gvf-wb-' + esc(h) + '" aria-pressed="' + (on ? "true" : "false") + '">' + esc(h) + "</button>";
      }).join("");
      const presetBtns = GV_PRESETS.map(p => {
        const on = tl.preset === p;
        return '<button type="button" class="gv-chip" data-gv-preset="' + p + '" data-k="gvp-' + p + '" aria-pressed="' + (on ? "true" : "false") + '">' + p + "</button>";
      }).join("");
      const activeMore = f.projects.length + f.tributaries.length + assigneeSel.length + pocSel.length + workedBySel.length;
      const hasAnyFilter = activeMore > 0 || waitOn || riskSel.length > 0 || !!f.query;
      const drawerOpen = !!opts.filtersOpen || onlyDone;
      const doneScope = model.doneScope || "all";
      const doneControls = model.sixRungs
        ? '<div class="gv-ctl-group" role="group" aria-label="Recently Done">' +
            '<span class="gv-flabel">Done</span>' +
            '<button type="button" class="gv-ctl-btn" data-gv-act="done-related" data-k="gv-done-rel" aria-pressed="' + (hasDone && doneScope === "related" ? "true" : "false") + '">Related</button>' +
            '<button type="button" class="gv-ctl-btn" data-gv-act="done-all" data-k="gv-done-all" aria-pressed="' + (hasDone && doneScope === "all" ? "true" : "false") + '">All</button>' +
            '<button type="button" class="gv-ctl-btn" data-gv-act="done-hide" data-k="gv-done-hide" aria-pressed="' + (!hasDone ? "true" : "false") + '">Hide</button>' +
          "</div>"
        : "";
      return '<div id="gv-filters" class="gv-filters">' +
        '<div class="gv-filters-bar">' +
          '<div class="gv-search-wrap" role="search">' +
            '<input type="search" id="gv-search" data-k="gvf-search" class="gv-search" placeholder="Search id, title, tributary…" aria-label="Search units" value="' + esc(f.query || "") + '">' +
            (f.query ? '<button type="button" class="gv-ctl-btn" data-gv-act="clear-search" data-k="gvf-search-clear" aria-label="Clear search">×</button>' : "") +
          "</div>" +
          doneControls +
          '<div class="gv-fgroup" role="group" aria-label="States"><span class="gv-flabel">State</span>' + sBtns + "</div>" +
          '<button type="button" class="gv-chip" data-gv-filter="waiting" data-k="gvf-waiting" aria-pressed="' + (waitOn ? "true" : "false") + '">Waiting on approval</button>' +
          '<div class="gv-fgroup" role="group" aria-label="Risk"><span class="gv-flabel">Risk</span>' + riskBtns + "</div>" +
          '<button type="button" class="gv-chip" data-gv-act="toggle-filters" data-k="gvf-toggle" aria-expanded="' + (drawerOpen ? "true" : "false") + '" aria-pressed="' + (drawerOpen ? "true" : "false") + '">' +
            (drawerOpen ? "Hide filters" : "Filters") + (activeMore ? " (" + activeMore + ")" : "") +
          "</button>" +
          f.projects.map(p => '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="project" data-value="' + esc(p) + '" title="Remove project filter ' + esc(p) + '">Project: ' + esc(p) + " ×</button>").join("") +
          f.tributaries.map(t => '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="tributary" data-value="' + esc(t) + '" title="Remove tributary filter ' + esc(t) + '">Trib: ' + esc(t) + " ×</button>").join("") +
          (waitOn ? '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="waiting" data-value="true" title="Remove waiting filter">Waiting ×</button>' : "") +
          riskSel.map(rk => '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="risk" data-value="' + esc(rk) + '" title="Remove risk filter ' + esc(rk) + '">Risk: ' + esc(rk) + " ×</button>").join("") +
          assigneeSel.map(h => '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="assignee" data-value="' + esc(h) + '" title="Remove assignee filter ' + esc(h) + '">Assignee: ' + esc(h) + " ×</button>").join("") +
          pocSel.map(h => '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="poc" data-value="' + esc(h) + '" title="Remove POC filter ' + esc(h) + '">POC: ' + esc(h) + " ×</button>").join("") +
          workedBySel.map(h => '<button type="button" class="gv-chip" aria-pressed="true" data-gv-unfilter="worked-by" data-value="' + esc(h) + '" title="Remove worked-by filter ' + esc(h) + '">Worked by: ' + esc(h) + " ×</button>").join("") +
          (hasAnyFilter ? '<button type="button" class="gv-ctl-btn" data-gv-act="reset-filters" data-k="gvf-clear-all">Reset</button>' : "") +
        "</div>" +
        '<div id="gv-filters-drawer" class="gv-filters-drawer"' + (drawerOpen ? "" : " hidden") + ">" +
          (pBtns ? '<div class="gv-fgroup" role="group" aria-label="Projects"><span class="gv-flabel">Project</span>' + pBtns + "</div>" : "") +
          (tBtns ? '<div class="gv-fgroup" role="group" aria-label="Tributaries"><span class="gv-flabel">Tributary</span>' + tBtns + "</div>" : "") +
          (aBtns ? '<div class="gv-fgroup" role="group" aria-label="Assignees"><span class="gv-flabel">Assignee</span>' + aBtns + "</div>" : "") +
          (pocBtns ? '<div class="gv-fgroup" role="group" aria-label="POC"><span class="gv-flabel">POC</span>' + pocBtns + "</div>" : "") +
          (wbBtns ? '<div class="gv-fgroup" role="group" aria-label="Worked by"><span class="gv-flabel">Worked by</span>' + wbBtns + "</div>" : "") +
          '<div id="gv-timeline" class="gv-timeline' + (onlyDone ? " gv-tl-prominent" : "") + '" data-timeline-visible="' + (hasDone ? "true" : "false") + '" data-prominent="' + (onlyDone ? "true" : "false") + '"' + (hasDone ? "" : " hidden") + ">" +
            '<span class="gv-flabel">Done window</span>' + presetBtns +
            '<input type="date" id="gv-tl-from" data-k="gvt-from" class="gv-tl-input" aria-label="Done from date" value="' + esc(tl.from) + '">' +
            '<input type="date" id="gv-tl-to" data-k="gvt-to" class="gv-tl-input" aria-label="Done to date" value="' + esc(tl.to) + '">' +
            (tw && tw.error ? '<span class="gv-tl-err" role="alert">' + esc(tw.error) + "</span>" : "") +
          "</div>" +
        "</div>" +
      "</div>";
    }

    const TALK_ADDR_RE = /^(?:[cfd][0-9]{4}|R[0-9]{4}|[cfd][0-9]{4}:G[1-9][0-9]*|theme:[a-z0-9][a-z0-9-]{0,47}\/[a-z0-9][a-z0-9-]{0,47}|worker:[A-Za-z0-9][A-Za-z0-9._-]{0,63}|queue:[A-Za-z0-9][A-Za-z0-9._:-]{0,63}|stat:[a-z0-9-]{1,32}\/[a-z0-9-]{1,32}\/[a-z0-9-]{1,32}|event:[1-9][0-9]{0,11})$/;
    function talkBar(addr, opts) {
      opts = opts || {};
      const raw = String(addr || "").trim();
      if (!TALK_ADDR_RE.test(raw) || raw.includes("..")) return "";
      const cmd = "zn talk " + raw;
      const eAddr = esc(raw), eCmd = esc(cmd);
      const compact = !!opts.compact;
      const ownerMode = !!opts.ownerMode;
      const isOpen = ownerMode && !!opts.open;
      const statusHtml = opts.statusMsg
        ? '<div class="' + (opts.statusErr ? "owner-err" : "owner-ok") + ' talk-status" role="status">' + esc(opts.statusMsg) + "</div>"
        : "";
      const popHtml = isOpen
        ? '<div class="talk-pop" data-talk-pop="' + eAddr + '">' +
            '<input type="text" class="talk-note-in" data-talk-note="1" maxlength="300" placeholder="Optional one-line question (max 300 chars)" value="' + esc(opts.note || "") + '">' +
            '<div class="ruling-bar">' +
              '<button type="button" class="owner-btn" data-owner-act="talk-launch" data-talk-addr="' + eAddr + '">Open in terminal</button>' +
              '<button type="button" class="btn sm ghost" data-owner-act="talk-cancel" data-talk-addr="' + eAddr + '">Cancel</button>' +
            "</div>" +
            statusHtml +
          "</div>"
        : statusHtml;
      return '<div class="talk-bar' + (compact ? " talk-compact" : "") + '" data-talk-bar="' + eAddr + '">' +
        '<code class="talk-cmd">' + eCmd + "</code>" +
        '<button type="button" class="gv-copy-btn" data-copy="' + eCmd + '" data-copy-kind="command" title="Copy ' + eCmd + '">Copy</button>' +
        (ownerMode
          ? '<button type="button" class="owner-btn talk-open-btn" data-owner-act="talk-open" data-talk-addr="' + eAddr + '">Talk</button>'
          : "") +
        popHtml +
      "</div>";
    }
    const talk = { bar: talkBar, validAddr: a => TALK_ADDR_RE.test(String(a || "").trim()) && !String(a || "").includes("..") };
    function talkOptsFor(addr, opts, compact) {
      opts = opts || {};
      const ownerMode = !!opts.ownerMode;
      const active = ownerMode && opts.talkAddr === addr;
      return {
        compact: !!compact,
        ownerMode,
        open: active,
        note: active ? (opts.talkNote || "") : "",
        statusMsg: active ? (opts.talkErr || opts.talkMsg || "") : "",
        statusErr: active && !!opts.talkErr,
      };
    }

    function renderNode(n, selectedId, colX, nodeW, nodeH, sixRungs, isGrandPlan, talkState) {
      const focused = selectedId && n.id === selectedId;
      const kind = n.kind === "raft" ? "raft" : "ticket";
      const linkHref = "#/" + kind + "/" + esc(encodeURIComponent(n.id));
      const membersHtml = n.kind === "raft" && n.members.length
        ? '<div class="gv-members">' + n.members.slice(0, 4).map(mid => '<a class="lk mono" href="#/ticket/' + esc(encodeURIComponent(mid)) + '" data-gv-link="ticket">' + esc(mid) + "</a>").join("") + (n.members.length > 4 ? '<span class="muted">+' + (n.members.length - 4) + "</span>" : "") + "</div>"
        : "";
      const allUp = n.xUpTribs || [];
      const allDown = n.xDownTribs || [];
      const upCap = allDown.length ? 1 : 2;
      const downCap = allUp.length ? 1 : 2;
      const shownUp = allUp.slice(0, upCap);
      const shownDown = allDown.slice(0, downCap);
      const hiddenX = (allUp.length - shownUp.length) + (allDown.length - shownDown.length);
      const xUp = shownUp.map(x =>
        '<a class="gv-xdep gv-xdep-up" href="#/ticket/' + esc(encodeURIComponent(x.id)) + '" data-gv-jump="' + esc(x.id) + '" data-gv-jump-trib="' + esc(x.trib) + '" data-gv-jump-proj="' + esc(x.proj || "") + '" title="Depends on ' + esc(x.id) + ' in ' + esc(x.trib) + '">← ' + esc(x.trib) + "</a>"
      ).join("");
      const xDown = shownDown.map(x =>
        '<a class="gv-xdep gv-xdep-down" href="#/ticket/' + esc(encodeURIComponent(x.id)) + '" data-gv-jump="' + esc(x.id) + '" data-gv-jump-trib="' + esc(x.trib) + '" data-gv-jump-proj="' + esc(x.proj || "") + '" title="Unblocks ' + esc(x.id) + ' in ' + esc(x.trib) + '">→ ' + esc(x.trib) + "</a>"
      ).join("");
      const xMore = hiddenX > 0
        ? '<span class="chip" title="' + esc(allUp.map(x => "← " + x.trib + " (" + x.id + ")").concat(allDown.map(x => "→ " + x.trib + " (" + x.id + ")")).join(", ")) + '">+' + hiddenX + "</span>"
        : "";
      const footBadges = [];
      let claimActionHtml = "";
      if (n.tier === "past") {
        footBadges.push('<span class="chip c-ok">Done</span>');
      } else {
        const cl = typeof claimForId === "function" ? claimForId(n.id) : null;
        if (n.worker && n.workerActivity === "idea") footBadges.push('<span class="gv-idea-worker">Maturing now · ' + esc(n.workerShort || n.worker) + "</span>");
        else if (n.worker) footBadges.push('<span class="gv-worker-pill">● ' + esc(n.worker) + "</span>");
        else if (cl && cl.state === "active" && cl.worker) footBadges.push('<span class="gv-worker-pill">● ' + esc(cl.worker) + "</span>");
        if (cl && (cl.state === "silent" || cl.state === "expired" || cl.state === "orphaned")) {
          footBadges.push('<span class="chip c-risky" data-claim-state="' + esc(cl.state) + '">' + esc(cl.state) + "</span>");
          if (ownerToken && cl.releasable) {
            claimActionHtml = '<div class="gv-node-claim"><button type="button" class="btn sm warn" data-owner-act="claim-release" data-owner-id="' + esc(n.id) + '" data-owner-kind="' + esc(cl.kind || "active") + '" data-owner-worker="' + esc(cl.worker || "") + '">' + (cl.kind === "active" ? "Stop raft" : "Release claim") + "</button></div>";
          }
        }
        if (n.ideaStage === "queued") footBadges.push('<span class="chip gv-idea-st-queued">Queued</span>');
        else if (n.ideaStage === "unchallenged") footBadges.push('<span class="chip gv-idea-st-unchallenged">Unchallenged</span>');
        else if (n.ideaStage === "needs-ruling") footBadges.push('<span class="chip gv-idea-st-needs-ruling">Needs ruling</span>');
        else if (n.ideaStage === "challenged") footBadges.push('<span class="chip gv-idea-st-challenged">Challenged</span>');
        if (n.unblocks > 0) footBadges.push('<span class="chip c-normal">unblocks ' + n.unblocks + "</span>");
        if (n.waiting && n.waitKind === "question") footBadges.push('<span class="gv-q-pill">Question</span>');
        else if (n.waiting) footBadges.push('<span class="chip c-wait">Approval</span>');
        else if (n.unmetCount > 0 && n.tier === "blocked") footBadges.push('<span class="chip">← ' + n.unmetCount + " dep" + (n.unmetCount === 1 ? "" : "s") + "</span>");
      }
      const statusLabel = sixRungs ? (GV_RUNG_LABEL[n.tier] || GV_STATE_LABEL[n.state] || n.state) : (GV_STATE_LABEL[n.state] || n.state);
      const nAssignees = Array.isArray(n.assignees) ? n.assignees : [];
      const nWorkedBy = Array.isArray(n.workedBy) ? n.workedBy : [];
      const walkBtn = (n.decisionsCount > 0 || n.decisionsNone)
        ? '<button type="button" class="gv-ctl-btn gp-walk-btn" data-gp-open-walk="' + esc(n.id) + '">' + (n.decisionsCount > 0 ? "Walk (" + n.decisionsCount + ")" : "Walk") + "</button>"
        : "";
      const ownerChips = (nAssignees.length || nWorkedBy.length || walkBtn)
        ? '<div class="gv-node-foot gp-node-owners">' +
            nAssignees.map(h => '<span class="chip gp-owner-chip">@' + esc(h) + "</span>").join("") +
            nWorkedBy.map(h => '<span class="chip gp-worked-chip">' + esc(h) + "</span>").join("") +
            walkBtn +
          "</div>"
        : "";
      const footRow = (xUp || xDown || membersHtml || claimActionHtml || ownerChips)
        ? (xUp || xDown ? '<div class="gv-node-foot">' + xUp + xDown + xMore + "</div>" : "") + claimActionHtml + ownerChips + membersHtml
        : "";
      const ownerAttrs = (nAssignees.length ? ' data-node-assignees="' + esc(nAssignees.join(",")) + '"' : "") +
        (nWorkedBy.length ? ' data-node-worked-by="' + esc(nWorkedBy.join(",")) + '"' : "");
      const chainAttr = n.chain ? ' data-chain="' + esc(n.chain) + '"' : "";
      const posAttrs = isGrandPlan ? "" : (' data-x="' + n.x + '" data-y="' + n.y + '" style="left:' + (n.x - (colX || 0)) + "px;top:" + n.y + "px;width:" + (nodeW || 240) + "px;height:" + (nodeH || 104) + 'px"');
      return '<article class="gv-node" data-node-id="' + esc(n.id) + '" data-node-state="' + esc(n.state) + '" data-tier="' + esc(n.tier) + '" data-depth="' + n.depth + '" data-node-proj="' + esc(n.project) + '" data-node-trib="' + esc(n.tributary) + '" data-focused="' + (focused ? "true" : "false") + '"' + ownerAttrs + chainAttr + posAttrs + ">" +
        '<div class="gv-node-title"><a class="lk mono" href="' + linkHref + '" data-gv-link="' + kind + '">' + esc(n.id) + "</a> " + esc(md.visible(n.title)) + "</div>" +
        '<div class="gv-node-top">' + projBadgeLink(n.project) +
          (footBadges.length ? footBadges.join("") : '<span class="chip">' + esc(statusLabel) + "</span>") +
        "</div>" +
        talkBar(n.id, talkOptsFor(n.id, talkState, true)) +
        footRow +
      "</article>";
    }

    function renderGrandPlanMetrics(c) {
      const counts = isObj(c.cfdCounts) ? c.cfdCounts : emptyCfdCounts();
      const series = Array.isArray(c.cfd) && c.cfd.length >= 2 ? c.cfd : buildCfdSeries(counts, 0, 0, 8);
      const ph = isObj(c.phaseHours) ? c.phaseHours : estimatePhaseHours(counts);
      const phaseDefs = [
        ["waiting", "Wait"],
        ["designing", "Design"],
        ["implementing", "Impl"],
        ["reviewing", "Review"],
      ];
      const phaseCells = phaseDefs.map(([k, label]) => {
        const val = Number.isFinite(ph[k]) && ph[k] >= 0 ? ph[k] : 0;
        return '<div class="gp-phase-cell" data-gp-phase="' + k + '"><span>' + esc(label) + "</span><strong>" + val.toFixed(1) + "h</strong></div>";
      }).join("");
      const phaseHtml = '<div class="gp-phase-wrap" data-gp-phase-estimated="true" title="Synthesized estimates until per-phase telemetry is collected">' +
        '<div class="gp-phase-h"><span>Phase hours</span><span class="gp-est-badge" data-gp-est-label="phase">est.</span></div>' +
        '<div class="gp-phase-grid">' + phaseCells + "</div>" +
      "</div>";

      const W = 216, H = 76;
      const nPts = series.length;
      const total = GV_CFD_LAYERS.reduce((sum, l) => sum + normCfdCount(counts[l.key]), 0);
      const cumPrev = new Array(nPts).fill(0);
      const paths = GV_CFD_LAYERS.map(layer => {
        const topPts = [];
        const botPts = [];
        for (let i = 0; i < nPts; i++) {
          const x = ((i / (nPts - 1)) * W).toFixed(2);
          const b = cumPrev[i];
          const t = b + normCfdCount(series[i][layer.key]);
          cumPrev[i] = t;
          const yTop = (total > 0 ? H - (t / total) * H : H).toFixed(2);
          const yBot = (total > 0 ? H - (b / total) * H : H).toFixed(2);
          topPts.push(x + " " + yTop);
          botPts.push(x + " " + yBot);
        }
        botPts.reverse();
        const d = "M " + topPts.join(" L ") + " L " + botPts.join(" L ") + " Z";
        return '<path data-cfd-layer="' + layer.key + '" d="' + d + '" fill="var(' + layer.token + ')" stroke="var(--surface)" stroke-width="0.6" stroke-linejoin="round"></path>';
      }).join("");
      const firstDate = series[0] && series[0].date ? series[0].date : "—";
      const lastDate = series[nPts - 1] && series[nPts - 1].date ? series[nPts - 1].date : "—";
      const legHtml = GV_CFD_LAYERS.map(layer =>
        '<span class="gp-cfd-leg-item" data-gp-cfd-layer="' + layer.key + '"><i class="gp-cfd-sw gp-cfd-sw-' + layer.key + '" aria-hidden="true"></i>' + esc(layer.label) + " <strong>" + normCfdCount(counts[layer.key]) + "</strong></span>"
      ).join("");
      const cfdHtml = '<div class="gp-cfd-wrap" data-gp-cfd-estimated="true" title="Synthesized historical curve ending at live 6-layer counts; real per-phase history not yet collected">' +
        '<div class="gp-cfd-h"><span>CFD (tickets)</span><span class="gp-est-badge" data-gp-est-label="cfd">est. history</span><span class="gp-cfd-range mono">' + esc(firstDate) + " → " + esc(lastDate) + "</span></div>" +
        '<svg class="gp-cfd-svg" viewBox="0 0 ' + W + " " + H + '" preserveAspectRatio="none" role="img" aria-label="Estimated 6-layer cumulative flow diagram">' + paths + "</svg>" +
        '<div class="gp-cfd-leg">' + legHtml + "</div>" +
      "</div>";
      return phaseHtml + cfdHtml;
    }

    function buildActions(model, apFacts) {
      const items = [];
      const seen = new Set();
      const out = (model && model.outbox) || { questions: [], blocking: [], opportunistic: [] };
      const apTickets = model && model.approvalTickets ? model.approvalTickets : new Map();
      const idx = model && model.indexById ? model.indexById : new Map();
      const addApproval = it => {
        if (!it || !it.id || it.kind === "question") return;
        const key = "approval:" + it.id;
        if (seen.has(key)) return;
        seen.add(key);
        const apEntry = apTickets.get(it.id) || null;
        const hash = apEntry && apEntry.ticket ? S(apEntry.ticket.hash) : "";
        const trib = S(it.tributary || (apEntry && apEntry.theme && apEntry.theme.id) || "");
        items.push({
          id: key,
          kind: "approval",
          item: it.id,
          trib,
          project: S(it.project || ""),
          title: S(it.title || it.id),
          detail: S(it.why || ""),
          hash,
          ready: true,
          stagedState: "",
          approveTicket: { id: it.id, hash },
        });
      };
      for (const it of (Array.isArray(out.blocking) ? out.blocking : [])) addApproval(it);
      for (const it of (Array.isArray(out.opportunistic) ? out.opportunistic : [])) addApproval(it);
      for (const it of (Array.isArray(out.questions) ? out.questions : [])) {
        if (!it || !it.id) continue;
        const key = "question:" + it.id;
        if (seen.has(key)) continue;
        seen.add(key);
        items.push({
          id: key,
          kind: "question",
          item: it.id,
          trib: S(it.tributary || ""),
          project: S(it.project || ""),
          title: S(it.title || it.id),
          detail: S(it.why || ""),
          hash: "",
          ready: false,
          stagedState: "",
          approveTicket: null,
        });
      }
      const themes = apFacts && Array.isArray(apFacts.themes) ? apFacts.themes : [];
      for (const th of themes) {
        if (!isObj(th) || !Array.isArray(th.rafts)) continue;
        for (const rf of th.rafts) {
          if (!isObj(rf) || !rf.id || !isObj(rf.staged)) continue;
          const st = rf.staged;
          if (st.state !== "staged" && st.state !== "stale" && st.state !== "invalid") continue;
          const key = "landing:" + rf.id;
          if (seen.has(key)) continue;
          seen.add(key);
          const u = idx.get(rf.id) || null;
          const trib = S((u && u.tributary) || th.id || (Array.isArray(rf.themes) && rf.themes[0]) || "");
          const tickets = Array.isArray(rf.tickets) ? rf.tickets : [];
          const ready = st.state === "staged" && st.ready === true;
          const singleTk = tickets.length === 1 && isObj(tickets[0]) && tickets[0].id ? tickets[0] : null;
          const approveTicket = ready && singleTk ? { id: S(singleTk.id), hash: S(singleTk.hash || "") } : null;
          items.push({
            id: key,
            kind: "landing",
            item: rf.id,
            trib,
            project: S((u && u.project) || th.project || ""),
            title: S(rf.title || rf.id),
            detail: S(st.why || (ready ? "staged ready to land" : st.state)),
            hash: approveTicket ? approveTicket.hash : "",
            ready,
            stagedState: st.state,
            approveTicket,
          });
        }
      }
      const countsByTrib = Object.create(null);
      for (const it of items) {
        if (it.trib) countsByTrib[it.trib] = (countsByTrib[it.trib] || 0) + 1;
      }
      return { items, countsByTrib, total: items.length };
    }

    function corner45Path(sx, sy, tx, ty) {
      return "M" + sx + "," + sy + " L" + (tx - 18) + "," + (ty - 18) + " L" + tx + "," + ty;
    }

    function renderActionsDrawer(actions, opts) {
      opts = opts || {};
      const act = actions || { items: [], countsByTrib: {}, total: 0 };
      const allItems = Array.isArray(act.items) ? act.items : [];
      const open = opts.open !== false;
      const filter = opts.filter === "approval" || opts.filter === "question" || opts.filter === "landing" ? opts.filter : "all";
      const owner = !!opts.owner;
      const hoverAction = S(opts.hoverAction || "");
      const visible = filter === "all" ? allItems : allItems.filter(it => it.kind === filter);
      const pill = (k, label, cnt) =>
        '<button type="button" class="gv-ctl-btn" data-gv-act="act-filter" data-act-filter="' + k + '" aria-pressed="' + (filter === k ? "true" : "false") + '">' + esc(label) + " (" + cnt + ")</button>";
      const nAp = allItems.filter(it => it.kind === "approval").length;
      const nQ = allItems.filter(it => it.kind === "question").length;
      const nL = allItems.filter(it => it.kind === "landing").length;
      const cardsHtml = visible.length
        ? visible.map(it => {
            const href = it.item[0] === "R" ? "#/raft/" + encodeURIComponent(it.item) : "#/approvals/" + encodeURIComponent(it.item);
            const linkKind = it.item[0] === "R" ? "raft" : "ticket";
            const kindCls = it.kind === "landing" && it.ready ? "gp-act-kind-staged" : "gp-act-kind-" + esc(it.kind);
            const kindLabel = it.kind === "landing" ? (it.ready ? "Staged" : (it.stagedState || "Landing")) : (it.kind === "question" ? "Question" : "Approval");
            let btnHtml = "";
            if (owner) {
              if (it.kind === "approval" && it.approveTicket) {
                btnHtml = '<button type="button" class="owner-btn gp-act-btn" data-owner-act="approve" data-owner-id="' + esc(it.approveTicket.id) + '" data-owner-hash="' + esc(it.approveTicket.hash || "") + '">Approve</button>';
              } else if (it.kind === "landing" && it.approveTicket) {
                btnHtml = '<button type="button" class="owner-btn gp-act-btn" data-owner-act="approve" data-owner-id="' + esc(it.approveTicket.id) + '" data-owner-hash="' + esc(it.approveTicket.hash || "") + '">Approve &amp; land</button>';
              } else if (it.kind === "question") {
                btnHtml = '<button type="button" class="btn sm gp-act-btn" data-owner-act="question-open" data-owner-id="' + esc(it.item) + '">Answer</button>';
              }
            }
            return '<div class="gp-act-card" data-act-id="' + esc(it.id) + '" data-act-item="' + esc(it.item) + '" data-kind="' + esc(it.kind) + '" data-trib="' + esc(it.trib) + '" data-active="' + (hoverAction && hoverAction === it.id ? "true" : "false") + '">' +
              '<div class="gp-act-meta">' +
                '<span class="gp-act-kind ' + kindCls + '">' + esc(kindLabel) + "</span>" +
                '<a class="lk mono" href="' + esc(href) + '" data-gv-link="' + linkKind + '">' + esc(it.item) + "</a>" +
                (it.trib ? '<span class="chip c-trib">' + esc(it.trib) + "</span>" : "") +
              "</div>" +
              '<div class="gp-act-title">' + esc(md.visible(it.title)) + "</div>" +
              (it.detail ? '<div class="gp-act-detail">' + esc(md.visible(it.detail)) + "</div>" : "") +
              (btnHtml ? '<div class="gp-act-actions">' + btnHtml + "</div>" : "") +
            "</div>";
          }).join("")
        : '<p class="gp-act-empty muted">No matching actions waiting.</p>';
      return '<aside class="gp-actions-drawer" data-region="actions-drawer" data-open="' + (open ? "true" : "false") + '" aria-label="Actions needed from you">' +
        '<header class="gp-actions-h"><h2>Actions Needed</h2><button type="button" class="btn ghost sm" data-gv-act="close-actions" data-k="gp-act-close">Hide</button></header>' +
        '<div class="gp-actions-filters" role="group" aria-label="Action filters">' +
          pill("all", "All", act.total) +
          pill("approval", "Approvals", nAp) +
          pill("question", "Questions", nQ) +
          pill("landing", "Landings", nL) +
        "</div>" +
        '<div class="gp-actions-list">' + cardsHtml + "</div>" +
      "</aside>";
    }

    function renderGrandPlanCard(c, selectedId, sixRungs, countsByTrib) {
      const cs = c.stats || {};
      const actCount = countsByTrib && countsByTrib[c.tributary] ? countsByTrib[c.tributary] : 0;
      const actBadge = actCount > 0
        ? '<span class="gp-trib-act-badge" data-trib-act-count="' + actCount + '" title="' + actCount + ' pending user action(s)">' + actCount + " act</span>"
        : "";
      const pills = '<span class="gv-col-pills">' +
        actBadge +
        (c.projects || []).map(p => projBadgeLink(p)).join("") +
        (c.isDone ? '<span class="chip c-ok">Done</span>' : "") +
        (cs.run ? '<span class="chip c-ok">' + cs.run + " run</span>" : "") +
        (cs.wait ? '<span class="chip c-wait">' + cs.wait + " wait</span>" : "") +
        '<span class="chip">' + c.nodes.length + "</span></span>";
      const inPills = (c.blockedByTribs || []).map(tr =>
        '<a class="gv-xdep gv-xdep-up gp-xdep-in" href="#/tributary/' + esc(encodeURIComponent(tr)) + '" data-gv-link="tributary">← ' + esc(tr) + "</a>"
      ).join("");
      const outPills = (c.blockingTribs || []).map(tr =>
        '<a class="gv-xdep gv-xdep-down gp-xdep-out" href="#/tributary/' + esc(encodeURIComponent(tr)) + '" data-gv-link="tributary">→ ' + esc(tr) + "</a>"
      ).join("");
      const xdepRow = (inPills || outPills) ? '<div class="gp-xdep-row">' + inPills + outPills + "</div>" : "";
      const orderedNodes = c.nodes.slice().sort((p, q) => {
        const rp = GV_TIER_RANK[p.tier] == null ? 99 : GV_TIER_RANK[p.tier];
        const rq = GV_TIER_RANK[q.tier] == null ? 99 : GV_TIER_RANK[q.tier];
        return (rp - rq) || (p.depth - q.depth) || (p.id < q.id ? -1 : p.id > q.id ? 1 : 0);
      });
      const dlInfo = isObj(c.deadlineInfo) ? c.deadlineInfo : { deadline: "", daysLeft: null, urgency: "none", label: "" };
      const dlAttrs = dlInfo.urgency && dlInfo.urgency !== "none"
        ? ' data-deadline="' + esc(dlInfo.deadline) + '" data-deadline-urgency="' + esc(dlInfo.urgency) + '" data-deadline-drift="' + esc(String(dlInfo.daysLeft)) + '"'
        : "";
      const pocAttr = c.poc ? ' data-trib-poc="' + esc(c.poc) + '"' : "";
      const dlPill = dlInfo.urgency && dlInfo.urgency !== "none"
        ? '<span class="gp-deadline gp-deadline-' + esc(dlInfo.urgency) + '">' + esc(dlInfo.label) + "</span>"
        : "";
      const tribAssignees = Array.isArray(c.assignees) ? c.assignees : [];
      const ownerRow = (c.poc || tribAssignees.length)
        ? '<div class="gp-owner-row"' + (tribAssignees.length ? ' data-trib-assignees="' + esc(tribAssignees.join(",")) + '"' : "") + ">" +
            (c.poc ? '<span class="chip gp-poc-pill">POC: ' + esc(c.poc) + "</span>" : "") +
            tribAssignees.map(h => '<span class="chip gp-owner-chip">' + esc(h) + "</span>").join("") +
          "</div>"
        : "";
      return '<section class="gv-col gp-trib-card" data-col-trib="' + esc(c.tributary) + '" data-placement="' + esc(c.placement) + '" data-last-run="' + c.lastRun + '" data-done="' + (c.isDone ? "true" : "false") + '"' + dlAttrs + pocAttr + ">" +
        '<header class="gv-col-h gp-card-h">' +
          '<div class="gp-card-title">' +
            '<a class="lk" href="#/tributary/' + esc(encodeURIComponent(c.tributary)) + '" data-gv-link="tributary">' + esc(c.tributary) + "</a>" +
            '<span class="gp-last-run mono">last run ' + esc(c.lastRunLabel || "—") + "</span>" +
            dlPill +
          "</div>" +
          pills +
          '<button type="button" class="gv-ctl-btn gp-open-trib-btn" data-gp-open-trib="' + esc(c.tributary) + '" aria-label="Inspect ' + esc(c.tributary) + ' tributary">Details</button>' +
        "</header>" +
        ownerRow +
        xdepRow +
        renderGrandPlanMetrics(c) +
        '<div class="gp-card-nodes">' +
          orderedNodes.map(n => renderNode(n, selectedId, 0, 0, 0, sixRungs, true)).join("") +
        "</div>" +
      "</section>";
    }

    function renderGrandPlanSection(secKey, label, cols, selectedId, sixRungs, countsByTrib) {
      if (!cols || !cols.length) return "";
      const countTxt = cols.length + " trib" + (cols.length === 1 ? "" : "s");
      const axisState = GV_AXIS_STATE[secKey] || "upcoming";
      return '<section class="gp-band gp-band-' + secKey + '" data-gp-section="' + secKey + '" data-axis-state="' + axisState + '">' +
        '<header class="gp-band-h"><span class="gp-band-title">' + esc(label) + '</span><span class="gp-band-cnt mono">' + esc(countTxt) + "</span></header>" +
        '<div class="gp-grid">' + cols.map(c => renderGrandPlanCard(c, selectedId, sixRungs, countsByTrib)).join("") + "</div>" +
      "</section>";
    }

    function renderRiver(model, opts) {
      opts = opts || {};
      const layoutMode = opts.layout === "elk" ? "elk" : opts.layout === "columns" ? "columns" : "grand-plan";
      const isGrandPlan = layoutMode === "grand-plan";
      const actions = opts.actions || buildActions(model, opts.apFacts || null);
      const actionsOpen = opts.actionsOpen !== false;
      const linesMode = opts.linesMode === "bus" ? "bus" : "hover";
      const zoom = typeof opts.zoom === "number" && opts.zoom > 0 ? Math.max(0.35, Math.min(1.6, opts.zoom)) : 1;
      const zoomPct = Math.round(zoom * 100);
      const wrapW = Math.ceil(model.svgW * zoom);
      const wrapH = Math.ceil(model.svgH * zoom);
      const emptyHtml = '<div class="gv-empty"><p><strong>No units match the current filters.</strong></p><button type="button" class="btn primary sm" data-gv-act="reset-filters" data-k="gv-reset">Reset filters</button></div>';
      const svgPaths = model.edges.map(e => {
        const cls = "gv-edge" + (e.crossTrib ? " gv-edge-cross" : "") + (e.cycleBack ? " gv-edge-cycle" : "") + (e.highlight === "up" ? " gv-edge-up" : e.highlight === "down" ? " gv-edge-down" : "");
        const hl = e.highlight ? ' data-highlight="' + e.highlight + '"' : "";
        return '<path class="' + cls + '" d="' + e.d + '" data-from="' + esc(e.from) + '" data-to="' + esc(e.to) + '" data-from-trib="' + esc(e.fromTrib) + '" data-to-trib="' + esc(e.toTrib) + '" data-from-proj="' + esc(e.fromProj) + '" data-to-proj="' + esc(e.toProj) + '" data-cross-trib="' + (e.crossTrib ? "true" : "false") + '" data-cross-proj="' + (e.crossProj ? "true" : "false") + '" data-from-state="' + esc(e.fromState) + '" data-to-state="' + esc(e.toState) + '" data-from-tier="' + esc(e.fromTier) + '" data-to-tier="' + esc(e.toTier) + '" data-cycle-back="' + (e.cycleBack ? "true" : "false") + '"' + hl + ' marker-end="url(#gv-arrow)"></path>';
      }).join("");
      const hasFocus = model.edges.some(e => e.highlight);
      const crossMode = opts.crossLines === "all" ? "all" : (model.sixRungs ? "focus" : "all");
      let colsHtml;
      if (!model.columns.length) {
        colsHtml = emptyHtml;
      } else if (isGrandPlan) {
        const gp = model.grandPlan || { running: [], blocked: [], blocking: [], ready: [], recent: [], done: [] };
        const gridCols = Math.max(1, Math.min(3, model.columns.length));
        const parts = [];
        const cbt = actions.countsByTrib;
        if (gp.running.length) parts.push(renderGrandPlanSection("running", GV_PLACEMENT_LABEL.running, gp.running, model.selectedId, model.sixRungs, cbt));
        if (gp.blocked.length) parts.push(renderGrandPlanSection("blocked", GV_PLACEMENT_LABEL.blocked, gp.blocked, model.selectedId, model.sixRungs, cbt));
        if (gp.blocking.length) parts.push(renderGrandPlanSection("blocking", GV_PLACEMENT_LABEL.blocking, gp.blocking, model.selectedId, model.sixRungs, cbt));
        if (gp.ready.length) parts.push(renderGrandPlanSection("ready", GV_PLACEMENT_LABEL.ready, gp.ready, model.selectedId, model.sixRungs, cbt));
        if (gp.recent.length || gp.done.length) {
          parts.push('<div class="gp-now-divider"><span class="gp-now-label">' + esc(GV_PLACEMENT_LABEL.recent) + " · Ordered by last run ↓</span></div>");
          if (gp.recent.length) parts.push(renderGrandPlanSection("recent", GV_PLACEMENT_LABEL.recent, gp.recent, model.selectedId, model.sixRungs, cbt));
          if (gp.done.length) {
            parts.push('<div class="gp-done-divider" id="done-divider" data-gp-divider="done"><span class="gp-done-label">Done</span></div>');
            parts.push(renderGrandPlanSection("done", "Done", gp.done, model.selectedId, model.sixRungs, cbt));
          }
        }
        colsHtml = '<div class="gv-canvas" data-layout-mode="grand-plan" data-grid-cols="' + gridCols + '"><div class="gp-wrap" data-gp-axis="vertical">' + parts.join("") + "</div></div>";
      } else {
        const svg = '<svg class="gv-edges" width="' + model.svgW + '" height="' + model.svgH + '" viewBox="0 0 ' + model.svgW + " " + model.svgH + '" data-cross-mode="' + crossMode + '"' + (hasFocus ? ' data-has-focus="true"' : "") + ' aria-hidden="true">' +
          '<defs>' +
            '<marker id="gv-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerUnits="userSpaceOnUse" markerWidth="10" markerHeight="10" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="var(--edge-down)"></path></marker>' +
            '<marker id="gv-arrow-up" viewBox="0 0 10 10" refX="8" refY="5" markerUnits="userSpaceOnUse" markerWidth="11" markerHeight="11" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="var(--edge-up)"></path></marker>' +
            '<marker id="gv-arrow-muted" viewBox="0 0 10 10" refX="8" refY="5" markerUnits="userSpaceOnUse" markerWidth="9" markerHeight="9" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="var(--line-ui)"></path></marker>' +
          "</defs>" +
          svgPaths + "</svg>";
        const bandsHtml = (model.bands || []).map((b, idx) => {
          const extra = model.sixRungs && b.tier === "past"
            ? '<button type="button" class="gv-band-act" data-gv-act="done-hide" data-k="gv-band-hide-done">Hide</button>' +
              (model.hiddenDoneCount > 0 ? '<button type="button" class="gv-band-act" data-gv-act="done-all" data-k="gv-band-all-done">+' + model.hiddenDoneCount + " more</button>" : "")
            : "";
          return '<div class="gv-band" data-band="' + esc(b.id) + '" data-tier="' + esc(b.tier || b.id) + '"' + (idx === 0 ? ' data-first-band="true"' : "") + ' style="top:' + b.y + "px;width:" + Math.max(240, model.svgW - 32) + "px;height:" + b.h + 'px"><span class="gv-band-h">' + esc(b.label) + (b.count != null ? " (" + b.count + ")" : "") + extra + "</span></div>";
        }).join("");
        colsHtml = '<div class="gv-zoom-wrap" style="width:' + wrapW + "px;height:" + wrapH + 'px"><div class="gv-canvas" data-layout-mode="' + layoutMode + '" style="width:' + model.svgW + "px;height:" + model.svgH + "px;transform:scale(" + zoom + ')">' + bandsHtml + svg + '<div class="gv-cols">' + model.columns.map(c => {
          const cs = c.stats || {};
          const pills = '<span class="gv-col-pills">' +
            (cs.run ? '<span class="chip c-ok">' + cs.run + " run</span>" : "") +
            (cs.wait ? '<span class="chip c-wait">' + cs.wait + " wait</span>" : "") +
            '<span class="chip">' + c.nodes.length + "</span></span>";
          return '<section class="gv-col" data-col-trib="' + esc(c.tributary) + '" data-col-x="' + c.x + '" data-col-w="' + c.w + '" style="left:' + c.x + "px;width:" + c.w + "px;height:" + model.svgH + 'px">' +
            '<header class="gv-col-h"><a class="lk" href="#/tributary/' + esc(encodeURIComponent(c.tributary)) + '" data-gv-link="tributary">' + esc(c.tributary) + "</a>" + pills + "</header>" +
            (c.depthBoxes || []).map(b =>
              '<div class="gv-depth-box" data-depth-box="' + esc(b.tributary + ":" + b.tier + ":" + b.depth) + '" data-box-trib="' + esc(b.tributary) + '" data-box-tier="' + esc(b.tier) + '" data-box-depth="' + b.depth + '" data-box-count="' + b.count + '" style="left:' + (b.x - c.x) + "px;top:" + b.y + "px;width:" + b.w + "px;height:" + b.h + 'px"><span class="gv-depth-h">Depth ' + b.depth + "</span></div>"
            ).join("") +
            c.nodes.map(n => renderNode(n, model.selectedId, c.x, model.nodeW, model.nodeH, model.sixRungs, false, opts)).join("") +
          "</section>";
        }).join("") + "</div></div></div>";
      }
      const parText = model.parallelCount + " runnable in parallel";
      const idxTime = model.unitsAt ? new Date(model.unitsAt * 1000).toTimeString().slice(0, 5) : "";
      const idxWarn = model.unitsStatus === "ok" && model.unitsCount <= 10;
      const idxText = model.unitsStatus === "ok"
        ? (model.unitsCount + " units" + (model.unitsCommit ? " · " + model.unitsCommit : "") + (idxTime ? " · " + idxTime : ""))
        : ("units: " + model.unitsStatus);
      const tribStrip = model.sixRungs && model.columns.length > 1
        ? '<nav class="gv-trib-strip" aria-label="Jump to tributary">' +
            '<span class="gv-flabel">Tribs</span>' +
            model.columns.map(c => {
              const cs = c.stats || {};
              const iso = model.filter && model.filter.tributaries.length === 1 && model.filter.tributaries[0] === c.tributary;
              return '<button type="button" class="gv-trib-jump" data-gv-scroll-trib="' + esc(c.tributary) + '" data-isolated="' + (iso ? "true" : "false") + '" title="Scroll to ' + esc(c.tributary) + ' (click column header to isolate)">' +
                (cs.run ? '<span class="gv-trib-dot" aria-hidden="true"></span>' : cs.wait ? '<span class="gv-trib-dot wait" aria-hidden="true"></span>' : "") +
                esc(c.tributary) + '<span class="gv-trib-cnt">' + (cs.open || c.nodes.length) + "</span></button>";
            }).join("") +
          "</nav>"
        : "";
      return '<div class="gv-toolbar">' +
          '<div class="gv-slot-row">' +
            '<span class="gv-par-badge" data-parallel-count="' + model.parallelCount + '">' + esc(parText) + "</span>" +
            '<span class="gv-idx-badge' + (idxWarn ? " warn" : "") + '" data-idx-count="' + model.unitsCount + '">' + esc(idxText) + "</span>" +
            '<div class="gv-ctl-group" role="group" aria-label="Layout">' +
              '<button type="button" class="gv-ctl-btn" data-gv-act="layout-grand-plan" data-k="gv-lay-gp" aria-pressed="' + (isGrandPlan ? "true" : "false") + '">Grand Plan</button>' +
              '<button type="button" class="gv-ctl-btn" data-gv-act="layout-columns" data-k="gv-lay-col" aria-pressed="' + (layoutMode === "columns" ? "true" : "false") + '">Columns</button>' +
              '<button type="button" class="gv-ctl-btn" data-gv-act="layout-elk" data-k="gv-lay-elk" aria-pressed="' + (layoutMode === "elk" ? "true" : "false") + '">ELK</button>' +
            "</div>" +
            '<button type="button" class="gv-ctl-btn gp-walk-open-btn" data-gp-act="open-walkthrough" data-k="gp-walk-open">Walkthrough</button>' +
            '<button type="button" class="gv-ctl-btn" data-gv-act="toggle-actions" data-k="gp-act-toggle" aria-expanded="' + (actionsOpen ? "true" : "false") + '">Actions <span class="gp-act-badge" data-act-total>' + actions.total + "</span></button>" +
            (isGrandPlan
              ? '<button type="button" class="gv-ctl-btn" data-gv-act="gp-lines-toggle" data-k="gp-lines-tog" aria-pressed="' + (linesMode === "bus" ? "true" : "false") + '">' +
                  (linesMode === "bus" ? "Lines: Bus" : "Lines: Hover") +
                "</button>"
              : "") +
            (model.sixRungs && !isGrandPlan
              ? '<div class="gv-ctl-group" role="group" aria-label="Cross-tributary links">' +
                  '<button type="button" class="gv-ctl-btn" data-gv-act="cross-toggle" data-k="gv-cross-tog" aria-pressed="' + (crossMode === "all" ? "true" : "false") + '">' +
                    (crossMode === "all" ? "Cross: Lines" : "Cross: Portals") +
                  "</button>" +
                "</div>"
              : "") +
            '<div class="gv-ctl-group" role="group" aria-label="Zoom">' +
              '<button type="button" class="gv-ctl-btn" data-gv-act="zoom-out" data-k="gv-z-out" aria-label="Zoom out">−</button>' +
              '<button type="button" class="gv-ctl-btn gv-zoom-val" data-gv-act="zoom-reset" data-k="gv-z-reset" aria-label="Reset zoom">' + zoomPct + "%</button>" +
              '<button type="button" class="gv-ctl-btn" data-gv-act="zoom-in" data-k="gv-z-in" aria-label="Zoom in">+</button>' +
              '<button type="button" class="gv-ctl-btn" data-gv-act="zoom-fit" data-k="gv-z-fit" aria-label="Fit graph to width">Fit</button>' +
            "</div>" +
            '<div data-slot="plan.run-controls"></div>' +
          "</div>" +
          '<div data-slot="plan.bundling"></div>' +
        "</div>" +
        tribStrip +
        '<div class="gv-river" data-region="river" data-river-mode="' + layoutMode + '">' + colsHtml + "</div>";
    }

    function renderOutboxRow(item, selectedId, talkState) {
      const href = item.isRaft ? "#/raft/" + encodeURIComponent(item.id) : "#/approvals/" + encodeURIComponent(item.id);
      const kind = item.isRaft ? "raft" : "ticket";
      const cmd = item.kind === "question" ? "./zn find " + item.id : "./zn approve " + item.id;
      const sel = selectedId && selectedId === item.id;
      return '<div class="gv-outbox-row" data-outbox-id="' + esc(item.id) + '" data-outbox-kind="' + esc(item.kind) + '" data-selected="' + (sel ? "true" : "false") + '">' +
        '<div class="gv-node-top"><a class="lk mono" href="' + esc(href) + '" data-gv-link="' + kind + '">' + esc(item.id) + "</a>" +
          (item.kind === "question" ? '<span class="gv-q-pill">Question</span>' : "") +
          (item.unblocks != null && item.unblocks > 0 ? '<span class="chip c-normal">unblocks ' + item.unblocks + "</span>" : item.unblocks == null ? '<span class="chip c-wait">unblocks ?</span>' : "") +
          '<button type="button" class="gv-copy-btn" data-gv-copy="' + esc(cmd) + '" title="Copy ' + esc(cmd) + '">Copy cmd</button>' +
        "</div>" +
        "<div><strong>" + esc(md.visible(item.title)) + "</strong></div>" +
        '<div class="gv-outbox-meta">' +
          (item.project ? projBadgeLink(item.project) : "") +
          (item.tributary ? '<span class="chip c-trib">' + esc(item.tributary) + "</span>" : "") +
        "</div>" +
        (item.why ? '<div class="muted">' + esc(md.visible(item.why)) + "</div>" : "") +
        talkBar(item.id, talkOptsFor(item.id, talkState, true)) +
      "</div>";
    }

    function renderOutbox(model, opts) {
      opts = opts || {};
      const qs = model.outbox.questions || [];
      const blk = model.outbox.blocking;
      const opp = model.outbox.opportunistic;
      const tab = opts.outboxTab || "all";
      const total = blk.length + opp.length;
      const apCount = blk.filter(x => x.kind !== "question").length + opp.filter(x => x.kind !== "question").length;
      const showQ = tab === "all" || tab === "questions";
      const showAp = tab === "all" || tab === "approvals";
      // Questions already appear in their own Questions & Open Rulings section on the All tab; keep Blocking/Opportunistic deduplicated.
      const blkRows = blk.filter(x => x.kind !== "question");
      const oppRows = opp.filter(x => x.kind !== "question");
      const absNote = '<div data-region="outbox-note">' + (model.approvalsState !== "ok"
        ? '<p class="muted">' + esc(model.approvalsWhy || "Run ./zn approve --queue to generate approvals.") + "</p>"
        : "") + "</div>";
      return '<aside class="gv-outbox" data-region="outbox" aria-label="Approval Outbox">' +
        '<header class="gv-outbox-h"><h2>Waiting for You</h2><span class="chip">' + total + "</span></header>" +
        '<div class="gv-outbox-tabs" role="tablist" aria-label="Outbox filter">' +
          '<button type="button" class="gv-ctl-btn" data-gv-act="outbox-all" data-k="gv-ob-all" aria-pressed="' + (tab === "all" ? "true" : "false") + '">All (' + total + ")</button>" +
          '<button type="button" class="gv-ctl-btn" data-gv-act="outbox-questions" data-k="gv-ob-q" aria-pressed="' + (tab === "questions" ? "true" : "false") + '">Questions (' + qs.length + ")</button>" +
          '<button type="button" class="gv-ctl-btn" data-gv-act="outbox-approvals" data-k="gv-ob-ap" aria-pressed="' + (tab === "approvals" ? "true" : "false") + '">Approvals (' + apCount + ")</button>" +
        "</div>" +
        absNote +
        '<div data-slot="plan.outbox-staged"></div>' +
        '<section class="gv-outbox-q" data-outbox-group="questions"' + (showQ ? "" : " hidden") + "><h3>Questions &amp; Open Rulings <span>(" + qs.length + ")</span></h3>" +
          (qs.length ? qs.map(it => renderOutboxRow(it, model.selectedId, opts)).join("") : '<p class="muted">No open questions waiting.</p>') +
        "</section>" +
        '<section class="gv-outbox-block" data-outbox-group="blocking"' + (showAp ? "" : " hidden") + "><h3>Blocking <span>(" + blkRows.length + ")</span></h3>" +
          (blkRows.length ? blkRows.map(it => renderOutboxRow(it, model.selectedId, opts)).join("") : '<p class="muted">No blocking items waiting.</p>') +
        "</section>" +
        '<section class="gv-outbox-opp" data-outbox-group="opportunistic"' + (showAp ? "" : " hidden") + "><h3>Opportunistic <span>(" + oppRows.length + ")</span></h3>" +
          (oppRows.length ? oppRows.map(it => renderOutboxRow(it, model.selectedId, opts)).join("") : '<p class="muted">No opportunistic items waiting.</p>') +
        "</section>" +
        '<div data-slot="plan.outbox-approve"></div>' +
        '<div data-slot="plan.outbox-rulings"></div>' +
        '<div data-slot="plan.outbox-passkey"></div>' +
      "</aside>";
    }

    function reverseUnblocks(model, id) {
      if (!model || !id || !model.indexById || typeof model.effOf !== "function") return [];
      const out = [];
      for (const other of model.indexById.values()) {
        if (!other || other.id === id) continue;
        if (other.state === "closed" || other.state === "retired" || other.state === "withdrawn") continue;
        if (model.effOf(other).indexOf(id) >= 0) out.push(other);
      }
      out.sort((p, q) => (p.id < q.id ? -1 : p.id > q.id ? 1 : 0));
      return out;
    }

    function buildTribDetail(model, trib) {
      const t = S(trib);
      const col = model && Array.isArray(model.columns) ? model.columns.find(c => c.tributary === t) || null : null;
      const rawPurposes = model && model.tribPurposes && model.tribPurposes.has(t) ? model.tribPurposes.get(t) : [];
      const distinctTexts = [];
      for (const p of rawPurposes) {
        if (distinctTexts.indexOf(p.text) < 0) distinctTexts.push(p.text);
      }
      const purposes = distinctTexts.length === 1 ? [{ project: "", text: distinctTexts[0] }] : rawPurposes.slice();
      const isTerminal = u => !u || u.state === "closed" || u.state === "retired" || u.state === "withdrawn";
      const allById = model && model.indexById ? model.indexById : new Map();
      const rankOf = tier => (GV_TIER_RANK[tier] == null ? 99 : GV_TIER_RANK[tier]);
      const tierOfUnit = u => (model && model.tierOf && model.tierOf.has(u.id) ? model.tierOf.get(u.id) : (u.state === "done" ? "past" : u.state === "active" ? "current" : "backlog"));
      const depTribsOf = u => {
        if (!u || typeof model.effOf !== "function") return [];
        const set = new Set();
        for (const d of model.effOf(u)) {
          const du = allById.get(d);
          if (!du || du.state !== "backlog" && du.state !== "active") continue;
          const dt = du.tributary || "unsorted";
          if (dt && dt !== t) set.add(dt);
        }
        return Array.from(set).sort();
      };
      const projSet = new Set(col && Array.isArray(col.projects) ? col.projects : []);
      const raftList = [];
      const memberSet = new Set();
      const looseList = [];
      const blockedBySet = new Set(col && Array.isArray(col.blockedByTribs) ? col.blockedByTribs : []);
      const blockingSet = new Set(col && Array.isArray(col.blockingTribs) ? col.blockingTribs : []);
      let lastRun = col && typeof col.lastRun === "number" ? col.lastRun : 0;
      let hasOpen = false;
      let hasAny = false;
      for (const u of allById.values()) {
        if (isTerminal(u)) continue;
        if (u.kind === "raft") {
          for (const mid of u.members || []) memberSet.add(mid);
        }
      }
      for (const u of allById.values()) {
        if (isTerminal(u)) continue;
        const uTrib = u.tributary || "unsorted";
        if (uTrib !== t) continue;
        hasAny = true;
        if (u.project) projSet.add(u.project);
        if (u.state !== "done") hasOpen = true;
        if (typeof u.since === "number" && u.since > lastRun) lastRun = u.since;
        if (u.kind === "raft") {
          const members = [];
          for (const mid of u.members || []) {
            const mu = allById.get(mid);
            if (isTerminal(mu)) continue;
            members.push({
              id: mu.id,
              title: mu.title,
              state: mu.state,
              tier: tierOfUnit(mu),
              risk: mu.risk,
              depTribs: depTribsOf(mu),
            });
          }
          raftList.push({
            id: u.id,
            title: u.title,
            project: u.project,
            state: u.state,
            tier: tierOfUnit(u),
            risk: u.risk,
            design_stage: u.design_stage,
            depTribs: depTribsOf(u),
            members,
          });
        } else if (!u.raft && !memberSet.has(u.id)) {
          looseList.push({
            id: u.id,
            title: u.title,
            project: u.project,
            state: u.state,
            tier: tierOfUnit(u),
            risk: u.risk,
            depTribs: depTribsOf(u),
          });
        }
      }
      for (const u of allById.values()) {
        if (isTerminal(u) || (u.state !== "backlog" && u.state !== "active")) continue;
        if (u.raft || memberSet.has(u.id)) continue;
        const uTrib = u.tributary || "unsorted";
        for (const d of (typeof model.effOf === "function" ? model.effOf(u) : [])) {
          const du = allById.get(d);
          if (!du || (du.state !== "backlog" && du.state !== "active")) continue;
          const dTrib = du.tributary || "unsorted";
          if (uTrib === t && dTrib !== t) blockedBySet.add(dTrib);
          if (dTrib === t && uTrib !== t) blockingSet.add(uTrib);
        }
      }
      const sortEntry = (p, q) => (rankOf(p.tier) - rankOf(q.tier)) || (p.id < q.id ? -1 : p.id > q.id ? 1 : 0);
      raftList.sort(sortEntry);
      looseList.sort(sortEntry);
      const blockedByTribs = Array.from(blockedBySet).sort();
      const blockingTribs = Array.from(blockingSet).sort();
      const exists = !!col || hasAny || rawPurposes.length > 0 || (model && Array.isArray(model.tributaries) && model.tributaries.indexOf(t) >= 0);
      const isDone = col ? col.isDone : (hasAny && !hasOpen);
      const lastRunLabel = lastRun > 0 ? new Date(lastRun * 1000).toISOString().slice(0, 10) : "—";
      const placement = col ? col.placement : (blockedByTribs.length > 0 ? "blocked" : blockingTribs.length > 0 ? "blocking" : "recent");
      let ticketCount = looseList.length;
      for (const rf of raftList) ticketCount += rf.members.length;
      const tm = model && model.tribMetaMap && model.tribMetaMap.get(t) ? model.tribMetaMap.get(t) : null;
      const dlInfo = col && isObj(col.deadlineInfo)
        ? col.deadlineInfo
        : deadlineStatus(tm ? tm.deadline : "", model && model.nowMs != null ? model.nowMs : env.now(), isDone);
      const poc = col ? (col.poc || "") : (tm ? tm.poc : "");
      const assignees = col && Array.isArray(col.assignees)
        ? col.assignees
        : (tm ? Array.from(tm.assignees).sort() : []);
      return {
        tributary: t,
        exists,
        purposes,
        projects: Array.from(projSet).sort(),
        placement,
        isDone,
        lastRun,
        lastRunLabel,
        deadline: dlInfo.deadline,
        deadlineInfo: dlInfo,
        poc,
        assignees,
        blockedByTribs,
        blockingTribs,
        rafts: raftList,
        looseTickets: looseList,
        raftCount: raftList.length,
        ticketCount,
      };
    }

    function formatCostMeta(cost) {
      if (!isObj(cost)) return "unmeasured";
      const parts = [];
      if (typeof cost.tokens === "number" && Number.isFinite(cost.tokens) && cost.tokens > 0) {
        parts.push(cost.tokens.toLocaleString("en-US") + " tok");
      }
      if (typeof cost.usd === "number" && Number.isFinite(cost.usd) && cost.usd > 0) {
        parts.push("$" + cost.usd.toFixed(2));
      }
      return parts.length ? parts.join(" · ") : "unmeasured";
    }

    function walkthroughQueue(model) {
      const seen = new Set();
      const out = [];
      const add = id => { if (id && !seen.has(id)) { seen.add(id); out.push(id); } };
      const rm = model && model.raftOfMember ? model.raftOfMember : null;
      const byId = model && model.indexById ? model.indexById : null;
      if (model && model.outbox) {
        for (const list of [model.outbox.questions, model.outbox.blocking, model.outbox.opportunistic]) {
          for (const it of Array.isArray(list) ? list : []) {
            if (!it || !it.id) continue;
            add(rm && rm.has(it.id) ? rm.get(it.id) : it.id);
          }
        }
      }
      if (byId) {
        const decIds = [];
        for (const u of byId.values()) {
          if (!u || u.state === "closed" || u.state === "retired" || u.state === "withdrawn") continue;
          if (rm && rm.has(u.id)) continue;
          const ds = unitDecisionsSummary(u, byId);
          if (ds.count > 0 || ds.none) decIds.push(u.id);
        }
        decIds.sort();
        for (const id of decIds) add(id);
      }
      return out;
    }

    function renderSidepane(model, opts) {
      opts = opts || {};
      const expanded = !!opts.sidepaneExpanded;
      const expandBtnHtml = '<button type="button" class="btn ghost sm" data-gv-act="toggle-sidepane-width" data-k="gv-sp-expand" aria-pressed="' + (expanded ? "true" : "false") + '" aria-label="' + (expanded ? "Switch side pane to normal view" : "Switch side pane to wide view") + '">' + (expanded ? "Normal view" : "Wide view") + "</button>";
      const headerActsHtml = '<div class="gv-pane-h-acts">' + expandBtnHtml + '<button type="button" class="btn ghost sm" data-gv-act="close-sidepane" data-k="gv-sp-close">Close</button></div>';
      const spView = opts.sidepaneView === "trib" ? "trib" : (opts.sidepaneView === "walkthrough" ? "walkthrough" : "item");
      const selTrib = S(opts.selectedTrib);
      const originTrib = S(opts.originTrib);
      const slotsHtml = '<div class="gv-sp-slots">' +
        '<div data-slot="plan.sidepane-tabs"></div>' +
        '<div data-slot="plan.sidepane-openers"></div>' +
        '<div data-slot="plan.sidepane-explainer"></div>' +
        '<div data-slot="plan.sidepane-triage"></div>' +
        '<div data-slot="plan.sidepane-run"></div>' +
        '<div data-slot="plan.sidepane-talk"></div>' +
      "</div>";
      if (spView === "walkthrough") {
        const id = S(model.selectedId);
        const open = !!opts.open && !!id;
        const detailRec = opts.itemDetail || null;
        const full = detailRec && (detailRec.status === "ok" || detailRec.status === "stale" || detailRec.status === "loading") && isObj(detailRec.data) ? detailRec.data : null;
        const queue = walkthroughQueue(model);
        const qIdx = id ? queue.indexOf(id) : -1;
        const qControls = queue.length > 1 && qIdx >= 0
          ? '<div class="gp-walk-queue">' +
              '<button type="button" class="gv-ctl-btn" data-gp-walk="prev-item"' + (qIdx <= 0 ? " disabled" : "") + ">← Prev ticket</button>" +
              '<span class="mono muted">' + (qIdx + 1) + "/" + queue.length + "</span>" +
              '<button type="button" class="gv-ctl-btn" data-gp-walk="next-item"' + (qIdx >= queue.length - 1 ? " disabled" : "") + ">Next ticket →</button>" +
            "</div>"
          : "";
        let inner = "";
        if (!id) {
          inner = '<p class="muted">No ticket selected for walkthrough.</p>';
        } else if (!full) {
          inner = '<div class="gv-sp-sec"><p class="muted">' + (detailRec && detailRec.status === "loading" ? "Loading decision walkthrough for " + esc(id) + "…" : "Decision walkthrough unavailable for " + esc(id) + ".") + "</p>" +
            '<div class="gp-walk-links">' +
              '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="design">Open full design</button>' +
              '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="diff">Open diff</button>' +
            "</div></div>";
        } else {
          const wt = buildWalkthroughSteps(full);
          if (wt.state === "error") {
            inner = '<div class="gv-sp-sec gp-walk-err" role="alert"><strong>Malformed decisions.md (fail-closed)</strong><ul>' +
              wt.errors.map(e => "<li>" + esc(e) + "</li>").join("") +
              "</ul></div>" +
              '<div class="gp-walk-links">' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="design">Open full design</button>' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="diff">Open diff</button>' +
              "</div>";
          } else if (wt.state === "none") {
            inner = '<div class="gv-sp-sec"><p><strong>No interesting choices.</strong></p></div>' +
              '<div class="gp-walk-links">' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="design">Open full design</button>' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="diff">Open diff</button>' +
              "</div>";
          } else if (wt.state === "missing" || !wt.steps.length) {
            inner = '<div class="gv-sp-sec"><p class="muted">No decision walkthrough recorded yet.</p></div>' +
              '<div class="gp-walk-links">' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="design">Open full design</button>' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="diff">Open diff</button>' +
              "</div>";
          } else {
            const maxIdx = wt.steps.length - 1;
            const stepIdx = Math.max(0, Math.min(maxIdx, Z(opts.walkStep)));
            const st = wt.steps[stepIdx];
            const refHtml = st.ref && st.ref !== "none"
              ? '<button type="button" class="gv-ctl-btn gp-walk-ref" data-gp-walk-open="reviews">Ref: ' + esc(st.ref) + "</button>"
              : '<span class="muted">none</span>';
            inner = '<div class="gp-walk-head">' +
                '<span class="gp-walk-cnt mono">Step ' + (stepIdx + 1) + " of " + wt.steps.length + "</span>" +
                '<div class="gp-walk-nav">' +
                  '<button type="button" class="gv-ctl-btn" data-gp-walk="prev"' + (stepIdx <= 0 ? " disabled" : "") + ">Prev</button>" +
                  '<button type="button" class="gv-ctl-btn" data-gp-walk="next"' + (stepIdx >= maxIdx ? " disabled" : "") + ">Next</button>" +
                "</div>" +
              "</div>" +
              '<div class="gp-walk-step" data-gp-walk-step="' + stepIdx + '">' +
                '<div class="gv-node-top">' +
                  (st.itemId && st.itemId !== id ? '<span class="chip mono">' + esc(st.itemId) + "</span>" : "") +
                  '<span class="chip mono">' + esc(st.id) + "</span>" +
                  '<span class="chip">' + esc(st.stage) + "</span>" +
                  '<span class="chip c-normal">' + esc(st.trigger) + "</span>" +
                  '<span class="muted mono">' + esc(st.date) + "</span>" +
                "</div>" +
                "<h3>" + esc(st.title) + "</h3>" +
                '<dl class="gp-walk-kv">' +
                  "<dt>Choice</dt><dd>" + esc(st.choice) + "</dd>" +
                  "<dt>Alternatives</dt><dd>" + esc(st.alternatives) + "</dd>" +
                  "<dt>Pros</dt><dd>" + esc(st.pros) + "</dd>" +
                  "<dt>Cons</dt><dd>" + esc(st.cons) + "</dd>" +
                  "<dt>Ref</dt><dd>" + refHtml + "</dd>" +
                "</dl>" +
              "</div>" +
              '<div class="gp-walk-links">' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="design">Open full design</button>' +
                '<button type="button" class="gv-ctl-btn gp-walk-link" data-gp-walk-open="diff">Open diff</button>' +
              "</div>";
          }
        }
        const bodyHtml = '<div class="gp-walk-panel" data-gp-walkthrough="true">' + qControls + inner + "</div>";
        const heading = id ? ("Walkthrough — " + id) : "Walkthrough";
        return '<aside class="gv-sidepane" data-region="sidepane" data-open="' + (open ? "true" : "false") + '" data-expanded="' + (expanded ? "true" : "false") + '" data-selected="' + esc(id) + '" data-sp-view="walkthrough" data-selected-trib="" aria-label="Item Sidepane">' +
          '<header class="gv-pane-h"><h2>' + esc(heading) + "</h2>" + headerActsHtml + "</header>" +
          '<div data-region="owner-sidepane"></div>' +
          '<div class="gv-sp-body">' + bodyHtml + "</div>" +
          slotsHtml +
        "</aside>";
      }
      if (spView === "trib") {
        const open = !!opts.open && !!selTrib;
        const det = selTrib ? buildTribDetail(model, selTrib) : null;
        let bodyHtml = '<p class="muted">Select a tributary to inspect its description, rafts, loose tickets, and cross-tributary dependencies.</p>';
        let heading = "Tributary";
        if (det) {
          heading = det.tributary + " (" + det.raftCount + " " + (det.raftCount === 1 ? "raft" : "rafts") + ", " + det.looseTickets.length + " loose)";
          const purposeHtml = det.purposes.length
            ? det.purposes.map(p => '<div class="gp-rp-purpose-item">' + (p.project ? '<span class="gv-proj ' + projectBadge(p.project).cls + '">' + esc(p.project) + "</span>" : "") + "<span>" + esc(p.text) + "</span></div>").join("")
            : '<p class="muted">No description recorded for this tributary.</p>';
          const detDl = isObj(det.deadlineInfo) ? det.deadlineInfo : { urgency: "none", label: "" };
          const detOwnerHtml = (det.poc || (det.assignees && det.assignees.length) || (detDl.urgency && detDl.urgency !== "none"))
            ? '<div class="gp-owner-row">' +
                (detDl.urgency && detDl.urgency !== "none" ? '<span class="gp-deadline gp-deadline-' + esc(detDl.urgency) + '">' + esc(detDl.label) + "</span>" : "") +
                (det.poc ? '<span class="chip gp-poc-pill">POC: ' + esc(det.poc) + "</span>" : "") +
                (det.assignees || []).map(h => '<span class="chip gp-owner-chip">' + esc(h) + "</span>").join("") +
              "</div>"
            : "";
          const xIn = det.blockedByTribs.map(tr => '<button type="button" class="gv-xdep gv-xdep-up" data-gp-open-trib="' + esc(tr) + '">← ' + esc(tr) + "</button>").join("");
          const xOut = det.blockingTribs.map(tr => '<button type="button" class="gv-xdep gv-xdep-down" data-gp-open-trib="' + esc(tr) + '">→ ' + esc(tr) + "</button>").join("");
          const xDepsHtml = (xIn || xOut) ? '<div class="gp-rp-xdeps">' + xIn + xOut + "</div>" : "";
          const renderTicketRow = m => {
            const dChips = (m.depTribs || []).length
              ? '<span class="gp-dep-chips">' + m.depTribs.map(dt => '<button type="button" class="gv-xdep gv-xdep-up" data-gp-open-trib="' + esc(dt) + '">← ' + esc(dt) + "</button>").join("") + "</span>"
              : "";
            return '<div class="gp-ticket-row">' +
              '<button type="button" class="gp-id-link mono" data-gp-open-id="' + esc(m.id) + '">' + esc(m.id) + "</button>" +
              '<span class="gp-ticket-title">' + esc(md.visible(m.title || m.id)) + "</span>" +
              (m.state ? '<span class="chip">' + esc(m.state) + "</span>" : "") +
              (m.risk ? '<span class="chip ' + (m.risk === "risky" ? "c-risky" : m.risk === "easy" ? "c-easy" : "c-normal") + '">' + esc(m.risk) + "</span>" : "") +
              dChips +
            "</div>";
          };
          const raftsHtml = det.rafts.map(rf => {
            const mRows = rf.members.map(renderTicketRow).join("");
            const rDeps = (rf.depTribs || []).length
              ? '<span class="gp-dep-chips">' + rf.depTribs.map(dt => '<span class="chip">← ' + esc(dt) + "</span>").join("") + "</span>"
              : "";
            return '<section class="gp-raft-card">' +
              '<button type="button" class="gp-raft-head" data-gp-open-id="' + esc(rf.id) + '">' +
                '<span class="mono">' + esc(rf.id) + "</span>" +
                '<span>' + esc(md.visible(rf.title || rf.id)) + "</span>" +
                (rf.state ? '<span class="chip">' + esc(rf.state) + "</span>" : "") +
                (rf.risk ? '<span class="chip ' + (rf.risk === "risky" ? "c-risky" : rf.risk === "easy" ? "c-easy" : "c-normal") + '">' + esc(rf.risk) + "</span>" : "") +
                rDeps +
              "</button>" +
              (mRows || '<div class="gp-ticket-row"><span class="muted">No active or backlog members.</span></div>') +
            "</section>";
          }).join("");
          const looseHtml = det.looseTickets.length
            ? '<section class="gp-raft-card" data-gp-loose="true">' +
                '<div class="gp-raft-head"><span>Loose tickets (' + det.looseTickets.length + ")</span></div>" +
                det.looseTickets.map(renderTicketRow).join("") +
              "</section>"
            : "";
          const emptyTrib = (!raftsHtml && !looseHtml) ? '<p class="muted">No non-terminal rafts or loose tickets in this tributary.</p>' : "";
          bodyHtml = detOwnerHtml + '<div class="gp-rp-purpose">' + purposeHtml + "</div>" + xDepsHtml + raftsHtml + looseHtml + emptyTrib;
        }
        return '<aside class="gv-sidepane" data-region="sidepane" data-open="' + (open ? "true" : "false") + '" data-expanded="' + (expanded ? "true" : "false") + '" data-selected="" data-sp-view="trib" data-selected-trib="' + esc(open ? selTrib : "") + '" aria-label="Item Sidepane">' +
          '<header class="gv-pane-h"><h2>' + esc(heading) + "</h2>" + headerActsHtml + "</header>" +
          '<div data-region="owner-sidepane"></div>' +
          '<div class="gv-sp-body">' + bodyHtml + "</div>" +
          slotsHtml +
        "</aside>";
      }
      const open = !!opts.open && !!model.selectedId;
      const id = open ? model.selectedId : "";
      const activeTab = ["summary", "design", "tests", "reviews", "diff"].indexOf(opts.sidepaneTab) >= 0 ? opts.sidepaneTab : "summary";
      const detailRec = opts.itemDetail || null;
      const full = detailRec && (detailRec.status === "ok" || detailRec.status === "stale" || detailRec.status === "loading") && isObj(detailRec.data) ? detailRec.data : null;
      let bodyHtml = '<p class="muted">Select a raft or ticket in the river or outbox to inspect its details.</p>';
      if (id) {
        const u = model.indexById.get(id) || null;
        const apEntry = model.approvalTickets.get(id) || null;
        const lctx = linkCtx({
          units: opts.units,
          approvals: opts.approvals,
          themes: opts.themes,
          now: opts.nowMs == null ? env.now() : opts.nowMs,
          linkProjects: true,
        });
        const mdOpt = lctx.opt
          ? Object.assign({}, lctx.opt, {
              selfId: id,
              sig: lctx.opt.sig + "|self:" + id,
            })
          : undefined;
        const backBtnHtml = opts.walkReturn
          ? '<button type="button" class="gv-ctl-btn gp-walk-back" data-gp-act="back-to-walkthrough">← Back to walkthrough</button>'
          : (originTrib
            ? '<button type="button" class="gv-ctl-btn gp-rp-back" id="gp-rp-back" data-gp-act="back-to-trib">← Back to ' + esc(originTrib) + "</button>"
            : "");
        if (!u && !apEntry && !full) {
          bodyHtml = backBtnHtml + '<div class="gv-sp-sec"><p><strong>No unit ' + esc(id) + " in the tracker.</strong></p></div>";
        } else {
          const title = (full && full.title) || (u && u.title) || (apEntry && apEntry.ticket.title) || id;
          const proj = (full && full.project) || (u && u.project) || (apEntry && apEntry.theme.project) || "";
          const trib = (full && full.tributary) || (u && u.tributary) || (apEntry && apEntry.theme.id) || "";
          const stateStr = (full && full.state) || (u && u.state) || "";
          const designStage = (full && full.design_stage) || (u && u.design_stage) || "";
          const riskStr = (full && full.risk) || (u && u.risk) || (apEntry && apEntry.ticket.risk) || "";
          const quickCmds = [];
          if (apEntry || (full && full.approval && full.approval.state && full.approval.state !== "holds")) {
            quickCmds.push('<button type="button" class="gv-ctl-btn" data-gv-copy="' + esc("./zn approve " + id) + '">Copy approve</button>');
          }
          if ((u && u.kind === "raft" && u.state === "active") || (full && full.kind === "raft" && full.state === "active")) {
            quickCmds.push('<button type="button" class="gv-ctl-btn" data-gv-copy="' + esc("./zn work " + id) + '">Copy zn work</button>');
          }
          quickCmds.push('<button type="button" class="gv-ctl-btn" data-gv-copy="' + esc("./zn find " + id) + '">Copy path cmd</button>');
          if (trib) quickCmds.push('<button type="button" class="gv-ctl-btn" data-gv-isolate-trib="' + esc(trib) + '">Isolate ' + esc(trib) + "</button>");
          const hasExplainer = (full && full.has_explainer === true) ||
            (u && u.has_explainer === true) ||
            !!(apEntry && apEntry.ticket && apEntry.ticket.id === id && apEntry.ticket.explainer && apEntry.ticket.explainer.valid === true);
          if (hasExplainer) {
            quickCmds.push('<a class="gv-ctl-btn gv-sp-explainer-link" href="/explainer/' + esc(encodeURIComponent(id)) + '" target="_blank" rel="noopener noreferrer">Open explainer</a>');
          }

          const summaryParts = [];
          const kindStr = (full && full.kind) || (u && u.kind) || "";
          const raftIdStr = (full && full.raft) || (u && u.raft) || "";
          const createdStr = (full && full.created) || "";
          const costStr = formatCostMeta(full && full.cost);
          const isRaft = (full && full.kind === "raft") || (u && u.kind === "raft");
          const memberIds = (u && u.kind === "raft" && u.members.length)
            ? (typeof model.topoMembers === "function" ? model.topoMembers(u.members) : u.members)
            : (full && Array.isArray(full.members) ? full.members : []);
          const fullMemberById = new Map();
          if (full && Array.isArray(full.member_items)) {
            for (const mi of full.member_items) if (isObj(mi) && mi.id) fullMemberById.set(mi.id, mi);
          }
          const itemAssigneesSet = new Set();
          const itemWorkedBySet = new Set();
          const addAll = (set, arr) => { for (const x of L(arr)) { const s = x.trim(); if (s) set.add(s); } };
          addAll(itemAssigneesSet, full && full.assignees);
          addAll(itemAssigneesSet, u && u.assignees);
          addAll(itemWorkedBySet, full && full.worked_by);
          addAll(itemWorkedBySet, u && u.worked_by);
          if (model.workerHandleOf && model.workerHandleOf.has(id)) itemWorkedBySet.add(model.workerHandleOf.get(id));
          if (isRaft) {
            for (const mid of memberIds) {
              const mu = model.indexById.get(mid);
              const mf = fullMemberById.get(mid);
              addAll(itemAssigneesSet, mf && mf.assignees);
              addAll(itemAssigneesSet, mu && mu.assignees);
              addAll(itemWorkedBySet, mf && mf.worked_by);
              addAll(itemWorkedBySet, mu && mu.worked_by);
              if (model.workerHandleOf && model.workerHandleOf.has(mid)) itemWorkedBySet.add(model.workerHandleOf.get(mid));
            }
          }
          const itemAssignees = Array.from(itemAssigneesSet).sort();
          const itemWorkedBy = Array.from(itemWorkedBySet).sort();
          const uDec = unitDecisionsSummary(u, model.indexById);
          const hasWalk = (uDec.count > 0 || uDec.none) || (full && buildWalkthroughSteps(full).state !== "missing");
          if (hasWalk) quickCmds.push('<button type="button" class="gv-ctl-btn gp-walk-btn" data-gp-open-walk="' + esc(id) + '">Walkthrough</button>');
          summaryParts.push('<div class="gv-sp-sec"><div class="gv-node-top">' + projBadgeLink(proj) +
            (trib ? '<a class="chip lk" href="#/tributary/' + esc(encodeURIComponent(trib)) + '" data-gv-link="tributary">' + esc(trib) + "</a>" : "") +
            (stateStr ? '<span class="chip">' + esc(stateStr) + "</span>" : "") +
            (designStage ? '<span class="chip c-trib">design: ' + esc(designStage) + "</span>" : "") +
            (riskStr ? '<span class="chip ' + (riskStr === "risky" ? "c-risky" : riskStr === "easy" ? "c-easy" : "c-normal") + '">' + esc(riskStr) + "</span>" : "") +
            "</div><h3>" + mono(id) + " " + esc(md.visible(title)) + "</h3>" +
            '<div class="gp-rp-meta">' +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Type</span><span>' + esc(kindStr || "—") + "</span></div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Risk</span><span>' + esc(riskStr || "—") + "</span></div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Design</span><span>' + esc(designStage || "—") + "</span></div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Tributary</span>' + (trib ? '<button type="button" class="chip lk gp-meta-link" data-gp-open-trib="' + esc(trib) + '">' + esc(trib) + "</button>" : "<span>—</span>") + "</div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Raft</span>' + (raftIdStr ? '<button type="button" class="chip lk mono gp-meta-link" data-gp-open-id="' + esc(raftIdStr) + '">' + esc(raftIdStr) + "</button>" : "<span>—</span>") + "</div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Assignees</span><span>' + esc(itemAssignees.length ? itemAssignees.join(", ") : "—") + "</span></div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Worked by</span><span>' + esc(itemWorkedBy.length ? itemWorkedBy.join(", ") : "—") + "</span></div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Created</span><span class="mono">' + esc(createdStr || "—") + "</span></div>" +
              '<div class="gp-rp-meta-item"><span class="gv-flabel">Cost</span><span class="mono">' + esc(costStr) + "</span></div>" +
            "</div>" +
            '<div class="gv-sp-actions">' + quickCmds.join("") + "</div></div>");
          if (u && u.state === "withdrawn") {
            summaryParts.push('<div class="gv-sp-sec"><h4>Withdrawn</h4><p>' + esc(u.when + " — " + u.subject + " (" + u.fate + (u.to ? " -> " + u.to : "") + ")") + "</p></div>");
          }
          if (isRaft && memberIds.length) {
            const mCards = memberIds.map(m => {
              const mu = model.indexById.get(m);
              const mf = fullMemberById.get(m);
              const mTitle = (mf && mf.title) || (mu && mu.title) ? " " + esc(md.visible((mf && mf.title) || mu.title)) : "";
              const mState = (mf && mf.state) || (mu && mu.state) || "";
              const mProbSrc = (mf && mf.problem) || (mu && mu.problem) || "";
              const mSolSrc = (mf && mf.solution) || (mu && mu.solution) || "";
              const mProb = mProbSrc ? '<div><strong>Problem</strong>' + md.safe(mProbSrc, mdOpt) + "</div>" : "";
              const mSol = mSolSrc ? '<div><strong>Solution</strong>' + md.safe(mSolSrc, mdOpt) + "</div>" : "";
              const mHasExplainer = (mf && mf.has_explainer === true) || (mu && mu.has_explainer === true);
              return '<div class="gv-sp-member"><div class="gv-node-top"><a class="lk mono" href="#/ticket/' + esc(encodeURIComponent(m)) + '" data-gv-link="ticket">' + esc(m) + "</a>" +
                (mState ? '<span class="chip">' + esc(mState) + "</span>" : "") +
                (mf && mf.has_check_sh ? '<span class="chip c-ok">check.sh</span>' : "") +
                (mHasExplainer ? '<a class="chip lk gv-member-explainer" href="/explainer/' + esc(encodeURIComponent(m)) + '" target="_blank" rel="noopener noreferrer">Explainer</a>' : "") + "</div>" +
                (mTitle ? "<div><strong>" + mTitle + "</strong></div>" : "") + mProb + mSol + "</div>";
            }).join("");
            summaryParts.push('<div class="gv-sp-sec"><h4>Members (' + memberIds.length + ")</h4>" + mCards + "</div>");
          }
          const openHumanList = (full && Array.isArray(full.open_human) && full.open_human.length)
            ? full.open_human
            : (u && Array.isArray(u.open_human) ? u.open_human : []);
          const guessesList = (full && Array.isArray(full.guesses) && full.guesses.length)
            ? full.guesses
            : (apEntry && Array.isArray(apEntry.ticket.guesses) ? apEntry.ticket.guesses : []);
          if (apEntry) {
            const apCmd = "./zn approve " + id;
            const gRows = guessesList.length
              ? "<ul>" + guessesList.map(gx => "<li><strong>" + esc(S(gx.id || "G")) + ":</strong> " + esc(S(gx.chose || gx.open || "")) + "</li>").join("") + "</ul>"
              : "";
            summaryParts.push('<div class="gv-sp-wait"><div class="gv-node-top"><strong>Waiting for approval</strong><button type="button" class="gv-copy-btn" data-gv-copy="' + esc(apCmd) + '">Copy ' + esc(apCmd) + "</button></div>" +
              (apEntry.ticket.why ? "<div>" + esc(md.visible(apEntry.ticket.why)) + "</div>" : "") + gRows + "</div>");
          } else if ((model.waitKindOf && model.waitKindOf.get(id) === "question") || (u && (u.has_questions || u.has_open_human)) || openHumanList.length) {
            const ohItems = openHumanList.length
              ? "<ul>" + openHumanList.map(item => "<li>" + esc(item) + "</li>").join("") + "</ul>"
              : "<div>Open questions or unresolved <code>Open to the human</code> bullets need your ruling.</div>";
            summaryParts.push('<div class="gv-sp-wait"><strong>Waiting on your answer</strong>' + ohItems + "</div>");
          }
          if (u && typeof model.effOf === "function") {
            const upDeps = model.effOf(u);
            const downDeps = reverseUnblocks(model, u.id);
            if (upDeps.length || downDeps.length) {
              const upHtml = upDeps.length ? '<div><span class="gv-flabel">Depends on</span><div class="gv-sp-deps">' + upDeps.map(did => {
                const du = model.indexById.get(did);
                const xTrib = du && du.tributary && du.tributary !== trib;
                return '<a class="' + (xTrib ? "gv-xdep gv-xdep-up" : "chip lk") + '" href="#/' + (did[0] === "R" ? "raft" : "ticket") + "/" + esc(encodeURIComponent(did)) + '" data-gv-jump="' + esc(did) + '" data-gv-jump-trib="' + esc((du && du.tributary) || "") + '" data-gv-jump-proj="' + esc((du && du.project) || "") + '">' + esc(did) + (du && du.tributary ? " · " + esc(du.tributary) : "") + "</a>";
              }).join("") + "</div></div>" : "";
              const downHtml = downDeps.length ? '<div><span class="gv-flabel">Unblocks</span><div class="gv-sp-deps">' + downDeps.map(du => {
                const xTrib = du.tributary && du.tributary !== trib;
                return '<a class="' + (xTrib ? "gv-xdep gv-xdep-down" : "chip lk") + '" href="#/' + (du.kind === "raft" ? "raft" : "ticket") + "/" + esc(encodeURIComponent(du.id)) + '" data-gv-jump="' + esc(du.id) + '" data-gv-jump-trib="' + esc(du.tributary || "") + '" data-gv-jump-proj="' + esc(du.project || "") + '">' + esc(du.id) + (du.tributary ? " · " + esc(du.tributary) : "") + "</a>";
              }).join("") + "</div></div>" : "";
              summaryParts.push('<div class="gv-sp-sec"><h4>Dependencies</h4>' + upHtml + downHtml + "</div>");
            }
          }
          const themeProse = isRaft && full && S(full.theme);
          if (themeProse) summaryParts.push('<div class="gv-sp-sec"><h4>Theme</h4>' + md.safe(themeProse, mdOpt) + "</div>");
          const prob = (full && full.problem) || (apEntry && apEntry.ticket.idea && apEntry.ticket.idea.problem) || (u && u.problem) || "";
          const nonGoals = (full && full.non_goals) || "";
          const sol = (full && full.solution) || (apEntry && apEntry.ticket.idea && apEntry.ticket.idea.solution) || (u && u.solution) || "";
          if (prob) summaryParts.push('<div class="gv-sp-sec"><h4>Problem</h4>' + md.safe(prob, mdOpt) + "</div>");
          if (nonGoals) summaryParts.push('<div class="gv-sp-sec"><h4>Non-goals</h4>' + md.safe(nonGoals, mdOpt) + "</div>");
          if (sol) summaryParts.push('<div class="gv-sp-sec"><h4>Solution</h4>' + md.safe(sol, mdOpt) + "</div>");
          if (!full && u && (u.state === "done" || u.state === "closed" || u.state === "retired") && !prob && !sol) {
            summaryParts.push('<div class="gv-sp-sec"><p class="muted">' + esc(u.state) + " unit metadata only" + (detailRec && detailRec.status === "loading" ? " — loading full markdown…" : ".") + "</p>" + (u.since != null ? '<p class="muted">Since: ' + esc(new Date(u.since * 1000).toISOString()) + "</p>" : "") + "</div>");
          }

          // Design tab: unclipped design sections from /api/item/<id>, else /api/approvals or /api/units, plus raft member designs.
          const designParts = [];
          const rawDesign = (full && Array.isArray(full.design) && full.design.length)
            ? full.design
            : (apEntry && Array.isArray(apEntry.ticket.design) && apEntry.ticket.design.length)
              ? apEntry.ticket.design
              : (u && Array.isArray(u.design) ? u.design : []);
          const testSectionsFromDesign = [];
          for (const dp of rawDesign) {
            if (!isObj(dp)) continue;
            const h = S(dp.heading || "Design");
            const txt = S(dp.text);
            const sz = typeof dp.size === "number" ? dp.size : txt.length;
            if (/^(acceptance criteria|test plan|verification)$/i.test(h.trim())) {
              testSectionsFromDesign.push(dp);
              continue;
            }
            if (txt) {
              designParts.push('<div class="gv-sp-sec"><div class="gv-node-top"><h4>' + esc(h) + "</h4>" + (sz > txt.length + 20 ? '<span class="chip">preview · ' + Math.round(sz / 1024 * 10) / 10 + " KB</span>" : "") + "</div>" + md.safe(txt, mdOpt) + "</div>");
            } else if (sz > 0) {
              designParts.push('<div class="gv-sp-sec"><div class="gv-node-top"><h4>' + esc(h) + '</h4><span class="chip">' + Math.round(sz / 1024 * 10) / 10 + ' KB</span></div><p class="muted">Clipped in summary index — full text loads when the daemon serves <code>/api/item/' + esc(id) + "</code>, or inspect via <code>./zn find " + esc(id) + "</code>.</p></div>");
            }
          }
          if (isRaft && memberIds.length) {
            for (const m of memberIds) {
              const mf = fullMemberById.get(m);
              const mu = model.indexById.get(m);
              const mDes = (mf && Array.isArray(mf.design) && mf.design.length) ? mf.design : (mu && Array.isArray(mu.design) ? mu.design : []);
              if (!mDes.length) continue;
              const inner = mDes.map(dp => "<h5>" + esc(S(dp.heading || "Design")) + "</h5>" + (S(dp.text) ? md.safe(S(dp.text), mdOpt) : '<p class="muted">(' + Math.round((dp.size || 0) / 1024 * 10) / 10 + " KB)</p>")).join("");
              designParts.push('<details class="gv-sp-file" open><summary>' + mono(m) + " " + esc(md.visible((mf && mf.title) || (mu && mu.title) || "")) + '<span class="chip">' + mDes.length + " section" + (mDes.length === 1 ? "" : "s") + "</span></summary>" + inner + "</details>");
            }
          }

          // Tests tab: Acceptance criteria, Test plan, check.sh, and acceptance/* specs.
          const testParts = [];
          const extraSecs = (full && Array.isArray(full.extra) && full.extra.length)
            ? full.extra
            : (apEntry && Array.isArray(apEntry.ticket.extra) && apEntry.ticket.extra.length)
              ? apEntry.ticket.extra
              : testSectionsFromDesign;
          for (const ex of extraSecs) {
            if (!isObj(ex) || !S(ex.text)) continue;
            testParts.push('<div class="gv-sp-sec"><h4>' + esc(S(ex.heading || "Tests")) + "</h4>" + md.safe(S(ex.text), mdOpt) + "</div>");
          }
          const checkSh = full && S(full.check_sh);
          if (checkSh) {
            testParts.push('<details class="gv-sp-file" open><summary><span class="mono">check.sh</span><span class="chip c-ok">' + checkSh.split("\n").length + " lines</span></summary><pre class=\"gv-code\"><code>" + esc(checkSh) + "</code></pre></details>");
          }
          const specsList = full && Array.isArray(full.specs) ? full.specs : [];
          for (const spf of specsList) {
            if (!isObj(spf)) continue;
            testParts.push('<details class="gv-sp-file"><summary><span class="mono">acceptance/' + esc(S(spf.name)) + '</span><span class="chip">' + Math.max(1, Math.round((spf.size || S(spf.text).length) / 1024 * 10) / 10) + ' KB</span></summary><pre class="gv-code"><code>' + esc(S(spf.text)) + "</code></pre></details>");
          }
          if (isRaft && memberIds.length) {
            for (const m of memberIds) {
              const mf = fullMemberById.get(m);
              if (!mf) continue;
              const mExt = Array.isArray(mf.extra) ? mf.extra : [];
              if (!mExt.length && !mf.has_check_sh) continue;
              const inner = mExt.map(ex => "<h5>" + esc(S(ex.heading || "Tests")) + "</h5>" + md.safe(S(ex.text), mdOpt)).join("") +
                (mf.check_sh ? '<h5>check.sh</h5><pre class="gv-code"><code>' + esc(mf.check_sh) + "</code></pre>" : "");
              testParts.push('<details class="gv-sp-file"><summary>' + mono(m) + " " + esc(md.visible(mf.title || "")) + (mf.has_check_sh ? '<span class="chip c-ok">check.sh</span>' : "") + (mf.spec_count ? '<span class="chip">' + mf.spec_count + " spec" + (mf.spec_count === 1 ? "" : "s") + "</span>" : "") + "</summary>" + inner + "</details>");
            }
          }
          if (full && Array.isArray(full.doc_sections)) {
            const skipDoc = new Set(["problem", "non-goals", "solution", "theme", "design", "acceptance criteria", "test plan"]);
            for (const ds of full.doc_sections) {
              if (!isObj(ds)) continue;
              const h = S(ds.heading).trim();
              const txt = S(ds.text);
              if (!h || !txt) continue;
              const key = h.toLowerCase();
              if (skipDoc.has(key)) continue;
              const block = '<div class="gv-sp-sec"><h4>' + esc(h) + "</h4>" + md.safe(txt, mdOpt) + "</div>";
              if (key === "unknowns & experiments" || key === "regression guard" || key === "implementation steps") {
                designParts.push(block);
              } else if (key === "verification log") {
                testParts.push(block);
              } else {
                summaryParts.push(block);
              }
            }
          }
          if (!designParts.length) {
            designParts.push('<div class="gv-sp-sec"><p class="muted">' + (designStage === "draft" ? "Design is still a draft — no detailed Design sections written yet." : "No Design sections found for " + esc(id) + ".") + "</p></div>");
          }
          const testCount = extraSecs.length + (checkSh ? 1 : 0) + specsList.length;
          if (!testParts.length) {
            testParts.push('<div class="gv-sp-sec"><p class="muted">' +
              (detailRec && detailRec.status === "absent"
                ? "Acceptance criteria, check.sh, and specs load live once the daemon serves <code>/api/item/" + esc(id) + "</code>."
                : "No acceptance criteria, check.sh, or acceptance specs recorded for " + esc(id) + " yet.") +
              '</p><div class="gv-sp-actions"><button type="button" class="gv-ctl-btn" data-gv-copy="' + esc("./zn find " + id) + '">Copy ./zn find ' + esc(id) + "</button></div></div>");
          }

          // Reviews & Guesses tab
          const reviewParts = [];
          const reviewsList = (full && Array.isArray(full.reviews) && full.reviews.length)
            ? full.reviews
            : (apEntry && Array.isArray(apEntry.ticket.reviews) ? apEntry.ticket.reviews : []);
          const refutesList = full && Array.isArray(full.refutes) ? full.refutes : [];
          if (openHumanList.length) {
            reviewParts.push('<div class="gv-sp-wait"><strong>Open to the human (' + openHumanList.length + ")</strong><ul>" + openHumanList.map(x => "<li>" + esc(x) + "</li>").join("") + "</ul></div>");
          }
          if (guessesList.length) {
            reviewParts.push('<div class="gv-sp-sec"><h4>Recorded guesses (' + guessesList.length + ")</h4>" + guessesList.map(gx => {
              const gId = S(gx.id || "G");
              const gAddr = id + ":" + gId;
              return '<div class="gv-sp-member"><div class="gv-node-top"><strong>' + esc(gId) + "</strong>" +
              (gx.step ? '<span class="chip">' + esc(S(gx.step)) + "</span>" : "") +
              (gx.when ? '<span class="muted">' + esc(S(gx.when)) + "</span>" : "") + "</div>" +
              (gx.open ? "<div><strong>Open:</strong> " + esc(S(gx.open)) + "</div>" : "") +
              (gx.chose ? "<div><strong>Chose:</strong> " + esc(S(gx.chose)) + "</div>" : "") +
              (gx.why ? '<div class="muted">' + esc(S(gx.why)) + "</div>" : "") +
              (talk.validAddr(gAddr) ? talkBar(gAddr, talkOptsFor(gAddr, opts, true)) : "") + "</div>";
            }).join("") + "</div>");
          }
          for (const rv of reviewsList) {
            if (!isObj(rv)) continue;
            const v = S(rv.verdict);
            const vCls = /pass|approve/i.test(v) ? "c-ok" : /fail|reject/i.test(v) ? "c-risky" : "c-normal";
            if (S(rv.text)) {
              reviewParts.push('<details class="gv-sp-file"><summary><span class="mono">' + esc(S(rv.name)) + "</span>" + (v ? '<span class="chip ' + vCls + '">' + esc(v) + "</span>" : "") + "</summary>" + md.safe(S(rv.text), mdOpt) + "</details>");
            } else {
              reviewParts.push('<div class="gv-sp-sec"><div class="gv-node-top"><span class="mono">' + esc(S(rv.name)) + "</span>" + (v ? '<span class="chip ' + vCls + '">' + esc(v) + "</span>" : "") + "</div></div>");
            }
          }
          for (const rf of refutesList) {
            if (!isObj(rf)) continue;
            reviewParts.push('<details class="gv-sp-file"><summary><span class="mono">' + esc(S(rf.name)) + '</span><span class="chip">answer</span></summary>' + md.safe(S(rf.text), mdOpt) + "</details>");
          }
          const reviewCount = reviewsList.length + refutesList.length + guessesList.length + openHumanList.length;
          if (!reviewParts.length) {
            reviewParts.push('<div class="gv-sp-sec"><p class="muted">No reviews, guesses, or open rulings recorded for ' + esc(id) + ".</p></div>");
          }

          // Diff / Approval status tab
          const diffParts = [];
          const appr = full && isObj(full.approval) ? full.approval : null;
          const apState = (appr && appr.state) || (apEntry ? "changed" : "");
          const apWhy = (appr && appr.why) || (apEntry && apEntry.ticket.why) || "";
          const apHash = (appr && appr.hash) || (apEntry && apEntry.ticket.hash) || "";
          const apChanged = (appr && Array.isArray(appr.changed)) ? appr.changed : [];
          const reworkList = (full && Array.isArray(full.rework)) ? full.rework : [];
          if (apState || apWhy || apHash) {
            const stCls = apState === "holds" ? "c-ok" : apState === "bad" ? "c-risky" : "c-wait";
            diffParts.push('<div class="gv-sp-sec"><div class="gv-node-top"><h4>Contract &amp; approval status</h4>' + (apState ? '<span class="chip ' + stCls + '">' + esc(apState) + "</span>" : "") + "</div>" +
              (apWhy ? "<p><strong>" + esc(md.visible(apWhy)) + "</strong></p>" : "") +
              (apChanged.length ? '<div><span class="gv-flabel">Changed parts</span><div class="gv-sp-deps">' + apChanged.map(c => '<span class="chip c-normal mono">' + esc(c) + "</span>").join("") + "</div></div>" : "") +
              (appr && appr.last_when ? '<div class="muted">Last approved: ' + esc(appr.last_when) + "</div>" : "") +
              (apHash ? '<div class="muted">Contract hash: <span class="mono">' + esc(apHash) + "</span></div>" : "") +
              '<div class="gv-sp-actions"><button type="button" class="gv-ctl-btn" data-gv-copy="' + esc("./zn approve " + id) + '">Copy ./zn approve ' + esc(id) + "</button></div></div>");
          } else if (isRaft && full && Array.isArray(full.member_items) && full.member_items.length) {
            diffParts.push('<div class="gv-sp-sec"><h4>Member contract states</h4>' + full.member_items.map(mf => {
              const cls = mf.approval_state === "holds" ? "c-ok" : mf.approval_state === "bad" ? "c-risky" : "c-wait";
              return '<div class="gv-sp-member"><div class="gv-node-top"><a class="lk mono" href="#/ticket/' + esc(encodeURIComponent(mf.id)) + '" data-gv-link="ticket">' + esc(mf.id) + "</a>" +
                (mf.approval_state ? '<span class="chip ' + cls + '">' + esc(mf.approval_state) + "</span>" : "") + "</div>" +
                (mf.approval_why ? '<div class="muted">' + esc(mf.approval_why) + "</div>" : "") + "</div>";
            }).join("") + "</div>");
          } else {
            diffParts.push('<div class="gv-sp-sec"><p class="muted">' + (stateStr === "done" ? "Landed — no pending contract diff." : "No recorded approval baseline yet for " + esc(id) + ".") + "</p></div>");
          }
          if (reworkList.length) {
            diffParts.push('<div class="gv-sp-sec"><h4>Rework history (' + reworkList.length + ")</h4>" + reworkList.map(rw =>
              '<div class="gv-sp-member"><div class="gv-node-top"><strong>W' + esc(rw.n) + "</strong>" +
              (rw.stage ? '<span class="chip">' + esc(rw.stage) + "</span>" : "") +
              (rw.when ? '<span class="muted">' + esc(rw.when) + "</span>" : "") + "</div>" +
              (rw.owner ? "<div>" + esc(rw.owner) + "</div>" : "") + "</div>"
            ).join("") + "</div>");
          }
          if (appr && S(appr.raw)) {
            diffParts.push('<details class="gv-sp-file"><summary><span class="mono">approval.md</span></summary><pre class="gv-code"><code>' + esc(S(appr.raw)) + "</code></pre></details>");
          }
          const diffBadge = apChanged.length ? String(apChanged.length) : (apState && apState !== "none" ? apState : "");

          const tabDefs = [
            ["summary", "Summary", ""],
            ["design", "Design", rawDesign.length ? String(rawDesign.length) : ""],
            ["tests", "Tests", testCount ? String(testCount) : ""],
            ["reviews", "Reviews", reviewCount ? String(reviewCount) : ""],
            ["diff", "Diff", diffBadge],
          ];
          const tabBar = '<div class="gv-sp-tabs" role="tablist" aria-label="Item sections">' + tabDefs.map(([tid, lbl, cnt]) =>
            '<button type="button" class="gv-sp-tab" role="tab" data-gv-sp-tab="' + tid + '" aria-selected="' + (activeTab === tid ? "true" : "false") + '">' +
              esc(lbl) + (cnt ? '<span class="gv-sp-tcnt">' + esc(cnt) + "</span>" : "") +
            "</button>"
          ).join("") + "</div>";

          bodyHtml = backBtnHtml + tabBar +
            '<div class="gv-sp-panel" data-sp-panel="summary"' + (activeTab === "summary" ? "" : " hidden") + ">" + summaryParts.join("") + "</div>" +
            '<div class="gv-sp-panel" data-sp-panel="design"' + (activeTab === "design" ? "" : " hidden") + ">" + designParts.join("") + "</div>" +
            '<div class="gv-sp-panel" data-sp-panel="tests"' + (activeTab === "tests" ? "" : " hidden") + ">" + testParts.join("") + "</div>" +
            '<div class="gv-sp-panel" data-sp-panel="reviews"' + (activeTab === "reviews" ? "" : " hidden") + ">" + reviewParts.join("") + "</div>" +
            '<div class="gv-sp-panel" data-sp-panel="diff"' + (activeTab === "diff" ? "" : " hidden") + ">" + diffParts.join("") + "</div>";
        }
      }
      return '<aside class="gv-sidepane" data-region="sidepane" data-open="' + (open ? "true" : "false") + '" data-expanded="' + (expanded ? "true" : "false") + '" data-selected="' + esc(id) + '" data-sp-view="item" data-selected-trib="" aria-label="Item Sidepane">' +
        '<header class="gv-pane-h"><h2>' + (id ? esc(id) : "Item Sidepane") + "</h2>" + headerActsHtml + "</header>" +
        '<div data-region="owner-sidepane"></div>' +
        '<div class="gv-sp-body">' + bodyHtml + "</div>" +
        slotsHtml +
      "</aside>";
    }

    function sourceInfoFromModel(kind, model) {
      model = model || {};
      const info = kind === "units" ? model.unitsInfo : model.themesInfo;
      if (isObj(info) && typeof info.status === "string") return info;
      const status = S(kind === "units" ? model.unitsStatus : model.themesState).trim().toLowerCase() || "absent";
      const why = S(kind === "units" ? model.unitsWhy : model.themesWhy).trim();
      return {
        status,
        active: isActiveSourceState(status),
        phase: "",
        why,
        err: "",
        startedAt: null,
        attempts: 0,
        retryAfter: null,
        progress: null,
      };
    }

    function renderSourceBanner(kind, model) {
      const isUnits = kind === "units";
      const label = isUnits ? "Units index" : "Themes facts";
      const info = sourceInfoFromModel(kind, model);
      if (info.status === "ok") return "";
      const nowMs = model && Number.isFinite(model.nowMs) ? model.nowMs : env.now();
      if (info.active) {
        const meta = [];
        if (info.phase) meta.push(esc(info.phase));
        if (info.startedAt != null && Number.isFinite(info.startedAt)) {
          meta.push('<span class="gv-banner-elapsed" data-lsince="' + esc(String(info.startedAt)) + '">' + esc(fmtDur(nowMs - info.startedAt * 1000)) + "</span>");
        }
        if (info.retryAfter != null) meta.push("retrying in " + esc(String(Math.ceil(info.retryAfter))) + " s");
        else if (info.attempts > 1) meta.push(esc((info.err ? "retrying (attempt " : "attempt ") + info.attempts + (info.err ? ")" : "")));
        else meta.push("auto-updates when ready");
        const bar = info.progress != null
          ? '<span class="gv-banner-bar" role="progressbar" aria-label="' + esc(label) + ' progress" aria-valuemin="0" aria-valuemax="100" aria-valuenow="' + info.progress + '"><i style="width:' + info.progress + '%"></i></span>'
          : '<span class="gv-banner-bar is-indeterminate" role="progressbar" aria-label="' + esc(label) + ' progress"><i></i></span>';
        return '<div class="gv-banner gv-banner-loading" data-banner-source="' + kind + '" data-banner-state="' + esc(info.status) + '" data-banner-kind="active" role="status" aria-live="polite" aria-busy="true">' +
          '<span class="gv-banner-spin" aria-hidden="true"></span>' +
          '<span class="gv-banner-copy"><strong class="gv-banner-title">' + esc(label + " " + info.status) + "</strong>" +
          (meta.length ? '<span class="gv-banner-meta"> · ' + meta.join(" · ") + "</span>" : "") +
          "</span>" + bar + "</div>";
      }
      let title = "";
      let reason = "";
      if (isUnits) {
        if (info.status === "old") {
          title = "Units index is unavailable";
          reason = info.why || "This daemon is older than the page; restart with ./zn app.";
        } else if (info.status === "error") {
          title = "Units index error";
          reason = info.err || info.why || "Could not load /api/units.";
        } else if (info.status === "unreadable") {
          title = "Units index is unreadable";
          reason = info.why || "Run ./zn board to rebuild it.";
        } else if (info.status === "unavailable") {
          title = "Units index is unavailable";
          reason = info.why || "Run ./zn board or ./zn app.";
        } else if (info.status === "absent") {
          title = "Units index is absent";
          reason = info.why || "Run ./zn board or ./zn app.";
        } else {
          title = "Units index is " + info.status;
          reason = info.why || info.err || "Run ./zn board or ./zn app.";
        }
      } else {
        if (info.status === "error") {
          title = "Themes facts error; showing units and approvals directly";
          reason = info.err || info.why || "Could not load /api/themes.";
        } else if (info.status === "unreadable") {
          title = "Themes facts unreadable; showing units and approvals directly";
          reason = info.why || "Run ./zn board to rebuild them.";
        } else if (info.status === "unavailable") {
          title = "Themes facts unavailable; showing units and approvals directly";
          reason = info.why;
        } else if (info.status === "absent") {
          title = "Themes facts are absent; showing units and approvals directly";
          reason = info.why;
        } else {
          title = "Themes facts " + info.status + "; showing units and approvals directly";
          reason = info.why || info.err;
        }
      }
      const retryAct = isUnits ? "refresh-units" : "refresh-themes";
      const retryKey = isUnits ? "gv-retry-units" : "gv-retry-themes";
      const msg = esc(title) + (reason ? ": " + esc(reason) : ".");
      return '<div class="lv-err gv-banner gv-banner-terminal" data-banner-source="' + kind + '" data-banner-state="' + esc(info.status) + '" data-banner-kind="terminal" role="status">' +
        '<span class="gv-banner-msg">' + msg + "</span>" +
        '<button type="button" class="btn sm ghost gv-banner-retry" data-gv-act="' + retryAct + '" data-k="' + retryKey + '">Retry</button>' +
        "</div>";
    }

    function renderBanners(model) {
      const banners = [];
      const uBan = renderSourceBanner("units", model);
      if (uBan) banners.push(uBan);
      const tBan = renderSourceBanner("themes", model);
      if (tBan) banners.push(tBan);
      return banners.length ? '<div class="gv-banners">' + banners.join("") + "</div>" : "";
    }

    function renderShell(model, opts) {
      opts = opts || {};
      const freshBanners = renderBanners(model);
      const actions = opts.actions || buildActions(model, opts.apFacts || null);
      const actionsOpen = opts.actionsOpen !== false;
      const linesMode = opts.linesMode === "bus" ? "bus" : "hover";
      return '<div class="gv-shell" data-actions-open="' + (actionsOpen ? "true" : "false") + '">' +
        renderActionsDrawer(actions, { open: actionsOpen, filter: opts.actionFilter, owner: opts.owner, hoverAction: opts.hoverAction }) +
        '<div class="gv-main">' +
          freshBanners +
          renderRiver(model, Object.assign({}, opts, { actions, actionsOpen, linesMode })) +
        "</div>" +
        renderOutbox(model, opts) +
        '<svg class="gp-overlay-svg" id="gp-overlay-svg" data-lines-mode="' + linesMode + '" aria-hidden="true"></svg>' +
        renderSidepane(model, Object.assign({}, opts, { open: !!opts.sidepaneOpen })) +
        '<aside class="gv-stats-pane" data-open="' + (opts.statsOpen ? "true" : "false") + '" aria-label="On-Screen Stats Pane">' +
          '<header class="gv-pane-h"><h2>On-Screen Stats</h2><button type="button" class="btn ghost sm" data-gv-act="toggle-stats" data-k="gv-stats-close">Close</button></header>' +
          '<div data-region="stats-talk">' + (opts.statsTalkHtml || talkBar("stat:opened/all/month", talkOptsFor("stat:opened/all/month", opts, false))) + "</div>" +
          '<div data-slot="plan.stats"></div>' +
        "</aside>" +
        '<aside class="gv-drawer" data-drawer="setup" data-open="' + (opts.setupOpen ? "true" : "false") + '" aria-label="Setup">' +
          '<header class="gv-pane-h"><h2>Setup</h2><button type="button" class="btn ghost sm" data-gv-act="close-setup" data-k="gv-su-close">Close</button></header>' +
          '<div data-region="setup-body">' + (opts.setupHtml || "") + "</div>" +
        "</aside>" +
        '<aside class="gv-drawer" data-drawer="coverage" data-open="' + (opts.coverageOpen ? "true" : "false") + '" aria-label="Coverage">' +
          '<header class="gv-pane-h"><h2>Coverage</h2><button type="button" class="btn ghost sm" data-gv-act="close-coverage" data-k="gv-cov-close">Close</button></header>' +
          '<div data-region="coverage-body">' + (opts.coverageHtml || "") + "</div>" +
        "</aside>" +
      "</div>";
    }

    const plan = { PRESETS: GV_PRESETS, TIERS: GV_TIERS, RUNGS: GV_RUNGS, PLACEMENTS: GV_PLACEMENTS, PLACEMENT_LABEL: GV_PLACEMENT_LABEL, AXIS_STATE: GV_AXIS_STATE, RISKS: GV_RISKS, CFD_LAYERS: GV_CFD_LAYERS, isActiveSourceState, isUnitsOk, isThemesOk, deadlineStatus, unitDecisionsSummary, buildWalkthroughSteps, walkthroughQueue, buildCfdSeries, estimatePhaseHours, projectBadge, timelineWindow, effectiveDeps, classifyState, classifyTier, classifyRung, buildModel, buildActions, corner45Path, renderActionsDrawer, buildTribDetail, reverseUnblocks, renderBanners, renderShell, renderTopFilters, renderRiver, renderOutbox, renderSidepane };

    const detail = { view: detailView, KINDS: DETAIL_KINDS };
    const links = { ctx: linkCtx, idsLine, ageWords };
    const approvals = { view: approvalsView, list: listView, chain, days, flat, scoped, position, keyAction, approveCmd, sendBackCmd, sendBackBlock, STAGES };
    const setup = { view: setupView, warningsHtml: setupWarningsHtml, splitModelAndEffort, bindDisplayModel, checkWarnings: checkSetupWarnings };
    function coverage(a) {
      const rows = Array.isArray(a.surfaces) ? a.surfaces : [], live = new Set(a.live || []);
      const ctx = links.ctx({ units: a.units, approvals: a.approvals });
      const status = owner => {
        if (!owner) return "no ticket yet";
        if (ctx.status !== "ok") return ctx.status === "loading" ? "loading" : "the units index is " + ctx.status;
        if (ctx.waiting.has(owner)) return "waiting for your approval";
        const u = ctx.byId.get(owner);
        return u ? (own(STATE_WORDS, u.state) ? STATE_WORDS[u.state] : u.state) : "not in the units index";
      };
      const n = rows.filter(r => live.has(r.id)).length;
      const th = s => '<th scope="col">' + s + "</th>";
      return '<p class="tk-count">' + n + " of " + rows.length + ' surfaces are live</p><div class="tkw"><table class="tk"><thead><tr>' + th("Surface") + th("Where") + th("Owner") + th("Owner status") + th("State") + "</tr></thead><tbody>" +
        rows.map(r => { const on = live.has(r.id); return '<tr data-surface="' + esc(r.id) + '" data-state="' + (on ? "live" : "mock") + '"><td>' + esc(r.title) + " " + mono(r.id) + "</td><td>" + (r.route ? '<a class="tl-a" href="' + esc(r.route) + '">' + esc(r.where) + "</a>" : esc(r.where)) + '</td><td class="c-id">' + (r.owner ? '<a class="lk mono" href="#/ticket/' + esc(r.owner) + '">' + esc(r.owner) + "</a>" : "none") + "</td><td>" + esc(status(r.owner)) + "</td><td>" + (on ? "live" : "mock") + "</td></tr>"; }).join("") + "</tbody></table></div>" + noTicket(rows);
    }
    function noTicket(rows) {
      const none = rows.filter(r => !r.owner);
      return '<h2 id="cov-none">No ticket yet</h2>' + (none.length ? '<ul class="cov-none" aria-labelledby="cov-none">' + none.map(r => '<li data-no-ticket="' + esc(r.id) + '">' + esc(r.title) + " " + mono(r.id) + ": " + esc(r.where) + "</li>").join("") + "</ul>" : "<p>Every surface has a ticket.</p>");
    }
    /* f0446: pure Grand Plan slide-in Stats Explorer (zero web storage, zero raft measure/slice). */
    const ST_MEASURES = [
      "list_usd", "tokens_in", "tokens_out", "tokens_cached", "tokens_total",
      "ai_seconds", "wall_seconds", "gate_seconds",
      "lines_added", "lines_removed", "lines_changed",
      "tickets_feature", "tickets_chore", "tickets_defect",
      "review_rounds", "findings", "guesses", "send_backs", "gate_runs", "landings",
      "cache_hit_pct", "rework_pct", "cost_per_landed_line",
      "first_round_finding_share", "unchanged_guess_share",
      "idea_to_landed_seconds", "stage_seconds", "owner_wait_seconds", "worker_wait_seconds",
    ];
    const ST_DIVIDE = ["none", "hour", "day", "week", "month", "year", "ticket_feature", "ticket_chore", "ticket_defect", "ticket_all", "landed_line"];
    const ST_SLICES = ["time", "ticket_type", "risk", "tributary", "project", "stage", "model", "alias", "cli", "worker", "pass_kind", "skills_sha", "work_profile"];
    const ST_BUCKETS = ["hour", "day", "week", "month", "year"];
    const ST_RANGES = ["24h", "7d", "30d", "90d", "1y", "all", "week", "month", "quarter", "half", "year", "6mo", "12mo", "ytd", "2year", "3year", "custom"];
    const ST_RAFT_ERR = "rafts are neither a measure nor a slice (2026-11-21 ruling)";
    const stIsRaft = s => String(s || "").toLowerCase().includes("raft");
    const stPct = (a, b) => (b > 0 ? (100 * a) / b : null);
    const stFmt = (v, unit) => {
      if (v == null || !isFinite(v)) return "n/a";
      if (unit === "USD (list price)") return "$" + v.toFixed(2) + " (list price)";
      if (unit === "USD/line (list price)") return "$" + v.toFixed(4) + "/line (list price)";
      if (unit === "percent") return v.toFixed(1) + "%";
      if (unit === "seconds") return v.toFixed(1) + " s";
      return Number.isInteger(v) ? String(v) : v.toFixed(2);
    };
    const stUnit = m => {
      if (m === "list_usd") return "USD (list price)";
      if (m === "cost_per_landed_line") return "USD/line (list price)";
      if (m === "cache_hit_pct" || m === "rework_pct" || m === "first_round_finding_share" || m === "unchanged_guess_share") return "percent";
      if (m.endsWith("_seconds")) return "seconds";
      if (m.startsWith("tokens_")) return "tokens";
      if (m.startsWith("lines_")) return "lines";
      return "count";
    };
    const stRangeStart = (nowSec, r) => {
      if (!r || r === "all" || r === "custom") return 0;
      const d = new Date((nowSec > 0 ? nowSec : Math.floor(Date.now() / 1000)) * 1000);
      if (r === "24h") return (d.getTime() - 86400000) / 1000;
      if (r === "7d") return (d.getTime() - 7 * 86400000) / 1000;
      if (r === "30d") return (d.getTime() - 30 * 86400000) / 1000;
      if (r === "90d") return (d.getTime() - 90 * 86400000) / 1000;
      if (r === "week") {
        const wd = d.getUTCDay() || 7;
        return Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() - (wd - 1)) / 1000;
      }
      if (r === "month") return Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), 1) / 1000;
      if (r === "quarter") return Date.UTC(d.getUTCFullYear(), Math.floor(d.getUTCMonth() / 3) * 3, 1) / 1000;
      if (r === "half") return Date.UTC(d.getUTCFullYear(), d.getUTCMonth() >= 6 ? 6 : 0, 1) / 1000;
      if (r === "year" || r === "ytd") return Date.UTC(d.getUTCFullYear(), 0, 1) / 1000;
      const mo = r === "6mo" ? 6 : r === "2year" ? 24 : r === "3year" ? 36 : 12;
      return Date.UTC(d.getUTCFullYear(), d.getUTCMonth() - mo, d.getUTCDate()) / 1000;
    };
    const stBucket = (s, b) => {
      const ep = s.epoch || (s.when ? Date.parse(s.when.replace(" ", "T") + "Z") / 1000 : 0);
      if (!ep || !isFinite(ep)) return "unknown";
      const iso = new Date(ep * 1000).toISOString();
      if (b === "hour") return iso.slice(0, 13) + ":00";
      if (b === "month") return iso.slice(0, 7);
      if (b === "year") return iso.slice(0, 4);
      if (b === "week") {
        const dt = new Date(ep * 1000);
        const day = dt.getUTCDay() || 7;
        dt.setUTCDate(dt.getUTCDate() + 4 - day);
        const yr = dt.getUTCFullYear();
        const wk = Math.ceil((((dt - Date.UTC(yr, 0, 1)) / 86400000) + 1) / 7);
        return yr + "-W" + String(wk).padStart(2, "0");
      }
      return iso.slice(0, 10);
    };
    const stKey = (s, sl, b) => {
      if (sl === "time") return stBucket(s, b);
      if (sl === "pass_kind") return s.rework_kind || "first-pass";
      if (sl === "work_profile") return s.work_profile || "none";
      return String(s[sl] || "none");
    };
    const ST_ADDITIVE = new Set([
      "list_usd", "tokens_in", "tokens_out", "tokens_cached", "tokens_total",
      "ai_seconds", "wall_seconds", "gate_seconds",
      "lines_added", "lines_removed", "lines_changed",
      "review_rounds", "findings", "guesses", "send_backs", "gate_runs", "landings",
    ]);
    const stDiv = (num, den) => (den > 0 && isFinite(num / den) ? num / den : null);
    const stTimeUnits = (acc, unit) => {
      if (!acc.hasEp) return 0;
      const span = acc.maxEp - acc.minEp;
      if (span < 1) return 1;
      const sec = unit === "hour" ? 3600 : unit === "day" ? 86400 : unit === "week" ? 7 * 86400 : unit === "month" ? 30 * 86400 : 365 * 86400;
      return Math.max(1, span / sec);
    };
    const stDenom = (acc, divideBy) => {
      if (!divideBy || divideBy === "none") return 1;
      if (divideBy === "hour" || divideBy === "day" || divideBy === "week" || divideBy === "month" || divideBy === "year") return stTimeUnits(acc, divideBy);
      if (divideBy === "ticket_feature") return acc.feat.size;
      if (divideBy === "ticket_chore") return acc.chore.size;
      if (divideBy === "ticket_defect") return acc.defect.size;
      if (divideBy === "ticket_all") return acc.all.size;
      if (divideBy === "landed_line") return acc.ll;
      return 1;
    };
    const stQuality = tickets => {
      let fTot = 0, fR1 = 0, gTot = 0, gUn = 0, oWait = 0, wWait = 0, itlSum = 0, itlN = 0, stageSum = 0;
      for (const tk of tickets) {
        if (!tk) continue;
        fTot += Number(tk.findings_total || 0);
        fR1 += Number(tk.findings_round1 || 0);
        gTot += Number(tk.guesses_total || 0);
        gUn += Number(tk.guesses_unchanged || 0);
        oWait += Number(tk.owner_wait_seconds || 0);
        wWait += Number(tk.worker_wait_seconds || 0);
        if (tk.idea_to_landed_seconds != null) { itlSum += Number(tk.idea_to_landed_seconds); itlN++; }
        if (tk.stage_seconds && typeof tk.stage_seconds === "object") {
          for (const k of Object.keys(tk.stage_seconds)) stageSum += Number(tk.stage_seconds[k] || 0);
        }
      }
      return {
        itlMean: itlN ? itlSum / itlN : null,
        ownerWait: oWait,
        workerWait: wWait,
        firstRoundShare: stPct(fR1, fTot),
        unchangedGuessShare: stPct(gUn, gTot),
        stageSum,
      };
    };
    const stAccVal = (a, measure, divideBy, qual) => {
      const den = stDenom(a, divideBy);
      if (measure === "tickets_feature") return stDiv(a.feat.size, den);
      if (measure === "tickets_chore") return stDiv(a.chore.size, den);
      if (measure === "tickets_defect") return stDiv(a.defect.size, den);
      if (measure === "cache_hit_pct") return stPct(a.tc, a.tin + a.tc);
      if (measure === "rework_pct") return stPct(a.rf + a.sb + a.df, a.fp + a.rf + a.sb + a.df);
      if (measure === "cost_per_landed_line") return a.lusdn && a.ll ? stDiv(a.lusd, a.ll) : null;
      if (measure === "first_round_finding_share") return qual.firstRoundShare;
      if (measure === "unchanged_guess_share") return qual.unchangedGuessShare;
      if (measure === "idea_to_landed_seconds") return qual.itlMean;
      if (measure === "owner_wait_seconds") return qual.ownerWait;
      if (measure === "worker_wait_seconds") return qual.workerWait;
      if (measure === "stage_seconds") return stDiv(qual.stageSum, den);
      if (measure === "list_usd") return a.usdn ? stDiv(a.raw, den) : null;
      return stDiv(a.raw, den);
    };
    const stNewAcc = key => ({ key, fp: 0, rf: 0, sb: 0, df: 0, raw: 0, tin: 0, tc: 0, usd: 0, usdn: 0, lusd: 0, lusdn: 0, ll: 0, hasEp: false, minEp: 0, maxEp: 0, feat: new Set(), chore: new Set(), defect: new Set(), all: new Set() });
    const stVal = (s, m) => {
      if (m === "list_usd") return s.list_usd == null ? null : Number(s.list_usd);
      if (m === "lines_changed") return Number(s.lines_changed != null ? s.lines_changed : (s.lines_added || 0) + (s.lines_removed || 0));
      if (m === "tokens_total") return Number(s.tokens_total != null ? s.tokens_total : (s.tokens_in || 0) + (s.tokens_out || 0) + (s.tokens_cached || 0));
      if (!ST_ADDITIVE.has(m)) return null;
      return Number(s[m] || 0);
    };
    function stQuery(facts, q) {
      const qr = Object.assign({ measure: "tokens_total", divide_by: "none", slice: "stage", time_bucket: "day", range: "all" }, q || {});
      if (stIsRaft(qr.measure) || stIsRaft(qr.slice) || stIsRaft(qr.divide_by)) return { error: ST_RAFT_ERR };
      if (!ST_MEASURES.includes(qr.measure)) return { error: "unknown measure: " + qr.measure };
      if (!ST_SLICES.includes(qr.slice)) return { error: "unknown slice: " + qr.slice };
      if (!ST_DIVIDE.includes(qr.divide_by)) return { error: "unknown divide_by: " + qr.divide_by };
      const allSteps = (facts && Array.isArray(facts.steps)) ? facts.steps : [];
      const allTickets = (facts && Array.isArray(facts.tickets)) ? facts.tickets : [];
      const idSet = Array.isArray(qr.ticket_ids) && qr.ticket_ids.length ? new Set(qr.ticket_ids.filter(id => !String(id).startsWith("R"))) : null;
      const minEp = qr.from ? Date.parse(qr.from) / 1000 : stRangeStart((facts && facts.at) || 0, qr.range);
      const maxEp = qr.to ? Date.parse(qr.to + "T23:59:59Z") / 1000 : 0;
      const ticketById = new Map();
      const filteredTickets = [];
      for (const tk of allTickets) {
        if (!tk || String(tk.ticket_id || "").startsWith("R") || tk.ticket_type === "raft") continue;
        if (idSet && !idSet.has(tk.ticket_id)) continue;
        ticketById.set(tk.ticket_id, tk);
        filteredTickets.push(tk);
      }
      const byKey = new Map();
      const tot = stNewAcc("all");
      for (const s of allSteps) {
        if (!s || String(s.ticket_id || "").startsWith("R") || s.ticket_type === "raft") continue;
        if (idSet && !idSet.has(s.ticket_id)) continue;
        const ep = s.epoch || (s.when ? Date.parse(s.when.replace(" ", "T") + "Z") / 1000 : 0);
        if (minEp > 0 && (!ep || ep < minEp)) continue;
        if (maxEp > 0 && (!ep || ep > maxEp)) continue;
        const k = stKey(s, qr.slice, qr.time_bucket);
        if (!byKey.has(k)) byKey.set(k, stNewAcc(k));
        const acc = byKey.get(k);
        for (const t of [tot, acc]) {
          if (ep > 0) {
            if (!t.hasEp || ep < t.minEp) t.minEp = ep;
            if (!t.hasEp || ep > t.maxEp) t.maxEp = ep;
            t.hasEp = true;
          }
          if (s.ticket_id) {
            t.all.add(s.ticket_id);
            if (s.ticket_type === "feature") t.feat.add(s.ticket_id);
            else if (s.ticket_type === "chore") t.chore.add(s.ticket_id);
            else if (s.ticket_type === "defect") t.defect.add(s.ticket_id);
          }
          t.tin += Number(s.tokens_in || 0);
          t.tc += Number(s.tokens_cached || 0);
          if (s.list_usd != null) {
            t.usd += Number(s.list_usd);
            t.usdn++;
            if (s.landed) { t.lusd += Number(s.list_usd); t.lusdn++; }
          }
          if (s.landed) t.ll += Number(s.lines_changed != null ? s.lines_changed : (s.lines_added || 0) + (s.lines_removed || 0));
          let v = stVal(s, qr.measure);
          if (v == null && !ST_ADDITIVE.has(qr.measure)) {
            const fallback = Number(s.tokens_total != null ? s.tokens_total : (s.tokens_in || 0) + (s.tokens_out || 0) + (s.tokens_cached || 0)) || Number(s.ai_seconds || 0);
            if (fallback > 0) v = fallback;
          }
          if (v != null && isFinite(v)) {
            t.raw += v;
            const rk = s.rework_kind || "first-pass";
            if (rk === "review-finding") t.rf += v;
            else if (rk === "send-back") t.sb += v;
            else if (rk === "defect") t.df += v;
            else t.fp += v;
          }
        }
      }
      const qual = stQuality(filteredTickets);
      const rows = Array.from(byKey.values()).sort((a, b) => a.key.localeCompare(b.key)).map(a => {
        const sTickets = [];
        for (const id of a.all) { const tk = ticketById.get(id); if (tk) sTickets.push(tk); }
        const sQual = stQuality(sTickets);
        return {
          key: a.key,
          value: stAccVal(a, qr.measure, qr.divide_by, sQual),
          first_pass: a.fp,
          rework: { review_finding: a.rf, send_back: a.sb, defect: a.df, total: a.rf + a.sb + a.df },
          rework_pct: stPct(a.rf + a.sb + a.df, a.fp + a.rf + a.sb + a.df),
          cache_hit_pct: stPct(a.tc, a.tin + a.tc),
        };
      });
      const rwTot = tot.rf + tot.sb + tot.df;
      return {
        measure: qr.measure, divide_by: qr.divide_by, slice: qr.slice, time_bucket: qr.time_bucket, range: qr.range,
        unit: stUnit(qr.measure),
        list_price_label: (qr.measure === "list_usd" || qr.measure === "cost_per_landed_line") ? "list price" : "",
        total: stAccVal(tot, qr.measure, qr.divide_by, qual),
        first_pass: tot.fp,
        rework: { review_finding: tot.rf, send_back: tot.sb, defect: tot.df, total: rwTot },
        rework_pct: stPct(rwTot, tot.fp + rwTot),
        cache_hit_pct: stPct(tot.tc, tot.tin + tot.tc),
        cost_per_landed_line: (tot.lusdn && tot.ll) ? tot.lusd / tot.ll : null,
        idea_to_landed_mean_seconds: qual.itlMean,
        owner_wait_seconds: qual.ownerWait,
        worker_wait_seconds: qual.workerWait,
        first_round_finding_share: qual.firstRoundShare,
        unchanged_guess_share: qual.unchangedGuessShare,
        rows,
      };
    }
    function stChartSvg(res) {
      const rows = (res && res.rows) || [];
      if (!rows.length) return '<svg role="img" data-chart="empty" width="320" height="44" viewBox="0 0 320 44"><text x="8" y="26" font-size="12" fill="currentColor">No steps in current scope</text></svg>';
      const maxV = Math.max(1, ...rows.map(r => (r.first_pass || 0) + (r.rework ? r.rework.total : 0)));
      const rowH = 26, w = 340, labelW = 110, barMax = 210, h = rows.length * rowH + 14;
      let bars = "";
      rows.forEach((r, i) => {
        const y = 8 + i * rowH;
        const fpW = Math.round(((r.first_pass || 0) / maxV) * barMax);
        const rfW = Math.round((((r.rework && r.rework.review_finding) || 0) / maxV) * barMax);
        const sbW = Math.round((((r.rework && r.rework.send_back) || 0) / maxV) * barMax);
        const dfW = Math.round((((r.rework && r.rework.defect) || 0) / maxV) * barMax);
        bars += '<text x="4" y="' + (y + 13) + '" font-size="11" fill="currentColor">' + esc(r.key.slice(0, 14)) + "</text>" +
          '<rect class="st-bar-fp" x="' + labelW + '" y="' + (y + 2) + '" width="' + fpW + '" height="14"/>' +
          '<rect class="st-bar-rf" x="' + (labelW + fpW) + '" y="' + (y + 2) + '" width="' + rfW + '" height="14"/>' +
          '<rect class="st-bar-sb" x="' + (labelW + fpW + rfW) + '" y="' + (y + 2) + '" width="' + sbW + '" height="14"/>' +
          '<rect class="st-bar-df" x="' + (labelW + fpW + rfW + sbW) + '" y="' + (y + 2) + '" width="' + dfW + '" height="14"/>';
      });
      return '<svg role="img" data-chart="' + esc(res.measure || "") + '" width="' + w + '" height="' + h + '" viewBox="0 0 ' + w + " " + h + '">' + bars + "</svg>";
    }
    function stView(args) {
      const a = args || {};
      const sc = a.scope || { key: "filtered:0", label: "Filtered view (0 units)", count: 0, done: 0, active: 0, blocked: 0, future: 0 };
      const q = Object.assign({ measure: "tokens_total", divide_by: "none", slice: "stage", time_bucket: "day", range: "all" }, a.query || {});
      if (Array.isArray(sc.ticketIds)) q.ticket_ids = sc.ticketIds;
      const facts = (a.resp && a.resp.facts) || null;
      const views = Array.isArray(a.views) ? a.views : ((a.resp && Array.isArray(a.resp.views)) ? a.resp.views : []);
      const res = stQuery(facts, q);
      const sel = (id, list, cur) => '<select id="' + esc(id) + '" class="st-sel">' + list.map(x => '<option value="' + esc(x) + '"' + (x === cur ? " selected" : "") + ">" + esc(x) + "</option>").join("") + "</select>";
      const kpis = res.error ? '<p class="st-err">' + esc(res.error) + "</p>" :
        '<div class="st-kpis">' +
          '<div class="st-kpi"><span class="muted">Total</span><strong>' + esc(stFmt(res.total, res.unit)) + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">Cache hit</span><strong>' + esc(stFmt(res.cache_hit_pct, "percent")) + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">Rework</span><strong>' + esc(stFmt(res.rework_pct, "percent")) + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">Cost / landed line (list price)</span><strong>' + esc(stFmt(res.cost_per_landed_line, "USD/line (list price)")) + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">Idea → Landed</span><strong>' + esc(stFmt(res.idea_to_landed_mean_seconds, "seconds")) + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">Owner / Worker wait</span><strong>' + esc(res.owner_wait_seconds.toFixed(0) + "s / " + res.worker_wait_seconds.toFixed(0) + "s") + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">1st-round findings</span><strong>' + esc(stFmt(res.first_round_finding_share, "percent")) + "</strong></div>" +
          '<div class="st-kpi"><span class="muted">Unchanged guesses</span><strong>' + esc(stFmt(res.unchanged_guess_share, "percent")) + "</strong></div>" +
        "</div>" +
        '<div class="st-rw"><span class="chip">First-pass: ' + esc(String(res.first_pass)) + '</span>' +
          '<span class="chip">Review findings: ' + esc(String(res.rework.review_finding)) + '</span>' +
          '<span class="chip">Send-backs: ' + esc(String(res.rework.send_back)) + '</span>' +
          '<span class="chip">Defects: ' + esc(String(res.rework.defect)) + '</span>' +
          '<span class="chip">Rework total: ' + esc(String(res.rework.total)) + "</span></div>";
      const vBar = '<div class="st-views">' +
        views.map(v => '<span class="st-vchip"><button type="button" class="btn ghost sm" data-st-load="' + esc(v.name) + '">' + esc(v.name) + '</button><button type="button" class="btn ghost sm" data-st-del="' + esc(v.name) + '" aria-label="Delete ' + esc(v.name) + '">×</button></span>').join("") +
        '<input id="st-view-name" type="text" placeholder="Save view name" value="' + esc(a.viewName || "") + '"/>' +
        '<button type="button" id="st-view-save" class="btn sm">Save view</button></div>';
      const note = a.err ? '<p class="st-err">' + esc(a.err) + "</p>" : (!a.resp || a.resp.state === "absent" ? '<p class="muted">' + esc((a.resp && a.resp.why) || "Stats: simulated") + "</p>" : "");
      const customDates = q.range === "custom" ? '<input id="st-from" type="date" aria-label="From date" value="' + esc(q.from || "") + '"/><input id="st-to" type="date" aria-label="To date" value="' + esc(q.to || "") + '"/>' : "";
      const sliceTable = res.error || !res.rows.length ? "" :
        '<div class="tkw"><table class="tk st-table"><thead><tr><th scope="col">Slice</th><th scope="col">Value</th><th scope="col">First-pass</th><th scope="col">Review finding</th><th scope="col">Send-back</th><th scope="col">Defect</th><th scope="col">Rework %</th><th scope="col">Cache hit %</th></tr></thead><tbody>' +
        res.rows.map(r => "<tr><td>" + esc(r.key) + "</td><td>" + esc(stFmt(r.value, res.unit)) + "</td><td>" + esc(String(r.first_pass)) + "</td><td>" + esc(String(r.rework.review_finding)) + "</td><td>" + esc(String(r.rework.send_back)) + "</td><td>" + esc(String(r.rework.defect)) + "</td><td>" + esc(stFmt(r.rework_pct, "percent")) + "</td><td>" + esc(stFmt(r.cache_hit_pct, "percent")) + "</td></tr>").join("") +
        "</tbody></table></div>";
      return '<div class="gv-sp-sec st-root" data-stats-scope="' + esc(sc.key || "filtered:0") + '">' +
        "<p><strong>" + esc(sc.label || "Filtered view") + "</strong></p>" +
        '<div class="gv-slot-row">' +
          '<span class="chip">Total: ' + esc(String(sc.count || 0)) + "</span>" +
          '<span class="chip c-ok">Done: ' + esc(String(sc.done || 0)) + "</span>" +
          '<span class="chip c-wait">Active: ' + esc(String(sc.active || 0)) + "</span>" +
          '<span class="chip c-normal">Blocked: ' + esc(String(sc.blocked || 0)) + "</span>" +
          '<span class="chip c-trib">Future: ' + esc(String(sc.future || 0)) + "</span></div>" +
        note +
        '<div class="st-ctrls">' + sel("st-measure", ST_MEASURES, q.measure) + sel("st-divide", ST_DIVIDE, q.divide_by) + sel("st-slice", ST_SLICES, q.slice) + (q.slice === "time" ? sel("st-bucket", ST_BUCKETS, q.time_bucket) : "") + sel("st-range", ST_RANGES, q.range) + customDates + "</div>" +
        vBar + kpis +
        '<div class="st-chart">' + (res.error ? "" : stChartSvg(res)) + "</div>" +
        sliceTable +
        "</div>";
    }
    const stats = { MEASURES: ST_MEASURES, DIVIDE_BY: ST_DIVIDE, SLICES: ST_SLICES, TIME_BUCKETS: ST_BUCKETS, RANGES: ST_RANGES, query: stQuery, chartSvg: stChartSvg, view: stView };

    /* f0872: pure five-view shell routing, badge count, keyboard navigation, and placeholder rendering */
    const SHELL_VIEWS = Object.freeze([
      Object.freeze({ id: "plan", label: "Grand Plan", hash: "#/plan", key: "1", chord: "p", hasBadge: false }),
      Object.freeze({ id: "inbox", label: "Inbox", hash: "#/inbox", key: "2", chord: "i", hasBadge: true }),
      Object.freeze({ id: "outbox", label: "Outbox", hash: "#/outbox", key: "3", chord: "o", hasBadge: true }),
      Object.freeze({ id: "stats", label: "Stats", hash: "#/stats", key: "4", chord: "s", hasBadge: false }),
      Object.freeze({ id: "reports", label: "Progress Report", hash: "#/reports", key: "5", chord: "r", hasBadge: false }),
    ]);
    const SHELL_SLOT_OWNERS = Object.freeze({ inbox: "f0873", outbox: "f0874", stats: "f0875", reports: "f0876" });
    function shellViewForRoute(route) {
      const v = route && typeof route.view === "string" ? route.view : "";
      return SHELL_VIEWS.some(x => x.id === v) ? v : "plan";
    }
    function shellInboxBadgeCount(apResp) {
      if (!apResp || apResp.state !== "ok" || !apResp.facts || typeof apResp.facts !== "object") return 0;
      const ids = new Set();
      const facts = apResp.facts;
      if (Array.isArray(facts.themes)) {
        for (const th of facts.themes) {
          if (!th || !Array.isArray(th.rafts)) continue;
          for (const rf of th.rafts) {
            if (!rf || !Array.isArray(rf.tickets)) continue;
            for (const tk of rf.tickets) {
              if (tk && typeof tk.id === "string" && tk.id.trim()) ids.add(tk.id.trim());
            }
          }
        }
      }
      if (Array.isArray(facts.questions)) {
        for (const q of facts.questions) {
          if (q && typeof q.id === "string" && q.id.trim()) ids.add(q.id.trim());
        }
      }
      return ids.size;
    }
    function shellIsEditableTarget(target) {
      if (!target || typeof target !== "object") return false;
      const tag = target.tagName ? String(target.tagName).toUpperCase() : "";
      if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
      if (target.isContentEditable === true) return true;
      if (typeof target.getAttribute === "function") {
        const ce = target.getAttribute("contenteditable");
        if (ce !== null && String(ce).toLowerCase() !== "false") return true;
      }
      if (typeof target.closest === "function") {
        const host = target.closest("[contenteditable]");
        if (host) {
          const ce = typeof host.getAttribute === "function" ? host.getAttribute("contenteditable") : "";
          if (String(ce || "").toLowerCase() !== "false") return true;
        }
      }
      return false;
    }
    function shellHandleKey(state, ev, nowMs) {
      const prev = state && typeof state.pendingGAt === "number" ? state.pendingGAt : 0;
      if (!ev || ev.ctrlKey || ev.metaKey || ev.altKey || shellIsEditableTarget(ev.target)) {
        return { state: { pendingGAt: prev }, navigateTo: null, consumed: false };
      }
      const key = typeof ev.key === "string" ? ev.key : "";
      const now = typeof nowMs === "number" && Number.isFinite(nowMs) ? nowMs : 0;
      if (prev > 0 && now - prev <= 1000) {
        const chordMatch = SHELL_VIEWS.find(v => v.chord === key);
        if (chordMatch) {
          return { state: { pendingGAt: 0 }, navigateTo: chordMatch.id, consumed: true };
        }
      }
      if (key === "g") {
        return { state: { pendingGAt: now }, navigateTo: null, consumed: true };
      }
      const digitMatch = SHELL_VIEWS.find(v => v.key === key);
      if (digitMatch) {
        return { state: { pendingGAt: 0 }, navigateTo: digitMatch.id, consumed: true };
      }
      return { state: { pendingGAt: 0 }, navigateTo: null, consumed: false };
    }
    function shellRenderNavHtml(activeView, inboxCount) {
      const active = shellViewForRoute({ view: activeView });
      const count = typeof inboxCount === "number" && Number.isFinite(inboxCount) && inboxCount > 0 ? Math.floor(inboxCount) : 0;
      return '<nav class="shell-nav" aria-label="Primary views">' + SHELL_VIEWS.map(v => {
        const on = v.id === active;
        let badge = "";
        if (v.id === "inbox") {
          badge = ' <span class="shell-badge" data-shell-badge="inbox"' + (count > 0 ? "" : " hidden") + ">" + (count > 0 ? esc(String(count)) : "") + "</span>";
        } else if (v.id === "outbox") {
          badge = ' <span class="shell-badge" data-shell-badge="outbox" hidden></span>';
        }
        return '<a class="shell-tab" href="' + v.hash + '" data-shell-view="' + v.id + '" data-active="' + (on ? "true" : "false") + '"' + (on ? ' aria-current="page"' : "") + ">" + esc(v.label) + badge + "</a>";
      }).join("") + "</nav>";
    }
    function shellRenderSlotPlaceholder(viewId) {
      const desc = SHELL_VIEWS.find(v => v.id === viewId);
      const title = desc ? desc.label : String(viewId || "");
      const owner = SHELL_SLOT_OWNERS[viewId] || "";
      return '<div class="shell-slot-placeholder"><h2>' + esc(title) + '</h2><p class="muted">' + esc(title) + " view is not mounted yet" + (owner ? " (" + esc(owner) + ")" : "") + ".</p></div>";
    }
    const shell = {
      VIEWS: SHELL_VIEWS,
      viewForRoute: shellViewForRoute,
      inboxBadgeCount: shellInboxBadgeCount,
      isEditableTarget: shellIsEditableTarget,
      handleKey: shellHandleKey,
      renderNavHtml: shellRenderNavHtml,
      renderSlotPlaceholder: shellRenderSlotPlaceholder,
    };

    return { card, claims, header, body, badge, empty, UNREACHABLE, approvals, themes, detail, links, md, copyFail, waitingItems, setup, coverage, plan, talk, stats, shell };
  }

  /* f0588: the colour pairs of the Approvals list, as data: the css is made from them and a test checks each pair in both themes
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

  /* f0630: the colour pairs of the Grand Plan, as data: GV_CSS is generated from them with zero literal colours, zero purple names, and zero opacity/filter dimming. */
  const GV_RULES = [
    { sel: ".gv-node", color: "--text", bg: "--surface", min: 4.5, css: "border:1px solid var(--line-ui);border-radius:10px", mark: "border and text" },
    { sel: ".gv-tl-prominent", color: "--text", bg: "--tint", min: 4.5, css: "border:2px solid var(--accent)", mark: "thick accent border" },
    { sel: ".gv-outbox-block", color: "--defect", bg: "--risky-bg", min: 4.5, css: "border:1px solid var(--defect)", mark: "Blocking heading" },
    { sel: ".gv-outbox-opp", color: "--ok", bg: "--ok-bg", min: 4.5, css: "border:1px solid var(--ok)", mark: "Opportunistic heading" },
    { sel: ".gv-edge", color: "--edge-down", bg: "--surface", min: 3, prop: "stroke", css: "fill:none;stroke-width:2", mark: "arrowhead" },
    { sel: ".gv-edge-up", color: "--edge-up", bg: "--surface", min: 3, prop: "stroke", css: "fill:none;stroke-width:2;stroke-dasharray:5 3", mark: "dashed arrowhead" },
    { sel: ".gv-edge-down", color: "--edge-down", bg: "--surface", min: 3, prop: "stroke", css: "fill:none;stroke-width:2", mark: "arrowhead" },
    { sel: ".gv-proj-0", color: "--proj-0", bg: "--proj-0-bg", min: 4.5, css: "border:1px solid currentColor", mark: "diamond symbol" },
    { sel: ".gv-proj-1", color: "--proj-1", bg: "--proj-1-bg", min: 4.5, css: "border:1px solid currentColor", mark: "triangle symbol" },
    { sel: ".gv-proj-2", color: "--proj-2", bg: "--proj-2-bg", min: 4.5, css: "border:1px solid currentColor", mark: "circle symbol" },
    { sel: ".gv-proj-3", color: "--proj-3", bg: "--proj-3-bg", min: 4.5, css: "border:1px solid currentColor", mark: "square symbol" },
    { sel: ".gv-proj-4", color: "--proj-4", bg: "--proj-4-bg", min: 4.5, css: "border:1px solid currentColor", mark: "star symbol" },
    { sel: ".gv-proj-5", color: "--proj-5", bg: "--proj-5-bg", min: 4.5, css: "border:1px solid currentColor", mark: "hexagon symbol" },
    { sel: ".gp-actions-drawer", color: "--text", bg: "--surface", min: 4.5, css: "border:1px solid var(--line)", mark: "left drawer border and text" },
    { sel: ".gp-act-badge", color: "--risky", bg: "--risky-bg", min: 4.5, css: "border:1px solid var(--risky)", mark: "pending actions count" },
    { sel: ".gp-trib-act-badge", color: "--risky", bg: "--risky-bg", min: 4.5, css: "border:1px solid var(--risky)", mark: "tributary pending action badge" },
    { sel: ".gp-act-kind-approval", color: "--risky", bg: "--risky-bg", min: 4.5, css: "border:1px solid var(--risky)", mark: "approval pill" },
    { sel: ".gp-act-kind-question", color: "--back", bg: "--back-bg", min: 4.5, css: "border:1px solid var(--back)", mark: "question pill" },
    { sel: ".gp-act-kind-landing", color: "--land", bg: "--land-bg", min: 4.5, css: "border:1px solid var(--land)", mark: "landing pill" },
    { sel: ".gp-act-kind-staged", color: "--ok", bg: "--ok-bg", min: 4.5, css: "border:1px solid var(--ok)", mark: "staged ready pill" },
    { sel: ".gp-ov-line", color: "--accent", bg: "--surface", min: 3, prop: "stroke", css: "fill:none;stroke-width:2", mark: "hover/bus connector line" },
    { sel: ".gv-banner-loading", color: "--land", bg: "--land-bg", min: 4.5, css: "border:1px solid var(--land);border-radius:12px", mark: "spinner, progress bar, and live phase text" },
    { sel: ".gv-banner-bar", color: "--land", bg: "--surface", min: 3, prop: "border-color", css: "border-width:1px;border-style:solid;border-radius:999px;overflow:hidden", mark: "progress bar track" },
    { sel: ".gv-banner-bar>i", color: "--land", bg: "--surface", min: 3, prop: "background", css: "display:block;height:100%", mark: "progress bar fill" },
    { sel: ".gv-banner-spin", color: "--land", bg: "--land-bg", min: 3, prop: "border-top-color", css: "border-right-color:var(--line);border-bottom-color:var(--line);border-left-color:var(--line);border-style:solid;border-width:2px;border-radius:50%", mark: "animated loading spinner" },
  ];
  const GV_CSS = GV_RULES.map(r => r.sel + "{" + (r.prop ? r.prop + ":var(" + r.color + ");" : "color:var(" + r.color + ");background:var(" + r.bg + ");") + r.css + "}").join("");

  /* f0482: owner control surface colour pairs (gold-e tokens, WCAG 2.1 AA in light and dark, zero purple). */
  const OWNER_RULES = [
    { sel: ".ruling-bar", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
    { sel: ".ruling-bar", kind: "text", fg: "var(--text)", bg: "var(--surface)" },
    { sel: ".option-card", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
    { sel: ".option-card", kind: "text", fg: "var(--text)", bg: "var(--surface)" },
    { sel: ".option-card .opt-desc", kind: "text", fg: "var(--text-2)", bg: "var(--surface)" },
    { sel: ".option-card .opt-desc", kind: "text", fg: "var(--text-2)", bg: "var(--tint)" },
    { sel: ".option-card .opt-detail", kind: "text", fg: "var(--text-2)", bg: "var(--surface)" },
    { sel: ".option-card .opt-detail", kind: "text", fg: "var(--text-2)", bg: "var(--tint)" },
    { sel: ".option-card .opt-detail", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
    { sel: ".option-card code", kind: "text", fg: "var(--text)", bg: "var(--surface-2)" },
    { sel: ".q-card", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
    { sel: ".q-card", kind: "text", fg: "var(--text)", bg: "var(--surface)" },
    { sel: ".owner-btn", kind: "text", fg: "var(--on-accent)", bg: "var(--accent-strong)" },
    { sel: ".exp-card", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
    { sel: ".exp-card", kind: "text", fg: "var(--text)", bg: "var(--surface)" },
    { sel: ".exp-diagram", kind: "border", fg: "var(--line-ui)", bg: "var(--surface-2)" },
    { sel: ".exp-diagram", kind: "text", fg: "var(--text)", bg: "var(--surface-2)" },
    { sel: ".exp-choice", kind: "border", fg: "var(--line-ui)", bg: "var(--surface-2)" },
    { sel: ".exp-choice", kind: "text", fg: "var(--text)", bg: "var(--surface-2)" },
    { sel: ".staged-banner", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
    { sel: ".staged-banner", kind: "text", fg: "var(--text)", bg: "var(--surface)" },
    { sel: ".staged-banner.is-ready", kind: "border", fg: "var(--ok)", bg: "var(--ok-bg)" },
    { sel: ".staged-banner.is-ready", kind: "text", fg: "var(--ok)", bg: "var(--ok-bg)" },
    { sel: ".staged-banner.is-stale", kind: "border", fg: "var(--back)", bg: "var(--back-bg)" },
    { sel: ".staged-banner.is-stale", kind: "text", fg: "var(--back)", bg: "var(--back-bg)" },
    { sel: ".gv-idea-st-queued", kind: "text", fg: "var(--land)", bg: "var(--land-bg)" },
    { sel: ".gv-idea-st-queued", kind: "border", fg: "var(--land)", bg: "var(--surface)" },
    { sel: ".gv-idea-st-unchallenged", kind: "text", fg: "var(--normal)", bg: "var(--normal-bg)" },
    { sel: ".gv-idea-st-unchallenged", kind: "border", fg: "var(--normal)", bg: "var(--surface)" },
    { sel: ".gv-idea-st-needs-ruling", kind: "text", fg: "var(--back)", bg: "var(--back-bg)" },
    { sel: ".gv-idea-st-needs-ruling", kind: "border", fg: "var(--back)", bg: "var(--surface)" },
    { sel: ".gv-idea-st-challenged", kind: "text", fg: "var(--ok)", bg: "var(--ok-bg)" },
    { sel: ".gv-idea-st-challenged", kind: "border", fg: "var(--ok)", bg: "var(--surface)" },
    { sel: ".gv-idea-worker", kind: "text", fg: "var(--easy)", bg: "var(--easy-bg)" },
    { sel: ".gv-idea-worker", kind: "border", fg: "var(--easy)", bg: "var(--surface)" },
    { sel: ".gv-idea-edit-box", kind: "text", fg: "var(--text)", bg: "var(--surface)" },
    { sel: ".gv-idea-edit-box", kind: "border", fg: "var(--line-ui)", bg: "var(--surface)" },
  ];
  const OWNER_CSS =
    ".ruling-bar{display:flex;flex-wrap:wrap;gap:6px;align-items:center;padding:8px;border:1px solid var(--line-ui);border-radius:10px;background:var(--surface);color:var(--text)}" +
    ".option-card{display:flex;flex-direction:column;gap:2px;width:100%;text-align:left;padding:8px 10px;border:1px solid var(--line-ui);border-radius:8px;background:var(--surface);color:var(--text);cursor:pointer;font:inherit}" +
    ".option-card[aria-pressed='true']{border:2px solid var(--accent);background:var(--tint)}" +
    ".option-card .opt-desc,.option-card .opt-detail{font-size:12.5px;color:var(--text-2);line-height:1.4}" +
    ".option-card .opt-detail{margin-top:2px;padding-left:8px;border-left:2px solid var(--line-ui)}" +
    ".option-card code{font-family:var(--mono);font-size:.92em;padding:0 3px;border-radius:4px;background:var(--surface-2);color:var(--text)}" +
    ".q-card{display:grid;gap:8px;padding:10px;border:1px solid var(--line-ui);border-radius:10px;background:var(--surface);color:var(--text)}" +
    ".owner-btn{background:var(--accent-strong);color:var(--on-accent);border:1px solid var(--accent-strong);border-radius:8px;padding:5px 10px;font:inherit;font-size:12.5px;font-weight:700;cursor:pointer}" +
    ".owner-err{border:1px solid var(--back);background:var(--back-bg);color:var(--back);border-radius:8px;padding:6px 8px;font-size:12.5px;font-weight:600}" +
    ".owner-ok{border:1px solid var(--ok);background:var(--ok-bg);color:var(--ok);border-radius:8px;padding:6px 8px;font-size:12.5px;font-weight:600}" +
    ".owner-sp{display:grid;gap:8px;margin-top:8px;padding-top:8px;border-top:1px solid var(--line)}" +
    ".owner-idea-form,.owner-rework-form,.gv-idea-edit-box{display:grid;gap:8px}" +
    ".gv-idea-edit-box{padding:10px;border:1px solid var(--line-ui);border-radius:10px;background:var(--surface);color:var(--text)}" +
    ".gv-idea-st-queued{color:var(--land);background:var(--land-bg);border:1px solid var(--land)}" +
    ".gv-idea-st-unchallenged{color:var(--normal);background:var(--normal-bg);border:1px solid var(--normal)}" +
    ".gv-idea-st-needs-ruling{color:var(--back);background:var(--back-bg);border:1px solid var(--back)}" +
    ".gv-idea-st-challenged{color:var(--ok);background:var(--ok-bg);border:1px solid var(--ok)}" +
    ".gv-idea-worker{display:inline-flex;align-items:center;gap:4px;border-radius:999px;padding:1px 7px;font-size:11px;font-weight:700;color:var(--easy);background:var(--easy-bg);border:1px solid var(--easy)}" +
    ".owner-idea-form textarea,.owner-idea-form input,.owner-idea-form select,.owner-rework-form textarea,.owner-rework-form select,.gv-idea-edit-box textarea,.gv-idea-edit-box input,.gv-idea-edit-box select,.q-card textarea{font:inherit;color:var(--text);background:var(--surface);border:1px solid var(--line-ui);border-radius:8px;padding:6px 8px}" +
    ".exp-card{display:grid;gap:8px;padding:10px;border:1px solid var(--line-ui);border-radius:10px;background:var(--surface);color:var(--text)}" +
    ".exp-card h4{margin:0;font-size:12.5px;color:var(--text)}" +
    ".exp-diagrams{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:8px}" +
    ".exp-diagram{border:1px solid var(--line-ui);border-radius:8px;background:var(--surface-2);color:var(--text);padding:6px;overflow-x:auto}" +
    ".exp-diagram svg{display:block;max-width:100%;height:auto}" +
    ".exp-changes,.exp-pros,.exp-cons{margin:4px 0 0;padding-left:18px;font-size:12.5px}" +
    ".exp-choice{border:1px solid var(--line-ui);border-radius:8px;background:var(--surface-2);color:var(--text);padding:8px;margin-top:6px}" +
    ".staged-banner{display:flex;flex-wrap:wrap;gap:6px;align-items:center;padding:8px 10px;border:1px solid var(--line-ui);border-radius:10px;background:var(--surface);color:var(--text);font-size:12.5px}" +
    ".staged-banner.is-ready{border-color:var(--ok);background:var(--ok-bg);color:var(--ok)}" +
    ".staged-banner.is-stale{border-color:var(--back);background:var(--back-bg);color:var(--back)}" +
    ".talk-bar{display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin-top:4px;font-size:12px}" +
    ".talk-compact{margin-top:2px;font-size:11px;gap:4px}" +
    ".talk-cmd{font-family:var(--mono);background:var(--surface-2);color:var(--text);border:1px solid var(--line);border-radius:6px;padding:1px 6px;overflow-wrap:anywhere}" +
    ".talk-pop{display:grid;gap:6px;width:100%;margin-top:4px;padding:8px;border:1px solid var(--line-ui);border-radius:8px;background:var(--surface);color:var(--text)}" +
    ".talk-note-in{width:100%;font:inherit;color:var(--text);background:var(--surface);border:1px solid var(--line-ui);border-radius:6px;padding:4px 8px}";

  /* f0562: strict inline SVG allowlist sanitizer mirroring Go's explainer.SanitizeSVG. */
  const SVG_NS = "http://www.w3.org/2000/svg";
  const XLINK_NS = "http://www.w3.org/1999/xlink";
  const SVG_MAX_BYTES = 65536;
  const SVG_TAGS = new Set([
    "svg", "g", "defs", "title", "desc", "rect", "circle", "ellipse", "line",
    "polyline", "polygon", "path", "text", "tspan", "marker", "linearGradient",
    "radialGradient", "stop", "clipPath", "pattern", "symbol", "use",
  ]);
  const SVG_ATTRS = new Set([
    "xmlns", "xmlns:xlink", "viewBox", "width", "height", "preserveAspectRatio",
    "id", "class", "role", "aria-label", "aria-hidden",
    "x", "y", "x1", "y1", "x2", "y2", "cx", "cy", "r", "rx", "ry",
    "d", "points", "transform", "fill", "fill-opacity", "fill-rule",
    "stroke", "stroke-width", "stroke-opacity", "stroke-dasharray", "stroke-dashoffset",
    "stroke-linecap", "stroke-linejoin", "opacity", "font-family", "font-size",
    "font-weight", "font-style", "text-anchor", "dominant-baseline", "dx", "dy",
    "letter-spacing", "marker-start", "marker-mid", "marker-end",
    "markerWidth", "markerHeight", "refX", "refY", "orient", "markerUnits",
    "offset", "stop-color", "stop-opacity", "gradientUnits", "gradientTransform",
    "clip-path", "clip-rule", "href", "xlink:href",
  ]);
  const SVG_FRAG_RE = /^#[A-Za-z_][A-Za-z0-9_-]*$/;
  const SVG_URL_CALL_RE = /url\s*\([^)]*\)/gi;
  const SVG_SAFE_URL_RE = /^url\(#[-A-Za-z0-9_]+\)$/;
  const SVG_BAD_SCHEME_RE = /(:\/\/|javascript:|vbscript:|data:)/i;
  function svgEsc(s) {
    return String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }
  function svgEscAttr(s) {
    return String(s)
      .replace(/&(?!amp;|lt;|gt;|quot;|apos;|#\d+;|#x[0-9a-fA-F]+;)/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }
  function sanitizeSvg(raw) {
    if (typeof raw !== "string") return "";
    const s = raw.trim();
    if (!s || s.length > SVG_MAX_BYTES) return "";
    if (s.includes("<!") || s.includes("<?")) return "";
    let i = 0;
    const n = s.length;
    const stack = [];
    let out = "";
    let sawRoot = false;
    let rootClosed = false;
    while (i < n) {
      const lt = s.indexOf("<", i);
      if (lt < 0) {
        const tail = s.slice(i);
        if (stack.length === 0) {
          if (tail.trim()) return "";
        } else {
          out += svgEsc(tail);
        }
        break;
      }
      if (lt > i) {
        const txt = s.slice(i, lt);
        if (stack.length === 0) {
          if (txt.trim()) return "";
        } else {
          out += txt;
        }
      }
      if (s[lt + 1] === "/") {
        const gt = s.indexOf(">", lt + 2);
        if (gt < 0) return "";
        const tag = s.slice(lt + 2, gt).trim();
        if (!stack.length || stack[stack.length - 1] !== tag) return "";
        stack.pop();
        out += "</" + tag + ">";
        if (stack.length === 0) rootClosed = true;
        i = gt + 1;
        continue;
      }
      let j = lt + 1;
      while (j < n && /[A-Za-z0-9_:-]/.test(s[j])) j++;
      const tag = s.slice(lt + 1, j);
      if (!tag || !SVG_TAGS.has(tag)) return "";
      if (stack.length === 0) {
        if (sawRoot || tag !== "svg") return "";
        sawRoot = true;
      }
      if (rootClosed) return "";
      let attrsOut = "";
      let selfClose = false;
      while (j < n) {
        while (j < n && /\s/.test(s[j])) j++;
        if (j >= n) return "";
        if (s[j] === ">") { j++; break; }
        if (s[j] === "/" && s[j + 1] === ">") { selfClose = true; j += 2; break; }
        const aStart = j;
        while (j < n && /[A-Za-z0-9_:-]/.test(s[j])) j++;
        const aName = s.slice(aStart, j);
        if (!aName) return "";
        const aLow = aName.toLowerCase();
        if (aLow.startsWith("on") && aLow.length > 2) return "";
        if (aLow === "style" || !SVG_ATTRS.has(aName)) return "";
        while (j < n && /\s/.test(s[j])) j++;
        if (s[j] !== "=") return "";
        j++;
        while (j < n && /\s/.test(s[j])) j++;
        const q = s[j];
        if (q !== '"' && q !== "'") return "";
        j++;
        const vStart = j;
        while (j < n && s[j] !== q) j++;
        if (j >= n) return "";
        const aVal = s.slice(vStart, j);
        j++;
        if (aName === "xmlns") {
          if (tag !== "svg" || aVal !== SVG_NS) return "";
        } else if (aName === "xmlns:xlink") {
          if (tag !== "svg" || aVal !== XLINK_NS) return "";
        } else if (aName === "href" || aName === "xlink:href") {
          if (!SVG_FRAG_RE.test(aVal.trim())) return "";
        } else {
          if (SVG_BAD_SCHEME_RE.test(aVal)) return "";
          const urls = aVal.match(SVG_URL_CALL_RE);
          if (urls) {
            for (const u of urls) {
              if (!SVG_SAFE_URL_RE.test(u.trim())) return "";
            }
          }
        }
        attrsOut += " " + aName + '="' + svgEscAttr(aVal) + '"';
      }
      if (selfClose) {
        out += "<" + tag + attrsOut + "></" + tag + ">";
        if (stack.length === 0) rootClosed = true;
      } else {
        out += "<" + tag + attrsOut + ">";
        stack.push(tag);
      }
      if (out.length > SVG_MAX_BYTES) return "";
      i = j;
    }
    if (!sawRoot || !rootClosed || stack.length !== 0) return "";
    return out;
  }

  /* f0446: slide-in On-Screen Stats Pane colour pairs (gold-e tokens, WCAG 2.1 AA in light and dark, zero purple). */
  const STATS_RULES = [
    { sel: ".st-root", kind: "text", fg: "--text", bg: "--surface" },
    { sel: ".st-kpi", kind: "border", fg: "--line-ui", bg: "--surface" },
    { sel: ".st-kpi", kind: "text", fg: "--text", bg: "--surface" },
    { sel: ".st-sel", kind: "text", fg: "--text", bg: "--surface-2" },
    { sel: ".st-err", kind: "text", fg: "--back", bg: "--back-bg" },
  ];
  const STATS_CSS =
    ".st-root{display:grid;gap:10px;color:var(--text);background:var(--surface)}" +
    ".st-ctrls,.st-views,.st-rw{display:flex;flex-wrap:wrap;gap:6px;align-items:center}" +
    ".st-sel{font:inherit;color:var(--text);background:var(--surface-2);border:1px solid var(--line-ui);border-radius:8px;padding:4px 8px}" +
    ".st-kpis{display:grid;grid-template-columns:repeat(auto-fit,minmax(130px,1fr));gap:8px}" +
    ".st-kpi{display:grid;gap:2px;padding:6px 8px;border:1px solid var(--line-ui);border-radius:8px;background:var(--surface);color:var(--text)}" +
    ".st-err{padding:6px 8px;border:1px solid var(--back);border-radius:8px;background:var(--back-bg);color:var(--back);font-weight:600}" +
    ".st-chart{overflow-x:auto;border:1px solid var(--line-ui);border-radius:8px;padding:6px;background:var(--surface)}" +
    ".st-bar-fp{fill:var(--ok)}.st-bar-rf{fill:var(--back)}.st-bar-sb{fill:var(--risky)}.st-bar-df{fill:var(--land)}" +
    ".st-vchip{display:inline-flex;align-items:center;gap:2px;border:1px solid var(--line-ui);border-radius:8px;padding:0 2px}";

  /* ------------------------------------------------------------------ wiring into the page */
  const CSS = "#srcbadge{position:fixed;right:14px;bottom:14px;z-index:60;display:inline-flex;align-items:center;gap:7px;border-radius:999px;padding:5px 13px;font-size:13px;font-weight:700;border:1px solid var(--line);background:var(--surface);color:var(--text-2);box-shadow:var(--shadow);pointer-events:none}" +
    "#srcbadge button{pointer-events:auto}" +
    "#srcbadge.live{color:var(--ok);background:var(--ok-bg);border-color:var(--ok)}#srcbadge.warn{color:var(--back);background:var(--back-bg);border-color:var(--back)}" +
    ".srcbadge{display:inline-block;border-radius:999px;padding:1px 9px;font-size:12px;font-weight:700;border:1px solid var(--line);color:var(--text-2);vertical-align:middle}.srcbadge.sim{background:var(--surface-2)}" +
    ".lv-empty{border:1px dashed var(--line-ui);border-radius:16px;padding:18px 20px;background:var(--surface)}.lv-empty code{font-family:var(--mono);background:var(--surface-2);border-radius:6px;padding:2px 6px}" +
    ".ap-layout{display:grid;grid-template-columns:minmax(180px,260px) minmax(0,1fr);gap:22px;align-items:start}@media(max-width:880px){.ap-layout{grid-template-columns:minmax(0,1fr)}}.ap-main{min-width:0;overflow-wrap:anywhere}.ap-main pre,.ap-main code{max-width:100%}.ap-main pre{overflow-x:auto;overflow-wrap:normal}.ap-sec p,.ap-card dd,.ap-crumb{overflow-wrap:anywhere}" +
    ".ap-outline{position:sticky;top:0;max-height:calc(100vh - 160px);overflow:auto;border:1px solid var(--line);border-radius:14px;background:var(--surface);padding:10px}.ap-outline h3{font-size:13px;margin:10px 4px 2px;color:var(--text)}.ap-outline h4{font-size:12px;margin:6px 4px 2px;color:var(--text-2);font-weight:600}" +
    ".ap-o{display:block;width:100%;text-align:left;border:0;border-radius:8px;background:transparent;color:var(--text);padding:5px 8px;font:inherit;font-size:13px;cursor:pointer}.ap-o:hover{background:var(--surface-2)}.ap-o[aria-current=true]{background:var(--tint);font-weight:700;box-shadow:inset 3px 0 0 var(--accent)}" +
    ".ap-nav{display:flex;align-items:center;gap:12px;margin-bottom:10px}.ap-nav .muted{flex:1;font-size:13px}.ap-sec{margin:18px 0;border-top:1px solid var(--line-soft);padding-top:8px}.ap-sec h4{margin:10px 0 2px;font-size:14px}" +
    ".ap-cards{list-style:none;margin:0;padding:0;display:grid;gap:10px}.ap-card{border:1px solid var(--line);border-radius:14px;background:var(--surface);padding:10px 14px}.ap-card h4{margin:0 0 6px}.ap-card dt{font-weight:700;font-size:13px;color:var(--text-2)}.ap-card dd{margin:0 0 6px}" +
    ".ap-cmd{display:flex;gap:10px;align-items:center;border:1px solid var(--line);border-radius:10px;background:var(--surface-2);padding:8px 10px;margin:6px 0}.ap-cmd code{flex:1;font-family:var(--mono);font-size:13px;overflow-wrap:anywhere;color:var(--text)}" +
    ".ap-main a{color:var(--accent);text-decoration:underline}.ap-sb{display:grid;gap:6px}.ap-sb textarea,.ap-sb select{font:inherit;color:var(--text);background:var(--surface);border:1px solid var(--line-ui);border-radius:10px;padding:6px 8px}.ap-read{margin:0 0 10px}" +
    ".th-list{list-style:none;margin:0;padding:0;display:grid;gap:14px}.th-row{overflow-wrap:anywhere;min-width:0}@media(max-width:520px){.th-row{padding:12px}.th-cmds{grid-template-columns:minmax(0,1fr)}.th-h h2{font-size:18px}}.th-row{border:1px solid var(--line);border-radius:16px;background:var(--surface);padding:14px 16px}.th-h{display:flex;align-items:baseline;gap:12px;flex-wrap:wrap}.th-h h2{margin:0;font-size:20px}.th-go{border:0;background:transparent;color:var(--accent);font:inherit;font-weight:700;text-decoration:underline;cursor:pointer;padding:0}.th-p{font-size:14px}" +
    ".th-bar{display:flex;gap:2px;height:10px;margin:10px 0 8px;border-radius:999px;overflow:hidden;background:var(--surface)}.th-bar i{display:block;height:100%}.bar-done{background:var(--ok)}.bar-flight{background:var(--land)}.bar-approval{background:var(--wait)}.bar-owner{background:var(--back)}.bar-open{background:var(--line-ui)}.bar-none{background:var(--line)}" +
    ".th-counts{list-style:none;margin:0 0 8px;padding:0;display:flex;flex-wrap:wrap;gap:4px 18px;font-size:14px}.th-counts .sw{display:inline-block;width:10px;height:10px;border-radius:3px;margin-right:6px}.th-who{margin:6px 0;font-size:14px}.th-cmds{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:4px 18px}.th-cmds h3{font-size:13px;margin:8px 0 0;color:var(--text-2)}.th-age{margin:0 0 8px;font-size:13px}" +
    ".dt-root a,.ap-crumb a{color:var(--accent);text-decoration:underline}.dt-root{min-width:0;overflow-wrap:anywhere}.dt-root ul{padding-left:22px}.dt-root li{margin:2px 0}" +
    ".su-root{display:grid;gap:14px;max-width:780px}.su-head h1{margin:0 0 4px}.su-card{border:1px solid var(--line);border-radius:14px;background:var(--surface);padding:14px 16px;display:grid;gap:10px}.su-card h2{margin:0;font-size:16px}" +
    ".su-modes{display:grid;gap:8px}.su-mode{display:grid;grid-template-columns:auto auto 1fr;gap:8px;align-items:baseline;padding:8px 10px;border:1px solid var(--line);border-radius:10px;cursor:pointer}" +
    ".su-field{display:grid;gap:4px}.su-field input,.su-field select,.su-bind input{font:inherit;color:var(--text);background:var(--surface);border:1px solid var(--line-ui);border-radius:8px;padding:6px 9px}" +
    ".su-inline{display:inline-flex;gap:8px;align-items:center}.su-cli{font-size:14px;display:flex;flex-wrap:wrap;gap:6px;align-items:center}.su-chip{border:1px solid var(--line);border-radius:8px;padding:2px 7px;background:var(--surface-2)}" +
    ".su-new{display:inline-block;border-radius:999px;padding:1px 7px;font-size:11px;font-weight:700;background:var(--wait-bg,var(--tint));color:var(--accent);border:1px solid var(--line)}" +
    ".su-warn{border:1px solid var(--wait);border-radius:12px;padding:10px 14px}.su-ok{color:var(--ok);font-weight:600;margin:0}.su-bind{display:grid;grid-template-columns:160px 100px 1fr;gap:8px;margin-top:6px;align-items:center}" +
    ".lv-claims{margin-top:22px}.lv-err{border:1px solid var(--back);background:var(--back-bg);color:var(--back);border-radius:12px;padding:10px 14px;margin-bottom:12px;font-weight:600}" +
    ".gv-banner{display:flex;flex-wrap:wrap;align-items:center;gap:8px 10px;padding:10px 14px;margin:0;border-radius:12px;font-weight:600}" +
    ".gv-banner-copy,.gv-banner-msg{flex:1 1 220px;min-width:0;overflow-wrap:anywhere}.gv-banner-meta{font-weight:500}.gv-banner-retry{flex:none}" +
    ".gv-banner-spin{width:14px;height:14px;flex:none;animation:gv-spin .85s linear infinite}" +
    ".gv-banner-bar{flex:0 0 120px;height:8px;display:block;position:relative;background:var(--surface)}" +
    ".gv-banner-bar.is-indeterminate>i{width:38%;animation:gv-prog 1.3s ease-in-out infinite}" +
    "@keyframes gv-spin{to{transform:rotate(360deg)}}@keyframes gv-prog{0%{transform:translateX(-100%)}100%{transform:translateX(265%)}}" +
    "@media(prefers-reduced-motion:reduce){.gv-banner-spin,.gv-banner-bar.is-indeterminate>i{animation:none}}" +
    MD_CSS + AP_CSS + GV_CSS + OWNER_CSS + STATS_CSS;


  function install(g) {
    const doc = g.document;
    let ownerToken = "";
    const SU = { data: null, err: null, busy: false, saving: false, saveMsg: "", saveErr: "", draft: null };
    const LIVE = { on: !!g.location && (g.location.protocol === "http:" || g.location.protocol === "https:"), state: null, err: null, stream: false, why: "", build: "", reloading: false, busy: false, again: false };
    LIVE.ap = { resp: null, err: null, raw: null, note: null, appliedHash: null, idx: 0, stage: "design", msg: "", busy: false, again: false, theme: null, project: null };
    LIVE.th = { resp: null, err: null, raw: null, etag: null, busy: false, again: false, startedAt: null, attempts: 0 };
    LIVE.un = { resp: null, err: null, raw: null, etag: null, old: false, busy: false, again: false, startedAt: null, attempts: 0 };
    g.LIVE = LIVE;
    function captureTokenFromHash() {
      if (!LIVE.on || !g.location) return false;
      const h = String(g.location.hash || "");
      const m = /[#&]t=([0-9a-fA-F]+)/.exec(h);
      if (!m) return false;
      ownerToken = m[1];
      const stripped = h.replace(/[#&]t=[0-9a-fA-F]+/, "");
      const defaultHash = (typeof SURFACES !== "undefined" && Array.isArray(SURFACES) && SURFACES.some(r => r && r.id === "plan")) ? "#/plan" : "#/setup";
      const nextHash = stripped && stripped !== "#" ? stripped : defaultHash;
      if (g.history && typeof g.history.replaceState === "function") {
        const base = String(g.location.href || g.location.pathname || "").split("#")[0];
        g.history.replaceState(null, "", base + nextHash);
      } else {
        g.location.hash = nextHash;
      }
      return true;
    }
    const capturedStartupToken = captureTokenFromHash();
    function badgeEl() {
      let b = doc.getElementById("srcbadge");
      if (!b) {
        b = doc.createElement("div"); b.id = "srcbadge"; b.setAttribute("role", "status"); doc.body.appendChild(b);
        const css = doc.createElement("style"); css.textContent = CSS; doc.body.appendChild(css);
      }
      return b;
    }
    function paint(b, cls, html) {
      if (b.className !== cls) b.className = cls;
      if (b.dataset.h !== html) { b.dataset.h = html; b.innerHTML = html; }
    }
    /* what this layer needs from the page; renderView/liveText/parseRoute are replaced, while NAV/renderWorkers are optional for stub VMs */
    const present = {
      renderView: typeof renderView, liveText: typeof liveText, ensurePage: typeof ensurePage,
      withFocus: typeof withFocus, updateLive: typeof updateLive, esc: typeof esc, mono: typeof mono,
      ic: typeof ic, pl: typeof pl, fmtDur: typeof fmtDur, ptTime: typeof ptTime, "$": typeof $, "$$": typeof $$,
      st: typeof st, WSTATE: typeof WSTATE, parseRoute: typeof parseRoute, applyRoute: typeof applyRoute
    };
    const missing = Object.keys(present).filter(k => present[k] === "undefined");
    for (const k of ["renderView", "liveText", "parseRoute"]) {
      const d = Object.getOwnPropertyDescriptor(g, k);
      if (present[k] !== "undefined" && !(d && d.writable)) missing.push(k + " (not a replaceable global function)");
    }
    if (missing.length) {
      const text = "Live layer not started: this page lacks " + missing.join(", ") + ". Every view is simulated.";
      paint(badgeEl(), "warn", String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;"));
      if (g.console) g.console.error(text);
      return { missing, surfaces: [], register() {} }; // nothing is live on a page this layer could not start on
    }
    const R = make({ esc, mono, ic, WSTATE, fmtDur, ptTime, pl, now: () => Date.now() });
    const qMd = mdMake(esc);
    const navList = () => (Array.isArray(g.NAV) ? g.NAV : []);
    const label = v => { const n = navList().find(x => x[0] === v); return n ? n[2] : v; };
    const baseTitle = String(doc.title || "z-nile app");
    let dismissed = false, granted = false, apInit = false, thInit = false;
    const seenKeys = new Set();
    function bannerState() {
      if (!LIVE.on || typeof g.Notification !== "function") return "off";
      const p = g.Notification.permission;
      if (p === "granted" || granted) return "on";
      if (p === "denied" || dismissed) return "off";
      return "ask";
    }
    LIVE.banners = bannerState();

    /* f0578: the one table of live surfaces. A surface is live exactly when it has an entry here and the page is served over http. */
    const SURF = {};
    let installed = false;
    /* a main surface's err and stream are optional (the Design's spec): absent, it cannot fail and needs no stream. A register after
       install (a later ticket's code) redraws the rail, the badge and, when it is on screen, the surface or its part's slots. */
    function liveSurface(id, spec) {
      spec = spec || {};
      SURF[id] = typeof spec.part === "function" ? spec : Object.assign({}, spec, { err: typeof spec.err === "function" ? spec.err : () => null, stream: !!spec.stream });
      if (!installed || !LIVE.on) return;
      if (typeof g.renderRail === "function") withFocus(g.renderRail);
      const main = onScreen();
      if (id === main) g.renderView();
      else if (id.indexOf(main + ".") === 0) withFocus(() => { for (const el of $$('[data-slot="' + id + '"]')) el.innerHTML = SURF[id].part(st.route); });
      updateBadge();
    }
    const onScreen = () => { const r = st.route || { view: st.view }; return typeof g.surfaceOf === "function" ? g.surfaceOf(r) : r.kind ? r.kind : st.view; };
    const viewSurface = () => { const s = SURF[onScreen()]; return LIVE.on && s && !s.part ? s : null; };
    const REG = () => (typeof SURFACES !== "undefined" && Array.isArray(SURFACES) ? SURFACES : []);
    const partIds = (main, place) => REG().filter(x => (x.id.indexOf(main + ".") === 0 || String(x.also || "").split(" ").includes(main)) && (x.place || "body") === (place || "body")).map(x => x.id);
    const allParts = main => REG().filter(x => x.id.indexOf(main + ".") === 0).map(x => x.id); // the top bar's and the body's
    const badgeName = () => { const r = st.route || {}; return isDetail() ? r.kind.charAt(0).toUpperCase() + r.kind.slice(1) : label(st.view) + (r.kind === "queue" ? " queue entry" : ""); };
    function updateBadge() {
      const s = viewSurface();
      const b = R.badge({ on: LIVE.on, live: !!s, name: badgeName(), err: s ? s.err() : null, needsStream: !!(s && s.stream), stream: LIVE.stream, why: LIVE.why, banners: LIVE.banners });
      const tag = doc.getElementById("mocktag");
      if (tag) tag.hidden = !!s;
      const btn = LIVE.on && LIVE.banners === "ask" ? ' <button type="button" class="btn sm" data-banners="ask">Show banners</button>' : "";
      paint(badgeEl(), b.cls, (b.dot ? '<span class="live-dot" aria-hidden="true"></span>' : "") + esc(R.md.visible(String(b.text))) + btn);
    }
    const origRenderWorkers = g.renderWorkers, origLiveText = g.liveText;
    function renderLiveWorkers() {
      ensurePage("workers");
      const v = $("#view"), sc = v.scrollTop;
      withFocus(() => {
        $("#pg-h").innerHTML = R.header(LIVE.state);
        paintBody("workers", "wlayout", fill(R.body(LIVE.state, LIVE.err, UN.resp ? { units: UN, approvals: AP.resp, themes: TH.resp } : null) + '<div data-slot="workers.queue"></div>')); // f0580: the other parts (claims, spawn) follow the grid and survive repaints
      });
      v.scrollTop = sc;
    }
    g.renderWorkers = function () { if (LIVE.on) renderLiveWorkers(); else origRenderWorkers(); updateBadge(); };
    function fmtKzoneNum(n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ","); }
    function updateKzone() {
      if (!LIVE.on) return;
      const top = doc.getElementById("top");
      if (!top) return;
      const k = LIVE.state && LIVE.state.kzone;
      let el = doc.getElementById("kzone-badge");
      if (!k || !k.available) {
        if (el && typeof el.remove === "function") el.remove();
        return;
      }
      if (!el) {
        el = doc.createElement("span");
        el.id = "kzone-badge";
        const anchor = top.querySelector(".live");
        if (anchor && anchor.parentNode === top) top.insertBefore(el, anchor);
        else top.appendChild(el);
      }
      const count = k.count == null ? 0 : k.count;
      const stName = k.state === "refuse" ? "refuse" : (k.state === "warn" ? "warn" : "ok");
      const suffix = stName === "refuse" ? " · reboot now" : (stName === "warn" ? " · reboot due" : "");
      const cls = "kzone-badge " + stName;
      const html = '<span class="kzone-dot" aria-hidden="true"></span>' +
        esc("data.kalloc.1024 " + fmtKzoneNum(count) + " / " + fmtKzoneNum(k.warn) + " / " + fmtKzoneNum(k.refuse) + suffix);
      const title = "data.kalloc.1024: " + esc(count) + " in use (warn " + esc(k.warn) + ", refuse " + esc(k.refuse) + ")";
      if (el.className !== cls) el.className = cls;
      if (el.innerHTML !== html) el.innerHTML = html;
      if (el.getAttribute("title") !== title) el.setAttribute("title", title);
    }
    if (typeof g.renderTop === "function") {
      const origRenderTop = g.renderTop;
      g.renderTop = function () {
        origRenderTop();
        if (LIVE.on) {
          const nav = typeof doc.querySelector === "function" ? doc.querySelector("#top nav.shell-nav") : null;
          if (nav) nav.outerHTML = R.shell.renderNavHtml(R.shell.viewForRoute(st.route), R.shell.inboxBadgeCount(AP.resp));
          if (isPlanPage()) paintPlanTop(planModel());
        }
        updateKzone();
      };
    }
    /* a slot of a live view holds a part: its live renderer when it has one, else the page's mock of it (marked), else nothing */
    const pageFill = typeof g.fillSlots === "function" ? g.fillSlots : null;
    const fill = (html, route) => String(html).replace(/<div data-slot="([a-z0-9.-]+)"><\/div>/g, (all, id) => (LIVE.on && SURF[id] && SURF[id].part ? '<div data-slot="' + id + '">' + SURF[id].part(route || st.route) + "</div>" : pageFill ? pageFill(all, route || st.route) : all));
    if (pageFill) g.fillSlots = fill;
    if (typeof g.liveIds === "function") g.liveIds = () => (LIVE.on ? Object.keys(SURF) : []);
    /* after a live main surface paints, the parts the registry gives it that its painter did not place get their slots, appended as
       new nodes: what the painter wrote (a field being typed in among it) is never written again. A painter that writes its whole body
       each time rebuilds those slots with it, so a painter of a surface with body parts writes through paintBody, which keeps them. */
    function withParts() {
      const b = $("#pg-body"); if (!b) return;
      const want = partIds(onScreen()).filter(id => String(b.innerHTML).indexOf('data-slot="' + id + '"') < 0);
      if (want.length && typeof b.insertAdjacentHTML === "function") b.insertAdjacentHTML("beforeend", fill(want.map(id => '<div data-slot="' + id + '"></div>').join("")));
    }
    /* a live painter's body: its own root, then the slots of the surface's body parts. The slots are written with the root on the first
       paint (or when they are not exactly the surface's parts any more). A repaint rewrites the root and the slot of each live part (from
       its part(route), so it follows the walk and the facts) and leaves a mock part's slot alone: a mock's field, caret and typed text are
       never redrawn by a live paint. Called inside withFocus, so a focused field of the root or of a live part gets its focus back. */
    const isLivePart = id => LIVE.on && !!SURF[id] && typeof SURF[id].part === "function";
    function paintBody(main, cls, inner) {
      const b = $("#pg-body"); if (!b) return;
      const kids = Array.from(b.children || []), root = kids[0], parts = partIds(main).filter(id => String(inner).indexOf('data-slot="' + id + '"') < 0); // a slot the painter placed inside its root is its own
      const kept = !!root && root.className === cls && kids.slice(1).map(x => x.getAttribute("data-slot")).join(" ") === parts.join(" ");
      if (!kept) { b.innerHTML = fill('<div class="' + cls + '">' + inner + "</div>" + parts.map(id => '<div data-slot="' + id + '"></div>').join("")); return; }
      root.innerHTML = inner;
      kids.slice(1).forEach((el, i) => { if (isLivePart(parts[i])) el.innerHTML = SURF[parts[i]].part(st.route); });
    }
    g.liveText = function () {
      if (!LIVE.on) return origLiveText();
      /* live, before the first state: the pill says so (never "not live yet", never a made-up count) */
      if (!LIVE.state) return LIVE.err ? ["Workers: cannot reach the daemon", "!"] : ["Workers: loading", "…"];
      const n = LIVE.state.workers.filter(w => w.state === "working").length;
      return [pl(n, "worker") + " working", String(n)];
    };


    /* ---- f0437 step 4: Approvals. The view is replaced only over http; from file: the mockup's simulation stays. */
    const origRenderView = g.renderView, AP = LIVE.ap, A = R.approvals, UN = LIVE.un, DT = R.detail;
    const msgs = {};
    const TH = LIVE.th, T = R.themes;
    const apList = () => (AP.resp && AP.resp.state === "ok" ? A.flat(A.scoped(AP.resp.facts, AP.theme, AP.project)) : []);
    const apCurrent = () => { const l = apList(); return l[Math.max(0, Math.min(l.length - 1, AP.idx | 0))]; };
    const isDetail = () => st.view === "tickets" && !!st.route && DT.KINDS.indexOf(st.route.kind) >= 0;
    /* the page keeps the reader's place in its own memory: the scroll position of each route, by its address */
    const scrolls = {};
    const SCROLL_KEYS = 300; // routes remembered; past it the memory starts again (a reader's place is a convenience)
    const hashKey = () => String(g.location.hash || "").replace(/^#\/?/, "");
    /* a route id: `#/approvals/<id>` takes the walk to that ticket. A ticket outside the theme filter clears the filter and says so; one
       that no longer waits says so (never the first ticket, silently). Applied once per address: stepping keeps the address in step. */
    function syncWalkRoute() {
      const key = g.location.hash || "";
      if (AP.appliedHash === key || !AP.resp || AP.resp.state !== "ok") return;
      AP.appliedHash = key;
      const r = st.route || {};
      if (r.view !== "approvals" || !r.id) return;
      const at = apList().findIndex(y => y.ticket.id === r.id);
      if (at >= 0) { AP.idx = at; AP.note = null; return; }
      const full = A.flat(AP.resp.facts), inFull = full.findIndex(y => y.ticket.id === r.id);
      if (inFull >= 0) { const was = AP.theme; AP.theme = null; AP.project = null; AP.idx = inFull; AP.note = was ? { kind: "cleared", id: r.id, theme: was } : null; return; }
      AP.note = { kind: "gone", id: r.id };
    }
    function paintApprovals() {
      if (st.view !== "approvals" || !LIVE.on) return;
      ensurePage("approvals-live");
      if (!st.route || !st.route.id) {
        const v0 = $("#view"), sc0 = v0.scrollTop;
        AP.appliedHash = null; AP.note = null; // the next walk address applies its route again, the same one too
        withFocus(() => { $("#pg-h").innerHTML = ""; paintBody("approvals", "ap-root", A.list({ resp: AP.resp, err: AP.err, theme: AP.theme, project: AP.project, themes: TH.resp, units: UN, state: LIVE.state, now: Date.now() })); }); // the slots of the parts follow, as on the walk (G14)
        v0.scrollTop = sc0;
        return;
      }
      syncWalkRoute();
      const x = apCurrent();
      AP.msg = x ? (msgs[x.ticket.id] || "") : "";
      /* the address names the ticket on show (no new history entry), so that Back from a link lands on this ticket; set before the
         paint, with the route, so a live part drawn by it (part(route)) is drawn for that ticket */
      if (x && g.history && typeof g.history.replaceState === "function") {
        const want = "#/approvals/" + encodeURIComponent(x.ticket.id);
        if (g.location.hash !== want) { g.history.replaceState(null, "", want); if (typeof g.parseRoute === "function") st.route = g.parseRoute(); }
        AP.appliedHash = want;
      }
      const v = $("#view"), sc = v.scrollTop;
      withFocus(() => { $("#pg-h").innerHTML = ""; paintBody("approvals", "ap-root", A.view({ resp: AP.resp, err: AP.err, idx: AP.idx, stage: AP.stage, msg: AP.msg, theme: AP.theme, project: AP.project, themes: TH.resp, units: UN, note: AP.note, now: Date.now() })); });
      v.scrollTop = sc;
    }
    function paintThemes() {
      if (st.view !== "themes" || !LIVE.on) return;
      ensurePage("themes-live");
      const v = $("#view"), sc = v.scrollTop;
      withFocus(() => { $("#pg-h").innerHTML = ""; paintBody("themes", "th-root", T.view({ resp: TH.resp, err: TH.err, state: LIVE.state, now: Date.now() })); });
      v.scrollTop = sc;
    }
    function paintDetail() {
      if (!LIVE.on || !isDetail()) return;
      ensurePage("detail-live");
      const r = st.route, v = $("#view"), sc = v.scrollTop;
      withFocus(() => { $("#pg-h").innerHTML = ""; paintBody(onScreen(), "dt-root", DT.view({ kind: r.kind, id: r.id, units: UN, approvals: AP.resp, themes: TH.resp, state: LIVE.state, now: Date.now() })); });
      v.scrollTop = sc;
    }
    function syncDraftFromData(d) {
      if (!d) return;
      SU.draft = {
        mode: d.mode || d.recommended_mode || "in-repo",
        project: d.project || d.default_project || "",
        tracker_address: d.tracker_address || "",
        gitignore: !!d.gitignore,
        test_command: d.test_command || "",
        webhook_url: d.webhook_url || "",
        preset: d.preset || "",
        bindings: Array.isArray(d.bindings) ? d.bindings.map(b => Object.assign({}, b)) : [],
        confirm_xhigh: false,
      };
    }
    const isPlanPage = () => REG().some(r => r.id === "plan");
    const GV = {
      projects: [],
      tributaries: [],
      states: ["done", "active", "blocked", "future"],
      waitingOnly: false,
      risks: [],
      assignees: [],
      pocs: [],
      workedBy: [],
      query: "",
      doneScope: "related",
      doneScopeExplicit: false,
      crossLines: "focus",
      outboxTab: "all",
      filtersOpen: false,
      layout: "grand-plan",
      zoom: 1,
      timeline: { preset: "month", from: "", to: "" },
      selectedId: "",
      sidepaneView: "item",
      selectedTrib: "",
      originTrib: "",
      originScroll: 0,
      walkStep: 0,
      walkReturn: false,
      sidepaneOpen: false,
      sidepaneExpanded: false,
      sidepaneTab: "summary",
      statsOpen: false,
      setupOpen: false,
      coverageOpen: false,
      actionsOpen: true,
      actionFilter: "all",
      linesMode: "hover",
      hoverAction: null,
      appliedRouteKey: "",
    };
    const ITEM_CACHE = new Map(); // id -> { status: "loading"|"ok"|"absent"|"error", etag, data }
    let _itemRouteUnsupported = false;
    function openItemDetail(id) {
      GV.sidepaneView = "item";
      GV.selectedTrib = "";
      GV.originTrib = "";
      GV.originScroll = 0;
      GV.walkReturn = false;
      GV.walkStep = 0;
      GV.selectedId = id;
      GV.sidepaneOpen = true;
    }
    function openWalkthrough(id) {
      const m = planModel();
      let tid = String(id || "");
      if (!tid) {
        if (GV.selectedId) tid = GV.selectedId;
        else {
          const q = R.plan.walkthroughQueue(m);
          if (q.length) tid = q[0];
        }
      }
      GV.sidepaneView = "walkthrough";
      GV.selectedId = tid;
      GV.selectedTrib = "";
      GV.originTrib = "";
      GV.originScroll = 0;
      GV.walkStep = 0;
      GV.walkReturn = false;
      GV.sidepaneOpen = true;
      if (tid) ensureItemDetail(tid);
      paintPlan(true);
      const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
      if (spEl) spEl.scrollTop = 0;
    }
    function openTribDetail(trib) {
      const tr = String(trib || "");
      if (!tr) return;
      GV.sidepaneView = "trib";
      GV.selectedTrib = tr;
      GV.selectedId = "";
      GV.originTrib = "";
      GV.originScroll = 0;
      GV.walkReturn = false;
      GV.walkStep = 0;
      GV.sidepaneOpen = true;
      paintPlan(true);
      const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
      if (spEl) spEl.scrollTop = 0;
    }
    function openDetailFromSidebar(id) {
      const tid = String(id || "");
      if (!tid) return;
      const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
      if (GV.sidepaneOpen && GV.sidepaneView === "trib" && GV.selectedTrib) {
        GV.originTrib = GV.selectedTrib;
        GV.originScroll = spEl ? (spEl.scrollTop || 0) : 0;
      }
      GV.sidepaneView = "item";
      GV.selectedId = tid;
      GV.walkReturn = false;
      GV.walkStep = 0;
      GV.sidepaneOpen = true;
      paintPlan(true);
      const afterEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
      if (afterEl) afterEl.scrollTop = 0;
    }
    function backFromDetail() {
      const savedScroll = GV.originScroll || 0;
      const targetTrib = GV.originTrib || GV.selectedTrib;
      GV.sidepaneView = "trib";
      GV.selectedTrib = targetTrib;
      GV.selectedId = "";
      GV.originTrib = "";
      GV.walkReturn = false;
      GV.walkStep = 0;
      paintPlan(true);
      const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
      if (spEl) spEl.scrollTop = savedScroll;
      GV.originScroll = 0;
    }
    function resetSidepane() {
      GV.sidepaneOpen = false;
      GV.sidepaneExpanded = false;
      GV.selectedId = "";
      GV.selectedTrib = "";
      GV.sidepaneView = "item";
      GV.originTrib = "";
      GV.originScroll = 0;
      GV.walkStep = 0;
      GV.walkReturn = false;
      GV.sidepaneTab = "summary";
    }
    function paintSidepaneOnly() {
      const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
      if (!spEl) return;
      const model = planModel();
      const tmp = doc.createElement("div");
      tmp.innerHTML = R.plan.renderSidepane(model, {
        open: GV.sidepaneOpen,
        sidepaneExpanded: GV.sidepaneExpanded,
        sidepaneView: GV.sidepaneView,
        selectedTrib: GV.selectedTrib,
        originTrib: GV.originTrib,
        walkStep: GV.walkStep,
        walkReturn: GV.walkReturn,
        sidepaneTab: GV.sidepaneTab,
        itemDetail: GV.selectedId ? ITEM_CACHE.get(GV.selectedId) : null,
        units: UN, approvals: AP.resp, themes: TH.resp, nowMs: Date.now(),
        ownerMode: !!ownerToken,
        talkAddr: OWN.talkAddr,
        talkNote: OWN.talkNote,
        talkErr: OWN.talkErr,
        talkMsg: OWN.talkMsg,
      });
      const freshSp = tmp.querySelector(".gv-sidepane");
      if (!freshSp) return;
      spEl.setAttribute("data-open", freshSp.getAttribute("data-open"));
      spEl.setAttribute("data-expanded", freshSp.getAttribute("data-expanded") || "false");
      spEl.setAttribute("data-selected", freshSp.getAttribute("data-selected"));
      spEl.setAttribute("data-sp-view", freshSp.getAttribute("data-sp-view"));
      spEl.setAttribute("data-selected-trib", freshSp.getAttribute("data-selected-trib"));
      const oldH = spEl.querySelector(".gv-pane-h"), newH = freshSp.querySelector(".gv-pane-h");
      if (oldH && newH) oldH.innerHTML = newH.innerHTML;
      const oldB = spEl.querySelector(".gv-sp-body"), newB = freshSp.querySelector(".gv-sp-body");
      if (oldB && newB) oldB.innerHTML = newB.innerHTML;
      paintPlanSidepaneOwner();
      updateActionsOverlay();
    }
    function markItemsStale() {
      for (const rec of ITEM_CACHE.values()) {
        if (rec && rec.status === "ok") rec.status = "stale";
      }
    }
    function ensureItemDetail(id) {
      if (!LIVE.on || !id || !/^(?:[cfd]|R)[0-9]{4}$/.test(id) || typeof g.fetch !== "function") return;
      if (_itemRouteUnsupported) {
        if (!ITEM_CACHE.has(id)) ITEM_CACHE.set(id, { status: "absent", etag: "", data: null });
        return;
      }
      const prev = ITEM_CACHE.get(id);
      if (prev && (prev.status === "loading" || prev.status === "ok")) return;
      const rec = { status: "loading", etag: prev ? prev.etag : "", data: prev ? prev.data : null };
      ITEM_CACHE.set(id, rec);
      const hdrs = rec.etag ? { "If-None-Match": rec.etag } : {};
      g.fetch("/api/item/" + encodeURIComponent(id), { cache: "no-store", headers: hdrs }).then(r => {
        if (r.status === 304) { rec.status = "ok"; return null; }
        if (r.status === 404) {
          const ct = (r.headers && r.headers.get && r.headers.get("Content-Type")) || "";
          if (!ct.includes("application/json")) _itemRouteUnsupported = true;
          rec.status = "absent";
          return null;
        }
        if (!r.ok) { rec.status = "error"; return null; }
        rec.etag = (r.headers && r.headers.get && r.headers.get("ETag")) || "";
        return r.json();
      }).then(d => {
        if (d && d.state === "ok" && d.item && typeof d.item === "object") {
          rec.status = "ok";
          rec.data = d.item;
        } else if (d && d.state !== "ok") {
          rec.status = "absent";
        }
        if (GV.sidepaneOpen && GV.selectedId === id) paintSidepaneOnly();
      }).catch(() => {
        rec.status = "absent";
      });
    }
    function clearDrawerRoute() {
      const r = st.route || {};
      if (st.view === "setup" || st.view === "coverage" || r.kind) {
        if (g.history && typeof g.history.replaceState === "function") {
          try { g.history.replaceState(null, "", "#/plan"); } catch (e) {}
        }
        st.route = { view: "plan", kind: null, id: null, x: null };
        st.view = "plan";
        GV.appliedRouteKey = "#/plan";
      }
    }
    function ensurePlanView() {
      if (R.shell.viewForRoute(st.route) === "plan") return false;
      st.route = { view: "plan", kind: null, id: null, x: null };
      st.view = "plan";
      GV.appliedRouteKey = "#/plan";
      if (g.location.hash !== "#/plan") {
        if (g.history && typeof g.history.replaceState === "function") {
          try { g.history.replaceState(null, "", "#/plan"); } catch (e) { g.location.hash = "#/plan"; }
        } else {
          g.location.hash = "#/plan";
        }
      }
      switchShellView("plan");
      return true;
    }
    function planModel() {
      const hasElk = typeof g.ELK === "function";
      return R.plan.buildModel({
        unitsResp: UN.resp,
        unitsMeta: { busy: UN.busy, err: UN.err, old: UN.old, startedAt: UN.startedAt, attempts: UN.attempts },
        themesResp: TH.resp,
        themesMeta: { busy: TH.busy, err: TH.err, startedAt: TH.startedAt, attempts: TH.attempts },
        approvalsResp: AP.resp,
        stateResp: LIVE.state,
        filter: { projects: GV.projects, tributaries: GV.tributaries, states: GV.states, waitingOnly: GV.waitingOnly, risks: GV.risks, assignees: GV.assignees, pocs: GV.pocs, workedBy: GV.workedBy, query: GV.query },
        timeline: GV.timeline,
        layout: GV.layout,
        selectedId: GV.sidepaneOpen ? GV.selectedId : "",
        sixRungs: hasElk,
        doneScope: (GV.layout === "grand-plan" && !GV.doneScopeExplicit) ? "all" : (hasElk ? GV.doneScope : "all"),
        sortColumns: hasElk ? "activity" : "alpha",
        nowMs: Date.now(),
      });
    }
    function scrollToNode(id) {
      if (!id || typeof doc.querySelector !== "function") return;
      const art = doc.querySelector('.gv-river [data-node-id="' + id + '"]');
      if (art && typeof art.scrollIntoView === "function") {
        art.scrollIntoView({ block: "center", inline: "center", behavior: "smooth" });
      }
    }
    let _elkInst = null, _elkSeq = 0, _elkLastKey = "", _pendingScrollId = "";
    function scheduleElkRoute(model) {
      if (GV.layout !== "elk") { _elkLastKey = ""; return; }
      if (typeof g.ELK !== "function" || !model || !model.columns || !model.columns.length) return;
      const usePortals = GV.crossLines !== "all";
      const key = model.columns.map(c => c.tributary + ":" + c.nodes.map(n => n.id + "@" + n.tier).join(",")).join("|") + "::" + model.edges.length + "::" + (usePortals ? "P" : "L") + "::" + (model.selectedId || "");
      const curCanvas = typeof doc.querySelector === "function" ? doc.querySelector(".gv-river .gv-canvas") : null;
      if (key === _elkLastKey && curCanvas && curCanvas.getAttribute("data-elk-applied") === key) {
        if (_pendingScrollId) { const pid = _pendingScrollId; _pendingScrollId = ""; scrollToNode(pid); }
        return;
      }
      _elkLastKey = key;
      const seq = ++_elkSeq;
      try {
        if (!_elkInst) _elkInst = new g.ELK();
        const nw = model.nodeW || 240, nh = 112, pw = Math.min(nw, 224);
        const HEAD_H = 38, BAND_HEAD_H = 22, CELL_PAD = 10, COL_PAD = 10, COL_GAP = 14, STACK_GAP = 7, MIN_COL_W = nw + COL_PAD * 2 + 8;
        const activeTiers = (model.bands || []).map(b => b.tier);
        const tierIdx = new Map();
        activeTiers.forEach((t, i) => tierIdx.set(t, i));
        const unitById = model.indexById || new Map();

        // Run ONE unified partitioned ELK layered orthogonal graph per tributary column across ALL 6 rungs.
        // Setting separateConnectedComponents=false guarantees partition Y monotonicity across disconnected subtrees
        // (zero overlapping rung spans and zero dangling arrows).
        // Cross-tributary edges become compact first-class teleport placeholders (outbound + inbound linkback) inside each tributary.
        const tribJobs = model.columns.map(c => {
          const ids = new Set(c.nodes.map(n => n.id));
          const tierOfId = new Map(c.nodes.map(n => [n.id, n.tier]));
          const intraEdges = model.edges
            .filter(e => ids.has(e.from) && ids.has(e.to) && !e.cycleBack)
            .map((e, i) => ({ id: "e" + i, sources: [e.from], targets: [e.to], _from: e.from, _to: e.to }));

          const portalMeta = new Map(); // portalId -> { id, dir: "out"|"in", owner, tier, w, h, items: [{id, trib, proj, kind, title}] }
          const portalEdges = [];
          if (usePortals) {
            const outByOwner = new Map(), inByOwner = new Map();
            const addPortalRef = (map, ownerId, refUnit, fallbackId, fallbackTrib) => {
              const rid = refUnit ? refUnit.id : fallbackId;
              const rtrib = (refUnit && refUnit.tributary) || fallbackTrib || "unsorted";
              if (!rid || rtrib === c.tributary) return;
              if (!map.has(ownerId)) map.set(ownerId, []);
              const arr = map.get(ownerId);
              if (arr.some(x => x.id === rid)) return;
              arr.push({
                id: rid,
                trib: rtrib,
                proj: (refUnit && refUnit.project) || "",
                kind: (refUnit && refUnit.kind === "raft") || rid[0] === "R" ? "raft" : "ticket",
                title: refUnit ? refUnit.title : "",
              });
            };
            for (const e of model.edges) {
              if (!e.crossTrib) continue;
              if (ids.has(e.from) && !ids.has(e.to)) {
                addPortalRef(outByOwner, e.from, unitById.get(e.to), e.to, e.toTrib);
              } else if (ids.has(e.to) && !ids.has(e.from)) {
                addPortalRef(inByOwner, e.to, unitById.get(e.from), e.from, e.fromTrib);
              }
            }
            // When filtered to a project or tributary, preserve cross-tributary teleport links to hidden tributaries/projects too.
            if (typeof model.effOf === "function" && (GV.projects.length || GV.tributaries.length)) {
              for (const n of c.nodes) {
                for (const did of n.deps || []) {
                  if (ids.has(did)) continue;
                  const du = unitById.get(did);
                  if (!du || du.state === "closed" || du.state === "retired" || du.state === "withdrawn") continue;
                  addPortalRef(inByOwner, n.id, du, did, du.tributary);
                }
              }
              for (const u of unitById.values()) {
                if (!u || (u.state !== "backlog" && u.state !== "active")) continue;
                if (u.kind === "ticket" && u.raft && unitById.has(u.raft)) continue;
                if ((u.tributary || "unsorted") === c.tributary) continue;
                for (const did of model.effOf(u)) {
                  if (ids.has(did)) addPortalRef(outByOwner, did, u, u.id, u.tributary);
                }
              }
            }
            const sortRefs = (a, b) => (a.trib < b.trib ? -1 : a.trib > b.trib ? 1 : a.id < b.id ? -1 : a.id > b.id ? 1 : 0);
            for (const [owner, items] of outByOwner.entries()) {
              items.sort(sortRefs);
              const pid = "__pout:" + owner;
              const rows = Math.min(3, items.length) + (items.length > 3 ? 1 : 0);
              const ph = 12 + rows * 18;
              portalMeta.set(pid, { id: pid, dir: "out", owner, tier: tierOfId.get(owner), w: pw, h: ph, items });
              portalEdges.push({ id: "pe_out_" + owner, sources: [owner], targets: [pid], _from: owner, _to: pid, _portalDir: "out", _owner: owner });
            }
            for (const [owner, items] of inByOwner.entries()) {
              items.sort(sortRefs);
              const pid = "__pin:" + owner;
              const rows = Math.min(3, items.length) + (items.length > 3 ? 1 : 0);
              const ph = 12 + rows * 18;
              portalMeta.set(pid, { id: pid, dir: "in", owner, tier: tierOfId.get(owner), w: pw, h: ph, items });
              portalEdges.push({ id: "pe_in_" + owner, sources: [pid], targets: [owner], _from: pid, _to: owner, _portalDir: "in", _owner: owner });
            }
          }

          const allElkEdges = intraEdges.concat(portalEdges);
          const connSet = new Set();
          for (const e of allElkEdges) { connSet.add(e._from); connSet.add(e._to); }
          const connNodes = c.nodes.filter(n => connSet.has(n.id));
          const isoNodes = c.nodes.filter(n => !connSet.has(n.id));
          if (!connNodes.length) {
            return Promise.resolve({ col: c, tierOfId, portalMeta, connRes: null, isoNodes, intraEdges: [], portalEdges: [] });
          }
          const elkChildren = connNodes.map(n => ({
            id: n.id,
            width: nw,
            height: nh,
            layoutOptions: { "elk.partitioning.partition": String(tierIdx.get(n.tier) || 0) },
          }));
          for (const pm of portalMeta.values()) {
            elkChildren.push({
              id: pm.id,
              width: pm.w,
              height: pm.h,
              layoutOptions: { "elk.partitioning.partition": String(tierIdx.get(pm.tier) || 0) },
            });
          }
          const gTrib = {
            id: "trib:" + c.tributary,
            layoutOptions: {
              "elk.algorithm": "layered",
              "elk.direction": "DOWN",
              "elk.edgeRouting": "ORTHOGONAL",
              "elk.partitioning.activate": "true",
              "elk.separateConnectedComponents": "false",
              "elk.aspectRatio": "0.65",
              "elk.layered.crossingMinimization.strategy": "LAYER_SWEEP",
              "elk.layered.nodePlacement.strategy": "NETWORK_SIMPLEX",
              "elk.spacing.nodeNode": "10",
              "elk.spacing.edgeNode": "8",
              "elk.spacing.edgeEdge": "6",
              "elk.layered.spacing.nodeNodeBetweenLayers": "20",
              "elk.layered.spacing.edgeNodeBetweenLayers": "10",
            },
            children: elkChildren,
            edges: allElkEdges,
          };
          return _elkInst.layout(gTrib).then(connRes => ({ col: c, tierOfId, portalMeta, connRes, isoNodes, intraEdges, portalEdges }));
        });

        Promise.all(tribJobs).then(results => {
          if (seq !== _elkSeq) return;
          const svg = typeof doc.querySelector === "function" ? doc.querySelector("svg.gv-edges") : null;
          if (!svg || typeof svg.querySelectorAll !== "function") return;
          // Remove any prior dynamic portal nodes and portal SVG edges before painting fresh layout.
          for (const oldP of doc.querySelectorAll(".gv-river .gv-portal")) oldP.remove();
          for (const oldPE of svg.querySelectorAll("path.gv-edge-portal")) oldPE.remove();
          const pathByKey = new Map();
          for (const p of svg.querySelectorAll("path.gv-edge")) {
            pathByKey.set(p.getAttribute("data-from") + "->" + p.getAttribute("data-to"), p);
          }

          // Pass 1: measure each tributary's connected ELK rung spans (cards + portals + edge bends) and isolated card counts per rung.
          const tierMaxH = new Map();
          for (const t of activeTiers) tierMaxH.set(t, nh);
          const colMetrics = [];
          for (const item of results) {
            const { col, tierOfId, portalMeta, connRes, isoNodes, intraEdges, portalEdges } = item;
            const rungSpans = new Map(); // tier -> { minY, maxY, minX, maxX }
            let minX = Infinity, maxX = 0;
            if (connRes && Array.isArray(connRes.children)) {
              for (const cn of connRes.children) {
                const pm = portalMeta.get(cn.id);
                const t = pm ? pm.tier : tierOfId.get(cn.id);
                const cw = pm ? pm.w : nw;
                const ch = pm ? pm.h : nh;
                if (!t) continue;
                let sp = rungSpans.get(t);
                if (!sp) { sp = { minY: cn.y, maxY: cn.y + ch, minX: cn.x, maxX: cn.x + cw }; rungSpans.set(t, sp); }
                else {
                  if (cn.y < sp.minY) sp.minY = cn.y;
                  if (cn.y + ch > sp.maxY) sp.maxY = cn.y + ch;
                  if (cn.x < sp.minX) sp.minX = cn.x;
                  if (cn.x + cw > sp.maxX) sp.maxX = cn.x + cw;
                }
                if (cn.x < minX) minX = cn.x;
                if (cn.x + cw > maxX) maxX = cn.x + cw;
              }
              for (const ee of connRes.edges || []) {
                const sec = ee.sections && ee.sections[0];
                if (!sec) continue;
                const pts = [sec.startPoint].concat(sec.bendPoints || [], [sec.endPoint]).filter(Boolean);
                for (const pt of pts) {
                  if (pt.x - 6 < minX) minX = pt.x - 6;
                  if (pt.x + 6 > maxX) maxX = pt.x + 6;
                }
              }
            }
            if (!isFinite(minX)) minX = 0;
            const connW = maxX > minX ? Math.ceil(maxX - minX) : 0;
            const isoByTier = new Map();
            for (const n of isoNodes) {
              if (!isoByTier.has(n.tier)) isoByTier.set(n.tier, []);
              isoByTier.get(n.tier).push(n);
            }
            let maxW = Math.max(nw, connW);
            for (const t of activeTiers) {
              const sp = rungSpans.get(t);
              const iso = isoByTier.get(t) || [];
              const connH = sp ? Math.ceil(sp.maxY - sp.minY) : 0;
              if (iso.length && sp) {
                const sideW = connW + 12 + nw;
                const isoH = iso.length * nh + (iso.length - 1) * STACK_GAP;
                if (connW <= nw + 36) {
                  if (sideW > maxW) maxW = sideW;
                  const needH = Math.max(connH, isoH);
                  if (needH > tierMaxH.get(t)) tierMaxH.set(t, needH);
                } else {
                  const cols = Math.max(1, Math.min(3, Math.floor((maxW + 10) / (nw + 10))));
                  const rows = Math.ceil(iso.length / cols);
                  const needH = connH + 12 + rows * nh + (rows - 1) * STACK_GAP;
                  if (needH > tierMaxH.get(t)) tierMaxH.set(t, needH);
                }
              } else if (iso.length) {
                const cols = iso.length >= 6 && maxW >= nw * 2 + 10 ? 2 : 1;
                const rows = Math.ceil(iso.length / cols);
                const isoW = cols * nw + (cols - 1) * 10;
                if (isoW > maxW) maxW = isoW;
                const needH = rows * nh + (rows - 1) * STACK_GAP;
                if (needH > tierMaxH.get(t)) tierMaxH.set(t, needH);
              } else if (connH > 0) {
                if (connH > tierMaxH.get(t)) tierMaxH.set(t, connH);
              }
            }
            const colW = Math.max(MIN_COL_W, maxW + COL_PAD * 2);
            colMetrics.push({ col, tierOfId, portalMeta, connRes, minX, connW, rungSpans, isoByTier, intraEdges, portalEdges, colW });
          }

          // Pass 2: assign global tributary column X and shared horizontal rung Y bands.
          const colGeom = new Map();
          let curX = 16;
          for (const cm of colMetrics) {
            colGeom.set(cm.col.tributary, { x: curX, w: cm.colW });
            const colEl = typeof doc.querySelector === "function" ? doc.querySelector('.gv-col[data-col-trib="' + cm.col.tributary + '"]') : null;
            if (colEl) {
              colEl.style.left = curX + "px";
              colEl.style.width = cm.colW + "px";
              colEl.setAttribute("data-col-x", String(curX));
              colEl.setAttribute("data-col-w", String(cm.colW));
            }
            curX += cm.colW + COL_GAP;
          }
          const totalW = Math.max(300, curX - COL_GAP + 16);
          const bandW = Math.max(240, curX - COL_GAP - 16);
          const bandGeom = new Map();
          let curY = HEAD_H;
          for (const tier of activeTiers) {
            const contentH = tierMaxH.get(tier) || nh;
            const bandH = BAND_HEAD_H + 14 + contentH + CELL_PAD;
            bandGeom.set(tier, { y: curY, h: bandH, contentY: curY + BAND_HEAD_H + 14 });
            const bandEl = typeof doc.querySelector === "function" ? doc.querySelector('.gv-band[data-tier="' + tier + '"]') : null;
            if (bandEl) {
              bandEl.style.top = curY + "px";
              bandEl.style.width = bandW + "px";
              bandEl.style.height = bandH + "px";
            }
            curY += bandH + 12;
          }
          const totalH = Math.max(380, curY + 24);

          // Pass 3: position cards, mount teleport placeholders, and map ELK orthogonal polylines across rungs.
          const absPos = new Map();
          const svgNS = "http://www.w3.org/2000/svg";
          for (const cm of colMetrics) {
            const cg = colGeom.get(cm.col.tributary);
            const colEl = typeof doc.querySelector === "function" ? doc.querySelector('.gv-col[data-col-trib="' + cm.col.tributary + '"]') : null;
            const orderedSpans = [];
            for (const tier of activeTiers) {
              const sp = cm.rungSpans.get(tier);
              const bg = bandGeom.get(tier);
              if (sp && bg) orderedSpans.push({ tier, minY: sp.minY, maxY: sp.maxY, shift: bg.contentY - sp.minY });
            }
            // Piecewise-linear monotonic Y mapping: rigid shift inside each rung, linear stretch in gaps between rungs.
            const mapY = y => {
              if (!orderedSpans.length) return y + HEAD_H + BAND_HEAD_H + 10;
              if (y <= orderedSpans[0].minY) return y + orderedSpans[0].shift;
              for (let i = 0; i < orderedSpans.length; i++) {
                const s = orderedSpans[i];
                if (y <= s.maxY) return y + s.shift;
                if (i + 1 < orderedSpans.length) {
                  const nx = orderedSpans[i + 1];
                  if (y < nx.minY) {
                    const span = nx.minY - s.maxY;
                    const t = span > 0 ? (y - s.maxY) / span : 0;
                    const dstA = s.maxY + s.shift, dstB = nx.minY + nx.shift;
                    return dstA + t * (dstB - dstA);
                  }
                }
              }
              const last = orderedSpans[orderedSpans.length - 1];
              return y + last.shift;
            };

            const xPad = COL_PAD;
            const xShift = COL_PAD - (cm.minX || 0);
            if (cm.connRes && Array.isArray(cm.connRes.children)) {
              for (const cn of cm.connRes.children) {
                const pm = cm.portalMeta.get(cn.id);
                const t = pm ? pm.tier : cm.tierOfId.get(cn.id);
                const sp = cm.rungSpans.get(t);
                const bg = bandGeom.get(t);
                if (!sp || !bg) continue;
                const localX = Math.round(xShift + cn.x);
                const localY = Math.round(bg.contentY + (cn.y - sp.minY));
                if (pm) {
                  if (colEl && typeof doc.createElement === "function") {
                    const div = doc.createElement("div");
                    const isOut = pm.dir === "out";
                    const isActive = !!(model.selectedId && (pm.owner === model.selectedId || pm.items.some(x => x.id === model.selectedId)));
                    div.className = "gv-portal " + (isOut ? "gv-portal-out" : "gv-portal-in");
                    div.setAttribute("data-portal-id", pm.id);
                    div.setAttribute("data-portal-owner", pm.owner);
                    div.setAttribute("data-portal-dir", pm.dir);
                    if (isActive) div.setAttribute("data-portal-active", "true");
                    div.style.left = localX + "px";
                    div.style.top = localY + "px";
                    div.style.width = pm.w + "px";
                    div.style.height = pm.h + "px";
                    const arrowGlyph = isOut ? "⇢" : "⇠";
                    const rowsHtml = pm.items.slice(0, 3).map(ref => {
                      const href = "#/" + ref.kind + "/" + esc(encodeURIComponent(ref.id));
                      const tip = (isOut ? "Unblocks " : "Depends on ") + ref.id + (ref.title ? " — " + ref.title : "") + " in " + ref.trib;
                      return '<div class="gv-portal-row" title="' + esc(tip) + '">' +
                        '<span aria-hidden="true">' + arrowGlyph + "</span>" +
                        '<span class="gv-portal-trib">' + esc(ref.trib) + "/</span>" +
                        '<a class="lk mono" href="' + href + '" data-gv-jump="' + esc(ref.id) + '" data-gv-jump-trib="' + esc(ref.trib) + '" data-gv-jump-proj="' + esc(ref.proj || "") + '">' + esc(ref.id) + "</a>" +
                      "</div>";
                    }).join("") + (pm.items.length > 3
                      ? '<div class="gv-portal-row"><a class="lk" href="#/ticket/' + esc(encodeURIComponent(pm.owner)) + '" data-gv-jump="' + esc(pm.owner) + '">+' + (pm.items.length - 3) + " more in sidepane</a></div>"
                      : "");
                    div.innerHTML = rowsHtml;
                    colEl.appendChild(div);
                  }
                  absPos.set(cn.id, { x: cg.x + localX, y: localY });
                  continue;
                }
                const art = typeof doc.querySelector === "function" ? doc.querySelector('.gv-river [data-node-id="' + cn.id + '"]') : null;
                if (art) {
                  art.style.left = localX + "px";
                  art.style.top = localY + "px";
                  art.style.height = nh + "px";
                  art.setAttribute("data-x", String(cg.x + localX));
                  art.setAttribute("data-y", String(localY));
                }
                absPos.set(cn.id, { x: cg.x + localX, y: localY });
              }
              const edgeById = new Map();
              for (const x of cm.intraEdges) edgeById.set(x.id, x);
              for (const x of cm.portalEdges) edgeById.set(x.id, x);
              for (const ee of cm.connRes.edges || []) {
                const sec = ee.sections && ee.sections[0];
                if (!sec || !sec.startPoint || !sec.endPoint) continue;
                const pts = [sec.startPoint].concat(sec.bendPoints || [], [sec.endPoint]);
                const d = pts.map((pt, i) => (i === 0 ? "M " : " L ") + Math.round(cg.x + xShift + pt.x) + " " + Math.round(mapY(pt.y))).join("");
                const orig = edgeById.get(ee.id);
                if (!orig) continue;
                if (orig._portalDir) {
                  if (typeof doc.createElementNS === "function") {
                    const pEl = doc.createElementNS(svgNS, "path");
                    pEl.setAttribute("class", "gv-edge gv-edge-portal " + (orig._portalDir === "out" ? "gv-edge-portal-out" : "gv-edge-portal-in"));
                    pEl.setAttribute("d", d);
                    pEl.setAttribute("data-from", orig._from);
                    pEl.setAttribute("data-to", orig._to);
                    pEl.setAttribute("data-portal-edge", orig._portalDir);
                    if (model.selectedId && orig._owner === model.selectedId) {
                      pEl.setAttribute("data-highlight", orig._portalDir === "out" ? "down" : "up");
                    }
                    pEl.setAttribute("marker-end", "url(#gv-arrow)");
                    svg.appendChild(pEl);
                  }
                  continue;
                }
                const pEl = pathByKey.get(orig._from + "->" + orig._to);
                if (pEl) pEl.setAttribute("d", d);
              }
            }
            // Place isolated (0-edge) cards neatly per rung beside or below the ELK tree.
            for (const tier of activeTiers) {
              const iso = cm.isoByTier.get(tier) || [];
              if (!iso.length) continue;
              const sp = cm.rungSpans.get(tier);
              const bg = bandGeom.get(tier);
              if (!bg) continue;
              const sideFits = sp && cm.connW <= nw + 36 && (cm.connW + 12 + nw <= cm.colW - COL_PAD * 2 + 2);
              if (sideFits) {
                const sx = xPad + cm.connW + 12;
                for (let i = 0; i < iso.length; i++) {
                  const localY = Math.round(bg.contentY + i * (nh + STACK_GAP));
                  const art = typeof doc.querySelector === "function" ? doc.querySelector('.gv-river [data-node-id="' + iso[i].id + '"]') : null;
                  if (art) {
                    art.style.left = sx + "px";
                    art.style.top = localY + "px";
                    art.style.height = nh + "px";
                    art.setAttribute("data-x", String(cg.x + sx));
                    art.setAttribute("data-y", String(localY));
                  }
                  absPos.set(iso[i].id, { x: cg.x + sx, y: localY });
                }
              } else {
                const y0 = sp ? bg.contentY + Math.ceil(sp.maxY - sp.minY) + 12 : bg.contentY;
                const availW = cm.colW - COL_PAD * 2;
                const cols = Math.max(1, Math.min(sp ? 3 : (iso.length >= 6 ? 2 : 1), Math.floor((availW + 10) / (nw + 10))));
                for (let i = 0; i < iso.length; i++) {
                  const localX = Math.round(xPad + (i % cols) * (nw + 10));
                  const localY = Math.round(y0 + Math.floor(i / cols) * (nh + STACK_GAP));
                  const art = typeof doc.querySelector === "function" ? doc.querySelector('.gv-river [data-node-id="' + iso[i].id + '"]') : null;
                  if (art) {
                    art.style.left = localX + "px";
                    art.style.top = localY + "px";
                    art.style.height = nh + "px";
                    art.setAttribute("data-x", String(cg.x + localX));
                    art.setAttribute("data-y", String(localY));
                  }
                  absPos.set(iso[i].id, { x: cg.x + localX, y: localY });
                }
              }
            }
          }

          // Cross-tributary edges: smooth clean cubic arcs (shown when Cross: Lines is toggled).
          for (const e of model.edges) {
            if (!e.crossTrib && !e.cycleBack) continue;
            const fp = absPos.get(e.from), tp = absPos.get(e.to);
            const pEl = pathByKey.get(e.from + "->" + e.to);
            if (!fp || !tp || !pEl) continue;
            const goingRight = tp.x >= fp.x;
            const x1 = goingRight ? fp.x + nw : fp.x;
            const y1 = Math.round(fp.y + nh * 0.55);
            const x2 = goingRight ? tp.x : tp.x + nw;
            const y2 = Math.round(tp.y + nh * 0.45);
            const dx = Math.max(40, Math.round(Math.abs(x2 - x1) * 0.35));
            const cx1 = goingRight ? x1 + dx : x1 - dx;
            const cx2 = goingRight ? x2 - dx : x2 + dx;
            pEl.setAttribute("d", "M " + x1 + " " + y1 + " C " + cx1 + " " + y1 + ", " + cx2 + " " + y2 + ", " + x2 + " " + y2);
          }

          for (const colEl of svg.parentNode ? svg.parentNode.querySelectorAll(".gv-col") : []) {
            colEl.style.height = totalH + "px";
          }
          svg.setAttribute("width", String(totalW));
          svg.setAttribute("height", String(totalH));
          svg.setAttribute("viewBox", "0 0 " + totalW + " " + totalH);
          svg.setAttribute("data-portals", usePortals ? "true" : "false");
          const canvas = svg.closest ? svg.closest(".gv-canvas") : null;
          if (canvas) {
            canvas.style.width = totalW + "px";
            canvas.style.height = totalH + "px";
            canvas.setAttribute("data-layout-mode", "elk");
            canvas.setAttribute("data-portals", usePortals ? "true" : "false");
            canvas.setAttribute("data-elk-applied", key);
            const wrap = canvas.closest ? canvas.closest(".gv-zoom-wrap") : null;
            if (wrap) {
              wrap.style.width = Math.ceil(totalW * GV.zoom) + "px";
              wrap.style.height = Math.ceil(totalH * GV.zoom) + "px";
            }
          }
          if (_pendingScrollId) {
            const pid = _pendingScrollId;
            _pendingScrollId = "";
            scrollToNode(pid);
          }
        }).catch(() => {});
      } catch (_e) {}
    }
    const ST = { resp: null, etag: "", err: null, views: [], query: { measure: "tokens_total", divide_by: "none", slice: "stage", time_bucket: "day", range: "all" }, viewName: "", busy: false, lastModel: null };
    function statsScopeWithTickets(model) {
      const sc = model && model.statsScope ? Object.assign({}, model.statsScope) : { key: "filtered:0", label: "Filtered view (0 units)", count: 0, done: 0, active: 0, blocked: 0, future: 0 };
      const byId = (model && model.byId) || {};
      if (sc.key && sc.key.startsWith("item:")) {
        const id = sc.key.slice(5);
        const item = byId[id];
        if (item && Array.isArray(item.members) && item.members.length) sc.ticketIds = item.members.filter(m => !String(m).startsWith("R"));
        else if (!id.startsWith("R")) sc.ticketIds = [id];
        else sc.ticketIds = [];
      } else if (model && Array.isArray(model.nodes)) {
        const ids = [];
        for (const n of model.nodes) {
          if (n && Array.isArray(n.members) && n.members.length) {
            for (const m of n.members) if (!String(m).startsWith("R")) ids.push(m);
          } else if (n && n.id && !String(n.id).startsWith("R")) ids.push(n.id);
        }
        sc.ticketIds = Array.from(new Set(ids));
      }
      return sc;
    }
    function renderStatsSlot(model) {
      return R.stats.view({ scope: statsScopeWithTickets(model), resp: ST.resp, err: ST.err, query: ST.query, views: ST.views, viewName: ST.viewName });
    }
    function refreshStats() {
      if (!LIVE.on || !GV.statsOpen || ST.busy) return;
      ST.busy = true;
      const hdrs = ST.etag ? { "If-None-Match": ST.etag } : {};
      g.fetch("/api/stats", { cache: "no-store", headers: hdrs }).then(r => {
        if (r.status === 304) return { unchanged: true };
        const etag = r.headers && typeof r.headers.get === "function" ? (r.headers.get("etag") || "") : "";
        return r.text().then(txt => ({ ok: r.ok, status: r.status, etag, data: txt ? JSON.parse(txt) : null }));
      }).then(res => {
        if (res.unchanged) return;
        if (!res.ok) { ST.err = "HTTP " + res.status; return; }
        ST.resp = res.data;
        ST.etag = res.etag || ST.etag;
        ST.views = (res.data && Array.isArray(res.data.views)) ? res.data.views : ST.views;
        ST.err = null;
        if (ST.lastModel) syncStatsSlot(ST.lastModel);
      }).catch(e => { ST.err = e && e.message ? e.message : String(e); }).then(() => { ST.busy = false; });
    }
    function postStatsView(payload) {
      if (!LIVE.on) return;
      g.fetch("/api/stats/views", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      }).then(r => r.text().then(txt => ({ ok: r.ok, status: r.status, data: txt ? JSON.parse(txt) : null }))).then(res => {
        if (!res.ok) { ST.err = (res.data && res.data.why) || ("HTTP " + res.status); }
        else { ST.views = (res.data && Array.isArray(res.data.views)) ? res.data.views : ST.views; ST.err = null; }
        if (ST.lastModel) syncStatsSlot(ST.lastModel);
      }).catch(e => { ST.err = e && e.message ? e.message : String(e); if (ST.lastModel) syncStatsSlot(ST.lastModel); });
    }
    function syncStatsSlot(model) {
      ST.lastModel = model;
      scheduleElkRoute(model);
      const el = typeof g.document.querySelector === "function" ? g.document.querySelector('[data-slot="plan.stats"]') : null;
      if (el) {
        el.innerHTML = renderStatsSlot(model);
      }
    }
    let shellKeyState = { pendingGAt: 0 };
    function switchShellView(viewName) {
      const active = R.shell.viewForRoute({ view: viewName });
      if (typeof g.syncShellView === "function") {
        g.syncShellView(active);
        return;
      }
      const wrap = typeof doc.querySelector === "function" ? doc.querySelector("#pg-body .shell-views") : null;
      if (wrap) {
        wrap.setAttribute("data-active-view", active);
        const panels = typeof wrap.querySelectorAll === "function" ? wrap.querySelectorAll("[data-shell-panel]") : [];
        for (const panel of panels) {
          panel.hidden = panel.getAttribute("data-shell-panel") !== active;
        }
      }
      const tabs = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll("#top nav.shell-nav [data-shell-view]") : [];
      for (const tab of tabs) {
        const on = tab.getAttribute("data-shell-view") === active;
        tab.setAttribute("data-active", on ? "true" : "false");
        if (on) tab.setAttribute("aria-current", "page");
        else tab.removeAttribute("aria-current");
      }
      const filters = typeof doc.getElementById === "function" ? doc.getElementById("gv-filters") : null;
      if (filters) filters.hidden = active !== "plan";
    }
    function updateShellBadges() {
      const inboxEl = typeof doc.querySelector === "function" ? doc.querySelector('#top [data-shell-badge="inbox"]') : null;
      if (inboxEl) {
        const n = R.shell.inboxBadgeCount(AP.resp);
        inboxEl.textContent = n > 0 ? String(n) : "";
        inboxEl.hidden = n <= 0;
      }
    }
    function paintPlanTop(model) {
      const top = $("#top");
      if (!top) return;
      const html = R.plan.renderTopFilters(model, { filtersOpen: GV.filtersOpen });
      const active = R.shell.viewForRoute(st.route);
      const existing = typeof doc.getElementById === "function" ? doc.getElementById("gv-filters") : null;
      if (existing) {
        if (existing.outerHTML !== html) withFocus(() => { existing.outerHTML = html; });
        const cur = typeof doc.getElementById === "function" ? doc.getElementById("gv-filters") : null;
        if (cur) cur.hidden = active !== "plan";
        return;
      }
      if (typeof top.insertAdjacentHTML === "function") {
        withFocus(() => { top.insertAdjacentHTML("beforeend", html); });
        const cur = typeof doc.getElementById === "function" ? doc.getElementById("gv-filters") : null;
        if (cur) cur.hidden = active !== "plan";
      }
    }
    function paintPlanDrawers() {
      const qs = s => (typeof doc.querySelector === "function" ? doc.querySelector(s) : null);
      const suEl = qs('.gv-drawer[data-drawer="setup"]');
      if (suEl) {
        suEl.setAttribute("data-open", GV.setupOpen ? "true" : "false");
        const b = suEl.querySelector('[data-region="setup-body"]');
        if (b && GV.setupOpen) b.innerHTML = R.setup.view({ hasToken: !!ownerToken, data: SU.data, draft: SU.draft, err: SU.err, saving: SU.saving, saveMsg: SU.saveMsg, saveErr: SU.saveErr });
      }
      const covEl = qs('.gv-drawer[data-drawer="coverage"]');
      if (covEl) {
        covEl.setAttribute("data-open", GV.coverageOpen ? "true" : "false");
        const b = covEl.querySelector('[data-region="coverage-body"]');
        if (b && GV.coverageOpen) b.innerHTML = R.coverage({ surfaces: REG(), live: Object.keys(SURF), units: UN, approvals: AP.resp });
      }
      const spEl = qs(".gv-sidepane");
      if (spEl) {
        const spOpen = GV.sidepaneOpen && (GV.sidepaneView === "trib" ? !!GV.selectedTrib : !!GV.selectedId);
        const spViewAttr = GV.sidepaneView === "trib" ? "trib" : (GV.sidepaneView === "walkthrough" ? "walkthrough" : "item");
        spEl.setAttribute("data-open", spOpen ? "true" : "false");
        spEl.setAttribute("data-expanded", GV.sidepaneExpanded ? "true" : "false");
        spEl.setAttribute("data-selected", spOpen && spViewAttr !== "trib" && GV.selectedId ? GV.selectedId : "");
        spEl.setAttribute("data-sp-view", spViewAttr);
        spEl.setAttribute("data-selected-trib", spOpen && GV.selectedTrib ? GV.selectedTrib : "");
      }
      const stEl = qs(".gv-stats-pane");
      if (stEl) stEl.setAttribute("data-open", GV.statsOpen ? "true" : "false");
    }
    function apFactsNow() {
      return AP.resp && AP.resp.state === "ok" && AP.resp.facts && typeof AP.resp.facts === "object" && !Array.isArray(AP.resp.facts) ? AP.resp.facts : null;
    }
    function updateActionsOverlay() {
      function measureSvgOverlayLines(riverEl, drawerEl, cards, mode, hoverId, selectedItemId) {
        const vr = riverEl.getBoundingClientRect();
        const clip = {
          x: Math.round(vr.left),
          y: Math.round(vr.top),
          w: Math.max(0, Math.round(vr.right - vr.left)),
          h: Math.max(0, Math.round(vr.bottom - vr.top)),
        };
        const dr = drawerEl && typeof drawerEl.getBoundingClientRect === "function" ? drawerEl.getBoundingClientRect() : null;
        const clipDrawer = !!(dr && dr.height > 24);
        const out = [];
        for (const card of cards) {
          const aid = card.getAttribute("data-act-id") || "";
          const itemId = card.getAttribute("data-act-item") || "";
          if (mode === "hover" && (!hoverId || aid !== hoverId)) continue;
          if (mode === "hover" && selectedItemId && itemId !== selectedItemId) continue;
          const trib = card.getAttribute("data-trib") || "";
          if (!trib) continue;
          const target = doc.querySelector('.gp-trib-card[data-col-trib="' + trib + '"]');
          if (!target || typeof target.getBoundingClientRect !== "function" || typeof card.getBoundingClientRect !== "function") continue;
          const cr = card.getBoundingClientRect();
          if (clipDrawer && (cr.bottom < dr.top + 4 || cr.top > dr.bottom - 4)) continue;
          const tr = target.getBoundingClientRect();
          if (!(tr.right >= vr.left + 4 && tr.left <= vr.right - 4)) continue;
          if (!(tr.top >= vr.top + 4 && tr.top <= vr.bottom - 4)) continue;
          const sx = Math.round(cr.right);
          const sy = Math.round((cr.top + cr.bottom) / 2);
          const tx = Math.round(tr.left);
          const ty = Math.round(tr.top);
          out.push({
            id: aid,
            kind: card.getAttribute("data-kind") || "",
            trib,
            hi: !!hoverId && aid === hoverId,
            d: R.plan.corner45Path(sx, sy, tx, ty),
          });
        }
        return { clip, segs: out };
      }
      const svg = typeof doc.querySelector === "function" ? doc.querySelector("#gp-overlay-svg") : null;
      if (!svg) return;
      const mode = GV.linesMode === "bus" ? "bus" : "hover";
      svg.setAttribute("data-lines-mode", mode);
      if (!GV.actionsOpen || GV.layout !== "grand-plan") {
        svg.innerHTML = "";
        return;
      }
      const riverEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-river") : null;
      if (!riverEl) {
        svg.innerHTML = "";
        return;
      }
      const drawerEl = typeof doc.querySelector === "function" ? doc.querySelector('[data-region="actions-drawer"]') : null;
      const cards = typeof doc.querySelectorAll === "function"
        ? Array.from(doc.querySelectorAll('[data-region="actions-drawer"] .gp-act-card'))
        : [];
      if (!cards.length) {
        svg.innerHTML = "";
        return;
      }
      const selectedItemId = (GV.sidepaneOpen && GV.sidepaneView !== "trib" && GV.selectedId) ? String(GV.selectedId) : "";
      const res = measureSvgOverlayLines(riverEl, drawerEl, cards, mode, GV.hoverAction, selectedItemId);
      if (!res.segs.length) {
        svg.innerHTML = "";
        return;
      }
      svg.innerHTML = '<defs><clipPath id="gp-river-clip"><rect x="' + res.clip.x + '" y="' + res.clip.y + '" width="' + res.clip.w + '" height="' + res.clip.h + '"></rect></clipPath></defs><g clip-path="url(#gp-river-clip)">' +
        res.segs.map(s =>
          '<path class="gp-ov-line" data-kind="' + esc(s.kind) + '" data-trib="' + esc(s.trib) + '" data-act-id="' + esc(s.id) + '" data-hi="' + (s.hi ? "true" : "false") + '" d="' + esc(s.d) + '"></path>'
        ).join("") + "</g>";
    }
    function paintPlan(keepSlots) {
      if (!LIVE.on) return;
      ensurePage("plan-live");
      const model = planModel();
      const apFacts = apFactsNow();
      const actions = R.plan.buildActions(model, apFacts);
      const mockApi = typeof MOCK !== "undefined" ? MOCK : g.MOCK;
      if (mockApi && typeof mockApi.set === "function") mockApi.set({ scope: model.statsScope });
      paintPlanTop(model);
      const bodyEl = $("#pg-body");
      const qs = s => (typeof doc.querySelector === "function" ? doc.querySelector(s) : null);
      const existingShell = bodyEl && typeof bodyEl.querySelector === "function" ? bodyEl.querySelector(".gv-shell") : null;
      if (keepSlots && existingShell) {
        existingShell.setAttribute("data-actions-open", GV.actionsOpen ? "true" : "false");
        const oldActDrawer = existingShell.querySelector('[data-region="actions-drawer"]');
        const freshActHtml = R.plan.renderActionsDrawer(actions, { open: GV.actionsOpen, filter: GV.actionFilter, owner: !!ownerToken, hoverAction: GV.hoverAction });
        if (oldActDrawer) {
          oldActDrawer.outerHTML = freshActHtml;
        }
        const mainEl = existingShell.querySelector(".gv-main");
        const outEl = existingShell.querySelector(".gv-outbox");
        const spEl = existingShell.querySelector(".gv-sidepane");
        if (mainEl) {
          const riverEl = mainEl.querySelector(".gv-river");
          const freshRiverHtml = R.plan.renderRiver(model, {
            layout: GV.layout, zoom: GV.zoom, crossLines: GV.crossLines, actions, actionsOpen: GV.actionsOpen, linesMode: GV.linesMode,
            ownerMode: !!ownerToken, talkAddr: OWN.talkAddr, talkNote: OWN.talkNote, talkErr: OWN.talkErr, talkMsg: OWN.talkMsg,
          });
          const freshBanners = R.plan.renderBanners(model);
          const tmp = doc.createElement("div");
          tmp.innerHTML = freshRiverHtml;
          const oldTb = mainEl.querySelector(".gv-toolbar");
          const newTb = tmp.querySelector(".gv-toolbar");
          if (oldTb && newTb) {
            const parEl = oldTb.querySelector("[data-parallel-count]");
            const freshPar = newTb.querySelector("[data-parallel-count]");
            if (parEl && freshPar) {
              parEl.setAttribute("data-parallel-count", freshPar.getAttribute("data-parallel-count"));
              parEl.textContent = freshPar.textContent;
            }
            const idxEl = oldTb.querySelector("[data-idx-count]");
            const freshIdx = newTb.querySelector("[data-idx-count]");
            if (idxEl && freshIdx) {
              idxEl.className = freshIdx.className;
              idxEl.setAttribute("data-idx-count", freshIdx.getAttribute("data-idx-count"));
              idxEl.textContent = freshIdx.textContent;
            }
            const zBtn = oldTb.querySelector(".gv-zoom-val");
            const freshZ = newTb.querySelector(".gv-zoom-val");
            if (zBtn && freshZ) zBtn.textContent = freshZ.textContent;
            for (const actName of ["layout-grand-plan", "layout-columns", "layout-elk", "cross-toggle"]) {
              const bOld = oldTb.querySelector('[data-gv-act="' + actName + '"]');
              const bNew = newTb.querySelector('[data-gv-act="' + actName + '"]');
              if (bOld && bNew) {
                bOld.setAttribute("aria-pressed", bNew.getAttribute("aria-pressed"));
                bOld.textContent = bNew.textContent;
              }
            }
            const oldActTog = oldTb.querySelector('[data-gv-act="toggle-actions"]');
            const newActTog = newTb.querySelector('[data-gv-act="toggle-actions"]');
            if (oldActTog && newActTog) {
              oldActTog.setAttribute("aria-expanded", newActTog.getAttribute("aria-expanded"));
              oldActTog.innerHTML = newActTog.innerHTML;
            }
            const oldLines = oldTb.querySelector('[data-gv-act="gp-lines-toggle"]');
            const newLines = newTb.querySelector('[data-gv-act="gp-lines-toggle"]');
            if (oldLines && newLines) {
              oldLines.setAttribute("aria-pressed", newLines.getAttribute("aria-pressed"));
              oldLines.textContent = newLines.textContent;
            } else if (oldLines && !newLines) {
              if (oldLines.remove) oldLines.remove();
            } else if (!oldLines && newLines) {
              if (oldActTog && typeof oldActTog.insertAdjacentHTML === "function") {
                oldActTog.insertAdjacentHTML("afterend", newLines.outerHTML);
              }
            }
            const oldCross = oldTb.querySelector('[data-gv-act="cross-toggle"]');
            const newCross = newTb.querySelector('[data-gv-act="cross-toggle"]');
            if (oldCross && !newCross) {
              const oldGrp = oldCross.closest ? oldCross.closest(".gv-ctl-group") : null;
              if (oldGrp && oldGrp.remove) oldGrp.remove();
            } else if (!oldCross && newCross) {
              const layBtn = oldTb.querySelector('[data-gv-act="layout-elk"]');
              const layGrp = layBtn && layBtn.closest ? layBtn.closest(".gv-ctl-group") : null;
              const newGrp = newCross.closest ? newCross.closest(".gv-ctl-group") : null;
              if (layGrp && newGrp && typeof layGrp.insertAdjacentHTML === "function") {
                layGrp.insertAdjacentHTML("afterend", newGrp.outerHTML);
              }
            }
          }
          const oldStrip = mainEl.querySelector(".gv-trib-strip");
          const newStrip = tmp.querySelector(".gv-trib-strip");
          if (oldStrip && newStrip) oldStrip.outerHTML = newStrip.outerHTML;
          else if (oldStrip && !newStrip) oldStrip.remove();
          else if (!oldStrip && newStrip && riverEl && typeof riverEl.insertAdjacentHTML === "function") riverEl.insertAdjacentHTML("beforebegin", newStrip.outerHTML);
          const newRiver = tmp.querySelector(".gv-river");
          if (riverEl && newRiver) {
            riverEl.setAttribute("data-river-mode", newRiver.getAttribute("data-river-mode") || "");
            riverEl.innerHTML = newRiver.innerHTML;
          }
          const oldBan = mainEl.querySelector(".gv-banners");
          if (oldBan) {
            if (oldBan.outerHTML !== freshBanners) oldBan.outerHTML = freshBanners;
          } else if (freshBanners && typeof mainEl.insertAdjacentHTML === "function") mainEl.insertAdjacentHTML("afterbegin", freshBanners);
        }
        if (outEl) {
          const tmp = doc.createElement("div");
          tmp.innerHTML = R.plan.renderOutbox(model, {
            outboxTab: GV.outboxTab,
            ownerMode: !!ownerToken, talkAddr: OWN.talkAddr, talkNote: OWN.talkNote, talkErr: OWN.talkErr, talkMsg: OWN.talkMsg,
          });
          const freshOut = tmp.querySelector(".gv-outbox");
          if (freshOut) {
            const oldHdr = outEl.querySelector(".gv-outbox-h");
            const newHdr = freshOut.querySelector(".gv-outbox-h");
            if (oldHdr && newHdr) oldHdr.innerHTML = newHdr.innerHTML;
            const oldTabs = outEl.querySelector(".gv-outbox-tabs");
            const newTabs = freshOut.querySelector(".gv-outbox-tabs");
            if (oldTabs && newTabs) oldTabs.innerHTML = newTabs.innerHTML;
            const oldNote = outEl.querySelector('[data-region="outbox-note"]');
            const newNote = freshOut.querySelector('[data-region="outbox-note"]');
            if (oldNote && newNote) oldNote.innerHTML = newNote.innerHTML;
            for (const grp of ["questions", "blocking", "opportunistic"]) {
              const oldG = outEl.querySelector('[data-outbox-group="' + grp + '"]');
              const newG = freshOut.querySelector('[data-outbox-group="' + grp + '"]');
              if (oldG && newG) {
                oldG.innerHTML = newG.innerHTML;
                if (newG.hasAttribute("hidden")) oldG.setAttribute("hidden", "");
                else oldG.removeAttribute("hidden");
              }
            }
          }
        }
        if (spEl) {
          if (GV.sidepaneOpen && GV.sidepaneView !== "trib" && GV.selectedId) ensureItemDetail(GV.selectedId);
          const tmp = doc.createElement("div");
          tmp.innerHTML = R.plan.renderSidepane(model, {
            open: GV.sidepaneOpen,
            sidepaneExpanded: GV.sidepaneExpanded,
            sidepaneView: GV.sidepaneView,
            selectedTrib: GV.selectedTrib,
            originTrib: GV.originTrib,
            walkStep: GV.walkStep,
            walkReturn: GV.walkReturn,
            sidepaneTab: GV.sidepaneTab,
            itemDetail: GV.selectedId ? ITEM_CACHE.get(GV.selectedId) : null,
            units: UN, approvals: AP.resp, themes: TH.resp, nowMs: Date.now(),
            ownerMode: !!ownerToken, talkAddr: OWN.talkAddr, talkNote: OWN.talkNote, talkErr: OWN.talkErr, talkMsg: OWN.talkMsg,
          });
          const freshSp = tmp.querySelector(".gv-sidepane");
          if (freshSp) {
            spEl.setAttribute("data-open", freshSp.getAttribute("data-open"));
            spEl.setAttribute("data-expanded", freshSp.getAttribute("data-expanded") || "false");
            spEl.setAttribute("data-selected", freshSp.getAttribute("data-selected"));
            spEl.setAttribute("data-sp-view", freshSp.getAttribute("data-sp-view"));
            spEl.setAttribute("data-selected-trib", freshSp.getAttribute("data-selected-trib"));
            const oldH = spEl.querySelector(".gv-pane-h"), newH = freshSp.querySelector(".gv-pane-h");
            if (oldH && newH) oldH.innerHTML = newH.innerHTML;
            const oldB = spEl.querySelector(".gv-sp-body"), newB = freshSp.querySelector(".gv-sp-body");
            if (oldB && newB) oldB.innerHTML = newB.innerHTML;
          }
        }
        syncStatsSlot(model);
        paintPlanDrawers();
        paintOwnerSlot();
        paintPlanSidepaneOwner();
        updateActionsOverlay();
        paintRunControlsSlot();
        paintSidepaneRunSlot();
        paintPlanTalkSlots();
        switchShellView(R.shell.viewForRoute(st.route));
        updateShellBadges();
        return;
      }
      withFocus(() => {
        $("#pg-h").innerHTML = "";
        if (GV.sidepaneOpen && GV.sidepaneView !== "trib" && GV.selectedId) ensureItemDetail(GV.selectedId);
        const shellHtml = R.plan.renderShell(model, {
          layout: GV.layout,
          zoom: GV.zoom,
          crossLines: GV.crossLines,
          outboxTab: GV.outboxTab,
          actions,
          actionsOpen: GV.actionsOpen,
          actionFilter: GV.actionFilter,
          linesMode: GV.linesMode,
          hoverAction: GV.hoverAction,
          owner: !!ownerToken,
          sidepaneOpen: GV.sidepaneOpen,
          sidepaneExpanded: GV.sidepaneExpanded,
          sidepaneView: GV.sidepaneView,
          selectedTrib: GV.selectedTrib,
          originTrib: GV.originTrib,
          walkStep: GV.walkStep,
          walkReturn: GV.walkReturn,
          sidepaneTab: GV.sidepaneTab,
          itemDetail: GV.selectedId ? ITEM_CACHE.get(GV.selectedId) : null,
          statsOpen: GV.statsOpen,
          setupOpen: GV.setupOpen,
          coverageOpen: GV.coverageOpen,
          setupHtml: GV.setupOpen ? R.setup.view({ hasToken: !!ownerToken, data: SU.data, draft: SU.draft, err: SU.err, saving: SU.saving, saveMsg: SU.saveMsg, saveErr: SU.saveErr }) : "",
          coverageHtml: GV.coverageOpen ? R.coverage({ surfaces: REG(), live: Object.keys(SURF), units: UN, approvals: AP.resp }) : "",
          units: UN,
          approvals: AP.resp,
          themes: TH.resp,
          nowMs: Date.now(),
          ownerMode: !!ownerToken,
          talkAddr: OWN.talkAddr,
          talkNote: OWN.talkNote,
          talkErr: OWN.talkErr,
          talkMsg: OWN.talkMsg,
        });
        const activeView = R.shell.viewForRoute(st.route);
        $("#pg-body").innerHTML = '<div class="shell-views" data-active-view="' + esc(activeView) + '">' +
          '<section class="shell-panel" data-shell-panel="plan" data-view-slot="plan"' + (activeView !== "plan" ? " hidden" : "") + ">" + fill(shellHtml, st.route) + "</section>" +
          R.shell.VIEWS.filter(v => v.id !== "plan").map(v =>
            '<section class="shell-panel" data-shell-panel="' + v.id + '" data-view-slot="' + v.id + '"' + (activeView !== v.id ? " hidden" : "") + ">" + R.shell.renderSlotPlaceholder(v.id) + "</section>"
          ).join("") +
          "</div>";
      });
      syncStatsSlot(model);
      if (qs(".gv-sidepane")) paintPlanDrawers();
      paintOwnerSlot();
      paintPlanSidepaneOwner();
      updateActionsOverlay();
      paintRunControlsSlot();
      paintSidepaneRunSlot();
      switchShellView(R.shell.viewForRoute(st.route));
      updateShellBadges();
    }
    function applyPlanRoute() {
      if (typeof normalizeCanonicalHash === "function" && st.route && st.route.canonical) normalizeCanonicalHash(st.route);
      const key = String(g.location.hash || "") || "#/plan";
      if (key === GV.appliedRouteKey) return;
      GV.appliedRouteKey = key;
      const r = st.route || {};
      if (r.kind === "ticket" || r.kind === "raft" || r.kind === "approvals") {
        if (r.id) openItemDetail(r.id);
      } else if (r.kind === "project" && r.id) {
        if (GV.projects.indexOf(r.id) < 0) GV.projects.push(r.id);
      } else if (r.kind === "tributary" && r.id) {
        if (GV.tributaries.indexOf(r.id) < 0) GV.tributaries.push(r.id);
      }
      if (r.view === "setup") GV.setupOpen = true;
      else if (r.view === "coverage") GV.coverageOpen = true;
    }
    function paintSetup() {
      if (!LIVE.on) return;
      if (isPlanPage()) {
        GV.setupOpen = true;
        paintPlan(true);
        return;
      }
      if (st.view !== "setup") return;
      ensurePage("setup-live");
      const v = $("#view"), sc = v.scrollTop;
      withFocus(() => {
        $("#pg-h").innerHTML = "";
        $("#pg-body").innerHTML = R.setup.view({ hasToken: !!ownerToken, data: SU.data, draft: SU.draft, err: SU.err, saving: SU.saving, saveMsg: SU.saveMsg, saveErr: SU.saveErr });
      });
      v.scrollTop = sc;
    }
    function refreshSetup() {
      if (!LIVE.on || !ownerToken || SU.busy) return;
      SU.busy = true;
      g.fetch("/api/setup", { cache: "no-store", headers: { "X-Zn-Token": ownerToken } }).then(r => (r.ok ? r.json() : r.text().then(t => Promise.reject(new Error(t || "HTTP " + r.status))))).then(d => {
        SU.data = d; SU.err = null; syncDraftFromData(d);
      }).catch(e => {
        SU.err = e && e.message ? e.message : String(e);
      }).then(() => {
        SU.busy = false;
        if (st.view === "setup" || GV.setupOpen) { paintSetup(); updateBadge(); }
      });
    }
    function saveSetup() {
      if (!LIVE.on || !ownerToken || SU.saving || !SU.draft) return;
      SU.saving = true; SU.saveErr = ""; SU.saveMsg = "";
      paintSetup();
      g.fetch("/api/setup", {
        method: "POST",
        cache: "no-store",
        headers: { "Content-Type": "application/json", "X-Zn-Token": ownerToken },
        body: JSON.stringify(SU.draft),
      }).then(r => (r.ok ? r.json() : r.text().then(t => Promise.reject(new Error(t || "HTTP " + r.status))))).then(d => {
        SU.data = d; SU.err = null; SU.saveErr = ""; SU.saveMsg = "Configuration saved."; syncDraftFromData(d);
      }).catch(e => {
        SU.saveErr = e && e.message ? e.message : String(e);
      }).then(() => {
        SU.saving = false;
        if (st.view === "setup" || GV.setupOpen) { paintSetup(); updateBadge(); }
      });
    }
    /* what is on show is repainted only when what it is made of changed: an event that changes nothing repaints nothing (the reader's
       place, a half-written message and the scroll position are not touched) */
    function repaint() { const s = viewSurface(); if (s) { s.paint(); withParts(); } }
    /* one GET of a facts file: true when what it says (or whether it could be read) differs from the last time */
    const BAD_BODY = why => ({ state: "unreadable", why });
    function getFacts(url, S) {
      return g.fetch(url, { cache: "no-store", headers: S.etag ? { "If-None-Match": S.etag } : {} }).then(r => {
        if (r.status === 304) return null; // the tag it holds is still the file: nothing to read, nothing to repaint
        if (!r.ok) return Promise.reject(new Error("HTTP " + r.status));
        S.tag = (r.headers && r.headers.get && r.headers.get("ETag")) || null;
        return r.text();
      }).then(text => {
        const was = S.err; S.err = null;
        if (text === null) return was !== null;
        if (text === S.raw) { S.etag = S.tag; return was !== null; }
        let parsed = null;
        try { parsed = JSON.parse(text); } catch (e) { parsed = null; }
        if (parsed === null || typeof parsed !== "object") {
          /* a body that is not facts: said in words, the old facts are not left on screen as current, no tag or text is kept (so no 304 can
             confirm it) and the next event asks again */
          const same = S.bad === true;
          S.bad = true; S.raw = null; S.etag = null;
          S.resp = BAD_BODY("The facts cannot be read: the daemon sent text that is not valid JSON (a truncated or damaged answer). The page asks again at the next event.");
          return !same || was !== null;
        }
        S.bad = false; S.resp = parsed; S.raw = text; S.etag = S.tag;
        return true;
      }).catch(e => { const msg = e && e.message ? e.message : String(e); const changed = S.err !== msg; S.err = msg; return changed; });
    }
    function updateNotifications() {
      if (!LIVE.on) return;
      LIVE.banners = bannerState();
      const items = R.waitingItems(AP.resp, TH.resp);
      doc.title = items.length > 0 ? "(" + items.length + ") " + baseTitle : baseTitle;
      if (!apInit && AP.resp && !AP.err) {
        apInit = true;
        for (const it of R.waitingItems(AP.resp, null)) seenKeys.add(it.key);
      }
      if (!thInit && TH.resp && !TH.err) {
        thInit = true;
        for (const it of R.waitingItems(null, TH.resp)) seenKeys.add(it.key);
      }
      if (LIVE.banners !== "on") return;
      for (const it of items) {
        if (seenKeys.has(it.key)) continue;
        if ((it.kind === "approval" && !apInit) || (it.kind === "question" && !thInit)) continue;
        seenKeys.add(it.key);
        try {
          const n = new g.Notification(it.id + (it.title ? " " + it.title : ""), { body: it.why, tag: it.key });
          n.onclick = () => {
            if (typeof g.focus === "function") g.focus();
            if (typeof n.close === "function") n.close();
            g.location.hash = it.kind === "approval"
              ? "#/approvals/" + encodeURIComponent(it.id)
              : "#/" + (it.id[0] === "R" ? "raft" : "ticket") + "/" + encodeURIComponent(it.id);
          };
        } catch (err) {}
      }
    }
    function refreshThemes() {
      if (TH.busy) { TH.again = true; return; }
      const wasNotOk = !R.plan.isThemesOk(TH.resp);
      const prevActive = !TH.err && !!(TH.resp && typeof TH.resp.state === "string" && R.plan.isActiveSourceState(TH.resp.state));
      const showedRefreshing = wasNotOk && !prevActive && (TH.resp !== null || TH.err !== null);
      TH.busy = true;
      if (wasNotOk) {
        if (TH.startedAt == null) TH.startedAt = Date.now() / 1000;
        TH.attempts = (TH.attempts || 0) + 1;
      }
      if (showedRefreshing && isPlanPage() && typeof doc.querySelector === "function" && doc.querySelector(".gv-shell")) paintPlan(true);
      getFacts("/api/themes", TH).then(changed => {
        TH.busy = false;
        const isOk = !TH.err && R.plan.isThemesOk(TH.resp);
        const nowActive = !TH.err && !!(TH.resp && typeof TH.resp.state === "string" && R.plan.isActiveSourceState(TH.resp.state));
        if (isOk) { TH.startedAt = null; TH.attempts = 0; }
        else if (!nowActive) { TH.startedAt = null; }
        else if (TH.startedAt == null) { TH.startedAt = Date.now() / 1000; }
        if (changed || showedRefreshing) repaint();
        updateNotifications();
        updateBadge();
        if (TH.again) { TH.again = false; refreshThemes(); }
      });
    }
    /* the units index: asked for on first need and again with the tag it holds, so an unchanged index costs a 304 and no repaint; a 404
       is an older daemon, said in words and not asked again */
    function refreshUnits(forceRefreshing) {
      if (UN.old) return;
      if (UN.busy) { UN.again = true; return; }
      const wasNotOk = !R.plan.isUnitsOk(UN.resp);
      const prevActive = !UN.err && !UN.old && !!(UN.resp && typeof UN.resp.state === "string" && R.plan.isActiveSourceState(UN.resp.state));
      const showedRefreshing = wasNotOk && !prevActive && (forceRefreshing === true || UN.resp !== null || UN.err !== null);
      UN.busy = true;
      if (wasNotOk) {
        if (UN.startedAt == null) UN.startedAt = Date.now() / 1000;
        UN.attempts = (UN.attempts || 0) + 1;
      }
      if (showedRefreshing && isPlanPage() && typeof doc.querySelector === "function" && doc.querySelector(".gv-shell")) paintPlan(true);
      g.fetch("/api/units", { cache: "no-store", headers: UN.etag ? { "If-None-Match": UN.etag } : {} }).then(r => {
        if (r.status === 404) { const was = UN.old; UN.old = true; UN.resp = null; return !was; }
        if (r.status === 304) return false;
        if (!r.ok) return Promise.reject(new Error("HTTP " + r.status));
        const tag = (r.headers && r.headers.get && r.headers.get("ETag")) || null;
        return r.text().then(text => {
          const was = UN.err; UN.err = null;
          if (text === UN.raw) { UN.etag = tag; return was !== null; }
          let parsed = null;
          try { parsed = JSON.parse(text); } catch (e) { parsed = null; }
          if (parsed === null || typeof parsed !== "object") {
            const same = UN.bad === true;
            UN.bad = true; UN.raw = null; UN.etag = null;
            UN.resp = BAD_BODY("the units index sent by the daemon is not valid JSON (a truncated or damaged answer); the page asks again at the next event");
            return !same || was !== null;
          }
          UN.bad = false; UN.resp = parsed; UN.raw = text; UN.etag = tag;
          markItemsStale();
          return true;
        });
      }).catch(e => { const msg = e && e.message ? e.message : String(e); const changed = UN.err !== msg; UN.err = msg; return changed; }).then(changed => {
        UN.busy = false;
        const isOk = !UN.err && !UN.old && R.plan.isUnitsOk(UN.resp);
        const nowActive = !UN.err && !UN.old && !!(UN.resp && typeof UN.resp.state === "string" && R.plan.isActiveSourceState(UN.resp.state));
        if (isOk) { UN.startedAt = null; UN.attempts = 0; }
        else if (!nowActive) { UN.startedAt = null; }
        else if (UN.startedAt == null) { UN.startedAt = Date.now() / 1000; }
        if (changed || showedRefreshing) repaint();
        updateBadge();
        if (UN.again) { UN.again = false; refreshUnits(); }
      });
    }
    function refreshApprovalsFacts() {
      if (AP.busy) { AP.again = true; return; }
      AP.busy = true;
      const was = apCurrent();
      getFacts("/api/approvals", AP).then(changed => {
        AP.busy = false;
        if (was) { const at = apList().findIndex(y => y.ticket.id === was.ticket.id); if (at >= 0) AP.idx = at; }
        if (changed) repaint();
        updateNotifications();
        updateBadge();
        updateShellBadges();
        if (AP.again) { AP.again = false; refreshApprovalsFacts(); }
      });
    }
    function refreshApprovals() {
      refreshThemes(); // what is on its way, under the dotted line of the list
      refreshUnits(); // ids become links once it is here
      refreshApprovalsFacts();
    }
    const background = () => { refreshThemes(); refreshApprovalsFacts(); }; // the title count and banners (f0481) need these on every view
    function refreshPlanAll() {
      if (!TH.resp && !TH.err) refreshThemes();
      refreshUnits();
      if (!AP.resp && !AP.err) refreshApprovalsFacts();
      refreshQueueFacts();
      if (GV.sidepaneOpen && GV.selectedId) refreshTrailFacts(GV.selectedId);
    }
    function paintCoverage() {
      if (isPlanPage()) {
        GV.coverageOpen = true;
        paintPlan(true);
        return;
      }
      ensurePage("coverage-live");
      withFocus(() => { $("#pg-h").innerHTML = '<div class="pg-t"><h1>Coverage</h1></div>'; $("#pg-body").innerHTML = R.coverage({ surfaces: REG().length ? REG() : Object.keys(SURF).map(id => ({ id, title: id, where: "", route: null, owner: null })), live: Object.keys(SURF), units: UN, approvals: AP.resp }); });
    }
    /* f0482: live owner controls inside Grand Plan Outbox & Item Sidepane. */
    const OWN = {
      busy: false,
      msg: "",
      err: "",
      reworkOpen: false,
      reworkTarget: "",
      reworkStage: "design",
      reworkGuess: "none",
      reworkDraft: "",
      qDrafts: {},
      qFree: {},
      ideaKind: "feature",
      ideaProject: "",
      ideaTributary: "",
      ideaTitle: "",
      ideaDesc: "",
      ideaEditOpen: false,
      ideaEditTarget: "",
      ideaEditDraft: null,
    };
    function apFacts() {
      return AP.resp && AP.resp.state === "ok" && AP.resp.facts ? AP.resp.facts : null;
    }
    function allFactTickets() {
      const f = apFacts();
      const out = [];
      if (!f || !Array.isArray(f.themes)) return out;
      for (const th of f.themes) {
        for (const rf of (th && Array.isArray(th.rafts) ? th.rafts : [])) {
          for (const tk of (rf && Array.isArray(rf.tickets) ? rf.tickets : [])) {
            if (tk && tk.id) out.push(tk);
          }
        }
      }
      return out;
    }
    function allFactQuestions() {
      const f = apFacts();
      return f && Array.isArray(f.questions) ? f.questions : [];
    }
    function factProjects() {
      const f = apFacts();
      return f && Array.isArray(f.projects) ? f.projects : [];
    }
    function activeApprovalTicket() {
      const tks = allFactTickets();
      if (GV.selectedId) {
        const hit = tks.find(t => t.id === GV.selectedId);
        if (hit) return hit;
      }
      return tks[0] || null;
    }
    function selectedApprovalTicket() {
      if (!GV.selectedId) return null;
      return allFactTickets().find(t => t.id === GV.selectedId) || null;
    }
    function selectedQuestion() {
      if (!GV.selectedId) return null;
      return allFactQuestions().find(q => q.id === GV.selectedId && !q.answered) || null;
    }
    function activeQuestion() {
      return selectedQuestion() || allFactQuestions().find(q => !q.answered) || null;
    }
    function ownerStatusHtml() {
      if (OWN.err) return '<div class="owner-err" role="alert" data-owner-status="err">' + esc(OWN.err) + "</div>";
      if (OWN.msg) return '<div class="owner-ok" role="status" data-owner-status="ok">' + esc(OWN.msg) + "</div>";
      return '<div data-owner-status=""></div>';
    }
    function paintOwnerStatus(text, isErr) {
      OWN.err = isErr ? text : "";
      OWN.msg = isErr ? "" : text;
      const els = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll("[data-owner-status]") : [];
      for (const el of els) {
        el.className = isErr ? "owner-err" : (text ? "owner-ok" : "");
        el.setAttribute("data-owner-status", isErr ? "err" : (text ? "ok" : ""));
        if (isErr) el.setAttribute("role", "alert");
        else el.removeAttribute("role");
        el.textContent = text;
      }
    }
    function renderOwnerOutboxSlot() {
      if (!ownerToken) {
        return '<div class="ruling-bar" data-owner-mode="readonly">' +
          '<p class="muted">Read-only mode. Run <code>./zn app --owner</code> in a terminal for one-click approve, rework, question answers, and ideas.</p>' +
        "</div>";
      }
      const tk = activeApprovalTicket();
      const q = activeQuestion();
      const bits = [];
      if (tk) {
        bits.push('<button type="button" class="owner-btn" data-owner-act="approve" data-owner-id="' + esc(tk.id) + '" data-owner-hash="' + esc(tk.hash || "") + '">Approve ' + esc(tk.id) + "</button>");
        bits.push('<button type="button" class="btn sm warn" data-owner-act="rework-open" data-owner-id="' + esc(tk.id) + '">Send back</button>');
      }
      if (q) {
        bits.push('<button type="button" class="btn sm" data-owner-act="question-open" data-owner-id="' + esc(q.id) + '">Answer ' + esc(q.id) + "</button>");
      }
      bits.push('<button type="button" class="btn sm" data-owner-act="idea-open">+ Idea (i)</button>');
      return '<div class="ruling-bar" data-owner-mode="owner">' + bits.join("") + "</div>" + ownerStatusHtml();
    }
    function renderOwnerReworkForm(tk) {
      const stages = ["idea", "design", "code"];
      const stageOpts = stages.map(s => '<option value="' + s + '"' + (OWN.reworkStage === s ? " selected" : "") + ">" + s + "</option>").join("");
      const guessIds = ["none"].concat((Array.isArray(tk.guesses) ? tk.guesses : []).map(g => g.id).filter(Boolean));
      const guessOpts = guessIds.map(gid => '<option value="' + esc(gid) + '"' + (OWN.reworkGuess === gid ? " selected" : "") + ">" + esc(gid) + "</option>").join("");
      return '<div class="owner-rework-form q-card">' +
        '<div class="gv-node-top"><strong>Send back ' + esc(tk.id) + "</strong></div>" +
        '<label>Stage <select data-owner-rework-stage="1">' + stageOpts + "</select></label>" +
        '<label>Guess <select data-owner-rework-guess="1">' + guessOpts + "</select></label>" +
        '<label>Reason <textarea data-owner-rework-reason="1" id="rw-reason" rows="3" placeholder="Explain what should change">' + esc(OWN.reworkDraft) + "</textarea></label>" +
        '<div class="ruling-bar">' +
          '<button type="button" class="owner-btn" data-owner-act="rework-submit" data-owner-id="' + esc(tk.id) + '" data-owner-hash="' + esc(tk.hash || "") + '">Submit send back</button>' +
          '<button type="button" class="btn sm ghost" data-owner-act="rework-cancel">Cancel</button>' +
        "</div>" +
        ownerStatusHtml() +
      "</div>";
    }
    const Q_MD_SINGLE_P = /^<div class="md"><p>((?:(?!<\/p>)[\s\S])*)<\/p><\/div>$/;
    function renderQMdBlock(text) {
      return text ? qMd.safe(String(text)) : "";
    }
    function renderQMdInline(text) {
      if (!text) return "";
      const html = qMd.safe(String(text));
      const m = Q_MD_SINGLE_P.exec(html);
      return m ? m[1] : html;
    }
    function renderOwnerQuestionForm(q) {
      const secs = Array.isArray(q.sections) ? q.sections : [];
      const draft = OWN.qDrafts[q.sha256] || {};
      let inner = "";
      if (secs.length > 0) {
        inner = secs.map(sec => {
          const cur = draft[sec.key] != null ? draft[sec.key] : (sec.answer || "");
          const opts = Array.isArray(sec.options) ? sec.options : [];
          let body = "";
          if (opts.length > 0) {
            body = opts.map(opt => {
              const pressed = cur === opt.key;
              const details = Array.isArray(opt.details) ? opt.details.filter(Boolean) : [];
              return '<button type="button" class="option-card" data-q-key="' + esc(sec.key) + '" data-q-choice="' + esc(opt.key) + '" aria-pressed="' + (pressed ? "true" : "false") + '">' +
                "<strong>" + renderQMdInline(opt.label || opt.key) + "</strong>" +
                (opt.cost ? '<span class="muted">cost: ' + esc(opt.cost) + "</span>" : "") +
                (opt.description ? '<span class="opt-desc">' + renderQMdInline(opt.description) + "</span>" : "") +
                details.map(d => '<span class="opt-detail">' + renderQMdInline(d) + "</span>").join("") +
              "</button>";
            }).join("");
          } else {
            body = '<textarea data-q-text="' + esc(sec.key) + '" rows="3" placeholder="Write your answer">' + esc(cur) + "</textarea>";
          }
          return '<div class="q-card">' +
            "<h4>" + esc(sec.heading || sec.key) + "</h4>" +
            (sec.prompt ? renderQMdBlock(sec.prompt) : "") +
            body +
          "</div>";
        }).join("");
      } else {
        const freeVal = OWN.qFree[q.sha256] != null ? OWN.qFree[q.sha256] : "";
        inner = '<div class="q-card">' +
          (q.raw ? renderQMdBlock(q.raw) : "") +
          '<textarea data-q-free="1" rows="3" placeholder="Write your answer">' + esc(freeVal) + "</textarea>" +
        "</div>";
      }
      return '<div class="owner-sp" data-owner-question="' + esc(q.id) + '">' +
        "<h3>Answer " + esc(q.id) + (q.title ? " — " + esc(q.title) : "") + "</h3>" +
        inner +
        '<div class="ruling-bar">' +
          '<button type="button" class="owner-btn" data-owner-act="answer-submit" data-owner-id="' + esc(q.id) + '" data-owner-hash="' + esc(q.sha256 || "") + '" data-owner-source="' + esc(q.source || "") + '">Submit answer</button>' +
        "</div>" +
        ownerStatusHtml() +
      "</div>";
    }
    function editableTributary(t) {
      const s = _str(t);
      return (s === "unsorted" || s === "earlier-work") ? "" : s;
    }
    function themeNamesForProject(proj) {
      const f = TH.resp && TH.resp.state === "ok" && TH.resp.facts ? TH.resp.facts : null;
      const themes = f && Array.isArray(f.themes) ? f.themes : [];
      const seen = new Set();
      const out = [];
      for (const th of themes) {
        if (!th || !th.id || th.id === "earlier-work" || th.id === "unsorted") continue;
        if (proj && th.project && th.project !== proj) continue;
        if (!seen.has(th.id)) { seen.add(th.id); out.push(th.id); }
      }
      return out;
    }
    function _str(x) { return x == null ? "" : String(x); }
    function _isPlainObj(x) { return x !== null && typeof x === "object" && !Array.isArray(x); }
    function selectedIdeaItem() {
      if (!GV.selectedId) return null;
      const rec = ITEM_CACHE.get(GV.selectedId);
      const full = rec && (rec.status === "ok" || rec.status === "stale") && _isPlainObj(rec.data) ? rec.data : null;
      if (full && full.kind === "ticket" && full.state === "backlog" && full.design_stage === "draft" && full.status !== "preparing") {
        return full;
      }
      return null;
    }
    function renderOwnerIdeaSection(it) {
      const showEdit = OWN.ideaEditOpen && OWN.ideaEditTarget === it.id;
      const draft = (showEdit && OWN.ideaEditDraft && OWN.ideaEditDraft.id === it.id)
        ? OWN.ideaEditDraft
        : {
            id: it.id,
            title: _str(it.title),
            tributary: editableTributary(it.tributary),
            problem: _str(it.problem),
            solution: _str(it.solution),
            nonGoals: _str(it.non_goals),
            scopeDecision: "",
          };
      const tribs = themeNamesForProject(it.project || "");
      const tribOpts = ['<option value="">(default)</option>'].concat(tribs.map(t => '<option value="' + esc(t) + '"' + (draft.tributary === t ? " selected" : "") + ">" + esc(t) + "</option>")).join("");
      const hasHash = typeof it.doc_hash === "string" && /^[0-9a-f]{64}$/.test(it.doc_hash);
      const disAttr = hasHash ? "" : ' disabled="disabled"';
      const editBox = showEdit
        ? '<div class="gv-idea-edit-box">' +
            "<h4>Edit idea " + esc(it.id) + "</h4>" +
            '<label>Title <input type="text" data-owner-idea-edit-title="1" value="' + esc(draft.title) + '" maxlength="120" /></label>' +
            '<label>Tributary <select data-owner-idea-edit-tributary="1">' + tribOpts + "</select></label>" +
            '<label>Problem <textarea data-owner-idea-edit-problem="1" rows="3">' + esc(draft.problem) + "</textarea></label>" +
            '<label>Solution <textarea data-owner-idea-edit-solution="1" rows="3">' + esc(draft.solution) + "</textarea></label>" +
            '<label>Non-goals <textarea data-owner-idea-edit-nongoals="1" rows="2">' + esc(draft.nonGoals) + "</textarea></label>" +
            '<label>Scope decision note' + (it.captured ? " (required when changing scope)" : " (optional)") + ' <input type="text" data-owner-idea-edit-scope="1" value="' + esc(draft.scopeDecision) + '" maxlength="500" placeholder="Why scope changed" /></label>' +
            '<div class="ruling-bar">' +
              '<button type="button" class="owner-btn" data-owner-act="idea-edit-submit" data-owner-id="' + esc(it.id) + '"' + disAttr + ">Save idea</button>" +
              '<button type="button" class="btn sm ghost" data-owner-act="idea-edit-cancel">Cancel</button>' +
            "</div>" +
          "</div>"
        : "";
      return '<div class="owner-sp" data-owner-idea="' + esc(it.id) + '">' +
        '<div class="ruling-bar">' +
          '<button type="button" class="btn sm" data-owner-act="idea-edit-open" data-owner-id="' + esc(it.id) + '"' + disAttr + ">Edit idea</button>" +
          '<button type="button" class="owner-btn" data-owner-act="idea-challenge" data-owner-id="' + esc(it.id) + '"' + disAttr + ">Re-challenge</button>" +
        "</div>" +
        editBox +
        ownerStatusHtml() +
      "</div>";
    }
    function renderOwnerSidepaneSection() {
      if (!ownerToken) return "";
      const q = selectedQuestion();
      if (q) return renderOwnerQuestionForm(q);
      const tk = selectedApprovalTicket();
      if (!tk) {
        const ideaIt = selectedIdeaItem();
        if (ideaIt) return renderOwnerIdeaSection(ideaIt);
        return "";
      }
      const guessCards = (Array.isArray(tk.guesses) ? tk.guesses : []).map(gs =>
        '<button type="button" class="option-card" data-g-choice="reject" data-g-id="' + esc(gs.id) + '" data-owner-id="' + esc(tk.id) + '">' +
          "<strong>" + esc(gs.id) + (gs.chose ? ": " + esc(gs.chose) : "") + "</strong>" +
          (gs.why ? '<span class="muted">' + esc(gs.why) + "</span>" : "") +
        "</button>"
      ).join("");
      const showRw = OWN.reworkOpen && OWN.reworkTarget === tk.id;
      return '<div class="owner-sp" data-owner-ticket="' + esc(tk.id) + '">' +
        '<div class="ruling-bar">' +
          '<button type="button" class="owner-btn" data-owner-act="approve" data-owner-id="' + esc(tk.id) + '" data-owner-hash="' + esc(tk.hash || "") + '">Approve ' + esc(tk.id) + "</button>" +
          '<button type="button" class="btn sm warn" data-owner-act="rework-open" data-owner-id="' + esc(tk.id) + '">Send back</button>' +
        "</div>" +
        (guessCards ? '<div class="q-card"><h4>Guesses</h4>' + guessCards + "</div>" : "") +
        (showRw ? renderOwnerReworkForm(tk) : ownerStatusHtml()) +
      "</div>";
    }
    function paintOwnerSlot() {
      const els = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll('[data-slot="plan.outbox-approve"]') : [];
      const html = renderOwnerOutboxSlot();
      for (const el of els) el.innerHTML = html;
      const stEls = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll('[data-slot="plan.outbox-staged"]') : [];
      const stHtml = renderStagedOutboxSlot();
      for (const el of stEls) el.innerHTML = stHtml;
      const exEls = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll('[data-slot="plan.sidepane-explainer"]') : [];
      const exHtml = renderSidepaneExplainerSlot();
      for (const el of exEls) el.innerHTML = exHtml;
    }
    function paintPlanSidepaneOwner() {
      const el = typeof doc.querySelector === "function" ? doc.querySelector('[data-region="owner-sidepane"]') : null;
      if (el) el.innerHTML = renderOwnerSidepaneSection();
    }
    function renderPlanTalkSlot() {
      const addr = (GV.selectedId && R.talk.validAddr(GV.selectedId)) ? GV.selectedId : "stat:opened/all/month";
      return R.talk.bar(addr, {
        ownerMode: !!ownerToken,
        open: !!ownerToken && OWN.talkAddr === addr,
        note: OWN.talkNote || "",
        statusMsg: OWN.talkAddr === addr ? (OWN.talkErr || OWN.talkMsg || "") : (OWN.talkErr || ""),
        statusErr: !!OWN.talkErr,
      });
    }
    function paintPlanTalkSlots() {
      const slot = typeof doc.querySelector === "function" ? doc.querySelector('[data-slot="plan.sidepane-talk"]') : null;
      if (slot) slot.innerHTML = renderPlanTalkSlot();
      const stTalk = typeof doc.querySelector === "function" ? doc.querySelector('[data-region="stats-talk"]') : null;
      if (stTalk) stTalk.innerHTML = R.talk.bar("stat:opened/all/month", { ownerMode: !!ownerToken, open: !!ownerToken && OWN.talkAddr === "stat:opened/all/month", note: OWN.talkNote || "", statusMsg: OWN.talkAddr === "stat:opened/all/month" ? (OWN.talkErr || OWN.talkMsg || "") : "", statusErr: !!OWN.talkErr });
      if (typeof doc.querySelectorAll === "function") {
        const bars = doc.querySelectorAll("[data-talk-bar]");
        for (let i = 0; i < bars.length; i++) {
          const el = bars[i];
          if (slot && slot.contains && slot.contains(el)) continue;
          if (stTalk && stTalk.contains && stTalk.contains(el)) continue;
          const addr = el.getAttribute && el.getAttribute("data-talk-bar");
          if (!addr || !R.talk.validAddr(addr)) continue;
          const compact = !!(el.classList && el.classList.contains && el.classList.contains("talk-compact"));
          const active = !!ownerToken && OWN.talkAddr === addr;
          const html = R.talk.bar(addr, {
            compact,
            ownerMode: !!ownerToken,
            open: active,
            note: active ? (OWN.talkNote || "") : "",
            statusMsg: active ? (OWN.talkErr || OWN.talkMsg || "") : "",
            statusErr: active && !!OWN.talkErr,
          });
          if (html && el.outerHTML !== undefined) el.outerHTML = html;
        }
      }
    }
    function downgradeOwner(msg) {
      ownerToken = "";
      OWN.reworkOpen = false;
      OWN.ideaEditOpen = false;
      OWN.talkAddr = "";
      OWN.talkNote = "";
      OWN.err = msg || "Owner token expired or invalid. Run ./zn app --owner in a terminal.";
      OWN.msg = "";
      const modal = doc.getElementById("modal");
      if (modal && modal.hidden === false && modal.querySelector && modal.querySelector("[data-owner-act]")) {
        modal.hidden = true;
        modal.innerHTML = "";
      }
      paintOwnerSlot();
      paintPlanSidepaneOwner();
      const actDrawer = typeof doc.querySelector === "function" ? doc.querySelector('[data-region="actions-drawer"]') : null;
      if (actDrawer) {
        const actions = R.plan.buildActions(planModel(), apFactsNow());
        actDrawer.outerHTML = R.plan.renderActionsDrawer(actions, { open: GV.actionsOpen, filter: GV.actionFilter, owner: false, hoverAction: GV.hoverAction });
      }
      paintRunControlsSlot();
      paintSidepaneRunSlot();
      paintPlanTalkSlots();
    }
    function postOwnerJSON(url, payload, onOK) {
      if (!ownerToken) {
        downgradeOwner("Read-only mode. Run ./zn app --owner in a terminal.");
        return;
      }
      if (OWN.busy) return;
      OWN.busy = true;
      g.fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Zn-Token": ownerToken,
        },
        body: JSON.stringify(payload),
      }).then(r => {
        const retryAfter = (r && r.headers && typeof r.headers.get === "function") ? (r.headers.get("Retry-After") || r.headers.get("retry-after") || "") : "";
        return r.text().then(txt => {
          let data = null;
          try { data = txt ? JSON.parse(txt) : null; } catch (e) {}
          return { ok: r.ok, status: r.status, data, txt, retryAfter };
        });
      }).then(res => {
        OWN.busy = false;
        if (res.status === 401) {
          downgradeOwner((res.data && res.data.error) || "Owner token rejected. Run ./zn app --owner in a terminal.");
          return;
        }
        if (res.status === 429) {
          const msg = (res.data && res.data.error) || ("Rate limit (429): wait " + (res.retryAfter || "a few") + "s");
          OWN.talkErr = msg;
          OWN.talkMsg = "";
          paintOwnerStatus(msg, true);
          paintPlanTalkSlots();
          return;
        }
        if (!res.ok) {
          const msg = (res.data && res.data.error) || res.txt || ("HTTP " + res.status);
          OWN.talkErr = msg;
          OWN.talkMsg = "";
          paintOwnerStatus(msg, true);
          paintPlanTalkSlots();
          return;
        }
        const okMsg = onOK ? (onOK(res.data) || "Saved") : "Saved";
        if (url === "/api/talk") {
          OWN.talkErr = "";
          OWN.talkMsg = okMsg;
          paintPlanTalkSlots();
        }
        paintOwnerStatus(okMsg, false);
        refreshThemes();
        refreshUnits();
        refreshApprovalsFacts();
        refreshQueueFacts();
        if (GV.sidepaneOpen && GV.selectedId) refreshTrailFacts(GV.selectedId);
      }).catch(e => {
        OWN.busy = false;
        paintOwnerStatus(e && e.message ? e.message : String(e), true);
      });
    }
    function openOwnerIdeaModal() {
      if (!ownerToken) return;
      const modal = doc.getElementById("modal");
      if (!modal) return;
      let projs = factProjects();
      if (!projs.length && typeof planModel === "function") {
        const gm = planModel();
        if (gm && Array.isArray(gm.projects)) projs = gm.projects.filter(Boolean);
      }
      const projOpts = ['<option value="">(default)</option>'].concat(projs.map(p => '<option value="' + esc(p) + '"' + (OWN.ideaProject === p ? " selected" : "") + ">" + esc(p) + "</option>")).join("");
      const tribs = themeNamesForProject(OWN.ideaProject);
      const tribOpts = ['<option value="">(default)</option>'].concat(tribs.map(t => '<option value="' + esc(t) + '"' + (OWN.ideaTributary === t ? " selected" : "") + ">" + esc(t) + "</option>")).join("");
      modal.innerHTML = '<div class="modal-card owner-idea-form" role="dialog" aria-label="New Idea">' +
        '<h2>New Idea</h2>' +
        '<label>Kind <select data-owner-idea-kind="1">' +
          '<option value="feature"' + (OWN.ideaKind === "feature" ? " selected" : "") + '>feature</option>' +
          '<option value="defect"' + (OWN.ideaKind === "defect" ? " selected" : "") + '>defect</option>' +
          '<option value="chore"' + (OWN.ideaKind === "chore" ? " selected" : "") + '>chore</option>' +
        "</select></label>" +
        '<label>Project <select data-owner-idea-project="1">' + projOpts + "</select></label>" +
        '<label>Tributary <select data-owner-idea-tributary="1">' + tribOpts + "</select></label>" +
        '<label>Title <input type="text" data-owner-idea-title="1" value="' + esc(OWN.ideaTitle) + '" maxlength="120" /></label>' +
        '<label>Description <textarea data-owner-idea-desc="1" rows="4" placeholder="Describe the idea">' + esc(OWN.ideaDesc) + "</textarea></label>" +
        '<div data-slot="idea.attach"></div>' +
        ownerStatusHtml() +
        '<div class="ruling-bar">' +
          '<button type="button" class="owner-btn" data-owner-act="idea-submit">Create idea</button>' +
          '<button type="button" class="btn sm ghost" data-owner-act="idea-cancel">Cancel</button>' +
        "</div>" +
      "</div>";
      if (typeof g.fillSlots === "function") modal.innerHTML = g.fillSlots(modal.innerHTML, st.route);
      modal.hidden = false;
    }
    if (LIVE.on) {
      g.openIdeaModal = () => {
        if (ownerToken) {
          openOwnerIdeaModal();
          return true;
        }
        const modal = doc.getElementById("modal");
        if (!modal) return false;
        const attachHtml = typeof g.fillSlots === "function" ? g.fillSlots('<div data-slot="idea.attach"></div>', st.route) : '<div data-slot="idea.attach"></div>';
        modal.innerHTML = '<div class="modal-card owner-idea-form" role="dialog" aria-label="New Idea">' +
          '<h2>New Idea</h2>' +
          '<p class="muted">Read-only mode. Run <code>./zn app --owner</code> in a terminal to capture ideas.</p>' +
          attachHtml +
          '<div class="mactions"><button type="button" class="btn ghost" data-act="close">Close</button></div>' +
        "</div>";
        modal.hidden = false;
        return true;
      };
    }
    function activeApprovalPair() {
      const f = apFacts();
      const themes = f && Array.isArray(f.themes) ? f.themes : [];
      const pairs = [];
      for (const th of themes) {
        for (const r of (Array.isArray(th.rafts) ? th.rafts : [])) {
          for (const tk of (Array.isArray(r.tickets) ? r.tickets : [])) {
            pairs.push({ tk, raft: r });
          }
        }
      }
      if (GV.selectedId) {
        const hit = pairs.find(p => p.tk.id === GV.selectedId);
        if (hit) return hit;
      }
      return pairs.find(p => p.raft && p.raft.staged) || pairs[0] || null;
    }
    function renderExplainerDiagram(part, label, rawSvg) {
      const clean = sanitizeSvg(rawSvg);
      if (!clean) {
        return '<div class="exp-diagram" data-explainer-part="' + part + '"><strong>' + esc(label) + '</strong><p class="muted">Diagram omitted: failed SVG safety check.</p></div>';
      }
      return '<div class="exp-diagram" data-explainer-part="' + part + '"><strong>' + esc(label) + "</strong>" + clean + "</div>";
    }
    function renderSidepaneExplainerSlot() {
      const pair = activeApprovalPair();
      const tk = pair && pair.tk;
      const exp = tk && tk.explainer;
      if (!tk || !exp) {
        return '<div class="exp-card" data-explainer-state="absent"><span class="muted">No explainer page available.</span></div>';
      }
      if (exp.valid !== true) {
        const probs = Array.isArray(exp.problems) ? exp.problems : [];
        const items = probs.length
          ? '<ul class="exp-changes">' + probs.map(p => "<li>" + esc(p) + "</li>").join("") + "</ul>"
          : '<p class="muted">Explainer validation failed.</p>';
        return '<section class="exp-card" data-explainer-state="invalid">' +
          '<div class="gv-node-top"><span class="chip c-back">Explainer invalid</span></div>' +
          items +
          '<p class="muted">Fix and check with <code>./zn explain ' + esc(tk.id) + "</code>.</p>" +
        "</section>";
      }
      const changes = Array.isArray(exp.changes) ? exp.changes : [];
      const choices = Array.isArray(exp.choices) ? exp.choices : [];
      const changesHtml = changes.length
        ? '<ul class="exp-changes">' + changes.map(c => "<li>" + esc(c) + "</li>").join("") + "</ul>"
        : '<p class="muted">None listed.</p>';
      const choicesHtml = choices.map(ch => {
        const pros = Array.isArray(ch.pros) ? ch.pros : [];
        const cons = Array.isArray(ch.cons) ? ch.cons : [];
        return '<div class="exp-choice">' +
          "<strong>" + esc(ch.title || "Choice") + "</strong>" +
          (pros.length ? '<ul class="exp-pros">' + pros.map(p => "<li>" + esc(p) + "</li>").join("") + "</ul>" : "") +
          (cons.length ? '<ul class="exp-cons">' + cons.map(c => "<li>" + esc(c) + "</li>").join("") + "</ul>" : "") +
        "</div>";
      }).join("");
      return '<section class="exp-card" data-explainer-state="valid">' +
        '<div class="gv-node-top"><h4>Explainer</h4><a class="gv-ctl-btn gv-sp-explainer-link" href="/explainer/' + esc(encodeURIComponent(tk.id)) + '" target="_blank" rel="noopener noreferrer">Open full explainer</a></div>' +
        '<div data-explainer-part="idea"><p>' + esc(exp.idea || "") + "</p></div>" +
        '<div class="exp-diagrams">' +
          renderExplainerDiagram("before", "Before", exp.beforeSvg || "") +
          renderExplainerDiagram("after", "After", exp.afterSvg || "") +
        "</div>" +
        '<div data-explainer-part="changes"><h4>Changes</h4>' + changesHtml + "</div>" +
        '<div data-explainer-part="choices"><h4>Choices</h4>' + (choicesHtml || '<p class="muted">None listed.</p>') + "</div>" +
      "</section>";
    }
    function renderStagedOutboxSlot() {
      const pair = activeApprovalPair();
      const tk = pair && pair.tk;
      const raft = pair && pair.raft;
      const st = raft && raft.staged;
      if (!st || !st.state) {
        return '<div class="staged-banner" data-staged-state="none"><span class="muted">No staged rafts waiting to auto-land.</span></div>';
      }
      let cls = "staged-banner";
      let chip = "Not staged";
      if (st.state === "staged" && st.ready === true) {
        cls += " is-ready";
        chip = "Staged · auto-lands on final approval";
      } else if (st.state === "staged") {
        chip = "Staged · waiting";
      } else if (st.state === "stale") {
        cls += " is-stale";
        chip = "Staged proof stale";
      } else if (st.state === "invalid") {
        cls += " is-stale";
        chip = "Staged proof invalid";
      }
      const meta = [];
      if (st.main) meta.push("main " + esc(String(st.main).slice(0, 12)));
      if (st.tree) meta.push("tree " + esc(String(st.tree).slice(0, 12)));
      if (st.gate) meta.push("gate " + esc(st.gate));
      if (st.when) meta.push(esc(st.when));
      const canLand = ownerToken && st.state === "staged" && st.ready === true && tk && Array.isArray(raft.tickets) && raft.tickets.length === 1;
      const btn = canLand
        ? '<button type="button" class="owner-btn" data-owner-act="approve" data-owner-id="' + esc(tk.id) + '" data-owner-hash="' + esc(tk.hash || "") + '">Approve &amp; land</button>'
        : "";
      return '<div class="' + cls + '" data-staged-state="' + esc(st.state) + '">' +
        "<strong>" + esc(chip) + "</strong>" +
        (meta.length ? '<span class="muted">' + meta.join(" · ") + "</span>" : "") +
        (st.why ? '<span>' + esc(st.why) + "</span>" : "") +
        btn +
      "</div>";
    }
    function triggerOwnerApprove(tk) {
      if (!ownerToken || !tk) return;
      postOwnerJSON("/api/approve", { id: tk.id, hash: tk.hash || "" }, d => {
        if (d && d.landed === true && d.raft) {
          return "Approved " + tk.id + " and landed " + d.raft + " onto origin/main.";
        }
        return "Approved " + tk.id + ".";
      });
    }
    function openOwnerRework(tk, guessId) {
      if (!ownerToken || !tk) return;
      GV.selectedId = tk.id;
      GV.sidepaneOpen = true;
      OWN.reworkOpen = true;
      OWN.reworkTarget = tk.id;
      if (guessId) OWN.reworkGuess = guessId;
      OWN.err = "";
      OWN.msg = "";
      paintPlan(true);
    }

    /* f0566: live Grand Plan Running controls (plan.run-controls) and Item Sidepane run controls + trail.log tail (plan.sidepane-run). */
    const QF = { resp: null, etag: "", err: null, busy: false, open: false };
    const TR = { id: "", resp: null, etag: "", err: null, busy: false, timer: null, open: false };
    function stopTrailPoll() {
      if (TR.timer) { clearInterval(TR.timer); TR.timer = null; }
    }
    function refreshQueueFacts() {
      if (QF.busy || typeof g.fetch !== "function") return;
      QF.busy = true;
      const hdrs = QF.etag ? { "If-None-Match": QF.etag } : {};
      g.fetch("/api/queue", { cache: "no-store", headers: hdrs }).then(r => {
        if (r.status === 304) return null;
        if (!r.ok) return r.text().then(t => Promise.reject(new Error(t || "HTTP " + r.status)));
        const tag = r.headers && typeof r.headers.get === "function" ? (r.headers.get("etag") || "") : "";
        return r.json().then(d => ({ d, tag }));
      }).then(res => {
        QF.busy = false;
        if (!res) return;
        QF.resp = res.d;
        QF.etag = res.tag;
        QF.err = null;
        if (isPlanPage()) paintPlan(true);
        else {
          paintRunControlsSlot();
          paintSidepaneRunSlot();
        }
      }).catch(e => {
        QF.busy = false;
        QF.err = e && e.message ? e.message : String(e);
        paintRunControlsSlot();
      });
    }
    function refreshTrailFacts(id) {
      const target = String(id || "");
      if (!target || !/^[fdcR][0-9]{4}$/.test(target) || typeof g.fetch !== "function") {
        TR.open = false;
        stopTrailPoll();
        return;
      }
      if (TR.id !== target) {
        TR.id = target;
        TR.resp = null;
        TR.etag = "";
        TR.err = null;
        TR.busy = false;
        TR.open = false;
      }
      if (TR.busy) return;
      TR.busy = true;
      const hdrs = TR.etag ? { "If-None-Match": TR.etag } : {};
      g.fetch("/api/trail/" + encodeURIComponent(target), { cache: "no-store", headers: hdrs }).then(r => {
        if (r.status === 304) return null;
        if (!r.ok) return r.text().then(t => Promise.reject(new Error(t || "HTTP " + r.status)));
        const tag = r.headers && typeof r.headers.get === "function" ? (r.headers.get("etag") || "") : "";
        return r.json().then(d => ({ d, tag }));
      }).then(res => {
        TR.busy = false;
        if (TR.id !== target) return;
        if (res) {
          TR.resp = res.d;
          TR.etag = res.tag;
          TR.err = null;
        }
        if (TR.resp && TR.resp.running && GV.sidepaneOpen && GV.selectedId === target) {
          if (!TR.timer && typeof setInterval === "function") {
            TR.timer = setInterval(() => {
              if (!GV.sidepaneOpen || GV.selectedId !== target) { stopTrailPoll(); return; }
              refreshTrailFacts(target);
            }, 2000);
          }
        } else {
          stopTrailPoll();
        }
        paintSidepaneRunSlot();
      }).catch(e => {
        TR.busy = false;
        if (TR.id !== target) return;
        TR.err = e && e.message ? e.message : String(e);
        stopTrailPoll();
        paintSidepaneRunSlot();
      });
    }
    function queueFactsData() {
      return QF.resp && QF.resp.state === "ok" && QF.resp.facts ? QF.resp.facts : null;
    }
    function claimForId(id) {
      const f = queueFactsData();
      if (f && Array.isArray(f.claims)) {
        const hit = f.claims.find(c => c.id === id);
        if (hit) return hit;
      }
      const st = LIVE.state;
      if (st && Array.isArray(st.claims)) {
        const lc = st.claims.find(c => c.unit === id);
        if (lc) {
          return {
            id: lc.unit,
            kind: "live",
            state: lc.silent ? "silent" : "active",
            releasable: !!lc.silent,
            worker: lc.worker || "",
            age_sec: 0,
            why: lc.silent ? "live worker is quiet past lost-after threshold" : "held by an active live worker",
          };
        }
      }
      return null;
    }
    function renderRunControlsSlot() {
      const st = LIVE.state || {};
      const ws = Array.isArray(st.workers) ? st.workers : [];
      const working = ws.filter(w => w.state === "working").length;
      const idle = ws.filter(w => w.state === "idle").length;
      const lost = ws.filter(w => w.state === "lost").length;
      const paused = !!st.paused;
      const qf = queueFactsData();
      const picks = qf && Array.isArray(qf.next_picks) ? qf.next_picks : [];
      const skipped = qf && Array.isArray(qf.skipped) ? qf.skipped : [];
      const claims = qf && Array.isArray(qf.claims) ? qf.claims : [];
      const stale = claims.filter(c => c.state === "silent" || c.state === "expired" || c.state === "orphaned");
      const statusChip = paused
        ? '<span class="chip c-wait">Paused</span>'
        : '<span class="chip c-ok">Running</span>';
      const workersChip = '<span class="chip c-normal">Workers: ' + working + " working / " + idle + " idle" + (lost ? " / " + lost + " lost" : "") + "</span>";
      const frontierChip = qf
        ? '<span class="chip c-normal">Frontier: ' + picks.length + (picks[0] ? " (next: " + esc(picks[0].unit) + ")" : "") + "</span>"
        : '<span class="chip c-wait">Queue: ' + esc(QF.resp ? QF.resp.state : "loading") + "</span>";
      const staleChip = stale.length
        ? '<span class="chip c-risky">' + stale.length + " stale claim" + (stale.length === 1 ? "" : "s") + "</span>"
        : "";
      const queueToggle = '<button type="button" class="btn sm ghost" data-gv-act="queue-toggle" aria-expanded="' + (QF.open ? "true" : "false") + '">' + (QF.open ? "Hide queue" : "Queue") + "</button>";
      let controls = "";
      if (ownerToken) {
        controls = '<div class="gv-slot-row" data-run-state="' + (paused ? "paused" : "running") + '">' +
          '<button type="button" class="btn sm ok" data-owner-act="run-start" data-k="rc-start">Start</button>' +
          '<button type="button" class="btn sm warn" data-owner-act="run-stop" data-k="rc-stop">Stop</button>' +
          '<button type="button" class="btn sm" data-owner-act="run-pause" data-k="rc-pause">Pause</button>' +
          '<button type="button" class="btn sm" data-owner-act="run-resume" data-k="rc-resume">Resume</button>' +
          '<button type="button" class="btn sm ghost" data-owner-act="worker-spawn" data-k="rc-spawn">Spawn worker</button>' +
          "</div>";
      } else {
        controls = '<p class="muted">Read-only mode: run <code>zn app --owner</code> to enable Start/Stop/Pause/Resume and claim recovery.</p>';
      }
      let queueList = "";
      if (QF.open) {
        const pickRows = picks.slice(0, 5).map(p => '<li><span class="mono">#' + p.rank + " " + esc(p.unit) + "</span> " + esc(p.activity) + (p.why ? " — " + esc(p.why) : "") + "</li>").join("");
        const staleRows = stale.map(c => {
          const btn = ownerToken && c.releasable
            ? ' <button type="button" class="btn sm warn" data-owner-act="claim-release" data-owner-id="' + esc(c.id) + '" data-owner-kind="' + esc(c.kind) + '" data-owner-worker="' + esc(c.worker || "") + '">' + (c.kind === "active" ? "Stop raft" : "Release claim") + "</button>"
            : "";
          return '<li><span class="chip c-risky">' + esc(c.state) + '</span> <span class="mono">' + esc(c.id) + "</span>" + (c.worker ? " (" + esc(c.worker) + ")" : "") + " — " + esc(c.why) + btn + "</li>";
        }).join("");
        const skipRows = skipped.slice(0, 5).map(s => '<li><span class="mono">' + esc(s.unit) + "</span> [" + esc(s.category) + "] " + esc(s.why) + "</li>").join("");
        queueList = '<div class="gv-queue-drawer">' +
          (pickRows ? "<div><strong>Next up</strong><ul>" + pickRows + "</ul></div>" : "") +
          (staleRows ? "<div><strong>Silent &amp; expired claims</strong><ul>" + staleRows + "</ul></div>" : "") +
          (skipRows ? "<div><strong>Skipped</strong><ul>" + skipRows + "</ul></div>" : "") +
          "</div>";
      }
      return '<div class="gv-run-controls">' +
        '<div class="gv-slot-row">' + statusChip + workersChip + frontierChip + staleChip + queueToggle + "</div>" +
        controls +
        ownerStatusHtml() +
        queueList +
      "</div>";
    }
    function renderSidepaneRunSlot() {
      const id = GV.selectedId || "";
      if (!id || !/^[fdcR][0-9]{4}$/.test(id)) {
        TR.id = "";
        TR.open = false;
        stopTrailPoll();
        return '<div class="gv-slot-row"><span class="muted">Select an item to inspect its run state and trail.</span></div>';
      }
      if (TR.id !== id) {
        TR.open = false;
        if (GV.sidepaneOpen) {
          refreshTrailFacts(id);
        }
      }
      const cl = claimForId(id);
      const st = LIVE.state || {};
      const pausedUnits = Array.isArray(st.paused_units) ? st.paused_units : [];
      const isUnitPaused = pausedUnits.indexOf(id) >= 0;
      const claimHtml = cl
        ? '<div class="gv-slot-row"><span class="chip ' + (cl.state === "active" ? "c-ok" : "c-risky") + '">' + esc(cl.state) + "</span>" +
          '<span class="muted">' + esc(cl.kind) + (cl.worker ? " · " + esc(cl.worker) : "") + (cl.why ? " · " + esc(cl.why) : "") + "</span></div>"
        : '<div class="gv-slot-row"><span class="muted">No active or stale claim</span></div>';
      let controls = "";
      if (ownerToken) {
        const relBtn = cl && cl.releasable
          ? '<button type="button" class="btn sm warn" data-owner-act="claim-release" data-owner-id="' + esc(id) + '" data-owner-kind="' + esc(cl.kind) + '" data-owner-worker="' + esc(cl.worker || "") + '">' + (cl.kind === "active" ? "Stop raft" : "Release claim") + "</button>"
          : '<button type="button" class="btn sm warn" data-owner-act="claim-release" data-owner-id="' + esc(id) + '" data-owner-kind="preparing">Release claim</button>';
        controls = '<div class="gv-slot-row">' +
          '<button type="button" class="btn sm ok" data-owner-act="run-start" data-owner-id="' + esc(id) + '">Start</button>' +
          '<button type="button" class="btn sm warn" data-owner-act="run-stop" data-owner-id="' + esc(id) + '">Stop</button>' +
          '<button type="button" class="btn sm" data-owner-act="run-pause" data-owner-id="' + esc(id) + '">' + (isUnitPaused ? "Paused" : "Pause") + "</button>" +
          '<button type="button" class="btn sm" data-owner-act="run-resume" data-owner-id="' + esc(id) + '">Resume</button>' +
          relBtn +
          "</div>";
      } else {
        controls = '<p class="muted">Read-only mode: run <code>zn app --owner</code> to control this item.</p>';
      }
      let trailHtml = "";
      if (TR.id === id && TR.resp) {
        if (TR.resp.state === "ok" && Array.isArray(TR.resp.lines)) {
          const isTrailOpen = TR.id === id && TR.open === true;
          trailHtml = '<details class="gv-trail-panel" data-trail-id="' + esc(id) + '"' + (isTrailOpen ? " open" : "") + '><summary><strong>Trail log' + (TR.resp.running ? " (running)" : "") + "</strong></summary>" +
            '<pre class="mono gv-trail-pre">' + esc(TR.resp.lines.join("\n")) + "</pre></details>";
        } else if (TR.resp.state === "unreadable") {
          trailHtml = '<p class="muted">Trail unreadable: ' + esc(TR.resp.why || "unknown error") + "</p>";
        } else {
          trailHtml = '<p class="muted">No trail.log yet for ' + esc(id) + ".</p>";
        }
      } else if (TR.err) {
        trailHtml = '<p class="muted">Trail unavailable: ' + esc(TR.err) + "</p>";
      }
      return '<div class="gv-sp-run">' + claimHtml + controls + ownerStatusHtml() + trailHtml + "</div>";
    }
    function paintRunControlsSlot() {
      const els = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll('[data-slot="plan.run-controls"]') : [];
      const html = renderRunControlsSlot();
      for (const el of els) el.innerHTML = html;
    }
    function paintSidepaneRunSlot() {
      const els = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll('[data-slot="plan.sidepane-run"]') : [];
      const id = GV.selectedId || "";
      if (id && TR.id === id) {
        for (const el of els) {
          const panel = typeof el.querySelector === "function" ? el.querySelector(".gv-trail-panel") : null;
          if (panel && typeof panel.getAttribute === "function" && panel.getAttribute("data-trail-id") === id) {
            TR.open = (typeof panel.hasAttribute === "function" && panel.hasAttribute("open")) || Boolean(panel.open);
            break;
          }
        }
      }
      const html = renderSidepaneRunSlot();
      for (const el of els) el.innerHTML = html;
    }

    liveSurface("idea", {
      part: () => (ownerToken ? '<button type="button" class="btn sm" data-owner-act="idea-open">+ Idea (i)</button>' : ""),
    });
    liveSurface("plan.outbox-approve", {
      part: () => renderOwnerOutboxSlot(),
    });
    liveSurface("plan.outbox-staged", {
      part: () => renderStagedOutboxSlot(),
    });
    liveSurface("plan.sidepane-explainer", {
      part: () => renderSidepaneExplainerSlot(),
    });
    liveSurface("plan.run-controls", {
      part: () => renderRunControlsSlot(),
    });
    liveSurface("plan.sidepane-run", {
      part: () => renderSidepaneRunSlot(),
    });
    liveSurface("plan.sidepane-talk", {
      part: () => renderPlanTalkSlot(),
    });
    liveSurface("plan.stats", {
      part: () => renderStatsSlot(ST.lastModel || planModel()),
    });
    liveSurface("plan", {
      paint() { applyPlanRoute(); paintPlan(true); },
      fetch: refreshPlanAll,
      refresh() { refreshThemes(); refreshUnits(); refreshApprovalsFacts(); refreshQueueFacts(); if (GV.sidepaneOpen && GV.selectedId) refreshTrailFacts(GV.selectedId); },
      err: () => LIVE.err || UN.err || AP.err || TH.err || QF.err,
      stream: true,
    });
    liveSurface("setup", {
      paint: paintSetup,
      fetch() { if (isPlanPage()) refreshPlanAll(); if (ownerToken && !SU.data && !SU.err) refreshSetup(); },
      refresh() { if (isPlanPage()) refreshPlanAll(); },
      err: () => SU.err,
    });
    liveSurface("coverage", {
      paint: paintCoverage,
      fetch() { if (isPlanPage()) refreshPlanAll(); else { refreshUnits(); if (!AP.resp && !AP.err) refreshApprovalsFacts(); } },
      refresh() { refreshUnits(); background(); },
      err: () => UN.err || AP.err,
    });
    g.renderView = function () {
      const s = viewSurface();
      if (s) { s.paint(); withParts(); if (s.fetch) s.fetch(); } else origRenderView();
      updateBadge();
    };
    if (LIVE.on) {
      const origParse = g.parseRoute;
      g.parseRoute = function () {
        const parts = String((g.location.hash || "").replace(/^#\/?/, "")).split("/").filter(Boolean).map(s => { try { return decodeURIComponent(s); } catch (e) { return s; } });
        const first = parts[0] || "";
        if (first === "") return { view: "plan", kind: null, id: null, x: null };
        if (first === "god") return { view: "plan", kind: null, id: null, x: null, canonical: "#/plan" };
        if (R.shell.VIEWS.some(v => v.id === first)) return { view: first, kind: null, id: null, x: null };
        if (first === "setup" || first === "settings") return { view: "setup", kind: null, id: null, x: null };
        if (first === "coverage") return { view: "coverage", kind: null, id: null, x: null };
        if (first === "ticket" || first === "raft" || first === "approvals" || first === "project" || first === "tributary") {
          return { view: "plan", kind: first, id: parts[1] || null, x: null };
        }
        return origParse();
      };
    }
    function toggleInList(arr, val) {
      const i = arr.indexOf(val);
      if (i >= 0) arr.splice(i, 1);
      else arr.push(val);
    }
    function move(to) { const n = apList().length; if (!n) return; AP.idx = Math.max(0, Math.min(n - 1, to)); AP.note = null; paintApprovals(); const v = $("#view"); if (v) v.scrollTop = 0; }
    const sbBox = x => { const box = doc.getElementById("ap-sbcmd"); if (box) box.innerHTML = A.sendBackBlock({ stage: AP.stage, msg: AP.msg }, x.ticket, AP.resp.facts.run); };
    doc.addEventListener("click", e => {
      if (!LIVE.on || !e.target || !e.target.closest) return;
      const navTab = e.target.closest("#top nav.shell-nav a[data-shell-view]");
      if (navTab && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey && (!e.button || e.button === 0) && typeof doc.querySelector === "function" && doc.querySelector("#pg-body .shell-views")) {
        const view = R.shell.viewForRoute({ view: navTab.getAttribute("data-shell-view") || "" });
        if (typeof e.preventDefault === "function") e.preventDefault();
        const targetHash = "#/" + view;
        st.route = { view, kind: null, id: null, x: null };
        st.view = view;
        if (g.location.hash !== targetHash) g.location.hash = targetHash;
        switchShellView(view);
        return;
      }
      const ban = e.target.closest("[data-banners]");
      if (ban) {
        if (typeof g.Notification === "function" && typeof g.Notification.requestPermission === "function") {
          Promise.resolve(g.Notification.requestPermission()).then(res => {
            if (res === "granted") granted = true;
            else dismissed = true;
            updateNotifications();
            updateBadge();
          }, () => {
            dismissed = true;
            updateNotifications();
            updateBadge();
          });
        } else {
          dismissed = true;
          LIVE.banners = bannerState();
          updateBadge();
        }
        return;
      }
      if (isPlanPage()) {
        const fltBtn = e.target.closest("[data-gv-filter]");
        if (fltBtn) {
          const kind = fltBtn.getAttribute("data-gv-filter");
          const val = fltBtn.getAttribute("data-value") || "";
          if (kind === "project") toggleInList(GV.projects, val);
          else if (kind === "tributary") toggleInList(GV.tributaries, val);
          else if (kind === "state") toggleInList(GV.states, val);
          else if (kind === "waiting") GV.waitingOnly = !GV.waitingOnly;
          else if (kind === "risk") toggleInList(GV.risks, val);
          else if (kind === "assignee") toggleInList(GV.assignees, val);
          else if (kind === "poc") toggleInList(GV.pocs, val);
          else if (kind === "worked-by") toggleInList(GV.workedBy, val);
          paintPlan(true);
          return;
        }
        const preBtn = e.target.closest("[data-gv-preset]");
        if (preBtn) {
          GV.timeline = { preset: preBtn.getAttribute("data-gv-preset") || "month", from: "", to: "" };
          paintPlan(true);
          return;
        }
        const actBtn = e.target.closest("[data-gv-act]") || e.target.closest('[data-gv-act="toggle-stats"]');
        if (actBtn) {
          const act = actBtn.getAttribute("data-gv-act");
          if (act === "queue-toggle") {
            QF.open = !QF.open;
            paintRunControlsSlot();
            return;
          }
          if (act === "toggle-filters") {
            GV.filtersOpen = !GV.filtersOpen;
            paintPlanTop(planModel());
            return;
          }
          if (act === "done-related") {
            if (GV.states.indexOf("done") < 0) GV.states.push("done");
            GV.doneScope = "related";
            GV.doneScopeExplicit = true;
            _elkLastKey = "";
            paintPlan(true);
            return;
          }
          if (act === "done-all") {
            if (GV.states.indexOf("done") < 0) GV.states.push("done");
            GV.doneScope = "all";
            GV.doneScopeExplicit = true;
            _elkLastKey = "";
            paintPlan(true);
            return;
          }
          if (act === "done-hide") {
            GV.states = GV.states.filter(s => s !== "done");
            if (!GV.states.length) GV.states = ["active", "blocked", "future"];
            GV.doneScopeExplicit = true;
            _elkLastKey = "";
            paintPlan(true);
            return;
          }
          if (act === "outbox-all" || act === "outbox-questions" || act === "outbox-approvals") {
            GV.outboxTab = act.replace("outbox-", "");
            paintPlan(true);
            return;
          }
          if (act === "reset-filters") {
            GV.projects = []; GV.tributaries = []; GV.states = ["done", "active", "blocked", "future"];
            GV.waitingOnly = false; GV.risks = []; GV.assignees = []; GV.pocs = []; GV.workedBy = [];
            GV.query = "";
            GV.doneScope = "related";
            GV.doneScopeExplicit = false;
            GV.timeline = { preset: "month", from: "", to: "" };
            _elkLastKey = "";
            paintPlan(true);
            return;
          }
          if (act === "clear-search") {
            GV.query = "";
            paintPlan(true);
            return;
          }
          if (act === "layout-grand-plan") {
            if (GV.layout !== "grand-plan") { GV.layout = "grand-plan"; _elkLastKey = ""; paintPlan(true); }
            return;
          }
          if (act === "layout-columns") {
            if (GV.layout !== "columns") { GV.layout = "columns"; _elkLastKey = ""; paintPlan(true); }
            return;
          }
          if (act === "layout-elk") {
            if (GV.layout !== "elk") { GV.layout = "elk"; _elkLastKey = ""; paintPlan(true); }
            return;
          }
          if (act === "cross-toggle") {
            GV.crossLines = GV.crossLines === "all" ? "focus" : "all";
            _elkLastKey = "";
            paintPlan(true);
            return;
          }
          if (act === "zoom-in") {
            GV.zoom = Math.min(1.6, Math.round((GV.zoom + 0.15) * 100) / 100);
            paintPlan(true);
            return;
          }
          if (act === "zoom-out") {
            GV.zoom = Math.max(0.35, Math.round((GV.zoom - 0.15) * 100) / 100);
            paintPlan(true);
            return;
          }
          if (act === "zoom-reset") {
            GV.zoom = 1;
            paintPlan(true);
            return;
          }
          if (act === "zoom-fit") {
            const river = typeof doc.querySelector === "function" ? doc.querySelector(".gv-river") : null;
            const m = planModel();
            if (river && river.clientWidth > 40 && m.svgW > 0) {
              GV.zoom = Math.max(0.35, Math.min(1.2, Math.round(((river.clientWidth - 32) / m.svgW) * 100) / 100));
            } else {
              GV.zoom = 1;
            }
            paintPlan(true);
            return;
          }
          if (act === "refresh-units") {
            const wasOld = UN.old;
            UN.old = false;
            UN.etag = null;
            refreshUnits(wasOld);
            return;
          }
          if (act === "refresh-themes") {
            TH.etag = null;
            refreshThemes();
            return;
          }
          if (act === "refresh-plan") {
            UN.etag = null;
            markItemsStale();
            if (GV.sidepaneOpen && GV.selectedId) ensureItemDetail(GV.selectedId);
            _itemRouteUnsupported = false;
            refresh();
            refreshThemes();
            refreshUnits();
            refreshApprovalsFacts();
            if (GV.sidepaneOpen && GV.selectedId) ensureItemDetail(GV.selectedId);
            return;
          }
          if (act === "close-sidepane") {
            resetSidepane();
            clearDrawerRoute();
            paintPlan(true);
            return;
          }
          if (act === "toggle-sidepane-width") {
            GV.sidepaneExpanded = !GV.sidepaneExpanded;
            paintSidepaneOnly();
            return;
          }
          if (act === "toggle-stats") {
            const switched = ensurePlanView();
            GV.statsOpen = switched ? true : !GV.statsOpen;
            if (!GV.statsOpen) clearDrawerRoute();
            paintPlanDrawers();
            if (GV.statsOpen) {
              syncStatsSlot(ST.lastModel || planModel());
              refreshStats();
            }
            return;
          }
          if (act === "open-setup") {
            const switched = ensurePlanView();
            clearDrawerRoute();
            GV.setupOpen = switched ? true : !GV.setupOpen; GV.coverageOpen = false;
            if (GV.setupOpen && ownerToken && !SU.data && !SU.err) refreshSetup();
            paintPlanDrawers();
            return;
          }
          if (act === "close-setup") { GV.setupOpen = false; clearDrawerRoute(); paintPlanDrawers(); return; }
          if (act === "open-coverage") {
            const switched = ensurePlanView();
            clearDrawerRoute();
            GV.coverageOpen = switched ? true : !GV.coverageOpen; GV.setupOpen = false;
            paintPlanDrawers();
            return;
          }
          if (act === "toggle-actions") {
            GV.actionsOpen = !GV.actionsOpen;
            if (!GV.actionsOpen) GV.hoverAction = null;
            paintPlan(true);
            return;
          }
          if (act === "close-actions") {
            GV.actionsOpen = false;
            GV.hoverAction = null;
            paintPlan(true);
            return;
          }
          if (act === "act-filter") {
            const k = actBtn.getAttribute("data-act-filter") || "all";
            GV.actionFilter = k === "approval" || k === "question" || k === "landing" ? k : "all";
            GV.hoverAction = null;
            paintPlan(true);
            return;
          }
          if (act === "gp-lines-toggle") {
            GV.linesMode = GV.linesMode === "bus" ? "hover" : "bus";
            paintPlan(true);
            return;
          }
          if (act === "close-coverage") { GV.coverageOpen = false; clearDrawerRoute(); paintPlanDrawers(); return; }
          if (act === "focus-running") {
            ensurePlanView();
            const onlyActive = GV.states.length === 1 && GV.states[0] === "active";
            GV.states = onlyActive ? ["done", "active", "blocked", "future"] : ["active"];
            paintPlan(true);
            return;
          }
        }
        const scrollTrib = e.target.closest("[data-gv-scroll-trib]");
        if (scrollTrib) {
          const tr = scrollTrib.getAttribute("data-gv-scroll-trib") || "";
          const colEl = tr && typeof doc.querySelector === "function" ? doc.querySelector('.gv-col[data-col-trib="' + tr + '"]') : null;
          if (colEl && typeof colEl.scrollIntoView === "function") {
            colEl.scrollIntoView({ behavior: "smooth", inline: "start", block: "nearest" });
          }
          return;
        }
        const isoTrib = e.target.closest("[data-gv-isolate-trib]");
        if (isoTrib) {
          const tr = isoTrib.getAttribute("data-gv-isolate-trib") || "";
          if (tr) {
            GV.tributaries = GV.tributaries.length === 1 && GV.tributaries[0] === tr ? [] : [tr];
            _elkLastKey = "";
            paintPlan(true);
          }
          return;
        }
        const cpBtn = e.target.closest("[data-gv-copy]");
        if (cpBtn) {
          const cmd = cpBtn.getAttribute("data-gv-copy") || "";
          const prev = cpBtn.textContent;
          const finish = ok => { cpBtn.textContent = ok ? "Copied" : "Copy failed"; g.setTimeout(() => { cpBtn.textContent = prev; }, 1400); };
          try { g.navigator.clipboard.writeText(cmd).then(() => finish(true), () => finish(false)); } catch (err) { finish(false); }
          return;
        }
        const spTabBtn = e.target.closest("[data-gv-sp-tab]");
        if (spTabBtn) {
          const tab = spTabBtn.getAttribute("data-gv-sp-tab") || "summary";
          GV.sidepaneTab = tab;
          const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
          if (spEl) {
            for (const b of spEl.querySelectorAll("[data-gv-sp-tab]")) {
              b.setAttribute("aria-selected", b.getAttribute("data-gv-sp-tab") === tab ? "true" : "false");
            }
            for (const p of spEl.querySelectorAll("[data-sp-panel]")) {
              if (p.getAttribute("data-sp-panel") === tab) p.removeAttribute("hidden");
              else p.setAttribute("hidden", "");
            }
          }
          return;
        }
        const mockTabBtn = e.target.closest('[data-slot="plan.sidepane-tabs"] [data-tab]');
        if (mockTabBtn) {
          const tab = mockTabBtn.getAttribute("data-tab") || "summary";
          GV.sidepaneTab = tab;
          const spEl = typeof doc.querySelector === "function" ? doc.querySelector(".gv-sidepane") : null;
          if (spEl) {
            for (const b of spEl.querySelectorAll("[data-gv-sp-tab]")) {
              b.setAttribute("aria-selected", b.getAttribute("data-gv-sp-tab") === tab ? "true" : "false");
            }
            for (const p of spEl.querySelectorAll("[data-sp-panel]")) {
              if (p.getAttribute("data-sp-panel") === tab) p.removeAttribute("hidden");
              else p.setAttribute("hidden", "");
            }
          }
        }
        const unfBtn = e.target.closest("[data-gv-unfilter]");
        if (unfBtn) {
          const kind = unfBtn.getAttribute("data-gv-unfilter") || "";
          const val = unfBtn.getAttribute("data-value") || "";
          if (kind === "project") GV.projects = GV.projects.filter(x => x !== val);
          else if (kind === "tributary") GV.tributaries = GV.tributaries.filter(x => x !== val);
          else if (kind === "waiting") GV.waitingOnly = false;
          else if (kind === "risk") GV.risks = GV.risks.filter(x => x !== val);
          else if (kind === "assignee") GV.assignees = GV.assignees.filter(x => x !== val);
          else if (kind === "poc") GV.pocs = GV.pocs.filter(x => x !== val);
          else if (kind === "worked-by") GV.workedBy = GV.workedBy.filter(x => x !== val);
          _elkLastKey = "";
          paintPlan(true);
          return;
        }
        const gpOpenWalkTool = e.target.closest('[data-gp-act="open-walkthrough"]');
        if (gpOpenWalkTool) {
          openWalkthrough("");
          return;
        }
        const gpWalkBack = e.target.closest('[data-gp-act="back-to-walkthrough"]');
        if (gpWalkBack) {
          GV.sidepaneView = "walkthrough";
          GV.walkReturn = false;
          paintPlan(true);
          return;
        }
        const gpOpenWalk = e.target.closest("[data-gp-open-walk]");
        if (gpOpenWalk) {
          const wid = gpOpenWalk.getAttribute("data-gp-open-walk") || "";
          openWalkthrough(wid);
          return;
        }
        const gpWalkNav = e.target.closest("[data-gp-walk]");
        if (gpWalkNav) {
          const wact = gpWalkNav.getAttribute("data-gp-walk") || "";
          if (wact === "prev") {
            GV.walkStep = Math.max(0, GV.walkStep - 1);
            paintSidepaneOnly();
            return;
          }
          if (wact === "next") {
            const rec = GV.selectedId ? ITEM_CACHE.get(GV.selectedId) : null;
            const wt = rec && rec.data ? R.plan.buildWalkthroughSteps(rec.data) : { steps: [] };
            const maxIdx = Math.max(0, wt.steps.length - 1);
            GV.walkStep = Math.min(maxIdx, GV.walkStep + 1);
            paintSidepaneOnly();
            return;
          }
          if (wact === "prev-item" || wact === "next-item") {
            const q = R.plan.walkthroughQueue(planModel());
            const idx = q.indexOf(GV.selectedId);
            if (idx >= 0) {
              const nxt = wact === "prev-item" ? Math.max(0, idx - 1) : Math.min(q.length - 1, idx + 1);
              if (nxt !== idx) openWalkthrough(q[nxt]);
            }
            return;
          }
        }
        const gpWalkOpenTab = e.target.closest("[data-gp-walk-open]");
        if (gpWalkOpenTab) {
          const tab = gpWalkOpenTab.getAttribute("data-gp-walk-open") || "design";
          if (["summary", "design", "tests", "reviews", "diff"].indexOf(tab) >= 0) {
            GV.walkReturn = true;
            GV.sidepaneView = "item";
            GV.sidepaneTab = tab;
            paintSidepaneOnly();
            return;
          }
        }
        const gpBack = e.target.closest('[data-gp-act="back-to-trib"]');
        if (gpBack) {
          backFromDetail();
          return;
        }
        const gpOpenId = e.target.closest("[data-gp-open-id]");
        if (gpOpenId) {
          const gid = gpOpenId.getAttribute("data-gp-open-id") || "";
          if (gid) openDetailFromSidebar(gid);
          return;
        }
        const gpOpenTrib = e.target.closest("[data-gp-open-trib]");
        if (gpOpenTrib) {
          const gtr = gpOpenTrib.getAttribute("data-gp-open-trib") || "";
          if (gtr) openTribDetail(gtr);
          return;
        }
        const jumpEl = e.target.closest("[data-gv-jump]");
        if (jumpEl) {
          if (typeof e.preventDefault === "function") e.preventDefault();
          const jid = jumpEl.getAttribute("data-gv-jump") || "";
          if (jid) {
            const inSidebar = typeof e.target.closest === "function" && !!e.target.closest(".gv-sidepane");
            if (inSidebar && GV.sidepaneOpen && (GV.sidepaneView === "trib" || GV.originTrib)) {
              openDetailFromSidebar(jid);
              return;
            }
            const gm = planModel();
            const targetUnit = gm && gm.indexById ? gm.indexById.get(jid) : null;
            const targetState = targetUnit && gm.stateOf ? (gm.stateOf.get(jid) || targetUnit.state || "") : "";
            const jtrib = (targetUnit && targetUnit.tributary) || jumpEl.getAttribute("data-gv-jump-trib") || "";
            const jproj = (targetUnit && targetUnit.project) || jumpEl.getAttribute("data-gv-jump-proj") || "";
            let changed = false;
            if (jproj && GV.projects.length && GV.projects.indexOf(jproj) < 0) {
              GV.projects = [];
              changed = true;
            }
            if (jtrib && GV.tributaries.length && GV.tributaries.indexOf(jtrib) < 0) {
              GV.tributaries = [jtrib];
              changed = true;
            }
            if (targetState && GV.states.length && GV.states.indexOf(targetState) < 0) {
              GV.states = GV.states.concat([targetState]);
              changed = true;
            }
            if (targetState === "done" && GV.doneScope !== "all") {
              GV.doneScope = "all";
              changed = true;
            }
            if (GV.query && !jid.toLowerCase().includes(GV.query.trim().toLowerCase())) {
              GV.query = "";
              changed = true;
            }
            if (changed) _elkLastKey = "";
            openItemDetail(jid);
            _pendingScrollId = jid;
            paintPlan(true);
            if (GV.layout !== "elk") g.setTimeout(() => scrollToNode(jid), 60);
          }
          return;
        }
        const lnk = e.target.closest('a[href^="#/"]');
        if (lnk) {
          const href = lnk.getAttribute("href") || "";
          const m = /^#\/(project|tributary|raft|ticket|approvals)\/([^\/?#]+)$/.exec(href);
          if (m) {
            let id = m[2];
            try { id = decodeURIComponent(m[2]); } catch (err) {}
            if (typeof e.preventDefault === "function") e.preventDefault();
            if (m[1] === "project") { toggleInList(GV.projects, id); _elkLastKey = ""; paintPlan(true); return; }
            if (m[1] === "tributary") { toggleInList(GV.tributaries, id); _elkLastKey = ""; paintPlan(true); return; }
            const inSidebar = typeof e.target.closest === "function" && !!e.target.closest(".gv-sidepane");
            if (inSidebar && GV.sidepaneOpen && (GV.sidepaneView === "trib" || GV.originTrib)) {
              openDetailFromSidebar(id);
              return;
            }
            openItemDetail(id);
            paintPlan(true);
            g.setTimeout(() => scrollToNode(id), 60);
            return;
          }
        }
        const nodeEl = !e.target.closest("[data-owner-act]") && e.target.closest(".gv-node[data-node-id]");
        if (nodeEl) {
          const nid = nodeEl.getAttribute("data-node-id") || "";
          if (nid) {
            openItemDetail(nid);
            paintPlan(true);
            return;
          }
        }
        const tribCardEl = e.target.closest(".gp-trib-card[data-col-trib]");
        if (tribCardEl && !e.target.closest("a[href], button, .gv-node")) {
          const ctr = tribCardEl.getAttribute("data-col-trib") || "";
          if (ctr) {
            openTribDetail(ctr);
            return;
          }
        }
        const gCard = e.target.closest("[data-g-choice][data-g-id]");
        if (gCard && ownerToken) {
          const gid = gCard.getAttribute("data-g-id") || "";
          const tid = gCard.getAttribute("data-owner-id") || GV.selectedId;
          const tk = allFactTickets().find(t => t.id === tid) || activeApprovalTicket();
          openOwnerRework(tk, gid);
          return;
        }
        const qCard = e.target.closest("[data-q-key][data-q-choice]");
        if (qCard && ownerToken) {
          const q = selectedQuestion() || activeQuestion();
          if (q) {
            const key = qCard.getAttribute("data-q-key") || "";
            const choice = qCard.getAttribute("data-q-choice") || "";
            if (!OWN.qDrafts[q.sha256]) OWN.qDrafts[q.sha256] = {};
            OWN.qDrafts[q.sha256][key] = choice;
            paintPlanSidepaneOwner();
      paintRunControlsSlot();
      paintSidepaneRunSlot();
          }
          return;
        }
        const owBtn = e.target.closest("[data-owner-act]");
        if (owBtn && ownerToken) {
          const act = owBtn.getAttribute("data-owner-act");
          if (act === "run-start" || act === "run-stop" || act === "run-pause" || act === "run-resume") {
            const action = act.replace(/^run-/, "");
            const tid = owBtn.getAttribute("data-owner-id") || "";
            const body = tid ? { action, id: tid } : { action };
            postOwnerJSON("/api/run/control", body, res => (res && res.summary) || ("Applied " + action));
            return;
          }
          if (act === "worker-spawn") {
            postOwnerJSON("/api/workers/spawn", {}, () => "Launched detached ./zn work worker");
            return;
          }
          if (act === "claim-release") {
            const tid = owBtn.getAttribute("data-owner-id") || "";
            const kind = owBtn.getAttribute("data-owner-kind") || "";
            const worker = owBtn.getAttribute("data-owner-worker") || "";
            const body = { id: tid };
            if (kind) body.kind = kind;
            if (worker) body.worker = worker;
            postOwnerJSON("/api/claims/release", body, res => (res && res.summary) || ("Released " + tid));
            return;
          }
          if (act === "approve") {
            const tid = owBtn.getAttribute("data-owner-id") || "";
            const tk = allFactTickets().find(t => t.id === tid) || activeApprovalTicket();
            triggerOwnerApprove(tk);
            return;
          }
          if (act === "rework-open") {
            const tid = owBtn.getAttribute("data-owner-id") || "";
            const tk = allFactTickets().find(t => t.id === tid) || activeApprovalTicket();
            openOwnerRework(tk, "");
            return;
          }
          if (act === "rework-cancel") {
            OWN.reworkOpen = false;
            paintPlanSidepaneOwner();
      paintRunControlsSlot();
      paintSidepaneRunSlot();
            return;
          }
          if (act === "rework-submit") {
            const tid = owBtn.getAttribute("data-owner-id") || OWN.reworkTarget;
            const hash = owBtn.getAttribute("data-owner-hash") || "";
            const ta = doc.querySelector("textarea[data-owner-rework-reason]");
            const reason = String(ta ? ta.value : OWN.reworkDraft).trim();
            OWN.reworkDraft = ta ? ta.value : OWN.reworkDraft;
            if (!reason) { paintOwnerStatus("Reason is required before sending back.", true); return; }
            const stSel = doc.querySelector("select[data-owner-rework-stage]");
            const gSel = doc.querySelector("select[data-owner-rework-guess]");
            const stage = stSel ? stSel.value : OWN.reworkStage;
            const guess = gSel ? gSel.value : OWN.reworkGuess;
            OWN.reworkStage = stage;
            OWN.reworkGuess = guess;
            postOwnerJSON("/api/rework", { id: tid, stage, reason, hash, guess: guess && guess !== "none" ? guess : undefined }, () => {
              OWN.reworkOpen = false;
              OWN.reworkDraft = "";
              return "Sent back " + tid;
            });
            return;
          }
          if (act === "question-open") {
            const qid = owBtn.getAttribute("data-owner-id") || "";
            const q = allFactQuestions().find(x => x.id === qid && !x.answered) || activeQuestion();
            if (q) { openItemDetail(q.id); paintPlan(true); }
            return;
          }
          if (act === "answer-submit") {
            const qid = owBtn.getAttribute("data-owner-id") || "";
            const wantHash = owBtn.getAttribute("data-owner-hash") || "";
            const q = allFactQuestions().find(x => x.id === qid && (wantHash ? x.sha256 === wantHash : !x.answered))
              || allFactQuestions().find(x => x.id === qid && !x.answered)
              || selectedQuestion()
              || activeQuestion();
            if (!q) return;
            const secs = Array.isArray(q.sections) ? q.sections : [];
            const answers = [];
            if (secs.length > 0) {
              const draft = OWN.qDrafts[q.sha256] || (OWN.qDrafts[q.sha256] = {});
              const missing = [];
              const textEls = typeof doc.querySelectorAll === "function" ? doc.querySelectorAll("textarea[data-q-text]") : [];
              for (const sec of secs) {
                let rawVal = draft[sec.key];
                if (!Array.isArray(sec.options) || sec.options.length === 0) {
                  for (const el of textEls) {
                    if (el.getAttribute("data-q-text") === sec.key) { rawVal = el.value; draft[sec.key] = String(el.value || ""); break; }
                  }
                }
                const choice = String(rawVal != null ? rawVal : (sec.answer || "")).trim();
                if (!choice) missing.push(sec.key);
                else answers.push({ key: sec.key, choice });
              }
              if (missing.length > 0) {
                paintOwnerStatus("Answer every section first (missing: " + missing.join(", ") + ").", true);
                return;
              }
            } else {
              const ta = doc.querySelector('textarea[data-q-free="1"]');
              const val = String(ta ? ta.value : (OWN.qFree[q.sha256] || "")).trim();
              if (!val) { paintOwnerStatus("Answer text is required.", true); return; }
              OWN.qFree[q.sha256] = val;
              answers.push({ choice: val });
            }
            postOwnerJSON("/api/answer", { id: q.id, hash: q.sha256, source: q.source || "", answers }, () => "Answered " + q.id);
            return;
          }
          if (act === "talk-open") {
            const addr = owBtn.getAttribute("data-talk-addr") || "";
            OWN.talkAddr = addr;
            OWN.talkErr = "";
            OWN.talkMsg = "";
            paintPlanTalkSlots();
            return;
          }
          if (act === "talk-cancel") {
            OWN.talkAddr = "";
            OWN.talkNote = "";
            OWN.talkErr = "";
            OWN.talkMsg = "";
            paintPlanTalkSlots();
            return;
          }
          if (act === "talk-launch") {
            const addr = owBtn.getAttribute("data-talk-addr") || OWN.talkAddr || GV.selectedId || "";
            const noteEl = typeof doc.querySelector === "function" ? doc.querySelector("[data-talk-note]") : null;
            const note = String(noteEl ? noteEl.value : (OWN.talkNote || "")).trim();
            OWN.talkNote = note;
            if (note.length > 300) {
              OWN.talkErr = "Note must be at most 300 characters.";
              paintPlanTalkSlots();
              return;
            }
            const payload = { address: addr };
            if (note) payload.note = note;
            postOwnerJSON("/api/talk", payload, data => "Opened terminal for " + ((data && data.command) || ("zn talk " + addr)));
            return;
          }
          if (act === "idea-open") {
            openOwnerIdeaModal();
            return;
          }
          if (act === "idea-cancel") {
            const modal = doc.getElementById("modal");
            if (modal) { modal.hidden = true; modal.innerHTML = ""; }
            return;
          }
          if (act === "idea-submit") {
            const modal = doc.getElementById("modal");
            const kEl = modal && modal.querySelector ? modal.querySelector("[data-owner-idea-kind]") : null;
            const pEl = modal && modal.querySelector ? modal.querySelector("[data-owner-idea-project]") : null;
            const trEl = modal && modal.querySelector ? modal.querySelector("[data-owner-idea-tributary]") : null;
            const tEl = modal && modal.querySelector ? modal.querySelector("[data-owner-idea-title]") : null;
            const dEl = modal && modal.querySelector ? modal.querySelector("[data-owner-idea-desc]") : null;
            const kind = kEl ? kEl.value : OWN.ideaKind;
            const project = pEl ? pEl.value : OWN.ideaProject;
            const tributary = trEl ? trEl.value : OWN.ideaTributary;
            const title = tEl ? tEl.value : OWN.ideaTitle;
            const desc = String(dEl ? dEl.value : OWN.ideaDesc).trim();
            OWN.ideaKind = kind; OWN.ideaProject = project; OWN.ideaTributary = tributary; OWN.ideaTitle = title; OWN.ideaDesc = desc;
            if (!desc) { paintOwnerStatus("Description is required.", true); return; }
            const body = { kind, desc };
            if (title.trim()) body.title = title.trim();
            if (project) body.project = project;
            if (tributary) body.tributary = tributary;
            postOwnerJSON("/api/ideas", body, data => {
              OWN.ideaTitle = ""; OWN.ideaDesc = "";
              if (modal) { modal.hidden = true; modal.innerHTML = ""; }
              return "Created " + (data && data.id ? data.id : "idea");
            });
            return;
          }
          if (act === "idea-edit-open") {
            const it = selectedIdeaItem();
            if (!it) return;
            OWN.ideaEditOpen = true;
            OWN.ideaEditTarget = it.id;
            OWN.ideaEditDraft = {
              id: it.id,
              title: _str(it.title),
              tributary: editableTributary(it.tributary),
              problem: _str(it.problem),
              solution: _str(it.solution),
              nonGoals: _str(it.non_goals),
              scopeDecision: "",
            };
            OWN.err = "";
            OWN.msg = "";
            paintPlanSidepaneOwner();
            return;
          }
          if (act === "idea-edit-cancel") {
            OWN.ideaEditOpen = false;
            OWN.ideaEditTarget = "";
            OWN.ideaEditDraft = null;
            paintPlanSidepaneOwner();
            return;
          }
          if (act === "idea-edit-submit") {
            const it = selectedIdeaItem();
            if (!it || !it.doc_hash) return;
            const sp = doc.querySelector(".gv-idea-edit-box") || doc;
            const tEl = sp.querySelector ? sp.querySelector("[data-owner-idea-edit-title]") : null;
            const trEl = sp.querySelector ? sp.querySelector("[data-owner-idea-edit-tributary]") : null;
            const pEl = sp.querySelector ? sp.querySelector("[data-owner-idea-edit-problem]") : null;
            const sEl = sp.querySelector ? sp.querySelector("[data-owner-idea-edit-solution]") : null;
            const nEl = sp.querySelector ? sp.querySelector("[data-owner-idea-edit-nongoals]") : null;
            const scEl = sp.querySelector ? sp.querySelector("[data-owner-idea-edit-scope]") : null;
            const cur = OWN.ideaEditDraft && OWN.ideaEditDraft.id === it.id ? OWN.ideaEditDraft : {};
            const title = tEl ? String(tEl.value) : _str(cur.title != null ? cur.title : it.title);
            const tributary = trEl ? String(trEl.value) : editableTributary(cur.tributary != null ? cur.tributary : it.tributary);
            const problem = pEl ? String(pEl.value) : _str(cur.problem != null ? cur.problem : it.problem);
            const solution = sEl ? String(sEl.value) : _str(cur.solution != null ? cur.solution : it.solution);
            const nonGoals = nEl ? String(nEl.value) : _str(cur.nonGoals != null ? cur.nonGoals : it.non_goals);
            const scopeDecision = scEl ? String(scEl.value).trim() : _str(cur.scopeDecision).trim();
            OWN.ideaEditDraft = { id: it.id, title, tributary, problem, solution, nonGoals, scopeDecision };
            const scopeChanged = title.trim() !== _str(it.title).trim()
              || problem.trim() !== _str(it.problem).trim()
              || solution.trim() !== _str(it.solution).trim()
              || nonGoals.trim() !== _str(it.non_goals).trim();
            if (it.captured && scopeChanged && !scopeDecision) {
              paintOwnerStatus("Scope decision note is required when editing a captured idea.", true);
              return;
            }
            const body = {
              id: it.id,
              hash: it.doc_hash,
              title,
              tributary,
              problem,
              solution,
              nonGoals,
            };
            if (scopeDecision) body.scopeDecision = scopeDecision;
            postOwnerJSON("/api/ideas/edit", body, data => {
              if (data && data.hash) it.doc_hash = data.hash;
              it.title = title;
              it.tributary = tributary || "unsorted";
              it.problem = problem;
              if (data && data.scopeLine) {
                const baseProb = String(it.problem || "").replace(/\n+$/, "");
                it.problem = baseProb ? (baseProb + "\n\n" + data.scopeLine) : data.scopeLine;
              }
              it.solution = solution;
              it.non_goals = nonGoals;
              OWN.ideaEditOpen = false;
              OWN.ideaEditTarget = "";
              OWN.ideaEditDraft = null;
              paintPlan(true);
              return "Updated " + it.id;
            });
            return;
          }
          if (act === "idea-challenge") {
            const it = selectedIdeaItem();
            if (!it || !it.doc_hash) return;
            postOwnerJSON("/api/ideas/challenge", { id: it.id, hash: it.doc_hash }, data => {
              if (data && data.hash) it.doc_hash = data.hash;
              it.idea = "queued";
              it.idea_stage = "queued";
              paintPlan(true);
              return "Queued " + it.id + " for re-challenge";
            });
            return;
          }
        }
        const outRow = e.target.closest(".gv-outbox-row[data-outbox-id]");
        if (outRow) {
          const oid = outRow.getAttribute("data-outbox-id") || "";
          if (oid) {
            openItemDetail(oid);
            paintPlan(true);
            g.setTimeout(() => scrollToNode(oid), 60);
            return;
          }
        }
      }
      if (st.view === "setup" || GV.setupOpen) {
        const saveBtn = e.target.closest("#su-save");
        if (saveBtn) { saveSetup(); return; }
        return;
      }
      if (st.view !== "approvals" && st.view !== "themes") return;
      const tgo = e.target.closest("[data-theme-go]");
      if (tgo) { AP.theme = tgo.dataset.themeGo || null; AP.project = AP.theme ? (tgo.dataset.themeProject || null) : null; AP.idx = 0; AP.note = null; if (st.view === "approvals") paintApprovals(); else g.location.hash = "#/approvals"; return; }
      const go = e.target.closest("[data-ap-go]"), nav = e.target.closest("[data-ap]"), cp = e.target.closest("[data-copy]");
      if (go) move(+go.dataset.apGo);
      else if (nav) move(AP.idx + (nav.dataset.ap === "next" ? 1 : -1));
      else if (cp) {
        const text = cp.dataset.copy, done = ok => { cp.textContent = ok ? "Copied" : R.copyFail(cp.dataset.copyKind); };
        try { g.navigator.clipboard.writeText(text).then(() => done(true), () => done(false)); } catch (err) { done(false); }
      }
    });
    let _hoverId = "";
    function applyHoverChain(nid) {
      if (GV.sidepaneOpen && GV.selectedId) return;
      if (nid === _hoverId) return;
      _hoverId = nid;
      const svg = typeof doc.querySelector === "function" ? doc.querySelector("svg.gv-edges") : null;
      if (!svg || typeof svg.querySelectorAll !== "function") return;
      const paths = Array.from(svg.querySelectorAll("path.gv-edge"));
      const nodes = Array.from(doc.querySelectorAll(".gv-river .gv-node[data-node-id]"));
      if (!nid) {
        svg.removeAttribute("data-has-focus");
        for (const p of paths) p.removeAttribute("data-highlight");
        for (const a of nodes) a.removeAttribute("data-chain");
        return;
      }
      const fwd = new Map(), rev = new Map();
      for (const p of paths) {
        const f = p.getAttribute("data-from"), t = p.getAttribute("data-to");
        if (!fwd.has(f)) fwd.set(f, []);
        if (!rev.has(t)) rev.set(t, []);
        fwd.get(f).push(p); rev.get(t).push(p);
      }
      const upNodes = new Set(), downNodes = new Set(), upEdges = new Set(), downEdges = new Set();
      const upStack = [nid], upSeen = new Set([nid]);
      while (upStack.length) {
        const cur = upStack.pop();
        for (const p of rev.get(cur) || []) {
          upEdges.add(p);
          const f = p.getAttribute("data-from");
          if (f && !upSeen.has(f)) { upSeen.add(f); upNodes.add(f); upStack.push(f); }
        }
      }
      const downStack = [nid], downSeen = new Set([nid]);
      while (downStack.length) {
        const cur = downStack.pop();
        for (const p of fwd.get(cur) || []) {
          if (!upEdges.has(p)) downEdges.add(p);
          const t = p.getAttribute("data-to");
          if (t && !downSeen.has(t)) { downSeen.add(t); downNodes.add(t); downStack.push(t); }
        }
      }
      if (!upEdges.size && !downEdges.size) {
        svg.removeAttribute("data-has-focus");
        for (const p of paths) p.removeAttribute("data-highlight");
        for (const a of nodes) a.removeAttribute("data-chain");
        return;
      }
      svg.setAttribute("data-has-focus", "true");
      for (const p of paths) {
        if (upEdges.has(p)) p.setAttribute("data-highlight", "up");
        else if (downEdges.has(p)) p.setAttribute("data-highlight", "down");
        else p.removeAttribute("data-highlight");
      }
      for (const a of nodes) {
        const id = a.getAttribute("data-node-id");
        if (upNodes.has(id)) a.setAttribute("data-chain", "up");
        else if (downNodes.has(id)) a.setAttribute("data-chain", "down");
        else a.removeAttribute("data-chain");
      }
    }
    doc.addEventListener("mouseover", e => {
      if (!LIVE.on || !isPlanPage() || !e.target || !e.target.closest) return;
      const nodeEl = e.target.closest(".gv-node[data-node-id]");
      applyHoverChain(nodeEl ? (nodeEl.getAttribute("data-node-id") || "") : "");
    });
    doc.addEventListener("input", e => {
      if (isPlanPage() && e.target && e.target.id === "gv-search") {
        GV.query = e.target.value || "";
        paintPlan(true);
        return;
      }
      if (isPlanPage() && e.target && e.target.hasAttribute && e.target.hasAttribute("data-owner-rework-reason")) {
        OWN.reworkDraft = e.target.value || "";
        return;
      }
      if (isPlanPage() && e.target && e.target.hasAttribute && e.target.hasAttribute("data-q-text")) {
        const q = selectedQuestion() || activeQuestion();
        const k = e.target.getAttribute("data-q-text") || "";
        if (q && k) {
          if (!OWN.qDrafts[q.sha256]) OWN.qDrafts[q.sha256] = {};
          OWN.qDrafts[q.sha256][k] = e.target.value || "";
        }
        return;
      }
      if (isPlanPage() && e.target && e.target.hasAttribute && e.target.hasAttribute("data-q-free")) {
        const q = selectedQuestion() || activeQuestion();
        if (q) OWN.qFree[q.sha256] = e.target.value || "";
        return;
      }
      if (isPlanPage() && e.target && e.target.hasAttribute && e.target.hasAttribute("data-owner-idea-desc")) {
        OWN.ideaDesc = e.target.value || "";
        return;
      }
      if (isPlanPage() && e.target && e.target.hasAttribute && e.target.hasAttribute("data-owner-idea-title")) {
        OWN.ideaTitle = e.target.value || "";
        return;
      }
      if (isPlanPage() && e.target && e.target.hasAttribute) {
        const editMap = [
          ["data-owner-idea-edit-title", "title"],
          ["data-owner-idea-edit-tributary", "tributary"],
          ["data-owner-idea-edit-problem", "problem"],
          ["data-owner-idea-edit-solution", "solution"],
          ["data-owner-idea-edit-nongoals", "nonGoals"],
          ["data-owner-idea-edit-scope", "scopeDecision"],
        ];
        for (const [attr, key] of editMap) {
          if (e.target.hasAttribute(attr)) {
            const it = selectedIdeaItem();
            const targetId = OWN.ideaEditTarget || (it ? it.id : "");
            if (!OWN.ideaEditDraft || OWN.ideaEditDraft.id !== targetId) {
              OWN.ideaEditDraft = {
                id: targetId,
                title: it ? _str(it.title) : "",
                tributary: it ? editableTributary(it.tributary) : "",
                problem: it ? _str(it.problem) : "",
                solution: it ? _str(it.solution) : "",
                nonGoals: it ? _str(it.non_goals) : "",
                scopeDecision: "",
              };
            }
            OWN.ideaEditDraft[key] = e.target.value || "";
            return;
          }
        }
      }
      if (isPlanPage() && e.target && (e.target.id === "gv-tl-from" || e.target.id === "gv-tl-to")) {
        const fEl = doc.getElementById("gv-tl-from");
        const tEl = doc.getElementById("gv-tl-to");
        GV.timeline = { preset: "custom", from: fEl ? fEl.value : "", to: tEl ? tEl.value : "" };
        paintPlan(true);
        return;
      }
      if ((st.view === "setup" || GV.setupOpen) && SU.draft && e.target) {
        const id = e.target.id;
        if (id === "su-project") { SU.draft.project = e.target.value; return; }
        if (id === "su-tracker") { SU.draft.tracker_address = e.target.value; return; }
        if (id === "su-test") { SU.draft.test_command = e.target.value; return; }
        if (id === "su-webhook") { SU.draft.webhook_url = e.target.value; return; }
        if (e.target.classList && e.target.classList.contains("su-bind-cli")) {
          const i = +e.target.dataset.idx;
          if (SU.draft.bindings[i]) {
            const rawModel = R.setup.bindDisplayModel(SU.draft.bindings[i]);
            SU.draft.bindings[i].cli = e.target.value;
            const parsed = R.setup.splitModelAndEffort(SU.draft.bindings[i].cli, rawModel);
            SU.draft.bindings[i].model = parsed.model;
            SU.draft.bindings[i].effort = parsed.effort;
            SU.draft.preset = "custom";
            const w = R.setup.checkWarnings(SU.draft.bindings);
            if (w.xhigh.length === 0) SU.draft.confirm_xhigh = false;
            const box = doc.getElementById("su-warnings");
            if (box) box.innerHTML = R.setup.warningsHtml(w.xhigh, w.same_family, SU.draft.confirm_xhigh);
          }
          return;
        }
        if (e.target.classList && e.target.classList.contains("su-bind-model")) {
          const i = +e.target.dataset.idx;
          if (SU.draft.bindings[i]) {
            const parsed = R.setup.splitModelAndEffort(SU.draft.bindings[i].cli, e.target.value);
            SU.draft.bindings[i].model = parsed.model;
            SU.draft.bindings[i].effort = parsed.effort;
            SU.draft.preset = "custom";
            const w = R.setup.checkWarnings(SU.draft.bindings);
            if (w.xhigh.length === 0) SU.draft.confirm_xhigh = false;
            const box = doc.getElementById("su-warnings");
            if (box) box.innerHTML = R.setup.warningsHtml(w.xhigh, w.same_family, SU.draft.confirm_xhigh);
          }
          return;
        }
      }
      const x = apCurrent();
      if (!x || !e.target || e.target.id !== "ap-msg") return;
      msgs[x.ticket.id] = e.target.value; AP.msg = e.target.value; sbBox(x);
    });
    doc.addEventListener("change", e => {
      if (isPlanPage() && e.target && e.target.hasAttribute) {
        if (e.target.hasAttribute("data-owner-idea-project")) {
          OWN.ideaProject = e.target.value || "";
          const modal = doc.getElementById("modal");
          const trEl = modal && modal.querySelector ? modal.querySelector("[data-owner-idea-tributary]") : null;
          const tribs = themeNamesForProject(OWN.ideaProject);
          if (OWN.ideaTributary && tribs.indexOf(OWN.ideaTributary) < 0) OWN.ideaTributary = "";
          if (trEl) {
            trEl.innerHTML = ['<option value="">(default)</option>'].concat(tribs.map(t => '<option value="' + esc(t) + '"' + (OWN.ideaTributary === t ? " selected" : "") + ">" + esc(t) + "</option>")).join("");
            trEl.value = OWN.ideaTributary;
          }
          return;
        }
        if (e.target.hasAttribute("data-owner-idea-tributary")) { OWN.ideaTributary = e.target.value || ""; return; }
        if (e.target.hasAttribute("data-owner-idea-kind")) { OWN.ideaKind = e.target.value || "feature"; return; }
        if (e.target.hasAttribute("data-owner-idea-edit-tributary")) {
          const it = selectedIdeaItem();
          const targetId = OWN.ideaEditTarget || (it ? it.id : "");
          if (!OWN.ideaEditDraft || OWN.ideaEditDraft.id !== targetId) {
            OWN.ideaEditDraft = {
              id: targetId,
              title: it ? _str(it.title) : "",
              tributary: it ? editableTributary(it.tributary) : "",
              problem: it ? _str(it.problem) : "",
              solution: it ? _str(it.solution) : "",
              nonGoals: it ? _str(it.non_goals) : "",
              scopeDecision: "",
            };
          }
          OWN.ideaEditDraft.tributary = e.target.value || "";
          return;
        }
      }
      if ((st.view === "setup" || GV.setupOpen) && SU.draft && e.target) {
        if (e.target.name === "su-mode") { SU.draft.mode = e.target.value; paintSetup(); return; }
        if (e.target.id === "su-gitignore") { SU.draft.gitignore = !!e.target.checked; return; }
        if (e.target.id === "su-confirm-xhigh") { SU.draft.confirm_xhigh = !!e.target.checked; return; }
        if (e.target.id === "su-preset") {
          SU.draft.preset = e.target.value;
          if (e.target.value === "custom") {
            if ((!SU.draft.bindings || SU.draft.bindings.length === 0) && SU.data && Array.isArray(SU.data.bindings)) {
              SU.draft.bindings = SU.data.bindings.map(b => Object.assign({}, b));
            }
          } else {
            SU.draft.bindings = [];
            SU.draft.confirm_xhigh = false;
          }
          paintSetup();
          return;
        }
      }
      const x = apCurrent();
      if (!x || !e.target || e.target.id !== "ap-stage" || A.STAGES.indexOf(e.target.value) < 0) return;
      AP.stage = e.target.value; sbBox(x);
    });
    doc.addEventListener("keydown", e => {
      if (!LIVE.on) return;
      const w = doc.getElementById("modal");
      if (w && (w.hidden === false || (typeof w.hasAttribute === "function" && !w.hasAttribute("hidden") && w.hidden !== true))) {
        if (e.key === "Escape" && typeof w.querySelector === "function" && w.querySelector(".owner-idea-form")) {
          w.hidden = true;
          w.innerHTML = "";
          if (typeof e.preventDefault === "function") e.preventDefault();
        }
        return;
      }
      if (isPlanPage() && e.key === "Escape") {
        const menuEl = typeof doc.querySelector === "function" ? doc.querySelector(".ctl-menu") : null;
        if (menuEl) return;
        if (GV.setupOpen) { GV.setupOpen = false; clearDrawerRoute(); paintPlanDrawers(); e.preventDefault(); return; }
        if (GV.coverageOpen) { GV.coverageOpen = false; clearDrawerRoute(); paintPlanDrawers(); e.preventDefault(); return; }
        if (GV.statsOpen) { GV.statsOpen = false; clearDrawerRoute(); paintPlanDrawers(); e.preventDefault(); return; }
        if (GV.sidepaneOpen) { resetSidepane(); clearDrawerRoute(); paintPlan(true); e.preventDefault(); return; }
        return;
      }
      if (isPlanPage() && typeof doc.querySelector === "function" && doc.querySelector("#pg-body .shell-views")) {
        const res = R.shell.handleKey(shellKeyState, e, Date.now());
        shellKeyState = res.state;
        if (res.consumed) {
          if (typeof e.preventDefault === "function") e.preventDefault();
          if (res.navigateTo) {
            const targetHash = "#/" + res.navigateTo;
            st.route = { view: res.navigateTo, kind: null, id: null, x: null };
            st.view = res.navigateTo;
            if (g.location.hash !== targetHash) g.location.hash = targetHash;
            switchShellView(res.navigateTo);
          }
          return;
        }
      }
      if (isPlanPage() && ownerToken && !e.ctrlKey && !e.metaKey && !e.altKey) {
        const tg = e.target;
        const tag = tg && tg.tagName ? String(tg.tagName).toUpperCase() : "";
        const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || (tg && tg.isContentEditable);
        if (!typing) {
          if (e.key === "a") {
            const tk = activeApprovalTicket();
            if (tk) { e.preventDefault(); triggerOwnerApprove(tk); return; }
          } else if (e.key === "r") {
            const tk = activeApprovalTicket();
            if (tk) { e.preventDefault(); openOwnerRework(tk, ""); return; }
          } else if (e.key === "q") {
            const q = activeQuestion();
            if (q) { e.preventDefault(); openItemDetail(q.id); paintPlan(true); return; }
          } else if (e.key === "i") {
            e.preventDefault();
            openOwnerIdeaModal();
            return;
          }
        }
      }
      if (st.view !== "approvals" || !st.route || !st.route.id) return;
      const act = A.keyAction(e);
      if (act) { e.preventDefault(); move(AP.idx + (act === "next" ? 1 : -1)); }
    });
    /* the reader's place: the scroll position of the route on show is remembered as it moves, and given back when Back returns to the
       route (the page's own router resets it to the top, and its listener ran first). Kept in page memory only. */
    doc.addEventListener("mouseenter", e => {
      if (!LIVE.on || !isPlanPage() || !e.target || !e.target.closest) return;
      const card = e.target.closest('[data-region="actions-drawer"] .gp-act-card[data-act-id]');
      if (!card) return;
      const aid = card.getAttribute("data-act-id") || "";
      if (aid && GV.hoverAction !== aid) {
        if (typeof doc.querySelectorAll === "function") {
          for (const prev of doc.querySelectorAll('[data-region="actions-drawer"] .gp-act-card[data-active="true"]')) {
            if (prev !== card) prev.setAttribute("data-active", "false");
          }
        }
        GV.hoverAction = aid;
        card.setAttribute("data-active", "true");
        updateActionsOverlay();
      }
    }, true);
    doc.addEventListener("mouseleave", e => {
      if (!LIVE.on || !isPlanPage() || !e.target || !e.target.closest) return;
      const card = e.target.closest('[data-region="actions-drawer"] .gp-act-card[data-act-id]');
      if (!card || e.target !== card) return;
      const aid = card.getAttribute("data-act-id") || "";
      if (aid && GV.hoverAction === aid) {
        GV.hoverAction = null;
        card.setAttribute("data-active", "false");
        updateActionsOverlay();
      }
    }, true);
    doc.addEventListener("scroll", e => {
      if (LIVE.on && e && e.target && e.target === $("#view")) { if (Object.keys(scrolls).length > SCROLL_KEYS) for (const k of Object.keys(scrolls)) delete scrolls[k]; scrolls[hashKey()] = e.target.scrollTop; }
      if (LIVE.on && isPlanPage() && e && e.target && e.target.classList && (e.target.classList.contains("gv-river") || e.target.classList.contains("gp-actions-drawer"))) updateActionsOverlay();
    }, true);
    doc.addEventListener("toggle", e => {
      const t = e && e.target;
      if (!t || t.tagName !== "DETAILS" || !t.classList || !t.classList.contains("gv-trail-panel")) return;
      const tid = typeof t.getAttribute === "function" ? t.getAttribute("data-trail-id") : "";
      if (tid && tid === TR.id) {
        TR.open = Boolean(t.open) || (typeof t.hasAttribute === "function" && t.hasAttribute("open"));
      }
    }, true);
    if (typeof g.addEventListener === "function") {
      g.addEventListener("resize", () => { if (LIVE.on && isPlanPage()) updateActionsOverlay(); });
    }
    g.addEventListener("hashchange", () => {
      if (captureTokenFromHash() && st.view !== "setup") applyRoute();
      if (isPlanPage()) {
        const r = st.route || (typeof g.parseRoute === "function" ? g.parseRoute() : { view: "plan", kind: null });
        const hasShell = !!(typeof doc.querySelector === "function" && doc.querySelector("#pg-body .shell-views"));
        const isTopShellView = !r.kind && R.shell.VIEWS.some(v => v.id === r.view);
        if (hasShell && isTopShellView) {
          switchShellView(r.view);
        } else {
          applyPlanRoute();
          paintPlan(true);
        }
      }
      const v = $("#view"), key = hashKey();
      if (LIVE.on && v && Object.prototype.hasOwnProperty.call(scrolls, key)) v.scrollTop = scrolls[key];
    });

    /* what the list shows of /api/state: who holds what. The answer's times change every time and repaint nothing */
    const holdersOf = s => JSON.stringify([(s && Array.isArray(s.claims) ? s.claims : []).map(c => c && [c.unit, c.raft, c.worker, c.activity]), (s && Array.isArray(s.workers) ? s.workers : []).map(w => w && [w.id, w.cli])]);
    let held = holdersOf(null);
    function paintHolders() {
      const now = holdersOf(LIVE.state);
      if (now === held) return;
      held = now;
      if (st.view === "approvals" && (!st.route || !st.route.id)) paintApprovals(); // the walk shows no holder, and a message may be typed there
    }
    function refresh() {
      if (LIVE.busy) { LIVE.again = true; return; }
      LIVE.busy = true;
      g.fetch("/api/state", { cache: "no-store" }).then(r => (r.ok ? r.json() : Promise.reject(new Error("HTTP " + r.status)))).then(s => {
        LIVE.state = s; LIVE.err = null;
      }).catch(e => { LIVE.err = e && e.message ? e.message : String(e); }).then(() => {
        LIVE.busy = false;
        paintHolders();
        const s = viewSurface();
        if (s && s.refresh) s.refresh(); else background();
        for (const id of allParts(onScreen())) if (LIVE.on && SURF[id] && SURF[id].refresh) SURF[id].refresh();
        updateLive(); updateBadge(); updateKzone();
        if (LIVE.again) { LIVE.again = false; refresh(); }
      });
    }
    /* EventSource does not retry after an answer that is not 200 (the daemon caps the streams at 16 and answers 503), so a
       closed stream is reopened here, with a growing pause, and the badge says why */
    let delay = 250;
    function subscribe() {
      doc.addEventListener("input", e => {
        if (e && e.target && e.target.id === "st-view-name") ST.viewName = e.target.value || "";
      });
      doc.addEventListener("change", e => {
        const t = e && e.target;
        if (!t) return;
        if (t.id === "st-measure") { ST.query.measure = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        else if (t.id === "st-divide") { ST.query.divide_by = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        else if (t.id === "st-slice") { ST.query.slice = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        else if (t.id === "st-bucket") { ST.query.time_bucket = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        else if (t.id === "st-range") { ST.query.range = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        else if (t.id === "st-from") { ST.query.from = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        else if (t.id === "st-to") { ST.query.to = t.value; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
      });
      doc.addEventListener("click", e => {
        if (!e || !e.target || typeof e.target.closest !== "function") return;
        if (!isPlanPage() && e.target.closest('[data-gv-act="toggle-stats"]')) {
          GV.statsOpen = !GV.statsOpen;
          if (GV.statsOpen) refreshStats();
          return;
        }
        if (e.target.closest("#st-view-save")) {
          const name = (ST.viewName || "").trim();
          if (name) postStatsView({ action: "save", view: Object.assign({ name }, ST.query) });
          return;
        }
        const del = e.target.closest("[data-st-del]");
        if (del) {
          const name = del.getAttribute("data-st-del");
          if (name) postStatsView({ action: "delete", name });
          return;
        }
        const ld = e.target.closest("[data-st-load]");
        if (ld) {
          const name = ld.getAttribute("data-st-load");
          const v = ST.views.find(x => x.name === name);
          if (v) { ST.query = { measure: v.measure, divide_by: v.divide_by, slice: v.slice, time_bucket: v.time_bucket, range: v.range, from: v.from, to: v.to }; if (ST.lastModel) syncStatsSlot(ST.lastModel); }
        }
      });
      const es = new g.EventSource("/api/events");
      es.onopen = () => { LIVE.stream = true; LIVE.why = ""; delay = 250; updateBadge(); };
      es.onmessage = ev => {
        let msg = null;
        if (ev && typeof ev.data === "string") {
          try { msg = JSON.parse(ev.data); } catch (_) {}
        }
        if (msg && msg.kind === "hello" && typeof msg.build === "string" && msg.build) {
          if (!LIVE.build) LIVE.build = msg.build;
          else if (LIVE.build !== msg.build) {
            if (LIVE.reloading) return;
            LIVE.reloading = true;
            if (typeof es.close === "function") es.close();
            if (g.location && typeof g.location.reload === "function") g.location.reload();
            return;
          }
        }
        refresh();
        if (GV.statsOpen) refreshStats();
      };
      es.onerror = () => {
        LIVE.stream = false;
        if (es.readyState === 2) {
          es.close();
          LIVE.why = "the event stream closed (too many tabs or daemon restarting); trying again in " + Math.max(1, Math.round(delay / 1000)) + " s";
          g.setTimeout(subscribe, delay);
          delay = Math.min(delay * 2, 30000);
        } else LIVE.why = "reconnecting";
        updateBadge();
      };
    }
    function tick() {
      $$("[data-lsince]").forEach(el => { const t = fmtDur(Date.now() - (+el.dataset.lsince) * 1000); if (el.textContent !== t) el.textContent = t; });
      $$("[data-lheard]").forEach(el => { const t = fmtDur(Date.now() - (+el.dataset.lheard) * 1000) + " ago"; if (el.textContent !== t) el.textContent = t; });
      $$("[data-ldays]").forEach(el => { const t = A.days(Date.now() - (+el.dataset.ldays) * 1000); if (el.textContent !== t) el.textContent = t; });
      updateBadge();
    }
    g.setInterval(tick, 1000);
    g.addEventListener("hashchange", () => g.setTimeout(updateBadge, 0));
    doc.addEventListener("click", () => g.setTimeout(updateBadge, 0));
    if (LIVE.on) {
      g.setInterval(refresh, 15000); // keeps "last heard" fresh: beats are not events
      subscribe();
      refresh();
    }
    /* the page's own start code ran before this script: take the home or captured setup route now */
    if (LIVE.on && (!String(g.location.hash || "").replace(/^#\/?/, "") || (capturedStartupToken && st.view !== "setup"))) applyRoute();
    else if (LIVE.on) {
      /* a direct load: the page drew its rail and view before this script; draw the rail's count and the live surface now, asking nothing */
      if (typeof g.renderRail === "function") g.renderRail();
      const s = viewSurface();
      if (s) { s.paint(); withParts(); }
    }
    updateBadge();
    if (LIVE.on && typeof g.updateLive === "function") g.updateLive(); // the pill the page drew said "not live yet": now it says loading
    installed = true;
    return { missing: [], get surfaces() { return Object.keys(SURF); }, register: liveSurface };
  }

  root.LiveApp = { make, install, sanitizeSvg, MD_RULES, MD_CSS, AP_RULES, AP_CSS, GV_RULES, GV_CSS, OWNER_RULES, OWNER_CSS, STATS_RULES, STATS_CSS };
  root.LiveApp.result = install(root);
})(globalThis);
