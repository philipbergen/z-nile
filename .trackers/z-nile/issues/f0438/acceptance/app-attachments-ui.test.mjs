import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const homeDir = path.resolve(appDir, "..");
const repoRoot = process.env.ZN_REPO_ROOT
  ? path.resolve(process.env.ZN_REPO_ROOT)
  : path.resolve(homeDir, "..");
const testsDir = path.join(homeDir, "tests");
const H = require(path.join(testsDir, "tooling", "app-page-harness.js"));

const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");

const SECRET = "c7".repeat(32);
const HASH1 = "a".repeat(64);
const HOSTILE = '"><img src=x onerror=1><script>alert(1)</script>';
const SAMPLE_PNG_B64 =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+ip1sAAAAASUVORK5CYII=";
const SAMPLE_MD = "# Design note\n\nSupports **bold** and <b>escaped html</b>.\n\n- bullet one";

function interactiveNesting(html) {
  const out = [];
  const stack = [];
  for (const m of html.matchAll(/<(\/?)(a|button)\b[^>]*>/g)) {
    if (m[1]) {
      const i = stack.lastIndexOf(m[2]);
      if (i >= 0) stack.length = i;
      continue;
    }
    if (stack.length) out.push(`<${m[2]}> inside <${stack[stack.length - 1]}>`);
    stack.push(m[2]);
  }
  return out;
}

const lum = (h) => {
  const c = [1, 3, 5]
    .map((i) => parseInt(h.slice(i, i + 2), 16) / 255)
    .map((v) => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4)));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
};
const cr = (a, b) => {
  const x = lum(a);
  const y = lum(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
};
const rgbToHsl = (r, g, b) => {
  r /= 255;
  g /= 255;
  b /= 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const l = (max + min) / 2;
  if (max === min) return [0, 0, l * 100];
  const d = max - min;
  const s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
  const h =
    max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h * 60, s * 100, l * 100];
};
const isPurpleHsl = (hue, sat) => {
  const h = ((hue % 360) + 360) % 360;
  return sat >= 15 && h >= 235 && h <= 322;
};

const ATT_LIST = [
  { name: "sketch.png", kind: "image", mime: "image/png", size: 68, url: "/api/attachment/f0101/sketch.png" },
  { name: "pasted-image-1.png", kind: "image", mime: "image/png", size: 68, url: "/api/attachment/f0101/pasted-image-1.png" },
  { name: "notes.md", kind: "markdown", mime: "text/markdown; charset=utf-8", size: SAMPLE_MD.length, url: "/api/attachment/f0101/notes.md" },
  { name: "mockup.html", kind: "html", mime: "text/html; charset=utf-8", size: 64, url: "/api/attachment/f0101/mockup.html" },
];

function makeFacts() {
  return {
    "/api/state": { seq: 1, now: 1000, workers: [], claims: [] },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1,
        at: 1000,
        themes: [{ id: "pipeline", title: "Pipeline", purpose: "", units: ["f0101"] }],
      },
    },
    "/api/ideas/list": {
      state: "ok",
      facts: {
        version: 1,
        at: 1000,
        commit: "abc1234",
        sig: "sig-ideas-att-1",
        projects: ["z-nile"],
        tributaries: [{ project: "z-nile", id: "pipeline", title: "Pipeline" }],
        ideas: [
          {
            id: "f0101",
            type: "feature",
            title: "Attachable idea " + HOSTILE,
            slug: "attachable-idea",
            project: "z-nile",
            tributary: "pipeline",
            status: "new",
            design: "draft",
            idea: "challenged",
            ideaState: "challenged",
            captured: true,
            hash: HASH1,
            problem: "- Problem with pictures",
            solution: "- Solution with previews",
            nonGoals: "- No delete",
            openHuman: [],
            reviews: [],
            attachments: ATT_LIST.map((x) => Object.assign({}, x)),
          },
        ],
      },
    },
    "/api/units": {
      state: "ok",
      facts: {
        version: 1,
        at: 1000,
        commit: "abc1234",
        sig: "sig-units-att-1",
        dropped: 0,
        withdrawn_cut: 0,
        units: [
          {
            id: "f0101",
            kind: "ticket",
            title: "Attachable idea",
            project: "z-nile",
            state: "backlog",
            tributary: "pipeline",
            themes: ["pipeline"],
            raft: "",
            members: [],
            depends_on: [],
            problem: "Problem with pictures",
            solution: "Solution with previews",
            design: [{ heading: "Overview", text: "Design body" }],
            attachments: ATT_LIST.map((x) => Object.assign({}, x)),
          },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: {
        version: 2,
        at: 1000,
        run: "20261214T000000Z-abcd",
        scope: "",
        questions: [],
        projects: ["z-nile"],
        themes: [
          {
            id: "pipeline",
            project: "z-nile",
            title: "Pipeline",
            purpose: "",
            rafts: [
              {
                id: "R0001",
                title: "Single raft",
                single: true,
                themes: ["pipeline"],
                tickets: [
                  {
                    id: "f0101",
                    title: "Attachable idea",
                    hash: HASH1,
                    why: "no approval",
                    place: "origin/main",
                    idea: { problem: "Problem with pictures", solution: "Solution with previews" },
                    design: [{ heading: "Overview", text: "Design body" }],
                    extra: [],
                    comments: 0,
                    fenced: [],
                    guesses: [],
                    reviews: [],
                    links: {},
                    attachments: ATT_LIST.map((x) => Object.assign({}, x)),
                  },
                ],
              },
            ],
          },
        ],
      },
    },
    "/api/attachment/f0101/notes.md": SAMPLE_MD,
  };
}

function loadLive({ hash = "#/ideas/f0101", owner = true, attachReply = null } = {}) {
  const facts = makeFacts();
  const posts = [];
  const fullHash = owner ? `${hash}#t=${SECRET}` : hash;
  const p = H.loadPage({
    dir: appDir,
    protocol: "http:",
    hash: fullHash,
    live: true,
    facts,
    after(sc, box) {
      if (sc.attrs.id !== "shell") return;
      box.FileReader = function () {
        this.readAsDataURL = (f) => {
          this.result = `data:${f.type || "application/octet-stream"};base64,${f._b64 || SAMPLE_PNG_B64}`;
          if (typeof this.onload === "function") this.onload();
        };
        this.readAsText = (f) => {
          this.result = String(f._text || "");
          if (typeof this.onload === "function") this.onload();
        };
      };
      const baseFetch = box.fetch;
      box.fetch = (u, init) => {
        if (u === "/api/ideas/attach" && init && init.method === "POST") {
          posts.push({ url: u, headers: init.headers || {}, body: init.body });
          const reply = typeof attachReply === "function" ? attachReply(init) : attachReply;
          if (reply) {
            const payload = JSON.stringify(reply.body);
            return Promise.resolve({
              ok: reply.status >= 200 && reply.status < 300,
              status: reply.status,
              headers: { get: () => "application/json" },
              text: () => Promise.resolve(payload),
              json: () => Promise.resolve(reply.body),
            });
          }
          let reqName = "pasted-image-2.png";
          if (typeof init.body === "string") {
            try {
              const parsed = JSON.parse(init.body);
              if (parsed && parsed.name) reqName = String(parsed.name);
            } catch {}
          }
          const added = {
            ok: true,
            id: "f0101",
            name: reqName,
            kind: "image",
            mime: "image/png",
            size: 68,
            url: `/api/attachment/f0101/${reqName}`,
            relPath: `.trackers/z-nile/issues/f0101/attachments/${reqName}`,
          };
          const payload = JSON.stringify(added);
          return Promise.resolve({
            ok: true,
            status: 200,
            headers: { get: () => "application/json" },
            text: () => Promise.resolve(payload),
            json: () => Promise.resolve(added),
          });
        }
        return baseFetch(u, init);
      };
    },
  });
  return { p, posts, facts };
}

test("AC3.1: ideas.attach mock deleted from index.html, registered live at install, and app-surfaces gate passes", async () => {
  assert.ok(
    !/<script\b[^>]*data-mock="ideas\.attach"/.test(page),
    "index.html must delete <script data-mock=\"ideas.attach\"> when f0438 turns it live"
  );
  assert.ok(
    page.includes('id: "ideas.attach"'),
    "index.html SURFACES registry must keep the ideas.attach row"
  );
  const { p } = loadLive({ hash: "#/themes", owner: false });
  await p.flush();
  const surfaces = Array.from(
    p.json("typeof LiveApp === 'undefined' || !LiveApp.result || !LiveApp.result.surfaces ? [] : Array.from(LiveApp.result.surfaces)") || []
  );
  assert.ok(surfaces.includes("ideas.attach"), "LiveApp.result.surfaces must register ideas.attach at install: " + JSON.stringify(surfaces));

  const gateOut = execFileSync(
    process.execPath,
    [path.join(testsDir, "tooling", "app-surfaces.node.js"), appDir, repoRoot],
    { encoding: "utf8" }
  );
  assert.equal(gateOut.trim(), "ok", "app-surfaces.node.js must pass with ok");

  // Pending /api/ideas/list (matching app-surfaces.node.js stubFacts) and consecutive repaints keep [data-slot="ideas.attach"] non-empty
  const pendingFacts = makeFacts();
  delete pendingFacts["/api/ideas/list"];
  const pend = H.loadPage({ dir: appDir, protocol: "http:", hash: "#/ideas", live: true, facts: pendingFacts });
  await pend.flush();
  const s1 = pend.all('#pg-body [data-slot="ideas.attach"]');
  assert.equal(s1.length, 1, "pending #/ideas must render exactly one [data-slot=\"ideas.attach\"]");
  assert.ok(s1[0].innerHTML.trim().length > 0, "pending #/ideas [data-slot=\"ideas.attach\"] must be non-empty");
  pend.run("typeof renderView === 'function' && renderView()");
  await pend.flush();
  const s2 = pend.all('#pg-body [data-slot="ideas.attach"]');
  assert.equal(s2.length, 1, "repainted #/ideas must keep exactly one [data-slot=\"ideas.attach\"]");
  assert.ok(s2[0].innerHTML.trim().length > 0, "repainted #/ideas [data-slot=\"ideas.attach\"] must stay non-empty");
});

test("AC3.2: owner drag-and-drop & clipboard paste upload via POST /api/ideas/attach (deduplicating image.png/empty/blob, zero <input type=file> in #pg-body); client refuses invalid and >2 MiB files without posting", async () => {
  const { p, posts } = loadLive({ hash: "#/ideas/f0101", owner: true });
  await p.flush();
  assert.ok(!p.box.location.hash.includes(SECRET), "owner token must be stripped from location.hash synchronously");
  assert.ok(
    !/<input[^>]*type=["']?file/i.test(p.elOf("#pg-body").innerHTML),
    "f0563 compatibility: zero <input type=\"file\"> elements may appear inside #pg-body"
  );

  const slot = p.elOf('[data-slot="ideas.attach"]');
  assert.ok(slot && slot.innerHTML.trim().length > 0, "#/ideas must render non-empty [data-slot=\"ideas.attach\"]");
  const drop = p.elOf("[data-attach-drop]");
  assert.ok(drop && drop.getAttribute("data-attach-drop") === "f0101", "owner mode must render [data-attach-drop=\"f0101\"]");

  // dragover on live drop zone overrides index.html's dropEffect="none" to "copy"
  const dt = { types: ["Files"], dropEffect: "" };
  const ev = p.fire("dragover", drop, { dataTransfer: dt });
  assert.equal(ev.defaultPrevented, true, "dragover over [data-attach-drop] must preventDefault");
  assert.equal(dt.dropEffect, "copy", "dragover over [data-attach-drop] must set dropEffect='copy'");

  // Client refuses PDF, SVG, HEIC, TIFF, BMP, AVIF, Office binary, and >2 MiB without calling POST
  for (const [badName, badType, badSize] of [
    ["spec.pdf", "application/pdf", 100],
    ["icon.svg", "image/svg+xml", 100],
    ["photo.heic", "image/heic", 100],
    ["scan.tiff", "image/tiff", 100],
    ["bitmap.bmp", "image/bmp", 100],
    ["pic.avif", "image/avif", 100],
    ["memo.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", 100],
    ["huge.png", "image/png", 2 * 1024 * 1024 + 1],
  ]) {
    p.fire("drop", drop, { dataTransfer: { files: [{ name: badName, type: badType, size: badSize, _b64: SAMPLE_PNG_B64 }] } });
    await p.flush();
    const msg = H.textOf(H.parse(p.elOf('[data-slot="ideas.attach"]').innerHTML));
    if (badSize > 2 * 1024 * 1024) {
      assert.ok(/2\s*M[i]?B/i.test(msg), `${badName}: refusal must mention 2 MiB limit, got: ${msg}`);
    } else {
      assert.ok(
        msg.includes("PNG") && msg.includes("zn import"),
        `${badName}: refusal must name accepted types and zn import, got: ${msg}`
      );
    }
  }
  assert.equal(posts.length, 0, "refused files must never call POST /api/ideas/attach");

  // Drop valid PNG -> POST /api/ideas/attach with X-Zn-Token
  p.fire("drop", drop, {
    dataTransfer: {
      files: [{ name: "wireframe.png", type: "image/png", size: 68, _b64: SAMPLE_PNG_B64 }],
    },
  });
  await p.flush();
  assert.equal(posts.length, 1, "valid PNG drop must POST /api/ideas/attach");
  assert.equal(posts[0].headers["X-Zn-Token"], SECRET, "POST /api/ideas/attach must carry X-Zn-Token");

  // Clipboard paste of browser-default "image.png" twice on an idea that already has pasted-image-1.png
  // -> must synthesize pasted-image-2.png and pasted-image-3.png without colliding on image.png or pasted-image-1.png
  const postedName = (post) => {
    if (typeof post.body === "string") {
      try {
        return JSON.parse(post.body).name || "";
      } catch {
        return "";
      }
    }
    return "";
  };
  p.fire("paste", drop, {
    clipboardData: {
      files: [{ name: "image.png", type: "image/png", size: 68, _b64: SAMPLE_PNG_B64 }],
    },
  });
  await p.flush();
  assert.equal(posts.length, 2, "first clipboard paste of image.png must POST /api/ideas/attach");
  assert.equal(posts[1].headers["X-Zn-Token"], SECRET, "pasted upload must carry X-Zn-Token");
  const n1 = postedName(posts[1]);
  assert.equal(n1, "pasted-image-2.png", `first paste on idea with pasted-image-1.png must pick pasted-image-2.png, got ${n1}`);

  p.fire("paste", drop, {
    clipboardData: {
      files: [{ name: "image.png", type: "image/png", size: 68, _b64: SAMPLE_PNG_B64 }],
    },
  });
  await p.flush();
  assert.equal(posts.length, 3, "second consecutive clipboard paste of image.png must POST /api/ideas/attach");
  const n2 = postedName(posts[2]);
  assert.equal(n2, "pasted-image-3.png", `second consecutive paste must pick pasted-image-3.png, got ${n2}`);

  assert.deepEqual(Array.from(p.registry.errors), [], "no console errors during upload flows");
});

test("AC3.3: inline image, lazy R.md Markdown (XSS-escaped), and sandboxed HTML iframe previews across Ideas, Designs/Tickets, and Approvals", async () => {
  for (const route of ["#/ideas/f0101", "#/ticket/f0101", "#/approvals/f0101"]) {
    const { p } = loadLive({ hash: route, owner: false });
    await p.flush();
    await p.flush();
    const viewHtml = p.elOf("#view").innerHTML;
    assert.ok(
      viewHtml.includes('/api/attachment/f0101/sketch.png') && p.all('#view img[src="/api/attachment/f0101/sketch.png"]').length >= 1,
      `${route}: must render attached PNG inline via /api/attachment/f0101/sketch.png`
    );
    const mdCards = p.all('#view [data-att="notes.md"]');
    assert.ok(mdCards.length >= 1, `${route}: must render attached notes.md card`);
    const mdHtml = mdCards[0].innerHTML;
    assert.ok(mdHtml.includes("<strong>bold</strong>"), `${route}: attached Markdown must render formatted text via R.md`);
    assert.ok(!mdHtml.includes("<b>escaped html</b>") && mdHtml.includes("&lt;b&gt;escaped html&lt;/b&gt;"), `${route}: raw HTML in Markdown must be escaped`);

    const frames = p.all('#view iframe[src="/api/attachment/f0101/mockup.html"]');
    assert.ok(frames.length >= 1, `${route}: must preview HTML mockup via sandboxed iframe pointing to /api/attachment/f0101/mockup.html`);
    assert.equal(frames[0].getAttribute("sandbox"), "", `${route}: HTML mockup iframe must set empty sandbox="" (no scripts, no same-origin)`);
    assert.equal(frames[0].getAttribute("referrerpolicy"), "no-referrer", `${route}: HTML mockup iframe must set referrerpolicy="no-referrer"`);
    assert.equal(p.all("#view script").length, 0, `${route}: no <script> may be injected into #view`);
    assert.equal(interactiveNesting(viewHtml).length, 0, `${route}: zero nested <a>/<button>`);

    // Non-goal 2: zero delete or replace controls
    assert.equal(p.all('[data-owner-act*="delete"], [data-owner-act*="remove"], [data-owner-act*="replace"]').length, 0, `${route}: zero delete/replace controls`);
    // Read-only mode: zero upload/drop owner controls
    assert.equal(p.all("[data-attach-drop]").length, 0, `${route}: read-only mode must render zero upload drop zones`);
  }
});

test("AC3.4: HTTP 409 keeps owner session active; HTTP 401 downgrades to read-only removing upload controls", async () => {
  // 409 duplicate keeps session
  const r409 = loadLive({
    hash: "#/ideas/f0101",
    owner: true,
    attachReply: { status: 409, body: { error: "attachment sketch.png already exists" } },
  });
  await r409.p.flush();
  r409.p.fire("drop", r409.p.elOf("[data-attach-drop]"), {
    dataTransfer: { files: [{ name: "sketch.png", type: "image/png", size: 68, _b64: SAMPLE_PNG_B64 }] },
  });
  await r409.p.flush();
  assert.ok(r409.p.all("[data-attach-drop]").length === 1, "409 must keep owner upload zone active");
  assert.ok(
    H.textOf(H.parse(r409.p.elOf('[data-slot="ideas.attach"]').innerHTML)).includes("already exists"),
    "409 must surface conflict error text"
  );

  // 401 clears token and removes upload controls
  const r401 = loadLive({
    hash: "#/ideas/f0101",
    owner: true,
    attachReply: { status: 401, body: { error: "run ./zn app --owner" } },
  });
  await r401.p.flush();
  r401.p.fire("drop", r401.p.elOf("[data-attach-drop]"), {
    dataTransfer: { files: [{ name: "newpic.png", type: "image/png", size: 68, _b64: SAMPLE_PNG_B64 }] },
  });
  await r401.p.flush();
  assert.equal(r401.p.all("[data-attach-drop]").length, 0, "401 must remove owner upload drop zone");
  assert.equal(r401.p.all('[data-owner-act]').length, 0, "401 must render zero data-owner-act buttons");
});

test("AC3.5: WCAG 2.1 AA contrast, zero purple, zero storage/cookie identifiers, and UI regressions pass", () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must contain zero localStorage/sessionStorage/cookie identifiers");

  // Parse CSS tokens from index.html
  const tokens = {};
  for (const [th, re] of [["light", /:root\{([^}]*)\}/], ["dark", /\[data-theme="dark"\]\{([^}]*)\}/]]) {
    tokens[th] = {};
    const m = re.exec(page);
    assert.ok(m, `index.html missing ${th} token block`);
    for (const t of m[1].matchAll(/(--[a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\b/g)) {
      tokens[th][t[1]] = t[2].toLowerCase();
    }
  }
  const { p } = loadLive({ hash: "#/ideas/f0101", owner: true });
  const rules = Array.from(p.json("LiveApp.OWNER_RULES || []") || []);
  const rawCss = String(p.json("LiveApp.OWNER_CSS || ''") || "");
  const css = rawCss.replace(/\/\*[\s\S]*?\*\//g, "");
  assert.ok(rules.some((r) => String(r.sel || "").includes(".att-")), "LiveApp.OWNER_RULES must include .att-* rules");
  assert.ok(css.includes(".att-"), "LiveApp.OWNER_CSS must style .att-* attachment elements");
  assert.ok(
    !/\b(?:purple|rebeccapurple|blueviolet|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i.test(css),
    "OWNER_CSS must name zero purple"
  );
  // Check 3/4/6/8-digit #hex, rgb/rgba, and hsl/hsla for purple
  for (const m of css.matchAll(/#([0-9a-fA-F]{3,8})\b/g)) {
    const raw = m[1];
    let hex = raw;
    if (raw.length === 3 || raw.length === 4) hex = raw[0] + raw[0] + raw[1] + raw[1] + raw[2] + raw[2];
    else if (raw.length === 8) hex = raw.slice(0, 6);
    if (hex.length !== 6) continue;
    const [h, s] = rgbToHsl(parseInt(hex.slice(0, 2), 16), parseInt(hex.slice(2, 4), 16), parseInt(hex.slice(4, 6), 16));
    assert.ok(!isPurpleHsl(h, s), `OWNER_CSS hex #${raw} is purple`);
  }
  for (const m of css.matchAll(/\brgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)/gi)) {
    const [h, s] = rgbToHsl(Number(m[1]), Number(m[2]), Number(m[3]));
    assert.ok(!isPurpleHsl(h, s), `OWNER_CSS ${m[0]} is purple`);
  }
  for (const m of css.matchAll(/\bhsla?\(\s*(-?\d+(?:\.\d+)?)\s*,\s*(\d+(?:\.\d+)?)%/gi)) {
    assert.ok(!isPurpleHsl(Number(m[1]), Number(m[2])), `OWNER_CSS ${m[0]} is purple`);
  }
  // Every .att-* selector in OWNER_CSS declaring color or border* must be represented in OWNER_RULES
  const ruleSels = new Set(rules.map((r) => String(r.sel || "").trim()));
  for (const m of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const decls = m[2];
    if (!/(?:^|;)\s*(?:color|border(?:-[a-z]+)*)\s*:/i.test(decls)) continue;
    for (const sel of m[1].split(",").map((s) => s.trim())) {
      if (sel.includes(".att-")) {
        assert.ok(ruleSels.has(sel), `OWNER_CSS rule ${sel} sets color/border without an entry in LiveApp.OWNER_RULES`);
      }
    }
  }
  for (const r of rules) {
    if (!String(r.sel || "").includes(".att-")) continue;
    for (const th of ["light", "dark"]) {
      const fg = tokens[th][r.fg];
      const bg = tokens[th][r.bg];
      assert.ok(fg && bg, `${r.sel} (${th}) must reference valid theme tokens (${r.fg}, ${r.bg})`);
      const min = r.kind === "text" ? 4.5 : 3.0;
      assert.ok(cr(fg, bg) >= min, `${r.sel} (${th}) contrast ${cr(fg, bg).toFixed(2)} < ${min}`);
    }
  }

  // Existing tooling and promoted UI regression suites
  for (const script of [
    path.join(testsDir, "tooling", "app-live.node.js"),
    path.join(testsDir, "tooling", "app-md.node.js"),
    path.join(testsDir, "tooling", "app-links.node.js"),
    path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js"),
  ]) {
    if (fs.existsSync(script)) {
      execFileSync(process.execPath, [script, appDir], { stdio: "pipe" });
    }
  }
  const f0580Dir = path.join(testsDir, "acceptance", "f0580");
  if (fs.existsSync(f0580Dir)) {
    execFileSync(
      process.execPath,
      [
        "--test",
        path.join(f0580Dir, "surfaces.test.mjs"),
        path.join(f0580Dir, "views.test.mjs"),
        path.join(f0580Dir, "colours.test.mjs"),
      ],
      { env: Object.assign({}, process.env, { ZN_APP_DIR: appDir, ZN_REPO_ROOT: repoRoot }), stdio: "pipe" }
    );
  }
  for (const promoted of [
    path.join(testsDir, "acceptance", "f0482", "app-owner-ui.test.mjs"),
    path.join(testsDir, "acceptance", "f0563", "app-ideas-workspace.test.mjs"),
  ]) {
    if (fs.existsSync(promoted)) {
      execFileSync(process.execPath, ["--test", promoted], {
        env: Object.assign({}, process.env, { ZN_APP_DIR: appDir, ZN_REPO_ROOT: repoRoot }),
        stdio: "pipe",
      });
    }
  }
});
