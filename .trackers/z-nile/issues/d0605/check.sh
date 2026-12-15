#!/usr/bin/env bash
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0605"

ac1_watch_check() {
	(
		cd "$ZN_ROOT" || exit 1
		lune run z-nile/watch-check || exit 1
		if [[ $A == "$HERE/acceptance" ]]; then
			local base expected actual
			base=$(git merge-base HEAD origin/main) || exit 1
			expected=$(
				git show "$base:pickman/tests/meta/fence.watch.txt" \
					| grep -vxF -e 'pickman/src/shared/Logic/Travel/init.luau' \
					| while IFS= read -r p; do [[ -f $p ]] && printf '%s\n' "$p"; done
			)
			actual=$(cat pickman/tests/meta/fence.watch.txt)
			if [[ $actual != "$expected" ]]; then
				echo "pickman/tests/meta/fence.watch.txt differs from base minus deleted entries" >&2
				diff -u <(printf '%s\n' "$expected") <(printf '%s\n' "$actual") >&2 || true
				exit 1
			fi
		fi
	)
}

ac4_diff_confined() {
	cd "$ZN_ROOT" || return 1
	python3 -I - "$ZN_ROOT" <<'PY'
import re, subprocess, sys

root = sys.argv[1]
base = subprocess.check_output(["git", "-C", root, "merge-base", "HEAD", "origin/main"], text=True).strip()
base_text = subprocess.check_output(
    ["git", "-C", root, "show", f"{base}:z-nile/tests/tooling/repo-fence.spec.luau"], text=True
).splitlines()

def find_line(needle: str) -> int:
    for idx, line in enumerate(base_text, 1):
        if needle in line:
            return idx
    raise SystemExit(f"cannot locate anchor in base repo-fence.spec.luau: {needle}")

allowed_start = find_line("local ALLOWED:")
exempt_start = find_line("local EXEMPT:")
exempt_end = find_line('EXEMPT[(string.gsub(dir, "/acceptance$", "")) .. "/check.sh"] = true') + 1
allowed_end = find_line("local EXEMPT_DIRS =") - 1
case_start = find_line('it("every git this run starts refuses ref updates in this repository"')
case_end = find_line('it("on macOS this run can write nothing in the checkout outside .cache"') - 1

diff = subprocess.check_output(
    ["git", "-C", root, "diff", "-U0", base, "--", "z-nile/tests/tooling/repo-fence.spec.luau"],
    text=True,
)
bad = []
for line in diff.splitlines():
    m = re.match(r"^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@", line)
    if not m:
        continue
    old_start = int(m.group(1))
    old_count = int(m.group(2)) if m.group(2) is not None else 1
    old_end = old_start if old_count == 0 else old_start + old_count - 1
    touches_exempt = not (old_end < exempt_start or old_start > exempt_end)
    in_allowed = allowed_start <= old_start and old_end <= allowed_end and not touches_exempt
    in_case = case_start <= old_start and old_end <= case_end
    if not (in_allowed or in_case):
        bad.append(f"hunk -{old_start},{old_count} outside ALLOWED ({allowed_start}-{allowed_end}, excluding EXEMPT {exempt_start}-{exempt_end}) and ref-guard case ({case_start}-{case_end})")
if bad:
    sys.stderr.write("repo-fence.spec.luau diff touches lines outside ALLOWED and the ref-guard case:\n  " + "\n  ".join(bad) + "\n")
    raise SystemExit(1)
PY
}

ac4_repo_fence() {
	if [[ $A == "$HERE/acceptance" ]]; then
		(ac4_diff_confined) || return 1
	fi
	lune run tests/run -- tests/tooling/repo-fence.spec.luau || return 1
	(cd "$ZN_ROOT/pickman" && lune run tests/run -- "${1#../pickman/}") || return 1
}

check "AC1: watch-check passes and pickman/tests/meta/fence.watch.txt drops only the deleted Travel path" \
	ac1_watch_check

check "AC2: watch-net extend filters missing paths from current and sources and refuses empty watch files" \
	lune run tests/run -- "$A/watch-extend.spec.luau"

check "AC3: repo-fence probes git hook config inside its fixture when jailed and keeps all guard checks active" \
	lune run tests/run -- "$A/repo-fence-hooks.spec.luau"

check "AC4: repo-fence diff stays confined and repo-fence plus pickman fence specs pass on the real checkout" \
	ac4_repo_fence "../pickman/tests/meta/fence.spec.luau"

finish
