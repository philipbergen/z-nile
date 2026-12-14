// A stub daemon for screenshots: serves the prototype page and answers /api/* from facts.mjs. Usage: node stub-daemon.mjs <port>
// /index-dark.html is the page with data-theme="dark". Bounded by ./zn run.
import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import { daemon } from "./acc/facts.mjs";

const APP = "/private/tmp/claude-501/s/657908912521/scratchpad/f0588/proto/z-nile/app";
const api = daemon();
http.createServer((req, res) => {
  const u = req.url.split("?")[0];
  if (u === "/api/events") { res.writeHead(200, { "Content-Type": "text/event-stream" }); res.end(": hi\n\n"); return; }
  if (u.startsWith("/api/")) {
    const body = Object.prototype.hasOwnProperty.call(api, u) ? api[u] : { state: "absent", why: "stub" };
    res.writeHead(200, { "Content-Type": "application/json" }); res.end(JSON.stringify(body)); return;
  }
  let f = u === "/" || u === "/index-dark.html" ? "index.html" : u.slice(1);
  if (!fs.existsSync(path.join(APP, path.basename(f)))) { res.writeHead(404); res.end(); return; }
  let text = fs.readFileSync(path.join(APP, path.basename(f)), "utf8");
  if (u === "/index-dark.html") text = text.replace('data-theme="light"', 'data-theme="dark"');
  res.writeHead(200, { "Content-Type": f.endsWith(".js") ? "text/javascript" : "text/html" }); res.end(text);
}).listen(+process.argv[2], "127.0.0.1");
