#!/usr/bin/env bash
# Claude Code PostToolUse and Antigravity PostToolUse/PreInvocation hook: format + lint edited .luau files.
# Claude: silent exit 0 on pass/skip, stderr + exit 2 on stylua/selene failure.
# Antigravity: PostToolUse queues lint errors per conversationId under $XDG_STATE_HOME/z-nile/lint-pending and returns
# {}; PreInvocation drains the pending file into injectSteps systemMessage. Unsafe/absent conversationId or symlinked
# state paths fall back to stderr + exit 2 without writing outside.
export PATH="$HOME/.rokit/bin:$PATH"
input=$(cat)
[[ -n $input ]] || exit 0

is_agy="" event="" conv_id="" file=""
{
  IFS= read -r is_agy || true
  IFS= read -r event || true
  IFS= read -r conv_id || true
  IFS= read -r file || true
} < <(printf '%s' "$input" | perl -MJSON::PP=decode_json -e '
  local $/;
  my $raw = <STDIN>;
  my $d = eval { decode_json($raw) };
  exit 0 if $@ || ref($d) ne "HASH";
  my $is_agy = (ref($d->{toolCall}) eq "HASH" || defined($d->{hookEventName})) ? 1 : 0;
  my $event = (defined($d->{hookEventName}) && !ref($d->{hookEventName})) ? $d->{hookEventName} : "";
  my $conv = (defined($d->{conversationId}) && !ref($d->{conversationId})) ? $d->{conversationId} : "";
  if ($conv !~ /\A[A-Za-z0-9_.-]+\z/ || index($conv, "..") >= 0) {
    $conv = "";
  }
  my $cwd = (defined($d->{cwd}) && !ref($d->{cwd})) ? $d->{cwd} : "";
  my $file = "";
  if ($is_agy) {
    my $args = (ref($d->{toolCall}) eq "HASH" && ref($d->{toolCall}->{args}) eq "HASH") ? $d->{toolCall}->{args} : {};
    for my $k (qw(TargetFile targetFile filePath Path path file_path)) {
      if (defined($args->{$k}) && !ref($args->{$k}) && $args->{$k} ne "") {
        $file = $args->{$k};
        last;
      }
    }
    if ($file ne "" && substr($file, 0, 1) ne "/" && $cwd ne "") {
      $file = "$cwd/$file";
    }
  } else {
    my $inp = ref($d->{tool_input}) eq "HASH" ? $d->{tool_input} : {};
    for my $cand ($inp->{file_path}, $d->{file_path}) {
      if (defined($cand) && !ref($cand) && $cand ne "") {
        $file = $cand;
        last;
      }
    }
  }
  for ($event, $conv, $file) { s/[\r\n]//g; }
  print "$is_agy\n$event\n$conv\n$file\n";
' 2>/dev/null)
[[ -n $is_agy ]] || exit 0

state_root="${XDG_STATE_HOME:-$HOME/.local/state}"
state_parent="$state_root/z-nile"
pending_dir="$state_parent/lint-pending"

if [[ $event == PreInvocation ]]; then
  if [[ -n $conv_id && ! -L $state_parent && ! -L $pending_dir && -d $pending_dir ]]; then
    pfile="$pending_dir/$conv_id.txt"
    if [[ ! -L $pfile && -f $pfile ]]; then
      tmp="$pfile.$$"
      if mv "$pfile" "$tmp" 2>/dev/null; then
        perl -MJSON::PP=encode_json -e '
          my $path = shift @ARGV;
          open my $fh, "<", $path or do { print "{}\n"; exit 0; };
          local $/;
          my $text = <$fh>;
          close $fh;
          unlink $path;
          $text = "" unless defined $text;
          if ($text eq "") { print "{}\n"; exit 0; }
          print encode_json({ injectSteps => [{ systemMessage => { systemMessage => $text } }] }), "\n";
        ' "$tmp"
        exit 0
      fi
    fi
  fi
  printf '{}\n'
  exit 0
fi

if [[ $is_agy == 1 ]]; then
  if [[ $file != *.luau || ! -f $file ]]; then
    printf '{}\n'
    exit 0
  fi
  top=$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null) || { printf '{}\n'; exit 0; }
  cd "$top" || { printf '{}\n'; exit 0; }
  err=""
  if ! stylua "$file" 2>&1 >/dev/null; then
    err="stylua could not parse $file"
  else
    out=$(selene --quiet "$file" 2>&1) || err="$out"
  fi
  if [[ -z $err ]]; then
    printf '{}\n'
    exit 0
  fi
  if [[ -n $conv_id && ! -L $state_parent && ! -L $pending_dir && ( ! -e $pending_dir || -d $pending_dir ) ]]; then
    pfile="$pending_dir/$conv_id.txt"
    if [[ ! -L $pfile ]]; then
      mkdir -p "$pending_dir" 2>/dev/null || true
      if [[ -d $pending_dir && ! -L $pending_dir && ! -L $pfile ]]; then
        if perl -MFcntl -e '
          my ($dir, $file, $msg) = @ARGV;
          if (opendir my $dh, $dir) {
            while (my $e = readdir $dh) {
              next unless $e =~ /\.txt\z/;
              my $p = "$dir/$e";
              unlink $p if !-l $p && -f $p && -M $p > 1;
            }
            closedir $dh;
          }
          exit 1 if -l $file;
          my $existing = "";
          if (-f $file && open my $rf, "<", $file) {
            local $/;
            $existing = <$rf>;
            close $rf;
            $existing = "" unless defined $existing;
          }
          my $combined = $existing eq "" ? $msg : "$existing\n$msg";
          $combined = substr($combined, 0, 8192) if length($combined) > 8192;
          sysopen(my $wf, $file, O_WRONLY | O_CREAT | O_TRUNC | O_NOFOLLOW) or exit 1;
          print $wf $combined, "\n";
          close $wf;
        ' "$pending_dir" "$pfile" "$err" 2>/dev/null; then
          printf '{}\n'
          exit 0
        fi
      fi
    fi
  fi
  printf '%s\n' "$err" >&2
  exit 2
fi

# Claude Code PostToolUse: exact c0191 behavior
[[ $file == *.luau && -f $file ]] || exit 0
# lint with the config of the tree the file lives in (a worktree has its own), not the hook's own repo
top=$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null) || exit 0
cd "$top" || exit 0
stylua "$file" 2>&1 >/dev/null || { echo "stylua could not parse $file" >&2; exit 2; }
out=$(selene --quiet "$file" 2>&1) || { echo "$out" >&2; exit 2; }
exit 0
