#!/usr/bin/env bash
# SessionStart hook: route TMPDIR and plain `mktemp` into <project>/.cache/.tmp (c0194).
# Quiet on stdout (stdout enters model context) and fail-open (exit 0 on any error).
set -u

[ -n "${CLAUDE_ENV_FILE:-}" ] || exit 0
proj="${CLAUDE_PROJECT_DIR:-}"
if [ -z "$proj" ] || [ ! -d "$proj" ]; then
	echo "session-tmp: CLAUDE_PROJECT_DIR missing or not a directory; TMPDIR left as it was" >&2
	exit 0
fi

zn="$proj/zn"
if [ ! -x "$zn" ]; then
	echo "session-tmp: $zn not executable; TMPDIR left as it was" >&2
	exit 0
fi

# Capture stdout only (stderr warnings must never pollute CLAUDE_ENV_FILE).
tmp_root="$("$zn" tmp root --dir "$proj")" || {
	echo "session-tmp: zn tmp root failed; TMPDIR left as it was" >&2
	exit 0
}

expected="$proj/.cache/.tmp"
case "$tmp_root" in
"$expected") ;;
*)
	# Also accept physical path equivalence.
	phys_proj="$(cd -P -- "$proj" 2>/dev/null && pwd -P || true)"
	if [ -z "$phys_proj" ] || [ "$tmp_root" != "$phys_proj/.cache/.tmp" ]; then
		echo "session-tmp: unexpected tmp root '$tmp_root'; TMPDIR left as it was" >&2
		exit 0
	fi
	;;
esac

{
	printf 'export TMPDIR=%s\n' "$tmp_root"
	printf 'case ":$PATH:" in *":%s/z-nile/shim:"*) ;; *) export PATH=%s/z-nile/shim:"$PATH" ;; esac\n' "$proj" "$proj"
} >>"$CLAUDE_ENV_FILE"

"$zn" tmp sweep --dir "$proj" >/dev/null || true
exit 0
