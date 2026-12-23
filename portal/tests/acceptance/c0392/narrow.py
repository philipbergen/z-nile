# c0392 AC1: c0210's promoted folder and finished check.sh are exactly c0210's bound files (R0392) with
# lobby-start.spec and the AC11 check removed, and nothing else changed, added or left naming the file. Read as bytes,
# compared byte for byte (a git blob id is the SHA-1 of "blob <size>\0" and the bytes, so a deleted assertion, a line
# joined onto a comment, an added `do return end` or a changed line ending is red):
# - every other file of portal/tests/acceptance/c0210/ is its blob in c0210's bound promotion (R0392, fbd0e9cd18), and
#   the folder holds exactly those 11 files and watch files (`./zn finish` writes them), so lobby-start.spec is gone
#   and nothing is added;
# - c0210's finished check.sh (.trackers/portal/issues/done/c0210/check.sh) is its bound blob 0111de4a with exactly
#   the two lines of the AC11 check removed, which is blob 64800845 (c0392's pre-ready tracker PR,
#   experiments/c0210-check.patch);
# - outside every record folder (each project's .trackers/ or legacy .tracker/, and every skill's lessons/, which
#   harvests write: c0392 design review 001 F3) and this file's own folder, no tracked or untracked file names
#   lobby-start, and no check.sh anywhere names lobby-start.spec.luau.
# It holds from c0392's finish on, until the next item that changes c0210's files (f0187's chore removes way-back.spec
# and AC10). It is no spec: only c0392's check.sh runs it, so it charges no later editor of these files.
# Usage: python3 -I narrow.py <checkout>.
import hashlib, os, pathlib, subprocess, sys

R = pathlib.Path(sys.argv[1])
DONE = R / ".trackers/portal/issues/done/c0210"
PROMOTED = R / "portal/tests/acceptance/c0210"
GONE = "lobby-start.spec.luau"
CHECK_BASE = "0111de4a2c11ebbe044aae11734bd5cd0f575a33"
CHECK_AFTER = "64800845a5ae99cbacec6c536fe08b863dec3365"
AC11 = (
    b'check "AC11: until f0209, the start place publishes pickman\'s lobby after the game place, told GamePlaceId,'
    b" the output exactly version and lobby_version, and --place Portal runs the lobby's runtime scripts there"
    b' (f0209\'s chore removes this check)" \\\n\tlune run tests/run -- "$A/lobby-start.spec.luau"\n'
)
KEEP = {
    "build.spec.luau": "af489770685c13066cb36f56e18fa4f128c69a72",
    "deploy.spec.luau": "2bcbd0d56fd220a8386c76a580b13beb03b7d207",
    "games.spec.luau": "5d32444242929de8c96ed8cfd52fb280b148c9ce",
    "layout.spec.luau": "d00a41574b29ea88cfdd62a1a5beff08d0968b93",
    "manifest.spec.luau": "52591311187c2c9b3f7d7a2230bb9ed3cb24625c",
    "overrides.patch": "73e27a98b0c9a73f53aa0d7ccc39d7dbcc078cd4",
    "overrides.sh": "2a37fcbe7886b22b6632ff2c2643f581acff8d19",
    "plan.spec.luau": "cd89362a2130809dd8af3be6ec0fe4da3ce04252",
    "runtime.spec.luau": "408e798a40867d586ab497b0dc9a7f26abfb47ef",
    "way-back.spec.luau": "6c302c6f9c473400b7d16f878058c41e8027c6f4",
    "workflow.spec.luau": "cde06116d2f92913b163c8483120bc22e6772508",
}
problems = []


def blob(data):
    return hashlib.sha1(b"blob %d\0" % len(data) + data).hexdigest()


def watch(name):
    return name == "watch.txt" or name.endswith(".watch.txt")


def grep(*args):
    r = subprocess.run(["git", "-C", str(R), "grep", "-l", "-F", *args], capture_output=True, text=True)
    if r.returncode not in (0, 1):
        sys.exit(f"git grep failed: {r.stderr.strip()}")
    return [p for p in r.stdout.splitlines() if p]


if not DONE.is_dir() or not PROMOTED.is_dir():
    sys.exit("c0210 is not done: .trackers/portal/issues/done/c0210 and portal/tests/acceptance/c0210 must both exist")
if (DONE / "acceptance").exists():
    problems.append(".trackers/portal/issues/done/c0210/acceptance exists: its check.sh would run that folder")

# c0210's finished check.sh: the bound blob with exactly the AC11 check removed
base = subprocess.run(["git", "-C", str(R), "cat-file", "blob", CHECK_BASE], capture_output=True).stdout
if blob(base) != CHECK_BASE:
    sys.exit(f"c0210's bound check.sh (blob {CHECK_BASE[:8]}) is not in this repository: fetch origin main")
if base.count(AC11) != 1:
    sys.exit(f"c0210's bound check.sh holds the AC11 check {base.count(AC11)} times, not once")
want = base.replace(AC11, b"")
if blob(want) != CHECK_AFTER:
    sys.exit(f"the bound check.sh without AC11 is blob {blob(want)[:8]}, not the reviewed {CHECK_AFTER[:8]}")
got = (DONE / "check.sh").read_bytes()
if got == base:
    problems.append(".trackers/portal/issues/done/c0210/check.sh still runs AC11: c0392's pre-ready tracker PR is missing")
elif got != want:
    problems.append(f".trackers/portal/issues/done/c0210/check.sh is blob {blob(got)[:8]}, not {CHECK_AFTER[:8]} "
                    "(the bound file with only the AC11 check removed)")

# the promoted folder: exactly the kept files, each its bound blob, and watch files
names = sorted(os.listdir(PROMOTED))
for name in names:
    path = PROMOTED / name
    if watch(name) and path.is_file():
        continue
    if name == GONE:
        problems.append(f"portal/tests/acceptance/c0210/{GONE} is still there")
    elif name not in KEEP or not path.is_file():
        problems.append(f"portal/tests/acceptance/c0210/{name} is not one of c0210's reviewed files")
    elif blob(path.read_bytes()) != KEEP[name]:
        problems.append(f"portal/tests/acceptance/c0210/{name} is blob {blob(path.read_bytes())[:8]}, not c0210's "
                        f"{KEEP[name][:8]}")
for name in KEEP:
    if name not in names:
        problems.append(f"portal/tests/acceptance/c0210/{name} is missing")

# nothing outside the records (trackers, lessons) names the removed file, and no check.sh runs it
mine = os.path.relpath(os.path.dirname(os.path.realpath(__file__)), os.path.realpath(R))
excl = [] if (mine == "." or mine.startswith(".." + os.sep) or mine == "..") else [f":(exclude){mine}"]
for path in grep(
    "--untracked",
    "lobby-start",
    "--",
    ".",
    ":(exclude,glob)**/.trackers/**",
    ":(exclude,glob)**/.tracker/**",
    ":(exclude,glob)**/lessons/**",
    *excl,
):
    problems.append(f"{path} names lobby-start")
for path in grep("--untracked", GONE, "--", ":(glob)**/check.sh", *excl):
    problems.append(f"{path} names {GONE}")

for p in problems:
    print(p)
sys.exit(1 if problems else 0)
