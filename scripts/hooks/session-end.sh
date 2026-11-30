#!/usr/bin/env bash
# Claude Code SessionEnd and Antigravity Stop hook (c0191, f0475): stop what this session left running
# (`./zn reap --session-end`), and any other orphan older than a minute. For agy Stop, passes
# `--conversation <conversationId>` so sibling conversations and MCP servers under the same agy PID are spared
# (falling back to orphan/deadline reap only when conversationId is absent/invalid, and skipping when fullyIdle is
# false or reason/terminationReason is resume). Bounded: fifteen seconds of CPU, inside the 20s hook budget.
export PATH="$HOME/.rokit/bin:$PATH"
input=$(cat)

is_agy=0 skip=0 conv_id=""
{
  IFS= read -r is_agy || is_agy=0
  IFS= read -r skip || skip=0
  IFS= read -r conv_id || conv_id=""
} < <(printf '%s' "$input" | perl -MJSON::PP=decode_json -e '
  local $/;
  my $raw = <STDIN>;
  my $d = eval { decode_json($raw) };
  if ($@ || ref($d) ne "HASH") {
    print "0\n0\n\n";
    exit 0;
  }
  my $is_agy = (ref($d->{toolCall}) eq "HASH" || defined($d->{hookEventName})) ? 1 : 0;
  my $reason = (defined($d->{reason}) && !ref($d->{reason})) ? $d->{reason} : "";
  my $term = (defined($d->{terminationReason}) && !ref($d->{terminationReason})) ? $d->{terminationReason} : "";
  my $idle_false = ($is_agy && exists($d->{fullyIdle}) && defined($d->{fullyIdle}) && !$d->{fullyIdle}) ? 1 : 0;
  my $skip = ($reason eq "resume" || $term eq "resume" || $idle_false) ? 1 : 0;
  my $conv = (defined($d->{conversationId}) && !ref($d->{conversationId})) ? $d->{conversationId} : "";
  if ($conv !~ /\A[A-Za-z0-9_.-]+\z/ || index($conv, "..") >= 0) {
    $conv = "";
  }
  for ($conv) { s/[\r\n]//g; }
  print "$is_agy\n$skip\n$conv\n";
' 2>/dev/null)
[[ -n $is_agy ]] || is_agy=0
[[ -n $skip ]] || skip=0

if [[ $skip == 1 ]]; then
  [[ $is_agy == 1 ]] && printf '{"decision":"allow"}\n'
  exit 0
fi

cd "$(dirname "$0")/../.." || { [[ $is_agy == 1 ]] && printf '{"decision":"allow"}\n'; exit 0; }
log="${XDG_STATE_HOME:-$HOME/.local/state}/z-nile"
mkdir -p "$log" 2>/dev/null
source "$PWD/z-nile/lib/cpu.sh"
zn_lower_cpu 15
if [[ $is_agy == 1 ]]; then
  if [[ -n $conv_id ]]; then
    ./zn reap --session-end --conversation "$conv_id" --min-age 60 --log "$log/reaped.log" >/dev/null 2>&1
  else
    ./zn reap --min-age 60 --log "$log/reaped.log" >/dev/null 2>&1
  fi
  printf '{"decision":"allow"}\n'
else
  ./zn reap --session-end --min-age 60 --log "$log/reaped.log" >/dev/null 2>&1
fi
exit 0
