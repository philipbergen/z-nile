// E15: does typing into a mock field work in a real browser? Opens a page (file://) in Brave headless through the DevTools
// protocol (node's own WebSocket; nothing installed), clicks the Tickets search box, types "board" one key at a time while the
// page ticks, then puts the caret in the middle and types, then selects a word and types over it, and reads back the field's
// value, caret, focus and identity and the list's rows. Usage (bounded): ./zn run --time 120 -- node E15-typing.mjs <index.html>
// [<label>]. Writes only a temporary browser profile, removed at the end.
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const page = path.resolve(process.argv[2]), label = process.argv[3] || page;
const BRAVE = "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser";
const prof = fs.mkdtempSync(path.join(os.tmpdir(), "f0578-e15-"));
const port = 9300 + Math.floor(Math.random() * 500);
const br = spawn(BRAVE, ["--headless=new", "--remote-debugging-port=" + port, "--user-data-dir=" + prof, "--no-first-run", "--no-default-browser-check", "--disable-gpu", "about:blank"], { stdio: "ignore" });
const sleep = ms => new Promise(r => setTimeout(r, ms));
const done = code => { try { br.kill("SIGKILL"); } catch {} setTimeout(() => { fs.rmSync(prof, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }); process.exit(code); }, 500); };
setTimeout(() => { console.log("E15 timed out"); done(2); }, 100000).unref();
try {
  let targets = null;
  for (let i = 0; i < 50 && !targets; i++) { await sleep(200); try { targets = await (await fetch("http://127.0.0.1:" + port + "/json/list")).json(); } catch {} }
  const t = targets.find(x => x.type === "page");
  const ws = new WebSocket(t.webSocketDebuggerUrl);
  await new Promise(r => ws.addEventListener("open", r));
  let n = 0; const wait = {};
  ws.addEventListener("message", e => { const m = JSON.parse(e.data); if (m.id && wait[m.id]) { wait[m.id](m); delete wait[m.id]; } });
  const cdp = (method, params) => new Promise(r => { const id = ++n; wait[id] = r; ws.send(JSON.stringify({ id, method, params: params || {} })); });
  const ev = async expr => { const r = await cdp("Runtime.evaluate", { expression: expr, returnByValue: true, awaitPromise: true }); if (r.result.exceptionDetails) throw new Error(JSON.stringify(r.result.exceptionDetails).slice(0, 300)); return r.result.result.value; };
  const key = async ch => { await cdp("Input.dispatchKeyEvent", { type: "keyDown", text: ch, key: ch, unmodifiedText: ch }); await cdp("Input.dispatchKeyEvent", { type: "keyUp", key: ch }); };
  await cdp("Page.enable");
  await cdp("Page.navigate", { url: "file://" + page + "#/tickets" });
  await sleep(1500);
  const box = await ev(`(() => { const f = document.querySelector('[data-tkf="q"]'); const r = f.getBoundingClientRect(); f.__e15 = 1; return { x: r.x + 10, y: r.y + r.height / 2, rows: document.querySelectorAll("#tk-res tr").length }; })()`);
  for (const type of ["mousePressed", "mouseReleased"]) await cdp("Input.dispatchMouseEvent", { type, x: box.x, y: box.y, button: "left", clickCount: 1 });
  for (const ch of "board") { await key(ch); await sleep(350); }
  await sleep(1200);
  const state = () => ev(`(() => { const f = document.querySelector('[data-tkf="q"]'), a = document.activeElement; return { value: f.value, caret: f.selectionStart, end: f.selectionEnd, focused: a === f, same: f.__e15 === 1, rows: document.querySelectorAll("#tk-res tr").length }; })()`);
  const s1 = await state();
  await ev(`document.querySelector('[data-tkf="q"]').setSelectionRange(2, 2)`);
  await key("X"); await sleep(1200);
  const s2 = await state();
  await ev(`document.querySelector('[data-tkf="q"]').setSelectionRange(0, 6)`);
  for (const ch of "c0") { await key(ch); await sleep(300); }
  await sleep(1200);
  const s3 = await state();
  console.log(label);
  console.log("  start rows " + box.rows);
  console.log("  typed 'board' with ticks between keys: " + JSON.stringify(s1));
  console.log("  caret at 2, typed 'X':                 " + JSON.stringify(s2));
  console.log("  selected all, typed 'c0':              " + JSON.stringify(s3));
  const ok = s1.value === "board" && s1.caret === 5 && s1.focused && s1.same && s2.value === "boXard" && s2.caret === 3 && s3.value === "c0" && s3.focused && s3.same;
  console.log("  " + (ok ? "typing works" : "typing is broken"));
  ws.close();
  done(ok ? 0 : 1);
  await sleep(5000);
} catch (e) { console.log("E15 error: " + e.message); done(2); await sleep(5000); }
