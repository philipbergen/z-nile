#!/usr/bin/env bash
# The command for Antigravity's `title` and `statusLine` settings (f0526, SETUP.md): `agy-status.sh title|statusline`
# reads agy's JSON on stdin and prints one line. It asks the live layer when its binary is built, else it prints the
# folder and the agent's state. It never fails and never prints nothing.
mode="${1:-statusline}"
[[ $mode == title ]] || mode=statusline
input=$(cat)

current="" state=""
{
  IFS= read -r current || true
  IFS= read -r state || true
} < <(printf '%s' "$input" | perl -MJSON::PP=decode_json -MEncode=encode_utf8 -e '
  local $/;
  my $d = eval { decode_json(<STDIN>) };
  $d = {} if $@ || ref($d) ne "HASH";
  my $w = ref($d->{workspace}) eq "HASH" ? $d->{workspace} : {};
  my ($current, $state) = ("", "");
  for my $c ($w->{current_dir}, $d->{cwd}) {
    if (defined($c) && !ref($c) && $c ne "") { $current = $c; last; }
  }
  $state = $d->{agent_state} if defined($d->{agent_state}) && !ref($d->{agent_state});
  for ($current, $state) { s/[\x00-\x1f\x7f]+/ /g; }
  print encode_utf8("$_\n") for $current, $state;
' 2>/dev/null)
current="${current:-$PWD}"
state="${state:-idle}"

# the main checkout of that folder, found with no git process: a .git folder, or a worktree's .git file
dir=$(cd "$current" 2>/dev/null && pwd -P) || dir=""
while [[ -n $dir && $dir != / && ! -e $dir/.git ]]; do dir=$(dirname "$dir"); done
if [[ -n $dir && -f $dir/.git ]]; then
  gitdir=$(sed -n 's/^gitdir: *//p' "$dir/.git")
  [[ $gitdir == /* ]] || gitdir="$dir/$gitdir"
  common=$(cat "$gitdir/commondir" 2>/dev/null)
  [[ $common == /* ]] || common="$gitdir/$common"
  dir=$(cd "$common/.." 2>/dev/null && pwd -P) || dir=""
fi
znlive="${ZN_LIVE_BIN:-}"
[[ -n $znlive || -z $dir || ! -e $dir/.git ]] || znlive="$dir/.cache/bin/znlive"

if [[ ${ZN_LIVE:-} != off && -n $znlive && -x $znlive ]]; then
  if line=$(printf '%s' "$input" | "$znlive" term --mode "$mode" 2>/dev/null) && [[ -n $line ]]; then
    printf '%s\n' "$line"
    exit 0
  fi
fi
if [[ $mode == title ]]; then sep='—'; else sep='|'; fi
printf '%s %s %s\n' "$(basename "$current")" "$sep" "$state"
exit 0
