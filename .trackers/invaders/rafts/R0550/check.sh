#!/usr/bin/env bash
# Exit criteria for R0550. SEQUESTERED: never edit during execution.
# Runs the raft's project gate, every member issue's check.sh, then raft-level end-to-end checks.
# ac.sh runs this from the raft's project home (pickman/, z-nile/); $ZN_ROOT is the repository root. The project's gate
# proves that project alone; a game pull request's merger runs `z-nile/check.sh --full`, which covers the others (c0120).
source "$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)/z-nile/lib/ac.sh"

check "RC0: project gate passes (affected)" "$ZN_ROOT/z-nile/check.sh" --project invaders --affected
# every issue naming this raft, including emergent ones
for dir in $("$ZN_ROOT/zn" members R0550); do
  check "RC0: $(basename "$dir") acceptance checks pass" bash "$dir/check.sh"
done

check "RC0: acceptance specs will survive promotion into tests/" "$ZN_ROOT/zn" promote-check R0550

check "RC1: portal project gate passes (affected)" "$ZN_ROOT/z-nile/check.sh" --project portal --affected
check "RC2: invaders server and client entries wire Endings, OfferView, and ReturnView (Input before OfferView)" perl -e 'use strict; use warnings; my ($sd, $cd, $f) = @ARGV; sub clean { local $/; open my $fh, "<", $_[0] or die "$_[0]: $!\n"; my $s = <$fh>; $s =~ s/--\[(=*)\[(.*?)\]\1\]/my $m = $2; $m =~ s{[^\n]}{ }g; $m/sge; $s =~ s/--[^\n]*//g; return $s; } my $sp = "$sd/$f"; my $srv = clean($sp); for my $k (qw(Endings.start Endings.enterGameOver Endings.step)) { $srv =~ /\Q$k\E/ or die "missing $k in $sp\n"; } my $cp = "$cd/$f"; my $cli = clean($cp); for my $k (qw(Input.start OfferView.start ReturnView.start)) { $cli =~ /\Q$k\E/ or die "missing $k in $cp\n"; } my ($li, $lo, $n) = (0, 0, 0); for my $line (split /\n/, $cli) { $n++; $li = $n if !$li && $line =~ /Input\.start/; $lo = $n if !$lo && $line =~ /OfferView\.start/; } die "OfferView.start (line $lo) must come after Input.start (line $li)\n" unless $li && $lo && $lo > $li;' src/server src/client init.luau

finish
