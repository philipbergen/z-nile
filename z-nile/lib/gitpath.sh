# Darwin real-git PATH preference (d0634): avoids Apple's /usr/bin/git xcrun shim
# spawning `xcodebuild -license check` on every git call under a temporary HOME.
# Pure shell helper: zero temp files, zero here-strings, zero globbing.

zn_is_xcrun_git_shim() {
  local p=${1:-} sz _zn_wc _zn_grep
  [[ -n $p && -f $p && -x $p ]] || return 1
  _zn_wc=/usr/bin/wc
  [[ -x $_zn_wc ]] || _zn_wc=wc
  sz=$("$_zn_wc" -c <"$p" 2>/dev/null) || return 1
  sz=${sz//[[:space:]]/}
  [[ $sz =~ ^[0-9]+$ ]] || return 1
  (( 10#$sz >= 1 && 10#$sz <= 1048576 )) || return 1
  _zn_grep=/usr/bin/grep
  [[ -x $_zn_grep ]] || _zn_grep=grep
  LC_ALL=C "$_zn_grep" -a -qE 'libxcselect\.dylib|com\.apple\.dt\.xcode_select\.tool-shim' "$p" 2>/dev/null
}

zn_rewrite_git_path() {
  local path_in=${1:-}
  local os_name=${2:-${OSTYPE:-}}
  local usr_git=${3:-/usr/bin/git}
  local cand1=${4:-/Library/Developer/CommandLineTools/usr/bin/git}
  local cand2=${5:-/Applications/Xcode.app/Contents/Developer/usr/bin/git}

  if [[ $os_name != darwin* ]]; then
    printf '%s\n' "$path_in"
    return 0
  fi

  local rest=$path_in seg norm
  local -a segs=()
  while :; do
    case $rest in
    *:*)
      segs+=("${rest%%:*}")
      rest=${rest#*:}
      ;;
    *)
      segs+=("$rest")
      break
      ;;
    esac
  done

  local usr_idx=-1 i
  for i in "${!segs[@]}"; do
    norm=${segs[$i]}
    while [[ $norm != / && $norm == */ ]]; do norm=${norm%/}; done
    if [[ $norm == /usr/bin ]]; then
      usr_idx=$i
      break
    fi
  done
  if (( usr_idx < 0 )); then
    printf '%s\n' "$path_in"
    return 0
  fi

  # Check whether any real non-shim candidate directory is already ahead of /usr/bin.
  local c cdir cnorm
  for c in "$cand1" "$cand2"; do
    [[ -n $c && $c == */* ]] || continue
    cdir=${c%/*}
    [[ -n $cdir ]] || cdir=/
    cnorm=$cdir
    while [[ $cnorm != / && $cnorm == */ ]]; do cnorm=${cnorm%/}; done
    for (( i = 0; i < usr_idx; i++ )); do
      norm=${segs[$i]}
      while [[ $norm != / && $norm == */ ]]; do norm=${norm%/}; done
      if [[ $norm == "$cnorm" ]]; then
        if [[ -f $c && -x $c ]] && ! zn_is_xcrun_git_shim "$c"; then
          printf '%s\n' "$path_in"
          return 0
        fi
      fi
    done
  done

  if ! zn_is_xcrun_git_shim "$usr_git"; then
    printf '%s\n' "$path_in"
    return 0
  fi

  local chosen_dir="" chosen_norm=""
  for c in "$cand1" "$cand2"; do
    [[ -n $c && $c == */* ]] || continue
    if [[ -f $c && -x $c ]] && ! zn_is_xcrun_git_shim "$c"; then
      chosen_dir=${c%/*}
      [[ -n $chosen_dir ]] || chosen_dir=/
      chosen_norm=$chosen_dir
      while [[ $chosen_norm != / && $chosen_norm == */ ]]; do chosen_norm=${chosen_norm%/}; done
      break
    fi
  done
  if [[ -z $chosen_dir ]]; then
    printf '%s\n' "$path_in"
    return 0
  fi

  local -a out=()
  for i in "${!segs[@]}"; do
    if (( i == usr_idx )); then
      out+=("$chosen_dir" "${segs[$i]}")
    elif (( i > usr_idx )); then
      norm=${segs[$i]}
      while [[ $norm != / && $norm == */ ]]; do norm=${norm%/}; done
      if [[ $norm != "$chosen_norm" ]]; then
        out+=("${segs[$i]}")
      fi
    else
      out+=("${segs[$i]}")
    fi
  done

  local joined=""
  for i in "${!out[@]}"; do
    if (( i > 0 )); then joined+=":"; fi
    joined+="${out[$i]}"
  done
  printf '%s\n' "$joined"
}

zn_prefer_real_git_path() {
  [[ ${OSTYPE:-} == darwin* ]] || return 0
  local _zn_p=":${PATH:-}:"
  case $_zn_p in
  *:/usr/bin:* | *:/usr/bin/*) ;;
  *) return 0 ;;
  esac
  local _zn_before=${_zn_p%%:/usr/bin[:/]*}
  case "$_zn_before:" in
  *:/Library/Developer/CommandLineTools/usr/bin:*)
    if [[ -f /Library/Developer/CommandLineTools/usr/bin/git && -x /Library/Developer/CommandLineTools/usr/bin/git ]]; then
      return 0
    fi
    ;;
  *:/Applications/Xcode.app/Contents/Developer/usr/bin:*)
    if [[ -f /Applications/Xcode.app/Contents/Developer/usr/bin/git && -x /Applications/Xcode.app/Contents/Developer/usr/bin/git ]]; then
      return 0
    fi
    ;;
  esac
  local _zn_new
  _zn_new=$(zn_rewrite_git_path "${PATH:-}") || return 0
  if [[ $_zn_new != "${PATH:-}" ]]; then
    export PATH="$_zn_new"
  fi
}
