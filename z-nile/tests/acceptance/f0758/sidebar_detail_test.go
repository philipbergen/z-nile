package f0758accept

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func f0758Env(t *testing.T) (appDir, harnessPath, repoRoot string) {
	t.Helper()
	repoRoot = strings.TrimSpace(os.Getenv("F0758_REPO_ROOT"))
	if repoRoot == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			t.Fatalf("resolve repo root: %v", err)
		}
		repoRoot = strings.TrimSpace(string(out))
	}
	appDir = strings.TrimSpace(os.Getenv("F0758_APP_DIR"))
	if appDir == "" {
		appDir = filepath.Join(repoRoot, "z-nile", "app")
	}
	harnessPath = strings.TrimSpace(os.Getenv("F0758_HARNESS_PATH"))
	if harnessPath == "" {
		harnessPath = filepath.Join(repoRoot, "z-nile", "tests", "tooling", "app-page-harness.js")
	}
	return appDir, harnessPath, repoRoot
}

func runNodeScript(t *testing.T, script string, env []string) string {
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

func TestAC1_TributaryDrillDownContentAndNoOverflow(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0758Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0758_HARNESS_PATH);
const dir = process.env.F0758_APP_DIR;

const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const HOSTILE = "<img src=x onerror=1>";
const u = (id, over) => Object.assign({
  id, kind: id[0] === "R" ? "raft" : "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "engine", themes: [over && over.tributary ? over.tributary : "engine"],
  raft: "", members: [], depends_on: [], risk: "normal",
}, over);

function nestedInteractive(html) {
  const bad = [];
  const isInt = tag => tag === "a" || tag === "button";
  function scan(n, ancestor) {
    if (n.tag && isInt(n.tag)) {
      if (ancestor) bad.push(n.tag + " inside " + ancestor);
      ancestor = n.tag;
    }
    for (const k of n.kids || []) scan(k, ancestor);
  }
  scan(H.parse(html), null);
  return bad;
}

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "f0758-ac1", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0030", { tributary: "ui", project: "z-nile", state: "backlog", since: NOW_S - 100 }),
        u("R0020", { tributary: "engine", project: "z-nile", state: "active", members: ["c0025", "c0026"], since: NOW_S - 50 }),
        u("c0025", { tributary: "engine", project: "z-nile", state: "active", raft: "R0020", depends_on: ["f0030"] }),
        u("c0026", { tributary: "engine", project: "z-nile", state: "backlog", raft: "R0020", depends_on: ["c0025"] }),
        u("f0040", { tributary: "engine", project: "pickman", state: "backlog", title: "Loose " + HOSTILE, since: NOW_S - 200 }),
        u("f0050", { tributary: "ops", project: "z-nile", state: "backlog", depends_on: ["R0020"], since: NOW_S - 300 }),
        u("c0070", { tributary: "engine", project: "z-nile", state: "closed" }),
        u("c0071", { tributary: "engine", project: "z-nile", state: "retired" }),
        u("c0072", { tributary: "engine", project: "z-nile", state: "withdrawn" }),
      ],
    },
  },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0,
      themes: [
        { id: "engine", project: "z-nile", title: "Engine", purpose: "Core engine tooling description.", counts: {}, workers: [], units: [] },
        { id: "engine", project: "pickman", title: "Engine", purpose: "Gameplay engine runtime description.", counts: {}, workers: [], units: [] },
        { id: "ui", project: "z-nile", title: "UI", purpose: "UI layer " + HOSTILE, counts: {}, workers: [], units: [] },
        { id: "ops", project: "z-nile", title: "Ops", purpose: "", counts: {}, workers: [], units: [] },
      ],
    },
  },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile", "pickman"], themes: [] } },
};

(async () => {
  const { page } = H.readApp(dir);
  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  assert.match(styleText, /\.gv-sidepane\b[^{]*\{[^}]*overflow-x\s*:\s*hidden/, ".gv-sidepane prevents horizontal overflow");
  assert.match(styleText, /\.gp-raft-card\b[^{]*\{[^}]*flex\s*:\s*none/, ".gp-raft-card uses flex:none to prevent vertical clipping");
  assert.match(styleText, /\.gp-raft-card\b[^{]*\{[^}]*min-width\s*:\s*0/, ".gp-raft-card sets min-width:0");
  assert.match(styleText, /\.gp-ticket-row\b[^{]*\{[^}]*flex\s*:\s*none/, ".gp-ticket-row uses flex:none to prevent vertical clipping");

  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  // Clicking the explicit sibling Details button opens engine tributary drill-down.
  const openBtn = h.elOf('[data-gp-open-trib="engine"]');
  assert.ok(openBtn, "engine tributary card exposes [data-gp-open-trib=\"engine\"] trigger");
  h.click(openBtn);
  await h.flush();

  const sp = h.elOf(".gv-sidepane");
  assert.equal(sp.getAttribute("data-open"), "true", "sidepane opens for tributary drill-down");
  assert.equal(sp.getAttribute("data-sp-view"), "trib", "sidepane switches to trib view");
  assert.equal(sp.getAttribute("data-selected-trib"), "engine", "sidepane tracks selected tributary engine");
  assert.equal(sp.getAttribute("data-selected"), "", "data-selected stays empty in trib view");

  const spHtml = sp.innerHTML;
  const spText = H.textOf(H.parse(spHtml));
  assert.ok(spText.includes("Core engine tooling description."), "renders z-nile engine purpose");
  assert.ok(spText.includes("Gameplay engine runtime description."), "renders pickman engine purpose for merged tributary");
  assert.ok(!spHtml.includes("<img src=x"), "hostile HTML in ticket title is escaped");
  assert.deepEqual(nestedInteractive(spHtml), [], "zero nested interactive elements in tributary drill-down");

  // Raft card and member rows.
  const rCard = sp.querySelector('.gp-raft-card [data-gp-open-id="R0020"]');
  assert.ok(rCard, "renders clickable raft header for R0020");
  assert.ok(sp.querySelector('.gp-raft-card [data-gp-open-id="c0025"]'), "renders member c0025");
  assert.ok(sp.querySelector('.gp-raft-card [data-gp-open-id="c0026"]'), "renders member c0026");

  // Loose tickets card excludes raft members and terminal units.
  const looseCard = sp.querySelector('.gp-raft-card[data-gp-loose="true"]');
  assert.ok(looseCard, "renders loose tickets card");
  assert.ok(looseCard.querySelector('[data-gp-open-id="f0040"]'), "loose card includes f0040");
  assert.ok(!looseCard.querySelector('[data-gp-open-id="c0025"]'), "loose card excludes raft member c0025");
  for (const tid of ["c0070", "c0071", "c0072"]) {
    assert.ok(!sp.querySelector('[data-gp-open-id="' + tid + '"]'), "terminal unit " + tid + " excluded");
  }

  // Cross-tributary dependency chips navigate to other tributaries.
  const inChip = sp.querySelector('.gp-rp-xdeps [data-gp-open-trib="ui"]');
  const outChip = sp.querySelector('.gp-rp-xdeps [data-gp-open-trib="ops"]');
  assert.ok(inChip, "renders inbound cross-trib chip for ui");
  assert.ok(outChip, "renders outbound cross-trib chip for ops");
  h.click(inChip);
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected-trib"), "ui", "clicking cross-trib chip opens ui");
  const uiHtml = h.elOf(".gv-sidepane").innerHTML;
  assert.ok(!uiHtml.includes("<img src=x"), "hostile HTML in purpose is escaped");

  // Empty purpose shows plain fallback without invented prose.
  h.click('[data-gp-open-trib="ops"]');
  await h.flush();
  assert.ok(H.textOf(H.parse(h.elOf(".gv-sidepane").innerHTML)).includes("No description recorded"), "empty purpose uses plain fallback");

  // Clicking river header outside links opens tributary drill-down; clicking #/tributary link still toggles filter.
  h.click('[data-gv-act="close-sidepane"]');
  await h.flush();
  h.click('.gp-trib-card[data-col-trib="engine"] .gp-card-h');
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected-trib"), "engine", "clicking card header outside links opens engine drill-down");
  h.click('.gv-river a[href="#/tributary/engine"]');
  await h.flush();
  assert.equal(h.elOf('[data-gv-filter="tributary"][data-value="engine"]').getAttribute("aria-pressed"), "true", "clicking tributary link still toggles filter (f0630 AC7)");
})();
`
	runNodeScript(t, script, []string{
		"F0758_APP_DIR=" + appDir,
		"F0758_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC2_NavigableRaftAndTicketDetailWithThemeAndUnblocks(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0758Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0758_HARNESS_PATH);
const dir = process.env.F0758_APP_DIR;

const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const u = (id, over) => Object.assign({
  id, kind: id[0] === "R" ? "raft" : "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "engine", themes: [over && over.tributary ? over.tributary : "engine"],
  raft: "", members: [], depends_on: [], risk: "normal",
}, over);

const downstream = [];
for (let i = 1; i <= 14; i++) {
  const id = "f" + String(100 + i).padStart(4, "0");
  downstream.push(u(id, { tributary: "ops", depends_on: ["R0020"] }));
}

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "f0758-ac2", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0030", { tributary: "ui", state: "backlog" }),
        u("R0020", { tributary: "engine", state: "active", members: ["c0025", "c0026"], depends_on: ["f0030"], design_stage: "ready" }),
        u("c0025", { tributary: "engine", state: "active", raft: "R0020", depends_on: [] }),
        u("c0026", { tributary: "engine", state: "backlog", raft: "R0020", depends_on: ["c0025"] }),
        ...downstream,
      ],
    },
  },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0,
      themes: [{ id: "engine", project: "z-nile", title: "Engine", purpose: "Engine desc", counts: {}, workers: [], units: [] }],
    },
  },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
  "/api/item/R0020": {
    state: "ok",
    item: {
      id: "R0020", kind: "raft", title: "Engine Raft", project: "z-nile", state: "active",
      tributary: "engine", members: ["c0025", "c0026"], depends_on: ["f0030"], risk: "risky",
      design_stage: "ready", created: "2026-12-20", theme: "Raft theme prose for R0020.",
      cost: { tokens: 12345, usd: 0.42 }, design: [], extra: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
    },
  },
  "/api/item/c0025": {
    state: "ok",
    item: {
      id: "c0025", kind: "ticket", title: "Member Ticket", project: "z-nile", state: "active",
      tributary: "engine", raft: "R0020", members: [], depends_on: ["f0030"], risk: "normal",
      design_stage: "ready", created: "2026-12-21", problem: "Problem text c0025.", solution: "Solution text c0025.",
      design: [], extra: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {},
    },
  },
};

function nestedInteractive(html) {
  const bad = [];
  const isInt = tag => tag === "a" || tag === "button";
  function scan(n, ancestor) {
    if (n.tag && isInt(n.tag)) {
      if (ancestor) bad.push(n.tag + " inside " + ancestor);
      ancestor = n.tag;
    }
    for (const k of n.kids || []) scan(k, ancestor);
  }
  scan(H.parse(html), null);
  return bad;
}

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  h.click('[data-gp-open-trib="engine"]');
  await h.flush();
  h.click('.gp-raft-head[data-gp-open-id="R0020"]');
  for (let i = 0; i < 6; i++) await h.flush();

  const sp = h.elOf(".gv-sidepane");
  assert.equal(sp.getAttribute("data-sp-view"), "item", "raft click switches sidepane to item view");
  assert.equal(sp.getAttribute("data-selected"), "R0020", "sidepane selects R0020");
  assert.ok(h.registry.fetches.some(f => f.url === "/api/item/R0020"), "fetches /api/item/R0020");

  const rText = H.textOf(H.parse(sp.innerHTML));
  assert.ok(rText.includes("Theme"), "raft detail includes Theme heading");
  assert.ok(rText.includes("Raft theme prose for R0020."), "raft detail renders /api/item/R0020 theme prose");
  assert.ok(rText.includes("2026-12-20"), "raft detail renders created metadata");
  assert.ok(rText.includes("12,345") || rText.includes("12345"), "raft detail renders cost/tokens metadata");
  assert.deepEqual(sp.querySelectorAll("[data-gv-sp-tab]").map(e => e.getAttribute("data-gv-sp-tab")), ["summary", "design", "tests", "reviews", "diff"], "preserves 5 sidepane tabs");
  assert.ok(sp.querySelector('[data-slot="plan.sidepane-tabs"]'), "preserves plan.sidepane-tabs slot");
  assert.deepEqual(nestedInteractive(sp.innerHTML), [], "zero nested interactive elements in raft detail");

  // All 14 reverse unblocks are rendered without truncation.
  for (let i = 1; i <= 14; i++) {
    const id = "f" + String(100 + i).padStart(4, "0");
    assert.ok(sp.querySelector('[data-gv-jump="' + id + '"], [data-gp-open-id="' + id + '"]'), "reverse unblock " + id + " is rendered and clickable");
  }

  // Click member c0025 to navigate further.
  const mLink = sp.querySelector('a[href="#/ticket/c0025"], [data-gp-open-id="c0025"]');
  assert.ok(mLink, "raft detail links member c0025");
  h.click(mLink);
  for (let i = 0; i < 6; i++) await h.flush();

  const cSp = h.elOf(".gv-sidepane");
  assert.equal(cSp.getAttribute("data-selected"), "c0025", "member click navigates to c0025");
  const cText = H.textOf(H.parse(cSp.innerHTML));
  assert.ok(cText.includes("Problem text c0025."), "ticket detail shows Problem");
  assert.ok(cText.includes("Solution text c0025."), "ticket detail shows Solution");
  const raftBack = cSp.querySelector('.gp-rp-meta a[href="#/raft/R0020"], .gp-rp-meta [data-gp-open-id="R0020"]');
  assert.ok(raftBack, "ticket metadata links back to raft R0020");
  h.click(raftBack);
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "R0020", "clicking raft metadata link navigates back to R0020");

  // Navigate further via reverse unblock link.
  h.click('.gv-sidepane [data-gv-jump="f0114"], .gv-sidepane [data-gp-open-id="f0114"]');
  await h.flush();
  assert.equal(h.elOf(".gv-sidepane").getAttribute("data-selected"), "f0114", "clicking unblock link navigates to f0114");
})();
`
	runNodeScript(t, script, []string{
		"F0758_APP_DIR=" + appDir,
		"F0758_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC3_BackButtonRestoresTribAndScroll(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0758Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0758_HARNESS_PATH);
const dir = process.env.F0758_APP_DIR;

const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const u = (id, over) => Object.assign({
  id, kind: id[0] === "R" ? "raft" : "ticket", title: "Title " + id, project: "z-nile",
  state: "backlog", tributary: "engine", themes: [over && over.tributary ? over.tributary : "engine"],
  raft: "", members: [], depends_on: [], risk: "normal",
}, over);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, commit: "abc", sig: "f0758-ac3", withdrawn_cut: 0, dropped: 0,
      units: [
        u("f0030", { tributary: "ui", state: "backlog" }),
        u("R0020", { tributary: "engine", state: "active", members: ["c0025"], depends_on: ["f0030"] }),
        u("c0025", { tributary: "engine", state: "active", raft: "R0020", depends_on: [] }),
      ],
    },
  },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0,
      themes: [{ id: "engine", project: "z-nile", title: "Engine", purpose: "Engine desc", counts: {}, workers: [], units: [] }],
    },
  },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
  "/api/item/R0020": {
    state: "ok",
    item: { id: "R0020", kind: "raft", title: "Engine Raft", project: "z-nile", state: "active", tributary: "engine", members: ["c0025"], depends_on: ["f0030"], theme: "Theme R0020", design: [], extra: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} },
  },
  "/api/item/c0025": {
    state: "ok",
    item: { id: "c0025", kind: "ticket", title: "Member c0025", project: "z-nile", state: "active", tributary: "engine", raft: "R0020", members: [], depends_on: [], problem: "P", solution: "S", design: [], extra: [], guesses: [], reviews: [], refutes: [], open_human: [], rework: [], links: {} },
  },
};

(async () => {
  const h = H.loadPage({ dir, protocol: "http:", hash: "#/plan", live: true, now: NOW_MS, facts });
  await h.flush();

  h.click('[data-gp-open-trib="engine"]');
  await h.flush();
  const spEl = () => h.elOf(".gv-sidepane");
  spEl().scrollTop = 247;

  // Hop 1: trib -> raft R0020
  h.click('.gp-raft-head[data-gp-open-id="R0020"]');
  await h.flush();
  assert.equal(spEl().scrollTop, 0, "opening detail resets scrollTop to 0");
  const bodyHtml1 = spEl().querySelector(".gv-sp-body").innerHTML;
  const backIdx = bodyHtml1.indexOf('data-gp-act="back-to-trib"');
  const tabsIdx = bodyHtml1.indexOf("gv-sp-tabs");
  assert.ok(backIdx >= 0 && backIdx < tabsIdx, "Back button renders at the top above tabs");
  assert.ok(spEl().querySelector('[data-gp-act="back-to-trib"]').textContent.includes("engine"), "Back button names originating tributary engine");

  // Hop 2: raft R0020 -> member c0025 (including async /api/item/c0025 repaint)
  h.click('.gv-sidepane a[href="#/ticket/c0025"], .gv-sidepane [data-gp-open-id="c0025"]');
  for (let i = 0; i < 6; i++) await h.flush();
  assert.equal(spEl().getAttribute("data-selected"), "c0025", "multi-hop navigated to c0025");
  assert.equal(spEl().scrollTop, 0, "second hop keeps scrollTop at 0");
  const back2 = spEl().querySelector('[data-gp-act="back-to-trib"]');
  assert.ok(back2 && back2.textContent.includes("engine"), "Back button still points to engine after multi-hop and async fetch");

  // Back restores tributary list and exact saved scrollTop.
  h.click(back2);
  await h.flush();
  assert.equal(spEl().getAttribute("data-sp-view"), "trib", "Back returns to trib view");
  assert.equal(spEl().getAttribute("data-selected-trib"), "engine", "Back restores engine");
  assert.equal(spEl().getAttribute("data-selected"), "", "Back clears selected item id");
  assert.equal(spEl().scrollTop, 247, "Back restores exact previous scrollTop (247)");

  // Direct click from river clears originTrib (no Back button).
  h.click('.gv-river [data-node-id="f0030"] a[data-gv-link="ticket"]');
  await h.flush();
  assert.equal(spEl().getAttribute("data-selected"), "f0030");
  assert.equal(spEl().querySelector('[data-gp-act="back-to-trib"]'), null, "direct river click renders no Back button");

  // Close clears tributary selection and origin state.
  h.click('[data-gp-open-trib="engine"]');
  await h.flush();
  spEl().scrollTop = 120;
  h.click('[data-gv-act="close-sidepane"]');
  await h.flush();
  assert.equal(spEl().getAttribute("data-open"), "false");
  assert.equal(spEl().getAttribute("data-selected"), "");
  assert.equal(spEl().getAttribute("data-selected-trib"), "");

  // Escape from drill-down clears origin state so subsequent direct river click has no Back button.
  h.click('[data-gp-open-trib="engine"]');
  await h.flush();
  h.click('.gp-raft-head[data-gp-open-id="R0020"]');
  await h.flush();
  h.press("Escape");
  await h.flush();
  assert.equal(spEl().getAttribute("data-open"), "false", "Escape closes sidepane");
  h.click('.gv-river [data-node-id="f0030"] a[data-gv-link="ticket"]');
  await h.flush();
  assert.equal(spEl().querySelector('[data-gp-act="back-to-trib"]'), null, "after Escape, direct river click has no stale Back button");
})();
`
	runNodeScript(t, script, []string{
		"F0758_APP_DIR=" + appDir,
		"F0758_HARNESS_PATH=" + harnessPath,
	})
}

func TestAC4_ItemJSONServesRaftTheme(t *testing.T) {
	t.Parallel()
	_, _, repoRoot := f0758Env(t)
	goDir := filepath.Join(repoRoot, "z-nile", "go")
	tmp := t.TempDir()
	injected := filepath.Join(tmp, "f0758_theme_test.go")
	injectedSrc := `package trackerindex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"znile/internal/gittest"
	"znile/internal/statebus"
)

func TestF0758AcceptanceRaftTheme(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := gittest.Env(t)
	tmp := t.TempDir()
	origin := filepath.Join(tmp, "origin.git")
	repo := filepath.Join(tmp, "repo")
	gittest.Run(t, tmp, env, "init", "-q", "--bare", "-b", "main", origin)
	gittest.Run(t, tmp, env, "clone", "-q", origin, repo)

	write := func(rel, body string) {
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("z-nile/projects.toml", "[[project]]\nname = \"z-nile\"\nroot = \".trackers/z-nile\"\n")
	write(".trackers/z-nile/tributaries.toml", "[[tributary]]\nname = \"engine\"\npurpose = \"Engine\"\n")
	write(".trackers/z-nile/rafts/R0020/R0020.md", "---\nid: R0020\ntype: feature\ntitle: Engine raft\nslug: engine-raft\nissues: [f0021]\ntributary: engine\ndesign: ready\ncreated: 2026-12-20\nstatus: prepared\n---\n\n# R0020\n\n## Theme\nUnique raft theme text for f0758.\n")
	write(".trackers/z-nile/issues/f0021/f0021.md", "---\nid: f0021\ntype: feature\ntitle: Member issue\nslug: member-issue\nraft: R0020\ntributary: engine\ndesign: ready\ncreated: 2026-12-21\nstatus: prepared\n---\n\n# f0021\n\n## Problem\nP\n\n## Solution\nS\n")

	gittest.Run(t, repo, env, "add", "-A")
	gittest.Run(t, repo, env, "commit", "-qm", "seed raft theme fixture")
	gittest.Run(t, repo, env, "push", "-q", "-u", "origin", "main")

	idx := New(Config{RepoRoot: repo, Bus: &statebus.Bus{RepoRoot: repo, Remote: "origin", Env: env}, Env: env})
	rb, _, ok := idx.ItemJSON(ctx, "R0020")
	if !ok {
		t.Fatal("ItemJSON(R0020) returned ok=false")
	}
	var rEnv struct {
		Item map[string]any ` + "`" + `json:"item"` + "`" + `
	}
	if err := json.Unmarshal(rb, &rEnv); err != nil {
		t.Fatal(err)
	}
	if got, _ := rEnv.Item["theme"].(string); got != "Unique raft theme text for f0758." {
		t.Fatalf("R0020 theme = %q, want %q", got, "Unique raft theme text for f0758.")
	}

	ib, _, ok := idx.ItemJSON(ctx, "f0021")
	if !ok {
		t.Fatal("ItemJSON(f0021) returned ok=false")
	}
	var iEnv struct {
		Item map[string]any ` + "`" + `json:"item"` + "`" + `
	}
	if err := json.Unmarshal(ib, &iEnv); err != nil {
		t.Fatal(err)
	}
	if _, has := iEnv.Item["theme"]; has {
		t.Fatalf("f0021 unexpectedly carries theme key: %v", iEnv.Item["theme"])
	}
}
`
	if err := os.WriteFile(injected, []byte(injectedSrc), 0o600); err != nil {
		t.Fatalf("write injected test: %v", err)
	}
	virtual := filepath.Join(goDir, "internal", "trackerindex", "f0758_theme_test.go")
	overlayBytes, err := json.Marshal(map[string]map[string]string{
		"Replace": {virtual: injected},
	})
	if err != nil {
		t.Fatalf("marshal overlay: %v", err)
	}
	overlayPath := filepath.Join(tmp, "overlay.json")
	if err := os.WriteFile(overlayPath, overlayBytes, 0o600); err != nil {
		t.Fatalf("write overlay: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "-v", "-overlay", overlayPath, "-run", "^TestF0758AcceptanceRaftTheme$", "./internal/trackerindex")
	cmd.Dir = goDir
	cmd.Env = append(os.Environ(), "GOTELEMETRY=off", "GOTOOLCHAIN=local")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	if err != nil || !strings.Contains(out.String(), "--- PASS: TestF0758AcceptanceRaftTheme") {
		t.Fatalf("raft theme acceptance failed (%v):\n%s", err, out.String())
	}
}

func TestAC5_GoldETokensAndNoDomMeasurement(t *testing.T) {
	t.Parallel()
	appDir, harnessPath, _ := f0758Env(t)
	script := `
"use strict";
const assert = require("node:assert/strict");
const H = require(process.env.F0758_HARNESS_PATH);
const dir = process.env.F0758_APP_DIR;

const COLOUR_LIT = /(?:^|[^&\w/])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4})\b|\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\(/;
const PURPLE_NAME = /\b(?:purple|violet|indigo|magenta|fuchsia|lavender|orchid|plum)\b/i;

(async () => {
  const { page, live } = H.readApp(dir);
  for (const ban of ["getBoundingClientRect", "offsetHeight", "offsetTop", "clientHeight", "ResizeObserver"]) {
    assert.ok(!live.includes(ban), "live.js must not call " + ban);
  }
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(live), "live.js must not touch browser storage");

  const styleText = page.slice(page.indexOf("<style"), page.indexOf("</style>"));
  const rules = Array.from(styleText.matchAll(/([^{}]+)\{([^{}]*)\}/g))
    .map(m => [m[1].trim(), m[2]])
    .filter(([sel]) => /\.(gv|gp)-/.test(sel));
  for (const [sel, body] of rules) {
    assert.ok(!COLOUR_LIT.test(body), sel + " must use theme tokens, not literal colors");
    assert.ok(!PURPLE_NAME.test(body), sel + " must not name purple");
    assert.ok(!/\bopacity\s*:|\bfilter\s*:/.test(body), sel + " must not dim with opacity or filter");
  }

  const NOW_MS = Date.parse("2026-12-27T12:00:00Z");
  const facts = {
    "/api/state": { seq: 1, now: NOW_MS / 1000, workers: [], claims: [] },
    "/api/units": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, commit: "abc", sig: "f0758-ac5", withdrawn_cut: 0, dropped: 0, units: [] } },
    "/api/themes": { state: "ok", facts: { version: 1, at: NOW_MS / 1000, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [] } },
    "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_MS / 1000, run: "", scope: "", questions: [], projects: ["z-nile"], themes: [] } },
  };
  for (const proto of ["file:", "http:"]) {
    const h = H.loadPage({ dir, protocol: proto, hash: "#/plan", live: proto === "http:", now: NOW_MS, facts });
    await h.flush();
    assert.equal(h.doc.documentElement.getAttribute("data-theme"), "light", proto + " starts light");
    h.click('[data-act="theme"]');
    await h.flush();
    assert.equal(h.doc.documentElement.getAttribute("data-theme"), "dark", proto + " switches dark");
    assert.equal(h.registry.errors.length, 0, proto + " renders light/dark with zero errors");
  }
})();
`
	runNodeScript(t, script, []string{
		"F0758_APP_DIR=" + appDir,
		"F0758_HARNESS_PATH=" + harnessPath,
	})
}
