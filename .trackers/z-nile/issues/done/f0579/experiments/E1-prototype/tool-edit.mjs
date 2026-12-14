// f0579 E2: adds the views' colour rule to a copy of f0578's gate tool (app-surfaces.node.js). Usage: node tool-edit.mjs <tool file>
import fs from "node:fs";
const f = process.argv[2], s = fs.readFileSync(f, "utf8"), at = s.indexOf("}\n\n/* ---- surfaces */");
if (at < 0 || s.includes("f0579")) throw new Error("anchor not found or already edited");
const rule = `  /* f0579: the colours of Flow, Designs, Rafts, the item reader and Ideas: each token in both blocks, readable as text (4.5:1)
     on every surface colour, and not purple; --line-ui draws the lines at rest and what is dimmed, a mark at 3:1 */
  const VIEW = ["--feat", "--chore", "--defect", "--tm-active", "--tm-owner", "--tm-queue", "--edge-up", "--edge-down"], ON = ["--bg", "--surface", "--surface-2", "--tint"];
  for (const k of Object.keys(tok)) {
    const T = tok[k];
    for (const n of VIEW) {
      if (!T[n]) { fail("FAIL colours " + n + ": missing from the " + k + " block"); continue; }
      for (const b of ON) if (T[b] && ratio(T[n], T[b]) < 4.5) fail("FAIL colours " + n + " on " + b + ": " + ratio(T[n], T[b]).toFixed(2) + " < 4.5 in the " + k + " block");
      const [h, sat] = hueSat(T[n]);
      if (h >= 235 && h <= 322 && sat >= 15) fail("FAIL colours " + n + ": " + T[n] + " is purple (hue " + Math.round(h) + ") in the " + k + " block");
    }
    for (const b of ON) if (T["--line-ui"] && T[b] && ratio(T["--line-ui"], T[b]) < 3) fail("FAIL colours --line-ui on " + b + ": " + ratio(T["--line-ui"], T[b]).toFixed(2) + " < 3 in the " + k + " block");
  }
`;
fs.writeFileSync(f, s.slice(0, at) + rule + s.slice(at));
console.log("f0579 colour rule added to", f);
