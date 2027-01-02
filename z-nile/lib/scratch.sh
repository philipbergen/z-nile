#!/usr/bin/env bash
# Symlink-safe no-index/backup-exclusion stamping, ZN_SCRATCH_DIR validation and no_log detection,
# and passing cache-fixture / leaked TMPDIR sweepers (c0610). Sourced by check.sh and gobuild.sh.

_ZN_BACKUP_ATTR="com.apple.metadata:com_apple_backup_excludeItem"
_ZN_BACKUP_HEX="62706c69737430305f1011636f6d2e6170706c652e6261636b75706408000000000000010100000000000000010000000000000000000000000000001c"

# zn_resolve_scratch_dir: resolves effective scratch dir per R1-R5 (ZN_SCRATCH_DIR > config.toml > unset).
# Prints the resolved path (or nothing when unset); exits 2 on malformed or symlinked config.
zn_resolve_scratch_dir() {
  if [[ -n ${ZN_SCRATCH_DIR+x} ]]; then
    if [[ -n $ZN_SCRATCH_DIR ]]; then
      printf '%s\n' "$ZN_SCRATCH_DIR"
    fi
    return 0
  fi
  if [[ -n ${PICKMAN_TEST_JAIL:-} || ${PICKMAN_FENCE_SPECS:-} == 1 ]]; then
    return 0
  fi
  local cfg=""
  if [[ -n ${XDG_CONFIG_HOME:-} ]]; then
    cfg="${XDG_CONFIG_HOME%/}/zn/config.toml"
  elif [[ -n ${HOME:-} ]]; then
    cfg="${HOME%/}/.config/zn/config.toml"
  else
    return 0
  fi
  local cfg_dir="${cfg%/*}"
  if [[ -L $cfg_dir ]]; then
    echo "scratch config: $cfg_dir is a symlink; refusing" >&2
    return 2
  fi
  if [[ -e $cfg_dir && ! -d $cfg_dir ]]; then
    echo "scratch config: $cfg_dir is not a directory; refusing" >&2
    return 2
  fi
  if [[ -L $cfg ]]; then
    echo "scratch config: $cfg is a symlink; refusing" >&2
    return 2
  fi
  if [[ ! -e $cfg ]]; then
    return 0
  fi
  if [[ -d $cfg || ! -f $cfg ]]; then
    echo "scratch config: $cfg is not a regular file; refusing" >&2
    return 2
  fi
  perl -MFcntl=O_RDONLY,O_NOFOLLOW -e '
    use strict; use warnings;
    my ($path) = @ARGV;
    sysopen(my $fh, $path, O_RDONLY|O_NOFOLLOW) or do {
      print STDERR "scratch config: cannot open $path: $!\n";
      exit 2;
    };
    my $in_scratch = 0;
    my $seen_dir = 0;
    my $dir_val = "";
    my $line_no = 0;
    while (my $raw = <$fh>) {
      $line_no++;
      $raw =~ s/\r?\n$//;
      my $line = $raw;
      $line =~ s/^\s+//;
      $line =~ s/\s+$//;
      next if $line eq "" || $line =~ /^#/;
      if ($line =~ /^\[/) {
        if ($line =~ /^\[\s*([^\]]+)\s*\](?:\s*(?:#.*))?$/) {
          my $sec = $1;
          $sec =~ s/^\s+//; $sec =~ s/\s+$//;
          if ($sec ne "scratch") {
            print STDERR "$path:$line_no: unknown section [$sec]\n";
            exit 2;
          }
          $in_scratch = 1;
          next;
        }
        print STDERR "$path:$line_no: malformed section header\n";
        exit 2;
      }
      my $eq = index($line, "=");
      if ($eq < 0) {
        print STDERR "$path:$line_no: malformed line (expected key = value)\n";
        exit 2;
      }
      if (!$in_scratch) {
        print STDERR "$path:$line_no: key outside [scratch] section\n";
        exit 2;
      }
      my $key = substr($line, 0, $eq);
      $key =~ s/^\s+//; $key =~ s/\s+$//;
      if ($key ne "dir") {
        print STDERR "$path:$line_no: unknown key \"$key\" in [scratch]\n";
        exit 2;
      }
      if ($seen_dir) {
        print STDERR "$path:$line_no: duplicate key \"dir\" in [scratch]\n";
        exit 2;
      }
      my $val_part = substr($line, $eq + 1);
      $val_part =~ s/^\s+//; $val_part =~ s/\s+$//;
      if ($val_part =~ /^"/) {
        my $val = "";
        my $closed = 0;
        my $esc = 0;
        my $end_idx = -1;
        for (my $i = 1; $i < length($val_part); $i++) {
          my $ch = substr($val_part, $i, 1);
          if ($esc) {
            if ($ch eq "n") { $val .= "\n"; }
            elsif ($ch eq "t") { $val .= "\t"; }
            elsif ($ch eq "r") { $val .= "\r"; }
            elsif ($ch eq "\\" || $ch eq "\"") { $val .= $ch; }
            else {
              print STDERR "$path:$line_no: invalid escape \\$ch\n";
              exit 2;
            }
            $esc = 0;
          } elsif ($ch eq "\\") {
            $esc = 1;
          } elsif ($ch eq "\"") {
            $closed = 1;
            $end_idx = $i;
            last;
          } else {
            $val .= $ch;
          }
        }
        if (!$closed) {
          print STDERR "$path:$line_no: unclosed double-quoted string\n";
          exit 2;
        }
        my $rest = substr($val_part, $end_idx + 1);
        $rest =~ s/^\s+//;
        if ($rest ne "" && $rest !~ /^#/) {
          print STDERR "$path:$line_no: unexpected trailing text after string value\n";
          exit 2;
        }
        $seen_dir = 1;
        $dir_val = $val;
      } elsif ($val_part =~ /^\x27/) {
        my $end_idx = index($val_part, "\x27", 1);
        if ($end_idx < 0) {
          print STDERR "$path:$line_no: unclosed single-quoted string\n";
          exit 2;
        }
        my $rest = substr($val_part, $end_idx + 1);
        $rest =~ s/^\s+//;
        if ($rest ne "" && $rest !~ /^#/) {
          print STDERR "$path:$line_no: unexpected trailing text after string value\n";
          exit 2;
        }
        $seen_dir = 1;
        $dir_val = substr($val_part, 1, $end_idx - 1);
      } else {
        print STDERR "$path:$line_no: dir value must be a quoted string\n";
        exit 2;
      }
    }
    close $fh;
    print "$dir_val\n" if $dir_val ne "";
  ' "$cfg" || return 2
  return 0
}

# zn_stamp_no_index <dir>: symlink-safe .metadata_never_index + macOS backup-exclusion xattr.
zn_stamp_no_index() {
  local raw=${1:-}
  local dir=$raw
  while [[ $dir != / && $dir == */ ]]; do
    dir=${dir%/}
  done
  if [[ -z $dir || -L $dir || ! -d $dir ]]; then
    echo "scratch: $raw is not a plain directory (symlink or missing); refusing" >&2
    return 1
  fi
  local marker="$dir/.metadata_never_index"
  if [[ ! -L $marker && -d $marker ]]; then
    echo "scratch: $marker is a directory; refusing" >&2
    return 1
  fi
  if [[ -L $marker || ! -f $marker ]]; then
    perl -MFcntl=O_WRONLY,O_CREAT,O_EXCL,O_NOFOLLOW -e '
      use strict; use warnings;
      my ($dir, $dest) = @ARGV;
      my @c = ("a".."z", "0".."9");
      my ($tmp, $fh);
      for (1..8) {
        my $cand = "$dir/.metadata_never_index.zn-tmp.$$." . join("", map { $c[rand @c] } 1..6);
        if (sysopen($fh, $cand, O_WRONLY|O_CREAT|O_EXCL|O_NOFOLLOW, 0644)) {
          $tmp = $cand; last;
        }
        die "create: $!\n" unless $!{EEXIST};
      }
      die "no free temp name\n" unless defined $tmp;
      close $fh or do { unlink $tmp; die "close: $!\n" };
      chmod 0644, $tmp;
      rename($tmp, $dest) or do { unlink $tmp; die "rename: $!\n" };
    ' "$dir" "$marker" || return 1
  fi
  if [[ $(uname -s) == Darwin ]]; then
    if ! xattr -s -p "$_ZN_BACKUP_ATTR" "$dir" >/dev/null 2>&1; then
      local err
      if ! err=$(xattr -s -wx "$_ZN_BACKUP_ATTR" "$_ZN_BACKUP_HEX" "$dir" 2>&1); then
        case "$err" in
          *"Operation not supported"*|*"not supported"*) return 0 ;;
        esac
        echo "scratch: xattr failed on $dir: $err" >&2
        return 1
      fi
    fi
  fi
  return 0
}

# zn_validate_scratch_dir <raw> <root1> [<root2> ...]: validates ZN_SCRATCH_DIR, prints physical path, or exits 2.
zn_validate_scratch_dir() {
  local raw=${1:-}
  shift || true
  if [[ -z $raw ]]; then
    return 0
  fi
  if [[ $raw != /* ]]; then
    echo "ZN_SCRATCH_DIR: must be an absolute path (got \"$raw\")" >&2
    return 2
  fi
  local clean=$raw
  while [[ $clean != / && $clean == */ ]]; do
    clean=${clean%/}
  done
  if [[ -L $clean ]]; then
    echo "ZN_SCRATCH_DIR: must not be a symlink (got \"$raw\")" >&2
    return 2
  fi
  if [[ ! -d $clean ]]; then
    echo "ZN_SCRATCH_DIR: directory does not exist (got \"$raw\")" >&2
    return 2
  fi
  local phys
  phys=$(cd "$clean" 2>/dev/null && pwd -P) || {
    echo "ZN_SCRATCH_DIR: cannot resolve physical path for \"$raw\"" >&2
    return 2
  }
  while [[ $phys != / && $phys == */ ]]; do
    phys=${phys%/}
  done
  if [[ $phys == / ]]; then
    echo "ZN_SCRATCH_DIR: must not resolve to /" >&2
    return 2
  fi
  local r rphys
  for r in "$@"; do
    [[ -n $r && -d $r ]] || continue
    rphys=$(cd "$r" 2>/dev/null && pwd -P) || continue
    while [[ $rphys != / && $rphys == */ ]]; do
      rphys=${rphys%/}
    done
    if [[ $phys == "$rphys" || $phys == "$rphys"/* || $rphys == "$phys"/* ]]; then
      echo "ZN_SCRATCH_DIR: \"$raw\" (physical \"$phys\") overlaps protected root \"$rphys\"; refusing" >&2
      return 2
    fi
  done
  local sub
  for sub in tmp go-build; do
    if [[ -L "$phys/$sub" || ( -e "$phys/$sub" && ! -d "$phys/$sub" ) ]]; then
      echo "ZN_SCRATCH_DIR: $phys/$sub must be a plain directory (not a symlink or file); refusing" >&2
      return 2
    fi
  done
  printf '%s\n' "$phys"
  return 0
}

# zn_scratch_has_no_log <phys>: returns 0 iff an ancestor on the same filesystem device carries .fseventsd/no_log.
zn_scratch_has_no_log() {
  local phys=${1:-}
  [[ -n $phys && -d $phys ]] || return 1
  perl -e '
    use strict; use warnings;
    my $cur = shift;
    $cur =~ s{/+$}{} if $cur ne "/";
    my @st0 = stat($cur) or exit 1;
    my $dev = $st0[0];
    for (1..128) {
      my @st = stat($cur) or exit 1;
      exit 1 if $st[0] != $dev;
      exit 0 if -e "$cur/.fseventsd/no_log";
      last if $cur eq "/";
      my $parent = $cur;
      $parent =~ s{/[^/]+$}{};
      $parent = "/" if $parent eq "";
      last if $parent eq $cur;
      $cur = $parent;
    }
    exit 1;
  ' "$phys"
}

# zn_sweep_cache_fixtures <cacheDir>: removes plain non-runtime subdirectories after non-blocking tests-run.lock.
zn_sweep_cache_fixtures() {
  local dir=${1:-}
  while [[ $dir != / && $dir == */ ]]; do
    dir=${dir%/}
  done
  if [[ -z $dir || -L $dir || ! -d $dir ]]; then
    return 0
  fi
  local lock="$dir/tests-run.lock"
  mkdir "$lock" 2>/dev/null || return 0
  local entry name
  while IFS= read -r -d '' entry; do
    name=${entry##*/}
    [[ -L $entry || ! -d $entry ]] && continue
    case "$name" in
      tests-run.lock|tests-run.lock.takeover|gh-none|sim|spec-trace|bin|go-build|dispatch|watch-net|live|approve|work|idea-run|zn|plumbing)
        continue
        ;;
    esac
    chmod -R u+w "$entry" 2>/dev/null || true
    rm -rf "$entry" 2>/dev/null || true
  done < <(find "$dir" -mindepth 1 -maxdepth 1 -print0 2>/dev/null)
  rmdir "$lock" 2>/dev/null || true
  return 0
}

# zn_sweep_tmpdir <tmpBase> [keepPath]: sweeps dead-owner and stale leaked pickman/zn scratch entries in tmpBase.
zn_sweep_tmpdir() {
  local base=${1:-}
  local keep=${2:-}
  while [[ $base != / && $base == */ ]]; do
    base=${base%/}
  done
  if [[ -z $base || $base == / || -L $base || ! -d $base ]]; then
    return 0
  fi
  perl -MCwd=realpath -MErrno=EPERM -MFile::Path=remove_tree -e '
    use strict; use warnings;
    my ($base, $keep) = @ARGV;
    exit 0 if !defined($base) || $base eq "" || $base eq "/" || -l $base || !-d $base;
    my $keep_phys = (defined($keep) && $keep ne "") ? realpath($keep) : undef;
    my $max_age = 3600;
    if (defined($ENV{ZN_TMP_SWEEP_AGE}) && $ENV{ZN_TMP_SWEEP_AGE} =~ /^\d+$/) {
      $max_age = int($ENV{ZN_TMP_SWEEP_AGE});
    }
    sub start_id {
      my ($pid) = @_;
      return undef unless defined $pid && $pid =~ /^\d+$/;
      if ($^O eq "darwin") {
        my $mib = pack("i4", 1, 14, 1, $pid);
        my $buf = "\0" x 4096;
        my $len = pack("Q", length $buf);
        return undef unless syscall(202, $mib, 4, $buf, $len, 0, 0) == 0 && unpack("Q", $len) > 0;
        my ($sec, $usec) = unpack("q l", $buf);
        return undef unless $sec > 0;
        return "$sec.$usec";
      }
      if ($^O eq "linux") {
        open(my $b, "<", "/proc/sys/kernel/random/boot_id") or return undef;
        my $boot = <$b>; close $b; chomp $boot;
        open(my $sf, "<", "/proc/$pid/stat") or return undef;
        my $line = <$sf>; close $sf;
        return undef unless defined $line && $line =~ s/^.*\)\s+//s;
        my $ticks = (split /\s+/, $line)[19];
        return undef unless $boot ne "" && defined $ticks && $ticks =~ /^\d+$/;
        return "$boot:$ticks";
      }
      return undef;
    }
    opendir(my $dh, $base) or exit 0;
    my @names = readdir($dh);
    closedir($dh);
    my $now = time();
    for my $name (@names) {
      next if $name eq "." || $name eq "..";
      next if $name =~ /^pickman-spec-lanes-/;
      my $full = "$base/$name";
      next if defined($keep) && $keep ne "" && $full eq $keep;
      if (defined $keep_phys) {
        my $fp = realpath($full);
        next if defined($fp) && $fp eq $keep_phys;
      }
      my @st = lstat($full) or next;
      next if -l _;
      next if $st[4] != $<;
      if (-d _) {
        next unless $name =~ /^(?:pickman-run\.|pickman-guard\.|pickman-jail-probe-|zn-decoy-|zn-home-|zn-parity\.|znbuild-ref\.|check-build\.|par\.)/;
        my $owner_file = "$full/.zn-owner";
        my $decided = 0;
        my $should_del = 0;
        if (-f $owner_file && !-l $owner_file) {
          if (open(my $of, "<", $owner_file)) {
            local $/;
            my $txt = <$of>;
            close $of;
            if (defined($txt) && $txt =~ /^\s*(\d+)\s+(\S+)\s*$/) {
              $decided = 1;
              my ($pid, $rec) = ($1, $2);
              my $sig_ok = kill(0, $pid);
              my $eperm = (!$sig_ok && $!{EPERM});
              my $cur = start_id($pid);
              my $alive = $sig_ok || $eperm || defined($cur);
              if (!$alive || (defined($cur) && $cur ne $rec)) {
                $should_del = 1;
              }
            }
          }
        }
        if (!$decided) {
          my $age = $now - $st[9];
          my $floor = ($name =~ /^(?:pickman-run\.|pickman-guard\.)/) ? ($max_age < 5 ? 5 : $max_age) : $max_age;
          $should_del = 1 if $age >= $floor;
        }
        if ($should_del) {
          remove_tree($full, { error => \my $err });
        }
      } elsif (-f _) {
        next unless $name =~ /^(?:gate-report\.|globalTypes\.|zn-preflight-results\.)/;
        if (($now - $st[9]) >= $max_age) {
          unlink($full);
        }
      }
    }
  ' "$base" "$keep" || true
  return 0
}
