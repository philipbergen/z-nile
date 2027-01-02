"use strict";
// f0864: unit tests for z-nile/tests/tooling/app-visual.node.js pure helpers and defect evaluators.
// Usage: node z-nile/tests/tooling/app-visual-unit.node.js
const assert = require("assert");
const fs = require("fs");
const path = require("path");
const V = require("./app-visual.node.js");

const REPO_ROOT = path.resolve(__dirname, "..", "..", "..");

function run(name, fn) {
  try {
    fn();
  } catch (err) {
    console.error("FAIL " + name + ": " + (err && err.stack ? err.stack : String(err)));
    process.exitCode = 1;
  }
}

function cleanSnap() {
  return {
    viewport: { width: 1440, height: 900 },
    doc: { scrollWidth: 1440, scrollHeight: 900 },
    consoleErrors: [],
    httpErrors: [],
    river: { left: 260, top: 80, right: 1100, bottom: 700, width: 840, height: 620 },
    grid: { left: 270, top: 90, right: 1090, bottom: 680, width: 820, height: 590 },
    sidepane: { open: true, rect: { left: 1110, top: 56, right: 1440, bottom: 900, width: 330, height: 844 } },
    overlayPaths: [
      {
        d: "M240,180 L382,162 L400,180",
        actId: "act-1",
        trib: "alpha",
        sourceRect: { left: 20, top: 150, right: 242, bottom: 210, width: 222, height: 60 },
        targetRect: { left: 400, top: 180, right: 640, bottom: 320, width: 240, height: 140 },
      },
    ],
  };
}

run("parseArgs: defaults and flags", () => {
  const a = V.parseArgs(["z-nile/app"]);
  assert.strictEqual(a.error, undefined);
  assert.strictEqual(a.appDir, "z-nile/app");
  assert.strictEqual(a.hash, "#/plan");
  assert.strictEqual(a.width, 1440);
  assert.strictEqual(a.height, 900);
  assert.strictEqual(a.waitMs, 600);
  assert.strictEqual(a.timeoutMs, 15000);
  assert.deepStrictEqual(a.clicks, []);
  assert.deepStrictEqual(a.hovers, []);

  const b = V.parseArgs([
    "z-nile/app",
    "--hash", "#/approvals",
    "--viewport", "1280x720",
    "--click", ".btn-a",
    "--click", ".btn-b",
    "--hover", ".gp-act-card",
    "--screenshot", ".cache/.tmp/x.png",
    "--wait-ms", "250",
    "--timeout-ms", "9000",
  ]);
  assert.strictEqual(b.error, undefined);
  assert.strictEqual(b.hash, "#/approvals");
  assert.strictEqual(b.width, 1280);
  assert.strictEqual(b.height, 720);
  assert.deepStrictEqual(b.clicks, [".btn-a", ".btn-b"]);
  assert.deepStrictEqual(b.hovers, [".gp-act-card"]);
  assert.strictEqual(b.screenshot, ".cache/.tmp/x.png");
  assert.strictEqual(b.waitMs, 250);
  assert.strictEqual(b.timeoutMs, 9000);
});

run("parseArgs: rejects missing appDir, unknown flags, bad viewport and numbers", () => {
  assert.ok(V.parseArgs([]).error, "missing appDir");
  assert.ok(V.parseArgs(["z-nile/app", "--bogus"]).error, "unknown flag");
  assert.ok(V.parseArgs(["z-nile/app", "--viewport", "0x900"]).error, "zero width");
  assert.ok(V.parseArgs(["z-nile/app", "--viewport", "1440x0"]).error, "zero height");
  assert.ok(V.parseArgs(["z-nile/app", "--viewport", "abc"]).error, "non-numeric viewport");
  assert.ok(V.parseArgs(["z-nile/app", "--wait-ms", "-5"]).error, "negative wait-ms");
  assert.ok(V.parseArgs(["z-nile/app", "--timeout-ms", "0"]).error, "zero timeout-ms");
  assert.strictEqual(V.parseArgs(["--help"]).help, true);
});

run("validateScreenshotPath: allows .cache/.tmp/ and refuses escapes and symlinks", () => {
  const tmpBase = path.join(REPO_ROOT, ".cache", ".tmp");
  fs.mkdirSync(tmpBase, { recursive: true });
  const dir = fs.mkdtempSync(path.join(tmpBase, "app-visual-unit-"));
  try {
    const okRes = V.validateScreenshotPath(path.join(dir, "shot.png"), REPO_ROOT);
    assert.strictEqual(okRes.ok, true, "expected valid path: " + JSON.stringify(okRes));
    assert.strictEqual(okRes.absPath, path.join(fs.realpathSync(dir), "shot.png"));

    const outsideTmp = V.validateScreenshotPath("/tmp/escape.png", REPO_ROOT);
    assert.strictEqual(outsideTmp.ok, false, "system /tmp must be refused");

    const parentTraversal = V.validateScreenshotPath(path.join(tmpBase, "..", "escape.png"), REPO_ROOT);
    assert.strictEqual(parentTraversal.ok, false, ".. traversal outside .cache/.tmp must be refused");

    const tracked = V.validateScreenshotPath(path.join(REPO_ROOT, "z-nile", "escape.png"), REPO_ROOT);
    assert.strictEqual(tracked.ok, false, "tracked path must be refused");

    const linkDir = path.join(dir, "sym-out");
    fs.symlinkSync(REPO_ROOT, linkDir);
    const symRes = V.validateScreenshotPath(path.join(linkDir, "escape.png"), REPO_ROOT);
    assert.strictEqual(symRes.ok, false, "symlink escaping .cache/.tmp must be refused");

    // Dangling file symlink inside .cache/.tmp must be refused (F1).
    const danglingFile = path.join(dir, "dangling.png");
    fs.symlinkSync("/tmp/app-visual-nonexistent-escape.png", danglingFile);
    const danglingFileRes = V.validateScreenshotPath(danglingFile, REPO_ROOT);
    assert.strictEqual(danglingFileRes.ok, false, "dangling file symlink must be refused");

    // Dangling intermediate directory symlink inside .cache/.tmp must be refused (F1).
    const danglingDir = path.join(dir, "dangling-dir");
    fs.symlinkSync("/tmp/app-visual-nonexistent-dir", danglingDir);
    const danglingDirRes = V.validateScreenshotPath(path.join(danglingDir, "shot.png"), REPO_ROOT);
    assert.strictEqual(danglingDirRes.ok, false, "dangling intermediate directory symlink must be refused");

    // Existing directory at target path must be refused (F1).
    const existingDir = path.join(dir, "already-a-dir");
    fs.mkdirSync(existingDir);
    const dirTargetRes = V.validateScreenshotPath(existingDir, REPO_ROOT);
    assert.strictEqual(dirTargetRes.ok, false, "existing directory target must be refused");

    // Symlinked .cache/.tmp ancestor must be refused (F1).
    const fakeRepo = path.join(dir, "fake-repo");
    fs.mkdirSync(path.join(fakeRepo, ".cache"), { recursive: true });
    fs.symlinkSync("/tmp", path.join(fakeRepo, ".cache", ".tmp"));
    const symAncRes = V.validateScreenshotPath(path.join(fakeRepo, ".cache", ".tmp", "shot.png"), fakeRepo);
    assert.strictEqual(symAncRes.ok, false, "symlinked .cache/.tmp ancestor must be refused");

    // Atomic overwrite of an existing plain file succeeds (F1).
    const plainTarget = path.join(dir, "overwrite.png");
    fs.writeFileSync(plainTarget, Buffer.from("old"));
    V.writeScreenshotAtomic(plainTarget, Buffer.from("new-png-bytes"), REPO_ROOT);
    assert.strictEqual(fs.readFileSync(plainTarget, "utf8"), "new-png-bytes");
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

run("checkInteractionResult: matched, missing, and exceptionDetails (F2)", () => {
  assert.strictEqual(V.checkInteractionResult("click", ".ok", { result: { value: true } }), null);
  const miss = V.checkInteractionResult("click", ".missing", { result: { value: false } });
  assert.ok(miss && miss.startsWith("FAIL interaction:") && miss.includes("--click") && miss.includes(".missing"));
  const exc = V.checkInteractionResult("hover", "[[bad", {
    exceptionDetails: { text: "SyntaxError", exception: { description: "SyntaxError: invalid selector" } },
  });
  assert.ok(exc && exc.startsWith("FAIL interaction:") && exc.includes("--hover") && exc.includes("[[bad"));
});

run("findBrowser: ZN_CHROME_BIN fail-closed, macOS bundle, PATH, and missing", () => {
  const exists = set => p => set.has(p);

  const okEnv = V.findBrowser({ ZN_CHROME_BIN: "/custom/chrome" }, exists(new Set(["/custom/chrome"])));
  assert.strictEqual(okEnv.bin, "/custom/chrome");

  // Must fail closed without falling back even when standard macOS Chrome exists.
  const badEnv = V.findBrowser(
    { ZN_CHROME_BIN: "/missing/chrome" },
    exists(new Set(["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"]))
  );
  assert.ok(badEnv.error && badEnv.error.includes("ZN_CHROME_BIN"), "must fail closed on missing ZN_CHROME_BIN");

  const mac = V.findBrowser(
    { PATH: "" },
    exists(new Set(["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"]))
  );
  assert.strictEqual(mac.bin, "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome");

  const viaPath = V.findBrowser(
    { PATH: "/opt/bin:/usr/bin" },
    exists(new Set(["/usr/bin/chromium"]))
  );
  assert.strictEqual(viaPath.bin, "/usr/bin/chromium");

  const none = V.findBrowser({ PATH: "/usr/bin" }, exists(new Set()));
  assert.ok(none.error && none.error.includes("ZN_CHROME_BIN"), "must fail closed when no browser found");
});

run("parseOverlayEndpoints: comma, space, decimals, and invalid", () => {
  assert.deepStrictEqual(V.parseOverlayEndpoints("M240,180 L382,162 L400,180"), {
    start: { x: 240, y: 180 },
    end: { x: 400, y: 180 },
  });
  assert.deepStrictEqual(V.parseOverlayEndpoints("M 10.5 20.25 L 30.5 -4.5"), {
    start: { x: 10.5, y: 20.25 },
    end: { x: 30.5, y: -4.5 },
  });
  assert.strictEqual(V.parseOverlayEndpoints(""), null);
  assert.strictEqual(V.parseOverlayEndpoints("Z"), null);
  assert.strictEqual(V.parseOverlayEndpoints("M10"), null);
  assert.strictEqual(V.parseOverlayEndpoints(null), null);
});

run("evaluateSnapshot: clean passes and all 5 defect classes fail", () => {
  assert.deepStrictEqual(V.evaluateSnapshot(cleanSnap()), []);

  // 1. Console & HTTP errors (deduplicated)
  const sConsole = cleanSnap();
  sConsole.consoleErrors = ["Boom", "Boom"];
  sConsole.httpErrors = ["404 /api/missing"];
  const fConsole = V.evaluateSnapshot(sConsole);
  assert.deepStrictEqual(fConsole, [
    "FAIL console-error: Boom",
    "FAIL console-error: 404 /api/missing",
  ]);

  // 2. Viewport occlusion (scrollWidth boundary + river/grid bounds)
  const sOccOk = cleanSnap();
  sOccOk.doc.scrollWidth = 1441;
  sOccOk.river.left = -2;
  sOccOk.river.right = 1442;
  assert.deepStrictEqual(V.evaluateSnapshot(sOccOk), []);

  const sOccBad = cleanSnap();
  sOccBad.doc.scrollWidth = 1442;
  assert.ok(V.evaluateSnapshot(sOccBad).some(l => l.startsWith("FAIL viewport-occlusion:")));

  const sGridBad = cleanSnap();
  sGridBad.grid.right = 1443;
  assert.ok(V.evaluateSnapshot(sGridBad).some(l => l.startsWith("FAIL viewport-occlusion:")));

  // 3. Crushed .gv-river height (boundary 240 vs 239)
  const sRiverOk = cleanSnap();
  sRiverOk.river.height = 240;
  sRiverOk.river.bottom = sRiverOk.river.top + 240;
  assert.deepStrictEqual(V.evaluateSnapshot(sRiverOk), []);

  const sRiverBad = cleanSnap();
  sRiverBad.river.height = 239;
  sRiverBad.river.bottom = sRiverBad.river.top + 239;
  assert.ok(V.evaluateSnapshot(sRiverBad).some(l => l.startsWith("FAIL river-height:")));

  // 4. Sidepane overlap (open vs closed)
  const sSpOverlap = cleanSnap();
  sSpOverlap.sidepane.rect.left = 950;
  assert.ok(V.evaluateSnapshot(sSpOverlap).some(l => l.startsWith("FAIL sidepane-overlap:")));

  const sSpClosed = cleanSnap();
  sSpClosed.sidepane.open = false;
  sSpClosed.sidepane.rect.left = 950;
  assert.deepStrictEqual(V.evaluateSnapshot(sSpClosed), []);

  // 5. Overlay dangling (unparseable, missing target, off-screen target, end outside, start outside)
  const sOvUnparse = cleanSnap();
  sOvUnparse.overlayPaths[0].d = "bad";
  assert.ok(V.evaluateSnapshot(sOvUnparse).some(l => l.startsWith("FAIL overlay-dangling:")));

  const sOvMissing = cleanSnap();
  sOvMissing.overlayPaths[0].targetRect = null;
  assert.ok(V.evaluateSnapshot(sOvMissing).some(l => l.startsWith("FAIL overlay-dangling:")));

  const sOvOff = cleanSnap();
  sOvOff.overlayPaths[0].targetRect = { left: 400, top: 750, right: 640, bottom: 850, width: 240, height: 100 };
  assert.ok(V.evaluateSnapshot(sOvOff).some(l => l.startsWith("FAIL overlay-dangling:")));

  const sOvEnd = cleanSnap();
  sOvEnd.overlayPaths[0].d = "M240,180 L382,120 L400,120";
  assert.ok(V.evaluateSnapshot(sOvEnd).some(l => l.startsWith("FAIL overlay-dangling:")));

  const sOvStart = cleanSnap();
  sOvStart.overlayPaths[0].d = "M260,180 L382,162 L400,180";
  assert.ok(V.evaluateSnapshot(sOvStart).some(l => l.startsWith("FAIL overlay-dangling:")));

  // Within 6px tolerance passes
  const sOvTol = cleanSnap();
  sOvTol.overlayPaths[0].d = "M248,180 L382,162 L394,180";
  assert.deepStrictEqual(V.evaluateSnapshot(sOvTol), []);

  // Non-plan shell view (planVisible: false): skips plan-only geometry checks, still checks console/overflow
  const sNonPlan = cleanSnap();
  sNonPlan.planVisible = false;
  sNonPlan.river = { left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 };
  sNonPlan.overlayPaths[0].d = "bad";
  assert.deepStrictEqual(V.evaluateSnapshot(sNonPlan), []);

  const sNonPlanOverflow = cleanSnap();
  sNonPlanOverflow.planVisible = false;
  sNonPlanOverflow.river = { left: 0, top: 0, right: 0, bottom: 0, width: 0, height: 0 };
  sNonPlanOverflow.doc.scrollWidth = 1500;
  assert.ok(V.evaluateSnapshot(sNonPlanOverflow).some(l => l.startsWith("FAIL viewport-occlusion:")));
});

if (!process.exitCode) console.log("ok");
