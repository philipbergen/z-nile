# c0441 AC7: the thirteen overridden promoted acceptance specs equal their merge base with origin's published main
# (`git ls-remote origin refs/heads/main`, `git merge-base HEAD <tip>`) with exactly the reviewed c0441 hunks
# applied, byte for byte, so any dropped assertion, comment-join, or `do return end` short-circuit is red
# (zz-test: narrowing pins the whole file).
#
# Two windows (lesson z-design/exact-checks-compare-against-the-merge-base):
#   - stale base (before landing): each file in the merge base holds all old hunks and none of the new; the
#     working-tree file must equal the merge base with exactly the hunks applied.
#   - landed base (after landing on main): each file in the merge base already holds all new hunks and none
#     of the old; the working-tree file must equal that merge base unchanged.
# Any other base (partial hunks, wrong anchor count) fails closed: stop for a re-prep.
#
# Usage: python3 -I narrow.py <checkout> [--apply-to <dir>] [<target-path> <override-file>]
import pathlib
import subprocess
import sys

R = pathlib.Path(sys.argv[1])
APPLY_TO = None
OVERRIDE_TARGET = None
OVERRIDE_FILE = None
if len(sys.argv) > 3 and sys.argv[2] == "--apply-to":
    APPLY_TO = pathlib.Path(sys.argv[3])
elif len(sys.argv) > 3:
    OVERRIDE_TARGET = sys.argv[2]
    OVERRIDE_FILE = pathlib.Path(sys.argv[3])


def git(*args: str) -> bytes:
    return subprocess.run(["git", "-C", str(R), *args], capture_output=True, check=True).stdout


def fail(msg: str) -> None:
    print(msg)
    sys.exit(1)


if APPLY_TO is not None:
    MB = git("rev-parse", "HEAD").decode().strip()
else:
    try:
        tip = git("ls-remote", "origin", "refs/heads/main").decode().split()[0]
    except (subprocess.CalledProcessError, IndexError):
        fail("cannot read origin's main with git ls-remote (this check needs the network)")
    if subprocess.run(["git", "-C", str(R), "cat-file", "-e", tip + "^{commit}"], capture_output=True).returncode != 0:
        fail(f"origin's main {tip[:8]} is not fetched: fetch origin main first")
    MB = git("merge-base", "HEAD", tip).decode().strip()

T = b"\t"

SPECS = [
    (
        "z-nile/tests/acceptance/c0074/done-gate.spec.luau",
        [
            (
                "(1a) doneGate check reads cmd/done.luau and still forbids PICKMAN_DONE_GATE in both",
                T * 2
                + b'local main = fs.readFile(`{root}/z-nile/engine/main.luau`)\n'
                + T * 2
                + b't.expect(string.find(main, "doneGate(process.env)", 1, true) ~= nil).toBe(true)\n'
                + T * 2
                + b't.expect((string.find(main, "PICKMAN_DONE_GATE", 1, true))).toBe(nil)\n',
                T * 2
                + b"-- c0441 override: cmd.done moved to z-nile/engine/cmd/done.luau\n"
                + T * 2
                + b'local doneCmd = fs.readFile(`{root}/z-nile/engine/cmd/done.luau`)\n'
                + T * 2
                + b'local main = fs.readFile(`{root}/z-nile/engine/main.luau`)\n'
                + T * 2
                + b't.expect(string.find(doneCmd, "doneGate(process.env)", 1, true) ~= nil).toBe(true)\n'
                + T * 2
                + b't.expect((string.find(doneCmd, "PICKMAN_DONE_GATE", 1, true))).toBe(nil)\n'
                + T * 2
                + b't.expect((string.find(main, "PICKMAN_DONE_GATE", 1, true))).toBe(nil)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0081/publish-guard.spec.luau",
        [
            (
                "(2a) walk every engine Luau file (including cmd/) instead of main.luau alone",
                T
                + b'it("main.luau refuses a stale tree right before every publish.commit but remap\'s", function()\n'
                + T * 2
                + b"-- c0120 override: specs run from z-nile's home, so the engine is z-nile's engine/\n"
                + T * 2
                + b'local found = mentions(fs.readFile("engine/main.luau"))\n'
                + T * 2
                + b"t.expect(#found > 0).toBe(true)\n"
                + T * 2
                + b"local others = 0\n"
                + T * 2
                + b"for _, m in found do\n"
                + T * 3
                + b't.expect(string.find(m.code, "publish.commit(", 1, true) ~= nil).toBe(true) -- a call, never an alias\n'
                + T * 3
                + b'if m.fn ~= "cmd.remap" then\n'
                + T * 4
                + b"others += 1\n"
                + T * 4
                + b"t.expect(m.refused).toBe(true)\n"
                + T * 3
                + b"end\n"
                + T * 2
                + b"end\n"
                + T * 2
                + b"t.expect(others > 0).toBe(true)\n"
                + T
                + b"end)\n",
                T
                + b'it("engine refuses a stale tree right before every publish.commit but remap\'s", function()\n'
                + T * 2
                + b"-- c0441 override: main.luau split into engine/cmd/*.luau and shared modules; scan all of engine/\n"
                + T * 2
                + b"local files: { string } = {}\n"
                + T * 2
                + b"local function walk(dir: string)\n"
                + T * 3
                + b"for _, name in fs.readDir(dir) do\n"
                + T * 4
                + b"local p = `{dir}/{name}`\n"
                + T * 4
                + b"if fs.isDir(p) then\n"
                + T * 5
                + b"walk(p)\n"
                + T * 4
                + b'elseif string.match(name, "%.luau$") and p ~= "engine/publish.luau" then\n'
                + T * 5
                + b"table.insert(files, p)\n"
                + T * 4
                + b"end\n"
                + T * 3
                + b"end\n"
                + T * 2
                + b"end\n"
                + T * 2
                + b'walk("engine")\n'
                + T * 2
                + b"table.sort(files)\n"
                + T * 2
                + b"local total, others = 0, 0\n"
                + T * 2
                + b"for _, file in files do\n"
                + T * 3
                + b"for _, m in mentions(fs.readFile(file)) do\n"
                + T * 4
                + b"total += 1\n"
                + T * 4
                + b't.expect(string.find(m.code, "publish.commit(", 1, true) ~= nil).toBe(true) -- a call, never an alias\n'
                + T * 4
                + b'if file ~= "engine/cmd/remap.luau" then\n'
                + T * 5
                + b"others += 1\n"
                + T * 5
                + b"t.expect(m.refused).toBe(true)\n"
                + T * 4
                + b"end\n"
                + T * 3
                + b"end\n"
                + T * 2
                + b"end\n"
                + T * 2
                + b"t.expect(total > 0).toBe(true)\n"
                + T * 2
                + b"t.expect(others > 0).toBe(true)\n"
                + T
                + b"end)\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0115/docs.spec.luau",
        [
            (
                "(3a) zz-rules busy row names FREEZES in z-nile/engine/cmd/busy.luau",
                T * 4
                + b'"Each move\'s freeze (`FREEZES` in `z-nile/engine/main.luau`) is on only while every path given lies inside the move\'s own",\n',
                T * 4
                + b"-- c0441 override: FREEZES moved from main.luau to cmd/busy.luau\n"
                + T * 4
                + b'"Each move\'s freeze (`FREEZES` in `z-nile/engine/cmd/busy.luau`) is on only while every path given lies inside the move\'s own",\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0118/metrics.spec.luau",
        [
            (
                "(4a) read metrics counters from z-nile/engine/cmd/metrics.luau",
                T
                + b'local text = fs.readFile(`{TOP}/z-nile/engine/main.luau`)\n',
                T
                + b"-- c0441 override: metrics moved to z-nile/engine/cmd/metrics.luau\n"
                + T
                + b'local text = fs.readFile(`{TOP}/z-nile/engine/cmd/metrics.luau`)\n',
                True,
            ),
            (
                "(4b) error message names cmd/metrics.luau",
                T * 4
                + b'error(`z-nile/engine/main.luau has no local function {name} (c0116\'s metrics counter)`)\n',
                T * 4
                + b'error(`z-nile/engine/cmd/metrics.luau has no local function {name} (c0116\'s metrics counter)`)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0239/done.spec.luau",
        [
            (
                "(5a) read done command from z-nile/engine/cmd/done.luau",
                b'local main = fs.readFile(`{root}/z-nile/engine/main.luau`)\n'
                + b"local function says(line: string)\n"
                + T
                + b"if string.find(main, line, 1, true) == nil then\n"
                + T * 2
                + b"error(`z-nile/engine/main.luau does not say: {line}`)\n"
                + T
                + b"end\n"
                + b"end\n",
                b"-- c0441 override: done moved to z-nile/engine/cmd/done.luau\n"
                + b'local main = fs.readFile(`{root}/z-nile/engine/cmd/done.luau`)\n'
                + b"local function says(line: string)\n"
                + T
                + b"if string.find(main, line, 1, true) == nil then\n"
                + T * 2
                + b"error(`z-nile/engine/cmd/done.luau does not say: {line}`)\n"
                + T
                + b"end\n"
                + b"end\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0239/land.spec.luau",
        [
            (
                "(6a) read land command from z-nile/engine/cmd/land.luau",
                T * 2 + b'local main = fs.readFile(`{root}/z-nile/engine/main.luau`)\n',
                T * 2
                + b"-- c0441 override: land moved to z-nile/engine/cmd/land.luau\n"
                + T * 2
                + b'local main = fs.readFile(`{root}/z-nile/engine/cmd/land.luau`)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0322/wiring.spec.luau",
        [
            (
                "(7a) recordAndCommit moved to engine/recording.luau",
                T * 2
                + b'local commit = code(fs.readFile("engine/main.luau"), "local function recordAndCommit(")\n'
                + T * 2
                + b't.expect(count(commit, "ledger.commitRows(")).toBe(1)\n',
                T * 2
                + b"-- c0441 override: recordAndCommit moved to engine/recording.luau\n"
                + T * 2
                + b'local commit = code(fs.readFile("engine/recording.luau"), "local function recordAndCommit(")\n'
                + T * 2
                + b't.expect(count(commit, "ledger.commitRows(")).toBe(1)\n',
                True,
            ),
            (
                "(7b) second recordAndCommit case reads engine/recording.luau",
                T * 2
                + b'local commit = code(fs.readFile("engine/main.luau"), "local function recordAndCommit(")\n'
                + T * 2
                + b't.expect(has(commit, "print(`session: {reading.note}`)")).toBe(true)\n',
                T * 2
                + b"-- c0441 override: recordAndCommit moved to engine/recording.luau\n"
                + T * 2
                + b'local commit = code(fs.readFile("engine/recording.luau"), "local function recordAndCommit(")\n'
                + T * 2
                + b't.expect(has(commit, "print(`session: {reading.note}`)")).toBe(true)\n',
                True,
            ),
            (
                "(7c) finish row moved to engine/cmd/finish.luau",
                T * 2
                + b't.expect(has(fs.readFile("engine/main.luau"), "subject = `finish {reading.note}`,")).toBe(true)\n',
                T * 2
                + b"-- c0441 override: finish moved to engine/cmd/finish.luau\n"
                + T * 2
                + b't.expect(has(fs.readFile("engine/cmd/finish.luau"), "subject = `finish {reading.note}`,")).toBe(true)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0369/docs.spec.luau",
        [
            (
                "(8a) check approve wording in cmd/done.luau and gone in main.luau, cmd/done.luau and cmd/approve.luau",
                T * 3
                + b't.expect(holds("z-nile/engine/main.luau", gone)).toEqual({})\n'
                + T * 3
                + b't.expect(holds("zn", gone)).toEqual({})\n'
                + T * 3
                + b't.expect(holds("z-nile/engine/work.luau", gone)).toEqual({})\n'
                + T * 3
                + b"-- work next's wait (f0399) named the raft's worktree\n"
                + T * 3
                + b't.expect(holds("z-nile/engine/work.luau", { "in its worktree (" })).toEqual({})\n'
                + T * 3
                + b't.expect(lacks("z-nile/engine/work.luau", {\n'
                + T * 4
                + b'\'./zn approve {table.concat(ids, ", ")} from anywhere in the checkout (\',\n'
                + T * 3
                + b"})).toEqual({})\n"
                + T * 3
                + b't.expect(lacks("z-nile/engine/main.luau", {\n'
                + T * 4
                + b'"The person runs ./zn approve <id> in a terminal, from anywhere in the checkout;",\n'
                + T * 3
                + b"})).toEqual({})\n",
                T * 3
                + b"-- c0441 override: done and approve moved to z-nile/engine/cmd/{done,approve}.luau\n"
                + T * 3
                + b't.expect(holds("z-nile/engine/main.luau", gone)).toEqual({})\n'
                + T * 3
                + b't.expect(holds("z-nile/engine/cmd/done.luau", gone)).toEqual({})\n'
                + T * 3
                + b't.expect(holds("z-nile/engine/cmd/approve.luau", gone)).toEqual({})\n'
                + T * 3
                + b't.expect(holds("zn", gone)).toEqual({})\n'
                + T * 3
                + b't.expect(holds("z-nile/engine/work.luau", gone)).toEqual({})\n'
                + T * 3
                + b"-- work next's wait (f0399) named the raft's worktree\n"
                + T * 3
                + b't.expect(holds("z-nile/engine/work.luau", { "in its worktree (" })).toEqual({})\n'
                + T * 3
                + b't.expect(lacks("z-nile/engine/work.luau", {\n'
                + T * 4
                + b'\'./zn approve {table.concat(ids, ", ")} from anywhere in the checkout (\',\n'
                + T * 3
                + b"})).toEqual({})\n"
                + T * 3
                + b't.expect(lacks("z-nile/engine/cmd/done.luau", {\n'
                + T * 4
                + b'"The person runs ./zn approve <id> in a terminal, from anywhere in the checkout;",\n'
                + T * 3
                + b"})).toEqual({})\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0455/docs.spec.luau",
        [
            (
                "(9a) LESSONS_USAGE moved to z-nile/engine/cmd/lessons.luau",
                T * 2
                + b'local main = read("z-nile/engine/main.luau")\n'
                + T * 2
                + b'local first = string.find(main, "--graduate", 1, true)\n'
                + T * 2
                + b"t.expect(first ~= nil).toBe(true)\n"
                + T * 2
                + b'local usage = string.match(main, "LESSONS_USAGE = (.-)\\n\\n") or ""\n'
                + T * 2
                + b't.expect(has(usage, "--graduate")).toBe(true)\n',
                T * 2
                + b"-- c0441 override: LESSONS_USAGE moved to z-nile/engine/cmd/lessons.luau\n"
                + T * 2
                + b'local main = read("z-nile/engine/main.luau")\n'
                + T * 2
                + b'local first = string.find(main, "--graduate", 1, true)\n'
                + T * 2
                + b"t.expect(first ~= nil).toBe(true)\n"
                + T * 2
                + b'local lessonsCmd = read("z-nile/engine/cmd/lessons.luau")\n'
                + T * 2
                + b'local usage = string.match(lessonsCmd, "LESSONS_USAGE = (.-)\\n\\n") or ""\n'
                + T * 2
                + b't.expect(has(usage, "--graduate")).toBe(true)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0466/wiring.spec.luau",
        [
            (
                "(10a) read each command body from z-nile/engine/cmd/<name>.luau and model wiring from cmd/model.luau",
                b"-- the text of `function cmd.<name>` up to the next `\\nfunction cmd.`\n"
                + b"local function body(text: string, name: string): string\n"
                + T
                + b"local from = string.find(text, `function cmd.{name}(`, 1, true) or 1\n"
                + T
                + b'local to = string.find(text, "\\nfunction cmd.", from + 1, true) or #text\n'
                + T
                + b"return string.sub(text, from, to)\n"
                + b"end\n"
                + b"\n"
                + b'return t.spec("c0466 wiring", function(it)\n'
                + T
                + b'local main = read("z-nile/engine/main.luau")\n'
                + T
                + b'it("AC6: finish runs the preflight after its own check and before the affected specs", function()\n'
                + T * 2
                + b'local f = body(main, "finish")\n'
                + T * 2
                + b'local a = string.find(f, "preflight.run", 1, true)\n'
                + T * 2
                + b'local b = string.find(f, "z-nile/affected", 1, true)\n'
                + T * 2
                + b"t.expect(a ~= nil and b ~= nil and (a :: number) < (b :: number)).toBe(true)\n"
                + T * 2
                + b't.expect(has(f, "finish: preflight")).toBe(true)\n'
                + T
                + b"end)\n"
                + T
                + b'it("AC6: the dispatcher appends the filed-review line to the trail beside its print", function()\n'
                + T * 2
                + b'local d = read("z-nile/engine/dispatcher.luau")\n'
                + T * 2
                + b't.expect(has(d, "autospend.filedLine(")).toBe(true)\n'
                + T * 2
                + b't.expect(has(d, "filed.log")).toBe(true)\n'
                + T * 2
                + b't.expect(has(read("z-nile/engine/main.luau"), "filed.log")).toBe(true)\n'
                + T * 2
                + b'local a = string.find(d, "autospend.filedLine(", 1, true)\n'
                + T * 2
                + b't.expect(a ~= nil and (string.find(d, "the review is", 1, true) :: number) < (a :: number) + 400)\n'
                + T * 3
                + b".toBe(true)\n"
                + T
                + b"end)\n"
                + T
                + b"it(\n"
                + T * 2
                + b'"AC6: land, status and model call the automatic writer; the writer refuses the main checkout softly",\n'
                + T * 2
                + b"function()\n"
                + T * 3
                + b't.expect(has(body(main, "land"), "autospend.row(")).toBe(true)\n'
                + T * 3
                + b't.expect(has(body(main, "status"), "autospend.row(")).toBe(true)\n'
                + T * 3
                + b't.expect(has(read("z-nile/engine/modelcmd.luau"), "autospend.row(")).toBe(true)\n'
                + T * 3
                + b't.expect(has(main, "spend: not recorded (main checkout")).toBe(true)\n'
                + T * 2
                + b"end\n"
                + T
                + b")\n",
                b"-- c0441 override: each command body lives in z-nile/engine/cmd/<name>.luau\n"
                + b"local function body(_text: string, name: string): string\n"
                + T
                + b"return read(`z-nile/engine/cmd/{name}.luau`)\n"
                + b"end\n"
                + b"\n"
                + b'return t.spec("c0466 wiring", function(it)\n'
                + T
                + b'local main = read("z-nile/engine/main.luau")\n'
                + T
                + b'it("AC6: finish runs the preflight after its own check and before the affected specs", function()\n'
                + T * 2
                + b'local f = body(main, "finish")\n'
                + T * 2
                + b'local a = string.find(f, "preflight.run", 1, true)\n'
                + T * 2
                + b'local b = string.find(f, "z-nile/affected", 1, true)\n'
                + T * 2
                + b"t.expect(a ~= nil and b ~= nil and (a :: number) < (b :: number)).toBe(true)\n"
                + T * 2
                + b't.expect(has(f, "finish: preflight")).toBe(true)\n'
                + T
                + b"end)\n"
                + T
                + b'it("AC6: the dispatcher appends the filed-review line to the trail beside its print", function()\n'
                + T * 2
                + b'local d = read("z-nile/engine/dispatcher.luau")\n'
                + T * 2
                + b't.expect(has(d, "autospend.filedLine(")).toBe(true)\n'
                + T * 2
                + b't.expect(has(d, "filed.log")).toBe(true)\n'
                + T * 2
                + b't.expect(has(read("z-nile/engine/cmd/model.luau"), "filed.log")).toBe(true)\n'
                + T * 2
                + b'local a = string.find(d, "autospend.filedLine(", 1, true)\n'
                + T * 2
                + b't.expect(a ~= nil and (string.find(d, "the review is", 1, true) :: number) < (a :: number) + 400)\n'
                + T * 3
                + b".toBe(true)\n"
                + T
                + b"end)\n"
                + T
                + b"it(\n"
                + T * 2
                + b'"AC6: land, status and model call the automatic writer; the writer refuses the main checkout softly",\n'
                + T * 2
                + b"function()\n"
                + T * 3
                + b't.expect(has(body(main, "land"), "autospend.row(")).toBe(true)\n'
                + T * 3
                + b't.expect(has(body(main, "status"), "autospend.row(")).toBe(true)\n'
                + T * 3
                + b't.expect(has(read("z-nile/engine/modelcmd.luau"), "autospend.row(")).toBe(true)\n'
                + T * 3
                + b't.expect(has(body(main, "model"), "spend: not recorded (main checkout")).toBe(true)\n'
                + T * 2
                + b"end\n"
                + T
                + b")\n",
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/c0493/promote-isolation.spec.luau",
        [
            (
                "(11a) promoted-spec banner moved to z-nile/engine/cmd/done.luau",
                T * 2 + b'local mainText = fs.readFile(`{TOP}/z-nile/engine/main.luau`)\n',
                T * 2
                + b"-- c0441 override: done banner moved to z-nile/engine/cmd/done.luau\n"
                + T * 2
                + b'local mainText = fs.readFile(`{TOP}/z-nile/engine/cmd/done.luau`)\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0464/docs.spec.luau",
        [
            (
                "(12a) raised-raft ready wording moved to z-nile/engine/cmd/done.luau",
                T * 3 + b'for _, rel in { "z-nile/engine/light.luau", "z-nile/engine/main.luau" } do\n',
                T * 3
                + b"-- c0441 override: done moved to z-nile/engine/cmd/done.luau\n"
                + T * 3
                + b'for _, rel in { "z-nile/engine/light.luau", "z-nile/engine/cmd/done.luau" } do\n',
                True,
            ),
        ],
    ),
    (
        "z-nile/tests/acceptance/f0472/docs.spec.luau",
        [
            (
                "(13a) refuseInMainCheckout(\"salvage\" moved to z-nile/engine/cmd/salvage.luau",
                T * 2 + b't.expect(has(main, \'refuseInMainCheckout("salvage"\')).toBe(true)\n',
                T * 2
                + b"-- c0441 override: salvage moved to z-nile/engine/cmd/salvage.luau\n"
                + T * 2
                + b'local salvage = read("z-nile/engine/cmd/salvage.luau")\n'
                + T * 2
                + b't.expect(has(salvage, \'refuseInMainCheckout("salvage"\')).toBe(true)\n',
                True,
            ),
        ],
    ),
]

for rel, hunks in SPECS:
    try:
        base = git("show", f"{MB}:{rel}")
    except subprocess.CalledProcessError:
        fail(f"{rel} is not in the merge base {MB[:8]}")

    if APPLY_TO is not None:
        out_bytes = base
        for label, o, n, _ in hunks:
            if out_bytes.count(o) != 1:
                fail(f"{rel}: {label}: expected 1 occurrence of old hunk, found {out_bytes.count(o)}")
            out_bytes = out_bytes.replace(o, n, 1)
        dest = APPLY_TO / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(out_bytes)
        print(f"applied {rel}")
        continue

    target_path = OVERRIDE_FILE if (OVERRIDE_TARGET == rel and OVERRIDE_FILE is not None) else R / rel
    try:
        now = target_path.read_bytes()
    except OSError:
        fail(f"{rel} is missing from the checkout")

    old_counts = [base.count(o) for _, o, _, _ in hunks]
    new_counts = [base.count(n) for _, _, n, _ in hunks]
    stale_ok = all(c == 1 for c in old_counts) and all(c == 0 for c in new_counts)
    landed_ok = all(c == 1 for c in new_counts) and all(
        (old_counts[i] == 0) for i, (_, _, _, gone) in enumerate(hunks) if gone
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
            f"{rel}: the base {MB[:8]} is neither the stale form c0441 was reviewed against nor the landed form ({detail}): "
            "stop for a re-prep"
        )

    if now != expected:
        a, b = expected.split(b"\n"), now.split(b"\n")
        idx = next((k for k in range(min(len(a), len(b))) if a[k] != b[k]), min(len(a), len(b)))
        want = a[idx].decode(errors="replace") if idx < len(a) else "<end of file>"
        got = b[idx].decode(errors="replace") if idx < len(b) else "<end of file>"
        fail(
            f"{rel}: differs from its merge base {MB[:8]} with exactly the reviewed c0441 hunks, first at line {idx + 1}:\n"
            f"  expected: {want}\n  found:    {got}\n(if the base moved, stop for a re-prep)"
        )
    print(f"{rel}: {window} {MB[:8]} OK")
