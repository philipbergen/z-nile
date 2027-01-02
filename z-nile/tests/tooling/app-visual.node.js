"use strict";
// f0864: zero-npm-dep headless browser visual verification helper for z-nile/app/.
// Usage: node z-nile/tests/tooling/app-visual.node.js <app-dir> [--hash <#/route>] [--viewport <WxH>]
//        [--click <selector>]... [--hover <selector>]... [--screenshot <path>] [--out <dir>]
//        [--wait-ms <ms>] [--timeout-ms <ms>] [--help]
// Exit codes: 0 = ok, 1 = visual/console/browser failure, 2 = usage or refused screenshot path.
const fs = require("fs");
const http = require("http");
const path = require("path");
const { spawn } = require("child_process");

const USAGE =
  "Usage: node z-nile/tests/tooling/app-visual.node.js <app-dir> [--hash <#/route>] [--viewport <WxH>] " +
  "[--click <selector>]... [--hover <selector>]... [--screenshot <path>] [--out <dir>] [--wait-ms <ms>] [--timeout-ms <ms>] [--help]";

const MACOS_CHROME_PATHS = [
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  "/Applications/Chromium.app/Contents/MacOS/Chromium",
  "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
];

const PATH_CHROME_NAMES = ["chromium", "chromium-browser", "google-chrome", "google-chrome-stable"];

function parseArgs(argv) {
  const args = Array.isArray(argv) ? argv : [];
  const opts = {
    appDir: null,
    hash: "#/plan",
    width: 1440,
    height: 900,
    clicks: [],
    hovers: [],
    screenshot: null,
    outDir: null,
    waitMs: 600,
    timeoutMs: 15000,
    help: false,
  };
  for (let i = 0; i < args.length; i++) {
    const a = args[i];
    if (a === "--help" || a === "-h") {
      opts.help = true;
      return opts;
    }
    if (a === "--hash") {
      if (i + 1 >= args.length) return { error: "missing value for --hash" };
      opts.hash = args[++i];
    } else if (a === "--viewport") {
      if (i + 1 >= args.length) return { error: "missing value for --viewport" };
      const raw = args[++i];
      const m = /^(\d+)x(\d+)$/.exec(raw);
      if (!m) return { error: "invalid --viewport (expected WxH): " + raw };
      const w = Number(m[1]), h = Number(m[2]);
      if (!(w > 0 && h > 0)) return { error: "viewport dimensions must be positive: " + raw };
      opts.width = w;
      opts.height = h;
    } else if (a === "--click") {
      if (i + 1 >= args.length) return { error: "missing value for --click" };
      opts.clicks.push(args[++i]);
    } else if (a === "--hover") {
      if (i + 1 >= args.length) return { error: "missing value for --hover" };
      opts.hovers.push(args[++i]);
    } else if (a === "--screenshot") {
      if (i + 1 >= args.length) return { error: "missing value for --screenshot" };
      opts.screenshot = args[++i];
    } else if (a === "--out") {
      if (i + 1 >= args.length) return { error: "missing value for --out" };
      opts.outDir = args[++i];
    } else if (a === "--wait-ms") {
      if (i + 1 >= args.length) return { error: "missing value for --wait-ms" };
      const raw = args[++i];
      if (!/^\d+$/.test(raw)) return { error: "invalid --wait-ms: " + raw };
      opts.waitMs = Number(raw);
    } else if (a === "--timeout-ms") {
      if (i + 1 >= args.length) return { error: "missing value for --timeout-ms" };
      const raw = args[++i];
      if (!/^\d+$/.test(raw) || Number(raw) <= 0) return { error: "invalid --timeout-ms: " + raw };
      opts.timeoutMs = Number(raw);
    } else if (a.startsWith("-")) {
      return { error: "unknown flag: " + a };
    } else if (opts.appDir === null) {
      opts.appDir = a;
    } else {
      return { error: "unexpected positional argument: " + a };
    }
  }
  if (!opts.appDir) return { error: "missing <app-dir>" };
  return opts;
}

function checkPlainDir(dirPath, label) {
  let st;
  try {
    st = fs.lstatSync(dirPath);
  } catch (err) {
    if (err && err.code === "ENOENT") return { exists: false };
    return { error: "cannot lstat " + label + ": " + err.message };
  }
  if (st.isSymbolicLink()) return { error: label + " must not be a symlink: " + dirPath };
  if (!st.isDirectory()) return { error: label + " must be a directory: " + dirPath };
  return { exists: true };
}

function validateScreenshotPath(targetPath, repoRoot) {
  if (typeof targetPath !== "string" || !targetPath.trim()) {
    return { ok: false, error: "empty screenshot path" };
  }
  const rootRaw = path.resolve(repoRoot || findRepoRoot(process.cwd()));
  let realRoot;
  try {
    realRoot = fs.realpathSync(rootRaw);
  } catch (err) {
    return { ok: false, error: "cannot resolve repo root: " + err.message };
  }
  const cacheDir = path.join(realRoot, ".cache");
  const cacheCheck = checkPlainDir(cacheDir, ".cache");
  if (cacheCheck.error) return { ok: false, error: cacheCheck.error };
  const allowedDir = path.join(cacheDir, ".tmp");
  const tmpCheck = checkPlainDir(allowedDir, ".cache/.tmp");
  if (tmpCheck.error) return { ok: false, error: tmpCheck.error };
  if (!tmpCheck.exists) {
    try {
      fs.mkdirSync(allowedDir, { recursive: true });
    } catch (err) {
      return { ok: false, error: "cannot prepare .cache/.tmp: " + err.message };
    }
    const postCheck = checkPlainDir(allowedDir, ".cache/.tmp");
    if (postCheck.error) return { ok: false, error: postCheck.error };
  }
  const realAllowed = fs.realpathSync(allowedDir);

  let abs = path.resolve(targetPath);
  const rawPrefix = rootRaw.endsWith(path.sep) ? rootRaw : rootRaw + path.sep;
  if (rootRaw !== realRoot && abs.startsWith(rawPrefix)) {
    abs = path.join(realRoot, abs.slice(rawPrefix.length));
  }
  const rel = path.relative(realAllowed, abs);
  if (!rel || rel === "." || rel.startsWith("..") || path.isAbsolute(rel)) {
    return { ok: false, error: "screenshot path must stay inside " + realAllowed + " (got " + abs + ")" };
  }

  const segs = rel.split(path.sep);
  let cur = realAllowed;
  for (let i = 0; i < segs.length; i++) {
    cur = path.join(cur, segs[i]);
    let st;
    try {
      st = fs.lstatSync(cur);
    } catch (err) {
      if (err && err.code === "ENOENT") break;
      return { ok: false, error: "cannot lstat screenshot path segment " + cur + ": " + err.message };
    }
    if (st.isSymbolicLink()) {
      return { ok: false, error: "screenshot path segment is a symlink: " + cur };
    }
    if (i < segs.length - 1) {
      if (!st.isDirectory()) {
        return { ok: false, error: "screenshot parent is not a directory: " + cur };
      }
    } else if (st.isDirectory()) {
      return { ok: false, error: "screenshot path is an existing directory: " + cur };
    }
  }
  return { ok: true, absPath: path.join(realAllowed, rel) };
}

function writeScreenshotAtomic(screenshotAbs, buf, repoRoot) {
  const recheck = validateScreenshotPath(screenshotAbs, repoRoot);
  if (!recheck.ok) throw new Error(recheck.error);
  const target = recheck.absPath;
  const dir = path.dirname(target);
  fs.mkdirSync(dir, { recursive: true });
  const tmpName = ".app-visual-" + process.pid + "-" + Date.now() + "-" + Math.random().toString(16).slice(2) + ".tmp";
  const tmpPath = path.join(dir, tmpName);
  const flags =
    fs.constants.O_WRONLY |
    fs.constants.O_CREAT |
    fs.constants.O_EXCL |
    (fs.constants.O_NOFOLLOW || 0);
  let fd;
  try {
    fd = fs.openSync(tmpPath, flags, 0o600);
    fs.writeFileSync(fd, buf);
    fs.closeSync(fd);
    fd = undefined;
    fs.renameSync(tmpPath, target);
  } catch (err) {
    if (fd !== undefined) {
      try { fs.closeSync(fd); } catch (_) {}
    }
    try { fs.unlinkSync(tmpPath); } catch (_) {}
    throw err;
  }
}

function checkInteractionResult(kind, selector, evalRes) {
  if (evalRes && evalRes.exceptionDetails) {
    const detail = (evalRes.exceptionDetails.exception && evalRes.exceptionDetails.exception.description) ||
      evalRes.exceptionDetails.text || "exception";
    return "FAIL interaction: --" + kind + " selector threw (" + detail + "): " + selector;
  }
  if (!(evalRes && evalRes.result && evalRes.result.value === true)) {
    return "FAIL interaction: --" + kind + " selector did not match: " + selector;
  }
  return null;
}

function findBrowser(env, existsFn) {
  const e = env || process.env;
  const exists = existsFn || (p => {
    try {
      return fs.statSync(p).isFile();
    } catch (_) {
      return false;
    }
  });
  if (e.ZN_CHROME_BIN && String(e.ZN_CHROME_BIN).trim() !== "") {
    const bin = String(e.ZN_CHROME_BIN).trim();
    if (exists(bin)) return { bin };
    return { error: "ZN_CHROME_BIN not found: " + bin };
  }
  for (const p of MACOS_CHROME_PATHS) {
    if (exists(p)) return { bin: p };
  }
  const pathDirs = String(e.PATH || "").split(path.delimiter).filter(Boolean);
  for (const name of PATH_CHROME_NAMES) {
    for (const dir of pathDirs) {
      const candidate = path.join(dir, name);
      if (exists(candidate)) return { bin: candidate };
    }
  }
  return { error: "no headless Chrome/Chromium binary found (install Chrome/Chromium or set ZN_CHROME_BIN)" };
}

function parseOverlayEndpoints(d) {
  if (typeof d !== "string" || !d.trim()) return null;
  const re = /([ML])\s*([-+]?(?:\d+\.?\d*|\.\d+))[\s,]+([-+]?(?:\d+\.?\d*|\.\d+))/gi;
  const pts = [];
  let lastIndex = 0;
  let m;
  while ((m = re.exec(d)) !== null) {
    if (d.slice(lastIndex, m.index).trim() !== "") return null;
    const cmd = m[1].toUpperCase();
    if (pts.length === 0 && cmd !== "M") return null;
    const x = Number(m[2]), y = Number(m[3]);
    if (!Number.isFinite(x) || !Number.isFinite(y)) return null;
    pts.push({ x, y });
    lastIndex = re.lastIndex;
  }
  if (d.slice(lastIndex).trim() !== "" || pts.length < 2) return null;
  return { start: pts[0], end: pts[pts.length - 1] };
}

function evaluateSnapshot(snap) {
  const fails = [];
  const seen = new Set();
  const push = line => {
    if (!seen.has(line)) {
      seen.add(line);
      fails.push(line);
    }
  };
  if (!snap || typeof snap !== "object") {
    push("FAIL snapshot: empty snapshot");
    return fails;
  }

  for (const msg of snap.consoleErrors || []) push("FAIL console-error: " + msg);
  for (const msg of snap.httpErrors || []) push("FAIL console-error: " + msg);

  const vp = snap.viewport || { width: 0, height: 0 };
  const doc = snap.doc || { scrollWidth: 0, scrollHeight: 0 };
  if (vp.width > 0 && doc.scrollWidth > vp.width + 1) {
    push("FAIL viewport-occlusion: horizontal overflow scrollWidth=" + doc.scrollWidth + " > innerWidth=" + vp.width);
  }
  if (snap.planVisible !== false) {
    for (const [label, rect] of [[".gv-river", snap.river], [".gp-grid", snap.grid]]) {
      if (rect && rect.width > 0 && rect.height > 0 && vp.width > 0) {
        if (rect.left < -2 || rect.right > vp.width + 2) {
          push(
            "FAIL viewport-occlusion: " + label + " horizontal bounds [" +
            Math.round(rect.left) + ", " + Math.round(rect.right) + "] exceed viewport [0, " + vp.width + "]"
          );
        }
      }
    }

    if (snap.river && snap.river.height < 240) {
      push("FAIL river-height: .gv-river height " + Math.round(snap.river.height) + "px < 240px");
    }

    const sp = snap.sidepane;
    if (
      sp && sp.open && sp.rect && snap.grid &&
      sp.rect.width > 0 && sp.rect.height > 0 &&
      snap.grid.width > 0 && snap.grid.height > 0
    ) {
      const sr = sp.rect, gr = snap.grid;
      if (sr.left < gr.right - 1 && sr.right > gr.left + 1 && sr.top < gr.bottom - 1 && sr.bottom > gr.top + 1) {
        push("FAIL sidepane-overlap: fixed .gv-sidepane overlaps .gp-grid");
      }
    }

    const tol = 6;
    const inRect = (pt, r) =>
      pt.x >= r.left - tol && pt.x <= r.right + tol && pt.y >= r.top - tol && pt.y <= r.bottom + tol;

    for (const p of snap.overlayPaths || []) {
      const actId = p.actId || "?";
      const trib = p.trib || "?";
      const pts = parseOverlayEndpoints(p.d);
      if (!pts) {
        push("FAIL overlay-dangling: path for " + actId + " has unparseable d");
        continue;
      }
      const tr = p.targetRect;
      const rv = snap.river;
      const offScreen =
        !tr ||
        (rv && (tr.bottom <= rv.top || tr.top >= rv.bottom || tr.right <= rv.left || tr.left >= rv.right));
      if (offScreen) {
        push("FAIL overlay-dangling: path for " + actId + " targets off-screen or missing tributary " + trib);
        continue;
      }
      if (!inRect(pts.end, tr)) {
        push("FAIL overlay-dangling: path for " + actId + " end lies outside target " + trib + " rect");
      }
      if (p.sourceRect && !inRect(pts.start, p.sourceRect)) {
        push("FAIL overlay-dangling: path for " + actId + " start lies outside source card " + actId + " rect");
      }
    }
  }

  return fails;
}

function findRepoRoot(startDir) {
  let cur = path.resolve(startDir || process.cwd());
  while (true) {
    if (fs.existsSync(path.join(cur, "AGENTS.md"))) return cur;
    const parent = path.dirname(cur);
    if (parent === cur) return path.resolve(startDir || process.cwd());
    cur = parent;
  }
}

function buildStubApiPayloads() {
  const nowS = Math.floor(Date.parse("2026-12-30T12:00:00Z") / 1000);
  const units = [
    { id: "c0010", kind: "ticket", title: "Done sample", project: "z-nile", state: "done", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy", since: nowS - 86400 },
    { id: "f0020", kind: "ticket", title: "Active sample", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: ["c0010"], risk: "normal", since: nowS - 3600 },
    { id: "f0030", kind: "ticket", title: "Backlog sample", project: "z-nile", state: "backlog", tributary: "engine", themes: ["engine"], raft: "", members: [], depends_on: [], risk: "normal", since: nowS - 7200 },
  ];
  return {
    "/api/state": { seq: 1, now: nowS, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: nowS - 5, commit: "abc1234", sig: "s1", withdrawn_cut: 0, dropped: 0, units } },
    "/api/themes": {
      state: "ok",
      facts: {
        version: 1, at: nowS - 5, live: true, approvalsScope: "", commit: "abc1234", dropped: 0,
        themes: [
          { id: "ui", project: "z-nile", title: "UI", purpose: "Web UI", counts: {}, workers: [], units: [] },
          { id: "engine", project: "z-nile", title: "Engine", purpose: "Tooling engine", counts: {}, workers: [], units: [] },
        ],
      },
    },
    "/api/approvals": {
      state: "ok",
      facts: { version: 2, at: nowS - 5, run: "r1", scope: "", themes: [] },
    },
    "/api/queue": {
      state: "ok",
      facts: { version: 1, at: nowS - 5, items: [], queue: [] },
    },
  };
}

function createStubServer(appDir) {
  const absApp = path.resolve(appDir);
  const payloads = buildStubApiPayloads();
  const httpErrors = [];
  const mime = {
    ".html": "text/html; charset=utf-8",
    ".js": "application/javascript; charset=utf-8",
    ".css": "text/css; charset=utf-8",
    ".svg": "image/svg+xml",
    ".json": "application/json; charset=utf-8",
  };
  const server = http.createServer((req, res) => {
    const urlPath = (req.url || "/").split("?")[0];
    if (urlPath === "/favicon.ico") {
      res.writeHead(204);
      res.end();
      return;
    }
    if (urlPath === "/api/events") {
      res.writeHead(200, {
        "Content-Type": "text/event-stream",
        "Cache-Control": "no-cache",
        Connection: "keep-alive",
      });
      res.write("retry: 60000\n\n");
      return;
    }
    if (Object.prototype.hasOwnProperty.call(payloads, urlPath)) {
      res.writeHead(200, { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" });
      res.end(JSON.stringify(payloads[urlPath]));
      return;
    }
    const rel = urlPath === "/" ? "index.html" : urlPath.replace(/^\/+/, "");
    const candidate = path.resolve(absApp, rel);
    const appPrefix = absApp.endsWith(path.sep) ? absApp : absApp + path.sep;
    if ((candidate === absApp || candidate.startsWith(appPrefix)) && fs.existsSync(candidate) && fs.statSync(candidate).isFile()) {
      const ext = path.extname(candidate).toLowerCase();
      res.writeHead(200, { "Content-Type": mime[ext] || "application/octet-stream", "Cache-Control": "no-store" });
      res.end(fs.readFileSync(candidate));
      return;
    }
    httpErrors.push("404 " + urlPath);
    res.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" });
    res.end("not found");
  });

  return new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolve({
        server,
        port: addr.port,
        httpErrors,
        close: () =>
          new Promise(done => {
            if (typeof server.closeAllConnections === "function") server.closeAllConnections();
            server.close(() => done());
          }),
      });
    });
  });
}

function sleep(ms) {
  return new Promise(r => setTimeout(r, ms));
}

function waitForDevToolsPort(proc, timeoutMs) {
  return new Promise((resolve, reject) => {
    let buf = "";
    const timer = setTimeout(() => {
      cleanup();
      reject(new Error("timed out waiting for headless Chrome DevTools port; stderr: " + buf.trim()));
    }, timeoutMs);
    const onData = chunk => {
      buf += chunk.toString("utf8");
      const m = /DevTools listening on (ws:\/\/127\.0\.0\.1:(\d+)\/[^\s]+)/.exec(buf);
      if (m) {
        cleanup();
        resolve({ wsUrl: m[1], debugPort: Number(m[2]) });
      }
    };
    const onExit = (code, sig) => {
      cleanup();
      reject(new Error("headless Chrome exited before DevTools ready (code=" + code + ", sig=" + sig + "): " + buf.trim()));
    };
    const cleanup = () => {
      clearTimeout(timer);
      proc.stderr.off("data", onData);
      proc.off("exit", onExit);
    };
    proc.stderr.on("data", onData);
    proc.once("exit", onExit);
  });
}

async function resolvePageWsUrl(debugPort) {
  const listResp = await fetch("http://127.0.0.1:" + debugPort + "/json/list");
  if (!listResp.ok) throw new Error("CDP /json/list HTTP " + listResp.status);
  const targets = await listResp.json();
  const page = targets.find(t => t.type === "page" && t.webSocketDebuggerUrl);
  if (page) return page.webSocketDebuggerUrl;
  const newResp = await fetch("http://127.0.0.1:" + debugPort + "/json/new?about:blank", { method: "PUT" });
  if (!newResp.ok) throw new Error("CDP /json/new HTTP " + newResp.status);
  const created = await newResp.json();
  if (!created.webSocketDebuggerUrl) throw new Error("CDP /json/new missing webSocketDebuggerUrl");
  return created.webSocketDebuggerUrl;
}

function createCdpClient(wsUrl, timeoutMs) {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(wsUrl);
    let nextId = 1;
    const pending = new Map();
    const listeners = new Map();
    const openTimer = setTimeout(() => {
      try { ws.close(); } catch (_) {}
      reject(new Error("timed out connecting to CDP WebSocket"));
    }, timeoutMs);

    ws.addEventListener("open", () => {
      clearTimeout(openTimer);
      resolve({
        send(method, params) {
          const id = nextId++;
          return new Promise((res, rej) => {
            const t = setTimeout(() => {
              pending.delete(id);
              rej(new Error("CDP timeout on " + method));
            }, timeoutMs);
            pending.set(id, { res, rej, t });
            ws.send(JSON.stringify({ id, method, params: params || {} }));
          });
        },
        on(event, fn) {
          if (!listeners.has(event)) listeners.set(event, []);
          listeners.get(event).push(fn);
        },
        close() {
          for (const { rej, t } of pending.values()) {
            clearTimeout(t);
            rej(new Error("CDP closed"));
          }
          pending.clear();
          try { ws.close(); } catch (_) {}
        },
      });
    });

    ws.addEventListener("error", err => {
      clearTimeout(openTimer);
      reject(new Error("CDP WebSocket error: " + (err && err.message ? err.message : "unknown")));
    });

    ws.addEventListener("message", ev => {
      let msg;
      try {
        msg = JSON.parse(typeof ev.data === "string" ? ev.data : String(ev.data));
      } catch (_) {
        return;
      }
      if (msg.id && pending.has(msg.id)) {
        const entry = pending.get(msg.id);
        pending.delete(msg.id);
        clearTimeout(entry.t);
        if (msg.error) entry.rej(new Error(msg.error.message || JSON.stringify(msg.error)));
        else entry.res(msg.result);
      } else if (msg.method && listeners.has(msg.method)) {
        for (const fn of listeners.get(msg.method)) fn(msg.params || {});
      }
    });
  });
}

async function stopChrome(proc) {
  if (!proc || proc.exitCode !== null || proc.killed) return;
  await new Promise(resolve => {
    let settled = false;
    const done = () => {
      if (settled) return;
      settled = true;
      clearTimeout(killTimer);
      resolve();
    };
    proc.once("exit", done);
    const killTimer = setTimeout(() => {
      try { proc.kill("SIGKILL"); } catch (_) {}
      setTimeout(done, 300);
    }, 2000);
    try { proc.kill("SIGTERM"); } catch (_) { done(); }
  });
}

const SNAPSHOT_EXPR = `(() => {
  const rectOf = el => {
    if (!el || typeof el.getBoundingClientRect !== "function") return null;
    const r = el.getBoundingClientRect();
    return { left: r.left, top: r.top, right: r.right, bottom: r.bottom, width: r.width, height: r.height };
  };
  const planPanelEl = document.querySelector('[data-shell-panel="plan"]');
  const planVisible = !planPanelEl || (!planPanelEl.hidden && getComputedStyle(planPanelEl).display !== "none");
  const riverEl = document.querySelector(".gv-river");
  const gridEl = document.querySelector(".gp-grid");
  const spEl = document.querySelector(".gv-sidepane");
  const spOpen = !!(spEl && spEl.getAttribute("data-open") === "true" && getComputedStyle(spEl).display !== "none");
  const paths = Array.from(document.querySelectorAll("#gp-overlay-svg path.gp-ov-line")).map(p => {
    const actId = p.getAttribute("data-act-id") || "";
    const trib = p.getAttribute("data-trib") || "";
    const d = p.getAttribute("d") || "";
    const srcEl = actId ? document.querySelector('.gp-act-card[data-act-id="' + CSS.escape(actId) + '"]') : null;
    const tgtEl = trib ? document.querySelector('.gp-trib-card[data-col-trib="' + CSS.escape(trib) + '"]') : null;
    return { d, actId, trib, sourceRect: rectOf(srcEl), targetRect: rectOf(tgtEl) };
  });
  return {
    planVisible,
    viewport: { width: window.innerWidth, height: window.innerHeight },
    doc: {
      scrollWidth: Math.max(document.documentElement.scrollWidth || 0, document.body ? document.body.scrollWidth || 0 : 0),
      scrollHeight: Math.max(document.documentElement.scrollHeight || 0, document.body ? document.body.scrollHeight || 0 : 0),
    },
    river: rectOf(riverEl),
    grid: rectOf(gridEl),
    sidepane: { open: spOpen, rect: spOpen ? rectOf(spEl) : null },
    overlayPaths: paths,
  };
})()`;

async function runVisualCheck(opts) {
  const repoRoot = findRepoRoot(opts.repoRoot || process.cwd());
  const browser = findBrowser(opts.env || process.env);
  if (browser.error) {
    return { ok: false, exitCode: 1, failures: ["FAIL browser: " + browser.error] };
  }

  let screenshotAbs = null;
  if (opts.screenshot || opts.outDir) {
    const target = opts.screenshot
      ? opts.screenshot
      : path.join(opts.outDir, "app-visual.png");
    const check = validateScreenshotPath(target, repoRoot);
    if (!check.ok) {
      return { ok: false, exitCode: 2, failures: ["FAIL screenshot-path: " + check.error] };
    }
    screenshotAbs = check.absPath;
  }

  const tmpBase = path.join(repoRoot, ".cache", ".tmp");
  fs.mkdirSync(tmpBase, { recursive: true });
  const profileDir = fs.mkdtempSync(path.join(tmpBase, "app-visual-"));
  const srv = await createStubServer(opts.appDir);
  let chromeProc = null;
  let cdp = null;

  const deadlineMs = opts.timeoutMs || 15000;
  let timedOut = false;
  const masterTimer = setTimeout(() => {
    timedOut = true;
    if (cdp) cdp.close();
    if (chromeProc) {
      try { chromeProc.kill("SIGKILL"); } catch (_) {}
    }
  }, deadlineMs);

  try {
    const chromeArgs = [
      "--headless=new",
      "--no-sandbox",
      "--remote-debugging-port=0",
      "--user-data-dir=" + profileDir,
      "--no-first-run",
      "--no-default-browser-check",
      "--disable-gpu",
      "--disable-background-networking",
      "--disable-sync",
      "--metrics-recording-only",
      "--window-size=" + opts.width + "," + opts.height,
      "about:blank",
    ];
    chromeProc = spawn(browser.bin, chromeArgs, { stdio: ["ignore", "pipe", "pipe"] });
    const { debugPort } = await waitForDevToolsPort(chromeProc, deadlineMs);
    const pageWsUrl = await resolvePageWsUrl(debugPort);
    cdp = await createCdpClient(pageWsUrl, deadlineMs);

    const consoleErrors = [];
    cdp.on("Runtime.consoleAPICalled", params => {
      if (params.type === "error") {
        const text = (params.args || []).map(a => (a.value !== undefined ? String(a.value) : a.description || "")).join(" ").trim();
        consoleErrors.push(text || "console.error");
      }
    });
    cdp.on("Runtime.exceptionThrown", params => {
      const d = params.exceptionDetails || {};
      const msg = (d.exception && d.exception.description) || d.text || "uncaught exception";
      consoleErrors.push(msg);
    });
    cdp.on("Log.entryAdded", params => {
      const e = params.entry || {};
      if (e.level === "error") consoleErrors.push(e.text || "browser log error");
    });

    await cdp.send("Page.enable");
    await cdp.send("Runtime.enable");
    await cdp.send("Log.enable");
    await cdp.send("Emulation.setDeviceMetricsOverride", {
      width: opts.width,
      height: opts.height,
      deviceScaleFactor: 1,
      mobile: false,
    });

    let loadResolved = false;
    const loadPromise = new Promise(resolve => {
      cdp.on("Page.loadEventFired", () => {
        if (!loadResolved) {
          loadResolved = true;
          resolve();
        }
      });
    });

    const hashPart = opts.hash ? (opts.hash.startsWith("#") ? opts.hash : "#" + opts.hash) : "";
    await cdp.send("Page.navigate", { url: "http://127.0.0.1:" + srv.port + "/" + hashPart });
    await Promise.race([loadPromise, sleep(Math.min(5000, deadlineMs))]);
    await sleep(opts.waitMs);

    const interactionErrors = [];
    for (const sel of opts.clicks || []) {
      const clickRes = await cdp.send("Runtime.evaluate", {
        expression: `(() => { const el = document.querySelector(${JSON.stringify(sel)}); if (el) el.click(); return !!el; })()`,
        returnByValue: true,
      });
      const clickFail = checkInteractionResult("click", sel, clickRes);
      if (clickFail) interactionErrors.push(clickFail);
      await sleep(150);
    }
    for (const sel of opts.hovers || []) {
      const hoverRes = await cdp.send("Runtime.evaluate", {
        expression: `(() => { const el = document.querySelector(${JSON.stringify(sel)}); if (el) { el.dispatchEvent(new MouseEvent("mouseenter", { bubbles: true })); el.dispatchEvent(new MouseEvent("mouseover", { bubbles: true })); } return !!el; })()`,
        returnByValue: true,
      });
      const hoverFail = checkInteractionResult("hover", sel, hoverRes);
      if (hoverFail) interactionErrors.push(hoverFail);
      await sleep(150);
    }

    const evalRes = await cdp.send("Runtime.evaluate", { expression: SNAPSHOT_EXPR, returnByValue: true });
    const snap = (evalRes && evalRes.result && evalRes.result.value) || null;
    if (snap) {
      snap.consoleErrors = consoleErrors;
      snap.httpErrors = srv.httpErrors.slice();
    }

    if (screenshotAbs) {
      const shotRes = await cdp.send("Page.captureScreenshot", { format: "png" });
      writeScreenshotAtomic(screenshotAbs, Buffer.from(shotRes.data, "base64"), repoRoot);
    }

    const failures = interactionErrors.concat(evaluateSnapshot(snap));
    return { ok: failures.length === 0, exitCode: failures.length === 0 ? 0 : 1, failures, screenshot: screenshotAbs };
  } catch (err) {
    const msg = timedOut ? "timed out after " + deadlineMs + "ms" : (err && err.message ? err.message : String(err));
    return { ok: false, exitCode: 1, failures: ["FAIL browser: " + msg] };
  } finally {
    clearTimeout(masterTimer);
    if (cdp) cdp.close();
    await stopChrome(chromeProc);
    await srv.close();
    try {
      fs.rmSync(profileDir, { recursive: true, force: true });
    } catch (_) {}
  }
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.help) {
    console.log(USAGE);
    process.exit(0);
  }
  if (opts.error) {
    console.error("usage: " + opts.error + "\n" + USAGE);
    process.exit(2);
  }
  const repoRoot = findRepoRoot(process.cwd());
  if (opts.screenshot || opts.outDir) {
    const target = opts.screenshot ? opts.screenshot : path.join(opts.outDir, "app-visual.png");
    const check = validateScreenshotPath(target, repoRoot);
    if (!check.ok) {
      console.error("FAIL screenshot-path: " + check.error);
      process.exit(2);
    }
  }
  const res = await runVisualCheck(opts);
  if (res.ok) {
    console.log("ok");
    if (res.screenshot) console.log("screenshot: " + res.screenshot);
    process.exit(0);
  }
  for (const f of res.failures || []) console.error(f);
  process.exit(res.exitCode || 1);
}

module.exports = {
  parseArgs,
  validateScreenshotPath,
  writeScreenshotAtomic,
  checkInteractionResult,
  findBrowser,
  parseOverlayEndpoints,
  evaluateSnapshot,
  createStubServer,
  runVisualCheck,
};

if (require.main === module) {
  main().catch(err => {
    console.error("FAIL browser: " + (err && err.message ? err.message : String(err)));
    process.exit(1);
  });
}
