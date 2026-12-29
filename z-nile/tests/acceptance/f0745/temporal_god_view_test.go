package f0745accept

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func f0745Env(t *testing.T) (appDir, harnessPath, repoRoot string) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("F0745_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = strings.TrimSpace(os.Getenv("F0745_APP_DIR"))
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = strings.TrimSpace(os.Getenv("F0745_HARNESS_PATH"))
	if harnessPath == "" {
		harnessPath = filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js")
	}
	return appDir, harnessPath, repoRoot
}

func runNode(t *testing.T, script string, env []string) string {
	t.Helper()
	tmp := t.TempDir()
	scriptPath := filepath.Join(tmp, "probe.cjs")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write probe script: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", scriptPath)
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("node probe timed out:\n%s", out.String())
	}
	if err != nil {
		t.Fatalf("node probe failed (%v):\n%s", err, out.String())
	}
	return out.String()
}

// loadPinnedJS builds a deterministic FakeDate + optional ELK loader snippet so tests never depend on wall-clock Date.now().
const loadPinnedJS = `
async function loadPinned(facts, nowMs, withElk) {
  const vm = require("node:vm");
  const { live } = H.readApp(dir);
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: false, facts });
  const RealDate = h.box.Date || Date;
  h.box.Date = class extends RealDate {
    constructor(...a) { super(...(a.length ? a : [nowMs])); }
    static now() { return nowMs; }
  };
  if (withElk && process.env.F0745_ELK_PATH) {
    h.box.ELK = require(process.env.F0745_ELK_PATH);
  }
  vm.runInContext(live, h.box, { filename: "live.js" });
  for (let i = 0; i < 6; i++) {
    await new Promise(r => setImmediate(r));
    await h.flush();
  }
  return h;
}
`

func TestAC1_SixBandVerticalAxisAndDeadlines(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, repoRoot := f0745Env(t)
	elkPath := filepath.Join(repoRoot, "z-nile", "app", "elk.bundled.js")
	script := `
"use strict";
const assert = require("node:assert/strict");
const vm = require("node:vm");
const H = require(process.env.F0745_HARNESS_PATH);
const dir = process.env.F0745_APP_DIR;
` + loadPinnedJS + `
// Non-today pinned clock guarantees wall-clock leakage fails immediately.
const NOW_MS = Date.parse("2026-06-15T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const DAY = 86400;
const u = (id, over) => Object.assign({
  id, kind: "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "ready-trib", themes: [], raft: "",
  members: [], depends_on: [], risk: "normal",
}, over);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "f0745-ac1", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0010", { tributary: "run-and-blocked", state: "active", depends_on: ["f0020"], since: NOW_S - DAY }),
        u("f0020", { tributary: "blocking-only", state: "backlog", since: NOW_S - 2 * DAY }),
        u("f0030", { tributary: "blocked-only", state: "backlog", depends_on: ["f0020"], since: NOW_S - 3 * DAY }),
        u("f0040", { tributary: "ready-trib", state: "backlog", since: NOW_S - 4 * DAY }),
        u("c0050", { tributary: "recent-done", state: "done", since: NOW_S - 2 * DAY }),
        u("c0060", { tributary: "old-done", state: "done", since: NOW_S - 12 * DAY }),
      ],
    },
  },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0,
      themes: [
        { id: "run-and-blocked", project: "z-nile", title: "Run", purpose: "", deadline: "2026-06-13", poc: "philip", assignees: ["alice"], counts: {}, units: [], workers: [] },
        { id: "blocking-only", project: "z-nile", title: "Block", purpose: "", deadline: "2026-06-17", poc: "maya", assignees: ["bob"], counts: {}, units: [], workers: [] },
        { id: "blocked-only", project: "z-nile", title: "Blocked", purpose: "", deadline: "2026-06-20", poc: "maya", assignees: [], counts: {}, units: [], workers: [] },
        { id: "ready-trib", project: "z-nile", title: "Ready", purpose: "", deadline: "2026-07-05", poc: "philip", assignees: [], counts: {}, units: [], workers: [] },
        { id: "recent-done", project: "z-nile", title: "Recent", purpose: "", deadline: "2026-06-10", poc: "philip", assignees: [], counts: {}, units: [], workers: [] },
        { id: "old-done", project: "z-nile", title: "Old", purpose: "", deadline: "2026-02-30", poc: "philip", assignees: [], counts: {}, units: [], workers: [] },
      ],
    },
  },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
};

(async () => {
  // Load with ELK present (matching real browser index.html) so doneScope default bug cannot hide Most Recent / Done.
  const h = await loadPinned(facts, NOW_MS, true);

  const probe = JSON.parse(vm.runInContext("(() => { const r = LiveApp.make({ esc: s => String(s), mono: s => s, ic: () => '', WSTATE: {}, fmtDur: () => '', ptTime: () => '', pl: () => '', now: () => " + NOW_MS + " }); return JSON.stringify({ placements: r.plan && r.plan.PLACEMENTS ? Array.from(r.plan.PLACEMENTS) : null, hasDeadline: !!(r.plan && typeof r.plan.deadlineStatus === 'function'), dOver: r.plan && r.plan.deadlineStatus ? r.plan.deadlineStatus('2026-06-13', " + NOW_MS + ", false) : null, dUrg: r.plan && r.plan.deadlineStatus ? r.plan.deadlineStatus('2026-06-17', " + NOW_MS + ", false) : null, dSoon: r.plan && r.plan.deadlineStatus ? r.plan.deadlineStatus('2026-06-20', " + NOW_MS + ", false) : null, dOk: r.plan && r.plan.deadlineStatus ? r.plan.deadlineStatus('2026-07-05', " + NOW_MS + ", false) : null, dDone: r.plan && r.plan.deadlineStatus ? r.plan.deadlineStatus('2026-06-10', " + NOW_MS + ", true) : null, dBad: r.plan && r.plan.deadlineStatus ? r.plan.deadlineStatus('2026-02-30', " + NOW_MS + ", false) : null }); })()", h.box));

  assert.deepEqual(probe.placements, ["running", "blocked", "blocking", "ready", "recent"], "R.plan.PLACEMENTS uses owner-ruled 6-band precedence (done below divider)");
  assert.equal(probe.hasDeadline, true, "R.plan.deadlineStatus exists");
  assert.equal(probe.dOver.urgency, "overdue");
  assert.equal(probe.dOver.daysLeft, -2);
  assert.equal(probe.dUrg.urgency, "urgent");
  assert.equal(probe.dSoon.urgency, "soon");
  assert.equal(probe.dOk.urgency, "on-track");
  assert.equal(probe.dDone.urgency, "done");
  assert.equal(probe.dBad.urgency, "none");

  const secTribs = name => {
    const s = h.doc.querySelector('[data-gp-section="' + name + '"]');
    return s ? s.querySelectorAll("[data-col-trib]").map(el => el.getAttribute("data-col-trib")) : null;
  };
  assert.deepEqual(secTribs("running"), ["run-and-blocked"]);
  assert.deepEqual(secTribs("blocked"), ["blocked-only"]);
  assert.deepEqual(secTribs("blocking"), ["blocking-only"]);
  assert.deepEqual(secTribs("ready"), ["ready-trib"]);
  assert.deepEqual(secTribs("recent"), ["recent-done"], "Most Recent visible on initial browser load with ELK loaded");
  assert.deepEqual(secTribs("done"), ["old-done"], "Done visible on initial browser load with ELK loaded");

  const html = h.elOf(".gv-river").innerHTML;
  const order = ["running", "blocked", "blocking", "ready", "recent", "done"].map(k => html.indexOf('data-gp-section="' + k + '"'));
  for (let i = 1; i < order.length; i++) {
    assert.ok(order[i - 1] >= 0 && order[i] > order[i - 1], "band order strictly increases at index " + i);
  }
  assert.ok(h.doc.querySelector('[data-gp-axis="vertical"]'), "vertical time axis attribute rendered");
  assert.equal(h.doc.querySelector('[data-col-trib="run-and-blocked"]').getAttribute("data-deadline-urgency"), "overdue");
  assert.equal(h.doc.querySelector('[data-col-trib="recent-done"]').getAttribute("data-deadline-urgency"), "done");
  assert.equal(h.doc.querySelector('[data-col-trib="old-done"]').getAttribute("data-deadline-urgency") || "", "");
})();
`
	runNode(t, script, []string{"F0745_APP_DIR=" + appDir, "F0745_HARNESS_PATH=" + harnessPath, "F0745_ELK_PATH=" + elkPath})
}

func TestAC2_OwnershipAndFiveFastFilters(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0745Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0745_HARNESS_PATH);
const dir = process.env.F0745_APP_DIR;
` + loadPinnedJS + `
const NOW_MS = Date.parse("2026-06-15T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const HASH1 = "a".repeat(64);
const XSS = '<img src=x onerror=1>';
const u = (id, over) => Object.assign({
  id, kind: "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "alpha", themes: ["alpha"], raft: "",
  members: [], depends_on: [], risk: "normal", since: NOW_S - 1000,
}, over);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "f0745-ac2", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0010", { tributary: "alpha", risk: "risky", assignees: ["alice"], worked_by: ["gemini-helium"] }),
        u("f0020", { tributary: "beta", risk: "easy", assignees: ["bob"], worked_by: ["claude-opus"] }),
        u("f0030", { tributary: "alpha", risk: "normal", assignees: ["carol", XSS], worked_by: ["human:alice"] }),
        u("R0100", { kind: "raft", tributary: "beta", risk: "normal", members: ["f0101"], assignees: [], worked_by: [] }),
        u("f0101", { tributary: "beta", raft: "R0100", risk: "normal", assignees: ["dave"], worked_by: ["member-bot"] }),
      ],
    },
  },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0,
      themes: [
        { id: "alpha", project: "z-nile", title: "Alpha", purpose: "", poc: "philip", assignees: ["philip", "alice"], counts: {}, units: [], workers: [] },
        { id: "beta", project: "z-nile", title: "Beta", purpose: "", poc: "maya", assignees: ["bob"], counts: {}, units: [], workers: [] },
      ],
    },
  },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2, at: NOW_S, run: "r1", scope: "", projects: ["z-nile"], questions: [],
      themes: [{
        id: "alpha", project: "z-nile", title: "Alpha", purpose: "",
        rafts: [{ id: "f0010", title: "Title f0010", single: true, themes: ["alpha"], tickets: [{ id: "f0010", title: "Title f0010", hash: HASH1, why: "needs approval", place: "origin/main", idea: { problem: "P", solution: "S" }, design: [], extra: [], guesses: [], reviews: [], links: {} }] }],
      }],
    },
  },
};

(async () => {
  const h = await loadPinned(facts, NOW_MS, false);

  const ids = () => h.all(".gv-river [data-node-id]").map(el => el.getAttribute("data-node-id")).sort();
  const alphaCard = h.doc.querySelector('[data-col-trib="alpha"]');
  assert.ok(alphaCard, "alpha tributary card rendered");
  assert.equal(alphaCard.getAttribute("data-trib-poc"), "philip");
  assert.ok(alphaCard.innerHTML.includes("alice"), "alpha card shows tributary assignee alice");
  assert.equal(h.doc.querySelectorAll("img").length, 0, "hostile HTML in assignee is escaped and creates no <img> element");

  const n10 = h.doc.querySelector('[data-node-id="f0010"]');
  assert.ok(n10 && (n10.getAttribute("data-node-assignees") || "").includes("alice"), "node displays assignees");
  assert.ok(n10 && (n10.getAttribute("data-node-worked-by") || "").includes("gemini-helium"), "node displays worked_by");
  assert.deepEqual(ids(), ["R0100", "f0010", "f0020", "f0030"]);

  h.click('[data-gv-filter="waiting"]'); await h.flush();
  assert.deepEqual(ids(), ["f0010"], "waiting filter shows only units awaiting approval");
  h.click('[data-gv-filter="waiting"]'); await h.flush();

  // OR within risk group
  h.click('[data-gv-filter="risk"][data-value="easy"]'); await h.flush();
  h.click('[data-gv-filter="risk"][data-value="risky"]'); await h.flush();
  assert.deepEqual(ids(), ["f0010", "f0020"], "risk multi-select is OR within group");

  // AND across groups: risk (easy|risky) AND poc (maya) -> f0020 only
  h.click('[data-gv-filter="poc"][data-value="maya"]'); await h.flush();
  assert.deepEqual(ids(), ["f0020"], "filters compose with AND across groups");

  // Removable unfilter pill clears POC filter
  const unPoc = h.doc.querySelector('[data-gv-unfilter="poc"][data-value="maya"]');
  assert.ok(unPoc, "removable unfilter pill shown for active POC filter");
  h.click(unPoc); await h.flush();
  assert.deepEqual(ids(), ["f0010", "f0020"], "unfilter pill removes POC filter");
  h.click('[data-gv-act="reset-filters"]'); await h.flush();

  // Raft-member assignee & worked-by matching
  h.click('[data-gv-filter="assignee"][data-value="dave"]'); await h.flush();
  assert.deepEqual(ids(), ["R0100"], "assignee filter matches raft via member ticket");
  h.click('[data-gv-act="reset-filters"]'); await h.flush();

  h.click('[data-gv-filter="worked-by"][data-value="member-bot"]'); await h.flush();
  assert.deepEqual(ids(), ["R0100"], "worked-by filter matches raft via member ticket");
  h.click('[data-gv-act="reset-filters"]'); await h.flush();
  assert.deepEqual(ids(), ["R0100", "f0010", "f0020", "f0030"], "reset restores all units");
})();
`
	runNode(t, script, []string{"F0745_APP_DIR=" + appDir, "F0745_HARNESS_PATH=" + harnessPath})
}

func TestAC3_ApprovalWalkthroughAndOneClickLinks(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0745Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0745_HARNESS_PATH);
const dir = process.env.F0745_APP_DIR;
` + loadPinnedJS + `
const NOW_MS = Date.parse("2026-06-15T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const XSS = '<img src=x onerror=1>';
const itemPayloads = {
  "/api/item/f0010": {
    state: "ok",
    item: {
      id: "f0010", kind: "ticket", title: "Walk ticket", project: "z-nile", state: "backlog",
      tributary: "ui", raft: "", members: [], depends_on: [], risk: "risky",
      problem: "Full problem text", solution: "Full solution text",
      design: [{ heading: "Design", text: "Unclipped full design body", size: 26 }],
      extra: [], specs: [],
      guesses: [{ id: "G1", step: "design", when: "2026-06-15", open: "O", chose: "C", why: "W" }],
      reviews: [], refutes: [], open_human: [], rework: [], links: {},
      decisions: {
        none: false,
        entries: [
          { id: "D1", stage: "design", date: "2026-06-15", title: "First choice", trigger: "choice", choice: "Pick A " + XSS, alternatives: "Pick B", pros: "Simpler", cons: "Trade-off", ref: "G1" },
          { id: "D2", stage: "implementation", date: "2026-06-15", title: "Second choice", trigger: "assumption", choice: "Pick C", alternatives: "Pick D", pros: "Faster", cons: "Extra check", ref: "none" },
        ],
      },
      approval: { state: "changed", why: "needs approval", hash: "deadbeef", changed: ["design"], raw: "# approval" },
    },
  },
  "/api/item/f0020": {
    state: "ok",
    item: {
      id: "f0020", kind: "ticket", title: "Sentinel ticket", project: "z-nile", state: "backlog",
      tributary: "ui", raft: "", members: [], depends_on: [], risk: "easy",
      problem: "P", solution: "S", design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
      decisions: { none: true, entries: [] },
    },
  },
  "/api/item/f0030": {
    state: "ok",
    item: {
      id: "f0030", kind: "ticket", title: "Malformed ticket", project: "z-nile", state: "backlog",
      tributary: "ui", raft: "", members: [], depends_on: [], risk: "normal",
      problem: "P", solution: "S", design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
      decisions: { none: false, entries: [], errors: ["line 3: missing Trigger field"] },
    },
  },
  "/api/item/R0100": {
    state: "ok",
    item: {
      id: "R0100", kind: "raft", title: "Walk raft", project: "z-nile", state: "active",
      tributary: "ui", raft: "", members: ["f0101"], depends_on: [], risk: "normal",
      problem: "P", solution: "S", design: [], extra: [], specs: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
      member_items: [{
        id: "f0101", title: "Member ticket", state: "active", design: [], extra: [],
        decisions: { none: false, entries: [{ id: "D1", stage: "design", date: "2026-06-15", title: "Raft member decision", trigger: "choice", choice: "M1", alternatives: "M2", pros: "P", cons: "C", ref: "none" }] },
      }],
    },
  },
};

const facts = Object.assign({
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "f0745-ac3", withdrawn_cut: 0, dropped: 0,
      units: [
        { id: "f0010", kind: "ticket", title: "Walk ticket", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "risky", decisions_count: 2, since: NOW_S - 100 },
        { id: "f0020", kind: "ticket", title: "Sentinel ticket", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "easy", decisions_none: true, since: NOW_S - 200 },
        { id: "f0030", kind: "ticket", title: "Malformed ticket", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", decisions_count: 1, since: NOW_S - 300 },
        { id: "R0100", kind: "raft", title: "Walk raft", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "", members: ["f0101"], depends_on: [], risk: "normal", decisions_count: 1, since: NOW_S - 50 },
        { id: "f0101", kind: "ticket", title: "Member ticket", project: "z-nile", state: "active", tributary: "ui", themes: ["ui"], raft: "R0100", members: [], depends_on: [], risk: "normal", decisions_count: 1, since: NOW_S - 50 },
      ],
    },
  },
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
}, itemPayloads);

(async () => {
  const h = await loadPinned(facts, NOW_MS, false);
  const sp = () => h.doc.querySelector(".gv-sidepane");

  // Toolbar entry button opens walkthrough cleanly
  const tbWalk = h.doc.querySelector('[data-gp-act="open-walkthrough"]');
  assert.ok(tbWalk, "toolbar Walkthrough button rendered");
  h.click(tbWalk); await h.flush();
  assert.equal(sp().getAttribute("data-open"), "true");
  assert.equal(sp().getAttribute("data-sp-view"), "walkthrough");

  // Explicit card entry for f0010
  h.click(h.doc.querySelector('[data-gp-open-walk="f0010"]')); await h.flush();
  assert.ok(sp().innerHTML.includes("First choice"), "step 1 visible");
  assert.equal(sp().querySelectorAll("img").length, 0, "hostile HTML in decision choice is escaped and creates no <img> element");

  // Next and Prev step navigation
  h.click('[data-gp-walk="next"]'); await h.flush();
  assert.ok(sp().innerHTML.includes("Second choice"), "step 2 visible after Next");
  h.click('[data-gp-walk="prev"]'); await h.flush();
  assert.ok(sp().innerHTML.includes("First choice"), "step 1 visible after Prev");

  // Ref G1 jump sets walkReturn and lands on reviews tab
  const refBtn = sp().querySelector('[data-gp-walk-open="reviews"]');
  assert.ok(refBtn, "Ref G1 jump button rendered");
  h.click(refBtn); await h.flush();
  assert.equal(sp().querySelector('[data-gv-sp-tab="reviews"]').getAttribute("aria-selected"), "true");
  assert.ok(sp().querySelector('[data-gp-act="back-to-walkthrough"]'), "Back to walkthrough shown from reviews tab");
  h.click('[data-gp-act="back-to-walkthrough"]'); await h.flush();

  // Advance to step 2 -> Open full design -> exact 5 tabs -> Back preserves step 2
  h.click('[data-gp-walk="next"]'); await h.flush();
  h.click('[data-gp-walk-open="design"]'); await h.flush();
  assert.equal(sp().getAttribute("data-sp-view"), "item");
  assert.deepEqual(sp().querySelectorAll("[data-gv-sp-tab]").map(e => e.getAttribute("data-gv-sp-tab")), ["summary", "design", "tests", "reviews", "diff"], "item view preserves exact 5 tabs (f0712 AC5)");
  assert.equal(sp().querySelector('[data-gv-sp-tab="design"]').getAttribute("aria-selected"), "true");
  assert.ok(sp().innerHTML.includes("Unclipped full design body"), "full design unclipped");
  h.click('[data-gp-act="back-to-walkthrough"]'); await h.flush();
  assert.equal(sp().getAttribute("data-sp-view"), "walkthrough");
  assert.ok(sp().innerHTML.includes("Second choice"), "step index preserved on Back to walkthrough");

  h.click('[data-gp-walk-open="diff"]'); await h.flush();
  assert.equal(sp().querySelector('[data-gv-sp-tab="diff"]').getAttribute("aria-selected"), "true");

  // Sentinel decisions.md ("No interesting choices.")
  const sentinelBtn = h.doc.querySelector('[data-gp-open-walk="f0020"]');
  assert.ok(sentinelBtn, "walk button rendered for decisions_none ticket");
  h.click(sentinelBtn); await h.flush();
  assert.ok(sp().innerHTML.includes("No interesting choices."), "sentinel decisions.md rendered cleanly");

  // Fail-closed malformed decisions.md errors
  h.click(h.doc.querySelector('[data-gp-open-walk="f0030"]')); await h.flush();
  assert.ok(sp().innerHTML.includes("missing Trigger field"), "malformed decisions.md errors displayed fail-closed");

  // Raft member decisions walkthrough
  h.click(h.doc.querySelector('[data-gp-open-walk="R0100"]')); await h.flush();
  assert.ok(sp().innerHTML.includes("Raft member decision"), "raft member decisions stepped in walkthrough");
})();
`
	runNode(t, script, []string{"F0745_APP_DIR=" + appDir, "F0745_HARNESS_PATH=" + harnessPath})
}

func TestAC4_BackendWorkedByAndDecisionsExposure(t *testing.T) {
	t.Parallel()
	_, _, repoRoot := f0745Env(t)
	goDir := filepath.Join(repoRoot, "z-nile", "go")
	overlayDir := t.TempDir()
	probe := filepath.Join(overlayDir, "f0745_probe_test.go")
	src := `package trackerindex_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/live"
	"znile/internal/trackerindex"
	"znile/internal/web"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, string(out))
	}
}

func TestF0745EndToEndWorkedByAndDecisions(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "config", "user.name", "F0745 Test")
	runGit(t, repo, "config", "user.email", "f0745@example.invalid")

	wf := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wf("z-nile/projects.toml", "retired = []\n\n[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	wf("z-nile/settings.toml", "[tracker]\nmode = \"in-repo\"\n\n[gate]\npre_code_approval = \"off\"\n")
	wf(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"ui\"\npurpose = \"UI\"\n")

	// 1. Open issue with valid 2-entry decisions.md, provenance.md (incl. approved row to verify exclusion), and spend.d/*.tsv
	wf(".trackers/z-nile/issues/active/f0010/f0010.md", "---\nid: f0010\ntype: feature\ntitle: Open walk\nslug: open-walk\nraft: R0100\ndepends_on: []\ntributary: ui\nrisk: risky\ndesign: ready\ncreated: 2026-06-10\nstatus: active-a-b-c\n---\n\n# f0010: Open walk\n\n## Problem\nP\n\n## Solution\nS\n")
	wf(".trackers/z-nile/issues/active/f0010/decisions.md", "# decisions\n\n## D1 | design | 2026-06-11 | Choice one\n- Trigger: choice\n- Choice: A\n- Alternatives: B\n- Pros: Fast\n- Cons: Cost\n- Ref: none\n\n## D2 | implementation | 2026-06-12 | Choice two\n- Trigger: assumption\n- Choice: C\n- Alternatives: D\n- Pros: Clean\n- Cons: Risk\n- Ref: none\n")
	wf(".trackers/z-nile/issues/active/f0010/provenance.md", "# Provenance: f0010\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-06-10 10:00 | approved | human:OwnerOnly | design=abc |\n| 2026-06-11 10:00 | delivered | agent:builder-bot effort high | ok |\n")
	wf(".trackers/z-nile/issues/active/f0010/spend.d/host1.tsv", "when\tsubject\tadded\tremoved\tphase\ttokens\tmodel\twall\tcpu\tai\ttest\tunmeasured\n2026-06-11\tdeliver\t10\t2\tdeliver\t1000\tgemini-helium-high\t5.000\t1.000\t4.000\t1.000\t\n")

	// 2. Done issue with sentinel decisions.md, provenance.md, and spend.md
	wf(".trackers/z-nile/issues/done/c0020/c0020.md", "---\nid: c0020\ntype: chore\ntitle: Done sentinel\nslug: done-sentinel\nraft: \ndepends_on: []\ntributary: ui\nrisk: easy\ndesign: ready\ncreated: 2026-06-01\nstatus: done-a-b-c\n---\n\n# c0020: Done sentinel\n\n## Problem\nP\n\n## Solution\nS\n")
	wf(".trackers/z-nile/issues/done/c0020/decisions.md", "# decisions\n\nNo interesting choices.\n")
	wf(".trackers/z-nile/issues/done/c0020/provenance.md", "# Provenance: c0020\n\n| when | event | actor | detail |\n|---|---|---|---|\n| 2026-06-02 10:00 | delivered | agent:done-agent effort low | ok |\n")

	// 3. Malformed decisions.md (fail-closed errors)
	wf(".trackers/z-nile/issues/f0030/f0030.md", "---\nid: f0030\ntype: feature\ntitle: Bad decisions\nslug: bad-decisions\nraft: \ndepends_on: []\ntributary: ui\nrisk: normal\ndesign: draft\ncreated: 2026-06-10\nstatus: new-a-b-c\n---\n\n# f0030: Bad decisions\n\n## Problem\nP\n\n## Solution\nS\n")
	wf(".trackers/z-nile/issues/f0030/decisions.md", "not a valid decisions header\n")

	// 4. Plain issue (omitempty check)
	wf(".trackers/z-nile/issues/c0040/c0040.md", "---\nid: c0040\ntype: chore\ntitle: Plain\nslug: plain\nraft: \ndepends_on: []\ntributary: ui\nrisk: easy\ndesign: draft\ncreated: 2026-06-10\nstatus: new-a-b-c\n---\n\n# c0040: Plain\n\n## Problem\nP\n\n## Solution\nS\n")

	// 5. Raft containing f0010
	wf(".trackers/z-nile/rafts/active/R0100/R0100.md", "---\nid: R0100\ntype: raft\ntitle: Walk raft\nslug: walk-raft\nissues: [f0010]\ndepends_on: []\ntributary: ui\nrisk: risky\ndesign: ready\ncreated: 2026-06-10\nstatus: active-a-b-c\n---\n\n# R0100: Walk raft\n\n## Theme\nWalk\n")

	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-qm", "seed f0745 fixture")

	idx := trackerindex.New(trackerindex.Config{RepoRoot: repo})
	ctx := context.Background()
	ub, _, ok := idx.UnitsJSON(ctx)
	if !ok {
		t.Fatal("UnitsJSON returned not ok")
	}
	var unitsEnv struct {
		Facts struct {
			Units []map[string]any "json:\"units\""
		} "json:\"facts\""
	}
	if err := json.Unmarshal(ub, &unitsEnv); err != nil {
		t.Fatalf("decode units: %v", err)
	}
	byID := map[string]map[string]any{}
	for _, u := range unitsEnv.Facts.Units {
		byID[u["id"].(string)] = u
	}

	u10 := byID["f0010"]
	if u10["decisions_count"] != float64(2) {
		t.Fatalf("f0010 decisions_count=%v, want 2", u10["decisions_count"])
	}
	if _, has := u10["decisions_none"]; has {
		t.Fatalf("f0010 should omit decisions_none: %v", u10)
	}
	wb10JSON, _ := json.Marshal(u10["worked_by"])
	if !strings.Contains(string(wb10JSON), "gemini-helium-high") || !strings.Contains(string(wb10JSON), "agent:builder-bot effort high") {
		t.Fatalf("f0010 worked_by missing expected worker: %s", string(wb10JSON))
	}
	if strings.Contains(string(wb10JSON), "OwnerOnly") {
		t.Fatalf("f0010 worked_by must exclude approved-only actor: %s", string(wb10JSON))
	}

	u20 := byID["c0020"]
	if u20["decisions_none"] != true {
		t.Fatalf("c0020 done sentinel decisions_none=%v, want true", u20["decisions_none"])
	}
	wb20JSON, _ := json.Marshal(u20["worked_by"])
	if !strings.Contains(string(wb20JSON), "agent:done-agent effort low") {
		t.Fatalf("c0020 done ticket worked_by missing: %s", string(wb20JSON))
	}

	u40 := byID["c0040"]
	for _, k := range []string{"worked_by", "decisions_count", "decisions_none"} {
		if _, has := u40[k]; has {
			t.Fatalf("plain c0040 should omit %s: %v", k, u40)
		}
	}

	// Item views: f0030 fail-closed errors, c0020 entries:[], R0100 member_items[0]
	ib30, _, ok := idx.ItemJSON(ctx, "f0030")
	if !ok {
		t.Fatal("ItemJSON f0030 returned not ok")
	}
	var env30 map[string]any
	if err := json.Unmarshal(ib30, &env30); err != nil {
		t.Fatal(err)
	}
	d30 := env30["item"].(map[string]any)["decisions"].(map[string]any)
	errs30, _ := d30["errors"].([]any)
	if len(errs30) == 0 {
		t.Fatalf("f0030 malformed decisions.md must expose errors fail-closed: %s", string(ib30))
	}
	if ents, ok := d30["entries"].([]any); !ok || len(ents) != 0 {
		t.Fatalf("f0030 entries must be []: %s", string(ib30))
	}

	ibR, _, ok := idx.ItemJSON(ctx, "R0100")
	if !ok {
		t.Fatal("ItemJSON R0100 returned not ok")
	}
	var envR map[string]any
	if err := json.Unmarshal(ibR, &envR); err != nil {
		t.Fatal(err)
	}
	mi := envR["item"].(map[string]any)["member_items"].([]any)[0].(map[string]any)
	if mi["decisions"] == nil || mi["worked_by"] == nil {
		t.Fatalf("R0100 member_items[0] missing decisions or worked_by: %s", string(ibR))
	}

	// File-backed web.Handler sanitization + no forbidden routes
	unitsFile := filepath.Join(t.TempDir(), "units.json")
	rawUnits := "{\"version\":1,\"at\":1,\"commit\":\"abc\",\"sig\":\"s\",\"withdrawn_cut\":0,\"dropped\":0,\"units\":[" +
		"{\"id\":\"f0010\",\"kind\":\"ticket\",\"title\":\"T\",\"project\":\"z-nile\",\"state\":\"backlog\",\"tributary\":\"ui\",\"themes\":[],\"raft\":\"\",\"members\":[],\"depends_on\":[],\"worked_by\":[\"alice\",\"\",\"alice\",\"bad\\u0007\"],\"decisions_count\":-3,\"decisions_none\":true}," +
		"{\"id\":\"c0040\",\"kind\":\"ticket\",\"title\":\"P\",\"project\":\"z-nile\",\"state\":\"backlog\",\"tributary\":\"ui\",\"themes\":[],\"raft\":\"\",\"members\":[],\"depends_on\":[]}" +
		"]}"
	if err := os.WriteFile(unitsFile, []byte(rawUnits), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &web.Handler{Core: live.New(live.Config{}), UnitsPath: unitsFile, Addr: "127.0.0.1:8080"}
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/units", nil)
	req.Host = "127.0.0.1:8080"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/units status %d: %s", rec.Code, rec.Body.String())
	}
	var webEnv struct {
		Facts struct {
			Dropped int              "json:\"dropped\""
			Units   []map[string]any "json:\"units\""
		} "json:\"facts\""
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &webEnv); err != nil {
		t.Fatal(err)
	}
	if webEnv.Facts.Dropped < 3 {
		t.Fatalf("web.Handler should drop invalid/dup worked_by and negative decisions_count, dropped=%d body=%s", webEnv.Facts.Dropped, rec.Body.String())
	}
	for _, route := range []string{"/api/decisions", "/api/who"} {
		rr := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080"+route, nil)
		rr.Host = "127.0.0.1:8080"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, rr)
		if w.Code != http.StatusNotFound {
			t.Fatalf("forbidden new route %s returned %d, want 404", route, w.Code)
		}
	}
}
`
	if err := os.WriteFile(probe, []byte(src), 0o600); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	overlayPath := filepath.Join(overlayDir, "overlay.json")
	target := filepath.Join(goDir, "internal", "trackerindex", "f0745_accept_probe_test.go")
	overlayJSON := `{"Replace":{"` + strings.ReplaceAll(target, `\`, `\\`) + `":"` + strings.ReplaceAll(probe, `\`, `\\`) + `"}}`
	if err := os.WriteFile(overlayPath, []byte(overlayJSON), 0o600); err != nil {
		t.Fatalf("write overlay: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-overlay", overlayPath, "-run", "^TestF0745EndToEndWorkedByAndDecisions$", "./internal/trackerindex")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("go test overlay failed (%v):\n%s", err, out.String())
	}
}
