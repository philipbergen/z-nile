// f0482 AC4: Grand Plan Control Center owner UI + regression node checks (single test per c0665).
import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const testsDir = path.resolve(appDir, "..", "tests");

function runNodeScript(scriptPath, targetDir) {
  execFileSync(process.execPath, [scriptPath, targetDir], {
    stdio: "pipe",
    encoding: "utf8",
  });
}

test("AC4: Grand Plan owner UI (plan.outbox-approve live, token hygiene, WCAG AA, zero purple, 4 POST flows, 409/401, keys, XSS) and UI regressions", () => {
  const script = path.join(here, "app-owner-ui.node.js");
  assert.ok(fs.existsSync(script), "acceptance/app-owner-ui.node.js must exist");
  runNodeScript(script, appDir);

  for (const rel of [
    "tooling/app-live.node.js",
    "tooling/app-md.node.js",
    "tooling/app-links.node.js",
    "acceptance/f0483/setup-ui.node.js",
  ]) {
    const p = path.join(testsDir, rel);
    if (fs.existsSync(p)) {
      runNodeScript(p, appDir);
    }
  }
});
