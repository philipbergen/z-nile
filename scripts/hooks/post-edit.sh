#!/usr/bin/env bash
# Claude Code PostToolUse and Antigravity PostToolUse hook: format + lint an edited .luau file; exit 2 feeds problems back.
export PATH="$HOME/.rokit/bin:$PATH"
input=$(cat)
parsed=$(printf '%s' "$input" | perl -MJSON::PP=decode_json -e '
use strict;
use warnings;
local $/;
my $raw = <STDIN>;
my $d = eval { decode_json($raw) };
if (!$d || ref($d) ne "HASH") { print "0\n\n"; exit 0; }
my $is_agy = (ref($d->{toolCall}) eq "HASH" || defined($d->{hookEventName})) ? 1 : 0;
my $file = "";
my $cwd = (defined($d->{cwd}) && !ref($d->{cwd})) ? $d->{cwd} : "";
if ($is_agy) {
  my $args = (ref($d->{toolCall}) eq "HASH" && ref($d->{toolCall}{args}) eq "HASH") ? $d->{toolCall}{args} : {};
  for my $k (qw(TargetFile targetFile filePath Path path file_path)) {
    if (defined($args->{$k}) && !ref($args->{$k}) && $args->{$k} ne "") {
      $file = $args->{$k};
      last;
    }
  }
  if ($file ne "" && $file !~ m{^/} && $cwd ne "") {
    $cwd =~ s{/+$}{};
    $file = "$cwd/$file";
  }
} else {
  my $ti = (ref($d->{tool_input}) eq "HASH") ? $d->{tool_input} : $d;
  if (defined($ti->{file_path}) && !ref($ti->{file_path})) {
    $file = $ti->{file_path};
  }
}
$file =~ s/[\r\n]+//g;
print "$is_agy\n$file\n";
' 2>/dev/null) || parsed=$'0\n'
is_agy=${parsed%%$'\n'*}
file=${parsed#*$'\n'}
file=${file%%$'\n'*}
finish_ok() {
  if [[ $is_agy == 1 ]]; then
    printf '{}\n'
  fi
  exit 0
}
if [[ $file != *.luau || ! -f $file ]]; then
  finish_ok
fi
# lint with the config of the tree the file lives in (a worktree has its own), not the hook's own repo
top=$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null) || finish_ok
cd "$top" || finish_ok
stylua "$file" 2>&1 >/dev/null || { echo "stylua could not parse $file" >&2; exit 2; }
out=$(selene --quiet "$file" 2>&1) || { echo "$out" >&2; exit 2; }
finish_ok
