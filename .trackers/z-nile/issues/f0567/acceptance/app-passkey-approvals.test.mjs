import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const appDir = process.env.ZN_APP_DIR
  ? path.resolve(process.env.ZN_APP_DIR)
  : path.resolve(process.cwd(), "app");
const repoRoot = path.resolve(appDir, "..", "..");
const testsDir = path.resolve(appDir, "..", "tests");

const page = fs.readFileSync(path.join(appDir, "index.html"), "utf8");
const code = fs.readFileSync(path.join(appDir, "live.js"), "utf8");
const escLine = /const esc = (s => String\(s == null[^\n]*);\n/.exec(page);
assert.ok(escLine, "index.html must define esc");
const esc = eval(escLine[1]);

const SECRET = "a4".repeat(32);
const HASH1 = "1".repeat(64);
const HOSTILE = '"><img src=x onerror=1><script>alert(1)</script>';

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

function loadLiveModule() {
  const box = {
    console,
    URL,
    Uint8Array,
    ArrayBuffer,
    TextEncoder,
    TextDecoder,
    btoa,
    atob,
    location: { protocol: "file:", hash: "", href: "file:///app/index.html" },
    document: {
      getElementById: () => null,
      querySelector: () => null,
      querySelectorAll: () => [],
      head: { appendChild() {} },
      body: { appendChild() {} },
      createElement: () => ({ textContent: "", innerHTML: "", dataset: {}, setAttribute() {} }),
      addEventListener() {},
    },
  };
  vm.createContext(box);
  vm.runInContext(code, box);
  assert.ok(box.LiveApp, "live.js must export LiveApp");
  return box.LiveApp;
}

function makeEnv() {
  return {
    esc,
    mono: (s) => '<span class="mono">' + esc(s) + "</span>",
    ic: (n) => '<svg class="' + n + '"/>',
    fmtDur: (ms) => Math.floor(ms / 1000) + " s",
    ptTime: () => "00:00:00",
    pl: (n, w) => n + " " + w + (n === 1 ? "" : "s"),
    WSTATE: {
      working: ["c-ok", "spark", "Working"],
      idle: ["c-trib", "moon", "Idle"],
      lost: ["c-risky", "alert", "Lost"],
    },
  };
}

const childTestEnv = (extra = {}) => {
  const { NODE_TEST_CONTEXT: _drop, ...base } = process.env;
  return { ...base, ZN_APP_DIR: appDir, ...extra };
};

test("AC3.1: index.html deletes approvals.passkey mock block and provisional flag, and app-surfaces + f0580/approvals pass", () => {
  assert.ok(
    !page.includes('data-mock="approvals.passkey"'),
    "index.html must delete <script data-mock=\"approvals.passkey\">",
  );
  const rowMatch = /\{\s*id:\s*"approvals\.passkey"[^\n]*\}/.exec(page);
  assert.ok(rowMatch, "index.html must keep approvals.passkey row in SURFACES");
  assert.ok(rowMatch[0].includes('owner: "f0567"'), "approvals.passkey row must keep owner f0567");
  assert.ok(!rowMatch[0].includes("provisional"), "approvals.passkey row must drop layout: provisional once live (matching f0565)");

  const out = execFileSync(
    process.execPath,
    [path.join(testsDir, "tooling", "app-surfaces.node.js"), appDir, repoRoot],
    { encoding: "utf8" },
  );
  assert.equal(out.trim(), "ok", "app-surfaces.node.js must pass");

  const f0580Approvals = path.join(testsDir, "acceptance", "f0580", "approvals.test.mjs");
  if (fs.existsSync(f0580Approvals)) {
    const apOut = execFileSync(process.execPath, ["--test", f0580Approvals], {
      env: childTestEnv(),
      encoding: "utf8",
    });
    assert.match(apOut, /^(?:#|ℹ) pass [1-9]/m, "f0580/approvals.test.mjs must execute and pass non-vacuously");
  }
});

test("AC3.2: LiveApp.b64uEncode and LiveApp.b64uDecode round-trip cleanly and reject invalid input", () => {
  const LiveApp = loadLiveModule();
  assert.equal(typeof LiveApp.b64uEncode, "function", "LiveApp.b64uEncode must be exported");
  assert.equal(typeof LiveApp.b64uDecode, "function", "LiveApp.b64uDecode must be exported");

  const sample = new Uint8Array([0, 1, 2, 251, 252, 253, 254, 255, 62, 63]);
  const enc = LiveApp.b64uEncode(sample);
  assert.ok(!enc.includes("=") && !enc.includes("+") && !enc.includes("/"), "must be unpadded base64url: " + enc);
  const dec = LiveApp.b64uDecode(enc);
  assert.deepEqual(Array.from(dec), Array.from(sample), "round-trip bytes must match");
  assert.deepEqual(Array.from(LiveApp.b64uDecode(LiveApp.b64uEncode(sample.buffer))), Array.from(sample), "ArrayBuffer input must encode cleanly");
  assert.throws(() => LiveApp.b64uDecode("not!valid*b64u"), "invalid base64url chars must throw");
  assert.throws(() => LiveApp.b64uDecode("abc="), "padded base64url must throw");
});

test("AC3.3: Pure R.passkey covers every state, escapes hostile labels, and exposes zero enrol/remove/policy controls", () => {
  const LiveApp = loadLiveModule();
  const R = LiveApp.make(makeEnv());
  assert.ok(R.passkey && typeof R.passkey.panel === "function", "R.passkey.panel must exist");

  const keys = [{ id: "key-1", label: "YubiKey " + HOSTILE, alg: -7, created: "2026-12-14T16:30:00Z" }];
  const cases = [
    {
      name: "summary-list-view",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: true, ticketId: null },
      wantState: "summary",
      wantAct: false,
      wantText: "Signed-only",
    },
    {
      name: "optional-empty",
      opts: { webauthn: { state: "absent", signed_only: false, keys: [] }, hasOwner: true, ticketId: "c0001" },
      wantState: "optional",
      wantAct: false,
      wantText: "one-click",
    },
    {
      name: "optional-with-key",
      opts: { webauthn: { state: "ok", signed_only: false, keys }, hasOwner: true, ticketId: "c0001" },
      wantState: "optional",
      wantAct: false,
      wantText: "./zn signer policy --signed-only on",
    },
    {
      name: "unreadable",
      opts: { webauthn: { state: "unreadable", signed_only: true, why: "bad " + HOSTILE, keys: [] }, hasOwner: true, ticketId: "c0001" },
      wantState: "unreadable",
      wantAct: false,
      wantText: "fail closed",
    },
    {
      name: "no-keys",
      opts: { webauthn: { state: "ok", signed_only: true, keys: [] }, hasOwner: true, ticketId: "c0001" },
      wantState: "no-keys",
      wantAct: false,
      wantText: "./zn signer enrol",
    },
    {
      name: "readonly",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: false, ticketId: "c0001" },
      wantState: "readonly",
      wantAct: false,
      wantText: "./zn app --owner",
    },
    {
      name: "wrong-host",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "127.0.0.1", port: "8123", hasWebAuthn: true, ticketId: "c0001" },
      wantState: "wrong-host",
      wantAct: false,
      wantText: "localhost",
    },
    {
      name: "unsupported",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: false, ticketId: "c0001" },
      wantState: "unsupported",
      wantAct: false,
      wantText: "navigator.credentials.get",
    },
    {
      name: "idle",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: true, phase: "idle", ticketId: "c0001" },
      wantState: "idle",
      wantAct: true,
      wantText: "Approve with passkey",
    },
    {
      name: "prompt",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: true, phase: "prompt", ticketId: "c0001" },
      wantState: "prompt",
      wantAct: true,
      wantText: "Touch your security key",
    },
    {
      name: "cancelled",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: true, phase: "cancelled", ticketId: "c0001" },
      wantState: "cancelled",
      wantAct: true,
      wantText: "nothing was signed",
    },
    {
      name: "signed",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: true, phase: "signed", signer: "key-1", ticketId: "c0001", landed: true, raft: "R0001" },
      wantState: "signed",
      wantAct: false,
      wantText: "Signed",
    },
    {
      name: "error",
      opts: { webauthn: { state: "ok", signed_only: true, keys }, hasOwner: true, hostname: "localhost", hasWebAuthn: true, phase: "error", err: "bad sig " + HOSTILE, ticketId: "c0001" },
      wantState: "error",
      wantAct: true,
      wantText: "Try again",
    },
  ];

  for (const c of cases) {
    const html = R.passkey.panel(c.opts);
    assert.ok(html.includes(`data-pk="${c.wantState}"`), `${c.name}: expected data-pk="${c.wantState}" in ${html}`);
    assert.ok(html.toLowerCase().includes(c.wantText.toLowerCase()), `${c.name}: expected ${c.wantText} in ${html}`);
    assert.ok(!html.includes("<script>alert(1)"), `${c.name}: hostile markup leaked unescaped`);
    assert.ok(!html.includes("<img src=x onerror"), `${c.name}: hostile img leaked unescaped`);
    assert.deepEqual(interactiveNesting(html), [], `${c.name}: nested interactive elements`);
    assert.ok(!/data-owner-act="(?:enrol|enroll|remove-key|toggle-signed)/i.test(html), `${c.name}: must not expose enrol/remove/policy-toggle buttons`);
    const hasAct = html.includes("data-owner-act=");
    assert.equal(hasAct, c.wantAct, `${c.name}: data-owner-act presence ${hasAct} !== ${c.wantAct}`);
  }
});

test("AC3.4: Interactive signed-only WebAuthn flow (challenge -> credentials.get -> approve, cancel, 403, 401, default one-click)", async () => {
  const makeFixtureApprovals = (signedOnly) => ({
    state: "ok",
    webauthn: {
      state: "ok",
      signed_only: signedOnly,
      require_uv: false,
      rp_id: "localhost",
      keys: [{ id: "key-1", label: "YubiKey 5C", alg: -7, created: "2026-12-14T16:30:00Z" }],
    },
    facts: {
      version: 2,
      at: 1000,
      run: "r1",
      scope: "",
      questions: [],
      projects: ["z-nile"],
      themes: [
        {
          id: "alpha",
          project: "z-nile",
          title: "Alpha",
          purpose: "",
          rafts: [
            {
              id: "R0001",
              title: "Raft 1",
              single: true,
              themes: ["alpha"],
              tickets: [
                {
                  id: "c0001",
                  title: "Passkey target",
                  hash: HASH1,
                  why: "no approval",
                  place: "origin/main",
                  idea: { problem: "P", solution: "S" },
                  design: [{ heading: "D", text: "Body" }],
                  extra: [],
                  comments: 0,
                  fenced: [],
                  guesses: [],
                  reviews: [],
                  links: {},
                },
              ],
            },
          ],
        },
      ],
    },
  });

  async function runScenario({ signedOnly, credImpl, approveStatus = 200, approveBody }) {
    const calls = [];
    const consoleErrors = [];
    const els = {};
    let slotOverride = null;
    const getEl = (id) => {
      if (!els[id]) {
        let htmlVal = "";
        els[id] = {
          id,
          get innerHTML() { return htmlVal; },
          set innerHTML(v) {
            htmlVal = String(v);
            if (id === "pg-body") slotOverride = null;
          },
          textContent: "",
          scrollTop: 0,
          dataset: {},
          children: [],
          classList: { toggle() {}, add() {}, remove() {}, contains() { return false; } },
          setAttribute() {},
          getAttribute() { return null; },
          querySelector() { return null; },
          querySelectorAll() { return []; },
          insertAdjacentHTML(_pos, h) {
            htmlVal += String(h);
          },
        };
      }
      return els[id];
    };
    const passkeySlot = {
      get innerHTML() { return slotOverride || ""; },
      set innerHTML(v) { slotOverride = String(v); },
      getAttribute(k) { return k === "data-slot" ? "approvals.passkey" : null; },
    };
    const listeners = {};
    const winListeners = {};
    const doc = {
      title: "z-nile app",
      head: { appendChild() {} },
      body: { appendChild() {} },
      createElement: () => ({ textContent: "", innerHTML: "", dataset: {}, setAttribute() {}, id: "" }),
      addEventListener(ev, fn) { (listeners[ev] = listeners[ev] || []).push(fn); },
      getElementById: getEl,
      querySelector: (sel) => {
        if (sel === '[data-slot="approvals.passkey"]') return passkeySlot;
        return sel.startsWith("#") ? getEl(sel.slice(1)) : null;
      },
      querySelectorAll: (sel) => (sel === '[data-slot="approvals.passkey"]' ? [passkeySlot] : []),
      activeElement: null,
    };
    const jsonResp = (payload, status = 200, etag = null) => ({
      ok: status >= 200 && status < 300,
      status,
      headers: { get: (k) => (k && k.toLowerCase() === "etag" ? etag : null) },
      json: async () => payload,
      text: async () => JSON.stringify(payload),
    });
    const box = {
      URL,
      PublicKeyCredential: function PublicKeyCredential() {},
      setTimeout: (fn, ms) => { if (!ms || ms <= 0) fn(); return 0; },
      clearTimeout() {},
      setInterval: () => 0,
      clearInterval() {},
      addEventListener(ev, fn) { (winListeners[ev] = winListeners[ev] || []).push(fn); },
      location: {
        protocol: "http:",
        hostname: "localhost",
        port: "45678",
        host: "localhost:45678",
        pathname: "/",
        hash: "#/approvals/c0001#t=" + SECRET,
        href: "http://localhost:45678/#/approvals/c0001#t=" + SECRET,
      },
      history: {
        replaceState(_s, _t, u) {
          box.replacedUrl = u;
          const hi = String(u).indexOf("#");
          box.location.hash = hi >= 0 ? String(u).slice(hi) : "";
        },
      },
      navigator: { credentials: { get: credImpl } },
      AbortController: globalThis.AbortController,
      Uint8Array,
      ArrayBuffer,
      TextEncoder,
      TextDecoder,
      btoa,
      atob,
      document: doc,
      console: { error(...a) { consoleErrors.push(a.join(" ")); }, warn() {}, log() {} },
      EventSource: function () { this.readyState = 1; this.close = () => {}; },
      parseRoute() {
        const parts = String(box.location.hash || "").replace(/^#\/?/, "").split("/");
        const view = parts[0] || "themes";
        const id = parts[1] ? decodeURIComponent(parts[1]) : null;
        return { view, kind: null, id };
      },
      applyRoute() {
        box.st.route = box.parseRoute();
        box.st.view = box.st.route.view;
        box.renderView();
      },
      st: { view: "approvals", route: { view: "approvals", kind: null, id: "c0001" } },
      sim: { sel: "c0001" },
      NAV: [["themes", "grid", "Themes"], ["approvals", "inbox", "Approvals"], ["workers", "robot", "Workers"]],
      SURFACES: [{ id: "approvals", route: "#/approvals" }, { id: "approvals.passkey", route: "#/approvals" }],
      WSTATE: makeEnv().WSTATE,
      esc,
      mono: makeEnv().mono,
      ic: makeEnv().ic,
      fmtDur: makeEnv().fmtDur,
      ptTime: makeEnv().ptTime,
      pl: makeEnv().pl,
      $: (sel) => (sel.startsWith("#") ? getEl(sel.slice(1)) : getEl("view")),
      $$: (sel) => (sel === '[data-slot="approvals.passkey"]' ? [passkeySlot] : []),
      withFocus: (f) => f(),
      ensurePage(k) { getEl("view").dataset.page = k; },
      renderDetail() {},
      renderRail() {},
      renderView() {},
      renderWorkers() {},
      updateLive() {},
      queue: () => ({}),
      queueHtml: () => "",
      liveText: () => ["ok", "0"],
      liveIds: () => [],
      fillSlots: (h) => h,
      fetch: async (url, init) => {
        calls.push({ url, method: (init && init.method) || "GET", headers: (init && init.headers) || {}, body: init && init.body });
        if (url === "/api/state") return jsonResp({ seq: 1, now: 1000, workers: [], claims: [] });
        if (url === "/api/approvals") return jsonResp(makeFixtureApprovals(signedOnly), 200, '"a1"');
        if (url === "/api/themes") return jsonResp({ state: "ok", facts: { version: 1, at: 1000, themes: [] } }, 200, '"t1"');
        if (url === "/api/units") return jsonResp({ state: "ok", facts: { version: 1, at: 1000, units: [] } }, 200, '"u1"');
        if (url === "/api/webauthn/status") return jsonResp(makeFixtureApprovals(signedOnly).webauthn);
        if (url === "/api/webauthn/challenge") {
          const enc = box.LiveApp && typeof box.LiveApp.b64uEncode === "function"
            ? box.LiveApp.b64uEncode
            : (u) => Buffer.from(u).toString("base64url");
          return jsonResp({
            ok: true,
            challenge: enc(new Uint8Array(32).fill(7)),
            rpId: "localhost",
            timeout: 120000,
            userVerification: "preferred",
            allowCredentials: [{ type: "public-key", id: enc(new Uint8Array([1, 2, 3, 4])), transports: ["usb"] }],
          });
        }
        if (url === "/api/approve") {
          const payload = approveBody || { ok: approveStatus === 200, id: "c0001", hash: HASH1, applied: true, signed: signedOnly, signer: signedOnly ? "key-1" : "" };
          return jsonResp(payload, approveStatus);
        }
        return jsonResp({ error: "not found" }, 404);
      },
    };
    vm.createContext(box);
    box.globalThis = box;
    vm.runInContext(code, box);
    const res = box.LiveApp && box.LiveApp.result;
    assert.ok(res && Array.isArray(res.missing), "live.js must set LiveApp.result");
    assert.deepEqual(Array.from(res.missing), [], "live.js install must have zero missing page globals; errors: " + consoleErrors.join("; "));
    assert.ok(!consoleErrors.some((e) => e.includes("Live layer not started")), "must not emit Live layer not started");
    assert.ok(res.surfaces && res.surfaces.includes("approvals.passkey"), "install must register approvals.passkey live");
    await new Promise((r) => setTimeout(r, 20));

    const renderedHtml = () => {
      const base = getEl("pg-body").innerHTML;
      return slotOverride !== null ? base + "\n" + slotOverride : base;
    };
    const click = async (act) => {
      const html = renderedHtml();
      const btnRe = new RegExp('<button[^>]*data-owner-act="' + act + '"[^>]*>');
      const bm = btnRe.exec(html);
      assert.ok(bm, `rendered #pg-body must contain actionable button data-owner-act="${act}" before clicking; got:\n${html.slice(0, 600)}`);
      const tag = bm[0];
      const attr = (name) => {
        const m = new RegExp(name + '="([^"]*)"').exec(tag);
        return m ? m[1] : null;
      };
      const idVal = attr("data-id") || "c0001";
      const hashVal = attr("data-hash") || HASH1;
      const btnNode = {
        dataset: { ownerAct: act, id: idVal, hash: hashVal },
        getAttribute(k) {
          if (k === "data-owner-act") return act;
          if (k === "data-id") return idVal;
          if (k === "data-hash") return hashVal;
          return attr(k);
        },
      };
      for (const fn of listeners.click || []) {
        await fn({
          target: {
            closest(sel) {
              if (sel === "[data-owner-act]") return btnNode;
              return null;
            },
          },
          preventDefault() {},
        });
      }
      await new Promise((r) => setTimeout(r, 20));
    };
    return { box, calls, els, html: renderedHtml, click };
  }

  // 1. Signed-only happy path: challenge -> credentials.get -> POST /api/approve with webauthn.
  const okCred = async () => ({
    rawId: new Uint8Array([1, 2, 3, 4]).buffer,
    response: {
      clientDataJSON: new TextEncoder().encode('{"type":"webauthn.get"}').buffer,
      authenticatorData: new Uint8Array(37).fill(5).buffer,
      signature: new Uint8Array([0x30, 0x06, 0x02, 0x01, 0x01, 0x02, 0x01, 0x01]).buffer,
    },
  });
  const s1 = await runScenario({ signedOnly: true, credImpl: okCred });
  await s1.click("passkey-approve");
  const chalCall = s1.calls.find((c) => c.url === "/api/webauthn/challenge");
  const appCall = s1.calls.find((c) => c.url === "/api/approve");
  assert.ok(chalCall && chalCall.method === "POST" && chalCall.headers["X-Zn-Token"] === SECRET, "must POST /api/webauthn/challenge with X-Zn-Token");
  assert.ok(appCall && appCall.method === "POST" && appCall.headers["X-Zn-Token"] === SECRET, "must POST /api/approve with X-Zn-Token");
  const appJSON = JSON.parse(appCall.body);
  assert.ok(appJSON.webauthn && appJSON.webauthn.credentialId && appJSON.webauthn.signature, "POST /api/approve must carry webauthn assertion");

  // 2. Cancelled prompt (NotAllowedError): zero POST /api/approve call.
  const sCancel = await runScenario({
    signedOnly: true,
    credImpl: async () => {
      const e = new Error("user cancelled");
      e.name = "NotAllowedError";
      throw e;
    },
  });
  await sCancel.click("passkey-approve");
  assert.ok(!sCancel.calls.some((c) => c.url === "/api/approve"), "cancelled touch must never POST /api/approve");

  // 3. HTTP 403 renders escaped error inline while keeping passkey-approve active for retry.
  const s403 = await runScenario({
    signedOnly: true,
    credImpl: okCred,
    approveStatus: 403,
    approveBody: { error: "signature invalid " + HOSTILE },
  });
  await s403.click("passkey-approve");
  const body403 = s403.html();
  assert.ok(body403.includes("signature invalid"), "403 error message must render inline");
  assert.ok(!body403.includes("<script>alert(1)"), "403 error must be XSS-escaped");
  assert.ok(body403.includes('data-owner-act="passkey-approve"'), "403 must keep passkey-approve active for retry");

  // 4. HTTP 401 downgrades from rendered owner controls to read-only (zero data-owner-act).
  const s401 = await runScenario({ signedOnly: true, credImpl: okCred, approveStatus: 401, approveBody: { error: "stale token" } });
  assert.ok(s401.html().includes('data-owner-act="passkey-approve"'), "precondition: owner action button rendered before 401");
  await s401.click("passkey-approve");
  assert.ok(!s401.html().includes("data-owner-act="), "401 must strip all owner action buttons");

  // 5. signed_only=false keeps one-click approval with zero /api/webauthn/challenge call.
  const sOpt = await runScenario({ signedOnly: false, credImpl: okCred });
  await sOpt.click("approve");
  assert.ok(!sOpt.calls.some((c) => c.url === "/api/webauthn/challenge"), "signed_only=false must not request WebAuthn challenge");
  assert.ok(sOpt.calls.some((c) => c.url === "/api/approve"), "signed_only=false must POST /api/approve directly");
});

test("AC3.5: WCAG 2.1 AA contrast, zero purple, zero storage/cookie identifiers, and existing UI regressions pass", () => {
  assert.ok(!/\b(localStorage|sessionStorage|cookie)\b/.test(code), "live.js must contain zero storage/cookie identifiers");

  const LiveApp = loadLiveModule();
  assert.ok(Array.isArray(LiveApp.OWNER_RULES) && LiveApp.OWNER_RULES.length > 0, "LiveApp.OWNER_RULES must be exported");
  assert.equal(typeof LiveApp.OWNER_CSS, "string", "LiveApp.OWNER_CSS must be exported");

  function parseVars(block) {
    const m = {};
    for (const r of block.matchAll(/(--[a-z0-9-]+)\s*:\s*(#[0-9a-fA-F]{6})/g)) m[r[1]] = r[2];
    return m;
  }
  const light = parseVars(/:root\s*\{([^}]+)\}/.exec(page)[1]);
  const dark = parseVars(/\[data-theme="dark"\]\s*\{([^}]+)\}/.exec(page)[1]);
  const resolveColor = (vars, spec) => {
    const s = String(spec || "").trim();
    const vm2 = /^var\((--[a-z0-9-]+)\)$/.exec(s);
    if (vm2) return vars[vm2[1]] || null;
    if (/^--[a-z0-9-]+$/.test(s)) return vars[s] || null;
    return /^#[0-9a-fA-F]{6}$/.test(s) ? s : null;
  };
  for (const [tname, vars] of [["light", light], ["dark", dark]]) {
    for (const r of LiveApp.OWNER_RULES) {
      const fg = resolveColor(vars, r.fg || r.color);
      const bg = resolveColor(vars, r.bg);
      assert.ok(fg && bg, `${tname}: missing CSS var/color for ${JSON.stringify(r)}`);
      const min = r.kind === "text" ? 4.5 : 3.0;
      const ratio = cr(fg, bg);
      assert.ok(ratio >= min, `${tname} ${r.sel}: contrast ${ratio.toFixed(2)} < ${min}`);
      for (const hex of [fg, bg]) {
        const [h, s] = rgbToHsl(parseInt(hex.slice(1, 3), 16), parseInt(hex.slice(3, 5), 16), parseInt(hex.slice(5, 7), 16));
        assert.ok(!isPurpleHsl(h, s), `${tname} ${r.sel}: purple color ${hex} forbidden`);
      }
    }
  }
  const cleanCss = LiveApp.OWNER_CSS.replace(/\/\*[\s\S]*?\*\//g, "");
  assert.ok(!/\b(purple|violet|indigo|magenta|plum|orchid|lavender|fuchsia|rebeccapurple|blueviolet)\b/i.test(cleanCss), "OWNER_CSS must contain zero purple color names");
  for (const m of cleanCss.matchAll(/#([0-9a-fA-F]{3,8})\b/g)) {
    const h = m[1];
    const [r, g, b] =
      h.length <= 4
        ? [parseInt(h[0] + h[0], 16), parseInt(h[1] + h[1], 16), parseInt(h[2] + h[2], 16)]
        : [parseInt(h.slice(0, 2), 16), parseInt(h.slice(2, 4), 16), parseInt(h.slice(4, 6), 16)];
    const [hue, sat] = rgbToHsl(r, g, b);
    assert.ok(!isPurpleHsl(hue, sat), `purple hex #${h} forbidden in OWNER_CSS`);
  }
  for (const m of cleanCss.matchAll(/rgba?\(\s*(\d+)\s*[,\s]\s*(\d+)\s*[,\s]\s*(\d+)/gi)) {
    const [hue, sat] = rgbToHsl(Number(m[1]), Number(m[2]), Number(m[3]));
    assert.ok(!isPurpleHsl(hue, sat), `purple rgb(${m[1]},${m[2]},${m[3]}) forbidden in OWNER_CSS`);
  }
  for (const m of cleanCss.matchAll(/hsla?\(\s*(\d+(?:\.\d+)?)\s*(?:deg)?\s*[,\s]\s*(\d+(?:\.\d+)?)%/gi)) {
    assert.ok(!isPurpleHsl(Number(m[1]), Number(m[2])), `purple hsl(${m[1]},${m[2]}%) forbidden in OWNER_CSS`);
  }

  // Run existing tooling UI suites.
  for (const rel of ["tooling/app-live.node.js", "tooling/app-md.node.js", "tooling/app-links.node.js"]) {
    execFileSync(process.execPath, [path.join(testsDir, rel), appDir], { encoding: "utf8" });
  }
  const setupUI = path.join(testsDir, "acceptance", "f0483", "setup-ui.node.js");
  if (fs.existsSync(setupUI)) {
    execFileSync(process.execPath, [setupUI, appDir], { encoding: "utf8" });
  }
  for (const upstream of [
    ["f0482", "app-owner-ui.test.mjs", null],
    ["f0562", "app-explainer-staged.test.mjs", null],
    ["f0564", "app-rulings-triage.test.mjs", "^(?!mock blocks deleted)"],
    ["f0565", "app-watershed-reader-diff.test.mjs", null],
  ]) {
    const p = path.join(testsDir, "acceptance", upstream[0], upstream[1]);
    if (fs.existsSync(p)) {
      const args = ["--test"];
      if (upstream[2]) args.push("--test-name-pattern", upstream[2]);
      args.push(p);
      const upOut = execFileSync(process.execPath, args, {
        env: childTestEnv({ ZN_SKIP_F0564_NESTED: "1" }),
        encoding: "utf8",
      });
      assert.match(upOut, /^(?:#|ℹ) pass [1-9]/m, `${upstream[0]}/${upstream[1]} must execute and pass non-vacuously`);
    }
  }
});
