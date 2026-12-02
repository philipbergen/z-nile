#!/usr/bin/env bash
# Reproducible throwaway-clone verification for c0493 (E1: static + narrow.py windows/mutants,
# E2: promoted-place repo-fence + promote-check + check.sh, E3: affected gate + slow.tsv specs).
# Run via: ./zn run --time 1800 -- bash z-nile/.tracker/issues/c0493/experiments/proto-run.sh
set -euo pipefail

ROOT="$(git rev-parse --show-toplevel)"
REAL_GIT="$(git rev-parse --path-format=absolute --git-common-dir)"
ISSUE="$ROOT/z-nile/.tracker/issues/c0493"
DIR="$(mktemp -d "${TMPDIR:-/tmp}/c0493-proto.XXXXXX")"
trap 'rm -rf "$DIR"' EXIT
case "$DIR" in "$ROOT"/*) echo "TMPDIR inside checkout" >&2; exit 2 ;; esac

# Drop dispatcher wrapper / step env so the clone uses its own bare origin cleanly
unset ZN_DISPATCH ZN_PUBLISH_BROKER ZN_DISPATCH_CLI ZN_DISPATCH_DIR ZN_WORKER ZN_WORKER_PID ZN_CLI GH_TOKEN GITHUB_TOKEN || true
PATH="$(printf '%s' "$PATH" | awk -v RS=: -v ORS=: '$0 !~ /z-nile\/bin$/' | sed 's/:$//')"
export PATH
export PICKMAN_FENCE_REAL_GIT="${PICKMAN_FENCE_REAL_GIT:+$PICKMAN_FENCE_REAL_GIT:}$REAL_GIT"

BARE="$DIR/origin.git"
WORK="$DIR/work"
git clone -q --bare "$ROOT" "$BARE"
git clone -q --no-hardlinks "$BARE" "$WORK"
case "$(git -C "$WORK" remote get-url origin)" in
  "$DIR"/*) ;;
  *) echo "clone origin does not lie under temp dir" >&2; exit 2 ;;
esac
# Ensure bare origin's refs/heads/main points at our clone's base commit
git -C "$WORK" push -qf origin HEAD:refs/heads/main
git -C "$WORK" fetch -q origin main
git -C "$WORK" checkout -q -b c0493-proto

# Copy c0493 prep folder (acceptance specs, narrow.py, check.sh, experiments) into clone
rm -rf "$WORK/z-nile/.tracker/issues/c0493"
cp -R "$ISSUE" "$WORK/z-nile/.tracker/issues/c0493"

# Apply experiments/prototype.patch cleanly
git -C "$WORK" apply --check "$ISSUE/experiments/prototype.patch"
git -C "$WORK" apply "$ISSUE/experiments/prototype.patch"
git -C "$WORK" -c user.name=proto -c user.email=proto@example.invalid add -A
git -C "$WORK" -c user.name=proto -c user.email=proto@example.invalid commit -qm "c0493 prototype"

cd "$WORK"

echo "=== E1: narrow.py stale-base + mutants + landed-base ==="
python3 -I "$WORK/z-nile/.tracker/issues/c0493/acceptance/narrow.py" "$WORK"

# Mutant 1: delete an assertion in d0297/select.spec.luau
M1="$DIR/m1.luau"
grep -v 'sel.affected(c, { SRC })).toEqual({ PROMOTED, SPEC })' "$WORK/z-nile/tests/acceptance/d0297/select.spec.luau" > "$M1"
if python3 -I "$WORK/z-nile/.tracker/issues/c0493/acceptance/narrow.py" "$WORK" "z-nile/tests/acceptance/d0297/select.spec.luau" "$M1"; then
  echo "ERROR: narrow.py failed to kill deleted-assertion mutant" >&2; exit 1
fi
# Mutant 2: comment-join in c0049/spec-isolation.spec.luau
M2="$DIR/m2.luau"
python3 -c '
import pathlib, sys
t = pathlib.Path(sys.argv[1]).read_text()
pathlib.Path(sys.argv[2]).write_text(t.replace("return t.spec(", "--[[ ]] return t.spec(", 1))
' "$WORK/z-nile/tests/acceptance/c0049/spec-isolation.spec.luau" "$M2"
if python3 -I "$WORK/z-nile/.tracker/issues/c0493/acceptance/narrow.py" "$WORK" "z-nile/tests/acceptance/c0049/spec-isolation.spec.luau" "$M2"; then
  echo "ERROR: narrow.py failed to kill comment-join mutant" >&2; exit 1
fi
# Mutant 3: do return end short-circuit in c0239/stop.spec.luau
M3="$DIR/m3.luau"
python3 -c '
import pathlib, sys
t = pathlib.Path(sys.argv[1]).read_text()
pathlib.Path(sys.argv[2]).write_text(t.replace("expectScope({ \"pickman/src/A.luau\" }, \"pickman\")", "do return end\n\t\texpectScope({ \"pickman/src/A.luau\" }, \"pickman\")", 1))
' "$WORK/z-nile/tests/acceptance/c0239/stop.spec.luau" "$M3"
if python3 -I "$WORK/z-nile/.tracker/issues/c0493/acceptance/narrow.py" "$WORK" "z-nile/tests/acceptance/c0239/stop.spec.luau" "$M3"; then
  echo "ERROR: narrow.py failed to kill do-return-end mutant" >&2; exit 1
fi
echo "E1_MUTANTS_KILLED: 3/3"

echo "=== E2: promoted-place repo-fence + static + promote-check + check c0493 ==="
mkdir -p "$WORK/z-nile/tests/acceptance/c0493"
cp -R "$WORK/z-nile/.tracker/issues/c0493/acceptance/." "$WORK/z-nile/tests/acceptance/c0493/"
(cd "$WORK/z-nile" && lune run tests/run -- tests/tooling/repo-fence.spec.luau)
rm -rf "$WORK/z-nile/tests/acceptance/c0493"
./zn promote-check c0493
./zn check c0493

echo "=== E3: z-nile/check.sh --affected (all non-slow affected specs) + slow.tsv guarded specs ==="
bash z-nile/check.sh --affected --base origin/main
(cd "$WORK/z-nile" && lune run tests/run -- \
  tests/acceptance/c0001/tracker-lifecycle.spec.luau \
  tests/acceptance/c0008/done-order.spec.luau \
  tests/acceptance/c0120/promote-home.spec.luau \
  tests/acceptance/c0239/stop.spec.luau)

echo "=== E1 landed-base window check ==="
git -C "$WORK" push -qf origin HEAD:refs/heads/main
git -C "$WORK" fetch -q origin main
python3 -I "$WORK/z-nile/.tracker/issues/c0493/acceptance/narrow.py" "$WORK"

echo "ALL_EXPERIMENTS_PASSED"
