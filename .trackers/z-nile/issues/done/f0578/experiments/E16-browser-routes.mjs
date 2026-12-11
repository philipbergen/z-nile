// E16 (build): does the built page run in a real browser on every route of its registry, from file://, in light and dark, at a
// wide (1400 px) and a narrow (800 px) window? Opens the page in Brave headless over the DevTools protocol (as E15), and on each
// route waits two ticks and reads: uncaught exceptions and console errors, the marks on screen with their labels, whether the
// mockup tag shows, the rail's Coverage count, the widest chart's drawn width against its element's, and whether a fixed
// worker panel carries its own mark (E16_BASE=<url> loads the page from that address instead, e.g. a stub daemon). With <shots dir> it writes a PNG per route and theme (wide) there. Writes only a temporary
// browser profile (removed at the end) and the PNGs. Usage: ./zn run --time 300 -- node E16-browser-routes.mjs <index.html> [<shots dir>]
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const page = path.resolve(process.argv[2]), shots = process.argv[3] ? path.resolve(process.argv[3]) : null;
const BRAVE = "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser";
const prof = fs.mkdtempSync(path.join(os.tmpdir(), "f0578-e16-"));
const port = 9300 + Math.floor(Math.random() * 500);
const br = spawn(BRAVE, ["--headless=new", "--remote-debugging-port=" + port, "--user-data-dir=" + prof, "--no-first-run", "--no-default-browser-check", "--disable-gpu", "about:blank"], { stdio: "ignore" });
const sleep = ms => new Promise(r => setTimeout(r, ms));
const done = code => { try { br.kill("SIGKILL"); } catch {} setTimeout(() => { fs.rmSync(prof, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }); process.exit(code); }, 500); };
setTimeout(() => { console.log("E16 timed out"); done(2); }, 280000).unref();
const ROUTES = process.env.E16_ROUTES ? process.env.E16_ROUTES.split(",") : ["#/approvals", "#/themes", "#/workers", "#/worker/claude-66554@M5-Max", "#/queue/d0328:final-review", "#/stats", "#/stat/throughput", "#/event/1", "#/tickets", "#/rafts", "#/ticket/f0578", "#/raft/R0001", "#/tributary/board-and-provenance", "#/guess/f0421/1", "#/board", "#/setup", "#/coverage"];
try {
  let targets = null;
  for (let i = 0; i < 50 && !targets; i++) { await sleep(200); try { targets = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json(); } catch {} }
  const t = targets.find(x => x.type === "page");
  const ws = new WebSocket(t.webSocketDebuggerUrl);
  await new Promise(r => ws.addEventListener("open", r));
  let n = 0; const wait = {}, errs = [];
  ws.addEventListener("message", e => {
    const m = JSON.parse(e.data);
    if (m.id && wait[m.id]) { wait[m.id](m); delete wait[m.id]; }
    if (m.method === "Runtime.exceptionThrown") errs.push("exception: " + (m.params.exceptionDetails.exception ? m.params.exceptionDetails.exception.description : m.params.exceptionDetails.text).split("\n")[0]);
    if (m.method === "Runtime.consoleAPICalled" && m.params.type === "error") errs.push("console: " + m.params.args.map(a => a.value || a.description).join(" "));
  });
  const cdp = (method, params) => new Promise(r => { const id = ++n; wait[id] = r; ws.send(JSON.stringify({ id, method, params: params || {} })); });
  const ev = async expr => { const r = await cdp("Runtime.evaluate", { expression: expr, returnByValue: true, awaitPromise: true }); if (r.result.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails).slice(0, 300)); return r.result.result.value; };
  await cdp("Page.enable"); await cdp("Runtime.enable");
  let bad = 0;
  for (const width of (process.env.E16_WIDTHS ? process.env.E16_WIDTHS.split(",").map(Number) : [1400, 800])) for (const theme of ["light", "dark"]) for (const route of ROUTES) {
    await cdp("Emulation.setDeviceMetricsOverride", { width, height: 900, deviceScaleFactor: 1, mobile: false });
    errs.length = 0;
    await cdp("Page.navigate", { url: "about:blank" }); await sleep(150);
    await cdp("Page.navigate", { url: (process.env.E16_BASE || "file://" + page) + route });
    await sleep(700);
    await ev(`document.documentElement.dataset.theme = ${JSON.stringify(theme)}`);
    await sleep(1100);
    const s = await ev(`(() => {
      const marks = Array.from(document.querySelectorAll("[data-mock-of]")).map(m => m.dataset.mockOf + "=" + ((m.querySelector(".mock-label") || {}).textContent || "?"));
      const nl = Array.from(document.querySelectorAll("[data-not-live]")).map(m => m.dataset.notLive);
      const charts = Array.from(document.querySelectorAll("[data-fill]")).map(el => { const svg = el.querySelector("svg"); return svg ? Math.round(+(svg.getAttribute("width") || svg.viewBox.baseVal.width || 0)) + "/" + el.clientWidth : "empty/" + el.clientWidth; });
      const wd = document.querySelector(".wdetail");
      return { marks, nl, tag: !(document.getElementById("mocktag") || { hidden: true }).hidden, rail: (document.querySelector(".cov-n") || {}).textContent, charts, wself: wd ? wd.classList.contains("mock-mark") : null, chatClosed: !!document.querySelector(".ch-closed"), narrow: matchMedia("(max-width:1180px)").matches, iw: innerWidth, body: document.body.innerText.length };
    })()`);
    const label = width + " " + theme + " " + route;
    if (errs.length) { bad++; console.log("ERR " + label + ": " + errs.slice(0, 3).join(" | ")); }
    if (theme === "light") console.log(label + " " + JSON.stringify(s));
    if (shots && width === 1400) { const png = await cdp("Page.captureScreenshot", { format: "png" }); fs.mkdirSync(shots, { recursive: true }); fs.writeFileSync(path.join(shots, theme + "-" + route.replace(/[^a-z0-9]+/gi, "_").replace(/^_+/, "") + ".png"), Buffer.from(png.result.data, "base64")); }
  }
  console.log(bad ? bad + " loads with errors" : "no errors on any load");
  ws.close();
  done(bad ? 1 : 0);
  await sleep(5000);
} catch (e) { console.log("E16 error: " + e.message); done(2); await sleep(5000); }
