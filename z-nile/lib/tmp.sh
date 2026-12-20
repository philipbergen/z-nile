# POSIX helpers for temporary trees under <checkout>/.cache/.tmp (c0194).
# Zero Lune, zero Perl: usable by check.sh, par.sh, and bootstrap scripts.

_pickman_tmp_refuse_link() {
	if [ -L "$1" ] || { [ -e "$1" ] && [ ! -d "$1" ]; }; then
		echo "$1 is not a plain folder (a symlink or a file); refusing. Stop and report this." >&2
		return 1
	fi
}

_pickman_tmp_root_of() {
	# Picks $TMPDIR when inside (or equal to) a .cache/.tmp, else the current checkout's .cache/.tmp.
	# Fails closed if .cache, .tmp, or any intermediate segment under .cache/.tmp is a symlink or file.
	cand="${TMPDIR:-}"
	while [ "$cand" != "/" ] && [ "${cand%/}" != "$cand" ]; do
		cand="${cand%/}"
	done
	if [ -n "$cand" ]; then
		case "$cand" in
		*/.cache/.tmp | */.cache/.tmp/*)
			case "$cand" in
			*/.cache/.tmp)
				base="$cand"
				rest=""
				;;
			*)
				base="${cand%%/.cache/.tmp/*}/.cache/.tmp"
				rest="${cand#"$base"/}"
				;;
			esac
			cache="${base%/.tmp}"
			_pickman_tmp_refuse_link "$cache" || return 1
			_pickman_tmp_refuse_link "$base" || return 1
			if [ -n "$rest" ]; then
				cur="$base"
				rem="$rest"
				while [ -n "$rem" ]; do
					seg="${rem%%/*}"
					cur="$cur/$seg"
					_pickman_tmp_refuse_link "$cur" || return 1
					if [ "$rem" = "$seg" ]; then
						rem=""
					else
						rem="${rem#"$seg"/}"
					fi
				done
			fi
			if [ -d "$cand" ]; then
				printf '%s\n' "$cand"
				return 0
			fi
			;;
		esac
	fi
	top="$(git rev-parse --show-toplevel 2>/dev/null || pwd -P)"
	cache="$top/.cache"
	root="$cache/.tmp"
	_pickman_tmp_refuse_link "$cache" || return 1
	[ -d "$cache" ] || mkdir "$cache" || return 1
	_pickman_tmp_refuse_link "$cache" || return 1
	_pickman_tmp_refuse_link "$root" || return 1
	[ -d "$root" ] || mkdir "$root" || return 1
	_pickman_tmp_refuse_link "$root" || return 1
	marker="$root/.metadata_never_index"
	if [ -L "$marker" ] || [ -d "$marker" ]; then
		echo "$marker is not a plain file; refusing. Stop and report this." >&2
		return 1
	fi
	if [ ! -e "$marker" ]; then
		(set -C && : >"$marker") 2>/dev/null || true
	fi
	printf '%s\n' "$root"
}

pickman_tmp_new() {
	kind="${1:-tmp}"
	case "$kind" in
	"" | .* | */* | *..*)
		echo "tmp: invalid kind '$kind'" >&2
		return 1
		;;
	esac
	root="$(_pickman_tmp_root_of)" || return 1
	mktemp -d "$root/$kind.XXXXXX"
}

pickman_tmp_sweep() {
	top="$(git rev-parse --show-toplevel 2>/dev/null || pwd -P)"
	dir="${1:-$top}"
	if [ -x "$top/zn" ]; then
		"$top/zn" tmp sweep --dir "$dir" || true
	fi
}
