#!/usr/bin/env bash
# Antigravity PostToolUse hook for update_steps (f0526): push the checklist's progress to the live layer, so the window
# title and status line can show it. It never blocks or fails the tool call: whatever happens it prints {} and exits 0.
# It does nothing in a headless run, under a spec or a check, or with ZN_LIVE=off.
done_json() { printf '{}\n'; exit 0; }
[[ ${ZN_LIVE:-} != off && -z ${ZN_DISPATCH:-}${PICKMAN_FENCE_SPECS:-}${PICKMAN_TEST_FENCE:-}${ZN_BOUNDED_DEADLINE:-} ]] || done_json
input=$(cat)
[[ -n $input ]] || done_json

conv="" cwd="" count="" total="" last_done="" now="" next="" status="" unit=""
{
  IFS= read -r conv || true
  IFS= read -r cwd || true
  IFS= read -r count || true
  IFS= read -r total || true
  IFS= read -r last_done || true
  IFS= read -r now || true
  IFS= read -r next || true
  IFS= read -r status || true
  IFS= read -r unit || true
} < <(printf '%s' "$input" | perl -MJSON::PP=decode_json -MEncode=encode_utf8 -e '
  local $/;
  my $d = eval { decode_json(<STDIN>) };
  exit 0 if $@ || ref($d) ne "HASH";
  my $conv = (defined($d->{conversationId}) && !ref($d->{conversationId})) ? $d->{conversationId} : "";
  exit 0 unless $conv =~ /\A[A-Za-z0-9][A-Za-z0-9._\@:\/-]{0,127}\z/ && index($conv, "..") < 0;
  my $args = (ref($d->{toolCall}) eq "HASH" && ref($d->{toolCall}{args}) eq "HASH") ? $d->{toolCall}{args}
    : (ref($d->{tool_input}) eq "HASH" ? $d->{tool_input} : {});
  my $steps = ref($args->{steps}) eq "ARRAY" ? $args->{steps} : [];
  my ($count, $total, $done, $next, $failed, $unit) = (0, 0, "", "", "", "");
  my @now;
  # one line of at most 480 bytes: the live layer refuses control characters and more than 500 bytes
  sub clean {
    my $s = shift;
    $s =~ s/[\x00-\x1f\x7f]+/ /g;
    chop $s while length(encode_utf8($s)) > 480;
    return $s;
  }
  for my $step (@$steps) {
    next unless ref($step) eq "HASH";
    my $title = (defined($step->{title}) && !ref($step->{title})) ? clean($step->{title}) : "";
    my $state = (defined($step->{status}) && !ref($step->{status})) ? $step->{status} : "";
    $total++;
    $count++ if $state eq "done" || $state eq "skipped";
    $done = $title if $state eq "done";
    push @now, $title if $state eq "in_progress";
    $failed = $title if $state eq "failed";
    $next = $title if $state eq "pending" && $next eq "";
    $unit = $1 if $unit eq "" && $title =~ /(?<![A-Za-z0-9])([fdcR][0-9]{4})(?![A-Za-z0-9])/;
  }
  exit 0 unless $total;
  my $blocked = grep { ref($_) eq "HASH" && ($_->{status} // "") eq "failed" } @$steps;
  my $status = $blocked ? "blocked" : @now ? "working" : $count == $total ? "done" : "waiting";
  my $now = clean($blocked ? $failed : join(", ", @now));
  my $cwd = (defined($d->{cwd}) && !ref($d->{cwd})) ? $d->{cwd} : "";
  $cwd =~ s/[\r\n]//g;
  print encode_utf8("$_\n") for $conv, $cwd, $count, $total, $done, $now, $next, $status, $unit;
' 2>/dev/null)
[[ -n $conv && -n $total ]] || done_json

# the main checkout of the session's folder, found with no git process: a .git folder, or a worktree's .git file
dir=$(cd "${cwd:-$PWD}" 2>/dev/null && pwd -P) || done_json
while [[ $dir != / && ! -e $dir/.git ]]; do dir=$(dirname "$dir"); done
[[ -e $dir/.git ]] || done_json
if [[ -f $dir/.git ]]; then
  gitdir=$(sed -n 's/^gitdir: *//p' "$dir/.git")
  [[ $gitdir == /* ]] || gitdir="$dir/$gitdir"
  common=$(cat "$gitdir/commondir" 2>/dev/null) || done_json
  [[ $common == /* ]] || common="$gitdir/$common"
  dir=$(cd "$common/.." 2>/dev/null && pwd -P) || done_json
fi
znlive="${ZN_LIVE_BIN:-$dir/.cache/bin/znlive}"
[[ -x $znlive ]] || done_json

args=(progress --session "$conv" --status "$status" --done-count "$count" --total "$total")
[[ -z $unit ]] || args+=(--unit "$unit")
[[ -z $last_done ]] || args+=(--done "$last_done")
[[ -z $now ]] || args+=(--now "$now")
[[ -z $next ]] || args+=(--next "$next")
(cd "$dir" && ZN_LIVE_CALL_BUDGET=0.5 "$znlive" "${args[@]}") >/dev/null 2>&1
done_json
