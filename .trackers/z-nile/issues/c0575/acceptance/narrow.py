# c0575 AC1/AC2:
#   - Default (AC1): the three updated promoted acceptance specs equal their merge base with origin's published main
#     (`git ls-remote origin refs/heads/main`, `git merge-base HEAD <tip>`) with exactly the reviewed c0575 hunks
#     applied, byte for byte, so any dropped assertion, comment-join, or `do return end` short-circuit is red
#     (lesson zz-test/narrowing-pins-the-whole-file).
#     Two windows (lesson z-design/exact-checks-compare-against-the-merge-base):
#       - stale base (before landing): each file in the merge base holds all old hunks and none of the new; the
#         working-tree file must equal the merge base with exactly the hunks applied.
#       - landed base (after landing on main): each file in the merge base already holds all new hunks and none
#         of the old; the working-tree file must equal that merge base unchanged.
#     Any other base (partial hunks, wrong anchor count) fails closed: stop for a re-prep.
#   - `--scope` (AC2): no promoted acceptance spec is deleted and no z-nile production code, f0339 file, skill
#     (outside lessons/), README, AGENTS.md, or unrelated promoted acceptance spec is modified against the merge base.
#
# Usage: python3 -I narrow.py <checkout> [--scope] [--override <repo-rel-path>=<file-path>]
# (`--override` is for prep's mutation check only; check.sh never passes it.)
import pathlib
import re
import subprocess
import sys

R = pathlib.Path(sys.argv[1])
SCOPE_ONLY = False
OVERRIDES: dict[str, pathlib.Path] = {}
i = 2
while i < len(sys.argv):
    if sys.argv[i] == "--scope":
        SCOPE_ONLY = True
        i += 1
    elif sys.argv[i] == "--override" and i + 1 < len(sys.argv):
        rel, path = sys.argv[i + 1].split("=", 1)
        OVERRIDES[rel] = pathlib.Path(path)
        i += 2
    else:
        print(f"unknown argument: {sys.argv[i]}")
        sys.exit(2)


def git(*args: str) -> bytes:
    return subprocess.run(["git", "-C", str(R), *args], capture_output=True, check=True).stdout


def fail(msg: str) -> None:
    print(msg)
    sys.exit(1)


try:
    tip = git("ls-remote", "origin", "refs/heads/main").decode().split()[0]
except (subprocess.CalledProcessError, IndexError):
    fail("cannot read origin's main with git ls-remote (this check needs the network)")
if subprocess.run(["git", "-C", str(R), "cat-file", "-e", tip + "^{commit}"], capture_output=True).returncode != 0:
    fail(f"origin's main {tip[:8]} is not fetched: fetch origin main first")
MB = git("merge-base", "HEAD", tip).decode().strip()

T = b"\t"

EXPLAINER_HELPERS_F0465 = (
    b"-- c0575 override: valid explainer.html fixtures, stub open/xdg-open on PATH, and yes y | script input for f0339\n"
    + b'local OPENER = "#!/bin/sh\\nexit 0\\n"\n\n'
    + b"local function normalizeContract(text: string): string\n"
    + T + b'local n = (string.gsub(text, "\\r\\n", "\\n"))\n'
    + T + b'n = (string.gsub(n, "\\r", "\\n"))\n'
    + T + b'if n ~= "" and string.sub(n, -1) ~= "\\n" then\n'
    + T * 2 + b'n ..= "\\n"\n'
    + T + b"end\n"
    + T + b"return n\n"
    + b"end\n\n"
    + b"local function canonCheck(text: string): string\n"
    + T + b"local n = normalizeContract(text)\n"
    + T + b'n = (string.gsub(n, "/issues/active/", "/issues/"))\n'
    + T + b'n = (string.gsub(n, "/issues/done/", "/issues/"))\n'
    + T + b'n = (string.gsub(n, "/rafts/active/", "/rafts/"))\n'
    + T + b'n = (string.gsub(n, "/rafts/done/", "/rafts/"))\n'
    + T + b"return n\n"
    + b"end\n\n"
    + b"local function bodyOf(text: string, heading: string): string\n"
    + T + b"local out: { string } = {}\n"
    + T + b'for line in string.gmatch(text .. "\\n", "(.-)\\n") do\n'
    + T * 2 + b"table.insert(out, line)\n"
    + T + b"end\n"
    + T + b'if #out > 0 and out[#out] == "" then\n'
    + T * 2 + b"table.remove(out)\n"
    + T + b"end\n"
    + T + b"local start: number? = nil\n"
    + T + b"for i, line in out do\n"
    + T * 2 + b'if line == "## " .. heading then\n'
    + T * 3 + b"start = i\n"
    + T * 3 + b"break\n"
    + T * 2 + b"end\n"
    + T + b"end\n"
    + T + b"if not start then\n"
    + T * 2 + b'return ""\n'
    + T + b"end\n"
    + T + b"local acc: { string } = {}\n"
    + T + b"for i = start + 1, #out do\n"
    + T * 2 + b'if string.sub(out[i], 1, 3) == "## " then\n'
    + T * 3 + b"break\n"
    + T * 2 + b"end\n"
    + T * 2 + b"table.insert(acc, out[i])\n"
    + T + b"end\n"
    + T + b'return table.concat(acc, "\\n")\n'
    + b"end\n\n"
    + b"local function contractHash(docText: string, checkText: string, guessesText: string?): string\n"
    + T + b"local normDoc = normalizeContract(docText)\n"
    + T + b"local chunks: { string } = {}\n"
    + T + b'for _, h in { "Problem", "Solution", "Design", "Acceptance criteria", "Test plan" } do\n'
    + T * 2 + b"table.insert(chunks, `## {h}\\n{bodyOf(normDoc, h)}`)\n"
    + T + b"end\n"
    + T + b'local design = normalizeContract(table.concat(chunks, "\\n"))\n'
    + T + b"local check = canonCheck(checkText)\n"
    + T + b"local parts: { string } = {\n"
    + T * 2 + b"`design\\n{#design}\\n{design}`,\n"
    + T * 2 + b"`check.sh\\n{#check}\\n{check}`,\n"
    + T + b"}\n"
    + T + b"if guessesText then\n"
    + T * 2 + b"local g = normalizeContract(guessesText)\n"
    + T * 2 + b'if g ~= "" then\n'
    + T * 3 + b"table.insert(parts, `guesses\\n{#g}\\n{g}`)\n"
    + T * 2 + b"end\n"
    + T + b"end\n"
    + T + b'local front = (string.match(normDoc, "^%-%-%-\\n(.-)\\n%-%-%-") or "") .. "\\n"\n'
    + T + b'local risk = string.match("\\n" .. front, "\\nrisk:[ ]*([^\\n]-)[ ]*\\n")\n'
    + T + b'if risk ~= nil and risk ~= "" and risk ~= "normal" then\n'
    + T * 2 + b"table.insert(parts, `risk\\n{#risk}\\n{risk}`)\n"
    + T + b"end\n"
    + T + b'return serde.hash("sha256", table.concat(parts, "\\n"))\n'
    + b"end\n\n"
    + b"local function explainerPage(id: string, docText: string, checkText: string, guessesText: string?): string\n"
    + T + b"local hash = contractHash(docText, checkText, guessesText)\n"
    + T + b'return `<!doctype html><html><head><meta charset="utf-8"><meta name="zn-contract" content="{hash}"><title>{id}</title></head><body>`\n'
    + T * 2 + b'.. \'<section id="idea"><p>Plain words explaining the fixture change.</p></section>\'\n'
    + T * 2 + b'.. \'<section id="before"><svg viewBox="0 0 10 10"><rect width="4" height="4"/></svg></section>\'\n'
    + T * 2 + b'.. \'<section id="changes"><ul><li><code>fixture</code></li></ul></section>\'\n'
    + T * 2 + b'.. \'<section id="after"><svg viewBox="0 0 10 10"><circle r="3"/></svg></section>\'\n'
    + T * 2 + b'.. \'<section id="choices"><div class="choice"><ul class="pros"><li>plain</li></ul><ul class="cons"><li>one more file</li></ul></div></section>\'\n'
    + T * 2 + b'.. "</body></html>\\n"\n'
    + b"end\n"
)

EXPLAINER_HELPERS_LAND = (
    EXPLAINER_HELPERS_F0465
    + b"\nlocal function writeExplainer(dir: string, issueDir: string, id: string)\n"
    + T + b"local docText = fs.readFile(`{dir}/{issueDir}/{id}.md`)\n"
    + T + b"local checkText = fs.readFile(`{dir}/{issueDir}/check.sh`)\n"
    + T + b"local gPath = `{dir}/{issueDir}/guesses.md`\n"
    + T + b"local guessesText = if fs.isFile(gPath) then fs.readFile(gPath) else nil\n"
    + T + b"fs.writeFile(`{dir}/{issueDir}/explainer.html`, explainerPage(id, docText, checkText, guessesText))\n"
    + b"end\n"
)

SPECS = [
    (
        "z-nile/tests/acceptance/f0399/land.spec.luau",
        [
            (
                "(1a) require @lune/serde",
                b'local seal = require("@tests/lib/seal")\nlocal t = require("@tests/lib/t")\n',
                b'local seal = require("@tests/lib/seal")\nlocal serde = require("@lune/serde")\nlocal t = require("@tests/lib/t")\n',
                True,
            ),
            (
                "(1b) explainerPage and writeExplainer helpers",
                b"local function has(s: string, part: string): boolean\n",
                EXPLAINER_HELPERS_LAND + b"\nlocal function has(s: string, part: string): boolean\n",
                False,
            ),
            (
                "(1c) stub open and xdg-open in build()",
                T + b'fs.writeFile(`{bin}/gh`, (string.gsub(GH, "@LOG@", log)))\n'
                + T + b'process.exec("chmod", { "+x", `{bin}/gh` })\n'
                + T + b'return fx, log, { PATH = `{bin}:{process.env.PATH or ""}` }\n',
                T + b'fs.writeFile(`{bin}/gh`, (string.gsub(GH, "@LOG@", log)))\n'
                + T + b'for _, opener in { "open", "xdg-open" } do\n'
                + T * 2 + b"fs.writeFile(`{bin}/{opener}`, OPENER)\n"
                + T + b"end\n"
                + T + b'process.exec("chmod", { "+x", `{bin}/gh`, `{bin}/open`, `{bin}/xdg-open` })\n'
                + T + b'return fx, log, { PATH = `{bin}:{process.env.PATH or ""}` }\n',
                True,
            ),
            (
                "(1d) seed explainer.html in itemFiles()",
                b"local function itemFiles(seed: { [string]: string }, id: string, doc: string)\n"
                + T + b"seed[`{ROOT}/issues/{id}/{id}.md`] = doc\n"
                + T + b"seed[`{ROOT}/issues/{id}/check.sh`] = CHECK\n"
                + b"end\n",
                b"local function itemFiles(seed: { [string]: string }, id: string, doc: string, guesses: string?)\n"
                + T + b"seed[`{ROOT}/issues/{id}/{id}.md`] = doc\n"
                + T + b"seed[`{ROOT}/issues/{id}/check.sh`] = CHECK\n"
                + T + b"seed[`{ROOT}/issues/{id}/explainer.html`] = explainerPage(id, doc, CHECK, guesses)\n"
                + b"end\n",
                True,
            ),
            (
                "(1e) hasExplainer state flag",
                b"local readied, built, refused, approvedAll = false, false, false, false\n",
                b"local readied, built, refused, approvedAll, hasExplainer = false, false, false, false, false\n",
                True,
            ),
            (
                "(1f) yes y | script input in human()",
                T + b'local argv = { "-q", "/dev/null", "./zn" }\n'
                + T + b"for _, a in args do\n"
                + T * 2 + b"table.insert(argv, a)\n"
                + T + b"end\n"
                + T + b'return fixture.exec(dir, "script", argv, { env = merged })\n',
                T + b"local argv = {\n"
                + T * 2 + b'"-c",\n'
                + T * 2 + b'\'yes y | script -q /dev/null sh -c "$0" _ "$@"\',\n'
                + T * 2 + b'\'./zn "$@"; echo "zn-exit=$?"\',\n'
                + T + b"}\n"
                + T + b"for _, a in args do\n"
                + T * 2 + b"table.insert(argv, a)\n"
                + T + b"end\n"
                + T + b'local r = fixture.exec(dir, "sh", argv, { env = merged })\n'
                + T + b'local raw = (string.gsub(r.stdout, "\\r", ""))\n'
                + T + b'local code = string.match(raw, "zn%-exit=(%d+)")\n'
                + T + b'local cut = string.find(raw, "zn-exit=", 1, true)\n'
                + T + b"local out = if cut then string.sub(raw, 1, cut - 1) else raw\n"
                + T + b'return { ok = code == "0", code = tonumber(code or "1") or 1, stdout = out, stderr = r.stderr }\n',
                True,
            ),
            (
                "(1g) detect f0339 explain command in setupA()",
                T + b'local made, _ignored, madeEnv = build("f0399-land-github.com", seed)\n'
                + T + b"f, env = made, madeEnv\n",
                T + b'local made, _ignored, madeEnv = build("f0399-land-github.com", seed)\n'
                + T + b"f, env = made, madeEnv\n"
                + T + b'hasExplainer = tr(f.main, { "explain", "--help" }).ok\n',
                False,
            ),
            (
                "(1h) refresh c0050 explainer.html with guesses before commit",
                T * 3 + b'if git(wtPrep, { "status", "--porcelain" }) ~= "" then\n'
                + T * 4 + b'commitAll(wtPrep, "c0050 guesses")\n'
                + T * 3 + b"end\n",
                T * 3 + b'if git(wtPrep, { "status", "--porcelain" }) ~= "" then\n'
                + T * 4 + b'writeExplainer(wtPrep, `{ROOT}/issues/c0050`, "c0050")\n'
                + T * 4 + b'commitAll(wtPrep, "c0050 guesses")\n'
                + T * 3 + b"end\n",
                True,
            ),
            (
                "(1i) refresh c0025 explainer.html after pre-finish design edit",
                T * 2 + b"local doc = `{wt}/{ROOT}/issues/active/c0025/c0025.md`\n"
                + T * 2 + b'fs.writeFile(doc, (string.gsub(fs.readFile(doc), "\\none\\n", "\\ntwo\\n")))\n'
                + T * 2 + b'layerWork(wt, "gamma", "c0025")\n',
                T * 2 + b"local doc = `{wt}/{ROOT}/issues/active/c0025/c0025.md`\n"
                + T * 2 + b'fs.writeFile(doc, (string.gsub(fs.readFile(doc), "\\none\\n", "\\ntwo\\n")))\n'
                + T * 2 + b'writeExplainer(wt, `{ROOT}/issues/active/c0025`, "c0025")\n'
                + T * 2 + b'layerWork(wt, "gamma", "c0025")\n',
                True,
            ),
            (
                "(1j) refresh c0010 explainer.html after post-finish G1 when f0339 is present",
                T * 2 + b'expectOk(tr(wt, guessArgs("c0010", "build", "Retry count.", "A real second attempt.")), "guess c0010")\n'
                + T * 2 + b'commitAll(wt, "c0010: a guess")\n',
                T * 2 + b'expectOk(tr(wt, guessArgs("c0010", "build", "Retry count.", "A real second attempt.")), "guess c0010")\n'
                + T * 2 + b"if hasExplainer then\n"
                + T * 3 + b'writeExplainer(wt, `{ROOT}/issues/active/c0010`, "c0010")\n'
                + T * 2 + b"end\n"
                + T * 2 + b'commitAll(wt, "c0010: a guess")\n',
                True,
            ),
            (
                "(1k) refresh c0025 explainer.html after post-finish G1 when f0339 is present",
                T * 2 + b'expectOk(tr(wt, guessArgs("c0025", "build", "Naming.", "Matches the file.")), "guess c0025")\n'
                + T * 2 + b'commitAll(wt, "c0025: a guess")\n',
                T * 2 + b'expectOk(tr(wt, guessArgs("c0025", "build", "Naming.", "Matches the file.")), "guess c0025")\n'
                + T * 2 + b"if hasExplainer then\n"
                + T * 3 + b'writeExplainer(wt, `{ROOT}/issues/active/c0025`, "c0025")\n'
                + T * 2 + b"end\n"
                + T * 2 + b'commitAll(wt, "c0025: a guess")\n',
                True,
            ),
            (
                "(1l) refresh c0010 explainer.html after post-finish G2 when f0339 is present",
                T * 3 + b"expectOk(\n"
                + T * 4 + b'tr(wt, guessArgs("c0010", "build", "Late choice.", "Found while reviewing.")),\n'
                + T * 4 + b'"guess c0010"\n'
                + T * 3 + b")\n"
                + T * 3 + b'commitAll(wt, "c0010: a later guess")\n',
                T * 3 + b"expectOk(\n"
                + T * 4 + b'tr(wt, guessArgs("c0010", "build", "Late choice.", "Found while reviewing.")),\n'
                + T * 4 + b'"guess c0010"\n'
                + T * 3 + b")\n"
                + T * 3 + b"if hasExplainer then\n"
                + T * 4 + b'writeExplainer(wt, `{ROOT}/issues/active/c0010`, "c0010")\n'
                + T * 3 + b"end\n"
                + T * 3 + b'commitAll(wt, "c0010: a later guess")\n',
                True,
            ),
            (
                "(1m) pass guesses into itemFiles in Fixture B withReview()",
                T + b"local function withReview(seed: { [string]: string }, id: string, doc: string, guesses: string?)\n"
                + T * 2 + b"itemFiles(seed, id, doc)\n",
                T + b"local function withReview(seed: { [string]: string }, id: string, doc: string, guesses: string?)\n"
                + T * 2 + b"itemFiles(seed, id, doc, guesses)\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0465/rework-code.spec.luau",
        [
            (
                "(2a) require @lune/serde",
                b'local process = require("@lune/process")\nlocal t = require("@tests/lib/t")\n',
                b'local process = require("@lune/process")\nlocal serde = require("@lune/serde")\nlocal t = require("@tests/lib/t")\n',
                True,
            ),
            (
                "(2b) explainerPage helpers",
                b"local function has(s: string, part: string): boolean\n",
                EXPLAINER_HELPERS_F0465 + b"\nlocal function has(s: string, part: string): boolean\n",
                False,
            ),
            (
                "(2c) seed explainer.html for c0010, c0020, c0030",
                T * 2 + b'for _, pair in { { "c0010", "R0010" }, { "c0020", "R0010" }, { "c0030", "R0020" } } do\n'
                + T * 3 + b"local id, raft = pair[1], pair[2]\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/{id}.md`] = issueDoc(id, raft)\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/check.sh`] = CHECK\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/guesses.md`] =\n"
                + T * 4 + b"`# guesses\\n- G1 (build, {TODAY}): Open. Chose: One. Why: Simple.\\n`\n"
                + T * 2 + b"end\n",
                T * 2 + b'for _, pair in { { "c0010", "R0010" }, { "c0020", "R0010" }, { "c0030", "R0020" } } do\n'
                + T * 3 + b"local id, raft = pair[1], pair[2]\n"
                + T * 3 + b"local doc = issueDoc(id, raft)\n"
                + T * 3 + b"local guesses = `# guesses\\n- G1 (build, {TODAY}): Open. Chose: One. Why: Simple.\\n`\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/{id}.md`] = doc\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/check.sh`] = CHECK\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/guesses.md`] = guesses\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/explainer.html`] = explainerPage(id, doc, CHECK, guesses)\n"
                + T * 2 + b"end\n",
                True,
            ),
            (
                "(2d) stub open and xdg-open in setup()",
                T * 2 + b"fs.writeFile(`{bin}/gh`, GH)\n"
                + T * 2 + b'process.exec("chmod", { "+x", `{bin}/gh` })\n',
                T * 2 + b"fs.writeFile(`{bin}/gh`, GH)\n"
                + T * 2 + b'for _, opener in { "open", "xdg-open" } do\n'
                + T * 3 + b"fs.writeFile(`{bin}/{opener}`, OPENER)\n"
                + T * 2 + b"end\n"
                + T * 2 + b'process.exec("chmod", { "+x", `{bin}/gh`, `{bin}/open`, `{bin}/xdg-open` })\n',
                True,
            ),
            (
                "(2e) yes y | script input for approve in human()",
                T + b"local function human(dir: string, args: { string }): fixture.Result\n"
                + T * 2 + b'local argv = { "-q", "/dev/null", "./zn" }\n'
                + T * 2 + b"for _, a in args do\n"
                + T * 3 + b"table.insert(argv, a)\n"
                + T * 2 + b"end\n"
                + T * 2 + b'return fixture.exec(dir, "script", argv, { env = envWith() })\n'
                + T + b"end\n",
                T + b"local function human(dir: string, args: { string }): fixture.Result\n"
                + T * 2 + b'if args[1] == "approve" then\n'
                + T * 3 + b"local argv = {\n"
                + T * 4 + b'"-c",\n'
                + T * 4 + b'\'yes y | script -q /dev/null sh -c "$0" _ "$@"\',\n'
                + T * 4 + b'\'./zn "$@"; echo "zn-exit=$?"\',\n'
                + T * 3 + b"}\n"
                + T * 3 + b"for _, a in args do\n"
                + T * 4 + b"table.insert(argv, a)\n"
                + T * 3 + b"end\n"
                + T * 3 + b'local r = fixture.exec(dir, "sh", argv, { env = envWith() })\n'
                + T * 3 + b'local raw = (string.gsub(r.stdout, "\\r", ""))\n'
                + T * 3 + b'local code = string.match(raw, "zn%-exit=(%d+)")\n'
                + T * 3 + b'local cut = string.find(raw, "zn-exit=", 1, true)\n'
                + T * 3 + b"local out = if cut then string.sub(raw, 1, cut - 1) else raw\n"
                + T * 3 + b'return { ok = code == "0", code = tonumber(code or "1") or 1, stdout = out, stderr = r.stderr }\n'
                + T * 2 + b"end\n"
                + T * 2 + b'local argv = { "-q", "/dev/null", "./zn" }\n'
                + T * 2 + b"for _, a in args do\n"
                + T * 3 + b"table.insert(argv, a)\n"
                + T * 2 + b"end\n"
                + T * 2 + b'return fixture.exec(dir, "script", argv, { env = envWith() })\n'
                + T + b"end\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0465/rework-design-idea.spec.luau",
        [
            (
                "(3a) require @lune/serde",
                b'local process = require("@lune/process")\nlocal t = require("@tests/lib/t")\n',
                b'local process = require("@lune/process")\nlocal serde = require("@lune/serde")\nlocal t = require("@tests/lib/t")\n',
                True,
            ),
            (
                "(3b) explainerPage helpers",
                b"local function has(s: string, part: string): boolean\n",
                EXPLAINER_HELPERS_F0465 + b"\nlocal function has(s: string, part: string): boolean\n",
                False,
            ),
            (
                "(3c) seed explainer.html in add()",
                T * 2 + b"local function add(id: string, raft: string, status: string, design: string?)\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/{id}.md`] = issueDoc(id, raft, status, design)\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/check.sh`] = CHECK\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/idea-review-001.md`] = IDEA_REVIEW\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/guesses.md`] =\n"
                + T * 4 + b"`# guesses\\n- G1 (design, {TODAY}): Open. Chose: First. Why: Simple.\\n`\n"
                + T * 2 + b"end\n",
                T * 2 + b"local function add(id: string, raft: string, status: string, design: string?)\n"
                + T * 3 + b"local doc = issueDoc(id, raft, status, design)\n"
                + T * 3 + b"local guesses = `# guesses\\n- G1 (design, {TODAY}): Open. Chose: First. Why: Simple.\\n`\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/{id}.md`] = doc\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/check.sh`] = CHECK\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/design-review-001.md`] = REVIEW\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/idea-review-001.md`] = IDEA_REVIEW\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/guesses.md`] = guesses\n"
                + T * 3 + b"seed[`{ROOT}/issues/{id}/explainer.html`] = explainerPage(id, doc, CHECK, guesses)\n"
                + T * 2 + b"end\n",
                True,
            ),
            (
                "(3d) stub open and xdg-open in setup()",
                T * 2 + b"fs.writeFile(`{bin}/gh`, GH)\n"
                + T * 2 + b'process.exec("chmod", { "+x", `{bin}/gh` })\n',
                T * 2 + b"fs.writeFile(`{bin}/gh`, GH)\n"
                + T * 2 + b'for _, opener in { "open", "xdg-open" } do\n'
                + T * 3 + b"fs.writeFile(`{bin}/{opener}`, OPENER)\n"
                + T * 2 + b"end\n"
                + T * 2 + b'process.exec("chmod", { "+x", `{bin}/gh`, `{bin}/open`, `{bin}/xdg-open` })\n',
                True,
            ),
            (
                "(3e) yes y | script input for approve in human()",
                T + b"local function human(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result\n"
                + T * 2 + b'local argv = { "-q", "/dev/null", "./zn" }\n'
                + T * 2 + b"for _, a in args do\n"
                + T * 3 + b"table.insert(argv, a)\n"
                + T * 2 + b"end\n"
                + T * 2 + b'return fixture.exec(dir, "script", argv, { env = envWith(extra) })\n'
                + T + b"end\n",
                T + b"local function human(dir: string, args: { string }, extra: { [string]: string }?): fixture.Result\n"
                + T * 2 + b'if args[1] == "approve" then\n'
                + T * 3 + b"local argv = {\n"
                + T * 4 + b'"-c",\n'
                + T * 4 + b'\'yes y | script -q /dev/null sh -c "$0" _ "$@"\',\n'
                + T * 4 + b'\'./zn "$@"; echo "zn-exit=$?"\',\n'
                + T * 3 + b"}\n"
                + T * 3 + b"for _, a in args do\n"
                + T * 4 + b"table.insert(argv, a)\n"
                + T * 3 + b"end\n"
                + T * 3 + b'local r = fixture.exec(dir, "sh", argv, { env = envWith(extra) })\n'
                + T * 3 + b'local raw = (string.gsub(r.stdout, "\\r", ""))\n'
                + T * 3 + b'local code = string.match(raw, "zn%-exit=(%d+)")\n'
                + T * 3 + b'local cut = string.find(raw, "zn-exit=", 1, true)\n'
                + T * 3 + b"local out = if cut then string.sub(raw, 1, cut - 1) else raw\n"
                + T * 3 + b'return { ok = code == "0", code = tonumber(code or "1") or 1, stdout = out, stderr = r.stderr }\n'
                + T * 2 + b"end\n"
                + T * 2 + b'local argv = { "-q", "/dev/null", "./zn" }\n'
                + T * 2 + b"for _, a in args do\n"
                + T * 3 + b"table.insert(argv, a)\n"
                + T * 2 + b"end\n"
                + T * 2 + b'return fixture.exec(dir, "script", argv, { env = envWith(extra) })\n'
                + T + b"end\n",
                True,
            ),
            (
                "(3f) refresh c0012 explainer.html after reworked prep before commit",
                T * 3 + b"fs.writeFile(pDoc12, updated12)\n"
                + T * 3 + b'expectOk(tr(wtPrep12, { "status", "c0012", "prepared" }), "status c0012 prepared")\n'
                + T * 3 + b'fixture.git(wtPrep12, { "add", "-A" })\n',
                T * 3 + b"fs.writeFile(pDoc12, updated12)\n"
                + T * 3 + b'expectOk(tr(wtPrep12, { "status", "c0012", "prepared" }), "status c0012 prepared")\n'
                + T * 3 + b"fs.writeFile(\n"
                + T * 4 + b"`{wtPrep12}/{ROOT}/issues/c0012/explainer.html`,\n"
                + T * 4 + b"explainerPage(\n"
                + T * 5 + b'"c0012",\n'
                + T * 5 + b"updated12,\n"
                + T * 5 + b"CHECK,\n"
                + T * 5 + b"fs.readFile(`{wtPrep12}/{ROOT}/issues/c0012/guesses.md`)\n"
                + T * 4 + b")\n"
                + T * 3 + b")\n"
                + T * 3 + b'fixture.git(wtPrep12, { "add", "-A" })\n',
                True,
            ),
        ],
    ),
]

ALLOWED_PROMOTED = {rel for rel, _ in SPECS}

if SCOPE_ONLY:
    deleted = [
        line
        for line in git("diff", "--diff-filter=D", "--name-only", MB, "--", "z-nile/tests/acceptance")
        .decode()
        .splitlines()
        if line
    ]
    if deleted:
        fail("promoted acceptance spec(s) deleted:\n" + "\n".join(deleted))
    changed = [line for line in git("diff", "--name-only", MB).decode().splitlines() if line]
    bad = []
    for p in changed:
        if p in ("zn", "z-nile/README.md", "AGENTS.md"):
            bad.append(p)
        elif p.startswith(("z-nile/engine/", "z-nile/go/", "z-nile/lib/", "z-nile/templates/", "z-nile/app/")):
            bad.append(p)
        elif p.startswith(".trackers/z-nile/issues/f0339/") or p.startswith(".trackers/z-nile/issues/active/f0339/"):
            bad.append(p)
        elif p.startswith("z-nile/skills/") and not re.match(r"^z-nile/skills/[^/]+/lessons/", p):
            bad.append(p)
        elif p.startswith("z-nile/tests/acceptance/"):
            if p not in ALLOWED_PROMOTED and not p.startswith("z-nile/tests/acceptance/c0575/"):
                bad.append(p)
    if bad:
        fail("out-of-scope file(s) modified against merge base " + MB[:8] + ":\n" + "\n".join(bad))
    print(f"scope clean against merge base {MB[:8]} (no deleted promoted specs, no production/f0339/unrelated edits)")
    sys.exit(0)

for rel, hunks in SPECS:
    try:
        base = git("show", f"{MB}:{rel}")
    except subprocess.CalledProcessError:
        fail(f"{rel} is not in the merge base {MB[:8]}")
    target_path = OVERRIDES.get(rel, R / rel)
    try:
        now = target_path.read_bytes()
    except OSError:
        fail(f"{rel} is missing from the checkout")

    old_counts = [base.count(o) for _, o, _, _ in hunks]
    new_counts = [base.count(n) for _, _, n, _ in hunks]
    stale_ok = all(c == 1 for c in old_counts) and all(c == 0 for c in new_counts)
    landed_ok = all(c == 1 for c in new_counts) and all(
        (old_counts[idx] == 0) for idx, (_, _, _, gone) in enumerate(hunks) if gone
    )
    if stale_ok:
        expected, window = base, "stale base"
        for _, o, n, _ in hunks:
            expected = expected.replace(o, n, 1)
    elif landed_ok:
        expected, window = base, "landed base"
    else:
        detail = "; ".join(
            f"{label}: {oc} old and {nc} new occurrences"
            for (label, _, _, _), oc, nc in zip(hunks, old_counts, new_counts)
        )
        fail(
            f"{rel}: the base {MB[:8]} is neither the stale form c0575 was reviewed against nor the landed form ({detail}): "
            "stop for a re-prep"
        )

    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
        want = a[idx].decode(errors="replace") if idx < len(a) else "<end of file>"
        got = b[idx].decode(errors="replace") if idx < len(b) else "<end of file>"
        fail(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the reviewed c0575 hunks, first at line {idx + 1}:\n"
            f"  expected: {want}\n  found:    {got}\n(apply experiments/prototype.patch exactly; if the base moved, stop for a re-prep)"
        )
    print(f"{rel}: {window} {MB[:8]} OK")
