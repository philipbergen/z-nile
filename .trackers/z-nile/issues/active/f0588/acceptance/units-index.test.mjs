// f0588 AC8: the units index the board refresh writes carries each unit's risk and when it entered its current state. Run by
// check.sh from the project home (z-nile/) with ZN_ROOT set (z-nile/lib/ac.sh): node --test units-index.test.mjs.
// It builds a small git tracker under the home's .cache, with commits at known times, and runs a Luau probe there that builds the
// units the way the board refresh does (board.collect, then unitsfacts.units: unitswrite.write's own two steps); nothing outside
// .cache is written, and both folders are removed at the end.
import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";

const ROOT = process.env.ZN_ROOT;
const at = iso => Date.parse(iso) / 1000;
const T1 = "2026-12-01T10:00:00Z", T2 = "2026-12-03T10:00:00Z", T3 = "2026-12-04T10:00:00Z";

const issue = (id, front) => "---\nid: " + id + "\ntype: chore\ntitle: Ticket " + id + "\n" + front + "design: ready\n---\n\n# " + id + "\n\n## Problem\nP\n\n## Solution\nS\n";
const raft = (id, members, status) => "---\nid: " + id + "\ntype: chore\ntitle: Raft " + id + "\nslug: r-" + id.toLowerCase() + "\nissues: [" + members.join(", ") + "]\ndesign: ready\nstatus: " + status + "\n---\n\n# " + id + "\n\n## Theme\nT\n";

function build(dir) {
  const git = (args, when) => execFileSync("git", ["-C", dir, ...args], { env: Object.assign({}, process.env, when ? { GIT_AUTHOR_DATE: when, GIT_COMMITTER_DATE: when } : {}), stdio: ["ignore", "pipe", "pipe"] });
  const put = (rel, text) => { fs.mkdirSync(path.dirname(path.join(dir, rel)), { recursive: true }); fs.writeFileSync(path.join(dir, rel), text); };
  fs.mkdirSync(dir, { recursive: true });
  git(["init", "-q", "-b", "main"]);
  git(["config", "user.email", "f0588@example.invalid"]); git(["config", "user.name", "f0588"]); git(["config", "commit.gpgsign", "false"]);
  put("z-nile/projects.toml", 'retired = []\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n');
  const I = ".trackers/z-nile/issues/", R = ".trackers/z-nile/rafts/";
  put(I + "c0001/c0001.md", issue("c0001", "raft: R0001\nrisk: risky\nstatus: new\n"));
  put(I + "c0002/c0002.md", issue("c0002", "depends_on: [c0001]\nstatus: new\n"));
  put(I + "c0003/c0003.md", issue("c0003", "risk: spicy\nstatus: new\n"));
  put(I + "c0004/c0004.md", issue("c0004", "raft: R0001\nrisk: easy\nstatus: prepared-a-b-c\n"));
  put(I + "c0005/c0005.md", issue("c0005", "raft: R0002\nrisk: normal\nstatus: prepared-a-b-c\n"));
  put(R + "R0001/R0001.md", raft("R0001", ["c0001", "c0004"], "new"));
  put(R + "R0002/R0002.md", raft("R0002", ["c0005"], "ready-a-b-c"));
  git(["add", "-A"]); git(["commit", "-q", "-m", "init"], T1);
  put(I + "c0001/c0001.md", issue("c0001", "raft: R0001\nrisk: risky\nstatus: prepared-d-e-f\n"));
  git(["commit", "-q", "-am", "tracker: prep c0001"], T2);
  fs.mkdirSync(path.join(dir, R, "active"), { recursive: true }); fs.mkdirSync(path.join(dir, I, "active"), { recursive: true });
  git(["mv", R + "R0002", R + "active/R0002"]); git(["mv", I + "c0005", I + "active/c0005"]);
  put(R + "active/R0002/R0002.md", raft("R0002", ["c0005"], "active-g-h-i"));
  put(I + "active/c0005/c0005.md", issue("c0005", "raft: R0002\nrisk: normal\nstatus: active-g-h-i\n"));
  git(["add", "-A"]); git(["commit", "-q", "-m", "tracker: ready R0002"], T3);
}

// the probe's requires are put together so that the module names are written once, here
const engine = name => 'require("@znile/engine/' + name + '")';
const PROBE = [
  "--!strict",
  'local process = require("@lune/process")',
  'local serde = require("@lune/serde")',
  "local board = " + engine("board"),
  "local unitsfacts = " + engine("unitsfacts"),
  "local approvalfacts = " + engine("approvalfacts"),
  "local model = board.collect(nil, process.args[1], { asOf = nil, refs = {}, worktrees = {}, dispatch = {} } :: any)",
  "local units = unitsfacts.units(model, approvalfacts.templateComments({}), {})",
  'print(serde.encode("json", units, false))',
].join("\n") + "\n";

test("AC8: the units index carries each unit's risk (a raft's riskiest member's) and when it entered its current state", () => {
  assert.ok(ROOT && fs.existsSync(path.join(ROOT, "z-nile", "engine")), "ZN_ROOT names the repository (ac.sh sets it)");
  const base = path.join(ROOT, "z-nile", ".cache", "f0588-units-" + process.pid);
  fs.rmSync(base, { recursive: true, force: true });
  try {
    const repo = path.join(base, "repo");
    build(repo);
    fs.writeFileSync(path.join(base, "probe.luau"), PROBE);
    const out = execFileSync("lune", ["run", path.join(base, "probe.luau"), repo], { cwd: ROOT, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], timeout: 60000 });
    const by = {};
    for (const u of JSON.parse(out.trim().split("\n").pop())) by[u.id] = u;
    const want = {
      c0001: ["risky", at(T2)], c0002: ["normal", at(T1)], c0003: [undefined, at(T1)], c0004: ["easy", at(T1)], c0005: ["normal", at(T3)],
      R0001: ["risky", undefined], R0002: ["normal", at(T3)],
    };
    for (const [id, [risk, since]] of Object.entries(want)) {
      assert.ok(by[id], id + " is a unit");
      assert.equal(by[id].risk, risk, id + ": risk " + risk + (id === "c0003" ? " (spicy is no level: left out)" : id === "c0002" ? " (no risk line is normal)" : ""));
      assert.equal(by[id].since, since, id + ": since " + since + (id === "R0001" ? " (a raft not in active/ has none)" : ""));
    }
  } finally {
    fs.rmSync(base, { recursive: true, force: true });
  }
});
