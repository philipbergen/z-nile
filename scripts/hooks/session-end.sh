#!/usr/bin/env bash
# Claude Code SessionEnd and Antigravity Stop hook (c0191, f0475): stop what this session left running
# (`./zn reap --session-end`: every tool process started by one of the session's own tool shells, under the repository
# or the session scratch folders), and any other orphan older than a minute. Bounded: 15s CPU, inside the 20s budget.
export PATH="$HOME/.rokit/bin:$PATH"
input=$(cat)
parsed=$(printf '%s' "$input" | perl -MJSON::PP=decode_json -e '
use strict;
use warnings;
local $/;
my $raw = <STDIN>;
my $d = eval { decode_json($raw) };
if (!$d || ref($d) ne "HASH") { print "0 0\n"; exit 0; }
my $is_agy = (defined($d->{hookEventName}) || ref($d->{toolCall}) eq "HASH") ? 1 : 0;
my $reason = (!ref($d->{reason}) && defined($d->{reason})) ? $d->{reason} : "";
my $term = (!ref($d->{terminationReason}) && defined($d->{terminationReason})) ? $d->{terminationReason} : "";
my $skip = ($reason eq "resume" || $term eq "resume") ? 1 : 0;
if ($is_agy && defined($d->{fullyIdle}) && !$d->{fullyIdle}) { $skip = 1; }
print "$is_agy $skip\n";
' 2>/dev/null) || parsed="0 0"
is_agy=${parsed%% *}
skip=${parsed#* }
finish_ok() {
  if [[ $is_agy == 1 ]]; then
    printf '{"decision":"allow"}\n'
  fi
  exit 0
}
if [[ $skip == 1 ]]; then
  finish_ok
fi
cd "$(dirname "$0")/../.." || finish_ok
log="${XDG_STATE_HOME:-$HOME/.local/state}/z-nile"
mkdir -p "$log" 2>/dev/null
source "$PWD/z-nile/lib/cpu.sh"
zn_lower_cpu 15
./zn reap --session-end --min-age 60 --log "$log/reaped.log" >/dev/null 2>&1
finish_ok
