--!strict
-- c0865: God View sidepane width toggle button displays "Wide view" / "Normal view" with matching aria-labels
-- across item, tributary, and walkthrough sidepane views. Runs via Node using tests/tooling/app-page-harness.js.
local fixture = require("@tests/lib/fixture")
local nodecheck = require("@tests/lib/nodecheck")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local NODE_SCRIPT = [[
"use strict";
const assert = require("node:assert/strict");
const H = require(process.argv[2]);
const dir = process.argv[1];

const NOW_S = Math.floor(Date.parse("2026-12-28T12:00:00Z") / 1000);
const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": {
    state: "ok",
    facts: {
      version: 1,
      at: NOW_S,
      commit: "abc",
      sig: "c0865",
      dropped: 0,
      withdrawn_cut: 0,
      units: [
        {
          id: "f0040",
          kind: "ticket",
          title: "Expandable",
          project: "z-nile",
          state: "active",
          tributary: "ui",
          themes: ["ui"],
          raft: "",
          members: [],
          depends_on: [],
          risk: "normal",
        },
      ],
    },
  },
  "/api/themes": {
    state: "ok",
    facts: {
      version: 1,
      at: NOW_S,
      live: true,
      approvalsScope: "",
      commit: "abc",
      dropped: 0,
      themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", units: [] }],
    },
  },
  "/api/approvals": {
    state: "ok",
    facts: {
      version: 2,
      at: NOW_S,
      run: "r",
      scope: "",
      projects: ["z-nile"],
      themes: [
        {
          id: "ui",
          project: "z-nile",
          title: "UI",
          purpose: "UI",
          rafts: [
            {
              id: "f0040",
              title: "Expandable",
              single: true,
              themes: ["ui"],
              tickets: [
                {
                  id: "f0040",
                  title: "Expandable",
                  hash: "h1",
                  why: "waiting",
                  place: "origin/main",
                  idea: { problem: "P", solution: "S" },
                  design: [],
                  extra: [],
                  guesses: [],
                  reviews: [],
                  links: {},
                },
              ],
            },
          ],
        },
      ],
      questions: [],
    },
  },
  "/api/item/f0040": {
    state: "ok",
    item: {
      id: "f0040",
      kind: "ticket",
      title: "Expandable",
      project: "z-nile",
      state: "active",
      tributary: "ui",
      members: [],
      depends_on: [],
      design: [],
      extra: [],
      specs: [],
      guesses: [],
      reviews: [],
      refutes: [],
      open_human: [],
      rework: [],
      links: {},
    },
  },
};

function assertNoOldLabel(viewName, btn) {
  const html = btn.outerHTML;
  for (const old of ["Expand 60%", "Default width", "60% width"]) {
    assert.ok(!html.includes(old), viewName + ": button must not contain '" + old + "', got " + html);
  }
}

async function assertToggleLabels(viewName, h, expectedView) {
  const sp = () => h.elOf(".gv-sidepane");
  const btn = () => h.elOf('[data-gv-act="toggle-sidepane-width"]');

  assert.equal(sp().getAttribute("data-open"), "true", viewName + ": sidepane must be open");
  assert.equal(sp().getAttribute("data-sp-view"), expectedView, viewName + ": unexpected data-sp-view");
  assert.equal(sp().getAttribute("data-expanded"), "false", viewName + ": starts collapsed");
  assert.equal(btn().getAttribute("data-k"), "gv-sp-expand", viewName + ": keeps data-k");
  assert.equal(btn().getAttribute("aria-pressed"), "false", viewName + ": starts aria-pressed=false");
  assert.equal(btn().textContent.trim(), "Wide view", viewName + ": collapsed label");
  assert.equal(btn().getAttribute("aria-label"), "Switch side pane to wide view", viewName + ": collapsed aria-label");
  assertNoOldLabel(viewName + " (collapsed)", btn());

  h.click('[data-gv-act="toggle-sidepane-width"]');
  await h.flush();
  assert.equal(sp().getAttribute("data-expanded"), "true", viewName + ": expands on click");
  assert.equal(btn().getAttribute("data-k"), "gv-sp-expand", viewName + ": keeps data-k expanded");
  assert.equal(btn().getAttribute("aria-pressed"), "true", viewName + ": expanded aria-pressed=true");
  assert.equal(btn().textContent.trim(), "Normal view", viewName + ": expanded label");
  assert.equal(btn().getAttribute("aria-label"), "Switch side pane to normal view", viewName + ": expanded aria-label");
  assertNoOldLabel(viewName + " (expanded)", btn());

  h.click('[data-gv-act="toggle-sidepane-width"]');
  await h.flush();
  assert.equal(sp().getAttribute("data-expanded"), "false", viewName + ": collapses on second click");
  assert.equal(btn().getAttribute("aria-pressed"), "false", viewName + ": collapsed again aria-pressed=false");
  assert.equal(btn().textContent.trim(), "Wide view", viewName + ": collapsed again label");
  assert.equal(btn().getAttribute("aria-label"), "Switch side pane to wide view", viewName + ": collapsed again aria-label");
  assertNoOldLabel(viewName + " (collapsed again)", btn());
  assert.deepEqual(h.registry.errors, [], viewName + ": unexpected page errors");
}

(async () => {
  const hItem = H.loadPage({ dir, protocol: "http:", hash: "#/ticket/f0040", live: true, now: NOW_S * 1000, facts });
  await hItem.flush();
  await assertToggleLabels("item", hItem, "item");

  const hTrib = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_S * 1000, facts });
  await hTrib.flush();
  hTrib.click("[data-gp-open-trib]");
  await hTrib.flush();
  await assertToggleLabels("tributary", hTrib, "trib");

  const hWalk = H.loadPage({ dir, protocol: "http:", hash: "#/god", live: true, now: NOW_S * 1000, facts });
  await hWalk.flush();
  hWalk.click('[data-gp-act="open-walkthrough"]');
  await hWalk.flush();
  await assertToggleLabels("walkthrough", hWalk, "walkthrough");
})().catch((err) => {
  console.error(err && err.stack ? err.stack : String(err));
  process.exit(1);
});
]]

return t.spec("c0865 sidepane wide view label", function(it)
	it(
		"sidepane width toggle shows Wide view when collapsed and Normal view when expanded with matching aria-labels across item, tributary, and walkthrough views",
		function()
			if not nodecheck.ok() then
				t.assert(true, "node unavailable")
				return
			end
			local home = fixture.physical(".") :: string
			local r = process.exec("node", {
				"-e",
				NODE_SCRIPT,
				`{home}/app`,
				`{home}/tests/tooling/app-page-harness.js`,
			})
			t.assert(r.ok, `sidepane wide view label check failed:\n{r.stdout}{r.stderr}`)
		end
	)
end)
