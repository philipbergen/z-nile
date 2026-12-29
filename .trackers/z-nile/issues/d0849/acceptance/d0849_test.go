package d0849accept

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"znile/internal/questions"
)

type parsedOption struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Cost        string   `json:"cost"`
	Description string   `json:"description"`
	Details     []string `json:"details"`
}

type parsedSection struct {
	Key     string         `json:"key"`
	Heading string         `json:"heading"`
	Prompt  string         `json:"prompt"`
	Options []parsedOption `json:"options"`
	Answer  string         `json:"answer"`
}

type parsedDoc struct {
	SHA256   string          `json:"sha256"`
	Sections []parsedSection `json:"sections"`
	Answered bool            `json:"answered"`
}

func parseViaJSON(t *testing.T, raw string) parsedDoc {
	t.Helper()
	doc := questions.Parse(raw)
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal ParsedDoc: %v", err)
	}
	var out parsedDoc
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal ParsedDoc: %v", err)
	}
	return out
}

func repoRoot(t *testing.T) string {
	t.Helper()
	if r := os.Getenv("D0849_REPO_ROOT"); r != "" {
		return r
	}
	if r := os.Getenv("ZN_ROOT"); r != "" {
		return r
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func TestAC1_ParseRestrictsOptionsToAlternativesSubsection(t *testing.T) {
	t.Parallel()

	r0319 := strings.Join([]string{
		"## Q1",
		"Status summary for `R0319` (`c0524`).",
		"",
		"### Observed evidence",
		"- **Rebuilt `trace.md`**: verified for current head.",
		"- **`./zn trace R0319 --check`**: exit `0`.",
		"- **Clean tree**: pushed to origin.",
		"",
		"### Alternatives",
		"- **Option A (Recommended)**: Approve and land directly.",
		"  - *Trade-off*: Lands in one pass.",
		"- **Option B**: Start a follow-up session.",
		"  - *Trade-off*: One extra session.",
		"- **Option C**: Inspect commit first.",
		"  - *Trade-off*: Extra manual review.",
		"",
		"### Recommendation",
		"Choose Option A.",
	}, "\n") + "\n"

	doc := parseViaJSON(t, r0319)
	if len(doc.Sections) != 1 {
		t.Fatalf("got %d sections, want 1", len(doc.Sections))
	}
	sec := doc.Sections[0]
	if len(sec.Options) != 3 {
		t.Fatalf("got %d options, want 3: %+v", len(sec.Options), sec.Options)
	}
	if sec.Options[0].Key != "Option A (Recommended)" || sec.Options[1].Key != "Option B" || sec.Options[2].Key != "Option C" {
		t.Fatalf("unexpected option keys: %+v", sec.Options)
	}
	for _, want := range []string{"### Observed evidence", "Rebuilt `trace.md`", "./zn trace R0319 --check", "Clean tree", "### Recommendation", "Choose Option A."} {
		if !strings.Contains(sec.Prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, sec.Prompt)
		}
	}
	if strings.Contains(sec.Prompt, "### Alternatives") {
		t.Fatalf("dangling ### Alternatives heading left in prompt:\n%s", sec.Prompt)
	}

	// Headingless legacy sections keep working.
	legacy := "## Q1: Port strategy\nPick one.\n- **Dynamic** (cost: low): ephemeral\n- **Fixed** (cost: high): static\n## Q2: Confirm\n- Option A (cost: small)\n- Option B:\n"
	ld := parseViaJSON(t, legacy)
	if len(ld.Sections) != 2 || len(ld.Sections[0].Options) != 2 || len(ld.Sections[1].Options) != 2 {
		t.Fatalf("legacy parse broken: %+v", ld.Sections)
	}
	if ld.Sections[0].Options[0].Key != "Dynamic" || ld.Sections[0].Options[0].Cost != "low" {
		t.Fatalf("legacy Q1 opt 0 changed: %+v", ld.Sections[0].Options[0])
	}

	// Summary bullet before ### Alternatives, singular ### Option A heading, and fenced code block.
	mixed := strings.Join([]string{
		"## Q1: Tricky",
		"- **Summary note**: must stay in prompt.",
		"",
		"### Option A — Not a container",
		"- **Evidence item**: must stay in prompt.",
		"",
		"```markdown",
		"### Alternatives",
		"- **Fake fenced option**: must stay in prompt.",
		"```",
		"",
		"### Concrete alternatives and trade-offs",
		"- **Real A**: chosen path.",
		"- **Real B**: backup path.",
	}, "\n") + "\n"

	md := parseViaJSON(t, mixed)
	if len(md.Sections) != 1 || len(md.Sections[0].Options) != 2 {
		t.Fatalf("mixed parse got options %+v, want 2 (Real A, Real B)", md.Sections)
	}
	if md.Sections[0].Options[0].Key != "Real A" || md.Sections[0].Options[1].Key != "Real B" {
		t.Fatalf("mixed parse wrong keys: %+v", md.Sections[0].Options)
	}
	for _, want := range []string{"Summary note", "### Option A — Not a container", "Evidence item", "Fake fenced option"} {
		if !strings.Contains(md.Sections[0].Prompt, want) {
			t.Fatalf("mixed prompt missing %q:\n%s", want, md.Sections[0].Prompt)
		}
	}

	// ### Options heading also works.
	optsDoc := parseViaJSON(t, "## Q1: Pick\n### Options\n- **One**: first\n- **Two**: second\n")
	if len(optsDoc.Sections) != 1 || len(optsDoc.Sections[0].Options) != 2 {
		t.Fatalf("### Options parse failed: %+v", optsDoc.Sections)
	}
}

func TestAC2_ParsePreservesOptionDescriptionAndDetails(t *testing.T) {
	t.Parallel()

	raw := strings.Join([]string{
		"## Q1: Decide",
		"Pick one.",
		"",
		"### Alternatives",
		"- **Option A (Recommended)**: Run `./zn approve c0524` now.",
		"  - *Trade-off*: Lands in one pass.",
		"",
		"  - *Follow-up*: Zero extra sessions.",
		"- **Dynamic** (cost: low): ephemeral port",
		"- Option A (cost: small): fast path",
		"- Option C (Recommended): non-bold option",
		"- Option B:",
		"1. **Numbered one**: numbered desc",
		"   - *Pros*: works in numbered lists.",
		"",
		"Trailing note stays in prompt.",
		"### Recommendation",
		"Use Option A.",
	}, "\n") + "\n"

	doc := parseViaJSON(t, raw)
	if len(doc.Sections) != 1 {
		t.Fatalf("got %d sections, want 1", len(doc.Sections))
	}
	sec := doc.Sections[0]
	if len(sec.Options) != 6 {
		t.Fatalf("got %d options, want 6: %+v", len(sec.Options), sec.Options)
	}

	a := sec.Options[0]
	if a.Key != "Option A (Recommended)" || a.Description != "Run `./zn approve c0524` now." {
		t.Fatalf("unexpected Option A: %+v", a)
	}
	if len(a.Details) != 2 || a.Details[0] != "*Trade-off*: Lands in one pass." || a.Details[1] != "*Follow-up*: Zero extra sessions." {
		t.Fatalf("unexpected Option A details: %+v", a.Details)
	}

	dyn := sec.Options[1]
	if dyn.Key != "Dynamic" || dyn.Cost != "low" || dyn.Description != "ephemeral port" {
		t.Fatalf("unexpected Dynamic option: %+v", dyn)
	}

	oa := sec.Options[2]
	if oa.Key != "Option A" || oa.Cost != "small" || oa.Description != "fast path" {
		t.Fatalf("unexpected Option A (cost: small): %+v", oa)
	}

	oc := sec.Options[3]
	if oc.Cost != "" || oc.Description != "non-bold option" || !strings.Contains(oc.Key, "Option C") {
		t.Fatalf("unexpected Option C (Recommended): %+v", oc)
	}

	ob := sec.Options[4]
	if ob.Key != "Option B" || ob.Description != "" || len(ob.Details) != 0 {
		t.Fatalf("unexpected Option B: %+v", ob)
	}

	num := sec.Options[5]
	if num.Key != "Numbered one" || num.Description != "numbered desc" || len(num.Details) != 1 || num.Details[0] != "*Pros*: works in numbered lists." {
		t.Fatalf("unexpected numbered option: %+v", num)
	}

	if strings.Contains(sec.Prompt, "*Trade-off*") || strings.Contains(sec.Prompt, "*Pros*") {
		t.Fatalf("option detail bullets leaked into prompt:\n%s", sec.Prompt)
	}
	if !strings.Contains(sec.Prompt, "Trailing note stays in prompt.") || !strings.Contains(sec.Prompt, "Use Option A.") {
		t.Fatalf("trailing text lost from prompt:\n%s", sec.Prompt)
	}

	// Verify omitempty on empty description/details.
	rawJSON, err := json.Marshal(questions.Parse("## Q1\n- Option B:\n").Sections[0].Options[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), `"description"`) || strings.Contains(string(rawJSON), `"details"`) {
		t.Fatalf("expected description and details omitted when empty, got %s", rawJSON)
	}

	// Verify ApplyAnswers + IsUnanswered compatibility using opt.Key.
	answered, err := questions.ApplyAnswers(raw, []questions.AnswerInput{{Key: "Q1", Choice: a.Key}})
	if err != nil {
		t.Fatalf("ApplyAnswers failed: %v", err)
	}
	if questions.IsUnanswered(answered) {
		t.Fatalf("expected document answered after applying %q", a.Key)
	}
}

func TestAC3_OwnerQuestionFormRendersSafeMarkdownAndOptionDetails(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	appDir := os.Getenv("D0849_APP_DIR")
	if appDir == "" {
		appDir = filepath.Join(root, "z-nile", "app")
	}
	harnessPath := os.Getenv("D0849_HARNESS_PATH")
	if harnessPath == "" {
		harnessPath = filepath.Join(root, "z-nile", "tests", "tooling", "app-page-harness.js")
	}

	js := `
"use strict";
const vm = require("vm");
const H = require(process.env.HARNESS);
const dir = process.env.APP_DIR;
const NOW_MS = Date.parse("2026-12-28T12:00:00Z");
const NOW_S = NOW_MS / 1000;
const SECRET = "b2".repeat(32);
const HOSTILE = '"><img src=x onerror=1>';
const QHASH1 = "5".repeat(64);
const QHASH2 = "6".repeat(64);

const facts = {
  "/api/state": { seq: 1, now: NOW_S, workers: [], claims: [] },
  "/api/units": { state: "ok", facts: { version: 1, at: NOW_S, commit: "abc", sig: "s1", withdrawn_cut: 0, dropped: 0, units: [
    { id: "c0003", kind: "ticket", title: "Q ticket", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", design_stage: "ready", has_questions: true },
    { id: "c0004", kind: "ticket", title: "Free Q", project: "z-nile", state: "backlog", tributary: "ui", themes: ["ui"], raft: "", members: [], depends_on: [], risk: "normal", design_stage: "ready", has_questions: true }
  ]}},
  "/api/themes": { state: "ok", facts: { version: 1, at: NOW_S, live: true, approvalsScope: "", commit: "abc", dropped: 0, themes: [{ id: "ui", project: "z-nile", title: "UI", purpose: "UI", counts: {}, workers: [], units: [] }] } },
  "/api/approvals": { state: "ok", facts: { version: 2, at: NOW_S, run: "r1", scope: "", projects: ["z-nile"], themes: [], questions: [
    {
      id: "c0003", title: "Pick option", project: "z-nile", tributary: "ui", source: "dispatch",
      path: ".cache/dispatch/c0003/questions.md", sha256: QHASH1, answered: false,
      raw: "raw unused",
      sections: [{
        key: "Q1",
        heading: "Q1",
        prompt: "Intro with ` + "`code`" + ` and [ext](https://example.com/x) " + HOSTILE + "\n\n### Observed evidence\n- **Bullet one**: exit ` + "`0`" + `",
        options: [
          {
            key: "Option A (Recommended)",
            label: "Option A ` + "`fast`" + ` " + HOSTILE,
            cost: "",
            description: "Run ` + "`./zn approve c0524`" + ` " + HOSTILE,
            details: ["*Trade-off*: Lands in one pass " + HOSTILE]
          },
          { key: "Legacy", label: "Legacy", cost: "low" }
        ]
      }]
    },
    {
      id: "c0004", title: "Free text", project: "z-nile", tributary: "ui", source: "tracker",
      path: ".trackers/z-nile/issues/c0004/questions.md", sha256: QHASH2, answered: false,
      raw: "### Context\n- **Item** with ` + "`raw-code`" + ` " + HOSTILE,
      sections: []
    }
  ]}}
};

const posts = [];
const h = H.loadPage({ dir, protocol: "http:", hash: "#/god#t=" + SECRET, live: false, facts });
h.box.Date = class extends Date { constructor(...a) { super(...(a.length ? a : [NOW_MS])); } static now() { return NOW_MS; } };
h.box.fetch = function(u, init) {
  const method = ((init && init.method) || "GET").toUpperCase();
  if (method === "POST") {
    posts.push({ url: u, headers: (init && init.headers) || {}, body: JSON.parse(init.body) });
    return Promise.resolve({ ok: true, status: 200, headers: { get: () => "application/json" }, text: () => Promise.resolve('{"ok":true}'), json: () => Promise.resolve({ ok: true }) });
  }
  const body = JSON.stringify(facts[u] || {});
  return Promise.resolve({ ok: true, status: 200, headers: { get: () => "application/json" }, text: () => Promise.resolve(body), json: () => Promise.resolve(JSON.parse(body)) });
};
const { live } = H.readApp(dir);
vm.runInContext(live, h.box, { filename: "live.js" });

function fail(msg) { console.error("FAIL: " + msg); process.exit(1); }
function nestedInteractive(node, inside) {
  if (!node || node.nodeType === 3) return [];
  const isI = node.tag === "a" || node.tag === "button";
  const out = isI && inside ? [inside + " > " + node.tag] : [];
  for (const k of node.kids || []) out.push(...nestedInteractive(k, isI ? node.tag : inside));
  return out;
}

(async () => {
  await h.flush();
  const c3 = h.all('.gv-outbox [data-outbox-id="c0003"] a[data-gv-link]')[0];
  if (c3) { h.click(c3); await h.flush(); }
  const sp = h.all(".gv-sidepane")[0];
  if (!sp) fail("sidepane missing");
  const html1 = sp.innerHTML;
  if (!/<h[3-6]>Observed evidence<\/h[3-6]>/.test(html1)) fail("prompt ### heading not rendered as heading tag: " + html1);
  if (!html1.includes("<code>code</code>") || !html1.includes("<code>0</code>")) fail("prompt code spans not rendered: " + html1);
  if (!html1.includes("<ul><li><strong>Bullet one</strong>")) fail("prompt bold bullet list not rendered: " + html1);
  if (html1.includes("### Observed evidence")) fail("raw ### heading leaked into prompt: " + html1);
  if (html1.includes("<img src=x")) fail("XSS payload not escaped in multi-option form: " + html1);

  const btnA = h.all('[data-q-key="Q1"][data-q-choice="Option A (Recommended)"]')[0];
  if (!btnA) fail("Option A button missing");
  if (!btnA.innerHTML.includes("<code>fast</code>")) fail("option label markdown not rendered: " + btnA.innerHTML);
  if (!btnA.innerHTML.includes("<code>./zn approve c0524</code>")) fail("option description markdown not rendered: " + btnA.innerHTML);
  if (!btnA.innerHTML.includes("<em>Trade-off</em>")) fail("option detail italic markdown not rendered: " + btnA.innerHTML);
  if (btnA.innerHTML.includes("*Trade-off*")) fail("raw *Trade-off* markdown leaked: " + btnA.innerHTML);
  if (/<strong[^>]*>[\s\S]*<div class="md"/.test(btnA.innerHTML)) fail("block <div class=md> nested inside <strong>: " + btnA.innerHTML);
  const nested = nestedInteractive(H.parse(btnA.innerHTML), "button");
  if (nested.length) fail("nested interactive element in option-card: " + JSON.stringify(nested));

  const btnLegacy = h.all('[data-q-key="Q1"][data-q-choice="Legacy"]')[0];
  if (!btnLegacy || !btnLegacy.innerHTML.includes("cost: low")) fail("legacy option without description/details broke");

  h.click(btnA);
  const btnAPressed = h.all('[data-q-key="Q1"][data-q-choice="Option A (Recommended)"]')[0];
  if (!btnAPressed || btnAPressed.getAttribute("aria-pressed") !== "true") fail("option selection aria-pressed failed");
  const sub = h.all('[data-owner-act="answer-submit"]')[0];
  if (!sub) fail("submit button missing");
  h.click(sub);
  await h.flush();
  const ansPost = posts.find(p => p.url === "/api/answer");
  if (!ansPost || ansPost.headers["X-Zn-Token"] !== SECRET || ansPost.body.answers[0].choice !== "Option A (Recommended)") {
    fail("POST /api/answer mismatch: " + JSON.stringify(ansPost));
  }

  // Free-text fallback q.raw markdown rendering
  const c4 = h.all('.gv-outbox [data-outbox-id="c0004"] a[data-gv-link]')[0];
  if (!c4) fail("c0004 outbox link missing");
  h.click(c4);
  await h.flush();
  const html2 = h.all(".gv-sidepane")[0].innerHTML;
  if (!/<h[3-6]>Context<\/h[3-6]>/.test(html2) || !html2.includes("<code>raw-code</code>") || !html2.includes("<ul><li><strong>Item</strong>")) {
    fail("free-text q.raw markdown not rendered: " + html2);
  }
  if (html2.includes("### Context") || html2.includes("<img src=x")) {
    fail("free-text q.raw leaked raw heading or XSS: " + html2);
  }
})().catch(e => { console.error(e && e.stack ? e.stack : e); process.exit(1); });
`

	cmd := exec.Command("node", "-e", js)
	cmd.Env = append(os.Environ(), "APP_DIR="+appDir, "HARNESS="+harnessPath)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Run(); err != nil {
		t.Fatalf("node AC3 failed: %v\n%s", err, buf.String())
	}
}

func TestAC4_ExistingQuestionRegressionsGreen(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	appDir := os.Getenv("D0849_APP_DIR")
	if appDir == "" {
		appDir = filepath.Join(root, "z-nile", "app")
	}

	c1 := exec.Command("node", filepath.Join(root, "z-nile", "tests", "acceptance", "f0482", "app-owner-ui.node.js"), appDir)
	if out, err := c1.CombinedOutput(); err != nil {
		t.Fatalf("f0482 app-owner-ui.node.js failed: %v\n%s", err, out)
	}

	c2 := exec.Command("node", "--test", filepath.Join(root, "z-nile", "tests", "acceptance", "f0580", "approvals.test.mjs"))
	c2.Env = append(os.Environ(), "ZN_APP_DIR="+appDir)
	if out, err := c2.CombinedOutput(); err != nil {
		t.Fatalf("f0580 approvals.test.mjs failed: %v\n%s", err, out)
	}

	c3 := exec.Command("go", "test", "-count=1", "./internal/questions")
	c3.Dir = filepath.Join(root, "z-nile", "go")
	if out, err := c3.CombinedOutput(); err != nil {
		t.Fatalf("go test ./internal/questions failed: %v\n%s", err, out)
	}
}
